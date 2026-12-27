import { CommitmentUrgencyTier } from '../models/deal-ledger.interface';

export type ComputedUrgencyTier = CommitmentUrgencyTier | 'DONE';
export type ReminderPresetKey = '1h' | '3h' | 'today5pm' | 'tomorrow10am' | '3d';

export interface CommitmentUrgencyInfo {
  tier: ComputedUrgencyTier;
  badgeText: string;
  detailText: string;
  remainingMs: number;
  sortRank: number;
}

const HOUR_MS = 3600 * 1000;
const DAY_MS = 24 * HOUR_MS;

function formatDurationCompact(absMs: number): string {
  const totalMinutes = Math.max(1, Math.round(absMs / 60000));
  if (totalMinutes < 60) {
    return `${totalMinutes}m`;
  }
  const hours = Math.floor(totalMinutes / 60);
  const mins = totalMinutes % 60;
  if (hours < 24) {
    return mins > 0 ? `${hours}h ${mins}m` : `${hours}h`;
  }
  const days = Math.floor(hours / 24);
  const remHours = hours % 24;
  return remHours > 0 ? `${days}d ${remHours}h` : `${days}d`;
}

/** Single source of truth for reminder escalation tiers and human countdown labels. */
export function computeCommitmentUrgency(
  dueAtIso: string,
  status: string,
  nowMs: number = Date.now()
): CommitmentUrgencyInfo {
  if (status && status !== 'OPEN') {
    return {
      tier: 'DONE',
      badgeText: 'Done',
      detailText: 'Completed',
      remainingMs: 0,
      sortRank: 99,
    };
  }

  const dueMs = new Date(dueAtIso).getTime();
  if (!Number.isFinite(dueMs)) {
    return {
      tier: 'CALM',
      badgeText: 'Scheduled',
      detailText: 'Scheduled',
      remainingMs: DAY_MS,
      sortRank: 3,
    };
  }

  const remainingMs = dueMs - nowMs;
  if (remainingMs <= 0) {
    const overdue = formatDurationCompact(Math.abs(remainingMs));
    return {
      tier: 'OVERDUE',
      badgeText: `OVERDUE ${overdue}`,
      detailText: `Overdue by ${overdue}`,
      remainingMs,
      sortRank: 0,
    };
  }

  if (remainingMs <= HOUR_MS) {
    const label = remainingMs < 90_000 ? 'DUE NOW' : `DUE IN ${formatDurationCompact(remainingMs)}`;
    return {
      tier: 'CRITICAL',
      badgeText: label,
      detailText: `Due in ${formatDurationCompact(remainingMs)}`,
      remainingMs,
      sortRank: 1,
    };
  }

  if (remainingMs <= DAY_MS) {
    const span = formatDurationCompact(remainingMs);
    return {
      tier: 'DUE_SOON',
      badgeText: `Due in ${span}`,
      detailText: `Due in ${span}`,
      remainingMs,
      sortRank: 2,
    };
  }

  const days = Math.max(1, Math.round(remainingMs / DAY_MS));
  return {
    tier: 'CALM',
    badgeText: `In ${days}d`,
    detailText: `Due in ${days} day${days === 1 ? '' : 's'}`,
    remainingMs,
    sortRank: 3,
  };
}

/** Formats a timestamp as `YYYY-MM-DDTHH:mm` in the user's local timezone for `<input type="datetime-local">`. */
export function toLocalDateTimeInput(dateMs: number): string {
  const d = new Date(dateMs);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** Computes intuitive quick-pick local datetime strings (`YYYY-MM-DDTHH:mm`). */
export function computePresetLocalDateTime(preset: ReminderPresetKey, now: Date = new Date()): string {
  const target = new Date(now.getTime());
  switch (preset) {
    case '1h':
      target.setTime(now.getTime() + HOUR_MS);
      break;
    case '3h':
      target.setTime(now.getTime() + 3 * HOUR_MS);
      break;
    case 'today5pm':
      target.setHours(17, 0, 0, 0);
      if (target.getTime() <= now.getTime() + 5 * 60000) {
        target.setDate(target.getDate() + 1);
      }
      break;
    case 'tomorrow10am':
      target.setDate(target.getDate() + 1);
      target.setHours(10, 0, 0, 0);
      break;
    case '3d':
      target.setDate(target.getDate() + 3);
      target.setHours(10, 0, 0, 0);
      break;
  }
  return toLocalDateTimeInput(target.getTime());
}

/** Converts `<input type="datetime-local">` or `<input type="date">` into UTC ISO string cleanly. */
export function localDateTimeToUtcIso(raw: string, fallbackDays = 2): string {
  const trimmed = (raw || '').trim();
  if (!trimmed) {
    return new Date(Date.now() + fallbackDays * DAY_MS).toISOString();
  }
  // Date-only fallback defaults to 17:00 local business hour instead of midnight UTC.
  const normalized = /^\d{4}-\d{2}-\d{2}$/.test(trimmed) ? `${trimmed}T17:00` : trimmed;
  const parsed = new Date(normalized);
  if (Number.isNaN(parsed.getTime())) {
    return new Date(Date.now() + fallbackDays * DAY_MS).toISOString();
  }
  return parsed.toISOString();
}

/** Picks the single most urgent open commitment (O(N) linear scan). */
export function pickMostUrgentCommitment<T extends { due_at: string; status: string }>(
  items: T[],
  nowMs: number = Date.now()
): { item: T; urgency: CommitmentUrgencyInfo } | null {
  let best: { item: T; urgency: CommitmentUrgencyInfo } | null = null;
  for (const item of items || []) {
    if (item.status !== 'OPEN') continue;
    const urgency = computeCommitmentUrgency(item.due_at, item.status, nowMs);
    if (!best) {
      best = { item, urgency };
      continue;
    }
    if (
      urgency.sortRank < best.urgency.sortRank ||
      (urgency.sortRank === best.urgency.sortRank && urgency.remainingMs < best.urgency.remainingMs)
    ) {
      best = { item, urgency };
    }
  }
  return best;
}
