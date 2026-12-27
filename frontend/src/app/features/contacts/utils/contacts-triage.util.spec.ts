import { describe, expect, it } from 'vitest';
import type { Lead } from '../../../core/models/lead.interface';
import {
  buildCountryLookup,
  buildKybAuditDetails,
  buildMailtoHref,
  buildWhatsAppUrl,
  computePeriodFacets,
  computeReadinessSegments,
  computeRoleAndCountryFacets,
  computeTriageCounts,
  filterAndSortLeads,
  formatBlockersLine,
  formatLeadActivityShort,
  getEntityInitials,
  getLeadBlockers,
  getLeadScreeningMeta,
  getLeadTrustMeta,
  isDealClosed,
  resolveCountryDisplay,
  resolveOsintPulse,
  summarizeLeadDeals,
} from './contacts-triage.util';

const SAMPLE_COUNTRIES = [
  { code: 'US', flag: '🇺🇸', name: 'United States', tax: 'EIN' },
  { code: 'GB', flag: '🇬🇧', name: 'United Kingdom', tax: 'VAT' },
  { code: 'AE', flag: '🇦🇪', name: 'United Arab Emirates', tax: 'TRN' },
];

function makeLead(overrides: Partial<Lead>): Lead {
  return {
    id: 1,
    firm_id: 1,
    user_id: 1,
    organization_name: 'Alpha Grain Exporters LLC',
    contact_name: 'Robert Chen',
    mobile_no: '+1 555-019-9234',
    email: 'r.chen@alphagrain.com',
    buyer_country: 'US',
    buyer_address: '1200 Smith St, Houston, TX',
    tax_id: '790305589',
    current_platform: 'Car Trade',
    lead_role: 'Importer',
    status: 'verified',
    sanctions_status: 'CLEAR',
    products: [],
    platform_history: [],
    scos: [],
    ...overrides,
  };
}

describe('contacts-triage.util', () => {
  const lookup = buildCountryLookup(SAMPLE_COUNTRIES);

  it('resolves both ISO codes and full country names cleanly', () => {
    expect(resolveCountryDisplay('US', lookup)?.name).toBe('United States');
    expect(resolveCountryDisplay('United Arab Emirates', lookup)?.code).toBe('AE');
    expect(resolveCountryDisplay('', lookup)).toBeNull();
    expect(getEntityInitials({ organization_name: 'Alpha Grain Exporters LLC', contact_name: 'Robert' })).toBe('AG');
  });

  it('keeps multi-currency totals separate instead of falsely summing USD and EUR', () => {
    const lead = makeLead({
      products: [
        { id: 1, lead_id: 1, product_name: 'Live Goats', estimated_qty: 200, target_price: 180, target_currency: 'USD', pipeline_stage: 5 },
        { id: 2, lead_id: 1, product_name: 'Sunflower Oil', estimated_qty: 40, target_price: 1050, target_currency: 'EUR', pipeline_stage: 3 },
        { id: 3, lead_id: 1, product_name: 'Arabian Horses', estimated_qty: 10, target_price: 5800, target_currency: 'USD', pipeline_stage: 6 },
      ] as any,
    });
    const sum = summarizeLeadDeals(lead);
    expect(sum.dealCount).toBe(3);
    expect(sum.formattedPipeline).toBe('USD 94k + EUR 42k');
    expect(sum.commoditySummary).toBe('Live Goats, Sunflower Oil +1');
    expect(sum.hasActiveShipment).toBe(true);
  });

  it('flags missing TRN / address blockers and computes triage counts accurately', () => {
    const clearLead = makeLead({ id: 1 });
    const blockedLead = makeLead({
      id: 2,
      organization_name: 'Global Food UK Ltd',
      buyer_country: 'GB',
      status: 'potential',
      sanctions_status: 'UNSCREENED',
      tax_id: '',
      buyer_address: '',
      products: [{ id: 10, lead_id: 2, product_name: 'Steel Coils', pipeline_stage: 4 }] as any,
    });

    expect(getLeadBlockers(clearLead)).toEqual([]);
    expect(getLeadBlockers(blockedLead).map((b) => b.shortLabel)).toEqual(['Missing TRN', 'Missing Addr']);
    expect(getLeadTrustMeta(blockedLead).pillLabel).toBe('Docs Due');

    const ofacClearMissingDocs = makeLead({ id: 3, tax_id: '', buyer_address: '123 St' });
    expect(getLeadTrustMeta(ofacClearMissingDocs)).toMatchObject({
      isVerified: false,
      needsAction: true,
      pillLabel: 'Docs Due',
      dossierPill: 'OFAC Clear · Docs Due',
      tone: 'warn',
    });

    const counts = computeTriageCounts([clearLead, blockedLead]);
    expect(counts).toEqual({ all: 2, verified: 1, actionNeeded: 1, activeShipments: 1 });

    const onlyAction = filterAndSortLeads(
      [clearLead, blockedLead],
      { tab: 'action', query: 'steel', role: '', country: 'GB', sortKey: 'entity', sortDir: 'asc' },
      lookup
    );
    expect(onlyAction.map((l) => l.id)).toEqual([2]);
  });

  it('builds safe Mail and WhatsApp links', () => {
    expect(buildMailtoHref(' ops@alpha.com ')).toBe('mailto:ops@alpha.com');
    expect(buildMailtoHref('')).toBeNull();
    expect(buildWhatsAppUrl('+1 (555) 019-9234')).toBe('https://wa.me/15550199234');
    expect(buildWhatsAppUrl('123')).toBeNull();
  });

  it('formats full multi-blocker line and resolves OSINT pulse without faking Clear', () => {
    const blocked = makeLead({ tax_id: '', buyer_address: '' });
    expect(formatBlockersLine(getLeadBlockers(blocked))).toBe('Missing TRN · Addr');
    expect(resolveOsintPulse(null)).toEqual({ label: 'Not Checked', tone: 'muted' });
    expect(resolveOsintPulse({ osint_result: { status: 'UNAVAILABLE', risk: 'UNKNOWN' } })).toEqual({
      label: 'Unavailable',
      tone: 'warn',
    });
    expect(resolveOsintPulse({ buyer: { osint_result: { status: 'ALERT', risk: 'HIGH' } } })).toEqual({
      label: 'Alert (HIGH)',
      tone: 'bad',
    });
    expect(resolveOsintPulse({ osint_result: { status: 'CLEAR', risk: 'LOW' } })).toEqual({
      label: 'Clear',
      tone: 'ok',
    });

    const telemetry = computeReadinessSegments(
      makeLead({ tax_id: '', buyer_address: '' }),
      { osint_result: { status: 'CLEAR', risk: 'LOW' } }
    );
    expect(telemetry.score).toBe(2);
    expect(telemetry.total).toBe(4);
    expect(telemetry.segments.map((s) => s.label)).toEqual([
      'OFAC Clear',
      'OSINT Clear',
      'TRN Missing',
      'Address Missing',
    ]);
  });

  it('separates active deals from completed/closed deals accurately', () => {
    const lead = makeLead({
      products: [
        { id: 1, lead_id: 1, product_name: 'Arabian Horses', pipeline_stage: 5 },
        { id: 2, lead_id: 1, product_name: 'Sunflower Oil', pipeline_stage: 3 },
        { id: 3, lead_id: 1, product_name: 'Goats', pipeline_stage: 8 },
        {
          id: 4,
          lead_id: 1,
          product_name: 'Rice',
          pipeline_stage: 7,
          payment_received_at: '2026-12-01T00:00:00Z',
          export_declaration_filed: true,
        },
      ] as any,
    });
    expect(isDealClosed(lead.products[0])).toBe(false);
    expect(isDealClosed(lead.products[2])).toBe(true);
    expect(isDealClosed(lead.products[3])).toBe(true);

    const sum = summarizeLeadDeals(lead);
    expect(sum.dealCount).toBe(4);
    expect(sum.activeCount).toBe(2);
    expect(sum.closedCount).toBe(2);
    expect(sum.commoditySummary).toBe('Arabian Horses, Sunflower Oil');
  });

  it('builds plain-English KYB audit details with accurate OFAC Clear green tone', () => {
    const leadMissingTrn = makeLead({ tax_id: '', sanctions_status: 'CLEAR' });
    const audit = buildKybAuditDetails(leadMissingTrn, {
      buyer: { status: 'CLEAR', screened_at: '2026-12-16T12:00:00Z' },
      person: { entity_name: 'Robert Chen', status: 'CLEAR' },
      osint_result: { status: 'CLEAR', risk: 'LOW', gemini_summary: 'No adverse media reports found.' },
      kyb_summary: {
        kyb_tier: 'STANDARD',
        tier_reasons: [],
        country_risk: 'HIGH_RISK_TRANSIT',
        country_note: 'UAE — major re-export hub',
        email_check: { status: 'VERIFIED', domain: 'alphagrain.com', note: 'Corporate domain @alphagrain.com has live MX records' },
        tax_validation: { tax_label: 'TRN', format_status: 'MISSING', registry_name: 'UAE FTA', registry_url: 'https://tax.gov.ae' },
        ubo: { status: 'UNVERIFIED', note: 'No UBO proof uploaded yet' },
        completeness: { tax_id_present: false, address_present: true, country_present: true, phone_present: true, completeness_pct: 75 },
      },
    });

    expect(audit.ofac.badge).toBe('Clear ✓');
    expect(audit.ofac.tone).toBe('ok');
    expect(audit.ofac.detail).toContain('Robert Chen');
    expect(audit.corridor.badge).toBe('Re-Export Hub');
    expect(audit.corridor.tone).toBe('warn');
    expect(audit.corridor.detail).toContain('re-export hub');
    expect(audit.tax.linkLabel).toBe('Lookup UAE FTA');
    expect(audit.completenessPct).toBe(75);
    expect(audit.metCount).toBe(3);
    expect(audit.checklist.filter((c) => !c.met).map((c) => c.label)).toEqual(['Tax ID / TRN']);

    const cachedEdits = buildKybAuditDetails(
      makeLead({ tax_id: '123', email: 'buyer@gmail.com', sanctions_status: 'CLEAR' }),
      {
        kyb_summary: {
          kyb_tier: 'EDD',
          tier_reasons: ['Buyer uses free webmail (@gmail.com)'],
          email_check: { status: 'FREE_WEBMAIL', domain: 'gmail.com', note: 'Cached domain check status (FREE_WEBMAIL)' },
          tax_validation: { tax_label: 'TRN', format_status: 'INVALID_FORMAT' },
        },
      }
    );
    expect(cachedEdits.tierLabel).toBe('Enhanced Due Diligence (EDD)');
    expect(cachedEdits.email.detail).toContain('@gmail.com');
    expect(cachedEdits.email.detail).not.toContain('Cached domain check status');
    expect(cachedEdits.tax.actionLabel).toBe('Fix TRN');
    expect(cachedEdits.corridor.badge).toBe('Syncing…');

    const overridden = buildKybAuditDetails(makeLead({ sanctions_status: 'CLEAR', status: 'verified' }), {
      has_override: true,
      buyer: { status: 'POSSIBLE', overridden: true },
    });
    expect(overridden.ofac.badge).toBe('Cleared (Override) ✓');
    expect(overridden.ofac.tone).toBe('ok');
  });

  it('computes role and country facet options with accurate single-pass counts', () => {
    const sample = [
      makeLead({ id: 1, lead_role: 'Exporter', buyer_country: 'United States' }),
      makeLead({ id: 2, lead_role: 'Exporter', buyer_country: 'US' }),
      makeLead({ id: 3, lead_role: 'Importer', buyer_country: 'United Kingdom' }),
    ];
    const facets = computeRoleAndCountryFacets(sample, lookup);
    const exporter = facets.roles.find((r) => r.value === 'Exporter');
    const importer = facets.roles.find((r) => r.value === 'Importer');
    expect(exporter?.count).toBe(2);
    expect(importer?.count).toBe(1);
    expect(facets.countries.map((c) => `${c.value}:${c.count}`)).toEqual(['GB:1', 'US:2']);
  });

  it('computes pure watchlist screening pills independently of missing TRN or address', () => {
    const clearNoDocs = makeLead({ sanctions_status: 'CLEAR', tax_id: '', buyer_address: '' });
    expect(getLeadScreeningMeta(clearNoDocs)).toEqual({ label: '✓ Safe', tone: 'ok', rank: 3 });

    const unscreened = makeLead({ sanctions_status: 'UNSCREENED', status: 'potential', tax_id: '', buyer_address: '' });
    expect(getLeadScreeningMeta(unscreened)).toEqual({ label: 'Not Screened', tone: 'muted', rank: 2 });

    const possible = makeLead({ sanctions_status: 'POSSIBLE' });
    expect(getLeadScreeningMeta(possible)).toEqual({ label: 'Manual Review', tone: 'warn', rank: 1 });

    const hit = makeLead({ sanctions_status: 'MATCH' });
    expect(getLeadScreeningMeta(hit)).toEqual({ label: 'Sanctions Match', tone: 'bad', rank: 0 });
  });

  it('sorts newest leads and old leads with newly added deals first, and filters by month/year', () => {
    const oldLeadNoNewDeal = makeLead({
      id: 1,
      organization_name: 'Acme Old',
      created_at: '2025-03-10T10:00:00Z',
      products: [{ id: 10, lead_id: 1, product_name: 'Rice', created_at: '2025-03-12T10:00:00Z' } as any],
    });
    const oldLeadWithNewDeal = makeLead({
      id: 2,
      organization_name: 'Alpha Old Bump',
      created_at: '2025-01-05T10:00:00Z',
      products: [{ id: 20, lead_id: 2, product_name: 'Sugar', created_at: '2026-12-16T09:00:00Z' } as any],
    });
    const brandNewLead = makeLead({
      id: 3,
      organization_name: 'Zeta New',
      created_at: '2026-12-17T12:00:00Z',
    });

    const sorted = filterAndSortLeads(
      [oldLeadNoNewDeal, oldLeadWithNewDeal, brandNewLead],
      { tab: 'all', query: '', role: '', country: '', sortKey: 'recent', sortDir: 'desc' },
      lookup
    );
    expect(sorted.map((l) => l.organization_name)).toEqual([
      'Zeta New',
      'Alpha Old Bump',
      'Acme Old',
    ]);

    const facets = computePeriodFacets([oldLeadNoNewDeal, oldLeadWithNewDeal, brandNewLead], '2026');
    expect(facets.years.map((y) => `${y.value}:${y.count}`)).toEqual(['2026:2', '2025:2']);
    expect(facets.months.find((m) => m.value === '12')?.count).toBe(2);

    const dec2026 = filterAndSortLeads(
      [oldLeadNoNewDeal, oldLeadWithNewDeal, brandNewLead],
      { tab: 'all', query: '', role: '', country: '', year: '2026', month: '12', sortKey: 'recent', sortDir: 'desc' },
      lookup
    );
    expect(dec2026.map((l) => l.organization_name)).toEqual(['Zeta New', 'Alpha Old Bump']);
    expect(formatLeadActivityShort(oldLeadNoNewDeal, new Date('2026-12-18T00:00:00Z'))).toBe('Mar 2025');
  });
});
