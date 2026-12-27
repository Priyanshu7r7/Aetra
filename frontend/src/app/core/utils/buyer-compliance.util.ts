export const DATASET_LABELS: Record<string, string> = {
  us_ofac_cons: 'US OFAC Consolidated',
  us_ofac_sdn: 'US OFAC SDN',
  uk_fcdo_sanctions: 'UK FCDO Sanctions',
  un_sc_consolidated: 'UN Security Council',
  eu_fsf_sanctions: 'EU Financial Sanctions',
  ca_sema_sanctions: 'Canada SEMA Sanctions',
  ch_seco_sanctions: 'Switzerland SECO Sanctions',
  ext_eu_esma_firds: 'EU ESMA FIRDS',
  ext_ru_egrul: 'Russia EGRUL Registry',
  ext_gb_coh_psc: 'UK Companies House (PSC)',
  us_trade_csl: 'US BIS / Trade CSL',
  us_sam_exclusions: 'US SAM Exclusions',
  au_dfat_sanctions: 'Australia DFAT Sanctions',
  ca_dfatd_sema_sanctions: 'Canada DFATD SEMA',
  nz_russia_sanctions: 'NZ Russia Sanctions',
  eu_esma_saris: 'EU ESMA SARIS',
  eu_fsf: 'EU Financial Sanctions',
  un_sc_sanctions: 'UN Security Council Sanctions',
  interpol_red_notices: 'INTERPOL Red Notices',
  wikidata: 'Wikidata (Public Bio — Not a Sanctions List)',
};

export interface WatchlistHitView {
  roleLabel: string;
  entity: any;
  isConfirmed: boolean;
  searchedName: string;
  matchedName: string;
  scorePct: number | null;
  explanation: string;
  guidance: string;
  verifyLabel: string;
}

export type ComplianceTone = 'ok' | 'warn' | 'bad' | 'muted';

export function rankWatchlistStatus(status: string): number {
  switch ((status || '').toUpperCase()) {
    case 'MATCH':
      return 5;
    case 'POSSIBLE':
      return 4;
    case 'ERROR':
      return 3;
    case 'CLEAR':
      return 2;
    default:
      return 1;
  }
}

export function singleEffectiveWatchlistStatus(entity: any): string {
  if (!entity?.status) return 'UNSCREENED';
  if (entity.overridden && (entity.status === 'POSSIBLE' || entity.status === 'MATCH')) {
    return 'CLEAR';
  }
  return entity.status;
}

export function worstWatchlistStatus(statuses: string[]): string {
  return statuses.reduce(
    (worst, cur) => (rankWatchlistStatus(cur) > rankWatchlistStatus(worst) ? cur : worst),
    'UNSCREENED'
  );
}

export function toneForWatchlistStatus(status: string): ComplianceTone {
  switch ((status || '').toUpperCase()) {
    case 'CLEAR':
      return 'ok';
    case 'POSSIBLE':
      return 'warn';
    case 'MATCH':
    case 'ERROR':
      return 'bad';
    default:
      return 'muted';
  }
}

export function formatWatchlistStatusLabel(status: string, overridden = false): string {
  if (overridden && (status === 'POSSIBLE' || status === 'MATCH')) return 'Overridden';
  switch ((status || '').toUpperCase()) {
    case 'CLEAR':
      return 'Passed';
    case 'POSSIBLE':
      return 'Review Hit';
    case 'MATCH':
      return 'Match Found';
    case 'ERROR':
      return 'API Error';
    default:
      return 'Unscreened';
  }
}

export function resolveEnginePillMeta(resolvedEngineMode: string): {
  label: string;
  cssClass: 'live' | 'sim' | 'err';
} {
  switch (resolvedEngineMode) {
    case 'API_ERROR':
      return { label: 'SCREENING ERROR — NOT VERIFIED', cssClass: 'err' };
    case 'LEGACY_SIMULATOR':
      return { label: 'LEGACY SIMULATOR — RE-SCREEN FOR LIVE', cssClass: 'sim' };
    case 'SIMULATOR':
      return { label: 'TEST SIMULATOR — NOT LIVE', cssClass: 'sim' };
    case 'LIVE_GOV_WATCHLISTS':
      return { label: 'LIVE GOV WATCHLISTS (8 REGIMES: US · BIS · UK · EU · UN · CA · CH · AU)', cssClass: 'live' };
    default:
      return { label: 'LIVE WATCHLISTS', cssClass: 'live' };
  }
}

export function buildWatchlistHitViews(
  candidates: Array<{ roleLabel: string; entity: any; fallbackName: string }>
): WatchlistHitView[] {
  const items: WatchlistHitView[] = [];
  for (const c of candidates) {
    const e = c.entity;
    if (!e || e.overridden || (e.status !== 'MATCH' && e.status !== 'POSSIBLE')) continue;
    const isConfirmed = e.status === 'MATCH';
    const searchedName = e.entity_name || c.fallbackName;
    const matchedName = e.matched_caption || e.triggered_alias || 'Unknown Watchlist Entry';
    const scorePct = e.score != null ? Math.round(e.score * 100) : null;
    const datasets: string[] = Array.isArray(e.matched_datasets) ? e.matched_datasets : [];
    const isWikidataOnly = datasets.length > 0 && datasets.every((d) => d === 'wikidata');

    let explanation = 'High-confidence match found on an active sanctions or enforcement watchlist.';
    if (isWikidataOnly) {
      explanation =
        'Matched only against a public Wikidata biography entry (not an OFAC/UN/EU sanctions list). Re-screen or verify if this is the same person.';
    } else if (!isConfirmed) {
      explanation =
        'Possible match flagged due to similar name, transliteration, or partial country/list overlap — not yet confirmed as the same entity.';
    }

    const guidance = isConfirmed
      ? 'Do not proceed or issue export documents until a compliance officer reviews or formally overrides this match.'
      : 'Open the official record to compare details. If this is a different company/person, click "Review & Clear Alert" to dismiss it.';

    items.push({
      roleLabel: c.roleLabel,
      entity: e,
      isConfirmed,
      searchedName,
      matchedName,
      scorePct,
      explanation,
      guidance,
      verifyLabel: e.matched_id ? 'Open Exact Watchlist Record ↗' : 'Search Watchlist Record ↗',
    });
  }
  return items;
}

export function formatDatasetLabel(raw: string): string {
  return DATASET_LABELS[raw] || raw.split('_').map((w) => w.charAt(0).toUpperCase() + w.slice(1)).join(' ');
}

export function getVerifyWatchlistRecordUrl(entity: any): string {
  const id = entity?.matched_id || '';
  if (id.startsWith('us_ofac_sdn:')) return 'https://sanctionssearch.ofac.treas.gov/';
  if (id.startsWith('us_trade_csl:')) return 'https://www.trade.gov/consolidated-screening-list';
  if (id.startsWith('uk_fcdo_sanctions:')) return 'https://sanctionssearchapp.ofsi.hmtreasury.gov.uk/';
  if (id.startsWith('un_sc_consolidated:')) return 'https://www.un.org/securitycouncil/content/un-sc-consolidated-list';
  if (id.startsWith('eu_fsf_sanctions:')) return 'https://www.sanctionsmap.eu/';
  if (id.startsWith('ca_sema_sanctions:')) return 'https://www.international.gc.ca/world-monde/international_relations-relations_internationales/sanctions/consolidated-consolide.aspx?lang=eng';
  if (id.startsWith('ch_seco_sanctions:')) return 'https://www.sesam.search.admin.ch/sesam-search-web/pages/search.xhtml?lang=en';
  if (id.startsWith('au_dfat_sanctions:')) return 'https://www.dfat.gov.au/international-relations/security/sanctions/consolidated-list';
  if (id) return 'https://www.opensanctions.org/entities/' + id;
  return 'https://www.opensanctions.org/search/?q=' + encodeURIComponent(entity?.matched_caption || entity?.triggered_alias || '');
}

export function formatCountryList(codes: string[]): string {
  if (!codes?.length) return '';
  try {
    const displayNames = new Intl.DisplayNames(['en'], { type: 'region' });
    return codes.map((c) => (c.length === 2 ? displayNames.of(c.toUpperCase()) || c.toUpperCase() : c)).join(', ');
  } catch {
    return codes.map((c) => c.toUpperCase()).join(', ');
  }
}

export function extractHostname(url: string): string {
  if (!url) return '';
  try {
    return new URL(url).hostname.replace(/^www\./, '');
  } catch {
    return '';
  }
}

export function describeCountryRisk(
  riskRaw?: string | null,
  noteRaw?: string | null,
  countryCodeRaw?: string | null
): { badge: string; tone: ComplianceTone; detail: string } {
  const risk = String(riskRaw || '').trim().toUpperCase();
  const note = String(noteRaw || '').trim();
  const code = String(countryCodeRaw || '').trim().toUpperCase();

  let countryName = '';
  const dashIdx = note.indexOf('—');
  if (dashIdx > 0) {
    countryName = note.slice(0, dashIdx).trim();
  }
  if (!countryName && code.length === 2) {
    try {
      countryName = new Intl.DisplayNames(['en'], { type: 'region' }).of(code) || code;
    } catch {
      countryName = code;
    }
  }

  if (risk === 'SANCTIONED') {
    return {
      badge: 'Restricted / Blocked',
      tone: 'bad',
      detail: `${countryName || 'This country'} has strict trade embargoes — shipping is usually blocked or needs a special government export license.`,
    };
  }

  if (risk === 'HIGH_RISK_TRANSIT') {
    return {
      badge: 'Re-Export Hub',
      tone: 'warn',
      detail: `${countryName || 'This country'} is a major global re-export hub — trading is allowed; keep final buyer & destination details ready if a bank asks.`,
    };
  }

  if (risk === 'LOW') {
    return {
      badge: 'Low Risk',
      tone: 'ok',
      detail: 'Normal trade destination — no special banking or export-routing restrictions.',
    };
  }

  if (code) {
    return {
      badge: 'Syncing…',
      tone: 'muted',
      detail: 'Checking destination & banking rules for this country.',
    };
  }

  return {
    badge: 'Low Risk',
    tone: 'muted',
    detail: 'Set buyer country to check destination & banking rules.',
  };
}
