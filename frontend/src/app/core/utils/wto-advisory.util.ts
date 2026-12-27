import { TRADE_COUNTRIES } from '../constants/trade-countries';
import { ComplianceAdvisory } from '../models/document-workspace.models';

export type WtoOriginScope = 'match' | 'general' | 'other_origin';

export interface WtoNoticeView {
  advisory: ComplianceAdvisory;
  affectedCountries: string[];
  scope: WtoOriginScope;
  isOtherOrigin: boolean;
  publishedMs: number;
}

interface CountryAliasEntry {
  alias: string;
  code: string;
  name: string;
}

const EXTRA_WTO_COUNTRY_ALIASES: Array<[string, string]> = [
  ['United States of America', 'US'],
  ['USA', 'US'],
  ['U.S.A.', 'US'],
  ['U.S.', 'US'],
  ['United Arab Emirates', 'AE'],
  ['UAE', 'AE'],
  ['U.A.E.', 'AE'],
  ['UK', 'GB'],
  ['U.K.', 'GB'],
  ['Great Britain', 'GB'],
  ['Russian Federation', 'RU'],
  ['Viet Nam', 'VN'],
  ['Republic of Korea', 'KR'],
  ['Korea, Republic of', 'KR'],
  ['South Korea', 'KR'],
  ['Democratic People\'s Republic of Korea', 'KP'],
  ['North Korea', 'KP'],
  ['Türkiye', 'TR'],
  ['Turkiye', 'TR'],
  ['Islamic Republic of Iran', 'IR'],
  ['Iran, Islamic Republic of', 'IR'],
  ['Moldova, Republic of', 'MD'],
  ['Republic of Moldova', 'MD'],
  ['Bolivia (Plurinational State of)', 'BO'],
  ['Plurinational State of Bolivia', 'BO'],
  ['Venezuela (Bolivarian Republic of)', 'VE'],
  ['Syrian Arab Republic', 'SY'],
  ['Lao People\'s Democratic Republic', 'LA'],
  ['Czech Republic', 'CZ'],
  ['Czechia', 'CZ'],
  ['Chinese Taipei', 'TW'],
  ['Taiwan', 'TW'],
  ['Côte d\'Ivoire', 'CI'],
  ['Cote d\'Ivoire', 'CI'],
  ['Ivory Coast', 'CI'],
  ['Kingdom of Saudi Arabia', 'SA'],
  ['KSA', 'SA'],
  ['State of Qatar', 'QA'],
  ['Sultanate of Oman', 'OM'],
  ['Kingdom of Bahrain', 'BH'],
  ['State of Kuwait', 'KW'],
  ['Federal Republic of Germany', 'DE'],
  ['People\'s Republic of China', 'CN'],
  ['Hong Kong, China', 'HK'],
  ['Republic of Serbia', 'RS'],
  ['Republic of India', 'IN'],
  ['Republic of South Africa', 'ZA']
];

const COUNTRY_BY_CODE = new Map<string, string>();
const COUNTRY_CODE_BY_NAME_LOWER = new Map<string, string>();
const ALIAS_ENTRIES: CountryAliasEntry[] = [];

for (const c of TRADE_COUNTRIES) {
  const code = c.code.toUpperCase();
  COUNTRY_BY_CODE.set(code, c.name);
  COUNTRY_CODE_BY_NAME_LOWER.set(c.name.toLowerCase(), code);
  ALIAS_ENTRIES.push({ alias: c.name, code, name: c.name });
}
for (const [alias, codeRaw] of EXTRA_WTO_COUNTRY_ALIASES) {
  const code = codeRaw.toUpperCase();
  const canonical = COUNTRY_BY_CODE.get(code) || alias;
  COUNTRY_CODE_BY_NAME_LOWER.set(alias.toLowerCase(), code);
  ALIAS_ENTRIES.push({ alias, code, name: canonical });
}

// Sort longest-first so e.g. "Bosnia and Herzegovina" and "South Africa" match before shorter substrings.
const SORTED_ALIASES = ALIAS_ENTRIES
  .filter(e => e.alias.length >= 2)
  .sort((a, b) => b.alias.length - a.alias.length);

const ALIAS_TO_CANONICAL = new Map<string, { code: string; name: string }>();
for (const entry of SORTED_ALIASES) {
  const key = entry.alias.toLowerCase();
  if (!ALIAS_TO_CANONICAL.has(key)) {
    ALIAS_TO_CANONICAL.set(key, { code: entry.code, name: entry.name });
  }
}

function escapeRegex(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

const COUNTRY_NAME_REGEX = new RegExp(
  `\\b(${SORTED_ALIASES.map(e => escapeRegex(e.alias)).join('|')})\\b`,
  'gi'
);

const ORIGIN_CLAUSE_REGEX =
  /(?:originating\s+from|exported\s+from|imported\s+from|imports?\s+from|consignments?\s+from|shipments?\s+from|products?\s+from|produced\s+in|ban\s+on\b[^.;]{0,140}\bfrom|restrictions?\s+on\b[^.;]{0,140}\bfrom|\bfrom)\s+([^.;]{2,180})/gi;

const CLAUSE_STOP_REGEX = /\b(?:to|into|towards?|until|since|effective|under|pursuant|following|due\s+to|in\s+compliance|in\s+addition)\b/i;

export function resolveCountryCode(raw?: string | null): string {
  const s = (raw || '').trim();
  if (!s) return '';
  const upper = s.toUpperCase();
  if (upper.length === 2 && COUNTRY_BY_CODE.has(upper)) return upper;
  return COUNTRY_CODE_BY_NAME_LOWER.get(s.toLowerCase()) || '';
}

export function resolveCountryDisplayName(raw?: string | null): string {
  const s = (raw || '').trim();
  if (!s) return '';
  const code = resolveCountryCode(s);
  if (code && COUNTRY_BY_CODE.has(code)) return COUNTRY_BY_CODE.get(code)!;
  return s;
}

export function parseAdvisoryPublishedMs(raw?: string | null): number {
  const s = (raw || '').trim();
  if (!s) return 0;
  const parsed = Date.parse(s);
  return Number.isNaN(parsed) ? 0 : parsed;
}

/**
 * Canonical dedupe + newest-first sort (undated last) mirroring backend advisory_eping_service.go.
 */
export function sortAndDedupeAdvisories(advisories: ComplianceAdvisory[] | null | undefined): ComplianceAdvisory[] {
  if (!advisories?.length) return [];
  const seen = new Set<string>();
  const unique: ComplianceAdvisory[] = [];
  for (const adv of advisories) {
    if (!adv) continue;
    const key = (adv.document_symbol || adv.id || '').trim().toUpperCase();
    if (key && seen.has(key)) continue;
    if (key) seen.add(key);
    unique.push(adv);
  }
  return unique.sort((a, b) => {
    const ta = parseAdvisoryPublishedMs(a.published_date);
    const tb = parseAdvisoryPublishedMs(b.published_date);
    if (ta !== tb) return tb - ta;
    const sa = (a.document_symbol || a.id || '').trim().toUpperCase();
    const sb = (b.document_symbol || b.id || '').trim().toUpperCase();
    return sb.localeCompare(sa);
  });
}

/**
 * Extracts explicit origin countries targeted by a WTO notice title/summary,
 * strictly excluding the notifying destination country itself.
 */
export function detectAffectedOriginCountries(
  adv: ComplianceAdvisory,
  destinationRaw?: string | null
): string[] {
  const destCode = resolveCountryCode(adv.country_iso || destinationRaw || adv.country_name);
  const text = `${adv.title || ''}. ${adv.summary || ''}`;
  const foundCodes = new Set<string>();
  const names: string[] = [];

  ORIGIN_CLAUSE_REGEX.lastIndex = 0;
  let clauseMatch: RegExpExecArray | null;
  while ((clauseMatch = ORIGIN_CLAUSE_REGEX.exec(text)) !== null) {
    let clause = clauseMatch[1] || '';
    const stopIdx = clause.search(CLAUSE_STOP_REGEX);
    if (stopIdx >= 0) {
      clause = clause.slice(0, stopIdx);
    }
    if (!clause.trim()) continue;

    COUNTRY_NAME_REGEX.lastIndex = 0;
    let countryMatch: RegExpExecArray | null;
    while ((countryMatch = COUNTRY_NAME_REGEX.exec(clause)) !== null) {
      const token = (countryMatch[1] || '').toLowerCase();
      const canonical = ALIAS_TO_CANONICAL.get(token);
      if (!canonical) continue;
      if (destCode && canonical.code === destCode) continue;
      // Avoid 2-letter uppercase tokens unless truly uppercase (prevents matching words like "in" or "is" or "us")
      if (countryMatch[1].length <= 3 && countryMatch[1] !== countryMatch[1].toUpperCase()) {
        continue;
      }
      if (!foundCodes.has(canonical.code)) {
        foundCodes.add(canonical.code);
        names.push(canonical.name);
      }
    }
  }
  return names;
}

export function classifyWtoAdvisory(
  adv: ComplianceAdvisory,
  originRaw?: string | null,
  destinationRaw?: string | null
): WtoNoticeView {
  const affectedCountries = detectAffectedOriginCountries(adv, destinationRaw);
  const originCode = resolveCountryCode(originRaw);
  let scope: WtoOriginScope = 'general';

  if (affectedCountries.length > 0) {
    const affectedCodes = new Set(affectedCountries.map(c => resolveCountryCode(c)).filter(Boolean));
    scope = originCode && affectedCodes.has(originCode) ? 'match' : 'other_origin';
  }

  return {
    advisory: adv,
    affectedCountries,
    scope,
    isOtherOrigin: scope === 'other_origin',
    publishedMs: parseAdvisoryPublishedMs(adv.published_date)
  };
}

/**
 * Returns HS-chapter-aware exporter action guidance instead of repeating "Phytosanitary"
 * on live animals, meat, processed foods, or industrial goods.
 */
export function getWtoExporterGuidance(
  adv: ComplianceAdvisory,
  hsCodeRaw?: string | null,
  destinationLabel?: string | null
): string {
  const dest = adv.country_name || destinationLabel || adv.country_iso || 'the destination country';
  const area = (adv.area || '').toUpperCase();
  const hsDigits = String(hsCodeRaw || '').replace(/\D/g, '');
  const chapter = hsDigits.length >= 2 ? parseInt(hsDigits.slice(0, 2), 10) : NaN;

  if (area === 'TBT') {
    return `Review updated product labeling, technical standards, or conformity certificates required by ${dest} before shipment. Advisory only — does not block pipeline advancement.`;
  }

  if (area === 'SPS') {
    if (chapter === 1) {
      return `Verify official veterinary health certificate, quarantine rules, disease-free status, and live-animal import permit for ${dest} before dispatch. Advisory only — does not block pipeline advancement.`;
    }
    if (!Number.isNaN(chapter) && chapter >= 2 && chapter <= 5) {
      return `Verify official veterinary/health certificate, cold-chain controls, residue limits, and applicable halal/import permits for ${dest} before dispatch. Advisory only — does not block pipeline advancement.`;
    }
    if (!Number.isNaN(chapter) && chapter >= 6 && chapter <= 14) {
      return `Verify phytosanitary certificate, maximum residue limits (MRL), and pest-free import requirements for ${dest} before dispatch. Advisory only — does not block pipeline advancement.`;
    }
    if (!Number.isNaN(chapter) && chapter >= 15 && chapter <= 24) {
      return `Verify food safety standards, additive/MRL limits, shelf-life labeling, and health certificate for ${dest} before dispatch. Advisory only — does not block pipeline advancement.`;
    }
    return `Verify SPS health & safety certificates, lab test limits, and import conditions for ${dest} before dispatch. Advisory only — does not block pipeline advancement.`;
  }

  return `Review updated regulatory import requirements published by ${dest} before dispatch. Advisory only — does not block pipeline advancement.`;
}
