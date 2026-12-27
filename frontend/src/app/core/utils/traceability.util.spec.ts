import { describe, it, expect } from 'vitest';
import { getTraceabilityProfile, isCountableQuantityUnit, parseAndMergeTraceabilityRanges } from './traceability.util';

describe('traceability.util', () => {
  it('resolves livestock HS 010420 and machinery HS 847150 as SERIAL tier', () => {
    const goat = getTraceabilityProfile('010420');
    expect(goat.trackingTier).toBe('SERIAL');
    expect(goat.singularUnit).toBe('Head');
    expect(goat.preferAnnexSlot).toBe('health_cert');

    const mach = getTraceabilityProfile('847150');
    expect(mach.trackingTier).toBe('SERIAL');
    expect(mach.singularUnit).toBe('Units');
  });

  it('resolves rice HS 100630 cleanly as LOT tier without livestock/slaughter wording and skips weight parity mismatch', () => {
    const rice = getTraceabilityProfile('100630');
    expect(rice.trackingTier).toBe('LOT');
    expect(rice.annexHint.toLowerCase()).not.toContain('slaughter');
    expect(rice.rangeExample).not.toContain('IN-MH');

    const meat = getTraceabilityProfile('020410');
    expect(meat.trackingTier).toBe('LOT');
    expect(meat.label.toLowerCase()).toContain('halal');

    const furniture = getTraceabilityProfile('940360');
    expect(furniture.trackingTier).toBe('NONE');

    const lotParse = parseAndMergeTraceabilityRanges('LOT-2026-01 to LOT-2026-03', 250000, 'LOT');
    expect(lotParse.valid).toBe(true);
    expect(lotParse.count).toBe(3);
    expect(lotParse.parityStatus).toBe('UNSPECIFIED');
  });

  it('handles global HS6/HS4 overrides across all 97 chapters and skips parity mismatch on weight units (MT/KG)', () => {
    expect(getTraceabilityProfile('8703.23.19').trackingTier).toBe('SERIAL');
    expect(getTraceabilityProfile('8708.30').trackingTier).toBe('LOT');
    expect(getTraceabilityProfile('8525.89').trackingTier).toBe('SERIAL');
    expect(getTraceabilityProfile('9018.12').trackingTier).toBe('SERIAL');
    expect(getTraceabilityProfile('9018.31').trackingTier).toBe('LOT');
    expect(getTraceabilityProfile('4011.10').trackingTier).toBe('SERIAL');
    expect(getTraceabilityProfile('6203.42').trackingTier).toBe('NONE');
    expect(isCountableQuantityUnit('MT')).toBe(false);
    expect(isCountableQuantityUnit('Units')).toBe(true);

    const coilByWeight = parseAndMergeTraceabilityRanges('HEAT-0101 to HEAT-0105', 25, 'SERIAL', 'MT');
    expect(coilByWeight.count).toBe(5);
    expect(coilByWeight.parityStatus).toBe('UNSPECIFIED');
  });

  it('merges overlapping/adjacent ranges and validates parity against shipment qty', () => {
    const res = parseAndMergeTraceabilityRanges('IN-MH-0001 to IN-MH-0120, IN-MH-0101 to IN-MH-0200', 200);
    expect(res.valid).toBe(true);
    expect(res.count).toBe(200);
    expect(res.normalizedRef).toBe('IN-MH-0001 to IN-MH-0200');
    expect(res.overlapMerged).toBe(true);
    expect(res.parityStatus).toBe('MATCHED');
  });

  it('flags mismatched prefix or reversed range cleanly', () => {
    const rev = parseAndMergeTraceabilityRanges('TAG-200 to TAG-100', 100);
    expect(rev.valid).toBe(false);

    const mismatch = parseAndMergeTraceabilityRanges('IN-001 to US-050', 50);
    expect(mismatch.valid).toBe(false);
  });
});
