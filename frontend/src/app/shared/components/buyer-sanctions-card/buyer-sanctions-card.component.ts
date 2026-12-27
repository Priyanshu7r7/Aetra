import { Component, EventEmitter, Input, Output } from '@angular/core';
import { CommonModule } from '@angular/common';
import {
  WatchlistHitView,
  buildWatchlistHitViews,
  extractHostname,
  formatCountryList,
  formatDatasetLabel,
  formatWatchlistStatusLabel,
  getVerifyWatchlistRecordUrl,
  rankWatchlistStatus,
  resolveEnginePillMeta,
  singleEffectiveWatchlistStatus,
  toneForWatchlistStatus,
  worstWatchlistStatus,
} from '../../../core/utils/buyer-compliance.util';

export type { WatchlistHitView };

export interface EntityCheckCardRow {
  label: string;
  roleHint: string;
  name: string;
  statusText: string;
  tone: 'ok' | 'warn' | 'bad' | 'muted';
  screenedAt: any;
  isConfigured: boolean;
  coverageBadge?: string;
  coverageTone?: 'ubo' | 'direct';
}

@Component({
  selector: 'app-buyer-sanctions-card',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './buyer-sanctions-card.component.html',
  styleUrls: ['./buyer-sanctions-card.component.css'],
})
export class BuyerSanctionsCardComponent {
  @Input() buyer: any;
  @Input() person: any;
  @Input() bank: any;
  @Input() vessel: any;
  @Input() notifyParty: any;
  @Input() kybSummary: any;
  @Input() osintResult: any;
  @Input() tokenPolicy: any;
  @Input() watchlistHealth: any = null;
  @Input() ofac50Enabled = false;
  @Input() engineMode = '';
  @Input() buyerName = '';
  @Input() eyebrow = 'Buyer Watchlist & Fraud Check';
  @Input() screenButtonLabel = '';
  @Input() overallStatus = '';
  @Input() redFlagCount = 0;
  @Input() ofac50MatchEntities: any[] = [];
  @Input() hasPendingOfac50 = false;
  @Input() showDealFields = false;
  @Input() showReportButtons = false;
  @Input() isScreening = false;
  @Input() isRefreshingNews = false;
  @Input() isViewingCompliancePdf = false;
  @Input() isDownloadingCompliancePdf = false;
  @Input() sectionMode: 'full' | 'banner' | 'breakdown' = 'full';
  @Input() hasHighSeverityRedFlag = false;

  @Output() runScreening = new EventEmitter<void>();
  @Output() refreshNews = new EventEmitter<void>();
  @Output() reviewMatch = new EventEmitter<any>();
  @Output() requestOverride = new EventEmitter<any>();
  @Output() viewReport = new EventEmitter<void>();
  @Output() downloadReport = new EventEmitter<void>();

  private rankStatus(status: string): number {
    return rankWatchlistStatus(status);
  }

  private singleEffectiveStatus(entity: any): string {
    return singleEffectiveWatchlistStatus(entity);
  }

  private activeEntities(): any[] {
    const list = [this.buyer, this.person];
    if (this.showDealFields) {
      list.push(this.bank, this.vessel, this.notifyParty);
    }
    return list.filter(Boolean);
  }

  private worstOf(statuses: string[]): string {
    return worstWatchlistStatus(statuses);
  }

  get buyerEffectiveStatus(): string {
    return this.singleEffectiveStatus(this.buyer);
  }

  get personEffectiveStatus(): string {
    return this.singleEffectiveStatus(this.person);
  }

  get dealPartiesEffectiveStatus(): string {
    const configured = [this.bank, this.vessel, this.notifyParty].filter(
      (e) => e?.status && e.status !== 'UNSCREENED'
    );
    if (!configured.length) return 'UNSCREENED';
    return this.worstOf(configured.map((e) => this.singleEffectiveStatus(e)));
  }

  get dealPartiesPillLabel(): string {
    const st = this.dealPartiesEffectiveStatus;
    if (st === 'UNSCREENED') {
      const anyNamed = [this.bank, this.vessel, this.notifyParty].some((e) => !!e?.entity_name);
      return anyNamed ? 'Unscreened' : 'Not Set';
    }
    return this.statusLabel(st);
  }

  get dealPartiesPillClass(): 'ok' | 'warn' | 'bad' | 'muted' {
    switch (this.dealPartiesEffectiveStatus) {
      case 'MATCH':
      case 'ERROR':
        return 'bad';
      case 'POSSIBLE':
        return 'warn';
      case 'CLEAR':
        return 'ok';
      default:
        return 'muted';
    }
  }

  private toneForEntityStatus(status: string): 'ok' | 'warn' | 'bad' | 'muted' {
    return toneForWatchlistStatus(status);
  }

  private coverageForEntity(
    entity: any,
    forceLocalOnly = false
  ): { badge?: string; tone?: 'ubo' | 'direct' } {
    const st = entity?.status;
    if (!st || st === 'UNSCREENED' || st === 'ERROR') {
      return {};
    }
    const mode = entity?.engine_mode || this.engineMode || '';
    if (!forceLocalOnly && mode === 'LIVE_OPENSANCTIONS') {
      const ofac50 = (entity?.ofac50_status || '').toUpperCase();
      if (ofac50 && ofac50 !== 'SKIPPED') {
        return { badge: 'Gov Lists + 50% UBO', tone: 'ubo' };
      }
      if (this.ofac50Enabled) {
        return { badge: 'Gov Lists (50% UBO on hits)', tone: 'ubo' };
      }
    }
    return { badge: 'Direct Gov Lists (No 50% UBO)', tone: 'direct' };
  }

  get syncFreshnessTone(): 'ok' | 'warn' {
    return this.watchlistHealth?.is_stale ? 'warn' : 'ok';
  }

  get syncFreshnessLabel(): string {
    const h = this.watchlistHealth;
    if (!h || !Array.isArray(h.sources) || h.sources.length === 0) return '';
    if (h.is_stale) {
      const stale: string[] = Array.isArray(h.stale_sources) ? h.stale_sources : [];
      if (stale.length > 0) {
        return `Stale: ${stale.join(', ')} — refresh overdue`;
      }
      return 'Watchlists stale — refresh overdue';
    }
    const rawTs = h.oldest_synced_at || h.latest_synced_at;
    if (!rawTs) return 'Lists synced';
    const ms = Date.now() - new Date(rawTs).getTime();
    if (!Number.isFinite(ms) || ms < 0) return 'Lists synced · just now';
    const mins = Math.floor(ms / 60000);
    if (mins < 1) return 'Lists synced · just now';
    if (mins < 60) return `Lists synced · ${mins}m ago`;
    const hours = Math.floor(mins / 60);
    if (hours < 48) return `Lists synced · ${hours}h ago`;
    const days = Math.floor(hours / 24);
    return `Lists synced · ${days}d ago`;
  }

  get syncFreshnessTooltip(): string {
    const sources: any[] = this.watchlistHealth?.sources || [];
    if (!sources.length) return '';
    return sources
      .map((s) => `${s.label || s.source}: ${s.count ?? 0}${s.is_stale ? ' (stale)' : ''}`)
      .join(' · ');
  }

  get buyerIdentityRows(): EntityCheckCardRow[] {
    const buyerCov = this.coverageForEntity(this.buyer, false);
    const rows: EntityCheckCardRow[] = [
      {
        label: 'Buyer Company',
        roleHint: 'Importing customer on Commercial Invoice & Contract',
        name: this.buyer?.entity_name || this.buyerName || 'Buyer Company',
        statusText: this.statusLabel(this.buyerEffectiveStatus, !!this.buyer?.overridden),
        tone: this.toneForEntityStatus(this.buyerEffectiveStatus),
        screenedAt: this.buyer?.screened_at || null,
        isConfigured: true,
        coverageBadge: buyerCov.badge,
        coverageTone: buyerCov.tone,
      },
    ];
    if (this.person) {
      const personCov = this.coverageForEntity(this.person, false);
      rows.push({
        label: 'Key Contact Person',
        roleHint: 'Authorized buyer representative / signatory',
        name: this.person?.entity_name || 'Key Contact',
        statusText: this.statusLabel(this.personEffectiveStatus, !!this.person?.overridden),
        tone: this.toneForEntityStatus(this.personEffectiveStatus),
        screenedAt: this.person?.screened_at || null,
        isConfigured: true,
        coverageBadge: personCov.badge,
        coverageTone: personCov.tone,
      });
    }
    return rows;
  }

  get dealPartyRows(): Array<EntityCheckCardRow & { summary: string }> {
    if (!this.showDealFields) return [];
    const defs = [
      {
        label: 'Buyer / Settlement Bank',
        roleHint: 'Handles international payment or L/C settlement',
        entity: this.bank,
      },
      {
        label: 'Ocean Vessel / Carrier',
        roleHint: 'Cargo ship checked against shadow-fleet blacklists',
        entity: this.vessel,
      },
      {
        label: 'Notify Party (B/L)',
        roleHint: 'Arrival contact / customs broker on Bill of Lading',
        entity: this.notifyParty,
      },
    ];
    return defs.map((d) => {
      const e = d.entity;
      const configured = !!e?.entity_name || (!!e?.status && e.status !== 'UNSCREENED');
      if (!configured) {
        return {
          label: d.label,
          roleHint: d.roleHint,
          name: 'Not specified on this deal',
          statusText: 'Not Set',
          tone: 'muted',
          summary: 'Not specified on deal',
          screenedAt: null,
          isConfigured: false,
        };
      }
      const eff = this.singleEffectiveStatus(e);
      const st = this.statusLabel(eff, !!e?.overridden);
      const cov = this.coverageForEntity(e, true);
      return {
        label: d.label,
        roleHint: d.roleHint,
        name: e.entity_name || 'Specified',
        statusText: st,
        tone: this.toneForEntityStatus(eff),
        summary: `${e.entity_name || 'Specified'} · ${st}`,
        screenedAt: e?.screened_at || null,
        isConfigured: true,
        coverageBadge: cov.badge,
        coverageTone: cov.tone,
      };
    });
  }

  get effectiveStatus(): string {
    const entities = this.activeEntities();
    if (!entities.length) return 'UNSCREENED';
    return this.worstOf(entities.map((e) => this.singleEffectiveStatus(e)));
  }

  get effectiveOverall(): string {
    return this.overallStatus || this.effectiveStatus;
  }

  get resolvedEngineMode(): string {
    const mode = this.engineMode || this.buyer?.engine_mode || this.person?.engine_mode || '';
    if (this.effectiveStatus === 'ERROR' || this.activeEntities().some((e) => e?.status === 'ERROR')) {
      return 'API_ERROR';
    }
    return mode || 'LIVE_OPENSANCTIONS';
  }

  get enginePillLabel(): string {
    return resolveEnginePillMeta(this.resolvedEngineMode).label;
  }

  get enginePillClass(): 'live' | 'sim' | 'err' {
    return resolveEnginePillMeta(this.resolvedEngineMode).cssClass;
  }

  get resolvedErrorMessage(): string {
    return this.activeEntities().find((e) => e?.error_message)?.error_message || '';
  }

  get resolvedOsint(): any {
    return this.osintResult || this.buyer?.osint_result || this.person?.osint_result || null;
  }

  get osintBadgeLabel(): string {
    const o = this.resolvedOsint;
    if (!o) return 'Not Checked';
    if (o.status === 'ALERT' || o.risk === 'HIGH' || o.risk === 'MEDIUM') return `Alert (${o.risk || 'RISK'})`;
    if (o.status === 'CLEAR' || o.risk === 'LOW') return 'Clear';
    return 'Unavailable';
  }

  get osintBadgeClass(): 'ok' | 'warn' | 'bad' | 'muted' {
    const o = this.resolvedOsint;
    if (!o) return 'muted';
    if (o.status === 'ALERT' || o.risk === 'HIGH') return 'bad';
    if (o.risk === 'MEDIUM' || o.status === 'UNAVAILABLE' || o.risk === 'UNKNOWN') return 'warn';
    return 'ok';
  }

  get resolvedOfac50Pending(): boolean {
    return this.hasPendingOfac50 || this.buyer?.ofac50_status === 'PENDING';
  }

  get resolvedOfac50Matches(): any[] {
    if (this.ofac50MatchEntities?.length) return this.ofac50MatchEntities;
    if (this.buyer?.ofac50_status === 'OFAC50_MATCH' || this.buyer?.ofac50_status === 'MATCH') {
      return [this.buyer];
    }
    return [];
  }

  get uboStatus(): 'MATCH_FOUND' | 'DECLARED_VERIFIED' | 'UNVERIFIED' {
    if (this.resolvedOfac50Matches.length > 0 || this.kybSummary?.ubo?.status === 'MATCH_FOUND') {
      return 'MATCH_FOUND';
    }
    if (this.kybSummary?.ubo?.status === 'DECLARED_VERIFIED') {
      return 'DECLARED_VERIFIED';
    }
    return 'UNVERIFIED';
  }

  get uboDisplayText(): string {
    if (this.resolvedOfac50Pending) return 'Analyzing…';
    switch (this.uboStatus) {
      case 'MATCH_FOUND':
        return 'Match Found';
      case 'DECLARED_VERIFIED':
        return 'UBO Form Verified';
      default:
        return this.kybSummary?.proofs_required ? 'Collect UBO / Proof' : 'Watchlists Clear';
    }
  }

  get uboDisplayClass(): 'ok' | 'warn' | 'bad' | 'muted' {
    if (this.resolvedOfac50Pending) return 'warn';
    if (this.uboStatus === 'MATCH_FOUND') return 'bad';
    if (this.uboStatus === 'DECLARED_VERIFIED') return 'ok';
    return this.kybSummary?.proofs_required ? 'warn' : 'ok';
  }

  get osintPlainSummary(): string {
    const o = this.resolvedOsint;
    if (!o) {
      return 'Public news & fraud search runs automatically when you screen a buyer or handle deals above $50,000.';
    }
    if (o.status === 'CLEAR' || o.risk === 'LOW') {
      return o.gemini_summary || 'No fraud, smuggling, or sanctions enforcement cases linked to this buyer across monitored news & regulators.';
    }
    if (o.status === 'ALERT' || o.risk === 'HIGH' || o.risk === 'MEDIUM') {
      return o.gemini_summary || 'Potentially relevant enforcement or fraud news was found — review the headlines below before shipping.';
    }
    return 'News & AI verification could not complete during the last scan — click Retry News Check (Free) to run a live check without spending a buyer token.';
  }

  get osintSectionLabel(): string {
    const o = this.resolvedOsint;
    if (!o) return 'Not Searched Yet';
    if (o.status === 'CLEAR' || o.risk === 'LOW') return 'Clear — No Fraud News';
    if (o.status === 'ALERT' || o.risk === 'HIGH' || o.risk === 'MEDIUM') return `Risk Alert (${o.risk || 'FLAG'})`;
    return 'Unavailable — Retry Free';
  }

  get recommendationLabel(): string {
    if (this.effectiveOverall === 'MATCH' || this.resolvedOfac50Matches.length > 0 || this.resolvedOsint?.risk === 'HIGH') {
      return 'Block Deal';
    }
    if (this.effectiveStatus === 'ERROR') {
      return 'Hold — API Error';
    }
    if (this.effectiveOverall === 'POSSIBLE' || (this.showDealFields && this.redFlagCount > 0)) {
      return 'Review Advisory';
    }
    if (this.kybSummary?.proofs_required && this.uboStatus === 'UNVERIFIED') {
      return 'Collect Buyer Proofs';
    }
    return 'Proceed Safe';
  }

  get recommendationGuidance(): string {
    switch (this.recommendationLabel) {
      case 'Block Deal':
        return 'Do not ship goods, sign export contracts, or release payment until a compliance officer reviews this critical watchlist or fraud alert.';
      case 'Hold — API Error':
        return 'Live screening could not finish cleanly. Re-check once your connection or watchlist key is restored before shipping.';
      case 'Review Advisory':
        return 'Watchlist checks need a quick human look (either a possible name match or a shipment risk advisory below). Verify details before dispatch.';
      case 'Collect Buyer Proofs':
        return 'No blacklist hits were found, but because of payment terms or corridor rules, collect the buyer\'s Tax/Registration ID or UBO confirmation before releasing original documents.';
      default:
        return this.showDealFields
          ? 'Cleared across 8 official watchlists (US OFAC, US BIS/CSL, UK, EU, UN, Canada, Switzerland & Australia). Double-check that your buyer, bank, and vessel names match your Commercial Invoice & Bill of Lading before shipping.'
          : 'No matches found across 8 official watchlists (US OFAC, US BIS/CSL, UK, EU, UN, Canada, Switzerland & Australia). Safe to send quotations and proceed with export discussions.';
    }
  }

  get recommendationClass(): 'ok' | 'warn' | 'bad' {
    if (this.effectiveOverall === 'MATCH' || this.resolvedOfac50Matches.length > 0 || this.resolvedOsint?.risk === 'HIGH' || this.effectiveStatus === 'ERROR') {
      return 'bad';
    }
    if (this.effectiveOverall === 'POSSIBLE' || (this.showDealFields && this.redFlagCount > 0) || (this.kybSummary?.proofs_required && this.uboStatus === 'UNVERIFIED')) {
      return 'warn';
    }
    return 'ok';
  }

  get bannerTone(): 'ok' | 'warn' | 'bad' | 'muted' {
    if (
      this.effectiveStatus === 'MATCH' ||
      this.effectiveStatus === 'ERROR' ||
      this.resolvedOfac50Matches.length > 0 ||
      this.resolvedOsint?.risk === 'HIGH' ||
      (this.showDealFields && this.hasHighSeverityRedFlag)
    ) {
      return 'bad';
    }
    if (
      this.effectiveStatus === 'POSSIBLE' ||
      this.resolvedOsint?.risk === 'MEDIUM' ||
      this.resolvedOfac50Pending ||
      (this.showDealFields && this.redFlagCount > 0)
    ) {
      return 'warn';
    }
    if (this.effectiveStatus === 'CLEAR') {
      return 'ok';
    }
    return 'muted';
  }

  get bannerHeadline(): string {
    if (this.buyer?.overridden && this.effectiveStatus === 'CLEAR' && !(this.showDealFields && this.redFlagCount > 0)) {
      return 'Sanctions Match Overridden — Cleared';
    }
    if (this.effectiveStatus === 'MATCH' || this.resolvedOfac50Matches.length > 0) {
      return 'Sanctions Match Found — Hold Shipment';
    }
    if (this.effectiveStatus === 'ERROR') {
      return 'Watchlist Screening Error — Manual Retry Needed';
    }
    if (this.showDealFields && this.hasHighSeverityRedFlag) {
      return 'High-Risk Route Flag — Review Required Before Shipping';
    }
    if (this.effectiveStatus === 'POSSIBLE') {
      return 'Possible Match Found — Human Review Needed';
    }
    if (this.showDealFields && this.redFlagCount > 0) {
      const noun = this.redFlagCount === 1 ? 'Check' : 'Checks';
      return `Buyer & Parties Cleared — ${this.redFlagCount} ${noun} Needed`;
    }
    if (this.effectiveStatus === 'CLEAR') {
      return 'Buyer & Parties Cleared — Ready to Proceed';
    }
    return this.headlineText;
  }

  get bannerPlainSummary(): string {
    if (this.effectiveStatus === 'MATCH' || this.resolvedOfac50Matches.length > 0) {
      return 'A confirmed watchlist or sanctioned-owner match was detected. Do not ship or transfer funds until compliance reviews and clears it.';
    }
    if (this.effectiveStatus === 'ERROR') {
      return 'Live screening could not finish. Retry before dispatching this shipment.';
    }
    if (this.showDealFields && this.hasHighSeverityRedFlag) {
      return 'A high-severity route or bank risk flag is active. Review the red alert card below before booking.';
    }
    if (this.effectiveStatus === 'POSSIBLE') {
      return 'A similar name was found on a watchlist. Click Review Match to confirm whether this is a false positive.';
    }
    if (this.showDealFields && this.redFlagCount > 0) {
      const who = this.buyer?.entity_name || this.buyerName || 'Your buyer';
      const person = this.person?.entity_name ? ` + ${this.person.entity_name}` : '';
      return `${who}${person} passed all 8 government blacklists. Review the yellow item${this.redFlagCount > 1 ? 's' : ''} below before booking.`;
    }
    if (this.effectiveStatus === 'CLEAR') {
      return 'Passed all 8 official government watchlists with no active risk flags. Double-check names match your Invoice & Bill of Lading.';
    }
    return 'Click Screen Buyer to run global government watchlist and fraud checks.';
  }

  get headlineTone(): 'ok' | 'warn' | 'bad' | 'muted' {
    if (
      this.effectiveStatus === 'MATCH' ||
      this.effectiveStatus === 'ERROR' ||
      this.resolvedOfac50Matches.length > 0 ||
      this.resolvedOsint?.risk === 'HIGH'
    ) {
      return 'bad';
    }
    if (
      this.effectiveStatus === 'POSSIBLE' ||
      this.resolvedOsint?.risk === 'MEDIUM' ||
      (this.showDealFields && this.redFlagCount > 0)
    ) {
      return 'warn';
    }
    if (this.effectiveStatus === 'CLEAR') {
      return 'ok';
    }
    return 'muted';
  }

  get watchlistPillLabel(): string {
    return this.statusLabel(this.effectiveStatus, !!this.buyer?.overridden);
  }

  get riskMetricLabel(): string {
    if (this.hasHighSeverityRedFlag) return `${this.redFlagCount} High Risk`;
    if (this.redFlagCount > 0) return `${this.redFlagCount} To Review`;
    return 'No Flags';
  }

  get riskMetricClass(): 'ok' | 'warn' | 'bad' {
    if (this.hasHighSeverityRedFlag) return 'bad';
    if (this.redFlagCount > 0) return 'warn';
    return 'ok';
  }

  get emailSummaryClass(): 'ok' | 'warn' | 'bad' | 'muted' {
    switch ((this.kybSummary?.email_check?.status || '').toUpperCase()) {
      case 'VERIFIED':
        return 'ok';
      case 'FREE_WEBMAIL':
        return 'warn';
      case 'INVALID_DOMAIN':
        return 'bad';
      default:
        return 'muted';
    }
  }

  get emailSummaryLabel(): string {
    const ec = this.kybSummary?.email_check;
    switch ((ec?.status || '').toUpperCase()) {
      case 'VERIFIED':
        return ec?.domain ? `@${ec.domain} · MX OK` : 'Corporate MX OK';
      case 'FREE_WEBMAIL':
        return ec?.domain ? `Free (${ec.domain})` : 'Free Webmail';
      case 'INVALID_DOMAIN':
        return 'Invalid Domain';
      default:
        return 'No Email';
    }
  }

  get profileReadyClass(): 'ok' | 'warn' | 'muted' {
    const comp = this.kybSummary?.completeness;
    if (!comp) return 'muted';
    if ((this.kybSummary?.tax_validation?.format_status || '').toUpperCase() === 'INVALID') {
      return 'warn';
    }
    return comp.completeness_pct >= 100 ? 'ok' : 'warn';
  }

  get profileReadyLabel(): string {
    const comp = this.kybSummary?.completeness;
    if (!comp) return 'Unchecked';
    if ((this.kybSummary?.tax_validation?.format_status || '').toUpperCase() === 'INVALID') {
      return 'Check Tax ID';
    }
    if (comp.completeness_pct >= 100) return '100% Ready';
    if (!comp.tax_id_present) return 'Missing Tax ID';
    return `${comp.completeness_pct ?? 0}% Ready`;
  }

  get headlineText(): string {
    if (this.buyer?.overridden && this.effectiveStatus === 'CLEAR') {
      return 'Sanctions Match Overridden (False Positive)';
    }
    switch (this.effectiveStatus) {
      case 'UNSCREENED':
        return 'Buyer Not Yet Screened';
      case 'ERROR':
        return 'Watchlist Screening Error — Manual Retry Needed';
      case 'CLEAR':
        return 'No Sanctions Matches Found';
      case 'POSSIBLE':
        return 'Possible Watchlist Match — Review Required';
      case 'MATCH':
        return 'Confirmed Sanctions Match';
      default:
        return 'Buyer Verification Status';
    }
  }

  get isOutOfTokens(): boolean {
    if (
      this.showDealFields &&
      this.buyerEffectiveStatus !== 'UNSCREENED' &&
      this.buyerEffectiveStatus !== 'ERROR'
    ) {
      return false;
    }
    if (!this.tokenPolicy) return false;
    return (this.tokenPolicy.next_scan_token_cost ?? 0) > 0 &&
      (this.tokenPolicy.tokens_balance ?? 0) < this.tokenPolicy.next_scan_token_cost;
  }

  get tokenStatusCopy(): string {
    if (!this.tokenPolicy) return '';
    const bal = this.tokenPolicy.tokens_balance ?? 0;
    if (
      this.showDealFields &&
      this.buyerEffectiveStatus !== 'UNSCREENED' &&
      this.buyerEffectiveStatus !== 'ERROR'
    ) {
      return `Shipment party checks free · ${bal} buyer tokens left`;
    }
    const cost = this.tokenPolicy.next_scan_token_cost ?? 0;
    if (cost === 0) {
      return `Free check · ${bal} tokens left`;
    }
    return `${cost} Token per scan · ${bal} tokens left`;
  }

  get primaryScreenLabel(): string {
    if (this.isScreening) return 'Screening…';
    if (this.showDealFields) {
      if (this.buyerEffectiveStatus !== 'UNSCREENED' && this.buyerEffectiveStatus !== 'ERROR') {
        return 'Check Shipment Parties (Free)';
      }
      const baseDeal = 'Screen Buyer & Deal';
      if (!this.tokenPolicy) return baseDeal;
      const dealCost = this.tokenPolicy.next_scan_token_cost ?? 0;
      return dealCost === 0 ? `${baseDeal} (Free)` : `${baseDeal} (${dealCost} Token)`;
    }
    let base = this.effectiveStatus === 'UNSCREENED' ? 'Run Screening' : 'Re-Screen';
    if (this.screenButtonLabel) {
      base = this.effectiveStatus === 'UNSCREENED' ? this.screenButtonLabel : `Re-${this.screenButtonLabel}`;
    }
    if (!this.tokenPolicy) return base;
    const cost = this.tokenPolicy.next_scan_token_cost ?? 0;
    return cost === 0 ? `${base} (Free)` : `${base} (${cost} Token)`;
  }

  get hasConfirmedHit(): boolean {
    return this.hitEntities.some((h) => h.isConfirmed);
  }

  get hasPossibleHit(): boolean {
    return !this.hasConfirmedHit && this.hitEntities.some((h) => !h.isConfirmed);
  }

  get hitEntities(): WatchlistHitView[] {
    const candidates: Array<{ roleLabel: string; entity: any; fallbackName: string }> = [
      { roleLabel: 'Company', entity: this.buyer, fallbackName: this.buyerName || 'Buyer Company' },
      { roleLabel: 'Key Contact', entity: this.person, fallbackName: 'Key Contact' },
    ];
    if (this.showDealFields) {
      candidates.push(
        { roleLabel: 'L/C Bank', entity: this.bank, fallbackName: 'Issuing / Advising Bank' },
        { roleLabel: 'Vessel / Carrier', entity: this.vessel, fallbackName: 'Vessel / Carrier' },
        { roleLabel: 'Notify Party', entity: this.notifyParty, fallbackName: 'Notify Party' }
      );
    }
    return buildWatchlistHitViews(candidates);
  }

  statusLabel(status: string, overridden = false): string {
    return formatWatchlistStatusLabel(status, overridden);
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
}
