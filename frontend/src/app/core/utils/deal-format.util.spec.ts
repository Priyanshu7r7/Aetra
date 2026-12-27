import { describe, it, expect } from 'vitest';
import { formatDealCode } from './deal-format.util';

describe('deal-format.util', () => {
  it('formats per-buyer deal numbers as zero-padded DEAL-XXX codes', () => {
    expect(formatDealCode(1)).toBe('DEAL-001');
    expect(formatDealCode(5)).toBe('DEAL-005');
    expect(formatDealCode(12)).toBe('DEAL-012');
    expect(formatDealCode(1024)).toBe('DEAL-1024');
  });

  it('prefers deal_number over internal id on product objects', () => {
    expect(formatDealCode({ deal_number: 5, id: 51 })).toBe('DEAL-005');
    expect(formatDealCode({ deal_number: 0, id: 51 })).toBe('DEAL-051');
    expect(formatDealCode(null, 9)).toBe('DEAL-009');
    expect(formatDealCode(null, null)).toBe('');
  });
});
