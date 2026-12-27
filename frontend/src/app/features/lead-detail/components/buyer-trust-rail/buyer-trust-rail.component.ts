import { ChangeDetectionStrategy, Component, EventEmitter, Input, OnChanges, Output, SimpleChanges } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { NormalizeInputDirective } from '../../../../shared/directives/normalize-input.directive';
import { cleanSingleLine, normalizeCodeUpper } from '../../../../core/utils/text-normalize.util';
import {
  ComplianceTone,
  WatchlistHitView,
  buildWatchlistHitViews,
  describeCountryRisk,
  extractHostname,
  formatCountryList,
  formatDatasetLabel,
  formatWatchlistStatusLabel,
  getVerifyWatchlistRecordUrl,
  resolveEnginePillMeta,
  singleEffectiveWatchlistStatus,
  toneForWatchlistStatus,
  worstWatchlistStatus,
} from '../../../../core/utils/buyer-compliance.util';

@Component({
  selector: 'app-buyer-trust-rail',
  standalone: true,
  imports: [CommonModule, FormsModule, NormalizeInputDirective],
  templateUrl: './buyer-trust-rail.component.html',
  styleUrls: ['./buyer-trust-rail.component.css'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BuyerTrustRailComponent implements OnChanges {
  @Input() buyer: any;
  @Input() person: any;
  @Input() complianceStatus: any;
  @Input() assessment: any;
  @Input() buyerName = '';
  @Input() contactName = '';
  @Input() leadStatus = 'potential';
  @Input() scamReason = '';
  @Input() initialTaxId = '';
  @Input() initialRegNumber = '';

  @Input() isScreening = false;
  @Input() isRefreshingNews = false;
  @Input() isRefreshingDns = false;
  @Input() isSavingNumbers = false;
  @Input() isSavingScam = false;
  @Input() documents: any[] = [];
  @Input() uploadingFile = false;
  @Input() auditLogs: any[] = [];
  @Input() isLoadingLogs = false;

  @Output() runScreening = new EventEmitter<void>();
  @Output() refreshNews = new EventEmitter<void>();
  @Output() refreshDns = new EventEmitter<void>();
  @Output() reviewMatch = new EventEmitter<any>();
  @Output() requestOverride = new EventEmitter<any>();
  @Output() saveIdentifiers = new EventEmitter<{ tax_id: string; registration_number: string }>();
  @Output() uploadFile = new EventEmitter<Event>();
  @Output() downloadDoc = new EventEmitter<any>();
  @Output() deleteDoc = new EventEmitter<any>();
  @Output() openEditBuyer = new EventEmitter<void>();
  @Output() flagScam = new EventEmitter<string>();
  @Output() clearScam = new EventEmitter<void>();

  taxIdInput = '';
  regNumberInput = '';
  showScamForm = false;
  scamReasonInput = '';
  showFilesTray = false;
  showAuditTray = false;
  showCoverageInfo = false;

  readonly scanCoverageTags = [
    'OFAC SDN',
    'EU Consolidated',
    'UN Security Council',
    'UK OFSI',
    'AU DFAT',
    'Global PEP',
    'Adverse OSINT',
    'DNS MX',
  ];

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['initialTaxId'] && !this.isSavingNumbers) {
      this.taxIdInput = this.initialTaxId || '';
    }
    if (changes['initialRegNumber'] && !this.isSavingNumbers) {
      this.regNumberInput = this.initialRegNumber || '';
    }
    if (changes['assessment'] && this.assessment?.tax_validation && !this.isDirtyNumbers) {
      this.taxIdInput = this.assessment.tax_validation.tax_id ?? this.taxIdInput;
      this.regNumberInput = this.assessment.tax_validation.registration_number ?? this.regNumberInput;
    }
    if (changes['documents'] && Array.isArray(this.documents) && this.documents.length > 0) {
      this.showFilesTray = true;
    }
  }

  get isDirtyNumbers(): boolean {
    const curTax = (this.assessment?.tax_validation?.tax_id ?? this.initialTaxId ?? '').trim();
    const curReg = (this.assessment?.tax_validation?.registration_number ?? this.initialRegNumber ?? '').trim();
    return this.taxIdInput.trim() !== curTax || this.regNumberInput.trim() !== curReg;
  }

  onSaveNumbers(): void {
    this.taxIdInput = cleanSingleLine(normalizeCodeUpper(this.taxIdInput));
    this.regNumberInput = cleanSingleLine(normalizeCodeUpper(this.regNumberInput));
    this.saveIdentifiers.emit({
      tax_id: this.taxIdInput,
      registration_number: this.regNumberInput,
    });
  }

  onSubmitScam(): void {
    const reason = (this.scamReasonInput || '').trim();
    if (!reason) return;
    this.flagScam.emit(reason);
    this.showScamForm = false;
    this.scamReasonInput = '';
  }

  get tokenPolicy(): any {
    return this.complianceStatus?.token_policy || null;
  }

  get kybSummary(): any {
    return this.complianceStatus?.kyb_summary || this.assessment || null;
  }

  get resolvedOsint(): any {
    return this.complianceStatus?.osint_result || this.buyer?.osint_result || this.person?.osint_result || null;
  }

  get resolvedOfac50Pending(): boolean {
    return this.buyer?.ofac50_status === 'PENDING';
  }

  get resolvedOfac50Matches(): any[] {
    if (this.buyer?.ofac50_status === 'OFAC50_MATCH' || this.buyer?.ofac50_status === 'MATCH') {
      return [this.buyer];
    }
    return [];
  }

  get buyerEffectiveStatus(): string {
    return singleEffectiveWatchlistStatus(this.buyer);
  }

  get personEffectiveStatus(): string {
    return singleEffectiveWatchlistStatus(this.person);
  }

  get effectiveStatus(): string {
    const list = [this.buyer, this.person].filter(Boolean);
    if (!list.length) return 'UNSCREENED';
    return worstWatchlistStatus(list.map((e) => singleEffectiveWatchlistStatus(e)));
  }

  get resolvedEngineMode(): string {
    const mode = this.complianceStatus?.engine_mode || this.buyer?.engine_mode || this.person?.engine_mode || '';
    if (this.effectiveStatus === 'ERROR' || [this.buyer, this.person].some((e) => e?.status === 'ERROR')) {
      return 'API_ERROR';
    }
    return mode || 'LIVE_OPENSANCTIONS';
  }

  get enginePillMeta(): { label: string; cssClass: 'live' | 'sim' | 'err' } {
    return resolveEnginePillMeta(this.resolvedEngineMode);
  }

  get resolvedErrorMessage(): string {
    return [this.buyer, this.person].find((e) => e?.error_message)?.error_message || '';
  }

  get isOutOfTokens(): boolean {
    if (!this.tokenPolicy) return false;
    return (this.tokenPolicy.next_scan_token_cost ?? 0) > 0 &&
      (this.tokenPolicy.tokens_balance ?? 0) < this.tokenPolicy.next_scan_token_cost;
  }

  get primaryScreenLabel(): string {
    if (this.isScreening) return 'Screening…';
    const base = this.effectiveStatus === 'UNSCREENED' ? 'Screen Buyer' : 'Re-Screen';
    if (!this.tokenPolicy) return base;
    const cost = this.tokenPolicy.next_scan_token_cost ?? 0;
    return cost === 0 ? `${base} (Free)` : `${base} (${cost} Token)`;
  }

  get tokenStatusCopy(): string {
    if (!this.tokenPolicy) return '';
    const bal = this.tokenPolicy.tokens_balance ?? 0;
    return `${bal} tokens left`;
  }

  get verdictTone(): ComplianceTone {
    if (this.leadStatus === 'scam' || this.effectiveStatus === 'MATCH' || this.effectiveStatus === 'ERROR' || this.resolvedOfac50Matches.length > 0 || this.resolvedOsint?.risk === 'HIGH') {
      return 'bad';
    }
    if (this.effectiveStatus === 'POSSIBLE' || this.resolvedOsint?.risk === 'MEDIUM') {
      return 'warn';
    }
    if (this.effectiveStatus === 'CLEAR') return 'ok';
    return 'muted';
  }

  get verdictTitle(): string {
    if (this.buyer?.overridden && this.effectiveStatus === 'CLEAR') {
      return 'Sanctions Match Overridden (False Positive)';
    }
    switch (this.effectiveStatus) {
      case 'CLEAR':
        return 'Safe to Trade — No Watchlist Matches';
      case 'POSSIBLE':
        return 'Possible Watchlist Match — Review Needed';
      case 'MATCH':
        return 'Confirmed Watchlist Match — Do Not Ship';
      case 'ERROR':
        return 'Watchlist API Error — Retry Required';
      default:
        return 'Buyer Not Screened Yet';
    }
  }

  get kybTierMeta(): { label: string; tone: ComplianceTone } {
    const tier = String(this.kybSummary?.kyb_tier || this.assessment?.kyb_tier || 'STANDARD').toUpperCase();
    return tier === 'EDD'
      ? { label: 'Enhanced Due Diligence (EDD)', tone: 'warn' }
      : { label: 'Standard KYB Tier', tone: 'ok' };
  }

  get disclosuresList(): string[] {
    const list = this.complianceStatus?.limitations_and_disclosures;
    return Array.isArray(list) ? list.filter((x: any) => typeof x === 'string' && x.trim()) : [];
  }

  get companyCheckDetail(): string {
    const target = this.buyer?.entity_name || this.buyerName || 'Company';
    if (this.buyer?.overridden && this.buyerEffectiveStatus === 'CLEAR') {
      return `False-positive override verified for "${target}" against OFAC SDN, EU, UN, UK OFSI & AU DFAT watchlists.`;
    }
    switch (this.buyerEffectiveStatus) {
      case 'CLEAR': {
        const rawScore = typeof this.buyer?.score === 'number' ? Math.round(this.buyer.score * 100) : null;
        const scorePart = rawScore !== null ? ` (${rawScore}% match score)` : '';
        return `Scanned "${target}" across OFAC SDN, EU Consolidated, UN, UK OFSI & AU DFAT lists — 0 hits${scorePart}.`;
      }
      case 'POSSIBLE':
        return `Potential name similarity found for "${target}" across global watchlists — review the match alert above.`;
      case 'MATCH':
        return `Confirmed sanctions match for "${target}" — do not ship goods or issue originals.`;
      case 'ERROR':
        return this.buyer?.error_message || `Watchlist lookup failed for "${target}" — click Re-Screen to retry.`;
      default:
        return `Not yet scanned against OFAC SDN, EU Consolidated, UN, UK OFSI & AU DFAT lists.`;
    }
  }

  get personCheckDetail(): string {
    const target = this.person?.entity_name || this.contactName || 'Key Contact';
    if (this.person?.overridden && this.personEffectiveStatus === 'CLEAR') {
      return `False-positive override verified for "${target}" across global PEP & executive sanctions lists.`;
    }
    switch (this.personEffectiveStatus) {
      case 'CLEAR':
        return `Checked "${target}" against government officials (PEP) & sanctions lists — 0 hits.`;
      case 'POSSIBLE':
        return `Possible name similarity found for "${target}" — please verify identity above.`;
      case 'MATCH':
        return `Confirmed watchlist match for "${target}" — escalation required.`;
      case 'ERROR':
        return this.person?.error_message || `Person watchlist lookup failed for "${target}" — click Re-Screen to retry.`;
      default:
        return `"${target}" has not been checked yet against government officials (PEP) & sanctions lists.`;
    }
  }

  get newsDetail(): string {
    const o = this.resolvedOsint;
    if (!o) {
      return 'Click ↻ or Re-Screen to scan global enforcement actions, fraud registries, bankruptcies & trade media.';
    }
    const summary = String(o.gemini_summary || '').trim();
    if (summary && !/^no adverse/i.test(summary)) {
      return summary;
    }
    if (o.status === 'CLEAR' || o.risk === 'LOW') {
      return summary || 'Scanned global regulatory enforcement, fraud registries, embargo evasion & litigation news — 0 adverse reports found.';
    }
    if (o.status === 'ALERT' || o.risk === 'HIGH' || o.risk === 'MEDIUM') {
      const count = Array.isArray(o.headlines) ? o.headlines.length : 0;
      return count > 0
        ? `${count} adverse media signal${count === 1 ? '' : 's'} surfaced — inspect linked headlines below.`
        : 'Potential adverse media signals detected — review before extending credit.';
    }
    return String(o.error_reason || '').trim() || 'Live news scanner temporarily unavailable — click ↻ to retry free.';
  }

  get uboDetail(): string {
    if (this.resolvedOfac50Pending) {
      return 'Checking whether a sanctioned parent company owns 50%+ of this buyer…';
    }
    if (this.resolvedOfac50Matches.length > 0) {
      const owner = this.resolvedOfac50Matches[0]?.ofac50_owner_name || 'parent entity';
      return `Sanctioned parent owner detected: ${owner} holds a 50%+ stake (blocked under OFAC 50% rule).`;
    }
    if (this.kybSummary?.ubo?.status === 'MATCH_FOUND') {
      return String(this.kybSummary?.ubo?.note || '').trim() || 'Sanctioned company owner found during ownership review.';
    }
    if (this.kybSummary?.ubo?.status === 'DECLARED_VERIFIED') {
      const owner = String(this.kybSummary?.ubo?.owner_name || '').trim();
      const pct = Number(this.kybSummary?.ubo?.ownership_pct) || 0;
      return owner
        ? `No sanctioned parent owners · Verified owner ${owner}${pct > 0 ? ` (${pct}%)` : ''} in KYB Vault.`
        : 'No sanctioned parent owners and owner declaration is verified.';
    }
    const note = String(this.kybSummary?.ubo?.note || '').trim();
    if (this.kybSummary?.proofs_required) {
      return 'No sanctioned parent owners found · Upload owner declaration if giving credit (L/C, DP, DA).';
    }
    return note
      ? `No sanctioned parent owners found · ${note}`
      : 'Checked parent company & owners — no sanctioned parent found (extra owner proof only needed for credit terms).';
  }

  get emailDomainLabel(): string {
    const ec = this.assessment?.email_check || this.kybSummary?.email_check;
    const domain = String(ec?.domain || '').trim();
    return domain ? `@${domain}` : '';
  }

  get emailAuditLabel(): string {
    const st = String(this.assessment?.email_check?.status || this.kybSummary?.email_check?.status || '').toUpperCase();
    switch (st) {
      case 'VERIFIED': return 'Corporate Verified';
      case 'FREE_WEBMAIL': return 'Personal Webmail';
      case 'INVALID_DOMAIN': return 'Unreachable DNS';
      case 'MISSING': return 'Missing Email';
      default: return 'Pending Check';
    }
  }

  get emailCheckDetail(): string {
    const ec = this.assessment?.email_check || this.kybSummary?.email_check;
    const status = String(ec?.status || '').toUpperCase();
    const rawNote = String(ec?.note || '').trim();
    const cleanNote = /^Cached domain check status/i.test(rawNote) ? '' : rawNote;
    const dom = this.emailDomainLabel;
    if (status === 'VERIFIED') {
      return cleanNote || `Verified live mail server (MX) DNS records for ${dom || 'corporate domain'}.`;
    }
    if (status === 'FREE_WEBMAIL') {
      return cleanNote || `Uses consumer webmail${dom ? ` (${dom})` : ''} — confirm official Trade License & signatory authority.`;
    }
    if (status === 'INVALID_DOMAIN') {
      return cleanNote || `Mail server (MX) lookup failed for ${dom || 'email domain'} — check for domain typo or spoof risk.`;
    }
    if (status === 'MISSING') {
      return 'No corporate email recorded — add buyer email to run live DNS / MX domain verification.';
    }
    return cleanNote || 'Click ↻ next to Mail Server to verify corporate MX DNS records.';
  }

  get corridorView() {
    return describeCountryRisk(
      this.assessment?.country_risk || this.kybSummary?.country_risk,
      this.assessment?.country_note || this.kybSummary?.country_note,
      this.corridorCountryBadge
    );
  }

  get corridorTone(): ComplianceTone {
    return this.corridorView.tone;
  }

  get corridorLabel(): string {
    return this.corridorView.badge;
  }

  get corridorCountryBadge(): string {
    return String(this.assessment?.country_code || this.kybSummary?.country_code || '').trim().toUpperCase();
  }

  get corridorDetail(): string {
    return this.corridorView.detail;
  }

  get companyCheckTone(): ComplianceTone {
    return toneForWatchlistStatus(this.buyerEffectiveStatus);
  }

  get companyCheckLabel(): string {
    return formatWatchlistStatusLabel(this.buyerEffectiveStatus, !!this.buyer?.overridden);
  }

  get personCheckTone(): ComplianceTone {
    return toneForWatchlistStatus(this.personEffectiveStatus);
  }

  get personCheckLabel(): string {
    return formatWatchlistStatusLabel(this.personEffectiveStatus, !!this.person?.overridden);
  }

  get newsSubtitle(): string {
    const o = this.resolvedOsint;
    if (!o) return 'Not checked yet';
    if (o.status === 'CLEAR' || o.risk === 'LOW') return 'No fraud news';
    if (o.status === 'ALERT' || o.risk === 'HIGH' || o.risk === 'MEDIUM') return o.gemini_summary || 'Adverse news found';
    return 'AI busy — retry free';
  }

  get newsTone(): ComplianceTone {
    const o = this.resolvedOsint;
    if (!o) return 'muted';
    if (o.status === 'CLEAR' || o.risk === 'LOW') return 'ok';
    if (o.status === 'ALERT' || o.risk === 'HIGH') return 'bad';
    return 'warn';
  }

  get newsStatusLabel(): string {
    const o = this.resolvedOsint;
    if (!o) return 'Pending';
    if (o.status === 'CLEAR' || o.risk === 'LOW') return 'Clear';
    if (o.status === 'ALERT' || o.risk === 'HIGH' || o.risk === 'MEDIUM') return `Alert (${o.risk || 'FLAG'})`;
    return 'Unavailable';
  }

  get uboTone(): ComplianceTone {
    if (this.resolvedOfac50Pending) return 'warn';
    if (this.resolvedOfac50Matches.length > 0 || this.kybSummary?.ubo?.status === 'MATCH_FOUND') return 'bad';
    if (this.kybSummary?.ubo?.status === 'DECLARED_VERIFIED') return 'ok';
    return this.kybSummary?.proofs_required ? 'warn' : 'ok';
  }

  get uboStatusLabel(): string {
    if (this.resolvedOfac50Pending) return 'Analyzing…';
    if (this.resolvedOfac50Matches.length > 0 || this.kybSummary?.ubo?.status === 'MATCH_FOUND') return 'Match Found';
    if (this.kybSummary?.ubo?.status === 'DECLARED_VERIFIED') return 'UBO Form Verified';
    return this.kybSummary?.proofs_required ? 'Collect UBO / Proof' : 'Watchlists Clear';
  }

  get hitEntities(): WatchlistHitView[] {
    return buildWatchlistHitViews([
      { roleLabel: 'Company', entity: this.buyer, fallbackName: this.buyerName || 'Buyer Company' },
      { roleLabel: 'Key Contact', entity: this.person, fallbackName: this.contactName || 'Key Contact' },
    ]);
  }

  get completenessPct(): number {
    return this.assessment?.completeness?.completeness_pct ?? this.kybSummary?.completeness?.completeness_pct ?? 0;
  }

  get emailStatusTone(): ComplianceTone {
    switch ((this.assessment?.email_check?.status || this.kybSummary?.email_check?.status || '').toUpperCase()) {
      case 'VERIFIED':
        return 'ok';
      case 'FREE_WEBMAIL':
        return 'warn';
      case 'INVALID_DOMAIN':
      case 'MISSING':
        return 'bad';
      default:
        return 'muted';
    }
  }

  get emailChipText(): string {
    const st = (this.assessment?.email_check?.status || this.kybSummary?.email_check?.status || '').toUpperCase();
    switch (st) {
      case 'VERIFIED':
        return 'Mail Server MX OK';
      case 'FREE_WEBMAIL':
        return 'Free Webmail';
      case 'INVALID_DOMAIN':
        return 'Invalid Email DNS';
      case 'MISSING':
        return 'No Email';
      default:
        return 'Check Mail DNS';
    }
  }

  get taxValidationClass(): ComplianceTone {
    switch ((this.assessment?.tax_validation?.format_status || '').toUpperCase()) {
      case 'VALID_FORMAT':
      case 'RECORDED':
        return 'ok';
      case 'INVALID_FORMAT':
        return 'bad';
      default:
        return 'muted';
    }
  }

  formatDatasetName(raw: string): string {
    return formatDatasetLabel(raw);
  }

  verifyRecordUrl(entity: any): string {
    return getVerifyWatchlistRecordUrl(entity);
  }

  formatCountries(codes: string[]): string {
    return formatCountryList(codes);
  }

  extractDomain(url: string): string {
    return extractHostname(url);
  }

  toggleAuditTray(): void {
    this.showAuditTray = !this.showAuditTray;
    if (this.showAuditTray) this.showFilesTray = false;
  }

  toggleFilesTray(): void {
    this.showFilesTray = !this.showFilesTray;
    if (this.showFilesTray) this.showAuditTray = false;
  }

  formatTrigger(raw: string): string {
    switch ((raw || '').toUpperCase()) {
      case 'MANUAL': return 'Manual Check';
      case 'LEAD_CREATE': return 'Contact Added';
      case 'LEAD_UPDATE': return 'Details Updated';
      case 'CRON_RESCAN': return 'Scheduled Rescan';
      case 'CRON_ELEVATED': return 'Elevated Rescan';
      default: return raw || 'Check';
    }
  }

  formatTokenReceipt(log: any): string {
    if ((log?.tokens_used ?? 0) > 0) return `-${log.tokens_used} Token`;
    const tier = (log?.billing_tier || '').toUpperCase();
    const trig = (log?.trigger_event || '').toUpperCase();
    if (tier === 'SYSTEM_MONITOR' || trig === 'CRON_RESCAN' || trig === 'CRON_ELEVATED') return 'System · 0 Tokens';
    if (tier === 'FAILED_NO_CHARGE' || (log?.result || '').toUpperCase() === 'ERROR') return 'Error · 0 Tokens';
    return '0 Tokens';
  }

  formatEngine(raw: string): string {
    switch ((raw || '').toUpperCase()) {
      case 'LIVE_OPENSANCTIONS': return 'Live Watchlists';
      case 'LIVE_GOV_WATCHLISTS': return 'Live Gov Watchlists';
      case 'API_ERROR': return 'API Error';
      default: return raw || 'Live Watchlists';
    }
  }
}
