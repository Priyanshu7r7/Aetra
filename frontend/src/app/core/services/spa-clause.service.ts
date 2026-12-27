import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { ApiService } from './api.service';

export interface SpaClauseOverride {
  id?: number;
  lead_id: number;
  product_id: number;
  clause_key: string;
  clause_title: string;
  content_html: string;
  is_default?: boolean;
  created_at?: string;
  updated_at?: string;
}

@Injectable({
  providedIn: 'root'
})
export class SpaClauseService {
  private get apiUrl(): string {
    return `${this.api.apiUrl}/leads`;
  }

  constructor(private http: HttpClient, private api: ApiService) {}

  getOverrides(leadId: number, productId: number): Observable<{ [key: string]: SpaClauseOverride }> {
    return this.http.get<{ [key: string]: SpaClauseOverride }>(`${this.apiUrl}/${leadId}/products/${productId}/spa-clauses`);
  }

  upsertOverride(leadId: number, productId: number, clauseKey: string, payload: Partial<SpaClauseOverride>): Observable<SpaClauseOverride> {
    return this.http.put<SpaClauseOverride>(`${this.apiUrl}/${leadId}/products/${productId}/spa-clauses/${clauseKey}`, payload);
  }

  deleteOverride(leadId: number, productId: number, clauseKey: string): Observable<any> {
    return this.http.delete(`${this.apiUrl}/${leadId}/products/${productId}/spa-clauses/${clauseKey}`);
  }
}
