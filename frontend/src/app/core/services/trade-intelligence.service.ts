import { Injectable, signal } from '@angular/core';
import { HttpClient, HttpHeaders, HttpParams } from '@angular/common/http';
import { AuthService } from './auth.service';
import { ApiService } from './api.service';

export type TariffRateSource =
  | 'uk_hmrc_live'
  | 'us_itc_live'
  | 'ca_cbsa_live'
  | 'eu_taric_local'
  | 'simplyduty_api'
  | 'wto_live'
  | 'wits_live'
  | 'estimated_fallback'
  | 'unavailable';

export type TariffDutyKind =
  | 'ad_valorem'
  | 'free'
  | 'specific'
  | 'compound'
  | 'unknown';

export interface TariffCandidate {
  code: string;
  display_code: string;
  description: string;
  language: string;
  raw_mfn_text?: string;
  duty_kind?: string;
  mfn_rate?: number | null;
  source: string;
}

export interface FTADetail {
  name: string;
  certificate: string;
  issuing_authority: string;
  mfn_rate: number;
  fta_rate: number;
  vat_rate?: number | null;
  vat_source?: string;
  vat_name?: string;
  vat_note?: string;
  vat_year?: number;
  duty_saved: number;
  currency: string;
  has_benefit: boolean;
  rate_source?: TariffRateSource;
  fta_rate_source?: TariffRateSource;
  source_label?: string;
  national_hs_code?: string;
  raw_mfn_text?: string;
  raw_fta_text?: string;
  duty_kind?: TariffDutyKind;
  fta_duty_kind?: TariffDutyKind;
  program_matched?: string;
  tariff_footnotes?: string[];
  hs_candidates?: TariffCandidate[];
}

export interface TradeRemedyAdvisory {
  category: string;
  severity: string;
  title: string;
  detail: string;
  source?: string;
}

export interface TradeIntelExternalLinks {
  itc_roo_url?: string;
  eu_access2markets_url?: string;
}

export interface NTMAlert {
  code: string;
  type: string;
  description: string;
  severity: 'high' | 'medium' | 'low';
  source?: 'wto_qr' | 'wto_eping' | 'ai_advisory' | string;
  official_url?: string;
  published_at?: string;
  flow?: 'import' | 'export' | string;
  match_level?: 'hs6' | 'hs4' | string;
  symbol?: string;
}

export interface MarketIntelligence {
  total_imports_usd: number;
  origin_market_share_pct: number;
  yoy_growth_pct: number;
  opportunity_label: string;
  source?: 'un_comtrade_live' | 'ai_estimate' | string;
  data_year?: number;
}

export interface TradeIntelligenceResult {
  fta?: FTADetail;
  ntm_alerts?: NTMAlert[];
  market_intelligence?: MarketIntelligence;
  remedy_advisories?: TradeRemedyAdvisory[];
  links?: TradeIntelExternalLinks;
  data_year?: number;
  disclaimer?: string;
  from_cache?: boolean;
  fetched_at?: string;
  expires_at?: string;
}

export interface TradeIntelligenceCacheResponse {
  found: boolean;
  data?: TradeIntelligenceResult;
  fetched_at?: string;
  expires_at?: string;
}

export interface TradeIntelRequestParams {
  originISO: string;
  destISO: string;
  hsCode: string;
  shipmentValue: number;
  currency: string;
  jwtToken?: string;
}

export interface TradeIntelEntry {
  key: string;
  result: TradeIntelligenceResult | null;
  loading: boolean;
  hydrating: boolean;
  hydrated: boolean;
  error: string | null;
  fetchedAt: string | null;
  expiresAt: string | null;
}

export function normalizeTradeIntelKey(originISO: string, destISO: string, hsCode: string): string {
  const o = (originISO || '').trim().toUpperCase();
  const d = (destISO || '').trim().toUpperCase();
  const rawHs = String(hsCode || '').trim();
  const hs = rawHs.replace(/\D/g, '') || rawHs.toUpperCase();
  return `${o}:${d}:${hs}`;
}

function isAuthoritativeSource(src?: string): boolean {
  return src === 'uk_hmrc_live' || src === 'us_itc_live' || src === 'ca_cbsa_live' || src === 'eu_taric_local' || src === 'wto_live' || src === 'wits_live';
}

function isAdValoremOrFree(kind?: string): boolean {
  return !kind || kind === 'ad_valorem' || kind === 'free';
}

export function applyShipmentValueToResult(
  result: TradeIntelligenceResult | null,
  shipmentValue: number,
  currency: string
): TradeIntelligenceResult | null {
  if (!result) return null;
  if (!result.fta) return result;
  if (
    !isAuthoritativeSource(result.fta.rate_source) ||
    !isAuthoritativeSource(result.fta.fta_rate_source) ||
    !isAdValoremOrFree(result.fta.duty_kind) ||
    !isAdValoremOrFree(result.fta.fta_duty_kind)
  ) {
    return {
      ...result,
      fta: {
        ...result.fta,
        duty_saved: 0,
        has_benefit: false,
        currency: (currency || 'USD').toUpperCase()
      }
    };
  }
  const mfn = result.fta.mfn_rate || 0;
  const fta = result.fta.fta_rate || 0;
  const val = shipmentValue || 0;
  const dutySaved = mfn > fta ? val * ((mfn - fta) / 100) : 0;
  return {
    ...result,
    fta: {
      ...result.fta,
      duty_saved: dutySaved,
      has_benefit: dutySaved > 0,
      currency: (currency || 'USD').toUpperCase()
    }
  };
}

export function emptyTradeIntelEntry(key: string): TradeIntelEntry {
  return {
    key,
    result: null,
    loading: false,
    hydrating: false,
    hydrated: false,
    error: null,
    fetchedAt: null,
    expiresAt: null
  };
}

@Injectable({
  providedIn: 'root'
})
export class TradeIntelligenceService {
  readonly entries = signal<Readonly<Record<string, TradeIntelEntry>>>({});
  private inflightHydrations = new Set<string>();
  private inflightAnalyses = new Set<string>();
  private analysisSeq = new Map<string, number>();

  constructor(
    private http: HttpClient,
    private api: ApiService,
    private authService: AuthService
  ) {}

  getEntry(key: string): TradeIntelEntry {
    return this.entries()[key] || emptyTradeIntelEntry(key);
  }

  invalidateKey(key: string): void {
    if (!key) return;
    this.inflightHydrations.delete(key);
    this.inflightAnalyses.delete(key);
    this.entries.update(prev => {
      if (!(key in prev)) return prev;
      const next = { ...prev };
      delete next[key];
      return next;
    });
  }

  private buildHeaders(explicitToken?: string): HttpHeaders {
    const token = explicitToken || this.authService.getToken() || localStorage.getItem('revoxim_auth_token') || '';
    return new HttpHeaders({ Authorization: `Bearer ${token}` });
  }

  private patchEntry(key: string, partial: Partial<TradeIntelEntry>): void {
    this.entries.update(prev => {
      const current = prev[key] || emptyTradeIntelEntry(key);
      return {
        ...prev,
        [key]: { ...current, ...partial, key }
      };
    });
  }

  /**
   * Strictly read-only cache check (memory -> PostgreSQL) via GET /api/trade-intelligence.
   * Never triggers Gemini or WITS calls; keeps UI hydrated across tabs, reloads, and devices.
   */
  hydrateFromCache(params: TradeIntelRequestParams): void {
    const key = normalizeTradeIntelKey(params.originISO, params.destISO, params.hsCode);
    if (!params.originISO || !params.destISO || !params.hsCode) return;

    const existing = this.entries()[key];
    if (existing?.loading || existing?.hydrating || this.inflightHydrations.has(key)) return;
    if (existing?.hydrated && existing.result) return;

    const startSeq = this.analysisSeq.get(key) || 0;
    this.inflightHydrations.add(key);
    this.patchEntry(key, { hydrating: true });

    const hs = String(params.hsCode).replace(/\D/g, '') || params.hsCode.trim();
    const httpParams = new HttpParams()
      .set('origin', params.originISO.trim().toUpperCase())
      .set('dest', params.destISO.trim().toUpperCase())
      .set('hs', hs)
      .set('shipment_value', String(params.shipmentValue || 0))
      .set('currency', (params.currency || 'USD').toUpperCase());

    this.http
      .get<TradeIntelligenceCacheResponse>(`${this.api.apiUrl}/trade-intelligence`, {
        headers: this.buildHeaders(params.jwtToken),
        params: httpParams
      })
      .subscribe({
        next: (resp) => {
          this.inflightHydrations.delete(key);
          // Do not overwrite if a POST analysis started or completed after this GET began
          const current = this.entries()[key];
          if (current?.loading || (this.analysisSeq.get(key) || 0) > startSeq) {
            this.patchEntry(key, { hydrating: false, hydrated: true });
            return;
          }
          if (resp?.found && resp.data) {
            this.patchEntry(key, {
              result: resp.data,
              fetchedAt: resp.fetched_at || resp.data.fetched_at || null,
              expiresAt: resp.expires_at || resp.data.expires_at || null,
              hydrating: false,
              hydrated: true,
              error: null
            });
          } else {
            this.patchEntry(key, { hydrating: false, hydrated: true });
          }
        },
        error: () => {
          this.inflightHydrations.delete(key);
          this.patchEntry(key, { hydrating: false, hydrated: false });
        }
      });
  }

  /**
   * Executes live analysis (or deliberate force refresh) via POST /api/trade-intelligence.
   * Lives in the root service so switching tabs never cancels or discards in-flight results.
   */
  runAnalysis(params: TradeIntelRequestParams, forceRefresh = false): void {
    const key = normalizeTradeIntelKey(params.originISO, params.destISO, params.hsCode);
    if (!params.originISO || !params.destISO || !params.hsCode) return;
    if (this.inflightAnalyses.has(key)) return;

    this.analysisSeq.set(key, (this.analysisSeq.get(key) || 0) + 1);
    this.inflightAnalyses.add(key);
    this.patchEntry(key, { loading: true, error: null });

    const hs = String(params.hsCode).replace(/\D/g, '') || params.hsCode.trim();
    const body = {
      origin_iso: params.originISO.trim().toUpperCase(),
      dest_iso: params.destISO.trim().toUpperCase(),
      hs_code: hs,
      shipment_value: params.shipmentValue || 0,
      currency: (params.currency || 'USD').toUpperCase(),
      force_refresh: forceRefresh
    };

    const url = forceRefresh
      ? `${this.api.apiUrl}/trade-intelligence?force=true`
      : `${this.api.apiUrl}/trade-intelligence`;

    this.http
      .post<TradeIntelligenceResult>(url, body, { headers: this.buildHeaders(params.jwtToken) })
      .subscribe({
        next: (data) => {
          this.inflightAnalyses.delete(key);
          this.patchEntry(key, {
            result: data,
            fetchedAt: data?.fetched_at || new Date().toISOString(),
            expiresAt: data?.expires_at || null,
            loading: false,
            hydrating: false,
            hydrated: true,
            error: null
          });
        },
        error: (err) => {
          this.inflightAnalyses.delete(key);
          this.patchEntry(key, {
            error: err?.error?.error || 'Failed to fetch Trade Intelligence. Please try again.',
            loading: false,
            hydrated: true
          });
        }
      });
  }
}
