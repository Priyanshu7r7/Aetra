import { Injectable } from '@angular/core';
import { HttpClient, HttpHeaders, HttpParams } from '@angular/common/http';
import { BehaviorSubject, Observable } from 'rxjs';
import { tap } from 'rxjs/operators';
import { ApiService } from './api.service';
import { AuthService } from './auth.service';

export type DeskPreset = 'general' | 'sales' | 'docs_logistics' | 'compliance' | 'finance' | 'auditor';

export interface FieldDiff {
  field: string;
  old: string;
  new: string;
}

export interface ApprovalRequest {
  id: number;
  firm_id: number;
  entity_type: 'generated_doc' | 'product_doc' | 'sanctions_override' | 'bank_change';
  entity_id: number;
  action: string;
  lead_id?: number;
  product_id?: number;
  maker_user_id: number;
  assigned_checker_id?: number;
  delegated_from_user_id?: number;
  touched_by_json?: number[];
  status: 'PENDING' | 'APPROVED' | 'RETURNED' | 'REJECTED' | 'VOIDED_STALE' | 'CANCELLED';
  proposed_json?: Record<string, any>;
  diff_json?: FieldDiff[];
  payload_sha256: string;
  summary: string;
  reason: string;
  decision_reason: string;
  cut_off_at?: string;
  sla_due_at?: string;
  escalation_level: number;
  next_escalation_at?: string;
  version: number;
  resolved_by_user_id?: number;
  resolved_at?: string;
  created_at: string;
  updated_at: string;
  maker_name?: string;
  checker_name?: string;
}

export interface ApprovalEvent {
  id: number;
  request_id: number;
  firm_id: number;
  event_type: string;
  actor_user_id?: number;
  actor_role: string;
  delegated_from_user_id?: number;
  reason: string;
  client_ip: string;
  user_agent: string;
  created_at: string;
}

export interface ApprovalDetailResponse {
  request: ApprovalRequest;
  events: ApprovalEvent[];
}

export interface GovernancePolicy {
  governance_mode: 'standard' | 'strict_four_eyes';
  approval_sla_hours: number;
  require_bank_change_approval: boolean;
  bank_changed_unacked: boolean;
  has_pending_bank_change: boolean;
  active_checkers_count: number;
}

export interface OOOSettings {
  delegate_user_id: number | null;
  ooo_until: string | null;
}

export interface OOOCandidate {
  id: number;
  name: string;
  role: string;
  desk: string;
}

export interface DeskCardOption {
  key: DeskPreset;
  title: string;
  desc: string;
  badge: string;
}

export const DESK_PRESET_CARDS: readonly DeskCardOption[] = [
  { key: 'sales', title: 'Sales', desc: 'Leads, quotes & buyer calls', badge: 'No overrides' },
  { key: 'docs_logistics', title: 'Docs & Logistics', desc: 'Invoices, packing lists, BLs & shipments', badge: 'Draft & upload' },
  { key: 'compliance', title: 'Compliance', desc: 'Sanctions review, holds & overrides', badge: 'Checker' },
  { key: 'finance', title: 'Finance', desc: 'Bank details, profit & costs', badge: 'Checker' },
  { key: 'auditor', title: 'Auditor (Read-Only)', desc: 'Inspect & export audit trails only', badge: 'Read-only' },
  { key: 'general', title: 'General', desc: 'Standard team workspace access', badge: 'Default' },
];

@Injectable({ providedIn: 'root' })
export class GovernanceService {
  private readonly pendingCountSubject = new BehaviorSubject<number>(0);
  readonly pendingCount$ = this.pendingCountSubject.asObservable();

  private get baseUrl(): string {
    return this.api.apiUrl;
  }

  constructor(private http: HttpClient, private authService: AuthService, private api: ApiService) {}

  setPendingCount(count: number): void {
    this.pendingCountSubject.next(Math.max(0, count || 0));
  }

  refreshPendingCount(): void {
    const role = (this.authService.getUserRole() || '').toLowerCase();
    if (!role || role === 'buyer' || role === 'super_admin') {
      this.pendingCountSubject.next(0);
      return;
    }
    this.listApprovals({ status: 'PENDING' }).subscribe({
      next: (rows) => this.pendingCountSubject.next(Array.isArray(rows) ? rows.length : 0),
      error: () => this.pendingCountSubject.next(0),
    });
  }

  private headers(idempotencyKey?: string): { headers: HttpHeaders } {
    let h = new HttpHeaders({
      Authorization: `Bearer ${this.authService.getToken() || ''}`,
    });
    if (idempotencyKey) {
      h = h.set('Idempotency-Key', idempotencyKey);
    }
    return { headers: h };
  }

  listApprovals(opts?: { status?: string; entity_type?: string; mine?: boolean }): Observable<ApprovalRequest[]> {
    let params = new HttpParams();
    if (opts?.status) params = params.set('status', opts.status);
    if (opts?.entity_type) params = params.set('entity_type', opts.entity_type);
    if (opts?.mine) params = params.set('mine', '1');
    return this.http.get<ApprovalRequest[]>(`${this.baseUrl}/approvals`, {
      ...this.headers(),
      params,
    });
  }

  getApprovalDetail(id: number): Observable<ApprovalDetailResponse> {
    return this.http.get<ApprovalDetailResponse>(`${this.baseUrl}/approvals/${id}`, this.headers());
  }

  submitApproval(payload: {
    entity_type: ApprovalRequest['entity_type'];
    entity_id: number;
    action?: string;
    lead_id?: number;
    product_id?: number;
    preferred_checker_id?: number;
    summary?: string;
    reason?: string;
    cut_off_at?: string;
    proposed?: Record<string, any>;
  }, idempotencyKey?: string): Observable<ApprovalRequest> {
    return this.http.post<ApprovalRequest>(`${this.baseUrl}/approvals`, payload, this.headers(idempotencyKey)).pipe(
      tap(() => this.refreshPendingCount())
    );
  }

  decideApproval(id: number, body: {
    decision: 'APPROVE' | 'RETURN' | 'REJECT' | 'CANCEL' | 'BREAK_GLASS';
    reason?: string;
    confirm_phrase?: string;
  }): Observable<ApprovalRequest> {
    return this.http.post<ApprovalRequest>(`${this.baseUrl}/approvals/${id}/decide`, body, this.headers()).pipe(
      tap(() => this.refreshPendingCount())
    );
  }

  getGovernancePolicy(): Observable<GovernancePolicy> {
    return this.http.get<GovernancePolicy>(`${this.baseUrl}/firm/governance-policy`, this.headers());
  }

  updateGovernancePolicy(body: {
    governance_mode: 'standard' | 'strict_four_eyes';
    approval_sla_hours: number;
    require_bank_change_approval?: boolean;
  }): Observable<GovernancePolicy> {
    return this.http.put<GovernancePolicy>(`${this.baseUrl}/firm/governance-policy`, body, this.headers());
  }

  updateUserDesk(userId: number, desk: DeskPreset, permissions?: Record<string, boolean>): Observable<any> {
    return this.http.put(`${this.baseUrl}/users/${userId}/desk`, { desk, permissions }, this.headers());
  }

  getMyOOO(): Observable<OOOSettings> {
    return this.http.get<OOOSettings>(`${this.baseUrl}/users/me/ooo`, this.headers());
  }

  getOOOCandidates(): Observable<OOOCandidate[]> {
    return this.http.get<OOOCandidate[]>(`${this.baseUrl}/users/ooo-candidates`, this.headers());
  }

  updateMyOOO(body: { delegate_user_id: number | null; ooo_until: string | null }): Observable<OOOSettings> {
    return this.http.put<OOOSettings>(`${this.baseUrl}/users/me/ooo`, body, this.headers());
  }

  revertBankChange(): Observable<{ message: string }> {
    return this.http.post<{ message: string }>(`${this.baseUrl}/firm/bank-change/revert`, {}, this.headers());
  }

  acknowledgeBankChange(): Observable<{ message: string }> {
    return this.http.post<{ message: string }>(`${this.baseUrl}/firm/bank-change/acknowledge`, {}, this.headers());
  }
}
