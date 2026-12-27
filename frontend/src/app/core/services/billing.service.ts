import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { ApiService } from './api.service';

export interface BillingEntitlements {
  firm_id: number;
  plan_id: number;
  plan_code: string;
  plan_name: string;
  status: string;
  billing_cycle: string;
  max_seats: number;
  is_unlimited_seats: boolean;
  active_seats: number;
  over_seat_limit: boolean;
  monthly_tokens: number;
  tokens_balance: number;
  effective_price: number;
  currency: string;
  current_period_end?: string;
  trial_ends_at?: string;
  features: string[];
  can_write: boolean;
  can_manage_billing: boolean;
}

export interface PlanRecord {
  id: number;
  code: string;
  name: string;
  price_monthly: number;
  price_yearly: number;
  currency: string;
  max_seats: number;
  is_unlimited_seats: boolean;
  monthly_screening_tokens: number;
  features_json: Record<string, boolean> | string;
  is_active: boolean;
  sort_order: number;
}

export interface TenantSubscriptionRow {
  firm_id: number;
  owner_name: string;
  owner_email: string;
  owner_role: string;
  company_name: string;
  plan_code: string;
  plan_name: string;
  status: string;
  billing_cycle: string;
  active_seats: number;
  max_seats: number;
  is_unlimited_seats: boolean;
  over_seat_limit: boolean;
  tokens_balance: number;
  monthly_tokens: number;
  effective_price: number;
  custom_max_seats?: number | null;
  custom_is_unlimited_seats?: boolean | null;
  custom_monthly_tokens?: number | null;
  custom_price?: number | null;
  feature_overrides: Record<string, boolean>;
  current_period_end?: string;
  trial_ends_at?: string;
  admin_notes: string;
}

export interface UpgradeRequestRow {
  id: number;
  firm_id: number;
  owner_name: string;
  owner_email: string;
  company_name: string;
  current_plan_code: string;
  requested_plan_code: string;
  note: string;
  status: 'OPEN' | 'APPROVED' | 'DISMISSED';
  resolved_at?: string;
  created_at: string;
}

export interface TokenTransactionRow {
  id: number;
  firm_id: number;
  delta: number;
  balance_after: number;
  reason: string;
  period_key: string;
  actor_user_id?: number;
  note: string;
  created_at: string;
}

export interface AdminAuditEventRow {
  id: number;
  actor_user_id: number;
  target_firm_id?: number;
  action: string;
  before_json: any;
  after_json: any;
  reason: string;
  client_ip: string;
  created_at: string;
}

@Injectable({ providedIn: 'root' })
export class BillingService {
  constructor(private http: HttpClient, private api: ApiService) {}

  getEntitlements(): Observable<BillingEntitlements> {
    return this.http.get<BillingEntitlements>(`${this.api.apiUrl}/billing/entitlements`);
  }

  requestUpgrade(requestedPlanCode: string, note = ''): Observable<{ routed_to: string; deduped: boolean; message: string }> {
    return this.http.post<{ routed_to: string; deduped: boolean; message: string }>(`${this.api.apiUrl}/billing/upgrade-request`, {
      requested_plan_code: requestedPlanCode,
      note
    });
  }

  listPlans(): Observable<PlanRecord[]> {
    return this.http.get<PlanRecord[]>(`${this.api.apiUrl}/admin/plans`);
  }

  updatePlan(planId: number, payload: {
    name: string;
    price_monthly: number;
    price_yearly: number;
    currency: string;
    max_seats: number;
    is_unlimited_seats: boolean;
    monthly_screening_tokens: number;
    features: Record<string, boolean>;
    is_active: boolean;
    sort_order: number;
  }): Observable<PlanRecord> {
    return this.http.put<PlanRecord>(`${this.api.apiUrl}/admin/plans/${planId}`, payload);
  }

  listSubscriptions(): Observable<TenantSubscriptionRow[]> {
    return this.http.get<TenantSubscriptionRow[]>(`${this.api.apiUrl}/admin/subscriptions`);
  }

  assignSubscription(firmId: number, payload: {
    plan_code: string;
    status: string;
    billing_cycle: string;
    custom_max_seats?: number | null;
    custom_is_unlimited_seats?: boolean | null;
    reset_custom_unlimited?: boolean;
    custom_monthly_tokens?: number | null;
    custom_price?: number | null;
    feature_overrides?: Record<string, boolean>;
    current_period_end?: string | null;
    admin_notes?: string;
    reason?: string;
  }): Observable<BillingEntitlements> {
    return this.http.put<BillingEntitlements>(`${this.api.apiUrl}/admin/firms/${firmId}/subscription`, payload);
  }

  adjustTokens(firmId: number, payload: { delta: number; reason: string; period_key?: string; note?: string }): Observable<TokenTransactionRow> {
    return this.http.post<TokenTransactionRow>(`${this.api.apiUrl}/admin/firms/${firmId}/tokens`, payload);
  }

  listTokenLedger(firmId: number): Observable<TokenTransactionRow[]> {
    return this.http.get<TokenTransactionRow[]>(`${this.api.apiUrl}/admin/firms/${firmId}/token-ledger`);
  }

  listUpgradeRequests(status = ''): Observable<UpgradeRequestRow[]> {
    const qs = status ? `?status=${encodeURIComponent(status)}` : '';
    return this.http.get<UpgradeRequestRow[]>(`${this.api.apiUrl}/admin/upgrade-requests${qs}`);
  }

  resolveUpgradeRequest(id: number, action: 'APPROVED' | 'DISMISSED', note = ''): Observable<UpgradeRequestRow> {
    return this.http.post<UpgradeRequestRow>(`${this.api.apiUrl}/admin/upgrade-requests/${id}/resolve`, { action, note });
  }

  listAuditEvents(firmId?: number): Observable<AdminAuditEventRow[]> {
    const qs = firmId ? `?firm_id=${firmId}` : '';
    return this.http.get<AdminAuditEventRow[]>(`${this.api.apiUrl}/admin/audit-events${qs}`);
  }
}
