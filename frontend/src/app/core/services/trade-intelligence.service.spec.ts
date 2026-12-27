import '@angular/compiler';
import { describe, expect, it, vi } from 'vitest';
import { of, Subject } from 'rxjs';
import {
  TradeIntelligenceService,
  applyShipmentValueToResult,
  normalizeTradeIntelKey
} from './trade-intelligence.service';

describe('TradeIntelligenceService', () => {
  it('normalizes keys across case and HS punctuation', () => {
    expect(normalizeTradeIntelKey('in', 'ae', '1006.30')).toBe('IN:AE:100630');
    expect(normalizeTradeIntelKey(' IN ', 'AE', '100630')).toBe('IN:AE:100630');
  });

  it('recalculates duty savings dynamically only for verified ad valorem rates', () => {
    const base = {
      fta: {
        name: 'India-UAE CEPA',
        certificate: 'CEPA COO',
        issuing_authority: 'DGFT',
        mfn_rate: 5,
        fta_rate: 0,
        duty_saved: 500,
        currency: 'USD',
        has_benefit: true,
        rate_source: 'wits_live' as const,
        fta_rate_source: 'wits_live' as const,
        duty_kind: 'ad_valorem' as const,
        fta_duty_kind: 'free' as const
      }
    };
    const updated = applyShipmentValueToResult(base, 120000, 'AED');
    expect(updated?.fta?.duty_saved).toBe(6000);
    expect(updated?.fta?.currency).toBe('AED');
    expect(updated?.fta?.has_benefit).toBe(true);

    const ukLive = applyShipmentValueToResult(
      { fta: { ...base.fta, rate_source: 'uk_hmrc_live', fta_rate_source: 'uk_hmrc_live' } },
      100000,
      'GBP'
    );
    expect(ukLive?.fta?.duty_saved).toBe(5000);
    expect(ukLive?.fta?.has_benefit).toBe(true);

    const caLive = applyShipmentValueToResult(
      { fta: { ...base.fta, rate_source: 'ca_cbsa_live', fta_rate_source: 'ca_cbsa_live', mfn_rate: 18, fta_rate: 0 } },
      100000,
      'CAD'
    );
    expect(caLive?.fta?.duty_saved).toBe(18000);
    expect(caLive?.fta?.has_benefit).toBe(true);

    const fallback = applyShipmentValueToResult(
      { fta: { ...base.fta, rate_source: 'estimated_fallback' } },
      120000,
      'USD'
    );
    expect(fallback?.fta?.duty_saved).toBe(0);
    expect(fallback?.fta?.has_benefit).toBe(false);

    const specific = applyShipmentValueToResult(
      { fta: { ...base.fta, rate_source: 'us_itc_live', fta_rate_source: 'us_itc_live', duty_kind: 'specific', raw_mfn_text: '1.4¢/kg' } },
      120000,
      'USD'
    );
    expect(specific?.fta?.duty_saved).toBe(0);
    expect(specific?.fta?.has_benefit).toBe(false);

    const unverified = applyShipmentValueToResult(
      { fta: { ...base.fta, fta_rate_source: 'unavailable' } },
      120000,
      'AED'
    );
    expect(unverified?.fta?.duty_saved).toBe(0);
    expect(unverified?.fta?.has_benefit).toBe(false);
  });

  it('hydrates from GET cache and does not overwrite an in-flight POST analysis', () => {
    const get$ = new Subject<any>();
    const httpMock = {
      get: vi.fn(() => get$.asObservable()),
      post: vi.fn(() =>
        of({
          fta: { name: 'Fresh CEPA', certificate: '', issuing_authority: '', mfn_rate: 5, fta_rate: 0, duty_saved: 0, currency: 'USD', has_benefit: false },
          ntm_alerts: [],
          fetched_at: '2026-12-19T01:00:00Z'
        })
      )
    };
    const svc = new TradeIntelligenceService(
      httpMock as any,
      { apiUrl: 'http://localhost:8080/api' } as any,
      { getToken: () => 'tok' } as any
    );

    svc.hydrateFromCache({ originISO: 'IN', destISO: 'AE', hsCode: '100630', shipmentValue: 100000, currency: 'USD' });
    expect(httpMock.get).toHaveBeenCalledTimes(1);
    expect(svc.getEntry('IN:AE:100630').hydrating).toBe(true);

    svc.runAnalysis({ originISO: 'IN', destISO: 'AE', hsCode: '100630', shipmentValue: 100000, currency: 'USD' });
    expect(httpMock.post).toHaveBeenCalledTimes(1);
    expect(svc.getEntry('IN:AE:100630').result?.fta?.name).toBe('Fresh CEPA');

    // Late GET response must NOT clobber newer POST result
    get$.next({ found: true, data: { fta: { name: 'Old Cache', certificate: '', issuing_authority: '', mfn_rate: 5, fta_rate: 5, duty_saved: 0, currency: 'USD', has_benefit: false } } });
    expect(svc.getEntry('IN:AE:100630').result?.fta?.name).toBe('Fresh CEPA');
  });
});
