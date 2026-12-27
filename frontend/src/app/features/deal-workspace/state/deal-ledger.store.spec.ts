import { describe, it, expect } from 'vitest';
import {
  DealLedgerStore,
  matchesLedgerFilter,
  normalizeEventFilterGroup,
  parseEventDiffs,
} from './deal-ledger.store';
import { DealLedgerEvent } from '../../../core/models/deal-ledger.interface';

function makeEvent(partial: Partial<DealLedgerEvent>): DealLedgerEvent {
  return {
    id: 1,
    product_id: 10,
    seq_no: 1,
    stage_id: 1,
    event_class: 'TRADE_COMMS',
    visibility: 'TRADE_RECORD',
    status: 'ACTIVE',
    source_engine: 'USER_UI',
    platform: 'WhatsApp',
    activity_type: 'Interaction',
    actor_user_id: 1,
    actor_name: 'Aarav',
    actor_role: 'firm_owner',
    direction: 'OUTBOUND',
    outcome: 'INFO',
    summary: 'Default summary',
    recorded_at: new Date().toISOString(),
    is_backdated: false,
    prev_hash: 'GENESIS',
    event_hash: 'abc123',
    created_at: new Date().toISOString(),
    ...partial,
  };
}

describe('DealLedgerStore & O(1) Filter Normalizers', () => {
  it('classifies System Audit, Field Diff, Compliance Audit, and Milestone events into SYSTEM group', () => {
    expect(normalizeEventFilterGroup(makeEvent({ event_class: 'SYSTEM_DIFF', platform: 'System Audit' }))).toBe('SYSTEM');
    expect(normalizeEventFilterGroup(makeEvent({ event_class: 'COMPLIANCE_AUDIT', platform: 'System Audit' }))).toBe('SYSTEM');
    expect(normalizeEventFilterGroup(makeEvent({ event_class: 'MILESTONE', platform: 'System' }))).toBe('SYSTEM');
  });

  it('matches Video Call (Zoom / Teams / Meet) under VIDEO filter and Bank / LC under BANK filter', () => {
    const videoEv = makeEvent({ platform: 'Video Call (Zoom / Teams / Meet)', summary: 'LC walk-through call' });
    const bankEv = makeEvent({ platform: 'Bank / LC', summary: 'Submitted draft MT700 to advising bank' });

    expect(matchesLedgerFilter(videoEv, 'VIDEO', '')).toBe(true);
    expect(matchesLedgerFilter(videoEv, 'COMMS', '')).toBe(true);
    expect(matchesLedgerFilter(videoEv, 'SYSTEM', '')).toBe(false);

    expect(matchesLedgerFilter(bankEv, 'BANK', 'mt700')).toBe(true);
    expect(matchesLedgerFilter(bankEv, 'EMAIL', '')).toBe(false);
  });

  it('builds O(1) eventByIdMap and tracks overdue commitments and diffs', () => {
    const store = new DealLedgerStore();
    const pastIso = new Date(Date.now() - 86400000).toISOString();
    store.setInitialPage({
      events: [
        makeEvent({ id: 101, seq_no: 2, event_class: 'SYSTEM_DIFF', platform: 'System Audit', diff_json: '[{"field":"hs_code","label":"HS Code","old":"100630","new":"100640"}]' }),
        makeEvent({ id: 100, seq_no: 1, platform: 'Email', summary: 'Sent PI' }),
      ],
      notes: [],
      commitments: [
        {
          id: 1,
          product_id: 10,
          firm_id: 1,
          title: 'Send revised packing list',
          due_at: pastIso,
          status: 'OPEN',
          assigned_to_user_id: 1,
          assigned_to_name: 'Aarav',
          created_by_name: 'Aarav',
          version: 1,
          created_at: pastIso,
        },
      ],
      chain_status: { valid: true, total_events: 2, legacy_count: 0, head_seq: 2, head_hash: 'h2' },
      next_cursor: 1,
      has_more: false,
    });

    expect(store.eventByIdMap().get(101)?.seq_no).toBe(2);
    expect(store.overdueCommitmentCount()).toBe(1);
    expect(parseEventDiffs(store.eventByIdMap().get(101)?.diff_json)[0].new).toBe('100640');
  });
});
