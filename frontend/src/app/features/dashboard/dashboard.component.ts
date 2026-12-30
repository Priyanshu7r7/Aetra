import { Component, OnInit, OnDestroy, ChangeDetectorRef, NgZone } from '@angular/core';
import { Subscription } from 'rxjs';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterModule } from '@angular/router';
import { ApiService } from '../../core/services/api.service';
import { AuthService } from '../../core/services/auth.service';
import { ThemeService } from '../../core/services/theme.service';
import { ToastService } from '../../core/services/toast.service';
import { BillingService } from '../../core/services/billing.service';
import { GovernanceService, ApprovalRequest } from '../../core/services/governance.service';
import { GlobalRemindersService } from '../../core/services/global-reminders.service';
import { Shipment, ShipmentService } from '../../core/services/shipment';
import { RecentActivityCardComponent } from './components/recent-activity-card/recent-activity-card.component';
import { buildDealRoute } from '../../core/utils/route.util';
import { formatDealCode } from '../../core/utils/deal-format.util';
import {
  PriorityQueueItem,
  buildUnifiedPriorityQueue,
  countryCodeToFlag,
  daysSinceDate,
  daysUntilDate,
  formatCompactUSD,
  formatDateShort,
  formatMilestoneLabel,
  formatOwnerWithRole,
  formatPendingBadge,
  isValidIEC,
} from './dashboard.util';
import * as echarts from 'echarts';

@Component({
  selector: 'app-dashboard',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, RecentActivityCardComponent],
  templateUrl: './dashboard.component.html',
  styleUrl: './dashboard.component.css',
})
export class DashboardComponent implements OnInit, OnDestroy {
  // Modals & UI states
  showActionCentre = false;
  showComplianceModal = false;
  resolvingDealId: number | null = null;
  exportingCsv = false;
  actionOwnerFilter = '';

  // Chart & View toggles
  closureChartMode: 'count' | 'value' = 'count';
  currencyViewMode: 'usd' | 'local' = 'usd';
  dealScopeTab: 'closed' | 'open' = 'closed';
  private dealScopeTabChosen = false;
  showOtherCostsBreakdown = false;

  // Global period filter (synced to URL query params)
  selectedPeriod: 'all' | 'this_month' | 'last_month' | 'last_3m' | 'this_quarter' | 'this_year' | 'month' = 'all';
  selectedMonth = '';

  // Paginated deal breakdown drawer
  showDealsDrawer = false;
  dealsDrawerScope: 'closed' | 'open' = 'closed';
  dealsDrawerItems: any[] = [];
  dealsDrawerTotal = 0;
  dealsDrawerPage = 1;
  dealsDrawerTotalPages = 0;
  dealsDrawerLimit = 25;
  dealsDrawerSearch = '';
  dealsDrawerSort: 'newest' | 'profit_desc' | 'margin_asc' | 'sales_desc' = 'newest';
  dealsDrawerLoading = false;
  dealsDrawerSummary: any = null;
  private drawerSearchTimer: any = null;

  // Data state
  analytics: any = {
    total_leads: 0,
    total_deals: 0,
    active_deals: 0,
    completed_deals: 0,
    verified_leads: 0,
    scam_leads: 0,
    total_docs: 0,
    unique_deals_at_risk: 0,
    total_alerts: 0,
    stuck_days_limit: 14,
    idle_days_limit: 5,
    pending_actions: [],
    compliance_alerts: [],
    top_markets: [],
    deal_aging: { fresh: 0, aging: 0, stale: 0, fresh_label: '<7d', aging_label: '7-14d', stale_label: '>14d' },
    fx_rates_used: [],
    unconverted_deals_count: 0,
    unconverted_currencies: [],
    local_currency: 'USD',
    live_rate_from_usd: 1,
  };

  firmProfile: any = null;
  complianceData: any = {
    pending_declarations: [],
    document_name: 'Export Declaration',
    deadline_days: 30,
    firm_country: '',
    iec_code: '',
  };
  complianceLoading = false;

  shipments: Shipment[] = [];
  shipmentsLoading = false;

  hasMakerChecker = false;
  pendingApprovals: ApprovalRequest[] = [];

  private themeSub?: Subscription;
  private remindersSub?: Subscription;
  private phaseChart: echarts.ECharts | null = null;
  private closureChart: echarts.ECharts | null = null;
  private resizeHandler: (() => void) | null = null;

  constructor(
    private api: ApiService,
    private authService: AuthService,
    private themeService: ThemeService,
    private toast: ToastService,
    private billingService: BillingService,
    private governanceService: GovernanceService,
    private shipmentService: ShipmentService,
    private route: ActivatedRoute,
    private router: Router,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    public reminders: GlobalRemindersService
  ) {}

  ngOnInit(): void {
    const qp = this.route.snapshot.queryParamMap;
    const p = (qp.get('period') || '').toLowerCase();
    const m = qp.get('month') || '';
    const allowed = ['all', 'this_month', 'last_month', 'last_3m', 'this_quarter', 'this_year', 'month'];
    if (allowed.includes(p)) {
      this.selectedPeriod = p as any;
    }
    if (m && /^\d{4}-\d{2}$/.test(m)) {
      this.selectedMonth = m;
      if (this.selectedPeriod === 'all') {
        this.selectedPeriod = 'month';
      }
    }
    if (this.selectedPeriod !== 'all') {
      this.dealScopeTab = 'closed';
      this.dealScopeTabChosen = true;
    }

    this.loadDashboardData();
    this.remindersSub = this.reminders.changes$.subscribe(() => this.fetchAnalytics());
    this.themeSub = this.themeService.themeChanged$.subscribe(() => {
      if (this.analytics?.pipeline_distribution) {
        this.initPhaseChart();
        this.initClosureChart();
      }
    });
  }

  ngOnDestroy(): void {
    this.themeSub?.unsubscribe();
    this.remindersSub?.unsubscribe();
    if (this.drawerSearchTimer) {
      clearTimeout(this.drawerSearchTimer);
      this.drawerSearchTimer = null;
    }
    if (this.resizeHandler) {
      window.removeEventListener('resize', this.resizeHandler);
      this.resizeHandler = null;
    }
    this.phaseChart?.dispose();
    this.phaseChart = null;
    this.closureChart?.dispose();
    this.closureChart = null;
  }

  private loadDashboardData(): void {
    this.fetchAnalytics();
    this.fetchFirmAndCompliance();
    this.fetchShipments();
    this.fetchEntitlementsAndApprovals();
  }

  private get contactsBasePath(): string {
    return '/firm/contacts';
  }

  fetchAnalytics(ownerId?: string): void {
    const activeOwner = ownerId !== undefined ? ownerId : (this.actionOwnerFilter || undefined);
    const monthParam = this.selectedPeriod === 'month' && this.selectedMonth ? this.selectedMonth : undefined;
    this.api.getDashboardAnalytics(activeOwner, this.selectedPeriod, monthParam).subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.analytics = {
            ...this.analytics,
            ...(data || {}),
            pending_actions: Array.isArray(data?.pending_actions) ? data.pending_actions : [],
            compliance_alerts: Array.isArray(data?.compliance_alerts) ? data.compliance_alerts : [],
            top_markets: Array.isArray(data?.top_markets) ? data.top_markets : [],
            fx_rates_used: Array.isArray(data?.fx_rates_used) ? data.fx_rates_used : [],
            unconverted_currencies: Array.isArray(data?.unconverted_currencies) ? data.unconverted_currencies : [],
            local_currency: (data?.local_currency || 'USD').toUpperCase(),
            live_rate_from_usd: Number(data?.live_rate_from_usd) || 1,
          };
          // Preserve known owner dropdown options across owner-filtered refreshes.
          if (!ownerId) {
            this.cachedOwnerOptions = this.buildOwnerOptions();
          }
          if (this.actionOwnerFilter && !this.actionOwnerOptions.some((o) => o.id === this.actionOwnerFilter)) {
            this.actionOwnerFilter = '';
          }
          if (!this.dealScopeTabChosen) {
            const closedTotal = Number(this.analytics?.completed_deals) || 0;
            const openTotal = Number(this.analytics?.active_deals) || 0;
            this.dealScopeTab = closedTotal === 0 && openTotal > 0 ? 'open' : 'closed';
          }
          this.cdr.detectChanges();
          setTimeout(() => {
            this.initPhaseChart();
            this.initClosureChart();
          }, 80);
        });
      },
      error: () => {
        this.toast.error('Failed to load dashboard analytics.');
      },
    });
  }

  private cachedOwnerOptions: { id: string; name: string }[] = [];

  onOwnerFilterChange(ownerId: string): void {
    this.actionOwnerFilter = ownerId;
    this.fetchAnalytics(ownerId || undefined);
    if (this.showDealsDrawer) {
      this.loadDealsDrawerPage(1);
    }
  }

  fetchFirmAndCompliance(): void {
    this.api.getFirmProfile().subscribe({
      next: (profile: any) => {
        this.zone.run(() => {
          this.firmProfile = profile;
          this.fetchGlobalCompliance();
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.fetchGlobalCompliance();
      },
    });
  }

  fetchGlobalCompliance(): void {
    this.complianceLoading = true;
    this.api.getExportDeclarations().subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.complianceData = {
            pending_declarations: Array.isArray(data?.pending_declarations) ? data.pending_declarations : [],
            document_name: data?.document_name || 'Export Declaration',
            deadline_days: Number(data?.deadline_days) || 30,
            firm_country: data?.firm_country || this.firmProfile?.firm_country || '',
            iec_code: data?.iec_code || this.firmProfile?.iec_code || '',
          };
          this.complianceLoading = false;
          if (!this.actionOwnerFilter) {
            this.cachedOwnerOptions = this.buildOwnerOptions();
          }
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.complianceLoading = false;
        this.cdr.detectChanges();
      },
    });
  }

  fetchShipments(): void {
    this.shipmentsLoading = true;
    this.shipmentService.getGlobalShipments().subscribe({
      next: (rows: Shipment[]) => {
        this.zone.run(() => {
          this.shipments = Array.isArray(rows) ? rows : [];
          this.shipmentsLoading = false;
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.shipments = [];
        this.shipmentsLoading = false;
        this.cdr.detectChanges();
      },
    });
  }

  fetchEntitlementsAndApprovals(): void {
    const role = (this.authService.getUserRole() || '').toLowerCase();
    if (role === 'buyer' || role === 'super_admin') return;
    this.billingService.getEntitlements().subscribe({
      next: (ent) => {
        this.zone.run(() => {
          this.hasMakerChecker = Array.isArray(ent?.features) && ent.features.includes('maker_checker');
          if (this.hasMakerChecker) {
            this.governanceService.listApprovals({ status: 'PENDING' }).subscribe({
              next: (rows) => {
                this.zone.run(() => {
                  this.pendingApprovals = Array.isArray(rows) ? rows : [];
                  this.governanceService.setPendingCount(this.pendingApprovals.length);
                  if (!this.actionOwnerFilter) {
                    this.cachedOwnerOptions = this.buildOwnerOptions();
                  }
                  this.cdr.detectChanges();
                });
              },
              error: () => {
                this.pendingApprovals = [];
              },
            });
          } else {
            this.pendingApprovals = [];
          }
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.hasMakerChecker = false;
      },
    });
  }

  // ── Getters ──────────────────────────────────────────────────────
  get isCostsRestricted(): boolean {
    return Boolean(this.analytics?.portfolio_pl?.costs_restricted);
  }

  get documentName(): string {
    return this.complianceData?.document_name || 'Export Declaration';
  }

  get shortDocumentName(): string {
    const raw = this.documentName;
    if (raw.includes('(')) return raw.split('(')[0].trim();
    return raw;
  }

  get pendingDeclarations(): any[] {
    return this.complianceData?.pending_declarations || [];
  }

  get activeShipmentsPreview(): Shipment[] {
    return this.shipments.slice(0, 5);
  }

  get maxMarketValue(): number {
    const markets = this.analytics?.top_markets || [];
    return markets.reduce((max: number, m: any) => Math.max(max, Number(m?.value_usd) || 0), 0);
  }

  get agingTotal(): number {
    const a = this.analytics?.deal_aging;
    if (!a) return 0;
    return (Number(a.fresh) || 0) + (Number(a.aging) || 0) + (Number(a.stale) || 0);
  }

  get stuckDaysLimit(): number {
    return Number(this.analytics?.stuck_days_limit) || 14;
  }

  get idleDaysLimit(): number {
    return Number(this.analytics?.idle_days_limit) || 5;
  }

  get showInvalidIECBanner(): boolean {
    const country = String(this.complianceData?.firm_country || this.firmProfile?.firm_country || '').toUpperCase();
    const iec = this.complianceData?.iec_code || this.firmProfile?.iec_code || '';
    return country === 'IN' && Boolean(String(iec).trim()) && !isValidIEC(iec);
  }

  get isIndiaFirm(): boolean {
    return String(this.complianceData?.firm_country || this.firmProfile?.firm_country || '').toUpperCase() === 'IN';
  }

  get filteredDeclarationsCount(): number {
    if (!this.actionOwnerFilter) return this.pendingDeclarations.length;
    return this.pendingDeclarations.filter((d: any) => String(d?.owner_user_id || '') === this.actionOwnerFilter).length;
  }

  get filteredApprovalsCount(): number {
    if (!this.hasMakerChecker) return 0;
    if (!this.actionOwnerFilter) return this.pendingApprovals.length;
    return this.pendingApprovals.filter((a: any) => String(a?.maker_user_id || '') === this.actionOwnerFilter).length;
  }

  get executiveBriefing(): string {
    const parts: string[] = [];
    const active = Number(this.analytics?.active_deals) || 0;
    const pipeVal = formatCompactUSD(this.analytics?.total_pipeline_value || 0);
    parts.push(`${active} active (${pipeVal})`);
    const apCount = this.filteredApprovalsCount;
    if (apCount > 0) {
      parts.push(`${apCount} approval${apCount === 1 ? '' : 's'}`);
    }
    const compCount = Number(this.analytics?.portfolio_pl?.deals_under_compliance_review) || 0;
    if (compCount > 0) {
      parts.push(`${compCount} compliance review`);
    }
    const declCount = this.filteredDeclarationsCount;
    if (declCount > 0) {
      parts.push(`${declCount} overdue ${this.shortDocumentName}`);
    }
    return parts.join(' · ');
  }

  get actionOwnerOptions(): { id: string; name: string }[] {
    if (this.cachedOwnerOptions.length > 0) {
      return this.cachedOwnerOptions;
    }
    return this.buildOwnerOptions();
  }

  private buildOwnerOptions(): { id: string; name: string }[] {
    const map = new Map<string, string>();
    const allSources = [
      ...(this.analytics?.compliance_alerts || []),
      ...(this.analytics?.pending_actions || []),
      ...(this.pendingDeclarations || []),
    ];
    for (const a of allSources) {
      if (a?.owner_user_id) {
        const label = String(a.owner_name || '').trim() || `User #${a.owner_user_id}`;
        map.set(String(a.owner_user_id), label);
      }
    }
    if (this.hasMakerChecker) {
      for (const ap of this.pendingApprovals) {
        if (ap?.maker_user_id) {
          map.set(String(ap.maker_user_id), ap.maker_name || `User #${ap.maker_user_id}`);
        }
      }
    }
    const nameCounts = new Map<string, number>();
    for (const name of map.values()) {
      const k = name.toLowerCase();
      nameCounts.set(k, (nameCounts.get(k) || 0) + 1);
    }
    return Array.from(map.entries())
      .map(([id, name]) => ({
        id,
        name: (nameCounts.get(name.toLowerCase()) || 0) > 1 ? `${name} (#${id})` : name,
      }))
      .sort((x, y) => x.name.localeCompare(y.name));
  }

  get unifiedQueue(): PriorityQueueItem[] {
    return buildUnifiedPriorityQueue({
      complianceAlerts: this.analytics?.compliance_alerts || [],
      pendingActions: this.analytics?.pending_actions || [],
      pendingDeclarations: this.pendingDeclarations,
      documentName: this.shortDocumentName,
      approvals: this.pendingApprovals,
      hasMakerChecker: this.hasMakerChecker,
      ownerFilter: this.actionOwnerFilter,
    });
  }

  get confirmedSanctionsMatches(): PriorityQueueItem[] {
    return this.unifiedQueue.filter((item) => item.category === 'sanctions' && item.priorityRank === 0);
  }

  get confirmedSanctionsValueUsd(): number {
    return this.confirmedSanctionsMatches.reduce((sum, item) => sum + (Number(item.valueUsd) || 0), 0);
  }

  get totalQueueCount(): number {
    return this.unifiedQueue.length;
  }

  get missingCostsCount(): number {
    const active = Number(this.analytics?.active_deals) || 0;
    return Math.max(0, active - this.activeDealsCostedCount);
  }

  get localCurrency(): string {
    return (this.analytics?.local_currency || 'USD').toUpperCase();
  }

  get hasLocalCurrencyToggle(): boolean {
    return this.localCurrency !== 'USD';
  }

  get activeCurrencyCode(): string {
    return this.currencyViewMode === 'local' && this.hasLocalCurrencyToggle ? this.localCurrency : 'USD';
  }

  get liveRateFromUSD(): number {
    return Number(this.analytics?.live_rate_from_usd) || 1;
  }

  get fxSummaryInline(): string {
    if (this.currencyViewMode === 'local' && this.hasLocalCurrencyToggle) {
      if (this.dealScopeTab === 'closed') {
        const b = this.financialIntel?.realized;
        const cnt = Number(b?.locked_fx_count) || 0;
        const dMin = b?.locked_fx_date_min;
        const dMax = b?.locked_fx_date_max;
        if (cnt > 0 && dMin) {
          const dateNote = dMax && dMax !== dMin ? `${dMin} – ${dMax}` : dMin;
          return `Closed deals locked at closing-day ${this.localCurrency} rate (${dateNote})`;
        }
        if (cnt > 0) {
          return `Closed deals locked at closing-day ${this.localCurrency} rate`;
        }
        return `Pending live FX sync to lock closed deals: 1 USD = ${this.localCurrency} ${this.liveRateFromUSD.toFixed(2)}`;
      }
      return `Open deals at live rate: 1 USD = ${this.localCurrency} ${this.liveRateFromUSD.toFixed(2)}`;
    }
    const parts: string[] = [];
    const rates: string[] = this.analytics?.fx_rates_used || [];
    if (rates.length === 1) {
      parts.push(`FX: ${rates[0]}`);
    } else if (rates.length > 1) {
      parts.push(`FX: ${rates[0]} (+${rates.length - 1} more)`);
    } else {
      parts.push('FX: USD native');
    }
    if (!this.isCostsRestricted && this.missingCostsCount > 0) {
      parts.push(`${this.missingCostsCount} open deal${this.missingCostsCount === 1 ? '' : 's'} missing costs`);
    }
    const unconverted = Number(this.analytics?.unconverted_deals_count) || 0;
    if (unconverted > 0) {
      parts.push(`${unconverted} unconverted`);
    }
    return parts.join(' · ');
  }

  get fxFreshnessLabel(): string {
    if (this.currencyViewMode === 'local' && this.hasLocalCurrencyToggle && this.dealScopeTab === 'closed' && (Number(this.financialIntel?.realized?.locked_fx_count) || 0) > 0) {
      return 'Frozen on close date — daily FX swings will not change realized profit';
    }
    if (!this.analytics?.fx_source_live) {
      return 'Offline fallback FX rates';
    }
    const raw = this.analytics?.fx_last_updated;
    if (!raw) return 'open.er-api.com · live rates';
    const diffMins = Math.max(0, Math.floor((Date.now() - new Date(raw).getTime()) / 60000));
    if (diffMins < 1) return 'open.er-api.com · synced just now';
    if (diffMins < 60) return `open.er-api.com · synced ${diffMins}m ago`;
    const hrs = Math.floor(diffMins / 60);
    return `open.er-api.com · synced ${hrs}h ago`;
  }

  get financialIntel(): any {
    return this.analytics?.financial_intel || null;
  }

  get paymentRisk(): any {
    return this.financialIntel?.payment_risk || null;
  }

  get paymentRiskTotalUsd(): number {
    const pr = this.paymentRisk;
    if (!pr) return 0;
    return (Number(pr.secured_usd) || 0) + (Number(pr.credit_exposure_usd) || 0);
  }

  get paymentSecuredPct(): number {
    const pr = this.paymentRisk;
    if (!pr) return 0;
    const total = this.paymentRiskTotalUsd;
    if (total <= 0) return 0;
    return Math.round(((Number(pr.secured_usd) || 0) / total) * 100);
  }

  get paymentExposurePct(): number {
    if (this.paymentRiskTotalUsd <= 0) return 0;
    return Math.max(0, 100 - this.paymentSecuredPct);
  }

  get marginHealth(): any {
    return this.financialIntel?.margin_health || null;
  }

  get marginHealthTotal(): number {
    const mh = this.marginHealth;
    if (!mh) return 0;
    return (Number(mh.healthy_count) || 0) + (Number(mh.thin_count) || 0) + (Number(mh.loss_count) || 0);
  }

  marginSegmentPct(count: number | null | undefined): number {
    const total = this.marginHealthTotal;
    if (total <= 0) return 0;
    return ((Number(count) || 0) / total) * 100;
  }

  get bestStandoutDeal(): any {
    return this.financialIntel?.standout_deals?.best_deal || null;
  }

  get worstStandoutDeal(): any {
    return this.financialIntel?.standout_deals?.worst_deal || null;
  }

  openSanctionsStripAction(): void {
    const matches = this.confirmedSanctionsMatches;
    if (matches.length === 1) {
      this.handleQueueItem(matches[0]);
      return;
    }
    this.openActionCentre();
  }

  get activeFinancialBucket(): any {
    if (!this.financialIntel) return null;
    return this.dealScopeTab === 'closed'
      ? this.financialIntel.realized
      : this.financialIntel.projected;
  }

  setCurrencyViewMode(mode: 'usd' | 'local'): void {
    this.currencyViewMode = mode;
  }

  finAmount(usdVal: number | null | undefined, localVal: number | null | undefined): number {
    if (this.currencyViewMode === 'local' && this.hasLocalCurrencyToggle) {
      return Number(localVal ?? (Number(usdVal || 0) * this.liveRateFromUSD)) || 0;
    }
    return Number(usdVal) || 0;
  }

  private currencySymbol(code: string): string {
    const map: Record<string, string> = {
      USD: '$', INR: '₹', EUR: '€', GBP: '£', AUD: 'A$', CAD: 'C$', SGD: 'S$', JPY: '¥', CNY: '¥',
    };
    return map[code] || `${code} `;
  }

  formatFinMoney(usdVal: number | null | undefined, localVal?: number | null | undefined, showPlus = false): string {
    const code = this.activeCurrencyCode;
    const val = this.finAmount(usdVal, localVal);
    const abs = Math.abs(val);
    const sign = val < 0 ? '-' : (showPlus && val > 0 ? '+' : '');
    const locale = code === 'INR' ? 'en-IN' : 'en-US';
    const formatted = Math.round(abs).toLocaleString(locale);
    return `${sign}${this.currencySymbol(code)}${formatted}`;
  }

  compactFinMoney(usdVal: number | null | undefined, localVal?: number | null | undefined): string {
    const code = this.activeCurrencyCode;
    if (code === 'USD') {
      return formatCompactUSD(usdVal);
    }
    const val = this.finAmount(usdVal, localVal);
    const abs = Math.abs(val);
    const sign = val < 0 ? '-' : '';
    const sym = this.currencySymbol(code);
    if (code === 'INR') {
      if (abs >= 1e7) return `${sign}${sym}${(abs / 1e7).toFixed(2)}Cr`;
      if (abs >= 1e5) return `${sign}${sym}${(abs / 1e5).toFixed(2)}L`;
      if (abs >= 1e3) return `${sign}${sym}${(abs / 1e3).toFixed(1)}K`;
      return `${sign}${sym}${Math.round(abs)}`;
    }
    if (abs >= 1e9) return `${sign}${sym}${(abs / 1e9).toFixed(2)}B`;
    if (abs >= 1e6) return `${sign}${sym}${(abs / 1e6).toFixed(2)}M`;
    if (abs >= 1e3) return `${sign}${sym}${(abs / 1e3).toFixed(1)}K`;
    return `${sign}${sym}${Math.round(abs)}`;
  }

  setDealScopeTab(tab: 'closed' | 'open'): void {
    this.dealScopeTab = tab;
    this.dealScopeTabChosen = true;
    this.showOtherCostsBreakdown = false;
  }

  get fxTooltip(): string {
    const rates: string[] = this.analytics?.fx_rates_used || [];
    if (!rates.length) return 'All valued deals are in USD.';
    return `FX rates applied:\n${rates.join('\n')}`;
  }

  get activeDealsCostedCount(): number {
    const pl = this.analytics?.portfolio_pl;
    if (!pl) return 0;
    return Number(pl.active_deals_with_costs ?? pl.deals_with_costs_tracked ?? 0);
  }

  get closedCostedCount(): number {
    return Number(this.analytics?.portfolio_pl?.closed_costed_deals || 0);
  }

  get hasCostedMargin(): boolean {
    return Boolean(this.analytics?.portfolio_pl?.has_costed_margin);
  }

  // ── Formatting wrappers ──────────────────────────────────────────
  compactUSD(v: number | null | undefined): string {
    return formatCompactUSD(v);
  }

  formatDate(d?: string | null): string {
    return formatDateShort(d);
  }

  daysSince(d?: string | null): number {
    return daysSinceDate(d);
  }

  daysUntil(d?: string | null): number | null {
    return daysUntilDate(d);
  }

  flagFor(code?: string | null): string {
    return countryCodeToFlag(code);
  }

  milestoneLabel(raw?: string | null): string {
    return formatMilestoneLabel(raw);
  }

  dealCode(item: any): string {
    return formatDealCode(item, item?.product_id);
  }

  ownerBadge(item: PriorityQueueItem): string {
    return formatOwnerWithRole(item?.ownerName, item?.ownerRole, item?.ownerManagerName);
  }

  pendingBadge(actionType: string): string {
    return formatPendingBadge(actionType);
  }

  agingPct(count: number): number {
    const total = this.agingTotal;
    if (!total || count <= 0) return 0;
    return Math.round((count / total) * 100);
  }

  marketBarPct(val: number): number {
    const max = this.maxMarketValue;
    if (max <= 0 || val <= 0) return 4;
    return Math.max(6, Math.round((val / max) * 100));
  }

  // ── Navigation & Actions ─────────────────────────────────────────
  navigateToContacts(queryParams?: Record<string, string | number>): void {
    this.router.navigate([this.contactsBasePath], queryParams ? { queryParams } : undefined);
  }

  navigateToDeal(productRef?: number | string, leadRef?: number | string, tab?: string): void {
    if (!productRef || !leadRef) return;
    const role = this.authService.getUserRole();
    this.router.navigate(
      buildDealRoute(leadRef, productRef, role),
      tab ? { queryParams: { tab } } : undefined
    );
    this.closeActionCentre();
  }

  showSeenOverruns = false;

  private get seenOverrunsKey(): string {
    const user = this.authService.getCurrentUser();
    const id = user?.id || user?.email || 'default';
    return `revoxim_seen_overruns_${id}`;
  }

  private loadSeenOverruns(): Record<string, number> {
    try {
      const raw = localStorage.getItem(this.seenOverrunsKey);
      return raw ? JSON.parse(raw) : {};
    } catch {
      return {};
    }
  }

  private overrunDealKey(od: any): string {
    return String(od?.product_public_id || od?.product_id || '');
  }

  isOverrunSeen(od: any): boolean {
    const key = this.overrunDealKey(od);
    if (!key) return false;
    const seen = this.loadSeenOverruns();
    const amt = Math.round((Number(od?.overrun_usd) || 0) * 100) / 100;
    return seen[key] !== undefined && seen[key] === amt;
  }

  visibleOverrunDeals(bucket: any): any[] {
    const list = bucket?.actual_variance?.overrun_deals || [];
    if (this.showSeenOverruns) return list;
    return list.filter((od: any) => !this.isOverrunSeen(od));
  }

  seenOverrunCount(bucket: any): number {
    const list = bucket?.actual_variance?.overrun_deals || [];
    return list.filter((od: any) => this.isOverrunSeen(od)).length;
  }

  markOverrunSeen(od: any, event?: Event): void {
    event?.stopPropagation();
    const key = this.overrunDealKey(od);
    if (!key) return;
    const seen = this.loadSeenOverruns();
    seen[key] = Math.round((Number(od?.overrun_usd) || 0) * 100) / 100;
    try {
      localStorage.setItem(this.seenOverrunsKey, JSON.stringify(seen));
    } catch {
      // ignore storage quota / privacy mode errors
    }
  }

  unmarkOverrunSeen(od: any, event?: Event): void {
    event?.stopPropagation();
    const key = this.overrunDealKey(od);
    if (!key) return;
    const seen = this.loadSeenOverruns();
    delete seen[key];
    try {
      localStorage.setItem(this.seenOverrunsKey, JSON.stringify(seen));
    } catch {
      // ignore
    }
  }

  openUncostedDeal(bucket?: any): void {
    const fi = this.financialIntel;
    const primary = bucket || this.activeFinancialBucket;
    const fallbackBucket = this.dealScopeTab === 'closed' ? fi?.projected : fi?.realized;
    const target = primary?.uncosted_deals?.[0] || fallbackBucket?.uncosted_deals?.[0];
    if (target) {
      this.navigateToDeal(target.product_public_id || target.product_id, target.lead_public_id || target.lead_id, 'financials');
      return;
    }
    this.navigateToContacts({ filter: 'cost_missing' });
  }

  handleQueueItem(item: PriorityQueueItem): void {
    if (item.category === 'approval' && item.approvalId) {
      this.closeActionCentre();
      this.router.navigate(['/firm/approvals'], { queryParams: { id: item.approvalId } });
      return;
    }
    if (item.category === 'declaration' && item.declarationProductId) {
      this.resolveCompliance(item.declarationProductId);
      return;
    }
    this.navigateToDeal(item.productRef, item.leadRef, item.tab);
  }

  openShipmentDeal(s: Shipment): void {
    if (s.lead_public_id || s.lead_id) {
      this.navigateToDeal(s.product_public_id || s.product_id, s.lead_public_id || s.lead_id, 'cargo');
      return;
    }
    this.router.navigate(['/firm/shipments']);
  }

  openActionCentre(): void {
    this.showActionCentre = true;
  }

  openFullActionCentre(): void {
    this.showActionCentre = false;
    this.router.navigate(['/firm/action-centre']);
  }

  closeActionCentre(): void {
    this.showActionCentre = false;
  }

  openComplianceModal(): void {
    this.showComplianceModal = true;
  }

  closeComplianceModal(): void {
    this.showComplianceModal = false;
  }

  resolveCompliance(productId: number): void {
    if (!productId || this.resolvingDealId === productId) return;
    this.resolvingDealId = productId;
    this.api.updateExportDeclarationStatus(productId, 'CLEARED').subscribe({
      next: () => {
        this.zone.run(() => {
          this.complianceData.pending_declarations = this.pendingDeclarations.filter(
            (r: any) => r.product_id !== productId
          );
          this.resolvingDealId = null;
          this.toast.success(`${this.shortDocumentName} marked as cleared.`);
          if (this.pendingDeclarations.length === 0) {
            this.closeComplianceModal();
          }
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

  get isPeriodFiltered(): boolean {
    return Boolean(this.analytics?.is_period_filtered);
  }

  get periodLabel(): string {
    return this.analytics?.period_label || 'All Time';
  }

  private syncPeriodQueryParams(): void {
    const queryParams: Record<string, string | null> = {
      period: this.selectedPeriod === 'all' ? null : this.selectedPeriod,
      month: this.selectedPeriod === 'month' && this.selectedMonth ? this.selectedMonth : null,
    };
    this.router.navigate([], {
      relativeTo: this.route,
      queryParams,
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
  }

  onPeriodFilterChange(newPeriod: string): void {
    this.selectedPeriod = newPeriod as any;
    if (newPeriod === 'month') {
      if (!this.selectedMonth) {
        const now = new Date();
        this.selectedMonth = `${now.getUTCFullYear()}-${String(now.getUTCMonth() + 1).padStart(2, '0')}`;
      }
    } else {
      this.selectedMonth = '';
    }
    if (this.selectedPeriod !== 'all') {
      this.dealScopeTab = 'closed';
      this.dealScopeTabChosen = true;
    }
    this.syncPeriodQueryParams();
    this.fetchAnalytics();
    if (this.showDealsDrawer) {
      this.loadDealsDrawerPage(1);
    }
  }

  onMonthInputChange(monthVal: string): void {
    if (!monthVal || !/^\d{4}-\d{2}$/.test(monthVal)) return;
    this.selectedPeriod = 'month';
    this.selectedMonth = monthVal;
    this.dealScopeTab = 'closed';
    this.dealScopeTabChosen = true;
    this.syncPeriodQueryParams();
    this.fetchAnalytics();
    if (this.showDealsDrawer) {
      this.loadDealsDrawerPage(1);
    }
  }

  clearPeriodFilter(): void {
    this.selectedPeriod = 'all';
    this.selectedMonth = '';
    this.syncPeriodQueryParams();
    this.fetchAnalytics();
    if (this.showDealsDrawer) {
      this.loadDealsDrawerPage(1);
    }
  }

  openDealsDrawer(scope: 'closed' | 'open'): void {
    if (this.isCostsRestricted) return;
    this.dealsDrawerScope = scope;
    this.dealsDrawerSearch = '';
    this.dealsDrawerSort = 'newest';
    this.dealsDrawerPage = 1;
    this.showDealsDrawer = true;
    this.loadDealsDrawerPage(1);
  }

  closeDealsDrawer(): void {
    this.showDealsDrawer = false;
  }

  loadDealsDrawerPage(page: number): void {
    this.dealsDrawerLoading = true;
    this.dealsDrawerPage = Math.max(1, page);
    this.api.getAnalyticsDeals({
      scope: this.dealsDrawerScope,
      period: this.selectedPeriod,
      month: this.selectedPeriod === 'month' ? this.selectedMonth : undefined,
      ownerId: this.actionOwnerFilter || undefined,
      q: this.dealsDrawerSearch,
      sort: this.dealsDrawerSort,
      page: this.dealsDrawerPage,
      limit: this.dealsDrawerLimit,
    }).subscribe({
      next: (res: any) => {
        this.zone.run(() => {
          this.dealsDrawerItems = Array.isArray(res?.items) ? res.items : [];
          this.dealsDrawerTotal = Number(res?.total) || 0;
          this.dealsDrawerPage = Number(res?.page) || 1;
          this.dealsDrawerTotalPages = Number(res?.total_pages) || 0;
          this.dealsDrawerSummary = res?.summary || null;
          this.dealsDrawerLoading = false;
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.zone.run(() => {
          this.dealsDrawerLoading = false;
          this.toast.error('Failed to load deal breakdown.');
          this.cdr.detectChanges();
        });
      },
    });
  }

  onDealsDrawerSearchChange(q: string): void {
    this.dealsDrawerSearch = q;
    if (this.drawerSearchTimer) {
      clearTimeout(this.drawerSearchTimer);
    }
    this.drawerSearchTimer = setTimeout(() => {
      this.loadDealsDrawerPage(1);
    }, 250);
  }

  onDealsDrawerSortChange(sort: 'newest' | 'profit_desc' | 'margin_asc' | 'sales_desc'): void {
    this.dealsDrawerSort = sort;
    this.loadDealsDrawerPage(1);
  }

  exportToCSV(): void {
    if (this.exportingCsv) return;
    this.exportingCsv = true;
    const monthParam = this.selectedPeriod === 'month' && this.selectedMonth ? this.selectedMonth : undefined;
    this.api.exportDealsCSV(this.actionOwnerFilter || undefined, this.selectedPeriod, monthParam).subscribe({
      next: (blob: Blob) => {
        this.zone.run(() => {
          const url = window.URL.createObjectURL(blob);
          const a = document.createElement('a');
          const stamp = new Date().toISOString().slice(0, 10);
          a.href = url;
          a.download = `Revoxim_Deals_${stamp}.csv`;
          document.body.appendChild(a);
          a.click();
          document.body.removeChild(a);
          window.URL.revokeObjectURL(url);
          this.exportingCsv = false;
          this.toast.success('Deals CSV exported.');
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.zone.run(() => {
          this.exportingCsv = false;
          this.toast.error('Failed to export deals CSV.');
          this.cdr.detectChanges();
        });
      },
    });
  }

  setClosureChartMode(mode: 'count' | 'value'): void {
    if (this.closureChartMode === mode) return;
    this.closureChartMode = mode;
    this.initClosureChart();
  }

  // ── ECharts ──────────────────────────────────────────────────────
  private getChartTextColor(): string {
    return this.themeService.isDark() ? 'rgba(255,255,255,0.58)' : 'rgba(15,23,42,0.62)';
  }

  private initPhaseChart(): void {
    const el = document.getElementById('pipelineEChart');
    if (!el) return;
    if (this.phaseChart) {
      this.phaseChart.dispose();
    }

    const shortNames: Record<number, string> = {
      1: '1. Buyer Qualif.',
      2: '2. Payment',
      3: '3. Pre-Shipment',
      4: '4. Export Clear.',
      5: '5. Shipment',
      6: '6. Post-Ship.',
      7: '7. Collection',
    };
    const dist: Array<{ stage_number: number; stage_name: string; count: number; value_usd: number; has_stuck: boolean }> =
      this.analytics?.pipeline_distribution || [];
    const ordered = [1, 2, 3, 4, 5, 6, 7].map((n) => {
      const found = dist.find((d) => d.stage_number === n);
      return found || { stage_number: n, stage_name: shortNames[n], count: 0, value_usd: 0, has_stuck: false };
    });

    const isDark = this.themeService.isDark();
    const axisColor = this.getChartTextColor();

    this.phaseChart = echarts.init(el, null, { renderer: 'canvas' });
    this.phaseChart.setOption({
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        backgroundColor: isDark ? '#1e2335' : '#ffffff',
        borderColor: isDark ? 'rgba(255,255,255,0.12)' : 'rgba(15,23,42,0.12)',
        textStyle: { color: isDark ? '#f8fafc' : '#0f172a', fontSize: 12 },
        formatter: (params: any) => {
          const idx = Array.isArray(params) ? params[0]?.dataIndex : params?.dataIndex;
          const row = ordered[idx];
          if (!row) return '';
          const stuckNote = row.has_stuck ? '<br/><span style="color:#f59e0b">● Contains stuck deals</span>' : '';
          return `<strong>${row.stage_name}</strong><br/>Deals: ${row.count}<br/>Value: ${formatCompactUSD(row.value_usd)}${stuckNote}<br/><span style="opacity:0.65">Click to filter Contacts</span>`;
        },
      },
      grid: { left: 122, right: 92, top: 8, bottom: 8, containLabel: false },
      xAxis: { type: 'value', show: false },
      yAxis: {
        type: 'category',
        inverse: true,
        data: ordered.map((d) => (d.has_stuck ? `${shortNames[d.stage_number]}  ●` : shortNames[d.stage_number])),
        axisLine: { show: false },
        axisTick: { show: false },
        axisLabel: {
          color: (val: string) => (val.includes('●') ? '#f59e0b' : axisColor),
          fontSize: 11.5,
          fontWeight: 500,
        },
      },
      series: [
        {
          type: 'bar',
          barMaxWidth: 20,
          cursor: 'pointer',
          data: ordered.map((d) => ({
            value: d.count,
            itemStyle: {
              color: d.has_stuck ? '#f59e0b' : '#00c896',
              borderRadius: [0, 6, 6, 0],
              opacity: d.count > 0 ? 0.92 : 0.2,
            },
          })),
          label: {
            show: true,
            position: 'right',
            color: axisColor,
            fontSize: 11,
            formatter: (params: any) => {
              const row = ordered[params.dataIndex];
              if (!row || row.count === 0) return '0';
              return row.value_usd > 0 ? `${row.count} · ${formatCompactUSD(row.value_usd)}` : `${row.count}`;
            },
          },
        },
      ],
    });

    this.phaseChart.on('click', (params: any) => {
      const row = ordered[params.dataIndex];
      if (row) {
        this.zone.run(() => this.navigateToContacts({ stage: row.stage_number }));
      }
    });

    this.attachResizeHandler();
  }

  private initClosureChart(): void {
    const el = document.getElementById('closureTrendChart');
    if (!el) return;
    if (this.closureChart) {
      this.closureChart.dispose();
    }

    const closures: Array<{ month_key?: string; month_label: string; count: number; value_usd?: number }> =
      this.analytics?.monthly_closures || [];
    const labels = closures.map((c) => c.month_label.replace(' 20', " '"));
    const isCount = this.closureChartMode === 'count';
    const activeMonthKey = this.selectedPeriod === 'month' ? this.selectedMonth : '';
    const values = closures.map((c) => {
      const raw = isCount ? Math.max(0, Number(c.count) || 0) : Math.max(0, Number(c.value_usd) || 0);
      const isSelected = Boolean(activeMonthKey && c.month_key === activeMonthKey);
      const dimmed = Boolean(activeMonthKey && c.month_key !== activeMonthKey);
      if (isSelected) {
        return {
          value: raw,
          itemStyle: {
            color: '#f59e0b',
            borderRadius: [5, 5, 0, 0],
          },
        };
      }
      if (dimmed) {
        return {
          value: raw,
          itemStyle: {
            color: isCount ? 'rgba(0,200,150,0.28)' : 'rgba(99,102,241,0.28)',
            borderRadius: [5, 5, 0, 0],
          },
        };
      }
      return raw;
    });

    const isDark = this.themeService.isDark();
    const axisColor = this.getChartTextColor();
    const splitLineColor = isDark ? 'rgba(255,255,255,0.06)' : 'rgba(15,23,42,0.08)';

    this.closureChart = echarts.init(el, null, { renderer: 'canvas' });
    this.closureChart.setOption({
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        backgroundColor: isDark ? '#1e2335' : '#ffffff',
        borderColor: isDark ? 'rgba(255,255,255,0.12)' : 'rgba(15,23,42,0.12)',
        textStyle: { color: isDark ? '#f8fafc' : '#0f172a', fontSize: 12 },
        formatter: (params: any) => {
          const idx = Array.isArray(params) ? params[0]?.dataIndex : params?.dataIndex;
          const row = closures[idx];
          if (!row) return '';
          return `<strong>${row.month_label}</strong><br/>Closed: ${row.count} deal${row.count === 1 ? '' : 's'}<br/>Value: ${formatCompactUSD(row.value_usd || 0)}`;
        },
      },
      grid: { left: 8, right: 10, top: 12, bottom: 24, containLabel: true },
      xAxis: {
        type: 'category',
        data: labels,
        axisLine: { lineStyle: { color: splitLineColor } },
        axisTick: { show: false },
        axisLabel: { color: axisColor, fontSize: 10 },
      },
      yAxis: {
        type: 'value',
        min: 0,
        minInterval: isCount ? 1 : undefined,
        axisLabel: {
          color: axisColor,
          fontSize: 10,
          formatter: (v: number) => (isCount ? String(Math.round(v)) : formatCompactUSD(v)),
        },
        splitLine: { lineStyle: { color: splitLineColor } },
      },
      series: [
        {
          type: 'bar',
          data: values,
          barMaxWidth: 22,
          cursor: 'pointer',
          itemStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: isCount ? '#00c896' : '#6366f1' },
              { offset: 1, color: isCount ? 'rgba(0,200,150,0.45)' : 'rgba(99,102,241,0.45)' },
            ]),
            borderRadius: [5, 5, 0, 0],
          },
        },
      ],
    });

    this.closureChart.on('click', (params: any) => {
      const monthKey = closures[params.dataIndex]?.month_key;
      if (!monthKey) return;
      this.zone.run(() => {
        if (this.selectedPeriod === 'month' && this.selectedMonth === monthKey) {
          this.clearPeriodFilter();
        } else {
          this.onMonthInputChange(monthKey);
        }
      });
    });

    this.attachResizeHandler();
  }

  private attachResizeHandler(): void {
    if (this.resizeHandler) return;
    this.resizeHandler = () => {
      this.phaseChart?.resize();
      this.closureChart?.resize();
    };
    window.addEventListener('resize', this.resizeHandler);
  }
}
