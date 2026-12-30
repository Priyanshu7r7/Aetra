import { ChangeDetectorRef, Component, NgZone, OnInit } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterModule } from '@angular/router';
import {
  ApprovalEvent,
  ApprovalRequest,
  GovernanceService,
} from '../../core/services/governance.service';
import { BillingEntitlements, BillingService } from '../../core/services/billing.service';
import { AuthService } from '../../core/services/auth.service';
import { ToastService } from '../../core/services/toast.service';
import { buildDealDocumentsRoute, buildDealRoute } from '../../core/utils/route.util';

@Component({
  selector: 'app-approval-inbox',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  templateUrl: './approval-inbox.component.html',
  styleUrls: ['./approval-inbox.component.css'],
})
export class ApprovalInboxComponent implements OnInit {
  requests: ApprovalRequest[] = [];
  selected: ApprovalRequest | null = null;
  events: ApprovalEvent[] = [];
  entitlements: BillingEntitlements | null = null;
  entitlementsLoaded = false;

  statusFilter = 'PENDING';
  entityFilter = '';
  private pendingDeepLinkId = 0;
  loading = true;
  detailLoading = false;
  acting = false;
  error = '';

  decisionReason = '';
  showBreakGlass = false;
  breakGlassPhrase = '';
  breakGlassReason = '';
  upgradeRequesting = false;
  upgradeDone = false;

  readonly statusTabs = [
    { key: 'PENDING', label: 'Pending' },
    { key: 'RETURNED', label: 'Returned' },
    { key: 'APPROVED', label: 'Approved' },
    { key: 'REJECTED', label: 'Rejected' },
    { key: 'VOIDED_STALE', label: 'Voided Stale' },
    { key: '', label: 'All' },
  ];

  constructor(
    private gov: GovernanceService,
    private billing: BillingService,
    private auth: AuthService,
    private toast: ToastService,
    private route: ActivatedRoute,
    private router: Router,
    private cdr: ChangeDetectorRef,
    private zone: NgZone
  ) {}

  get currentUserId(): number {
    return Number(this.auth.getCurrentUser()?.id || 0);
  }

  get userRole(): string {
    return (this.auth.getUserRole() || '').toLowerCase();
  }

  get isOwner(): boolean {
    return this.userRole === 'firm_owner' || this.userRole === 'individual';
  }

  requestInboxUpgrade(): void {
    if (this.upgradeRequesting || this.upgradeDone) return;
    this.upgradeRequesting = true;
    this.billing.requestUpgrade('team_10', 'Approval Inbox & Maker-Checker').subscribe({
      next: (res) => {
        this.zone.run(() => {
          this.upgradeRequesting = false;
          this.upgradeDone = true;
          this.toast.success(res?.message || 'Upgrade request submitted.');
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.upgradeRequesting = false;
          this.toast.error(err?.error?.error || 'Could not submit upgrade request.');
          this.cdr.detectChanges();
        });
      },
    });
  }

  get hasMakerChecker(): boolean {
    if (!this.entitlements) return false;
    return this.entitlements.features.includes('maker_checker');
  }

  ngOnInit(): void {
    const qId = Number(this.route.snapshot.queryParamMap.get('id') || 0);
    if (qId > 0) {
      this.pendingDeepLinkId = qId;
      this.statusFilter = '';
    }
    this.billing.getEntitlements().subscribe({
      next: (ent) => {
        this.zone.run(() => {
          this.entitlements = ent;
          this.entitlementsLoaded = true;
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.zone.run(() => {
          this.entitlementsLoaded = true;
          this.cdr.detectChanges();
        });
      },
    });
    this.loadRequests();
  }

  loadRequests(): void {
    this.loading = true;
    this.error = '';
    this.gov
      .listApprovals({
        status: this.statusFilter || undefined,
        entity_type: this.entityFilter || undefined,
      })
      .subscribe({
        next: (rows) => {
          this.zone.run(() => {
            this.requests = rows || [];
            if (this.statusFilter === 'PENDING' && !this.entityFilter) {
              this.gov.setPendingCount(this.requests.length);
            }
            this.loading = false;
            if (this.pendingDeepLinkId > 0) {
              const targetId = this.pendingDeepLinkId;
              this.pendingDeepLinkId = 0;
              const match = this.requests.find((r) => r.id === targetId);
              if (match) {
                this.selected = match;
                this.loadDetail(match.id);
              } else {
                this.selected = null;
                this.loadDetail(targetId);
              }
              this.cdr.detectChanges();
              return;
            }
            if (this.selected) {
              const updated = this.requests.find((r) => r.id === this.selected!.id);
              if (updated) {
                this.selected = updated;
              } else {
                this.selected = this.requests[0] || null;
              }
            } else {
              this.selected = this.requests[0] || null;
            }
            if (this.selected) {
              this.loadDetail(this.selected.id);
            } else {
              this.events = [];
            }
            this.cdr.detectChanges();
          });
        },
        error: (err) => {
          this.zone.run(() => {
            this.error = err?.error?.error || 'Failed to load approvals.';
            this.loading = false;
            this.cdr.detectChanges();
          });
        },
      });
  }

  setStatusFilter(status: string): void {
    this.statusFilter = status;
    this.loadRequests();
  }

  selectRequest(req: ApprovalRequest): void {
    this.selected = req;
    this.decisionReason = '';
    this.showBreakGlass = false;
    this.breakGlassPhrase = '';
    this.breakGlassReason = '';
    this.loadDetail(req.id);
  }

  private loadDetail(id: number): void {
    this.detailLoading = true;
    this.gov.getApprovalDetail(id).subscribe({
      next: (res) => {
        this.zone.run(() => {
          this.selected = res.request;
          this.events = res.events || [];
          this.detailLoading = false;
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.zone.run(() => {
          this.detailLoading = false;
          this.cdr.detectChanges();
        });
      },
    });
  }

  isCutOffUrgent(req: ApprovalRequest): boolean {
    if (!req?.cut_off_at || req.status !== 'PENDING') return false;
    const diffMs = new Date(req.cut_off_at).getTime() - Date.now();
    return diffMs < 24 * 3600 * 1000;
  }

  isMakerOrTouched(req: ApprovalRequest): boolean {
    if (!req) return false;
    if (req.maker_user_id === this.currentUserId) return true;
    return Array.isArray(req.touched_by_json) && req.touched_by_json.includes(this.currentUserId);
  }

  entityLabel(type: string): string {
    switch (type) {
      case 'generated_doc':
        return 'Generated Doc';
      case 'product_doc':
        return 'Deal Document';
      case 'sanctions_override':
        return 'Sanctions Override';
      case 'bank_change':
        return 'Bank Details';
      default:
        return type;
    }
  }

  objectEntries(obj?: Record<string, any>): Array<{ key: string; value: string }> {
    if (!obj || typeof obj !== 'object') return [];
    return Object.entries(obj).map(([key, v]) => ({
      key,
      value: typeof v === 'string' ? v : JSON.stringify(v),
    }));
  }

  decide(decision: 'APPROVE' | 'RETURN' | 'REJECT' | 'CANCEL'): void {
    if (!this.selected || this.acting) return;
    if ((decision === 'RETURN' || decision === 'REJECT') && !this.decisionReason.trim()) {
      this.toast.error('Please enter a reason before returning or rejecting.');
      return;
    }
    this.acting = true;
    this.gov
      .decideApproval(this.selected.id, {
        decision,
        reason: this.decisionReason.trim(),
      })
      .subscribe({
        next: () => {
          this.zone.run(() => {
            this.acting = false;
            this.decisionReason = '';
            this.toast.success(`Request marked ${decision}.`);
            this.loadRequests();
          });
        },
        error: (err) => {
          this.zone.run(() => {
            this.acting = false;
            this.toast.error(err?.error?.error || `Action ${decision} failed.`);
            this.loadRequests();
            this.cdr.detectChanges();
          });
        },
      });
  }

  submitBreakGlass(): void {
    if (!this.selected || this.acting) return;
    if (this.breakGlassPhrase.trim() !== 'BREAK_GLASS_OVERRIDE') {
      this.toast.error('Type exact confirmation: BREAK_GLASS_OVERRIDE');
      return;
    }
    if (!this.breakGlassReason.trim()) {
      this.toast.error('A mandatory reason is required for break-glass override.');
      return;
    }
    this.acting = true;
    this.gov
      .decideApproval(this.selected.id, {
        decision: 'BREAK_GLASS',
        confirm_phrase: this.breakGlassPhrase.trim(),
        reason: this.breakGlassReason.trim(),
      })
      .subscribe({
        next: () => {
          this.zone.run(() => {
            this.acting = false;
            this.showBreakGlass = false;
            this.breakGlassPhrase = '';
            this.breakGlassReason = '';
            this.toast.warning('Break-glass override executed. All active checkers have been notified.');
            this.loadRequests();
          });
        },
        error: (err) => {
          this.zone.run(() => {
            this.acting = false;
            this.toast.error(err?.error?.error || 'Break-glass override failed.');
            this.cdr.detectChanges();
          });
        },
      });
  }

  canResubmit(req: ApprovalRequest): boolean {
    if (!req) return false;
    if (req.status !== 'VOIDED_STALE' && req.status !== 'RETURNED') return false;
    if (req.entity_type === 'bank_change') return false;
    return req.maker_user_id === this.currentUserId || this.isOwner;
  }

  resubmitRequest(req: ApprovalRequest): void {
    if (!this.canResubmit(req) || this.acting) return;
    this.acting = true;
    const idemKey = `${req.entity_type}:${req.entity_id}:${req.action || 'approve'}:resubmit:${Date.now()}`;
    this.gov
      .submitApproval(
        {
          entity_type: req.entity_type,
          entity_id: req.entity_id,
          action: req.action || undefined,
          lead_id: req.lead_id,
          product_id: req.product_id,
          summary: req.summary,
          reason: req.reason || 'Re-submitted after updates',
          cut_off_at: req.cut_off_at,
          proposed: req.entity_type === 'sanctions_override' ? req.proposed_json : undefined,
        },
        idemKey
      )
      .subscribe({
        next: () => {
          this.zone.run(() => {
            this.acting = false;
            this.toast.success('Re-submitted to Approval Inbox for independent review.');
            this.statusFilter = 'PENDING';
            this.loadRequests();
          });
        },
        error: (err) => {
          this.zone.run(() => {
            this.acting = false;
            this.toast.error(err?.error?.error || 'Could not re-submit request.');
            this.cdr.detectChanges();
          });
        },
      });
  }

  openRelatedEntity(req: ApprovalRequest): void {
    if (req.entity_type === 'bank_change') {
      this.router.navigate(['/firm/profile']);
      return;
    }
    if ((req.entity_type === 'generated_doc' || req.entity_type === 'product_doc') && req.lead_id && req.product_id) {
      this.router.navigate(buildDealDocumentsRoute(req.lead_id, req.product_id, this.router.url));
      return;
    }
    if (req.lead_id && req.product_id) {
      this.router.navigate(buildDealRoute(req.lead_id, req.product_id, this.router.url));
      return;
    }
    if (req.lead_id) {
      this.router.navigate(['/firm/lead', req.lead_id]);
    }
  }
}
