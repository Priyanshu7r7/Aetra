import { Component, Input, Output, EventEmitter, OnInit, OnDestroy, ChangeDetectorRef, HostListener } from '@angular/core';
import { CommonModule } from '@angular/common';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Subscription } from 'rxjs';
import { ApiService } from '../../../../core/services/api.service';
import { AuthService } from '../../../../core/services/auth.service';
import { ComplianceAdvisory } from '../../../../core/models/document-workspace.models';

export interface ProductIntelligenceFTA {
  agreement_name: string;
  duty_percent: number | null;
  certificate?: string;
  issuing_authority?: string;
}

export interface ProductIntelligenceSources {
  tariffs: string;
  fta_rate: string;
  taxes: string;
  compliance: string;
  advisories: string;
  playbook: string;
}

export interface ProductIntelligenceDocSuggestion {
  slot_key: string;
  label: string;
  reason: string;
  already_added: boolean;
}

export interface TariffSnapshot {
  id: number;
  product_id: number;
  captured_by_name: string;
  origin_country: string;
  destination_country: string;
  hs_code: string;
  national_hs_code?: string;
  duty_kind: string;
  fta_duty_kind?: string;
  mfn_rate_percent: number | null;
  fta_rate_percent: number | null;
  raw_mfn_text?: string;
  raw_fta_text?: string;
  applied_rate_type?: string;
  applied_duty_amount?: number | null;
  deal_value: number;
  currency: string;
  source: string;
  source_label?: string;
  data_year?: number;
  fta_name?: string;
  program_matched?: string;
  certificate_required?: string;
  footnotes?: string[];
  note?: string;
  snapshot_sha256: string;
  created_at: string;
}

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

export interface TradeRemedyAdvisory {
  kind: string;
  label: string;
  reason: string;
}

export interface ProductIntelligence {
  product_id: number;
  product_name: string;
  hs_code: string;
  origin_country: string;
  destination_country: string;
  origin_name?: string;
  destination_name?: string;
  import_duty_percent: number | null;
  fta_rate_percent: number | null;
  vat_percent: number | null;
  vat_name?: string;
  vat_note?: string;
  vat_year?: number;
  anti_dumping_duty: number | null;
  export_taxes: number | null;
  data_year?: number;
  national_hs_code?: string;
  raw_mfn_text?: string;
  raw_fta_text?: string;
  duty_kind?: string;
  fta_duty_kind?: string;
  source_label?: string;
  tariff_footnotes?: string[];
  confidence_level?: 'official_verified' | 'global_estimate' | 'verify_required' | string;
  confidence_label?: string;
  confidence_reason?: string;
  hs_candidates?: TariffCandidate[];
  remedy_advisories?: TradeRemedyAdvisory[];
  prohibited_status: string;
  free_trade_agreements: ProductIntelligenceFTA[];
  non_tariff_barriers: string[];
  workflow_steps: string[];
  identified_components: string[];
  required_certificates: string[];
  clearing_agencies: string[];
  legal_references?: string[];
  checklist_suggestions?: ProductIntelligenceDocSuggestion[];
  wto_notices?: ComplianceAdvisory[];
  summary: string;
  sources?: ProductIntelligenceSources;
  from_cache?: boolean;
  last_updated?: string;
}

@Component({
  selector: 'app-product-intelligence-modal',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './product-intelligence-modal.component.html',
  styleUrls: ['./product-intelligence-modal.component.css']
})
export class ProductIntelligenceModalComponent implements OnInit, OnDestroy {
  @Input() productId!: number;
  @Input() productName: string = '';
  @Input() canViewCosts: boolean = true;
  @Output() close = new EventEmitter<void>();
  @Output() checklistUpdated = new EventEmitter<void>();
  @Output() pnlUpdated = new EventEmitter<void>();

  intelligence: ProductIntelligence | null = null;
  snapshots: TariffSnapshot[] = [];
  isUnlocked = false;
  isStaleLane = false;
  isUnlocking = false;
  tokenCost = 1;
  tokensBalance: number | null = null;
  unlockVersion = 0;
  unlockedAt: string | null = null;
  activeTab: 'overview' | 'steps' | 'audit' = 'overview';
  isExpanded = false;
  isLoading = true;
  isRefreshing = false;
  isSavingSnapshot = false;
  isDownloadingPdf = false;
  selectingHSCode = '';
  applyingRateType: '' | 'mfn' | 'fta' = '';
  addingSlotKey = '';
  refreshCooldownSec = 0;
  actionMessage = '';
  actionError = '';
  error = '';

  loadingSteps = [
    'Evaluating 198-country deterministic compliance rules...',
    'Checking UK/US/CA/EU official schedules & World Bank WITS...',
    'Pulling live WTO ePing SPS/TBT notices...',
    'Translating verified facts for this exact shipment...'
  ];
  currentStep = 0;
  private stepInterval: ReturnType<typeof setInterval> | null = null;
  private cooldownInterval: ReturnType<typeof setInterval> | null = null;
  private timeoutId: ReturnType<typeof setTimeout> | null = null;
  private activeSub?: Subscription;

  constructor(
    private http: HttpClient,
    private api: ApiService,
    private authService: AuthService,
    private cdr: ChangeDetectorRef
  ) {}

  ngOnInit(): void {
    this.fetchIntelligence(false);
  }

  @HostListener('document:keydown.escape')
  onEscapeKey(): void {
    this.close.emit();
  }

  ngOnDestroy(): void {
    this.clearTimers();
    if (this.cooldownInterval) {
      clearInterval(this.cooldownInterval);
      this.cooldownInterval = null;
    }
    this.activeSub?.unsubscribe();
  }

  private startCooldown(seconds: number): void {
    if (this.cooldownInterval) {
      clearInterval(this.cooldownInterval);
      this.cooldownInterval = null;
    }
    this.refreshCooldownSec = Math.max(1, Math.ceil(seconds));
    this.cooldownInterval = setInterval(() => {
      this.refreshCooldownSec = Math.max(0, this.refreshCooldownSec - 1);
      if (this.refreshCooldownSec === 0 && this.cooldownInterval) {
        clearInterval(this.cooldownInterval);
        this.cooldownInterval = null;
      }
      this.cdr.detectChanges();
    }, 1000);
  }

  private clearTimers(): void {
    if (this.stepInterval) {
      clearInterval(this.stepInterval);
      this.stepInterval = null;
    }
    if (this.timeoutId) {
      clearTimeout(this.timeoutId);
      this.timeoutId = null;
    }
  }

  private startLoadingAnimation(): void {
    this.currentStep = 0;
    this.stepInterval = setInterval(() => {
      if (this.currentStep < this.loadingSteps.length - 1) {
        this.currentStep++;
        this.cdr.detectChanges();
      }
    }, 1800);

    this.timeoutId = setTimeout(() => {
      if (this.isLoading) {
        this.activeSub?.unsubscribe();
        this.isLoading = false;
        this.isRefreshing = false;
        this.error = 'The intelligence scan timed out. Please retry in a moment.';
        this.cdr.detectChanges();
      }
    }, 45000);
  }

  private getHeaders(): { headers: HttpHeaders } {
    const token = this.authService.getToken() || localStorage.getItem('revoxim_auth_token') || '';
    return { headers: new HttpHeaders({ Authorization: `Bearer ${token}` }) };
  }

  formatPercent(value: number | null | undefined): string {
    if (value === null || value === undefined || Number.isNaN(value)) return '—';
    return `${Number(value).toFixed(value % 1 === 0 ? 0 : 1)}%`;
  }

  formatDutyValue(numeric: number | null | undefined, rawText?: string, dutyKind?: string): string {
    if (rawText && (dutyKind === 'specific' || dutyKind === 'compound')) return rawText;
    if (numeric !== null && numeric !== undefined && !Number.isNaN(numeric)) {
      return `${Number(numeric).toFixed(numeric % 1 === 0 ? 0 : 1)}%`;
    }
    return rawText || '—';
  }

  get tariffSourceLabel(): string {
    if (this.intelligence?.source_label) return this.intelligence.source_label;
    const src = this.intelligence?.sources?.tariffs;
    const yr = this.intelligence?.data_year;
    if (src === 'uk_hmrc_live') return 'Official Live · UK HMRC';
    if (src === 'us_itc_live') return 'Official Live · USITC HTS';
    if (src === 'ca_cbsa_live') return 'Official Live · Canada CBSA';
    if (src === 'eu_taric_local') return 'Official · EU TARIC';
    if (src === 'simplyduty_api') return 'SimplyDuty API';
    if (src === 'wto_live') return yr ? `WTO Live · ${yr}` : 'WTO Live';
    if (src === 'wits_live') return yr ? `WITS Live · ${yr}` : 'WITS Live';
    if (src === 'estimated_fallback') return yr ? `Est. Fallback · ${yr}` : 'Est. Fallback';
    return 'Not Checked';
  }

  get ftaSourceLabel(): string {
    const src = this.intelligence?.sources?.fta_rate;
    if (src === 'uk_hmrc_live') return 'UK HMRC Live';
    if (src === 'us_itc_live') return 'USITC HTS Live';
    if (src === 'ca_cbsa_live') return 'Canada CBSA Live';
    if (src === 'wits_live') return 'WITS Live';
    return 'Verify with Customs';
  }

  get tariffSourceTone(): 'live' | 'fallback' | 'muted' {
    const src = this.intelligence?.sources?.tariffs;
    if (src === 'uk_hmrc_live' || src === 'us_itc_live' || src === 'ca_cbsa_live' || src === 'eu_taric_local' || src === 'wto_live' || src === 'wits_live') return 'live';
    if (src === 'simplyduty_api' || src === 'estimated_fallback') return 'fallback';
    return 'muted';
  }

  get playbookSourceLabel(): string {
    return this.intelligence?.sources?.playbook === 'ai_translated'
      ? 'AI Translated from Verified Facts'
      : 'Rule-Engine Playbook';
  }

  get statusBannerClass(): string {
    const s = (this.intelligence?.prohibited_status || '').toLowerCase();
    if (s === 'allowed') return 'allowed';
    if (s === 'prohibited') return 'prohibited';
    if (s === 'restricted') return 'restricted';
    return 'verify';
  }

  get confidenceTone(): 'official' | 'estimate' | 'verify' {
    const lvl = this.intelligence?.confidence_level;
    if (lvl === 'official_verified') return 'official';
    if (lvl === 'global_estimate') return 'estimate';
    return 'verify';
  }

  get vatSubLabel(): string {
    const intel = this.intelligence;
    if (!intel) return 'Not Checked';
    if (intel.sources?.taxes === 'simplyduty_api') return 'SimplyDuty API';
    if (intel.sources?.taxes === 'standard_reference') {
      const yr = intel.vat_year ? ` · ${intel.vat_year}` : '';
      if (intel.vat_percent === null) return intel.vat_name || 'No Federal VAT';
      return `${intel.vat_name || 'VAT'} Std${yr}`;
    }
    return 'Not Checked';
  }

  get canShowHSPicker(): boolean {
    const intel = this.intelligence;
    if (!intel?.hs_candidates || intel.hs_candidates.length <= 1) return false;
    const digits = String(intel.hs_code || '').replace(/\D/g, '');
    return digits.length < 8;
  }

  get pendingDocsCount(): number {
    return (this.intelligence?.checklist_suggestions || []).filter(i => !i.already_added).length;
  }

  get wtoNoticeCount(): number {
    return (this.intelligence?.wto_notices || []).length;
  }

  get auditTabCount(): number {
    return this.wtoNoticeCount + this.snapshots.length;
  }

  get mfnLockReason(): string {
    const intel = this.intelligence;
    if (!intel) return '';
    if (this.canApplyMfnToPnL) return '';
    if (intel.sources?.tariffs === 'simplyduty_api') {
      return 'Commercial estimate (SimplyDuty) cannot auto-update P&L — confirm with your broker or enter manually.';
    }
    if (intel.duty_kind === 'specific' || intel.duty_kind === 'compound') {
      return 'Weight/unit-based duty cannot be auto-applied as a percentage — confirm exact amount with your broker.';
    }
    return 'Requires a verified official ad-valorem/free government rate before auto-applying to P&L.';
  }

  get consolidatedAlerts(): { kind: string; label: string; reason: string }[] {
    const out: { kind: string; label: string; reason: string }[] = [];
    const seen = new Set<string>();
    for (const r of this.intelligence?.remedy_advisories || []) {
      const k = (r.label + '|' + r.reason).toLowerCase();
      if (!seen.has(k)) {
        seen.add(k);
        out.push(r);
      }
    }
    return out;
  }

  get singleSourceSummary(): string {
    const intel = this.intelligence;
    if (!intel) return '';
    if (intel.confidence_reason) return intel.confidence_reason;
    return `${this.tariffSourceLabel} — verify final duty & exemptions with a licensed broker before binding quotes.`;
  }

  toggleExpand(): void {
    this.isExpanded = !this.isExpanded;
  }

  formatNoticeDate(raw?: string): string {
    if (!raw) return '';
    const d = new Date(raw);
    if (Number.isNaN(d.getTime())) return raw;
    return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' });
  }

  downloadReportPDF(): void {
    if (!this.productId || this.isDownloadingPdf) return;
    this.isDownloadingPdf = true;
    this.actionMessage = '';
    this.actionError = '';
    this.http
      .get(`${this.api.apiUrl}/products/${this.productId}/intelligence/report.pdf`, {
        ...this.getHeaders(),
        responseType: 'blob'
      })
      .subscribe({
        next: (blob) => {
          this.isDownloadingPdf = false;
          const url = URL.createObjectURL(blob);
          const a = document.createElement('a');
          a.href = url;
          a.download = `compliance-sheet-${this.productId}.pdf`;
          document.body.appendChild(a);
          a.click();
          a.remove();
          URL.revokeObjectURL(url);
          this.actionMessage = 'Downloaded broker-ready Compliance & Tariff Sheet (PDF).';
          this.cdr.detectChanges();
        },
        error: () => {
          this.isDownloadingPdf = false;
          this.actionError = 'Could not generate PDF compliance sheet. Please retry.';
          this.cdr.detectChanges();
        }
      });
  }

  selectExactHS(cand: TariffCandidate): void {
    if (!this.productId || !cand?.code || this.selectingHSCode) return;
    this.selectingHSCode = cand.code;
    this.actionMessage = '';
    this.actionError = '';
    this.http
      .post<any>(
        `${this.api.apiUrl}/products/${this.productId}/intelligence/select-hs`,
        { hs_code: cand.code },
        this.getHeaders()
      )
      .subscribe({
        next: (res) => {
          this.selectingHSCode = '';
          if (res?.snapshot) {
            this.snapshots = [res.snapshot, ...this.snapshots];
          }
          if (this.intelligence) {
            this.intelligence.hs_code = cand.code;
            this.intelligence.national_hs_code = cand.code;
          }
          this.actionMessage = `Locked exact HS code ${cand.display_code || cand.code} and saved audit snapshot.`;
          this.cdr.detectChanges();
        },
        error: (err) => {
          this.selectingHSCode = '';
          this.actionError = err.error?.error || 'Could not lock HS sub-code.';
          this.cdr.detectChanges();
        }
      });
  }

  get updatedLabel(): string {
    const raw = this.unlockedAt || this.intelligence?.last_updated;
    if (!raw) return '';
    const ms = Date.parse(raw);
    if (Number.isNaN(ms)) return '';
    const mins = Math.max(0, Math.floor((Date.now() - ms) / 60000));
    const prefix = this.intelligence?.from_cache ? 'Saved' : 'Updated';
    const ver = this.unlockVersion > 0 ? ` v${this.unlockVersion}` : '';
    if (mins < 1) return `${prefix}${ver} · just now`;
    if (mins < 60) return `${prefix}${ver} · ${mins}m ago`;
    const hrs = Math.floor(mins / 60);
    if (hrs < 24) return `${prefix}${ver} · ${hrs}h ago`;
    return `${prefix}${ver} · ${Math.floor(hrs / 24)}d ago`;
  }

  get insufficientTokens(): boolean {
    return this.tokensBalance !== null && this.tokensBalance < this.tokenCost;
  }

  get canApplyMfnToPnL(): boolean {
    const intel = this.intelligence;
    if (!intel) return false;
    const auth = intel.sources?.tariffs === 'uk_hmrc_live' || intel.sources?.tariffs === 'us_itc_live' || intel.sources?.tariffs === 'ca_cbsa_live' || intel.sources?.tariffs === 'eu_taric_local' || intel.sources?.tariffs === 'wto_live' || intel.sources?.tariffs === 'wits_live';
    const adVal = !intel.duty_kind || intel.duty_kind === 'ad_valorem' || intel.duty_kind === 'free';
    return auth && adVal && intel.import_duty_percent !== null;
  }

  get canApplyFtaToPnL(): boolean {
    const intel = this.intelligence;
    if (!intel) return false;
    const auth = intel.sources?.fta_rate === 'uk_hmrc_live' || intel.sources?.fta_rate === 'us_itc_live' || intel.sources?.fta_rate === 'ca_cbsa_live' || intel.sources?.fta_rate === 'wits_live';
    const adVal = !intel.fta_duty_kind || intel.fta_duty_kind === 'ad_valorem' || intel.fta_duty_kind === 'free';
    return auth && adVal && intel.fta_rate_percent !== null;
  }

  formatSnapshotTime(raw: string): string {
    if (!raw) return '';
    const d = new Date(raw);
    if (Number.isNaN(d.getTime())) return raw;
    return d.toLocaleString('en-US', { month: 'short', day: 'numeric', year: 'numeric', hour: '2-digit', minute: '2-digit' });
  }

  loadSnapshots(): void {
    if (!this.productId) return;
    this.http
      .get<TariffSnapshot[]>(`${this.api.apiUrl}/products/${this.productId}/intelligence/snapshots`, this.getHeaders())
      .subscribe({
        next: (rows) => {
          this.snapshots = Array.isArray(rows) ? rows : [];
          this.cdr.detectChanges();
        },
        error: () => {
          this.snapshots = [];
          this.cdr.detectChanges();
        }
      });
  }

  saveAuditSnapshot(): void {
    if (!this.productId || this.isSavingSnapshot) return;
    this.isSavingSnapshot = true;
    this.actionMessage = '';
    this.actionError = '';
    this.http
      .post<TariffSnapshot>(`${this.api.apiUrl}/products/${this.productId}/intelligence/snapshots`, {}, this.getHeaders())
      .subscribe({
        next: (snap) => {
          this.snapshots = [snap, ...this.snapshots];
          this.isSavingSnapshot = false;
          this.actionMessage = `Audit snapshot saved (SHA-256 ${snap.snapshot_sha256.slice(0, 10)}…) and logged to Deal Ledger.`;
          this.cdr.detectChanges();
        },
        error: (err) => {
          this.isSavingSnapshot = false;
          this.actionError = err.error?.error || 'Failed to save audit snapshot.';
          this.cdr.detectChanges();
        }
      });
  }

  applyToPnL(rateType: 'mfn' | 'fta'): void {
    if (!this.productId || this.applyingRateType) return;
    this.applyingRateType = rateType;
    this.actionMessage = '';
    this.actionError = '';
    this.http
      .post<any>(`${this.api.apiUrl}/products/${this.productId}/intelligence/apply-to-pnl`, { rate_type: rateType }, this.getHeaders())
      .subscribe({
        next: (res) => {
          this.applyingRateType = '';
          if (res?.snapshot) {
            this.snapshots = [res.snapshot, ...this.snapshots];
          }
          const amt = Number(res?.new_customs_fees ?? 0).toLocaleString('en-US', { maximumFractionDigits: 2 });
          this.actionMessage = `Applied ${String(rateType).toUpperCase()} duty (${res?.rate_percent}%) to Profit & Costs → ${res?.currency} ${amt} + saved audit snapshot.`;
          this.pnlUpdated.emit();
          this.cdr.detectChanges();
        },
        error: (err) => {
          this.applyingRateType = '';
          this.actionError = err.error?.error || 'Could not apply duty to Profit & Costs.';
          this.cdr.detectChanges();
        }
      });
  }

  addSuggestionToChecklist(item: ProductIntelligenceDocSuggestion): void {
    if (!this.productId || item.already_added || this.addingSlotKey) return;
    this.addingSlotKey = item.slot_key;
    this.actionMessage = '';
    this.actionError = '';
    this.http
      .post(
        `${this.api.apiUrl}/leads/products/${this.productId}/workspace-documents/custom-slots`,
        { slot_key: item.slot_key, action: 'add' },
        this.getHeaders()
      )
      .subscribe({
        next: () => {
          item.already_added = true;
          this.addingSlotKey = '';
          this.actionMessage = `Added "${item.label}" to Step-by-Step Guide checklist.`;
          this.checklistUpdated.emit();
          this.cdr.detectChanges();
        },
        error: (err) => {
          this.addingSlotKey = '';
          this.actionError = err.error?.error || `Failed to add "${item.label}" to checklist.`;
          this.cdr.detectChanges();
        }
      });
  }

  private normalizeIntelPayload(res: any): ProductIntelligence {
    return {
      ...res,
      free_trade_agreements: Array.isArray(res?.free_trade_agreements) ? res.free_trade_agreements : [],
      non_tariff_barriers: Array.isArray(res?.non_tariff_barriers) ? res.non_tariff_barriers : [],
      workflow_steps: Array.isArray(res?.workflow_steps) ? res.workflow_steps : [],
      identified_components: Array.isArray(res?.identified_components) ? res.identified_components : [],
      required_certificates: Array.isArray(res?.required_certificates) ? res.required_certificates : [],
      clearing_agencies: Array.isArray(res?.clearing_agencies) ? res.clearing_agencies : [],
      legal_references: Array.isArray(res?.legal_references) ? res.legal_references : [],
      tariff_footnotes: Array.isArray(res?.tariff_footnotes) ? res.tariff_footnotes : [],
      checklist_suggestions: Array.isArray(res?.checklist_suggestions) ? res.checklist_suggestions : [],
      wto_notices: Array.isArray(res?.wto_notices) ? res.wto_notices : [],
      hs_candidates: Array.isArray(res?.hs_candidates) ? res.hs_candidates : [],
      remedy_advisories: Array.isArray(res?.remedy_advisories) ? res.remedy_advisories : []
    };
  }

  private applyAccessResponse(res: any, isExplicitUnlock: boolean, forceRefresh: boolean): void {
    this.isUnlocked = Boolean(res?.unlocked);
    this.isStaleLane = Boolean(res?.is_stale_lane);
    if (typeof res?.token_cost === 'number') this.tokenCost = res.token_cost;
    if (typeof res?.tokens_balance === 'number') this.tokensBalance = res.tokens_balance;
    this.unlockVersion = Number(res?.unlock_version || 0);
    this.unlockedAt = res?.unlocked_at || null;

    if (res?.intelligence) {
      this.intelligence = this.normalizeIntelPayload(res.intelligence);
      this.loadSnapshots();
    } else {
      this.intelligence = null;
    }

    if (isExplicitUnlock && forceRefresh) {
      this.startCooldown(60);
    }
    if (isExplicitUnlock && Number(res?.tokens_charged || 0) > 0) {
      this.actionMessage = forceRefresh
        ? `Refreshed live tariffs & rules (${res.tokens_charged} token used · ${this.tokensBalance ?? '—'} left).`
        : `Unlocked for this deal (${res.tokens_charged} token used · ${this.tokensBalance ?? '—'} left). Whole team can reopen free.`;
    }
  }

  /**
   * Free read-only status check: never charges tokens silently on drawer open.
   * Passing forceRefresh = true routes through unlockIntelligence(true) (explicit 1-token refresh).
   */
  fetchIntelligence(forceRefresh = false): void {
    if (forceRefresh) {
      this.unlockIntelligence(true);
      return;
    }
    this.activeSub?.unsubscribe();
    this.clearTimers();
    this.error = '';
    this.actionError = '';
    this.isRefreshing = false;
    this.isLoading = true;

    const url = `${this.api.apiUrl}/products/${this.productId}/intelligence`;
    this.activeSub = this.http.get<any>(url, this.getHeaders()).subscribe({
      next: (res) => {
        this.clearTimers();
        this.applyAccessResponse(res, false, false);
        this.isLoading = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        this.clearTimers();
        if (err.status === 400) {
          this.error = 'This product is missing Origin or Destination Country. Please set them in the deal details first.';
        } else if (err.status === 403) {
          this.error = 'You do not have permission to view intelligence for this deal.';
        } else if (err.status === 401) {
          this.error = 'Session expired. Please refresh the page and log in again.';
        } else {
          this.error = err.error?.error || 'Failed to check intelligence status. Please retry.';
        }
        this.isLoading = false;
        this.cdr.detectChanges();
      }
    });
  }

  /**
   * Explicit user-confirmed Option 1 unlock or refresh (charges 1 token, auto-refunded on failure).
   */
  unlockIntelligence(forceRefresh = false): void {
    if (!this.productId || this.isUnlocking || this.isRefreshing) return;
    this.activeSub?.unsubscribe();
    this.clearTimers();
    this.error = '';
    this.actionError = '';
    this.actionMessage = '';

    if (forceRefresh && this.intelligence) {
      this.isRefreshing = true;
    } else {
      this.isUnlocking = true;
      this.isLoading = true;
      this.startLoadingAnimation();
    }

    const url = `${this.api.apiUrl}/products/${this.productId}/intelligence/unlock`;
    this.activeSub = this.http.post<any>(url, { force: forceRefresh }, this.getHeaders()).subscribe({
      next: (res) => {
        this.clearTimers();
        this.applyAccessResponse(res, true, forceRefresh);
        this.isLoading = false;
        this.isUnlocking = false;
        this.isRefreshing = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        this.clearTimers();
        if (typeof err?.error?.tokens_balance === 'number') {
          this.tokensBalance = err.error.tokens_balance;
        }
        if (err.status === 429 && forceRefresh && this.intelligence) {
          const retry = Number(err.error?.retry_after_seconds || 60);
          this.startCooldown(retry);
          this.actionError = err.error?.error || `Please wait ${retry}s before forcing another live refresh.`;
        } else if (err.status === 402) {
          const msg = err.error?.error || `Insufficient credits (${this.tokensBalance ?? 0} left). Unlocking requires ${this.tokenCost} token.`;
          if (this.intelligence) {
            this.actionError = msg;
          } else {
            this.error = '';
            this.actionError = msg;
          }
        } else if (err.status === 400) {
          this.error = 'This product is missing Origin or Destination Country. Please set them in the deal details first.';
        } else if (err.status === 403) {
          this.error = 'You do not have permission to unlock intelligence for this deal.';
        } else if (err.status === 401) {
          this.error = 'Session expired. Please refresh the page and log in again.';
        } else {
          this.error = err.error?.error || 'Failed to unlock lane intelligence (no token charged). Please retry.';
        }
        this.isLoading = false;
        this.isUnlocking = false;
        this.isRefreshing = false;
        this.cdr.detectChanges();
      }
    });
  }
}
