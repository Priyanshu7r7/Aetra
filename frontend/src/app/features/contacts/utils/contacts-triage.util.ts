import type { Lead } from '../../../core/models/lead.interface';
import type { LeadProduct } from '../../../core/models/lead-product.interface';
import { describeCountryRisk } from '../../../core/utils/buyer-compliance.util';

export interface CountryMeta {
  code: string;
  flag: string;
  name: string;
  tax?: string;
}

export type TriageTab = 'all' | 'verified' | 'action' | 'shipments';
export type SortKey = 'recent' | 'entity' | 'deals' | 'status';

export interface TriageCounts {
  all: number;
  verified: number;
  actionNeeded: number;
  activeShipments: number;
}

export interface LeadBlocker {
  key: 'tax_id' | 'buyer_address';
  shortLabel: string;
  actionLabel: string;
}

export interface LeadDealSummary {
  dealCount: number;
  activeCount: number;
  closedCount: number;
  commoditySummary: string;
  formattedPipeline: string;
  hasActiveShipment: boolean;
  currencyTotals: Array<{ currency: string; total: number }>;
}

export function isDealClosed(p: Partial<LeadProduct> | null | undefined): boolean {
  if (!p) return false;
  const st = Number(p.pipeline_stage) || 1;
  return st >= 8 || (st >= 7 && Boolean(p.payment_received_at) && Boolean(p.export_declaration_filed));
}

export interface LeadTrustMeta {
  isFlagged: boolean;
  isVerified: boolean;
  needsAction: boolean;
  pillLabel: string;
  dossierPill: string;
  tone: 'ok' | 'warn' | 'bad';
  ofacLabel: string;
}

export interface LeadScreeningMeta {
  label: string;
  tone: 'ok' | 'warn' | 'bad' | 'muted';
  rank: number;
}

export interface ReadinessSegment {
  key: 'ofac' | 'osint' | 'tax_id' | 'buyer_address';
  label: string;
  tone: 'ok' | 'warn' | 'bad' | 'muted';
  focusField?: 'tax_id' | 'buyer_address';
}

export interface ReadinessTelemetry {
  score: number;
  total: number;
  segments: ReadinessSegment[];
}

export function buildCountryLookup(countries: readonly CountryMeta[]): ReadonlyMap<string, CountryMeta> {
  const map = new Map<string, CountryMeta>();
  for (const c of countries) {
    if (c.code) map.set(c.code.trim().toUpperCase(), c);
    if (c.name) map.set(c.name.trim().toLowerCase(), c);
  }
  return map;
}

export function resolveCountryDisplay(
  raw: string | undefined | null,
  lookup: ReadonlyMap<string, CountryMeta>
): CountryMeta | null {
  const cleaned = (raw || '').trim();
  if (!cleaned) return null;
  return lookup.get(cleaned.toUpperCase()) || lookup.get(cleaned.toLowerCase()) || null;
}

export function getEntityInitials(lead: Pick<Lead, 'organization_name' | 'contact_name'> | null | undefined): string {
  const name = (lead?.organization_name || lead?.contact_name || '').trim();
  if (!name) return 'TC';
  const words = name.split(/\s+/).filter(Boolean);
  if (words.length === 1) {
    return words[0].slice(0, 2).toUpperCase();
  }
  return (words[0][0] + words[1][0]).toUpperCase();
}

export function getLeadBlockers(lead: Partial<Lead> | null | undefined): LeadBlocker[] {
  if (!lead) return [];
  const blockers: LeadBlocker[] = [];
  if (!String(lead.tax_id || '').trim()) {
    blockers.push({ key: 'tax_id', shortLabel: 'Missing TRN', actionLabel: 'Add TRN / Tax ID' });
  }
  if (!String(lead.buyer_address || '').trim()) {
    blockers.push({ key: 'buyer_address', shortLabel: 'Missing Addr', actionLabel: 'Add Consignee Address' });
  }
  return blockers;
}

export function formatBlockersLine(blockers: readonly LeadBlocker[]): string {
  if (!blockers || blockers.length === 0) return '';
  if (blockers.length === 1) return blockers[0].shortLabel;
  const suffix = blockers.slice(1).map((b) => b.shortLabel.replace(/^Missing\s+/i, ''));
  return `${blockers[0].shortLabel} · ${suffix.join(' · ')}`;
}

export function resolveOsintPulse(complianceStatus: any): { label: string; tone: 'ok' | 'warn' | 'bad' | 'muted' } {
  const osint =
    complianceStatus?.osint_result ||
    complianceStatus?.buyer?.osint_result ||
    complianceStatus?.person?.osint_result ||
    null;
  if (!osint || typeof osint !== 'object') {
    return { label: 'Not Checked', tone: 'muted' };
  }
  const status = String(osint.status || '').toUpperCase();
  const risk = String(osint.risk || '').toUpperCase();
  if (status === 'ALERT' || risk === 'HIGH') {
    return { label: risk && risk !== 'UNKNOWN' ? `Alert (${risk})` : 'Alert', tone: 'bad' };
  }
  if (risk === 'MEDIUM') {
    return { label: 'Review (MED)', tone: 'warn' };
  }
  if (status === 'UNAVAILABLE' || risk === 'UNKNOWN') {
    return { label: 'Unavailable', tone: 'warn' };
  }
  if (status === 'CLEAR' || risk === 'LOW') {
    return { label: 'Clear', tone: 'ok' };
  }
  return { label: 'Not Checked', tone: 'muted' };
}

export function getLeadScreeningMeta(lead: Partial<Lead> | null | undefined): LeadScreeningMeta {
  const status = String(lead?.status || 'potential').toLowerCase();
  const sanctions = String(lead?.sanctions_status || 'UNSCREENED').toUpperCase();

  if (sanctions === 'MATCH') {
    return { label: 'Sanctions Match', tone: 'bad', rank: 0 };
  }
  if (status === 'scam' || status === 'flagged') {
    return { label: 'Flagged', tone: 'bad', rank: 0 };
  }
  if (sanctions === 'POSSIBLE') {
    return { label: 'Manual Review', tone: 'warn', rank: 1 };
  }
  if (sanctions === 'ERROR') {
    return { label: 'Retry Check', tone: 'warn', rank: 1 };
  }
  if (sanctions === 'CLEAR' || (sanctions === 'UNSCREENED' && status === 'verified')) {
    return { label: '✓ Safe', tone: 'ok', rank: 3 };
  }
  return { label: 'Not Screened', tone: 'muted', rank: 2 };
}

export function getLeadTrustMeta(lead: Partial<Lead> | null | undefined): LeadTrustMeta {
  const status = String(lead?.status || 'potential').toLowerCase();
  const sanctions = String(lead?.sanctions_status || 'UNSCREENED').toUpperCase();
  const blockers = getLeadBlockers(lead);

  if (status === 'scam' || status === 'flagged' || sanctions === 'MATCH') {
    const lbl = sanctions === 'MATCH' ? 'Sanctions Hit' : 'Flagged';
    return {
      isFlagged: true,
      isVerified: false,
      needsAction: true,
      pillLabel: lbl,
      dossierPill: lbl,
      tone: 'bad',
      ofacLabel: sanctions === 'MATCH' ? 'Match Found' : 'Flagged',
    };
  }

  if (sanctions === 'POSSIBLE' || sanctions === 'ERROR') {
    const lbl = sanctions === 'ERROR' ? 'Check Retry' : 'Review';
    return {
      isFlagged: false,
      isVerified: false,
      needsAction: true,
      pillLabel: lbl,
      dossierPill: lbl,
      tone: 'warn',
      ofacLabel: sanctions === 'ERROR' ? 'Retry Due' : 'Possible Match',
    };
  }

  const isOfacClear = sanctions === 'CLEAR' || (sanctions === 'UNSCREENED' && status === 'verified');
  if (isOfacClear && blockers.length === 0) {
    return {
      isFlagged: false,
      isVerified: true,
      needsAction: false,
      pillLabel: 'Verified',
      dossierPill: 'Verified',
      tone: 'ok',
      ofacLabel: sanctions === 'CLEAR' ? 'Clear' : 'Verified',
    };
  }

  if (isOfacClear && blockers.length > 0) {
    return {
      isFlagged: false,
      isVerified: false,
      needsAction: true,
      pillLabel: 'Docs Due',
      dossierPill: 'OFAC Clear · Docs Due',
      tone: 'warn',
      ofacLabel: sanctions === 'CLEAR' ? 'Clear' : 'Verified',
    };
  }

  return {
    isFlagged: false,
    isVerified: false,
    needsAction: true,
    pillLabel: blockers.length > 0 ? 'Docs Due' : 'Pending',
    dossierPill: blockers.length > 0 ? 'KYB Due' : 'Pending Screening',
    tone: 'warn',
    ofacLabel: 'Pending',
  };
}

export function computeReadinessSegments(
  lead: Partial<Lead> | null | undefined,
  complianceStatus: any
): ReadinessTelemetry {
  const trust = getLeadTrustMeta(lead);
  const osint = resolveOsintPulse(complianceStatus);
  const hasTax = Boolean(String(lead?.tax_id || '').trim());
  const hasAddr = Boolean(String(lead?.buyer_address || '').trim());

  const ofacSeg: ReadinessSegment = trust.isFlagged
    ? { key: 'ofac', label: trust.pillLabel, tone: 'bad' }
    : trust.ofacLabel === 'Clear' || trust.ofacLabel === 'Verified'
      ? { key: 'ofac', label: `OFAC ${trust.ofacLabel}`, tone: 'ok' }
      : trust.ofacLabel === 'Pending'
        ? { key: 'ofac', label: 'OFAC Pending', tone: 'muted' }
        : { key: 'ofac', label: trust.pillLabel, tone: 'warn' };

  const osintSeg: ReadinessSegment = {
    key: 'osint',
    label: osint.label === 'Not Checked' ? 'OSINT Unchecked' : `OSINT ${osint.label}`,
    tone: osint.tone,
  };

  const taxSeg: ReadinessSegment = hasTax
    ? { key: 'tax_id', label: 'TRN Ready', tone: 'ok' }
    : { key: 'tax_id', label: 'TRN Missing', tone: 'warn', focusField: 'tax_id' };

  const addrSeg: ReadinessSegment = hasAddr
    ? { key: 'buyer_address', label: 'Address Ready', tone: 'ok' }
    : { key: 'buyer_address', label: 'Address Missing', tone: 'warn', focusField: 'buyer_address' };

  const segments = [ofacSeg, osintSeg, taxSeg, addrSeg];
  const score = segments.filter((s) => s.tone === 'ok').length;
  return { score, total: 4, segments };
}

export function formatCompactAmount(val: number): string {
  if (val >= 1_000_000) {
    const m = val / 1_000_000;
    return `${Number.isInteger(m) ? m : m.toFixed(1)}M`;
  }
  if (val >= 1_000) {
    const k = val / 1_000;
    return `${k >= 100 || Number.isInteger(k) ? Math.round(k) : k.toFixed(1)}k`;
  }
  return String(Math.round(val));
}

export function summarizeLeadDeals(lead: Partial<Lead> | null | undefined): LeadDealSummary {
  const products: LeadProduct[] = Array.isArray(lead?.products) ? lead!.products : [];
  if (products.length === 0) {
    return {
      dealCount: 0,
      activeCount: 0,
      closedCount: 0,
      commoditySummary: 'No active deals',
      formattedPipeline: '',
      hasActiveShipment: false,
      currencyTotals: [],
    };
  }

  const byCurrency = new Map<string, number>();
  const activeNames: string[] = [];
  const closedNames: string[] = [];
  let hasActiveShipment = false;
  let activeCount = 0;
  let closedCount = 0;

  for (const p of products) {
    const closed = isDealClosed(p);
    if (closed) {
      closedCount++;
    } else {
      activeCount++;
    }
    const name = (p.product_name || '').trim();
    if (name) {
      if (closed) {
        if (!closedNames.includes(name)) closedNames.push(name);
      } else if (!activeNames.includes(name)) {
        activeNames.push(name);
      }
    }
    const stage = Number(p.pipeline_stage) || 1;
    if (!closed && stage >= 4 && stage < 7) {
      hasActiveShipment = true;
    }
    const qty = Number(p.estimated_qty) || 0;
    const price = Number(p.target_price) || 0;
    const value = qty * price;
    if (value > 0) {
      const curr = (p.target_currency || 'USD').trim().toUpperCase() || 'USD';
      byCurrency.set(curr, (byCurrency.get(curr) || 0) + value);
    }
  }

  const names = activeNames.length > 0 ? activeNames : closedNames;
  const currencyTotals = Array.from(byCurrency.entries()).map(([currency, total]) => ({ currency, total }));
  const formattedPipeline = currencyTotals
    .map((c) => `${c.currency} ${formatCompactAmount(c.total)}`)
    .join(' + ');

  let commoditySummary = 'Deals in progress';
  if (names.length === 1) {
    commoditySummary = names[0];
  } else if (names.length === 2) {
    commoditySummary = `${names[0]}, ${names[1]}`;
  } else if (names.length > 2) {
    commoditySummary = `${names[0]}, ${names[1]} +${names.length - 2}`;
  }

  return {
    dealCount: products.length,
    activeCount,
    closedCount,
    commoditySummary,
    formattedPipeline,
    hasActiveShipment,
    currencyTotals,
  };
}

export function computeTriageCounts(leads: readonly Lead[]): TriageCounts {
  let verified = 0;
  let actionNeeded = 0;
  let activeShipments = 0;

  for (const lead of leads) {
    const trust = getLeadTrustMeta(lead);
    const dealSum = summarizeLeadDeals(lead);
    if (trust.isVerified) verified++;
    if (trust.needsAction) actionNeeded++;
    if (dealSum.hasActiveShipment) activeShipments++;
  }

  return {
    all: leads.length,
    verified,
    actionNeeded,
    activeShipments,
  };
}

export interface LeadFilterOptions {
  tab: TriageTab;
  query: string;
  role: string;
  country: string;
  owner?: string;
  year?: string;
  month?: string;
  stage?: number;
  risk?: string;
  dealFilter?: string;
  sortKey: SortKey;
  sortDir: 'asc' | 'desc';
}

const SHORT_MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'] as const;
const FULL_MONTHS = [
  'January', 'February', 'March', 'April', 'May', 'June',
  'July', 'August', 'September', 'October', 'November', 'December',
] as const;

function parseDateMs(raw?: string | null): number {
  if (!raw) return 0;
  const ms = Date.parse(raw);
  return Number.isFinite(ms) ? ms : 0;
}

export function getLeadActivityDates(lead: Partial<Lead> | null | undefined): Date[] {
  if (!lead) return [];
  const timestamps: number[] = [];
  const leadCreated = parseDateMs(lead.created_at);
  if (leadCreated > 0) timestamps.push(leadCreated);

  if (Array.isArray(lead.products)) {
    for (const p of lead.products) {
      const pCreated = parseDateMs(p?.created_at);
      const pUpdated = parseDateMs(p?.updated_at);
      if (pCreated > 0) timestamps.push(pCreated);
      if (pUpdated > 0) timestamps.push(pUpdated);
    }
  }

  if (timestamps.length === 0) {
    const leadUpdated = parseDateMs(lead.updated_at);
    if (leadUpdated > 0) timestamps.push(leadUpdated);
  }
  return timestamps.map((ms) => new Date(ms));
}

export function getLeadLatestActivityMs(lead: Partial<Lead> | null | undefined): number {
  const dates = getLeadActivityDates(lead);
  let best = 0;
  for (const d of dates) {
    const ms = d.getTime();
    if (ms > best) best = ms;
  }
  return best;
}

export function formatLeadActivityShort(lead: Partial<Lead> | null | undefined, now: Date = new Date()): string {
  const ms = getLeadLatestActivityMs(lead);
  if (ms <= 0) return '';
  const d = new Date(ms);
  if (
    d.getFullYear() === now.getFullYear() &&
    d.getMonth() === now.getMonth() &&
    d.getDate() === now.getDate()
  ) {
    return 'Today';
  }
  if (d.getFullYear() === now.getFullYear()) {
    return `${SHORT_MONTHS[d.getMonth()]} ${d.getDate()}`;
  }
  return `${SHORT_MONTHS[d.getMonth()]} ${d.getFullYear()}`;
}

export function leadMatchesPeriod(
  lead: Partial<Lead> | null | undefined,
  year: string,
  month: string
): boolean {
  const y = year ? Number(year) : 0;
  const m = month ? Number(month) : 0;
  if (!y && !m) return true;
  const dates = getLeadActivityDates(lead);
  return dates.some((d) => {
    if (y && d.getFullYear() !== y) return false;
    if (m && d.getMonth() + 1 !== m) return false;
    return true;
  });
}

export function computePeriodFacets(
  leads: readonly Lead[],
  selectedYear?: string
): { years: FilterFacetOption[]; months: FilterFacetOption[] } {
  const yearCounts = new Map<number, number>();
  const monthCounts = new Map<number, number>();
  const filterY = selectedYear ? Number(selectedYear) : 0;

  for (const l of leads) {
    const dates = getLeadActivityDates(l);
    const seenYears = new Set<number>();
    const seenMonths = new Set<number>();
    for (const d of dates) {
      const yr = d.getFullYear();
      const mo = d.getMonth() + 1;
      seenYears.add(yr);
      if (!filterY || yr === filterY) {
        seenMonths.add(mo);
      }
    }
    for (const yr of seenYears) {
      yearCounts.set(yr, (yearCounts.get(yr) || 0) + 1);
    }
    for (const mo of seenMonths) {
      monthCounts.set(mo, (monthCounts.get(mo) || 0) + 1);
    }
  }

  const years: FilterFacetOption[] = Array.from(yearCounts.entries())
    .sort((a, b) => b[0] - a[0])
    .map(([yr, count]) => ({
      value: String(yr),
      label: String(yr),
      count,
    }));

  const months: FilterFacetOption[] = FULL_MONTHS.map((name, idx) => {
    const mNum = idx + 1;
    const val = String(mNum).padStart(2, '0');
    return {
      value: val,
      label: name,
      count: monthCounts.get(mNum) || 0,
    };
  });

  return { years, months };
}

export function filterAndSortLeads(
  leads: readonly Lead[],
  opts: LeadFilterOptions,
  countryLookup: ReadonlyMap<string, CountryMeta>
): Lead[] {
  const q = (opts.query || '').trim().toLowerCase();
  const roleFilter = (opts.role || '').trim().toLowerCase();
  const countryFilter = (opts.country || '').trim().toUpperCase();
  const ownerFilter = (opts.owner || '').trim();
  const yearFilter = (opts.year || '').trim();
  const monthFilter = (opts.month || '').trim();

  const filtered = leads.filter((l) => {
    const trust = getLeadTrustMeta(l);
    const deals = summarizeLeadDeals(l);

    if (opts.tab === 'verified' && !trust.isVerified) return false;
    if (opts.tab === 'action' && !trust.needsAction) return false;
    if (opts.tab === 'shipments' && !deals.hasActiveShipment) return false;

    if (roleFilter && String(l.lead_role || '').trim().toLowerCase() !== roleFilter) {
      return false;
    }

    if (ownerFilter && String(l.user_id || '') !== ownerFilter) {
      return false;
    }

    if (countryFilter) {
      const resolved = resolveCountryDisplay(l.buyer_country, countryLookup);
      const code = resolved ? resolved.code.toUpperCase() : String(l.buyer_country || '').trim().toUpperCase();
      const hasDealMarket = (l.products || []).some((p) => {
        if (isDealClosed(p)) return false;
        const pResolved = resolveCountryDisplay(p.destination_country, countryLookup);
        const pCode = pResolved ? pResolved.code.toUpperCase() : String(p.destination_country || '').trim().toUpperCase();
        return pCode === countryFilter;
      });
      if (code !== countryFilter && !hasDealMarket) return false;
    }

    if (opts.stage && opts.stage >= 1 && opts.stage <= 7) {
      const hasStageMatch = (l.products || []).some(
        (p) => !isDealClosed(p) && Number(p.pipeline_stage) === opts.stage
      );
      if (!hasStageMatch) return false;
    }

    if (opts.risk === 'flagged') {
      const sanctions = String(l.sanctions_status || '').toUpperCase();
      const dealFlagged = (l.products || []).some((p) => {
        if (isDealClosed(p)) return false;
        const oc = String(p.overall_compliance_status || '').toUpperCase();
        return oc === 'POSSIBLE' || oc === 'MATCH';
      });
      if (!trust.isFlagged && sanctions !== 'POSSIBLE' && sanctions !== 'MATCH' && !dealFlagged) {
        return false;
      }
    }

    if (opts.dealFilter === 'cost_missing') {
      const hasMissingCost = (l.products || []).some((p) => {
        if (isDealClosed(p)) return false;
        const c = p.costs;
        if (!c) return true;
        const sum =
          (Number(c.cost_of_goods) || 0) +
          (Number(c.freight_cost) || 0) +
          (Number(c.insurance_cost) || 0) +
          (Number(c.inspection_fees) || 0) +
          (Number(c.customs_fees) || 0) +
          (Number(c.bank_charges) || 0) +
          (Number(c.other_costs) || 0);
        return !(Number(c.id) > 0) && sum <= 0;
      });
      if (!hasMissingCost) return false;
    }

    if ((yearFilter || monthFilter) && !leadMatchesPeriod(l, yearFilter, monthFilter)) {
      return false;
    }

    if (q) {
      const resolvedCountry = resolveCountryDisplay(l.buyer_country, countryLookup);
      const hit =
        (l.organization_name || '').toLowerCase().includes(q) ||
        (l.contact_name || '').toLowerCase().includes(q) ||
        (l.email || '').toLowerCase().includes(q) ||
        (l.tax_id || '').toLowerCase().includes(q) ||
        (l.owner_name || '').toLowerCase().includes(q) ||
        (l.buyer_country || '').toLowerCase().includes(q) ||
        (resolvedCountry?.name || '').toLowerCase().includes(q) ||
        (resolvedCountry?.code || '').toLowerCase().includes(q) ||
        (l.products || []).some((p) => (p.product_name || '').toLowerCase().includes(q));
      if (!hit) return false;
    }

    return true;
  });

  const dir = opts.sortDir === 'asc' ? 1 : -1;
  filtered.sort((a, b) => {
    if (opts.sortKey === 'recent') {
      const diff = getLeadLatestActivityMs(a) - getLeadLatestActivityMs(b);
      if (diff !== 0) return diff * dir;
      const idDiff = (Number(a.id) || 0) - (Number(b.id) || 0);
      if (idDiff !== 0) return idDiff * dir;
    } else if (opts.sortKey === 'deals') {
      const diff = (a.products?.length || 0) - (b.products?.length || 0);
      if (diff !== 0) return diff * dir;
    } else if (opts.sortKey === 'status') {
      const diff = getLeadScreeningMeta(a).rank - getLeadScreeningMeta(b).rank;
      if (diff !== 0) return diff * dir;
    }
    const nameA = (a.organization_name || a.contact_name || '').toLowerCase();
    const nameB = (b.organization_name || b.contact_name || '').toLowerCase();
    return nameA.localeCompare(nameB) * (opts.sortKey === 'recent' ? 1 : dir);
  });

  return filtered;
}

export interface FilterFacetOption {
  value: string;
  label: string;
  prefix?: string;
  count: number;
}

const KNOWN_ROLES = ['Importer', 'Exporter', 'Broker', 'Buyer Mandate', 'Seller Mandate'] as const;

export function computeRoleAndCountryFacets(
  leads: readonly Lead[],
  countryLookup: ReadonlyMap<string, CountryMeta>
): { roles: FilterFacetOption[]; countries: FilterFacetOption[] } {
  const roleMap = new Map<string, number>();
  for (const r of KNOWN_ROLES) {
    roleMap.set(r, 0);
  }
  const countryMap = new Map<string, { meta: CountryMeta; count: number }>();

  for (const l of leads) {
    const role = String(l.lead_role || '').trim();
    if (role) {
      const canonical = KNOWN_ROLES.find((r) => r.toLowerCase() === role.toLowerCase()) || role;
      roleMap.set(canonical, (roleMap.get(canonical) || 0) + 1);
    }

    const cMeta = resolveCountryDisplay(l.buyer_country, countryLookup);
    if (cMeta) {
      const existing = countryMap.get(cMeta.code);
      if (existing) {
        existing.count += 1;
      } else {
        countryMap.set(cMeta.code, { meta: cMeta, count: 1 });
      }
    }
  }

  const roles: FilterFacetOption[] = Array.from(roleMap.entries()).map(([value, count]) => ({
    value,
    label: value,
    count,
  }));

  const countries: FilterFacetOption[] = Array.from(countryMap.values())
    .sort((a, b) => a.meta.name.localeCompare(b.meta.name))
    .map(({ meta, count }) => ({
      value: meta.code,
      label: meta.name,
      prefix: meta.flag,
      count,
    }));

  return { roles, countries };
}

export function computeOwnerFacets(leads: readonly Lead[]): FilterFacetOption[] {
  const map = new Map<string, { label: string; count: number }>();
  for (const l of leads) {
    if (!l.user_id) continue;
    const key = String(l.user_id);
    const label = (l.owner_name || '').trim() || `User #${l.user_id}`;
    const existing = map.get(key);
    if (existing) {
      existing.count += 1;
    } else {
      map.set(key, { label, count: 1 });
    }
  }
  const nameCounts = new Map<string, number>();
  for (const entry of map.values()) {
    const k = entry.label.toLowerCase();
    nameCounts.set(k, (nameCounts.get(k) || 0) + 1);
  }
  return Array.from(map.entries())
    .map(([value, entry]) => {
      const collides = (nameCounts.get(entry.label.toLowerCase()) || 0) > 1;
      return {
        value,
        label: collides ? `${entry.label} (#${value})` : entry.label,
        count: entry.count,
      };
    })
    .sort((a, b) => a.label.localeCompare(b.label));
}

export interface KybAuditRow {
  title: string;
  badge: string;
  tone: 'ok' | 'warn' | 'bad' | 'muted';
  detail: string;
  focusField?: 'tax_id' | 'buyer_address';
  actionLabel?: string;
  linkLabel?: string;
  linkUrl?: string;
}

export interface KybCompletenessCheck {
  label: string;
  met: boolean;
  focusField?: 'tax_id' | 'buyer_address';
}

export interface KybAuditDetails {
  tierLabel: string;
  tierTone: 'ok' | 'warn';
  tierReasons: string[];
  screenedAt: string | null;
  ofac: KybAuditRow;
  osint: KybAuditRow;
  email: KybAuditRow;
  corridor: KybAuditRow;
  tax: KybAuditRow;
  ubo: KybAuditRow;
  completenessPct: number;
  metCount: number;
  checklist: KybCompletenessCheck[];
}

function buildOfacAuditRow(lead: Partial<Lead> | null | undefined, complianceStatus: any): KybAuditRow {
  const leadStatus = String(lead?.status || 'potential').toLowerCase();
  const rawSanctions = String(
    complianceStatus?.buyer?.status ||
    complianceStatus?.status ||
    lead?.sanctions_status ||
    'UNSCREENED'
  ).toUpperCase();
  const personName = String(
    complianceStatus?.person?.entity_name || lead?.contact_name || ''
  ).trim();
  const personStatusRaw = String(complianceStatus?.person?.status || '').toUpperCase();
  const personNote =
    personName && personStatusRaw && personStatusRaw !== 'UNSCREENED'
      ? ` · Contact (${personName}): ${personStatusRaw === 'CLEAR' ? 'Clear' : personStatusRaw}`
      : '';

  const isOverridden = Boolean(complianceStatus?.buyer?.overridden || complianceStatus?.has_override);

  if (leadStatus === 'scam' || leadStatus === 'flagged' || (rawSanctions === 'MATCH' && !isOverridden)) {
    return {
      title: 'OFAC & Watchlists',
      badge: rawSanctions === 'MATCH' ? 'Match Found' : 'Flagged',
      tone: 'bad',
      detail: 'Matched on global sanctions lists or flagged internally — deal creation blocked.',
    };
  }
  if ((rawSanctions === 'POSSIBLE' || rawSanctions === 'MATCH') && isOverridden) {
    return {
      title: 'OFAC & Watchlists',
      badge: 'Cleared (Override) ✓',
      tone: 'ok',
      detail: `Analyst verified false-positive override across watchlists${personNote}.`,
    };
  }
  if (rawSanctions === 'POSSIBLE') {
    return {
      title: 'OFAC & Watchlists',
      badge: 'Possible Match',
      tone: 'warn',
      detail: `Close name match requires analyst verification${personNote}.`,
    };
  }
  if (rawSanctions === 'ERROR') {
    return {
      title: 'OFAC & Watchlists',
      badge: 'Retry Needed',
      tone: 'warn',
      detail: 'Watchlist lookup failed — run Rescreen Now to refresh.',
    };
  }
  if (rawSanctions === 'CLEAR' || (rawSanctions === 'UNSCREENED' && leadStatus === 'verified')) {
    return {
      title: 'OFAC & Watchlists',
      badge: 'Clear ✓',
      tone: 'ok',
      detail: `No hits across OFAC, EU, UN & DFAT watchlists${personNote}.`,
    };
  }
  return {
    title: 'OFAC & Watchlists',
    badge: 'Not Screened',
    tone: 'muted',
    detail: 'Run Rescreen Now to check OFAC, EU, UN & DFAT sanctions lists.',
  };
}

function buildOsintAuditRow(complianceStatus: any): KybAuditRow {
  const pulse = resolveOsintPulse(complianceStatus);
  const osint =
    complianceStatus?.osint_result ||
    complianceStatus?.buyer?.osint_result ||
    complianceStatus?.person?.osint_result ||
    null;
  const summary = String(osint?.gemini_summary || '').trim();
  const headlineCount = Array.isArray(osint?.headlines) ? osint.headlines.length : 0;

  let detail = 'Click Rescreen Now to scan global news & fraud registries.';
  if (summary) {
    detail = summary;
  } else if (pulse.tone === 'ok') {
    detail = 'No adverse regulatory actions, lawsuits, or fraud news detected.';
  } else if (pulse.tone === 'bad') {
    detail = `Adverse media alert${headlineCount ? ` (${headlineCount} headline${headlineCount === 1 ? '' : 's'})` : ''} — inspect Full KYB Vault.`;
  } else if (pulse.label === 'Review (MED)') {
    detail = 'Moderate news signals found — review media headlines before granting credit.';
  } else if (pulse.label === 'Unavailable') {
    detail = String(osint?.error_reason || '').trim() || 'Live news feed temporarily unavailable — try rescreening later.';
  }

  return {
    title: 'Adverse OSINT Media',
    badge: pulse.tone === 'ok' ? 'Clear ✓' : pulse.label,
    tone: pulse.tone,
    detail,
  };
}

function buildEmailAuditRow(lead: Partial<Lead> | null | undefined, kyb: any): KybAuditRow {
  const ec = kyb?.email_check;
  const status = String(ec?.status || '').toUpperCase();
  const rawNote = String(ec?.note || '').trim();
  const note = /^Cached domain check status/i.test(rawNote) ? '' : rawNote;
  const domain = String(ec?.domain || '').trim();

  if (status === 'VERIFIED') {
    return {
      title: 'Email Domain Check',
      badge: 'Corporate Verified',
      tone: 'ok',
      detail: note || (domain ? `Live mail servers confirmed for @${domain}.` : 'Corporate email domain verified.'),
    };
  }
  if (status === 'FREE_WEBMAIL') {
    return {
      title: 'Email Domain Check',
      badge: 'Personal Webmail',
      tone: 'warn',
      detail:
        note ||
        `Uses free consumer email${domain ? ` (@${domain})` : ''} — request official Trade License & corporate domain proof.`,
    };
  }
  if (status === 'INVALID_DOMAIN') {
    return {
      title: 'Email Domain Check',
      badge: 'Unreachable Domain',
      tone: 'bad',
      detail:
        note ||
        `Email domain${domain ? ` (@${domain})` : ''} has no active MX mail server (check for typos or fraud).`,
    };
  }
  if (status === 'MISSING' || !String(lead?.email || '').trim()) {
    return {
      title: 'Email Domain Check',
      badge: 'Missing Email',
      tone: 'warn',
      detail: 'Add a corporate buyer email to verify domain ownership.',
    };
  }
  return {
    title: 'Email Domain Check',
    badge: 'Syncing…',
    tone: 'muted',
    detail: `Verifying mail server records for ${lead?.email}.`,
  };
}

function buildCorridorAuditRow(lead: Partial<Lead> | null | undefined, kyb: any): KybAuditRow {
  const view = describeCountryRisk(
    kyb?.country_risk,
    kyb?.country_note,
    kyb?.country_code || lead?.buyer_country
  );
  return {
    title: 'Country Shipping Risk',
    badge: view.badge,
    tone: view.tone,
    detail: view.detail,
  };
}

function buildTaxAuditRow(lead: Partial<Lead> | null | undefined, kyb: any): KybAuditRow {
  const tv = kyb?.tax_validation;
  const label = String(tv?.tax_label || 'Tax ID / TRN').trim();
  const status = String(tv?.format_status || '').toUpperCase();
  const note = String(tv?.format_note || '').trim();
  const regName = String(tv?.registry_name || '').trim();
  const regUrl = String(tv?.registry_url || '').trim();
  const hasTax = Boolean(String(lead?.tax_id || '').trim());

  if (status === 'VALID_FORMAT' || status === 'RECORDED' || (hasTax && !status)) {
    return {
      title: 'Tax ID & Registry',
      badge: `${label} Recorded`,
      tone: 'ok',
      detail: note || `${label} format recorded for Commercial Invoices.`,
      linkLabel: regName && regUrl ? `Verify on ${regName}` : undefined,
      linkUrl: regUrl || undefined,
    };
  }
  if (status === 'INVALID_FORMAT') {
    return {
      title: 'Tax ID & Registry',
      badge: `Check ${label} Format`,
      tone: 'warn',
      detail: note || `${label} format looks unusual — double-check against registration certificate.`,
      focusField: 'tax_id',
      actionLabel: `Fix ${label}`,
      linkLabel: regName && regUrl ? `Verify on ${regName}` : undefined,
      linkUrl: regUrl || undefined,
    };
  }
  return {
    title: 'Tax ID & Registry',
    badge: `${label} Missing`,
    tone: 'warn',
    detail: 'Required on Commercial Invoices, Packing Lists, and customs filings.',
    focusField: 'tax_id',
    actionLabel: `+ Add ${label}`,
    linkLabel: regName && regUrl ? `Lookup ${regName}` : undefined,
    linkUrl: regUrl || undefined,
  };
}

function buildUboAuditRow(kyb: any): KybAuditRow {
  const ubo = kyb?.ubo;
  const status = String(ubo?.status || '').toUpperCase();
  const note = String(ubo?.note || '').trim();
  const ownerName = String(ubo?.owner_name || '').trim();
  const pct = Number(ubo?.ownership_pct) || 0;

  if (status === 'MATCH_FOUND') {
    return {
      title: 'Beneficial Owner (UBO)',
      badge: 'Owner Watchlist Hit',
      tone: 'bad',
      detail: note || 'Beneficial owner flagged during OFAC 50% ownership check.',
    };
  }
  if (status === 'DECLARED_VERIFIED') {
    return {
      title: 'Beneficial Owner (UBO)',
      badge: 'Verified ✓',
      tone: 'ok',
      detail: ownerName ? `${ownerName}${pct > 0 ? ` (${pct}%)` : ''} verified in KYB Vault.` : note || 'UBO proof verified.',
    };
  }
  return {
    title: 'Beneficial Owner (UBO)',
    badge: 'Not Uploaded',
    tone: 'muted',
    detail: note || 'Optional for TT Advance; recommended when offering L/C, DP, or DA credit.',
  };
}

export function buildKybAuditDetails(
  lead: Partial<Lead> | null | undefined,
  complianceStatus: any
): KybAuditDetails {
  const kyb = complianceStatus?.kyb_summary || null;
  const tierRaw = String(kyb?.kyb_tier || 'STANDARD').toUpperCase();
  const reasons: string[] = Array.isArray(kyb?.tier_reasons)
    ? kyb.tier_reasons.map((r: any) => String(r).trim()).filter(Boolean)
    : [];

  const comp = kyb?.completeness;
  const taxMet = typeof comp?.tax_id_present === 'boolean' ? comp.tax_id_present : Boolean(String(lead?.tax_id || '').trim());
  const addrMet = typeof comp?.address_present === 'boolean' ? comp.address_present : Boolean(String(lead?.buyer_address || '').trim());
  const countryMet = typeof comp?.country_present === 'boolean' ? comp.country_present : Boolean(String(lead?.buyer_country || '').trim());
  const phoneMet = typeof comp?.phone_present === 'boolean'
    ? comp.phone_present
    : Boolean(String(lead?.mobile_no || lead?.phone_no || '').trim());

  const checklist: KybCompletenessCheck[] = [
    { label: 'Tax ID / TRN', met: taxMet, focusField: 'tax_id' },
    { label: 'Address', met: addrMet, focusField: 'buyer_address' },
    { label: 'Country', met: countryMet },
    { label: 'Phone', met: phoneMet },
  ];
  const metCount = checklist.filter((c) => c.met).length;
  const completenessPct = typeof comp?.completeness_pct === 'number' ? comp.completeness_pct : Math.round((metCount / 4) * 100);

  return {
    tierLabel: tierRaw === 'EDD' ? 'Enhanced Due Diligence (EDD)' : 'Standard KYB',
    tierTone: tierRaw === 'EDD' ? 'warn' : 'ok',
    tierReasons: reasons,
    screenedAt: complianceStatus?.screened_at || complianceStatus?.buyer?.screened_at || kyb?.checked_at || null,
    ofac: buildOfacAuditRow(lead, complianceStatus),
    osint: buildOsintAuditRow(complianceStatus),
    email: buildEmailAuditRow(lead, kyb),
    corridor: buildCorridorAuditRow(lead, kyb),
    tax: buildTaxAuditRow(lead, kyb),
    ubo: buildUboAuditRow(kyb),
    completenessPct,
    metCount,
    checklist,
  };
}

export function buildMailtoHref(email?: string | null): string | null {
  const cleaned = (email || '').trim();
  return cleaned ? `mailto:${cleaned}` : null;
}

export function buildWhatsAppUrl(phone?: string | null): string | null {
  const digits = (phone || '').replace(/[^0-9]/g, '');
  return digits.length >= 6 ? `https://wa.me/${digits}` : null;
}
