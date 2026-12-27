import { Injectable } from '@angular/core';
import { HttpClient, HttpParams } from '@angular/common/http';
import { Observable } from 'rxjs';
import { ApiService } from './api.service';

export interface TariffBenefitResult {
  country_code: string;
  scheme_type: string;
  hsn_code: string;
  description: string;
  rate_type: 'PERCENT' | 'FIXED_PER_UQC' | 'NIL' | 'OVERRIDE' | 'NOT_FOUND';
  rate_value: number;
  cap_per_unit?: number;
  statutory_uqc: string;
  rate_label: string;
  cap_label: string;
  benefit_local: number;
  benefit_fc: number;
  cap_applied: boolean;
  match_level: 'EXACT_8_DIGIT' | 'SUBHEADING_6_DIGIT' | 'HEADING_4_DIGIT' | 'FIRM_OVERRIDE' | 'NONE';
  notification?: string;
  unit_mismatch?: boolean;
  status_note: string;
}

@Injectable({
  providedIn: 'root'
})
export class TariffLookupService {
  constructor(private http: HttpClient, private api: ApiService) {}

  lookupRoDTEP(params: {
    hs_code: string;
    qty: number;
    qty_unit: string;
    fob_local: number;
    fx_rate: number;
    country?: string;
    scheme?: string;
  }): Observable<TariffBenefitResult> {
    const httpParams = new HttpParams()
      .set('hs_code', params.hs_code)
      .set('country', params.country || 'IN')
      .set('scheme', params.scheme || 'RODTEP')
      .set('qty', String(params.qty))
      .set('qty_unit', params.qty_unit || 'KGS')
      .set('fob_local', String(params.fob_local))
      .set('fx_rate', String(params.fx_rate));
    return this.http.get<TariffBenefitResult>(`${this.api.apiUrl}/tariff/lookup`, { params: httpParams });
  }
}
