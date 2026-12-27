import '@angular/compiler';
import { SimpleChange } from '@angular/core';
import { describe, expect, it } from 'vitest';
import { BuyerTrustRailComponent } from './buyer-trust-rail.component';

describe('BuyerTrustRailComponent', () => {
  it('displays safe verdict and 4-row proof checklist when buyer and contact clear', () => {
    const comp = new BuyerTrustRailComponent();
    comp.buyerName = 'Alpha Grain Exporters Llc';
    comp.contactName = 'Robert Chen';
    comp.buyer = { status: 'CLEAR', engine_mode: 'LIVE_OPENSANCTIONS', entity_name: 'Alpha Grain Exporters Llc', screened_at: '2026-12-09T00:00:00Z' };
    comp.person = { status: 'CLEAR', entity_name: 'Robert Chen' };
    comp.complianceStatus = {
      engine_mode: 'LIVE_OPENSANCTIONS',
      token_policy: { tokens_balance: 98, next_scan_token_cost: 1 },
      osint_result: { status: 'CLEAR', risk: 'LOW', headlines: [] },
      kyb_summary: { kyb_tier: 'STANDARD', proofs_required: false, ubo: { status: 'UNVERIFIED' } },
    };
    comp.assessment = {
      country_code: 'US',
      country_risk: 'LOW',
      email_check: { status: 'VERIFIED', domain: 'alphagrain.com' },
      completeness: { completeness_pct: 100, tax_id_present: true, address_present: true, country_present: true, phone_present: true },
      tax_validation: { format_status: 'VALID_FORMAT', tax_id: '790305589', registration_number: '' },
    };

    expect(comp.verdictTone).toBe('ok');
    expect(comp.verdictTitle).toBe('Safe to Trade — No Watchlist Matches');
    expect(comp.companyCheckLabel).toBe('Passed');
    expect(comp.personCheckLabel).toBe('Passed');
    expect(comp.newsStatusLabel).toBe('Clear');
    expect(comp.uboStatusLabel).toBe('Watchlists Clear');
    expect(comp.completenessPct).toBe(100);
    expect(comp.primaryScreenLabel).toBe('Re-Screen (1 Token)');
    expect(comp.kybTierMeta.label).toBe('Standard KYB Tier');
    expect(comp.companyCheckDetail).toContain('OFAC SDN');
    expect(comp.personCheckDetail).toContain('Robert Chen');
    expect(comp.newsDetail).toContain('0 adverse reports');
    expect(comp.uboDetail).toContain('sanctioned parent');
    expect(comp.emailDomainLabel).toBe('@alphagrain.com');
    expect(comp.emailAuditLabel).toBe('Corporate Verified');
    expect(comp.corridorLabel).toBe('Low Risk');
  });

  it('tracks dirty identifier changes and fails closed on API_ERROR', () => {
    const comp = new BuyerTrustRailComponent();
    comp.initialTaxId = '790305589';
    comp.taxIdInput = '790305589';
    comp.assessment = { tax_validation: { tax_id: '790305589', registration_number: '' } };
    expect(comp.isDirtyNumbers).toBe(false);

    comp.taxIdInput = '123456789';
    expect(comp.isDirtyNumbers).toBe(true);

    comp.buyer = { status: 'ERROR', engine_mode: 'API_ERROR', error_message: 'timeout' };
    expect(comp.resolvedEngineMode).toBe('API_ERROR');
    expect(comp.verdictTone).toBe('bad');
    expect(comp.enginePillMeta.cssClass).toBe('err');

    comp.documents = [{ id: 1, file_name: 'credit-ref.pdf' }];
    comp.ngOnChanges({ documents: new SimpleChange([], comp.documents, false) });
    expect(comp.showFilesTray).toBe(true);

    comp.toggleAuditTray();
    expect(comp.showAuditTray).toBe(true);
    expect(comp.showFilesTray).toBe(false);
    expect(comp.formatEngine('LIVE_OPENSANCTIONS')).toBe('Live Watchlists');
    expect(comp.formatTokenReceipt({ tokens_used: 1 })).toBe('-1 Token');
  });
});
