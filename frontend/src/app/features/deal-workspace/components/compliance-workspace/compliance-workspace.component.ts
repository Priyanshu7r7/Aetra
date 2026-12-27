import { Component, EventEmitter, Input, OnChanges, Output, SimpleChanges } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ComplianceMatrix } from '../../../../core/models/compliance-rule.interface';
import { ComplianceAdvisory } from '../../../../core/models/document-workspace.models';
import { resolveWtoNoticeUrl } from '../../../../core/utils/route.util';
import {
  WtoNoticeView,
  classifyWtoAdvisory,
  getWtoExporterGuidance,
  resolveCountryDisplayName,
  sortAndDedupeAdvisories
} from '../../../../core/utils/wto-advisory.util';
import { TradeIntelligencePanelComponent } from '../trade-intelligence-panel/trade-intelligence-panel.component';
import { ComplianceAccordionComponent } from '../compliance-accordion/compliance-accordion.component';
import { BuyerSanctionsCardComponent } from '../../../../shared/components/buyer-sanctions-card/buyer-sanctions-card.component';

@Component({
  selector: 'app-compliance-workspace',
  standalone: true,
  imports: [CommonModule, FormsModule, TradeIntelligencePanelComponent, ComplianceAccordionComponent, BuyerSanctionsCardComponent],
  templateUrl: './compliance-workspace.component.html',
  styleUrls: ['./compliance-workspace.component.css']
})
export class ComplianceWorkspaceComponent implements OnChanges {
  @Input() lead: any;
  @Input() product: any;
  @Input() canViewCosts = true;
  @Input() complianceStatus: any;
  @Input() complianceRule: any;
  @Input() complianceMatrix: ComplianceMatrix | null = null;
  @Input() advisories: ComplianceAdvisory[] = [];
  @Input() advisoriesPending = false;
  @Input() highlightedAlert = '';
  @Input() originFullName = '';
  @Input() destinationFullName = '';
  @Input() isFetchingCompliance = false;
  @Input() complianceMessage = '';
  @Input() isScreening = false;
  @Input() isRefreshingNews = false;
  @Input() isAcknowledgingFlag = false;
  @Input() isViewingCompliancePdf = false;
  @Input() isDownloadingCompliancePdf = false;
  @Input() savedCustomsFees: number | null = null;
  @Input() savedCostsCurrency = '';

  @Output() runScreening = new EventEmitter<void>();
  @Output() refreshNews = new EventEmitter<void>();
  @Output() reviewMatch = new EventEmitter<any>();
  @Output() requestOverride = new EventEmitter<any>();
  @Output() viewReport = new EventEmitter<void>();
  @Output() downloadReport = new EventEmitter<void>();
  @Output() acknowledgeFlag = new EventEmitter<{ patternCode: string; note: string }>();
  @Output() dismissAdvisory = new EventEmitter<string>();
  @Output() pnlUpdated = new EventEmitter<void>();
  @Output() hsCodeUpdated = new EventEmitter<string>();
  @Output() checklistUpdated = new EventEmitter<void>();

  verifyingFlagCode: string | null = null;
  flagVerificationNote = '';

  complianceView: 'COMPLIANCE' | 'TRADE_INTELLIGENCE' = 'COMPLIANCE';
  showOtherOriginNotices = false;
  showQuickGuide = this.readQuickGuidePref();

  private readQuickGuidePref(): boolean {
    try {
      const saved = typeof localStorage !== 'undefined' ? localStorage.getItem('revoxim_comp_quick_guide_open') : null;
      return saved === '1';
    } catch {
      return false;
    }
  }

  get hasHighSeverityRedFlag(): boolean {
    const flags = this.complianceStatus?.red_flags || [];
    return flags.some((f: any) => !f?.acknowledged && this.isHighSeverityFlag(f));
  }

  get hasCooInChecklist(): boolean {
    const items = this.complianceMatrix?.checklist || [];
    return items.some((item: any) => {
      const k = String(item?.slot_key || '').trim().toLowerCase();
      return k === 'certificate_of_origin' || k === 'coo' || k === 'co';
    });
  }

  toggleQuickGuide(): void {
    this.showQuickGuide = !this.showQuickGuide;
    try {
      if (typeof localStorage !== 'undefined') {
        localStorage.setItem('revoxim_comp_quick_guide_open', this.showQuickGuide ? '1' : '0');
      }
    } catch {
      // ignore storage errors
    }
  }

  getFlagPlainTip(flag: any): string {
    const code = String(flag?.pattern_code || '').toUpperCase();
    const name = String(flag?.pattern_name || '').toLowerCase();
    if (code === 'RF004' || name.includes('mmsi') || name.includes('vessel')) {
      return 'In plain English: Every cargo ship has a 9-digit tracking ID called an MMSI (ask your shipping line or look up the ship name on MarineTraffic). Adding it lets Revoxim check the ship’s country flag automatically.';
    }
    if (code === 'RF002' || name.includes('bank') || name.includes('swift')) {
      return 'In plain English: Confirm the buyer’s bank code (SWIFT) is not in a sanctioned country so your wire payment does not get frozen.';
    }
    if (code === 'RF001' || name.includes('transshipment')) {
      return 'In plain English: Double-check the final destination and notify party so cargo is not secretly routed into a sanctioned country.';
    }
    if (code === 'RF003' || name.includes('dual-use')) {
      return 'In plain English: Some goods have both civilian and military uses — verify no extra export license is required before shipping.';
    }
    return '';
  }

  primaryNoticeViews: WtoNoticeView[] = [];
  otherOriginNoticeViews: WtoNoticeView[] = [];
  otherOriginSummaryLabel = '';

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['advisories'] || changes['product'] || changes['originFullName'] || changes['destinationFullName'] || changes['highlightedAlert']) {
      this.rebuildNoticeViews();
    }
    if ((changes['highlightedAlert'] || changes['advisories']) && this.highlightedAlert && this.advisories.length > 0) {
      this.complianceView = 'COMPLIANCE';
      if (this.otherOriginNoticeViews.some(v => this.isHighlightedAlert(v.advisory))) {
        this.showOtherOriginNotices = true;
      }
      if (typeof document !== 'undefined') {
        setTimeout(() => {
          document.querySelector('.wto-alert-item.highlighted')?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
        }, 80);
      }
    }
  }

  private rebuildNoticeViews(): void {
    const originRaw = this.product?.origin_country || this.originFullName || '';
    const destRaw = this.product?.destination_country || this.destinationFullName || '';
    const sorted = sortAndDedupeAdvisories(this.advisories);
    const primary: WtoNoticeView[] = [];
    const other: WtoNoticeView[] = [];
    const otherCountries: string[] = [];
    const seenCountries = new Set<string>();

    for (const adv of sorted) {
      const view = classifyWtoAdvisory(adv, originRaw, destRaw);
      if (view.isOtherOrigin && !this.isHighlightedAlert(adv)) {
        other.push(view);
        for (const c of view.affectedCountries) {
          if (!seenCountries.has(c)) {
            seenCountries.add(c);
            otherCountries.push(c);
          }
        }
      } else {
        primary.push(view);
      }
    }

    this.primaryNoticeViews = primary;
    this.otherOriginNoticeViews = other;
    if (otherCountries.length <= 3) {
      this.otherOriginSummaryLabel = otherCountries.join(', ');
    } else {
      this.otherOriginSummaryLabel = `${otherCountries.slice(0, 3).join(', ')} +${otherCountries.length - 3}`;
    }
  }

  get totalNoticeCount(): number {
    return this.primaryNoticeViews.length + this.otherOriginNoticeViews.length;
  }

  get originDisplayName(): string {
    return this.originFullName || resolveCountryDisplayName(this.product?.origin_country) || 'your origin';
  }

  getScopeBadgeLabel(view: WtoNoticeView): string {
    if (view.scope === 'match') {
      return `Applies to ${view.affectedCountries.join(', ')}`;
    }
    if (view.scope === 'other_origin') {
      return `Origin: ${view.affectedCountries.join(', ')}`;
    }
    return 'General Rule';
  }

  trackByAdvisory(_index: number, view: WtoNoticeView): string {
    return (view.advisory.document_symbol || view.advisory.id || String(_index)).trim().toUpperCase();
  }

  isHighlightedAlert(adv: ComplianceAdvisory): boolean {
    const key = (this.highlightedAlert || '').trim().toUpperCase();
    if (!key) return false;
    if (key === 'WTO') return true;
    const sym = (adv.document_symbol || adv.id || '').trim().toUpperCase();
    return sym === key || sym.includes(key);
  }

  getWtoAreaLabel(area?: string): string {
    const code = (area || '').toUpperCase();
    if (code === 'SPS') return 'SPS · Food & Plant Safety';
    if (code === 'TBT') return 'TBT · Technical & Labeling';
    return 'WTO Regulatory Notice';
  }

  getWtoActionGuidance(adv: ComplianceAdvisory): string {
    return getWtoExporterGuidance(adv, this.product?.hs_code, this.destinationFullName || this.product?.destination_country);
  }

  getSafeWtoUrl(adv: ComplianceAdvisory): string {
    return resolveWtoNoticeUrl(adv.notice_url, adv.document_symbol);
  }

  getPrimaryWtoSymbol(raw?: string): string {
    if (!raw) return '';
    const parts = raw.split(',').map(s => s.trim()).filter(Boolean);
    return parts[0] || raw.trim();
  }

  getExtraWtoSymbolCount(raw?: string): number {
    if (!raw) return 0;
    const parts = raw.split(',').map(s => s.trim()).filter(Boolean);
    return parts.length > 1 ? parts.length - 1 : 0;
  }

  formatWtoHsPreview(hsText?: string): string {
    if (!hsText) return '';
    const parts = hsText.split(',').map(s => s.trim()).filter(Boolean);
    if (parts.length <= 6) return parts.join(', ');
    const targetPrefix = String(this.product?.hs_code || '').replace(/\D/g, '').slice(0, 4);
    const ordered = targetPrefix
      ? [
          ...parts.filter(p => p.startsWith(targetPrefix)),
          ...parts.filter(p => !p.startsWith(targetPrefix))
        ]
      : parts;
    return `${ordered.slice(0, 6).join(', ')} +${parts.length - 6} more`;
  }

  isHighSeverityFlag(flag: any): boolean {
    return (flag?.severity || '').toUpperCase() === 'HIGH';
  }

  openFlagVerify(flag: any): void {
    this.verifyingFlagCode = flag.pattern_code;
    this.flagVerificationNote = flag.pattern_code === 'RF004'
      ? 'Checked vessel flag registry on MarineTraffic — non-sanctioned commercial flag'
      : 'Reviewed advisory notice and confirmed trade compliance mitigation';
  }

  submitFlagVerify(flag: any): void {
    if (this.isAcknowledgingFlag) return;
    const note = this.flagVerificationNote.trim();
    if (note.length < 5) return;
    this.acknowledgeFlag.emit({ patternCode: flag.pattern_code, note });
    this.verifyingFlagCode = null;
    this.flagVerificationNote = '';
  }

  get ofac50MatchEntities(): any[] {
    if (!this.complianceStatus?.entities) return [];
    return Object.values(this.complianceStatus.entities).filter((e: any) => e.ofac50_status === 'MATCH' || e.ofac50_status === 'OFAC50_MATCH');
  }

  get hasPendingOfac50(): boolean {
    if (!this.complianceStatus?.entities) return false;
    return Object.values(this.complianceStatus.entities).some((e: any) => e.ofac50_status === 'PENDING');
  }
}
