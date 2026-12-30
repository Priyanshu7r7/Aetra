import { Component, OnDestroy, OnInit, NgZone, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterModule } from '@angular/router';
import { Subscription } from 'rxjs';
import { finalize } from 'rxjs/operators';
import { ApiService } from '../../core/services/api.service';
import { AuthService } from '../../core/services/auth.service';
import { BillingService } from '../../core/services/billing.service';
import { GovernanceService, ApprovalRequest } from '../../core/services/governance.service';
import { GlobalRemindersService } from '../../core/services/global-reminders.service';
import { ToastService } from '../../core/services/toast.service';
import { buildDealRoute, buildLeadRoute } from '../../core/utils/route.util';
import { formatDealCode } from '../../core/utils/deal-format.util';
import {
  PriorityQueueItem,
  buildUnifiedPriorityQueue,
  formatCompactUSD,
  formatOwnerRole,
  formatOwnerWithRole,
} from '../dashboard/dashboard.util';

export type ActionCentreTab = 'all' | 'compliance' | 'approvals' | 'followups';
export type ActionCentreViewMode = 'grouped' | 'flat';

export interface LeadActionGroup {
  key: string;
  leadName: string;
  leadRef?: number | string;
  initials: string;
  items: PriorityQueueItem[];
  criticalCount: number;
  highCount: number;
  dealCount: number;
  totalValueUsd: number;
  highestSeverity: 'critical' | 'high' | 'medium';
  isGovernanceGroup: boolean;
}

@Component({
  selector: 'app-action-centre',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  templateUrl: './action-centre.component.html',
  styleUrls: ['./action-centre.component.css'],
})
export class ActionCentreComponent implements OnInit, OnDestroy {
  analytics: any = {
    pending_actions: [],
    compliance_alerts: [],
  };
  complianceData: any = {
    pending_declarations: [],
    document_name: 'Export Declaration',
    deadline_days: 30,
  };
  hasMakerChecker = false;
  pendingApprovals: ApprovalRequest[] = [];

  isLoading = true;
  resolvingDealId: number | null = null;
  ownerFilter = '';
  searchQuery = '';
  activeTab: ActionCentreTab = 'all';
  viewMode: ActionCentreViewMode = 'grouped';
  collapsedGroups = new Set<string>();

  private cachedOwnerOptions: { id: string; name: string }[] = [];
  private changesSub?: Subscription;

  constructor(
    private api: ApiService,
    private authService: AuthService,
    private billingService: BillingService,
    private governanceService: GovernanceService,
    private toast: ToastService,
    private router: Router,
    private zone: NgZone,
    private cdr: ChangeDetectorRef,
    public reminders: GlobalRemindersService
  ) { }

  ngOnInit(): void {
    this.loadAll();
    this.reminders.refresh();
    this.changesSub = this.reminders.changes$.subscribe(() => this.fetchAnalytics(false));
  }

  ngOnDestroy(): void {
    this.changesSub?.unsubscribe();
  }

  loadAll(): void {
    this.fetchAnalytics(true);
    this.fetchCompliance();
    this.fetchApprovals();
    this.reminders.refresh();
  }

  fetchAnalytics(showLoader = false): void {
    if (showLoader) this.isLoading = true;
    this.api.getDashboardAnalytics().pipe(
      finalize(() => {
        if (showLoader) this.isLoading = false;
        this.cdr.detectChanges();
      })
    ).subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.analytics = {
            ...(data || {}),
            pending_actions: Array.isArray(data?.pending_actions) ? data.pending_actions : [],
            compliance_alerts: Array.isArray(data?.compliance_alerts) ? data.compliance_alerts : [],
          };
          this.cachedOwnerOptions = this.buildOwnerOptions();
          if (this.ownerFilter && !this.cachedOwnerOptions.some((o) => o.id === this.ownerFilter)) {
            this.ownerFilter = '';
          }
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.toast.error('Failed to load Action Centre data.');
      },
    });
  }

  fetchCompliance(): void {
    this.api.getExportDeclarations().subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.complianceData = {
            pending_declarations: Array.isArray(data?.pending_declarations) ? data.pending_declarations : [],
            document_name: data?.document_name || 'Export Declaration',
            deadline_days: Number(data?.deadline_days) || 30,
          };
          this.cachedOwnerOptions = this.buildOwnerOptions();
          this.cdr.detectChanges();
        });
      },
      error: () => { },
    });
  }

  fetchApprovals(): void {
    const role = (this.authService.getUserRole() || '').toLowerCase();
    if (role === 'buyer' || role === 'super_admin') return;
    this.billingService.getEntitlements().subscribe({
      next: (ent) => {
        this.zone.run(() => {
          this.hasMakerChecker = Array.isArray(ent?.features) && ent.features.includes('maker_checker');
          if (!this.hasMakerChecker) {
            this.pendingApprovals = [];
            this.cdr.detectChanges();
            return;
          }
          this.governanceService.listApprovals({ status: 'PENDING' }).subscribe({
            next: (rows) => {
              this.zone.run(() => {
                this.pendingApprovals = Array.isArray(rows) ? rows : [];
                this.governanceService.setPendingCount(this.pendingApprovals.length);
                this.cachedOwnerOptions = this.buildOwnerOptions();
                this.cdr.detectChanges();
              });
            },
            error: () => { },
          });
        });
      },
      error: () => { },
    });
  }

  get shortDocumentName(): string {
    const raw = String(this.complianceData?.document_name || 'Export Declaration');
    return raw.includes('(') ? raw.split('(')[0].trim() : raw;
  }

  get ownerOptions(): { id: string; name: string }[] {
    return this.cachedOwnerOptions.length > 0 ? this.cachedOwnerOptions : this.buildOwnerOptions();
  }

  private buildOwnerOptions(): { id: string; name: string }[] {
    const map = new Map<string, { name: string; role: string }>();
    const collect = (items: any[]) => {
      for (const a of items || []) {
        if (a?.owner_user_id) {
          const name = String(a.owner_name || '').trim() || `User #${a.owner_user_id}`;
          const role = String(a.owner_role || '').trim();
          const prev = map.get(String(a.owner_user_id));
          map.set(String(a.owner_user_id), { name, role: role || prev?.role || '' });
        }
      }
    };
    collect(this.analytics?.compliance_alerts || []);
    collect(this.analytics?.pending_actions || []);
    collect(this.complianceData?.pending_declarations || []);
    collect(this.reminders.liveAlerts().filter((a) => a.urgency.tier === 'CALM'));
    if (this.hasMakerChecker) {
      for (const ap of this.pendingApprovals) {
        if (ap?.maker_user_id) {
          map.set(String(ap.maker_user_id), { name: ap.maker_name || `User #${ap.maker_user_id}`, role: '' });
        }
      }
    }
    const nameCounts = new Map<string, number>();
    for (const v of map.values()) {
      const k = v.name.toLowerCase();
      nameCounts.set(k, (nameCounts.get(k) || 0) + 1);
    }
    return Array.from(map.entries())
      .map(([id, v]) => {
        const roleLabel = formatOwnerRole(v.role);
        const dup = (nameCounts.get(v.name.toLowerCase()) || 0) > 1 ? ` (#${id})` : '';
        return {
          id,
          name: roleLabel ? `${v.name}${dup} · ${roleLabel}` : `${v.name}${dup}`,
        };
      })
      .sort((x, y) => x.name.localeCompare(y.name));
  }

  get unifiedQueue(): PriorityQueueItem[] {
    return buildUnifiedPriorityQueue({
      complianceAlerts: this.analytics?.compliance_alerts || [],
      pendingActions: this.analytics?.pending_actions || [],
      pendingDeclarations: this.complianceData?.pending_declarations || [],
      documentName: this.shortDocumentName,
      approvals: this.pendingApprovals,
      hasMakerChecker: this.hasMakerChecker,
      ownerFilter: this.ownerFilter,
    });
  }

  private matchesSearch(item: PriorityQueueItem): boolean {
    const q = this.searchQuery.trim().toLowerCase();
    if (!q) return true;
    const hay = [
      item.title,
      item.subtitle,
      item.message,
      item.badge,
      item.ownerName || '',
      item.ownerRole || '',
      item.ownerManagerName || '',
    ].join(' ').toLowerCase();
    return hay.includes(q);
  }

  get searchedQueue(): PriorityQueueItem[] {
    return this.unifiedQueue.filter((i) => this.matchesSearch(i));
  }

  get complianceQueue(): PriorityQueueItem[] {
    return this.searchedQueue.filter((i) => i.category === 'sanctions' || i.category === 'declaration');
  }

  get approvalsQueue(): PriorityQueueItem[] {
    return this.searchedQueue.filter((i) => i.category === 'approval');
  }

  get followupsQueue(): PriorityQueueItem[] {
    return this.searchedQueue.filter(
      (i) => i.category === 'commitment' || i.category === 'stuck' || i.category === 'idle' || i.category === 'followup'
    );
  }

  get calmScheduledReminders() {
    const q = this.searchQuery.trim().toLowerCase();
    return this.reminders.liveAlerts().filter((a: any) => {
      if (a.urgency.tier !== 'CALM') return false;
      if (this.ownerFilter && String(a?.owner_user_id || '') !== this.ownerFilter) return false;
      if (!q) return true;
      const hay = [
        a.product_name,
        a.lead_name,
        a.title,
        a.assigned_to_name,
        a.owner_name,
        this.dealCode(a),
      ].join(' ').toLowerCase();
      return hay.includes(q);
    });
  }

  get visibleQueue(): PriorityQueueItem[] {
    switch (this.activeTab) {
      case 'compliance':
        return this.complianceQueue;
      case 'approvals':
        return this.approvalsQueue;
      case 'followups':
        return this.followupsQueue;
      default:
        return this.searchedQueue;
    }
  }

  get totalCriticalCount(): number {
    return this.searchedQueue.filter((i) => i.severity === 'critical').length;
  }

  /** Deduplicates deal value by productRef so a single deal with 2 alerts isn't double-counted. */
  get totalValueAtRiskUsd(): number {
    const byDeal = new Map<string, number>();
    for (const item of this.searchedQueue) {
      if (item.valueUsd <= 0) continue;
      const key = item.productRef ? `p-${item.productRef}` : item.id;
      const prev = byDeal.get(key) || 0;
      if (item.valueUsd > prev) byDeal.set(key, item.valueUsd);
    }
    let sum = 0;
    for (const v of byDeal.values()) sum += v;
    return sum;
  }

  get uniqueLeadCount(): number {
    return this.groupedQueue.filter((g) => !g.isGovernanceGroup).length;
  }

  get groupedQueue(): LeadActionGroup[] {
    const groups = new Map<string, {
      key: string;
      leadName: string;
      leadRef?: number | string;
      items: PriorityQueueItem[];
      dealValues: Map<string, number>;
      dealKeys: Set<string>;
      criticalCount: number;
      highCount: number;
      isGovernanceGroup: boolean;
    }>();

    for (const item of this.visibleQueue) {
      const isGov = item.category === 'approval' && !item.leadRef;
      const key = isGov
        ? '__governance__'
        : item.leadRef
          ? `lead-${item.leadRef}`
          : `name-${(item.subtitle || 'unknown').toLowerCase()}`;
      const leadName = isGov ? 'Governance & Approvals' : (item.subtitle || 'Unlinked Account');

      let g = groups.get(key);
      if (!g) {
        g = {
          key,
          leadName,
          leadRef: isGov ? undefined : item.leadRef,
          items: [],
          dealValues: new Map<string, number>(),
          dealKeys: new Set<string>(),
          criticalCount: 0,
          highCount: 0,
          isGovernanceGroup: isGov,
        };
        groups.set(key, g);
      }

      g.items.push(item);
      if (item.severity === 'critical') g.criticalCount++;
      else if (item.severity === 'high') g.highCount++;

      const dk = item.productRef ? `p-${item.productRef}` : item.id;
      g.dealKeys.add(dk);
      if (item.valueUsd > 0) {
        const prev = g.dealValues.get(dk) || 0;
        if (item.valueUsd > prev) g.dealValues.set(dk, item.valueUsd);
      }
    }

    const result: LeadActionGroup[] = Array.from(groups.values()).map((g) => {
      let totalValueUsd = 0;
      for (const v of g.dealValues.values()) totalValueUsd += v;
      const highestSeverity: LeadActionGroup['highestSeverity'] =
        g.criticalCount > 0 ? 'critical' : (g.highCount > 0 ? 'high' : 'medium');
      return {
        key: g.key,
        leadName: g.leadName,
        leadRef: g.leadRef,
        initials: this.makeInitials(g.leadName, g.isGovernanceGroup),
        items: g.items,
        criticalCount: g.criticalCount,
        highCount: g.highCount,
        dealCount: g.isGovernanceGroup ? g.items.length : g.dealKeys.size,
        totalValueUsd,
        highestSeverity,
        isGovernanceGroup: g.isGovernanceGroup,
      };
    });

    const sevWeight = (s: LeadActionGroup['highestSeverity']) => (s === 'critical' ? 0 : s === 'high' ? 1 : 2);
    result.sort((a, b) => {
      if (a.isGovernanceGroup !== b.isGovernanceGroup) return a.isGovernanceGroup ? 1 : -1;
      const sw = sevWeight(a.highestSeverity) - sevWeight(b.highestSeverity);
      if (sw !== 0) return sw;
      if (a.criticalCount !== b.criticalCount) return b.criticalCount - a.criticalCount;
      if (a.totalValueUsd !== b.totalValueUsd) return b.totalValueUsd - a.totalValueUsd;
      return a.leadName.localeCompare(b.leadName);
    });

    return result;
  }

  get allGroupsCollapsed(): boolean {
    const groups = this.groupedQueue;
    return groups.length > 0 && groups.every((g) => this.collapsedGroups.has(g.key));
  }

  get showCalmReminders(): boolean {
    return (this.activeTab === 'all' || this.activeTab === 'followups') && this.calmScheduledReminders.length > 0;
  }

  setTab(tab: ActionCentreTab): void {
    this.activeTab = tab;
  }

  setViewMode(mode: ActionCentreViewMode): void {
    this.viewMode = mode;
  }

  toggleGroup(key: string): void {
    if (this.collapsedGroups.has(key)) {
      this.collapsedGroups.delete(key);
    } else {
      this.collapsedGroups.add(key);
    }
  }

  isGroupCollapsed(key: string): boolean {
    return this.collapsedGroups.has(key);
  }

  toggleAllGroups(): void {
    if (this.allGroupsCollapsed) {
      this.collapsedGroups.clear();
    } else {
      for (const g of this.groupedQueue) this.collapsedGroups.add(g.key);
    }
  }

  clearFilters(): void {
    this.searchQuery = '';
    this.ownerFilter = '';
  }

  openLead(leadRef: number | string | undefined, event: Event): void {
    event.stopPropagation();
    if (!leadRef) return;
    const role = this.authService.getUserRole();
    this.router.navigate(buildLeadRoute(leadRef, role));
  }

  compactUSD(val: number | null | undefined): string {
    return formatCompactUSD(val);
  }

  dealCode(item: any): string {
    return formatDealCode(item, item?.product_id);
  }

  ownerBadge(item: PriorityQueueItem): string {
    return formatOwnerWithRole(item?.ownerName, item?.ownerRole, item?.ownerManagerName);
  }

  reminderOwnerBadge(rem: any): string {
    if (String(rem?.assigned_to_name || '').trim()) {
      return formatOwnerWithRole(rem.assigned_to_name, rem.assigned_to_role, rem.assigned_to_manager_name);
    }
    return formatOwnerWithRole(rem?.owner_name, rem?.owner_role, rem?.owner_manager_name);
  }

  itemDealHeading(item: PriorityQueueItem): { name: string; code: string } {
    const raw = String(item.title || '');
    const parts = raw.split(' · ');
    if (parts.length >= 2) {
      const code = parts[parts.length - 1].trim();
      const name = parts.slice(0, -1).join(' · ').trim();
      return { name, code };
    }
    return { name: raw, code: '' };
  }

  private makeInitials(name: string, isGov: boolean): string {
    if (isGov) return 'GA';
    const clean = String(name || '').trim();
    if (!clean) return '??';
    const words = clean.split(/\s+/).filter(Boolean);
    if (words.length === 1) return words[0].slice(0, 2).toUpperCase();
    return (words[0][0] + words[words.length - 1][0]).toUpperCase();
  }

  handleQueueItem(item: PriorityQueueItem): void {
    if (item.category === 'approval' && item.approvalId) {
      this.router.navigate(['/firm/approvals'], { queryParams: { id: item.approvalId } });
      return;
    }
    if (item.category === 'declaration' && item.declarationProductId) {
      this.resolveDeclaration(item.declarationProductId);
      return;
    }
    if (!item.leadRef || !item.productRef) return;
    const role = this.authService.getUserRole();
    const queryParams = item.tab ? { tab: item.tab } : undefined;
    this.router.navigate(buildDealRoute(item.leadRef, item.productRef, role), { queryParams });
  }

  openReminderDeal(rem: any): void {
    if (!rem?.lead_id || !rem?.product_id) return;
    const role = this.authService.getUserRole();
    this.router.navigate(
      buildDealRoute(rem.lead_public_id || rem.lead_id, rem.product_public_id || rem.product_id, role),
      { queryParams: { tab: 'activity' } }
    );
  }

  resolveDeclaration(productId: number): void {
    if (!productId || this.resolvingDealId === productId) return;
    this.resolvingDealId = productId;
    this.api.updateExportDeclarationStatus(productId, 'CLEARED').subscribe({
      next: () => {
        this.zone.run(() => {
          this.complianceData.pending_declarations = (this.complianceData.pending_declarations || []).filter(
            (r: any) => r.product_id !== productId
          );
          this.resolvingDealId = null;
          this.toast.success(`${this.shortDocumentName} marked as cleared.`);
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.resolvingDealId = null;
          this.toast.error(err?.error?.error || 'Failed to update declaration status.');
          this.cdr.detectChanges();
        });
      },
    });
  }
}
