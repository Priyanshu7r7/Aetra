import { describe, expect, it } from 'vitest';
import {
  computeCommitmentUrgency,
  computePresetLocalDateTime,
  localDateTimeToUtcIso,
  pickMostUrgentCommitment,
} from './commitment-urgency.util';

describe('commitment-urgency.util', () => {
  const baseNow = new Date('2026-12-05T12:00:00.000Z').getTime();

  it('classifies OVERDUE, CRITICAL, DUE_SOON, CALM, and DONE accurately', () => {
    expect(computeCommitmentUrgency('2026-12-05T11:30:00.000Z', 'OPEN', baseNow).tier).toBe('OVERDUE');
    expect(computeCommitmentUrgency('2026-12-05T11:30:00.000Z', 'OPEN', baseNow).badgeText).toBe('OVERDUE 30m');

    const crit = computeCommitmentUrgency('2026-12-05T12:25:00.000Z', 'OPEN', baseNow);
    expect(crit.tier).toBe('CRITICAL');
    expect(crit.badgeText).toBe('DUE IN 25m');

    const soon = computeCommitmentUrgency('2026-12-05T17:30:00.000Z', 'OPEN', baseNow);
    expect(soon.tier).toBe('DUE_SOON');
    expect(soon.badgeText).toBe('Due in 5h 30m');

    const calm = computeCommitmentUrgency('2026-12-08T12:00:00.000Z', 'OPEN', baseNow);
    expect(calm.tier).toBe('CALM');
    expect(calm.badgeText).toBe('In 3d');

    expect(computeCommitmentUrgency('2026-12-05T11:00:00.000Z', 'DONE', baseNow).tier).toBe('DONE');
  });

  it('picks the single highest-urgency open commitment', () => {
    const picked = pickMostUrgentCommitment(
      [
        { due_at: '2026-12-08T12:00:00.000Z', status: 'OPEN', id: 1 },
        { due_at: '2026-12-05T11:00:00.000Z', status: 'DONE', id: 2 },
        { due_at: '2026-12-05T12:20:00.000Z', status: 'OPEN', id: 3 },
      ],
      baseNow
    );
    expect(picked?.item.id).toBe(3);
    expect(picked?.urgency.tier).toBe('CRITICAL');
  });

  it('generates preset datetimes and converts date-only fallback cleanly', () => {
    const ref = new Date(2026, 11, 5, 11, 0, 0);
    expect(computePresetLocalDateTime('1h', ref)).toBe('2026-12-05T12:00');
    expect(computePresetLocalDateTime('today5pm', ref)).toBe('2026-12-05T17:00');
    expect(computePresetLocalDateTime('tomorrow10am', ref)).toBe('2026-12-06T10:00');
    expect(localDateTimeToUtcIso('2026-12-06')).toContain('2026-12-06');
  });
});
