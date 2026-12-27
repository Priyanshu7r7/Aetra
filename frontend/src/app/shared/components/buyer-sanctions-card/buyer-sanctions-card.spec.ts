import '@angular/compiler';
import { describe, expect, it } from 'vitest';
import { BuyerSanctionsCardComponent } from './buyer-sanctions-card.component';

describe('BuyerSanctionsCardComponent', () => {
  it('shows fail-closed API_ERROR state and blocks verification on screening error', () => {
    const component = new BuyerSanctionsCardComponent();
    component.buyer = {
      status: 'ERROR',
      engine_mode: 'API_ERROR',
      error_message: 'opensanctions API returned status 401',
      entity_name: 'Alpha Grain Exporters Llc',
    };

    expect(component.resolvedEngineMode).toBe('API_ERROR');
    expect(component.enginePillLabel).toBe('SCREENING ERROR — NOT VERIFIED');
    expect(component.headlineText).toBe('Watchlist Screening Error — Manual Retry Needed');
    expect(component.resolvedErrorMessage).toContain('opensanctions API returned status 401');
    expect(component.recommendationLabel).toBe('Hold — API Error');
  });

  it('evaluates 3-state UBO logic and dual BUYER + PERSON watchlists with OSINT status', () => {
    const component = new BuyerSanctionsCardComponent();
    component.buyer = {
      status: 'CLEAR',
      engine_mode: 'LIVE_OPENSANCTIONS',
      entity_name: 'Alpha Grain Exporters Llc',
    };
    component.person = {
      status: 'POSSIBLE',
      score: 0.76,
      entity_name: 'Robert Chen',
    };
    component.kybSummary = {
      kyb_tier: 'EDD',
      proofs_required: true,
      ubo: { status: 'UNVERIFIED' },
    };
    component.osintResult = {
      status: 'CLEAR',
      risk: 'LOW',
      gemini_summary: 'No adverse media found.',
      headlines: [],
    };

    expect(component.resolvedEngineMode).toBe('LIVE_OPENSANCTIONS');
    expect(component.effectiveStatus).toBe('POSSIBLE');
    expect(component.uboStatus).toBe('UNVERIFIED');
    expect(component.uboDisplayText).toBe('Collect UBO / Proof');
    expect(component.osintBadgeLabel).toBe('Clear');
    expect(component.recommendationLabel).toBe('Review Advisory');

    // Standard cash-in-advance/sight buyer (proofs_required=false) stays clean without nagging
    component.kybSummary = {
      kyb_tier: 'STANDARD',
      proofs_required: false,
      ubo: { status: 'UNVERIFIED' },
    };
    component.person = { status: 'CLEAR', entity_name: 'Robert Chen' };

    expect(component.uboDisplayText).toBe('Watchlists Clear');
    expect(component.recommendationLabel).toBe('Proceed Safe');

    component.engineMode = 'LIVE_GOV_WATCHLISTS';
    expect(component.enginePillLabel).toBe('LIVE GOV WATCHLISTS (8 REGIMES: US · BIS · UK · EU · UN · CA · CH · AU)');

    component.kybSummary = {
      kyb_tier: 'STANDARD',
      proofs_required: false,
      ubo: { status: 'UNVERIFIED' },
      email_check: { status: 'VERIFIED', domain: 'alphagrain.com' },
      completeness: { completeness_pct: 75, tax_id_present: false },
      tax_validation: { format_status: 'MISSING' },
    };
    expect(component.headlineTone).toBe('ok');
    expect(component.watchlistPillLabel).toBe('Passed');
    expect(component.emailSummaryClass).toBe('ok');
    expect(component.emailSummaryLabel).toBe('@alphagrain.com · MX OK');
    expect(component.profileReadyClass).toBe('warn');
    expect(component.profileReadyLabel).toBe('Missing Tax ID');

    // Person POSSIBLE hit surfaces structured plain-English explanation, Review button, and direct entity link
    component.person = {
      status: 'POSSIBLE',
      score: 0.95,
      entity_name: 'Robert Chen',
      matched_caption: 'Robert Tan',
      matched_id: 'Q7350271',
      matched_datasets: ['wikidata'],
    };
    expect(component.hasPossibleHit).toBe(true);
    expect(component.hitEntities.length).toBe(1);
    expect(component.hitEntities[0].searchedName).toBe('Robert Chen');
    expect(component.hitEntities[0].matchedName).toBe('Robert Tan');
    expect(component.hitEntities[0].verifyLabel).toBe('Open Exact Watchlist Record ↗');
    expect(component.verifyRecordUrl(component.person)).toBe('https://www.opensanctions.org/entities/Q7350271');

    // Token policy charges 1 Token on 1st manual scan and repeat re-scans
    component.screenButtonLabel = 'Screen Buyer';
    component.buyer = { status: 'UNSCREENED', entity_name: 'Alpha Grain Exporters Llc' };
    component.person = null;
    component.tokenPolicy = { is_first_scan: true, next_scan_token_cost: 1, tokens_balance: 100 };
    expect(component.primaryScreenLabel).toBe('Screen Buyer (1 Token)');
    expect(component.isOutOfTokens).toBe(false);

    component.buyer = { status: 'CLEAR', entity_name: 'Alpha Grain Exporters Llc' };
    component.tokenPolicy = { is_first_scan: false, next_scan_token_cost: 1, tokens_balance: 99 };
    expect(component.primaryScreenLabel).toBe('Re-Screen Buyer (1 Token)');
    expect(component.isOutOfTokens).toBe(false);

    component.tokenPolicy = { is_first_scan: false, next_scan_token_cost: 1, tokens_balance: 0 };
    expect(component.isOutOfTokens).toBe(true);
  });

  it('surfaces Deal Parties (Bank, Vessel, Notify Party) and offers free shipment parties re-check when buyer is already screened', () => {
    const component = new BuyerSanctionsCardComponent();
    component.showDealFields = true;
    component.buyer = { status: 'CLEAR', engine_mode: 'LIVE_GOV_WATCHLISTS', entity_name: 'Alpha Grain Exporters Llc' };
    component.bank = { status: 'CLEAR', entity_name: 'Emirates NBD' };
    component.vessel = {
      status: 'MATCH',
      score: 0.99,
      entity_name: 'MV Dark Horizon',
      matched_caption: 'MV Dark Horizon',
      matched_id: 'un_sc_consolidated:un-vessel-9998887',
      matched_datasets: ['un_sc_consolidated'],
    };
    component.notifyParty = { status: 'UNSCREENED' };
    component.tokenPolicy = { is_first_scan: false, next_scan_token_cost: 1, tokens_balance: 0 };

    expect(component.dealPartiesEffectiveStatus).toBe('MATCH');
    expect(component.dealPartiesPillLabel).toBe('Match Found');
    expect(component.effectiveStatus).toBe('MATCH');
    expect(component.hasConfirmedHit).toBe(true);
    expect(component.hitEntities.map((h) => h.roleLabel)).toEqual(['Vessel / Carrier']);
    // Shipment parties check is FREE even when buyer tokens_balance === 0
    expect(component.primaryScreenLabel).toBe('Check Shipment Parties (Free)');
    expect(component.isOutOfTokens).toBe(false);
    expect(component.dealPartyRows.length).toBe(3);

    // Entered but unscreened shipment parties show Unscreened (not Not Set)
    component.bank = { status: 'UNSCREENED', entity_name: 'Emirates NBD' };
    component.vessel = { status: 'UNSCREENED' };
    component.notifyParty = { status: 'UNSCREENED' };
    expect(component.dealPartiesPillLabel).toBe('Unscreened');

    // Unscreened buyer on Deal Workspace still prompts initial buyer+deal token check
    component.buyer = { status: 'UNSCREENED', entity_name: 'New Corp' };
    component.tokenPolicy = { is_first_scan: true, next_scan_token_cost: 1, tokens_balance: 5 };
    expect(component.primaryScreenLabel).toBe('Screen Buyer & Deal (1 Token)');

    // Beginner-friendly section helpers + domain extraction
    expect(component.buyerIdentityRows.length).toBe(1);
    expect(component.recommendationGuidance.length).toBeGreaterThan(20);
    expect(component.extractDomain('https://www.treasury.gov/news/press-releases/jy2600')).toBe('treasury.gov');
    component.osintResult = {
      status: 'UNAVAILABLE',
      risk: 'UNKNOWN',
      headlines: ['Treasury Action'],
      source_urls: ['https://home.treasury.gov/news'],
    };
    expect(component.osintSectionLabel).toBe('Unavailable — Retry Free');
    expect(component.osintPlainSummary).toContain('Retry News Check (Free)');
  });

  it('displays honest UBO coverage badges and watchlist sync freshness / stale warnings', () => {
    const component = new BuyerSanctionsCardComponent();
    component.showDealFields = true;
    component.ofac50Enabled = false;
    component.buyer = { status: 'CLEAR', engine_mode: 'LIVE_OPENSANCTIONS', entity_name: 'Global Corp' };
    component.person = { status: 'POSSIBLE', engine_mode: 'LIVE_OPENSANCTIONS', ofac50_status: 'CLEAR', entity_name: 'Jane Doe' };
    component.bank = { status: 'CLEAR', engine_mode: 'LIVE_GOV_WATCHLISTS', entity_name: 'Test Bank' };
    component.vessel = { status: 'UNSCREENED', entity_name: 'MV Pending' };
    component.notifyParty = { status: 'CLEAR', engine_mode: 'LIVE_OPENSANCTIONS', entity_name: 'Notify Co' };

    // When OFAC_50_TRAVERSAL_ENABLED is off, clear OpenSanctions buyer honestly shows No 50% UBO
    expect(component.buyerIdentityRows[0].coverageBadge).toBe('Direct Gov Lists (No 50% UBO)');
    expect(component.buyerIdentityRows[0].coverageTone).toBe('direct');
    // When ofac50_status actually ran, it shows Gov Lists + 50% UBO
    expect(component.buyerIdentityRows[1].coverageBadge).toBe('Gov Lists + 50% UBO');
    expect(component.buyerIdentityRows[1].coverageTone).toBe('ubo');

    // When OFAC_50_TRAVERSAL_ENABLED is on, clear OpenSanctions buyer shows "(50% UBO on hits)"
    component.ofac50Enabled = true;
    expect(component.buyerIdentityRows[0].coverageBadge).toBe('Gov Lists (50% UBO on hits)');
    expect(component.buyerIdentityRows[0].coverageTone).toBe('ubo');
    // Deal parties always show local-only coverage once screened, and omit badge while unscreened
    expect(component.dealPartyRows[0].coverageBadge).toBe('Direct Gov Lists (No 50% UBO)');
    expect(component.dealPartyRows[1].coverageBadge).toBeUndefined();
    expect(component.dealPartyRows[2].coverageBadge).toBe('Direct Gov Lists (No 50% UBO)');

    component.watchlistHealth = {
      total_entries: 33565,
      oldest_synced_at: new Date(Date.now() - 2 * 3600 * 1000).toISOString(),
      is_stale: false,
      stale_sources: [],
      sources: [
        { source: 'us_ofac_sdn', label: 'US OFAC', count: 19635, is_stale: false },
        { source: 'eu_fsf_sanctions', label: 'EU FSF', count: 6443, is_stale: false },
      ],
    };
    expect(component.syncFreshnessTone).toBe('ok');
    expect(component.syncFreshnessLabel).toBe('Lists synced · 2h ago');
    expect(component.syncFreshnessTooltip).toContain('US OFAC: 19635');
    expect(component.syncFreshnessTooltip).toContain('EU FSF: 6443');

    component.watchlistHealth = {
      total_entries: 33565,
      is_stale: true,
      stale_sources: ['EU FSF'],
      sources: [
        { source: 'us_ofac_sdn', label: 'US OFAC', count: 19635, is_stale: false },
        { source: 'eu_fsf_sanctions', label: 'EU FSF', count: 6443, is_stale: true },
      ],
    };
    expect(component.syncFreshnessTone).toBe('warn');
    expect(component.syncFreshnessLabel).toBe('Stale: EU FSF — refresh overdue');
    expect(component.syncFreshnessTooltip).toContain('EU FSF: 6443 (stale)');
  });
});
