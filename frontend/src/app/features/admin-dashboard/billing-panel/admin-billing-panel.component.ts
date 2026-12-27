import { Component, OnInit, Output, EventEmitter, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import {
  BillingService,
  PlanRecord,
  TenantSubscriptionRow,
  UpgradeRequestRow,
  TokenTransactionRow,
  AdminAuditEventRow
} from '../../../core/services/billing.service';

export const BILLING_FEATURE_OPTIONS: { key: string; label: string }[] = [
  { key: 'team_private', label: 'Team Private Visibility' },
  { key: 'cost_privacy', label: 'Cost Privacy' },
  { key: 'maker_checker', label: 'Maker-Checker (4-Eyes)' },
  { key: 'functional_desks', label: 'Functional Desks' },
  { key: 'ooo_delegation', label: 'OOO Delegation' },
  { key: 'sla_escalation', label: 'SLA Escalation' },
  { key: 'bank_change_approval', label: 'Bank Change Approval' },
  { key: 'ofac50_traversal', label: 'OFAC 50% Traversal' },
  { key: 'advanced_permissions', label: 'Advanced Permissions' },
  { key: 'mandatory_four_eyes', label: 'Mandatory 4-Eyes Lock' }
];

@Component({
  selector: 'app-admin-billing-panel',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './admin-billing-panel.component.html',
  styleUrls: ['./admin-billing-panel.component.css']
})
export class AdminBillingPanelComponent implements OnInit {
  @Output() openLeadsCountChange = new EventEmitter<number>();

  subTab: 'subscriptions' | 'plans' | 'leads' | 'audit' = 'subscriptions';
  featureOptions = BILLING_FEATURE_OPTIONS;

  plans: PlanRecord[] = [];
  subscriptions: TenantSubscriptionRow[] = [];
  upgradeRequests: UpgradeRequestRow[] = [];
  auditEvents: AdminAuditEventRow[] = [];
  tokenLedger: TokenTransactionRow[] = [];

  loading = false;
  toast = '';
  errorMsg = '';

  // Plan editor modal
  editingPlan: PlanRecord | null = null;
  planForm = {
    name: '',
    price_monthly: 0,
    price_yearly: 0,
    currency: 'USD',
    max_seats: 1,
    is_unlimited_seats: false,
    monthly_screening_tokens: 0,
    is_active: true,
    sort_order: 0,
    features: {} as Record<string, boolean>
  };

  // Tenant assignment modal
  assignTarget: TenantSubscriptionRow | null = null;
  assignForm = {
    plan_code: 'team_5',
    status: 'active',
    billing_cycle: 'monthly',
    custom_max_seats: null as number | string | null,
    custom_is_unlimited_seats: 'inherit' as 'inherit' | 'on' | 'off',
    custom_monthly_tokens: null as number | string | null,
    custom_price: null as number | string | null,
    current_period_end: '',
    admin_notes: '',
    reason: '',
    feature_overrides: {} as Record<string, 'inherit' | 'on' | 'off'>
  };

  // Token adjust & ledger modal
  tokenTarget: TenantSubscriptionRow | null = null;
  tokenForm = { delta: 100, reason: 'manual_adjustment', period_key: '', note: '' };

  constructor(
    private billing: BillingService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone
  ) {}

  ngOnInit(): void {
    this.loadAll();
  }

  loadAll(): void {
    this.loading = true;
    this.errorMsg = '';
    this.billing.listPlans().subscribe({
      next: (rows) => this.zone.run(() => { this.plans = rows || []; this.cdr.detectChanges(); }),
      error: (err) => this.showError(err?.error?.error || 'Failed to load plans')
    });
    this.billing.listSubscriptions().subscribe({
      next: (rows) => this.zone.run(() => { this.subscriptions = rows || []; this.loading = false; this.cdr.detectChanges(); }),
      error: (err) => this.zone.run(() => { this.loading = false; this.showError(err?.error?.error || 'Failed to load subscriptions'); })
    });
    this.billing.listUpgradeRequests('').subscribe({
      next: (rows) => this.zone.run(() => {
        this.upgradeRequests = rows || [];
        const openCount = this.upgradeRequests.filter(r => r.status === 'OPEN').length;
        this.openLeadsCountChange.emit(openCount);
        this.cdr.detectChanges();
      }),
      error: () => {}
    });
    this.billing.listAuditEvents().subscribe({
      next: (rows) => this.zone.run(() => { this.auditEvents = rows || []; this.cdr.detectChanges(); }),
      error: () => {}
    });
  }

  parseFeatures(raw: Record<string, boolean> | string): Record<string, boolean> {
    if (!raw) return {};
    if (typeof raw === 'string') {
      try { return JSON.parse(raw) || {}; } catch { return {}; }
    }
    return { ...raw };
  }

  openPlanEditor(plan: PlanRecord): void {
    this.editingPlan = plan;
    const feats = this.parseFeatures(plan.features_json);
    const fullMap: Record<string, boolean> = {};
    for (const f of this.featureOptions) {
      fullMap[f.key] = !!feats[f.key];
    }
    this.planForm = {
      name: plan.name,
      price_monthly: Number(plan.price_monthly || 0),
      price_yearly: Number(plan.price_yearly || 0),
      currency: plan.currency || 'USD',
      max_seats: plan.max_seats || 1,
      is_unlimited_seats: !!plan.is_unlimited_seats,
      monthly_screening_tokens: plan.monthly_screening_tokens || 0,
      is_active: plan.is_active !== false,
      sort_order: plan.sort_order || 0,
      features: fullMap
    };
  }

  private toNullableNumber(val: number | string | null | undefined): number | null {
    if (val === null || val === undefined || val === '') return null;
    const n = Number(val);
    return Number.isFinite(n) ? n : null;
  }

  savePlan(): void {
    if (!this.editingPlan) return;
    this.billing.updatePlan(this.editingPlan.id, {
      ...this.planForm,
      price_monthly: Number(this.planForm.price_monthly || 0),
      price_yearly: Number(this.planForm.price_yearly || 0),
      max_seats: Number(this.planForm.max_seats || 1),
      monthly_screening_tokens: Number(this.planForm.monthly_screening_tokens || 0),
      sort_order: Number(this.planForm.sort_order || 0)
    }).subscribe({
      next: () => {
        this.editingPlan = null;
        this.showToast('Plan updated.');
        this.loadAll();
      },
      error: (err) => this.showError(err?.error?.error || 'Failed to update plan')
    });
  }

  openAssignModal(row: TenantSubscriptionRow): void {
    this.assignTarget = row;
    const overrideSelect: Record<string, 'inherit' | 'on' | 'off'> = {};
    const existing = row.feature_overrides || {};
    for (const f of this.featureOptions) {
      if (existing[f.key] === true) {
        overrideSelect[f.key] = 'on';
      } else if (existing[f.key] === false) {
        overrideSelect[f.key] = 'off';
      } else {
        overrideSelect[f.key] = 'inherit';
      }
    }
    this.assignForm = {
      plan_code: row.plan_code === 'none' ? 'team_5' : row.plan_code,
      status: row.status || 'active',
      billing_cycle: row.billing_cycle || 'monthly',
      custom_max_seats: row.custom_max_seats ?? null,
      custom_is_unlimited_seats: row.custom_is_unlimited_seats === true ? 'on' : (row.custom_is_unlimited_seats === false ? 'off' : 'inherit'),
      custom_monthly_tokens: row.custom_monthly_tokens ?? null,
      custom_price: row.custom_price ?? null,
      current_period_end: row.current_period_end ? String(row.current_period_end).slice(0, 10) : '',
      admin_notes: row.admin_notes || '',
      reason: '',
      feature_overrides: overrideSelect
    };
  }

  saveAssignment(): void {
    if (!this.assignTarget) return;
    const overrides: Record<string, boolean> = {};
    for (const [k, mode] of Object.entries(this.assignForm.feature_overrides || {})) {
      if (mode === 'on') overrides[k] = true;
      else if (mode === 'off') overrides[k] = false;
    }
    const unlimitedOverride = this.assignForm.custom_is_unlimited_seats === 'on'
      ? true
      : (this.assignForm.custom_is_unlimited_seats === 'off' ? false : null);
    this.billing.assignSubscription(this.assignTarget.firm_id, {
      plan_code: this.assignForm.plan_code,
      status: this.assignForm.status,
      billing_cycle: this.assignForm.billing_cycle,
      custom_max_seats: this.toNullableNumber(this.assignForm.custom_max_seats),
      custom_is_unlimited_seats: unlimitedOverride,
      reset_custom_unlimited: this.assignForm.custom_is_unlimited_seats === 'inherit',
      custom_monthly_tokens: this.toNullableNumber(this.assignForm.custom_monthly_tokens),
      custom_price: this.toNullableNumber(this.assignForm.custom_price),
      current_period_end: this.assignForm.current_period_end ? `${this.assignForm.current_period_end}T23:59:59Z` : null,
      feature_overrides: overrides,
      admin_notes: this.assignForm.admin_notes,
      reason: this.assignForm.reason
    }).subscribe({
      next: () => {
        this.assignTarget = null;
        this.showToast('Subscription updated.');
        this.loadAll();
      },
      error: (err) => this.showError(err?.error?.error || 'Failed to update subscription')
    });
  }

  openTokenModal(row: TenantSubscriptionRow): void {
    this.tokenTarget = row;
    this.tokenForm = { delta: 100, reason: 'manual_adjustment', period_key: '', note: '' };
    this.tokenLedger = [];
    this.billing.listTokenLedger(row.firm_id).subscribe({
      next: (rows) => this.zone.run(() => { this.tokenLedger = rows || []; this.cdr.detectChanges(); }),
      error: () => {}
    });
  }

  submitTokenAdjustment(): void {
    if (!this.tokenTarget) return;
    const delta = Number(this.tokenForm.delta);
    if (!Number.isFinite(delta) || delta === 0) {
      this.showError('Token delta must be a non-zero integer.');
      return;
    }
    this.billing.adjustTokens(this.tokenTarget.firm_id, {
      delta: Math.trunc(delta),
      reason: this.tokenForm.reason,
      period_key: this.tokenForm.period_key,
      note: this.tokenForm.note
    }).subscribe({
      next: () => {
        this.showToast('Tokens updated.');
        this.openTokenModal(this.tokenTarget!);
        this.loadAll();
      },
      error: (err) => this.showError(err?.error?.error || 'Token adjustment failed')
    });
  }

  resolveLead(req: UpgradeRequestRow, action: 'APPROVED' | 'DISMISSED'): void {
    this.billing.resolveUpgradeRequest(req.id, action, `${action} via admin console`).subscribe({
      next: () => {
        this.showToast(action === 'APPROVED' ? `Approved & assigned ${req.requested_plan_code}.` : 'Request dismissed.');
        this.loadAll();
      },
      error: (err) => this.showError(err?.error?.error || 'Failed to resolve request')
    });
  }

  get openLeadsCount(): number {
    return this.upgradeRequests.filter(r => r.status === 'OPEN').length;
  }

  formatJson(val: any): string {
    if (!val) return '{}';
    return typeof val === 'string' ? val : JSON.stringify(val);
  }

  private showToast(msg: string): void {
    this.toast = msg;
    this.errorMsg = '';
    setTimeout(() => this.zone.run(() => { this.toast = ''; this.cdr.detectChanges(); }), 3500);
  }

  private showError(msg: string): void {
    this.errorMsg = msg;
    this.cdr.detectChanges();
  }
}
