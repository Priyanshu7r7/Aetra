import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  EventEmitter,
  Input,
  OnChanges,
  OnDestroy,
  Output,
  SimpleChanges,
} from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import type { Lead } from '../../../../core/models/lead.interface';
import type { LeadProduct } from '../../../../core/models/lead-product.interface';
import type { LeadNoteEntry } from '../../../../core/models/lead-note.interface';
import { formatDealCode } from '../../../../core/utils/deal-format.util';
import {
  CountryMeta,
  KybAuditDetails,
  KybAuditRow,
  ReadinessSegment,
  ReadinessTelemetry,
  buildKybAuditDetails,
  buildMailtoHref,
  buildWhatsAppUrl,
  computeReadinessSegments,
  getEntityInitials,
  getLeadBlockers,
  getLeadTrustMeta,
  isDealClosed,
  resolveCountryDisplay,
  resolveOsintPulse,
} from '../../utils/contacts-triage.util';

@Component({
  selector: 'app-contact-dossier-panel',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './contact-dossier-panel.component.html',
  styleUrls: ['./contact-dossier-panel.component.css'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ContactDossierPanelComponent implements OnChanges, OnDestroy {
  @Input() lead: Lead | null = null;
  @Input() countryLookup: ReadonlyMap<string, CountryMeta> = new Map();
  @Input() complianceStatus: any = null;
  @Input() notes: LeadNoteEntry[] = [];
  @Input() isLoadingDetails = false;
  @Input() isRescreening = false;
  @Input() isSavingRule = false;
  @Input() isExpanded = false;

  @Output() close = new EventEmitter<void>();
  @Output() toggleExpand = new EventEmitter<void>();
  @Output() newDeal = new EventEmitter<Lead>();
  @Output() openProfile = new EventEmitter<Lead>();
  @Output() editLead = new EventEmitter<{ lead: Lead; focusField?: 'tax_id' | 'buyer_address' }>();
  @Output() openDeal = new EventEmitter<{ lead: Lead; deal: LeadProduct }>();
  @Output() rescreen = new EventEmitter<Lead>();
  @Output() copyValue = new EventEmitter<{ label: string; value: string }>();
  @Output() pinRule = new EventEmitter<{ lead: Lead; body: string }>();

  activeTab: 'overview' | 'deals' | 'kyb' = 'overview';
  copiedKey: string | null = null;
  showRuleComposer = false;
  ruleDraft = '';
  private copyTimer: any = null;
  private lastLeadId: number | null = null;

  constructor(private cdr: ChangeDetectorRef) {}

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['lead']) {
      const nextId = this.lead?.id ?? null;
      if (nextId !== this.lastLeadId) {
        this.lastLeadId = nextId;
        this.showRuleComposer = false;
        this.ruleDraft = '';
      }
    }
  }

  ngOnDestroy(): void {
    if (this.copyTimer) clearTimeout(this.copyTimer);
  }

  get initials(): string {
    return getEntityInitials(this.lead);
  }

  get countryMeta(): CountryMeta | null {
    return resolveCountryDisplay(this.lead?.buyer_country, this.countryLookup);
  }

  get effectiveLead(): Lead | null {
    if (!this.lead) return null;
    const liveStatus = this.complianceStatus?.buyer?.status || this.complianceStatus?.status;
    if (liveStatus && !this.lead.sanctions_status) {
      return { ...this.lead, sanctions_status: liveStatus };
    }
    return this.lead;
  }

  get trustMeta() {
    return getLeadTrustMeta(this.effectiveLead);
  }

  get blockers() {
    return getLeadBlockers(this.lead);
  }

  get readiness(): ReadinessTelemetry {
    return computeReadinessSegments(this.effectiveLead, this.complianceStatus);
  }

  get osintSummary() {
    return resolveOsintPulse(this.complianceStatus);
  }

  get taxLabel(): string {
    return this.countryMeta?.tax || 'TRN / Tax ID';
  }

  get mailtoHref(): string | null {
    return buildMailtoHref(this.lead?.email);
  }

  get whatsappUrl(): string | null {
    return buildWhatsAppUrl(this.lead?.mobile_no || this.lead?.phone_no);
  }

  get kybAudit(): KybAuditDetails {
    return buildKybAuditDetails(this.lead, this.complianceStatus);
  }

  get kybAuditRows(): KybAuditRow[] {
    const audit = this.kybAudit;
    return [audit.ofac, audit.osint, audit.email, audit.corridor, audit.tax, audit.ubo];
  }

  get pinnedRules(): LeadNoteEntry[] {
    return (this.notes || []).filter((n) => n.is_pinned);
  }

  get deals(): LeadProduct[] {
    return Array.isArray(this.lead?.products) ? this.lead!.products : [];
  }

  get activeDeals(): LeadProduct[] {
    return this.deals.filter((d) => !isDealClosed(d));
  }

  get closedDeals(): LeadProduct[] {
    return this.deals.filter((d) => isDealClosed(d));
  }

  get previewActiveDeals(): LeadProduct[] {
    return this.activeDeals.slice(0, 3);
  }

  dealCode(deal: LeadProduct): string {
    return formatDealCode(deal);
  }

  onSegmentClick(seg: ReadinessSegment): void {
    if (!this.lead) return;
    if (seg.focusField) {
      this.editLead.emit({ lead: this.lead, focusField: seg.focusField });
    } else {
      this.activeTab = 'kyb';
    }
  }

  onCopy(key: string, label: string, value?: string | null): void {
    const clean = (value || '').trim();
    if (!clean) return;
    this.copyValue.emit({ label, value: clean });
    this.copiedKey = key;
    if (this.copyTimer) clearTimeout(this.copyTimer);
    this.copyTimer = setTimeout(() => {
      this.copiedKey = null;
      this.cdr.markForCheck();
    }, 1400);
  }

  submitRule(): void {
    const body = this.ruleDraft.trim();
    if (!body || !this.lead || this.isSavingRule) return;
    this.pinRule.emit({ lead: this.lead, body });
    this.ruleDraft = '';
    this.showRuleComposer = false;
  }
}
