import { Component, OnInit, OnDestroy, ChangeDetectorRef, NgZone } from '@angular/core';
import { Subscription } from 'rxjs';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterModule } from '@angular/router';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { ApiService } from '../../core/services/api.service';
import { Lead } from '../../core/models/lead.interface';
import { finalize, timeout } from 'rxjs/operators';
import { ConfirmService } from '../../shared/components/confirm-modal/confirm.service';
import { AuthService } from '../../core/services/auth.service';
import { ShortcutService } from '../../core/services/shortcut.service';
import { EmptyStateComponent } from '../../shared/components/empty-state/empty-state.component';
import { ThemeService } from '../../core/services/theme.service';
import { buildDealRoute } from '../../core/utils/route.util';
import { formatDealCode } from '../../core/utils/deal-format.util';
import * as echarts from 'echarts';

@Component({
  selector: 'app-dashboard',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  templateUrl: './dashboard.component.html',
  styleUrl: './dashboard.component.css'
})
export class DashboardComponent implements OnInit, OnDestroy {
  // Action Centre state
  showActionCentre = false;
  showComplianceModal = false;
  resolvingDealId: number | null = null;

  // Analytics state
  analytics: any = { total_leads: 0, total_deals: 0, active_deals: 0, completed_deals: 0, verified_leads: 0, scam_leads: 0, total_docs: 0 };

  // India Compliance Centre state (only loaded + rendered when firm_country === 'IN')
  firmProfile: any = null;
  indiaCompliance: any = { pending_ebrc: [], iec_code: '', rodtep_rate: '' };
  indiaLoading = false;
  rodtepFobValue = '';
  rodtepResult: { fob: number; rate: number; claimable: number } | null = null;
  rodtepError = '';

  // Welcome Bar State
  showWelcomeBar = false;

  private themeSub?: Subscription;

  constructor(
    private api: ApiService,
    private http: HttpClient,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private confirmService: ConfirmService,
    private shortcutService: ShortcutService,
    public authService: AuthService,
    private router: Router,
    public themeService: ThemeService
  ) { }

  ngOnInit() {
    this.checkWelcomeBarState();
    this.fetchAnalytics();
    this.fetchFirmProfileAndCompliance();

    this.themeSub = this.themeService.themeChanged$.subscribe(() => {
      if (this.analytics?.pipeline_distribution) {
        this.initChart();
        this.initTrendChart();
      }
    });
  }

  checkWelcomeBarState() {
    // Show only if not dismissed previously
    this.showWelcomeBar = localStorage.getItem('revoxim_welcome_v1') !== '1';
  }

  dismissWelcomeBar() {
    this.showWelcomeBar = false;
    localStorage.setItem('revoxim_welcome_v1', '1');
  }


  getRoleBadgeClass(role: string): string {
    const r = role ? role.toLowerCase() : '';
    if (r.includes('exporter')) return 'badge-exporter';
    if (r.includes('importer')) return 'badge-importer';
    if (r.includes('broker')) return 'badge-broker';
    if (r.includes('mandate')) return 'badge-mandate';
    return 'badge-other';
  }

  getPlatformBadgeClass(platform: string): string {
    const p = platform.toLowerCase();
    if (p.includes('linkedin')) return 'badge-linkedin';
    if (p.includes('whatsapp')) return 'badge-whatsapp';
    if (p.includes('go4')) return 'badge-go4worldbusiness';
    return 'badge-other';
  }

  getStatusBadgeClass(status: string): string {
    const s = status ? status.toLowerCase() : 'potential';
    switch (s) {
      case 'scam': return 'badge-danger';
      case 'suspicious': return 'badge-warning';
      case 'verified': return 'badge-success';
      default: return 'badge-potential';
    }
  }

  getHealthColor(score: number): string {
    if (score >= 80) return '#22c55e'; // Green
    if (score >= 50) return '#f59e0b'; // Amber
    return '#ef4444'; // Red
  }

  // ── Analytics (Phase 6) & Charts ──────────────────────────────
  private healthChartInstance: echarts.ECharts | null = null;
  private chartInstance: echarts.ECharts | null = null;
  private trendChartInstance: echarts.ECharts | null = null;
  private resizeHandler: (() => void) | null = null;

  fetchAnalytics() {
    this.api.getDashboardAnalytics().subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.analytics = data;
          if (this.actionOwnerFilter && !this.actionOwnerOptions.some((o) => o.id === this.actionOwnerFilter)) {
            this.actionOwnerFilter = '';
          }
          this.cdr.detectChanges();
          setTimeout(() => {
            this.initChart();
            this.initTrendChart();
          }, 100);
        });
      },
      error: () => { } // Fail silently — analytics are non-critical
    });
  }

  /** Returns count of stuck deals (action_type === 'stage_stuck') from pending_actions */
  getStuckCount(): number {
    return (this.analytics.pending_actions || [])
      .filter((a: any) => a.action_type === 'stage_stuck').length;
  }

  /** Returns count of idle deals (action_type === 'no_activity') from pending_actions */
  getIdleCount(): number {
    return (this.analytics.pending_actions || [])
      .filter((a: any) => a.action_type === 'no_activity').length;
  }

  getDealsWithCostsCount(): number {
    if (this.analytics?.portfolio_pl?.deals_with_costs_count !== undefined) {
      return this.analytics.portfolio_pl.deals_with_costs_count;
    }
    return 0;
  }

  getChartTextColor() {
    return this.themeService.isDark() ? 'rgba(255,255,255,0.35)' : 'rgba(0,0,0,0.40)';
  }



  initChart() {
    const el = document.getElementById('pipelineEChart');
    if (!el) return;

    if (this.chartInstance) { this.chartInstance.dispose(); }

    const dist: Array<{ stage_name: string; count: number }> = this.analytics.pipeline_distribution || [];
    const counts = dist.map(d => d.count);

    this.chartInstance = echarts.init(el, null, { renderer: 'canvas' });

    const isDark = this.themeService.isDark();
    const axisLabelColor = this.getChartTextColor();

    const option: echarts.EChartsOption = {
      grid: { left: '130px', right: '20px', top: '8px', bottom: '8px', containLabel: false },
      xAxis: { type: 'value', show: false },
      yAxis: {
        type: 'category',
        data: ['Buyer Qualif.', 'Payment', 'Pre-Shipment', 'Export Clear.', 'Shipment', 'Post-Shipment', 'Payment Coll.'],
        axisLine: { show: false },
        axisTick: { show: false },
        axisLabel: { color: axisLabelColor, fontSize: 11 }
      },
      series: [{
        type: 'bar',
        data: counts,
        itemStyle: { color: '#00C896', borderRadius: [0, 4, 4, 0] },
        label: { show: true, position: 'right', color: axisLabelColor, fontSize: 11, formatter: '{c}' },
        barMaxWidth: 24
      }],
      backgroundColor: 'transparent'
    };

    this.chartInstance.setOption(option);
    this.attachResizeHandler();
  }

  exportToCSV() {
    // Provide a dummy method or actually export deals
  }

  initTrendChart() {
    const el = document.getElementById('closureTrendChart');
    if (!el) return;

    if (this.trendChartInstance) { this.trendChartInstance.dispose(); }

    const closures: Array<{ month_label: string; count: number }> = this.analytics.monthly_closures || [];
    const months = closures.map(c => c.month_label);
    const counts = closures.map(c => c.count);

    this.trendChartInstance = echarts.init(el, null, { renderer: 'canvas' });

    const isDark = this.themeService.isDark();
    const axisLabelColor = this.getChartTextColor();
    const splitLineColor = isDark ? 'rgba(255,255,255,0.07)' : 'rgba(0,0,0,0.06)';
    const ySplitLineColor = isDark ? 'rgba(255,255,255,0.04)' : 'rgba(0,0,0,0.06)';

    const option: echarts.EChartsOption = {
      grid: { left: '8px', right: '8px', top: '8px', bottom: '24px', containLabel: true },
      xAxis: {
        type: 'category',
        data: months,
        axisLine: { lineStyle: { color: splitLineColor } },
        axisLabel: { color: axisLabelColor, fontSize: 10 },
        axisTick: { show: false }
      },
      yAxis: {
        type: 'value',
        minInterval: 1,
        axisLabel: { color: axisLabelColor, fontSize: 10 },
        splitLine: { lineStyle: { color: ySplitLineColor } }
      },
      series: [{
        type: 'line',
        data: counts,
        smooth: true,
        symbol: 'circle', symbolSize: 6,
        lineStyle: { color: '#00C896', width: 2 },
        itemStyle: { color: '#00C896' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: isDark ? 'rgba(0,200,150,0.25)' : 'rgba(0,200,150,0.15)' },
            { offset: 1, color: isDark ? 'rgba(0,200,150,0.02)' : 'rgba(0,200,150,0.00)' }
          ])
        }
      }],
      backgroundColor: 'transparent'
    };

    this.trendChartInstance.setOption(option);
    this.attachResizeHandler();
  }

  private attachResizeHandler() {
    if (this.resizeHandler) return;
    this.resizeHandler = () => {
      this.healthChartInstance?.resize();
      this.chartInstance?.resize();
      this.trendChartInstance?.resize();
    };
    window.addEventListener('resize', this.resizeHandler);
  }

  ngOnDestroy() {
    this.themeSub?.unsubscribe();
    if (this.resizeHandler) {
      window.removeEventListener('resize', this.resizeHandler);
      this.resizeHandler = null;
    }
    this.healthChartInstance?.dispose();
    this.healthChartInstance = null;
    this.chartInstance?.dispose();
    this.chartInstance = null;
    this.trendChartInstance?.dispose();
    this.trendChartInstance = null;
  }


  navigateToDeal(productRef: number | string, leadRef: number | string, tab?: string) {
    if (!productRef || !leadRef) return;
    const userRole = this.authService.getUserRole();
    this.router.navigate(buildDealRoute(leadRef, productRef, userRole), tab ? { queryParams: { tab } } : undefined);
    this.closeActionCentre();
  }

  dealCode(item: any): string {
    return formatDealCode(item, item?.product_id);
  }

  formatPendingBadge(alert: any): string {
    switch (alert?.action_type) {
      case 'commitment_overdue':
        return 'Overdue';
      case 'commitment_critical':
        return 'Due < 1h';
      case 'commitment_due_soon':
        return 'Due Soon';
      case 'follow_up_due':
        return 'Follow Up';
      case 'stage_stuck':
        return 'Stuck';
      default:
        return 'Idle';
    }
  }

  // ── Action Centre ─────────────────────────────────────────────
  openActionCentre() {
    this.showActionCentre = true;
  }

  closeActionCentre() {
    this.showActionCentre = false;
  }


  // ── Global Compliance Centre ────────────────────────────────────

  fetchFirmProfileAndCompliance() {
    this.api.getFirmProfile().subscribe({
      next: (profile: any) => {
        this.zone.run(() => {
          this.firmProfile = profile;
          this.fetchGlobalCompliance();
          this.cdr.detectChanges();
        });
      },
      error: () => { }
    });
  }

  fetchGlobalCompliance() {
    this.indiaLoading = true;
    this.api.getExportDeclarations().subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.indiaCompliance = data; // Keep variable name for now, template binding will still work
          this.indiaLoading = false;
          this.cdr.detectChanges();
        });
      },
      error: () => { this.indiaLoading = false; }
    });
  }

  openComplianceModal() {
    this.showComplianceModal = true;
  }

  closeComplianceModal() {
    this.showComplianceModal = false;
  }

  resolveCompliance(productId: number) {
    this.resolvingDealId = productId;
    this.api.updateExportDeclarationStatus(productId, 'SUBMITTED_TO_BANK').subscribe({
      next: () => {
        this.zone.run(() => {
          this.indiaCompliance.pending_declarations = this.indiaCompliance.pending_declarations.filter(
            (r: any) => r.product_id !== productId
          );
          
          this.resolvingDealId = null;
          
          if (this.indiaCompliance.pending_declarations.length === 0) {
            this.closeComplianceModal();
          }
          
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.resolvingDealId = null;
        alert('Failed to update declaration status.');
      }
    });
  }

  calculateRodtep() {
    this.rodtepError = '';
    this.rodtepResult = null;
    const fob = parseFloat(this.rodtepFobValue.replace(/,/g, ''));
    if (isNaN(fob) || fob <= 0) {
      this.rodtepError = 'Please enter a valid FOB value.';
      return;
    }
    const rateStr = this.indiaCompliance?.rodtep_rate || '';
    if (!rateStr || rateStr.trim() === '' || rateStr.trim() === '0') {
      this.rodtepError = 'not_set';
      return;
    }
    const rate = parseFloat(rateStr);
    if (isNaN(rate)) {
      this.rodtepError = 'not_set';
      return;
    }
    this.rodtepResult = {
      fob: fob,
      rate: rate,
      claimable: fob * (rate / 100)
    };
  }

  // Indian number system: 1,50,000 format
  formatIndianNumber(n: number): string {
    if (n === null || n === undefined || isNaN(n)) return '0';
    const s = Math.round(n).toString();
    // Last 3 digits, then groups of 2
    if (s.length <= 3) return s;
    const last3 = s.slice(-3);
    const rest = s.slice(0, -3);
    const restFormatted = rest.replace(/\B(?=(\d{2})+(?!\d))/g, ',');
    return restFormatted + ',' + last3;
  }

  formatIndiaDate(dateStr: string | null | undefined): string {
    if (!dateStr) return '';
    const d = new Date(dateStr);
    const day = String(d.getDate()).padStart(2, '0');
    const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
    return `${day} ${months[d.getMonth()]} ${d.getFullYear()}`;
  }

  daysSince(dateStr: string | null | undefined): number {
    if (!dateStr) return 0;
    const ms = Date.now() - new Date(dateStr).getTime();
    return Math.floor(ms / (1000 * 60 * 60 * 24));
  }

  isValidIEC(code: string | null | undefined): boolean {
    if (!code) return false;
    // IEC: 5 uppercase letters + 4 digits + 1 uppercase letter = 10 chars
    return /^[A-Z]{5}[0-9]{4}[A-Z]{1}$/.test(code);
  }

  scrollToTable() {
    const el = document.getElementById('main-pipeline-table');
    if (el) {
      el.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  }

  actionOwnerFilter = '';

  get actionOwnerOptions(): { id: string; name: string }[] {
    const map = new Map<string, string>();
    for (const a of (this.analytics?.pending_actions || [])) {
      if (a?.owner_user_id) {
        const label = String(a.owner_name || '').trim() || `User #${a.owner_user_id}`;
        map.set(String(a.owner_user_id), label);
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

  get pendingActions(): any[] {
    const list: any[] = this.analytics?.pending_actions || [];
    if (!this.actionOwnerFilter) return list;
    return list.filter((a) => String(a?.owner_user_id || '') === this.actionOwnerFilter);
  }
}
