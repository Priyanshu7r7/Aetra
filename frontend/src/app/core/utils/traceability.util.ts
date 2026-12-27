import hsCatalog from '../constants/hs_traceability_catalog.json';

export type TrackingTier = 'NONE' | 'LOT' | 'SERIAL';
export type TraceabilityMode = 'NONE' | 'RANGE' | 'SINGLE' | 'MANIFEST';

export interface TraceabilityProfile {
  trackingTier: TrackingTier;
  label: string;
  documentLabel: string;
  singularUnit: string;
  placeholder: string;
  singlePlaceholder: string;
  rangeExample: string;
  annexHint: string;
  annexPrompt: string;
  preferAnnexSlot: string;
}

export interface TraceabilityParseResult {
  valid: boolean;
  error?: string;
  count: number;
  normalizedRef: string;
  overlapMerged: boolean;
  parityStatus: 'MATCHED' | 'MISMATCH' | 'UNSPECIFIED';
}

interface RawArchetype {
  tracking_tier: string;
  label: string;
  document_label: string;
  singular_unit: string;
  placeholder: string;
  single_placeholder: string;
  range_example: string;
  annex_hint: string;
  annex_prompt: string;
  prefer_annex_slot: string;
}

function toProfile(raw: RawArchetype): TraceabilityProfile {
  return {
    trackingTier: (raw.tracking_tier as TrackingTier) || 'NONE',
    label: raw.label,
    documentLabel: raw.document_label,
    singularUnit: raw.singular_unit,
    placeholder: raw.placeholder,
    singlePlaceholder: raw.single_placeholder,
    rangeExample: raw.range_example,
    annexHint: raw.annex_hint,
    annexPrompt: raw.annex_prompt,
    preferAnnexSlot: raw.prefer_annex_slot
  };
}

const ARCHETYPES = hsCatalog.archetypes as Record<string, RawArchetype>;
const DEFAULT_PROFILE: TraceabilityProfile = toProfile(ARCHETYPES[hsCatalog.default_archetype] || ARCHETYPES['general_optional']);
const HS6_OVERRIDES = new Map<string, TraceabilityProfile>(
  Object.entries(hsCatalog.hs6_overrides || {}).map(([k, arch]) => [k, toProfile(ARCHETYPES[arch] || ARCHETYPES['general_optional'])])
);
const HS4_OVERRIDES = new Map<string, TraceabilityProfile>(
  Object.entries(hsCatalog.hs4_overrides || {}).map(([k, arch]) => [k, toProfile(ARCHETYPES[arch] || ARCHETYPES['general_optional'])])
);
const CHAPTER_TABLE: (TraceabilityProfile | null)[] = new Array(98).fill(null);
for (const [chStr, arch] of Object.entries(hsCatalog.chapters || {})) {
  const chNum = Number.parseInt(chStr, 10);
  if (chNum >= 1 && chNum <= 97 && ARCHETYPES[arch]) {
    CHAPTER_TABLE[chNum] = toProfile(ARCHETYPES[arch]);
  }
}
const NON_COUNTABLE_UNITS = new Set<string>(
  (hsCatalog.non_countable_units || []).map((u: string) => u.trim().toLowerCase()).filter(Boolean)
);

export function isCountableQuantityUnit(qtyUnit?: string): boolean {
  const norm = (qtyUnit || '').trim().toLowerCase();
  if (!norm) return true;
  return !NON_COUNTABLE_UNITS.has(norm);
}

export function getTraceabilityProfile(hsCode?: string): TraceabilityProfile {
  const digits = (hsCode || '').replace(/\D/g, '');
  if (digits.length >= 6) {
    const m6 = HS6_OVERRIDES.get(digits.slice(0, 6));
    if (m6) return m6;
  }
  if (digits.length >= 4) {
    const m4 = HS4_OVERRIDES.get(digits.slice(0, 4));
    if (m4) return m4;
  }
  if (digits.length >= 2) {
    const chNum = Number.parseInt(digits.slice(0, 2), 10);
    if (chNum >= 1 && chNum <= 97 && CHAPTER_TABLE[chNum]) {
      return CHAPTER_TABLE[chNum]!;
    }
  }
  return DEFAULT_PROFILE;
}

interface NumericInterval {
  prefix: string;
  padWidth: number;
  start: number;
  end: number;
}

function splitTrailingDigits(tok: string): { prefix: string; digits: string } | null {
  const t = tok.trim();
  const m = t.match(/^(.*?)(\d{1,15})$/);
  if (!m) return null;
  return { prefix: m[1], digits: m[2] };
}

function splitRangePair(seg: string): { left: string; right: string } | null {
  const lower = seg.toLowerCase();
  for (const sep of [' to ', '..', ' — ', ' – ', ' - ']) {
    const idx = lower.indexOf(sep);
    if (idx > 0) {
      const left = seg.slice(0, idx).trim();
      const right = seg.slice(idx + sep.length).trim();
      if (left && right) return { left, right };
    }
  }
  for (let i = 1; i < seg.length - 1; i++) {
    if (seg[i] === '-' && /\d/.test(seg[i - 1])) {
      const left = seg.slice(0, i).trim();
      const right = seg.slice(i + 1).trim();
      if (left && right && splitTrailingDigits(left) && splitTrailingDigits(right)) {
        return { left, right };
      }
    }
  }
  return null;
}

export function parseAndMergeTraceabilityRanges(
  raw: string,
  expectedQty = 0,
  trackingTier: TrackingTier = 'SERIAL',
  qtyUnit = ''
): TraceabilityParseResult {
  const trimmed = (raw || '').trim();
  if (!trimmed) {
    return {
      valid: true,
      count: 0,
      normalizedRef: '',
      overlapMerged: false,
      parityStatus: 'UNSPECIFIED'
    };
  }

  const segments = trimmed.split(/[,;\n\r]+/).map(s => s.trim()).filter(Boolean);
  const groups = new Map<string, { prefix: string; padWidth: number; items: NumericInterval[] }>();
  const opaque: string[] = [];
  const seenOpaque = new Set<string>();

  for (const seg of segments) {
    const pair = splitRangePair(seg);
    if (!pair) {
      const single = splitTrailingDigits(seg);
      if (!single) {
        const up = seg.toUpperCase();
        if (!seenOpaque.has(up)) {
          seenOpaque.add(up);
          opaque.push(seg);
        }
        continue;
      }
      const val = Number(single.digits);
      const key = `${single.prefix.toUpperCase()}::${single.digits.length}`;
      if (!groups.has(key)) groups.set(key, { prefix: single.prefix, padWidth: single.digits.length, items: [] });
      groups.get(key)!.items.push({ prefix: single.prefix, padWidth: single.digits.length, start: val, end: val });
      continue;
    }

    const l = splitTrailingDigits(pair.left);
    const r = splitTrailingDigits(pair.right);
    if (!l || !r) {
      return { valid: false, error: `Invalid range "${seg}": endpoints must end with numbers`, count: 0, normalizedRef: trimmed, overlapMerged: false, parityStatus: 'UNSPECIFIED' };
    }
    const effectiveRightPrefix = r.prefix === '' && l.prefix !== '' ? l.prefix : r.prefix;
    if (l.prefix.toLowerCase() !== effectiveRightPrefix.toLowerCase()) {
      return { valid: false, error: `Mismatched prefixes in "${seg}"`, count: 0, normalizedRef: trimmed, overlapMerged: false, parityStatus: 'UNSPECIFIED' };
    }
    const start = Number(l.digits);
    const end = Number(r.digits);
    if (end < start) {
      return { valid: false, error: `Range end (${end}) cannot be smaller than start (${start})`, count: 0, normalizedRef: trimmed, overlapMerged: false, parityStatus: 'UNSPECIFIED' };
    }
    if (end - start + 1 > 1000000) {
      return { valid: false, error: `Range exceeds 1,000,000 items`, count: 0, normalizedRef: trimmed, overlapMerged: false, parityStatus: 'UNSPECIFIED' };
    }
    const padWidth = Math.max(l.digits.length, r.digits.length);
    const key = `${l.prefix.toUpperCase()}::${padWidth}`;
    if (!groups.has(key)) groups.set(key, { prefix: l.prefix, padWidth, items: [] });
    groups.get(key)!.items.push({ prefix: l.prefix, padWidth, start, end });
  }

  let totalCount = 0;
  let overlapMerged = false;
  const parts: string[] = [];

  for (const grp of groups.values()) {
    grp.items.sort((a, b) => (a.start !== b.start ? a.start - b.start : a.end - b.end));
    const merged: NumericInterval[] = [];
    for (const cur of grp.items) {
      if (merged.length === 0) {
        merged.push({ ...cur });
        continue;
      }
      const prev = merged[merged.length - 1];
      if (cur.start <= prev.end + 1) {
        overlapMerged = true;
        if (cur.end > prev.end) prev.end = cur.end;
      } else {
        merged.push({ ...cur });
      }
    }
    for (const m of merged) {
      totalCount += m.end - m.start + 1;
      const s = `${m.prefix}${String(m.start).padStart(m.padWidth, '0')}`;
      const e = `${m.prefix}${String(m.end).padStart(m.padWidth, '0')}`;
      parts.push(m.start === m.end ? s : `${s} to ${e}`);
    }
  }

  for (const lit of opaque) {
    totalCount += 1;
    parts.push(lit);
  }

  let parityStatus: 'MATCHED' | 'MISMATCH' | 'UNSPECIFIED' = 'UNSPECIFIED';
  if (trackingTier === 'SERIAL' && isCountableQuantityUnit(qtyUnit) && expectedQty > 0 && totalCount > 0) {
    parityStatus = totalCount === Math.round(expectedQty) ? 'MATCHED' : 'MISMATCH';
  }

  return {
    valid: true,
    count: totalCount,
    normalizedRef: parts.join(', '),
    overlapMerged,
    parityStatus
  };
}
