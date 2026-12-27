import { Injectable, computed, signal } from '@angular/core';
import {
  DealCommitment,
  DealLedgerEvent,
  DealNoteEntry,
  FieldDiff,
  LedgerChainReport,
} from '../../../core/models/deal-ledger.interface';

export type LedgerFilterKey = 'ALL' | 'COMMS' | 'SYSTEM' | 'WHATSAPP' | 'EMAIL' | 'CALL' | 'VIDEO' | 'BANK';

// O(1) normalized platform mapping eliminating fragile exact-string filter bugs.
const PLATFORM_GROUP_MAP = new Map<string, LedgerFilterKey>([
  ['whatsapp', 'WHATSAPP'],
  ['email', 'EMAIL'],
  ['phone call', 'CALL'],
  ['call', 'CALL'],
  ['video call (zoom / teams / meet)', 'VIDEO'],
  ['video call', 'VIDEO'],
  ['bank / lc', 'BANK'],
  ['cha / forwarder', 'COMMS'],
  ['linkedin', 'COMMS'],
  ['trade portal', 'COMMS'],
  ['system audit', 'SYSTEM'],
  ['system log', 'SYSTEM'],
  ['system', 'SYSTEM'],
]);

export function normalizeEventFilterGroup(ev: Pick<DealLedgerEvent, 'event_class' | 'platform'>): LedgerFilterKey {
  if (
    ev.event_class === 'SYSTEM_DIFF' ||
    ev.event_class === 'COMPLIANCE_AUDIT' ||
    ev.event_class === 'MILESTONE' ||
    ev.event_class === 'RETRACTION'
  ) {
    return 'SYSTEM';
  }
  const key = (ev.platform || '').trim().toLowerCase();
  return PLATFORM_GROUP_MAP.get(key) ?? 'COMMS';
}

export function matchesLedgerFilter(
  ev: DealLedgerEvent,
  filter: LedgerFilterKey,
  searchQuery: string
): boolean {
  const group = normalizeEventFilterGroup(ev);
  if (filter === 'COMMS' && group === 'SYSTEM') return false;
  if (filter !== 'ALL' && filter !== 'COMMS' && group !== filter) return false;

  const q = searchQuery.trim().toLowerCase();
  if (!q) return true;

  return (
    (ev.summary || '').toLowerCase().includes(q) ||
    (ev.remarks || '').toLowerCase().includes(q) ||
    (ev.actor_name || '').toLowerCase().includes(q) ||
    (ev.buyer_response || '').toLowerCase().includes(q) ||
    (ev.platform || '').toLowerCase().includes(q)
  );
}

export function parseEventDiffs(diffJson?: string): FieldDiff[] {
  if (!diffJson) return [];
  try {
    const parsed = JSON.parse(diffJson);
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

@Injectable()
export class DealLedgerStore {
  readonly events = signal<DealLedgerEvent[]>([]);
  readonly notes = signal<DealNoteEntry[]>([]);
  readonly commitments = signal<DealCommitment[]>([]);
  readonly chainStatus = signal<LedgerChainReport | null>(null);
  readonly nextCursor = signal<number>(0);
  readonly hasMore = signal<boolean>(false);
  readonly loading = signal<boolean>(false);

  readonly filterKey = signal<LedgerFilterKey>('ALL');
  readonly searchQuery = signal<string>('');

  // O(N) single-pass index for O(1) parent lookup on amendments/retractions in templates.
  readonly eventByIdMap = computed(() => {
    const map = new Map<number, DealLedgerEvent>();
    for (const ev of this.events()) {
      map.set(ev.id, ev);
    }
    return map;
  });

  readonly filteredEvents = computed(() => {
    const f = this.filterKey();
    const q = this.searchQuery();
    return this.events().filter((ev) => matchesLedgerFilter(ev, f, q));
  });

  readonly openCommitments = computed(() =>
    this.commitments().filter((c) => c.status === 'OPEN')
  );

  readonly overdueCommitmentCount = computed(() => {
    const now = Date.now();
    return this.openCommitments().filter((c) => new Date(c.due_at).getTime() < now).length;
  });

  readonly pinnedNotes = computed(() => this.notes().filter((n) => n.is_pinned));
  readonly unpinnedNotes = computed(() => this.notes().filter((n) => !n.is_pinned));

  readonly isActivityStale = computed(() => {
    const days = this.daysSinceLastRecorded();
    return days !== null && days > 5;
  });

  readonly daysSinceLastRecorded = computed(() => {
    const list = this.events();
    if (!list.length) return null;
    const newest = list.find((e) => e.status !== 'RETRACTED') || list[0];
    const stamp = newest.recorded_at || newest.occurred_at || newest.created_at;
    if (!stamp) return null;
    const diffMs = Math.max(0, Date.now() - new Date(stamp).getTime());
    return Math.floor(diffMs / (1000 * 60 * 60 * 24));
  });

  setInitialPage(page: {
    events: DealLedgerEvent[];
    notes: DealNoteEntry[];
    commitments: DealCommitment[];
    chain_status: LedgerChainReport;
    next_cursor: number;
    has_more: boolean;
  }): void {
    this.events.set(page.events || []);
    this.notes.set(page.notes || []);
    this.commitments.set(page.commitments || []);
    this.chainStatus.set(page.chain_status || null);
    this.nextCursor.set(page.next_cursor || 0);
    this.hasMore.set(Boolean(page.has_more));
  }

  appendCursorPage(page: { events: DealLedgerEvent[]; next_cursor: number; has_more: boolean }): void {
    const existing = new Set(this.events().map((e) => e.id));
    const merged = [...this.events()];
    for (const ev of page.events || []) {
      if (!existing.has(ev.id)) merged.push(ev);
    }
    this.events.set(merged);
    this.nextCursor.set(page.next_cursor || 0);
    this.hasMore.set(Boolean(page.has_more));
  }
}
