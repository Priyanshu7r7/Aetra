export type NormalizeInputMode =
  | 'title'
  | 'entity'
  | 'sentence'
  | 'code'
  | 'compact_code'
  | 'port'
  | 'email'
  | 'hs'
  | 'none';

const PRESERVE_LOWERCASE_WORDS = new Set([
  'kg', 'g', 'mg', 'mt', 'lb', 'lbs', 'oz',
  'ml', 'cm', 'mm', 'km', 'gsm', 'pcs', 'pkt', 'ltr',
  'of', 'and', 'in', 'for', 'with', 'to', 'per',
  'at', 'by', 'or', 'the', 'a', 'an', 'from',
  'on', 'vs', 'ex'
]);

const ENTITY_SUFFIX_MAP: Record<string, string> = {
  llc: 'LLC',
  llp: 'LLP',
  fze: 'FZE',
  fzc: 'FZC',
  fzco: 'FZCO',
  pjsc: 'PJSC',
  dmcc: 'DMCC',
  gmbh: 'GmbH',
  pvt: 'Pvt',
  ltd: 'Ltd',
  inc: 'Inc',
  plc: 'PLC',
  corp: 'Corp'
};

const PORT_UPPER_ABBR_MAP: Record<string, string> = {
  usa: 'USA',
  uae: 'UAE',
  uk: 'UK',
  eu: 'EU',
  jnpt: 'JNPT'
};

const PAREN_CODE_RE = /\(([A-Za-z]{2}[A-Za-z0-9]{3,4})\)/g;
const STRICT_UPPER_PORT_RE = /^[A-Z]{2}[A-Z2-9]{3}$/;
const ALNUM_DIGIT_PORT_RE = /^[A-Za-z]{2}[A-Za-z0-9]{2,4}$/;
const UPPER_LETTER_RE = /\p{Lu}/u;
const ANY_LETTER_RE = /\p{L}/u;
const START_DIGIT_RE = /^\d/;

function capitalizeFirstAlpha(word: string): string {
  if (!word || UPPER_LETTER_RE.test(word) || START_DIGIT_RE.test(word)) {
    return word;
  }
  const chars = Array.from(word);
  for (let i = 0; i < chars.length; i++) {
    if (ANY_LETTER_RE.test(chars[i])) {
      chars[i] = chars[i].toUpperCase();
      return chars.join('');
    }
  }
  return word;
}

/** Collapses horizontal spaces per line while preserving intentional line breaks. */
export function cleanWhitespaceMultiline(s: string | null | undefined): string {
  if (!s) return '';
  const lines = String(s).replace(/\r\n?/g, '\n').split('\n');
  let start = 0;
  while (start < lines.length && lines[start].trim() === '') start++;
  let end = lines.length - 1;
  while (end >= start && lines[end].trim() === '') end--;
  if (start > end) return '';

  const out: string[] = [];
  for (let i = start; i <= end; i++) {
    out.push(lines[i].replace(/[ \t\u00A0]+/g, ' ').trim());
  }
  return out.join('\n');
}

export function cleanSingleLine(s: string | null | undefined): string {
  if (!s) return '';
  return String(s).replace(/\u00A0/g, ' ').replace(/\s+/g, ' ').trim();
}

export function normalizeSmartTitle(s: string | null | undefined): string {
  const clean = cleanSingleLine(s);
  if (!clean) return '';
  const words = clean.split(' ');
  for (let i = 0; i < words.length; i++) {
    const w = words[i];
    if (!w || UPPER_LETTER_RE.test(w) || START_DIGIT_RE.test(w)) continue;
    if (i > 0 && PRESERVE_LOWERCASE_WORDS.has(w)) continue;
    words[i] = capitalizeFirstAlpha(w);
  }
  return words.join(' ');
}

function normalizeSuffixToken(word: string, dict: Record<string, string>): string {
  const chars = Array.from(word);
  let left = 0;
  let right = chars.length;
  const isAlnum = (ch: string) => /[\p{L}\p{N}]/u.test(ch);
  while (left < right && !isAlnum(chars[left])) left++;
  while (right > left && !isAlnum(chars[right - 1])) right--;
  if (left >= right) return word;
  const core = chars.slice(left, right).join('').toLowerCase();
  if (core in dict) {
    return chars.slice(0, left).join('') + dict[core] + chars.slice(right).join('');
  }
  return word;
}

export function normalizeEntityTitle(s: string | null | undefined): string {
  const titled = normalizeSmartTitle(s);
  if (!titled) return '';
  return titled
    .split(' ')
    .map((w) => normalizeSuffixToken(w, ENTITY_SUFFIX_MAP))
    .join(' ');
}

const SENTENCE_ABBREV_SET = new Set([
  'e.g.', 'i.e.', 'etc.', 'vs.', 'approx.',
  'min.', 'max.', 'no.', 'nos.', 'ref.',
  'fig.', 'dept.', 'govt.', 'inc.', 'ltd.', 'pvt.'
]);

function isSentenceEndToken(token: string): boolean {
  if (!token) return false;
  const last = token[token.length - 1];
  if (last !== '.' && last !== '!' && last !== '?') return false;
  if (last === '.') {
    const lower = token.replace(/^["'([\s]+/, '').toLowerCase();
    if (SENTENCE_ABBREV_SET.has(lower)) return false;
    const dotCount = (lower.match(/\./g) || []).length;
    const core = lower.slice(0, -1);
    if (dotCount > 1 || Array.from(core).length <= 1) return false;
  }
  return true;
}

export function normalizeSentence(s: string | null | undefined): string {
  const clean = cleanWhitespaceMultiline(s);
  if (!clean) return '';
  return clean
    .split('\n')
    .map((line) => {
      if (!line) return line;
      const words = line.split(' ');
      let startNext = true;
      for (let i = 0; i < words.length; i++) {
        const w = words[i];
        if (!w) continue;
        if (startNext) {
          words[i] = capitalizeFirstAlpha(w);
        }
        startNext = isSentenceEndToken(w);
      }
      return words.join(' ');
    })
    .join('\n');
}

export function normalizeCodeUpper(s: string | null | undefined): string {
  const clean = cleanWhitespaceMultiline(s);
  return clean ? clean.toUpperCase() : '';
}

export function normalizeCompactCode(s: string | null | undefined): string {
  if (!s) return '';
  return String(s).replace(/[\s\u00A0]+/g, '').toUpperCase();
}

export function normalizePortNameOrCode(s: string | null | undefined): string {
  const clean = cleanSingleLine(s);
  if (!clean) return '';
  if (STRICT_UPPER_PORT_RE.test(clean) || (ALNUM_DIGIT_PORT_RE.test(clean) && /\d/.test(clean.slice(2)))) {
    return clean.toUpperCase();
  }
  const titled = normalizeSmartTitle(clean)
    .split(' ')
    .map((w) => normalizeSuffixToken(w, PORT_UPPER_ABBR_MAP))
    .join(' ');
  return titled.replace(PAREN_CODE_RE, (m) => m.toUpperCase());
}

export function normalizeEmail(s: string | null | undefined): string {
  if (!s) return '';
  return String(s).replace(/\s+/g, '').trim().toLowerCase();
}

export function cleanHSCodeDigits(s: string | null | undefined): string {
  return s ? String(s).replace(/[^0-9]/g, '') : '';
}

const TRADE_FIELD_NORMALIZE_MODE: Record<string, NormalizeInputMode> = {
  vessel_name: 'entity',
  bank_name: 'entity',
  seller_name: 'entity',
  forwarder_name: 'entity',
  notify_party_name: 'entity',
  also_notify_name: 'entity',
  organization_name: 'entity',
  issuing_bank: 'entity',
  test_lab_name: 'entity',
  buyer_name: 'title',
  buyer_contact_name: 'title',
  contact_name: 'title',
  collecting_bank_branch: 'title',
  product_name: 'title',
  package_type: 'title',
  buyer_address: 'sentence',
  seller_address: 'sentence',
  collecting_bank_address: 'sentence',
  notify_party_address: 'sentence',
  also_notify_address: 'sentence',
  specifications: 'sentence',
  bl_awb_number: 'compact_code',
  bl_number: 'compact_code',
  container_number: 'compact_code',
  bank_swift: 'compact_code',
  iec_code: 'compact_code',
  gstin: 'compact_code',
  bank_iban: 'compact_code',
  bank_account_no: 'compact_code',
  un_number: 'compact_code',
  tax_id: 'code',
  buyer_tax_id: 'code',
  registration_number: 'code',
  lc_number: 'code',
  seal_no: 'code',
  seal_number: 'code',
  voyage_number: 'code',
  shipping_marks: 'code',
  purchase_order_ref: 'code',
  eccn: 'code',
  test_report_number: 'code',
  port_of_loading: 'port',
  port_of_discharge: 'port',
  port_of_destination: 'port',
  loading_port: 'port',
  destination_port: 'port',
  email: 'email',
  buyer_email: 'email',
  hs_code: 'hs'
};

/** Maps shared trade field keys (Readiness & Doc Studio forms) to their normalization mode in O(1). */
export function getTradeFieldNormalizeMode(key: string): NormalizeInputMode {
  return TRADE_FIELD_NORMALIZE_MODE[key] || 'none';
}

export function normalizeByMode(value: string | null | undefined, mode: NormalizeInputMode): string {
  if (value === null || value === undefined) return '';
  switch (mode) {
    case 'title':
      return normalizeSmartTitle(value);
    case 'entity':
      return normalizeEntityTitle(value);
    case 'sentence':
      return normalizeSentence(value);
    case 'code':
      return normalizeCodeUpper(value);
    case 'compact_code':
      return normalizeCompactCode(value);
    case 'port':
      return normalizePortNameOrCode(value);
    case 'email':
      return normalizeEmail(value);
    case 'hs':
      return cleanHSCodeDigits(value);
    case 'none':
    default:
      return String(value);
  }
}
