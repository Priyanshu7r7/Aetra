import { Component, Input, Output, EventEmitter, OnChanges, SimpleChanges } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { finalize } from 'rxjs/operators';
import { ApiService } from '../../../../core/services/api.service';
import { ProductService } from '../../../../core/services/product.service';
import { DealLedgerService } from '../../../../core/services/deal-ledger.service';
import { ToastService } from '../../../../core/services/toast.service';
import { DealLedgerEvent, FieldDiff, LedgerChainReport } from '../../../../core/models/deal-ledger.interface';

type LedgerFilterKey = 'All' | string;

function extractDiffEntries(activity: DealLedgerEvent): FieldDiff[] {
  if (!activity?.diff_json) return [];
  try {
    const parsed = JSON.parse(activity.diff_json);
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

function isImmutableLedgerEvent(activity: DealLedgerEvent): boolean {
  return (
    activity?.event_class === 'COMPLIANCE_AUDIT' ||
    activity?.event_class === 'SYSTEM_DIFF' ||
    activity?.event_class === 'MILESTONE' ||
    activity?.event_class === 'RETRACTION'
  );
}

function getDaysSinceLastRecordedActivity(events: DealLedgerEvent[]): number | null {
  if (!events?.length) return null;
  const timestamps = events
    .map((e) => new Date(e.recorded_at || e.occurred_at || e.created_at).getTime())
    .filter((t) => !Number.isNaN(t));
  if (!timestamps.length) return null;
  const latest = Math.max(...timestamps);
  return Math.max(0, Math.floor((Date.now() - latest) / (24 * 60 * 60 * 1000)));
}

function filterAndSortLedgerEvents(events: DealLedgerEvent[], filter: LedgerFilterKey, query: string): DealLedgerEvent[] {
  const q = (query || '').trim().toLowerCase();
  return (events || []).filter((e) => {
    if (filter && filter !== 'All') {
      const f = filter.toLowerCase();
      const plat = (e.platform || '').toLowerCase();
      const cls = (e.event_class || '').toLowerCase();
      if (!plat.includes(f) && !cls.includes(f)) return false;
    }
    if (!q) return true;
    return (
      (e.summary || '').toLowerCase().includes(q) ||
      (e.remarks || '').toLowerCase().includes(q) ||
      (e.platform || '').toLowerCase().includes(q) ||
      (e.actor_name || '').toLowerCase().includes(q)
    );
  });
}

@Component({
  selector: 'app-activity-log',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './activity-log.component.html',
  styleUrls: ['./activity-log.component.css']
})
export class ActivityLogComponent implements OnChanges {
  @Input() product!: any;
  @Input() events: DealLedgerEvent[] = [];
  @Input() chainReport: LedgerChainReport | null = null;
  @Input() isLoading = false;

  @Output() activityAdded = new EventEmitter<void>();

  // Composer state
  activityPlatform = 'WhatsApp';
  activityDirection: 'OUTBOUND' | 'INBOUND' = 'OUTBOUND';
  activityOutcome = 'CONFIRMED';
  counterpartyContact = '';
  activitySummary = '';
  buyerResponse = '';
  activityRemarks = '';
  activityOccurredAt = this.getNowLocal();
  activityFollowUpDate = '';
  activityNextAction = '';
  selectedEvidenceFile: File | null = null;

  isAddingActivity = false;
  isSuccessState = false;
  activityError = '';
  exportingMode: 'external' | 'internal' | null = null;
  showExportMenu = false;

  // Filter & Search
  activitySearchQuery = '';
  activityFilter: LedgerFilterKey = 'All';
  expandedActivities: Set<number> = new Set();

  isFormExpanded = false;
  showFollowUpFields = false;

  // Delete & Amendment inline state
  deletingActivityId: number | null = null;
  amendingActivityId: number | null = null;
  amendSummary = '';
  amendRemarks = '';
  amendReason = '';
  isAmending = false;

  uploadingEvidenceForId: number | null = null;

  constructor(
    private api: ApiService,
    private productService: ProductService,
    private ledgerService: DealLedgerService,
    private toast: ToastService
  ) { }

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['product'] && this.product?.id) {
      this.deletingActivityId = null;
      this.amendingActivityId = null;
      this.showExportMenu = false;
    }
  }

  get sourceEvents(): DealLedgerEvent[] {
    if (this.events && this.events.length > 0) return this.events;
    return (this.product?.activities as DealLedgerEvent[]) || [];
  }

  getNowLocal(): string {
    const tzoffset = new Date().getTimezoneOffset() * 60000;
    return new Date(Date.now() - tzoffset).toISOString().slice(0, 16);
  }

  getDaysSinceLastActivity(): number | null {
    return getDaysSinceLastRecordedActivity(this.sourceEvents);
  }

  isActivityStale(): boolean {
    const days = this.getDaysSinceLastActivity();
    return days !== null && days > 5;
  }

  quickLog(channel: string, summary?: string) {
    this.isFormExpanded = true;
    if (summary !== undefined) {
      this.activityPlatform = channel;
      this.activitySummary = summary;
    } else {
      switch (channel) {
        case 'Called buyer':
          this.activityPlatform = 'Phone Call';
          this.activityDirection = 'OUTBOUND';
          this.activitySummary = 'Called buyer regarding ';
          break;
        case 'Emailed buyer':
          this.activityPlatform = 'Email';
          this.activityDirection = 'OUTBOUND';
          this.activitySummary = 'Sent email to buyer regarding ';
          break;
        case 'WhatsApp':
          this.activityPlatform = 'WhatsApp';
          this.activityDirection = 'OUTBOUND';
          this.activitySummary = 'WhatsApp update with buyer: ';
          break;
        case 'Video call':
          this.activityPlatform = 'Video Call (Zoom / Teams / Meet)';
          this.activityDirection = 'OUTBOUND';
          this.activitySummary = 'Video call with buyer: ';
          break;
        case 'Bank / LC':
          this.activityPlatform = 'Bank / LC Desk';
          this.activityDirection = 'OUTBOUND';
          this.activitySummary = 'Bank / LC coordination: ';
          break;
        case 'CHA / Forwarder':
          this.activityPlatform = 'CHA / Freight Forwarder';
          this.activityDirection = 'OUTBOUND';
          this.activitySummary = 'Forwarder / Customs update: ';
          break;
        default:
          this.activityPlatform = 'Other';
          this.activitySummary = '';
      }
    }
    setTimeout(() => {
      const ta = document.getElementById('activitySummaryTextarea') as HTMLTextAreaElement;
      if (ta) {
        ta.focus();
        ta.setSelectionRange(ta.value.length, ta.value.length);
      }
    }, 40);
  }

  setOccurredAtShortcut(minutesAgo: number) {
    const d = new Date(Date.now() - minutesAgo * 60000);
    const tzoffset = d.getTimezoneOffset() * 60000;
    this.activityOccurredAt = new Date(d.getTime() - tzoffset).toISOString().slice(0, 16);
  }

  onEvidenceSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    if (input.files && input.files.length > 0) {
      this.selectedEvidenceFile = input.files[0];
    }
  }

  clearSelectedEvidence(): void {
    this.selectedEvidenceFile = null;
  }

  addActivity() {
    if (this.isAddingActivity) return;
    this.activityError = '';

    if (!this.activityPlatform) {
      this.activityError = 'Select the communication channel first.';
      return;
    }
    if (!this.activitySummary?.trim() || this.activitySummary.trim().length < 5) {
      this.activityError = 'Summarize the communication in at least 5 characters.';
      return;
    }
    if (!this.product?.id) {
      this.activityError = 'Product context is missing. Reload the deal.';
      return;
    }

    this.isAddingActivity = true;

    const payload: any = {
      platform: this.activityPlatform,
      activity_type: 'Interaction',
      direction: this.activityDirection,
      outcome: this.activityOutcome,
      counterparty_contact: this.counterpartyContact.trim(),
      summary: this.activitySummary.trim(),
      buyer_response: this.buyerResponse.trim(),
      remarks: this.activityRemarks.trim(),
      stage_id: this.product.pipeline_stage || 1,
      occurred_at: new Date(this.activityOccurredAt).toISOString(),
      next_action: this.activityNextAction.trim(),
      follow_up_date: this.activityFollowUpDate ? new Date(this.activityFollowUpDate).toISOString() : ''
    };

    const fileToUpload = this.selectedEvidenceFile;

    this.api.addDealActivity(this.product.id, payload).subscribe({
      next: (created: DealLedgerEvent) => {
        const finalizeComposer = () => {
          this.isAddingActivity = false;
          this.isSuccessState = true;
          this.activitySummary = '';
          this.buyerResponse = '';
          this.activityRemarks = '';
          this.counterpartyContact = '';
          this.activityNextAction = '';
          this.activityFollowUpDate = '';
          this.selectedEvidenceFile = null;
          this.activityOccurredAt = this.getNowLocal();
          this.showFollowUpFields = false;
          this.isFormExpanded = false;
          setTimeout(() => (this.isSuccessState = false), 1500);
          this.activityAdded.emit();
        };

        if (fileToUpload && created?.id) {
          this.productService.uploadActivityEvidence(created.id, fileToUpload).subscribe({
            next: () => {
              this.toast.success('Entry and SHA-256 evidence sealed in ledger.');
              finalizeComposer();
            },
            error: () => {
              this.toast.warning('Entry saved, but evidence upload failed — attach from the entry card.');
              finalizeComposer();
            }
          });
        } else {
          this.toast.success('Trade communication sealed in deal ledger.');
          finalizeComposer();
        }
      },
      error: (err: any) => {
        this.isAddingActivity = false;
        this.activityError = err?.error?.error || 'Entry could not be saved — please try again.';
        this.toast.error(this.activityError);
      }
    });
  }

  getFilteredActivities(): DealLedgerEvent[] {
    return filterAndSortLedgerEvents(this.sourceEvents, this.activityFilter, this.activitySearchQuery);
  }

  isSystemEntry(activity: DealLedgerEvent): boolean {
    return isImmutableLedgerEvent(activity);
  }

  getDiffs(activity: DealLedgerEvent): FieldDiff[] {
    return extractDiffEntries(activity);
  }

  toggleActivityExpand(activityId: number | undefined) {
    if (!activityId) return;
    if (this.expandedActivities.has(activityId)) {
      this.expandedActivities.delete(activityId);
    } else {
      this.expandedActivities.add(activityId);
    }
  }

  // --- Amendment Flow ---
  startAmend(activity: DealLedgerEvent, event: Event) {
    event.stopPropagation();
    if (this.isSystemEntry(activity)) return;
    this.deletingActivityId = null;
    this.amendingActivityId = activity.id;
    this.amendSummary = activity.summary;
    this.amendRemarks = activity.remarks || '';
    this.amendReason = '';
  }

  cancelAmend(event: Event) {
    event.stopPropagation();
    this.amendingActivityId = null;
  }

  submitAmend(activity: DealLedgerEvent, event: Event) {
    event.stopPropagation();
    if (!this.amendSummary.trim() || !this.amendReason.trim()) {
      this.toast.error('Updated wording and amendment reason are both required.');
      return;
    }
    this.isAmending = true;
    this.productService.amendDealActivity(activity.id, {
      summary: this.amendSummary.trim(),
      remarks: this.amendRemarks.trim(),
      reason: this.amendReason.trim(),
    }).pipe(finalize(() => (this.isAmending = false))).subscribe({
      next: () => {
        this.amendingActivityId = null;
        this.toast.success('Amendment sealed cleanly while preserving original record.');
        this.activityAdded.emit();
      },
      error: (err: any) => {
        this.toast.error(err?.error?.error || 'Could not record amendment.');
      }
    });
  }

  // --- Evidence Upload/Download on Existing Card ---
  attachCardEvidence(activityId: number, ev: Event) {
    const input = ev.target as HTMLInputElement;
    if (!input.files || !input.files.length) return;
    const file = input.files[0];
    this.uploadingEvidenceForId = activityId;
    this.productService.uploadActivityEvidence(activityId, file).pipe(finalize(() => (this.uploadingEvidenceForId = null))).subscribe({
      next: () => {
        this.toast.success('Evidence attached with SHA-256 fingerprint.');
        this.activityAdded.emit();
      },
      error: (err: any) => {
        this.toast.error(err?.error?.error || 'Failed to upload evidence file.');
      }
    });
  }

  downloadEvidence(activity: DealLedgerEvent, event: Event) {
    event.stopPropagation();
    this.ledgerService.downloadEvidence(activity.id).subscribe({
      next: (blob: Blob) => {
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = activity.evidence_file_name || `evidence-${activity.id}`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(url);
      },
      error: () => this.toast.error('Could not download evidence attachment.')
    });
  }

  // --- Audited Delete (Non-Immutable Only) ---
  confirmDelete(activityId: number | undefined, event: Event) {
    event.stopPropagation();
    if (!activityId) return;
    this.amendingActivityId = null;
    this.deletingActivityId = activityId;
  }

  cancelDelete(event: Event) {
    event.stopPropagation();
    this.deletingActivityId = null;
  }

  executeDelete(activityId: number | undefined, event: Event) {
    event.stopPropagation();
    if (!activityId) return;

    this.api.deleteDealActivity(activityId).subscribe({
      next: () => {
        this.deletingActivityId = null;
        this.toast.success('Communication removed (removal logged in compliance audit).');
        this.activityAdded.emit();
      },
      error: (err: any) => {
        this.deletingActivityId = null;
        this.toast.error(err?.error?.error || 'Could not delete activity.');
      }
    });
  }

  // --- Dual-Mode Audit Pack PDF Export ---
  exportAuditPack(mode: 'external' | 'internal') {
    if (!this.product?.id || this.exportingMode) return;
    this.showExportMenu = false;
    this.exportingMode = mode;

    this.ledgerService.exportAuditPack(this.product.id, mode).pipe(finalize(() => (this.exportingMode = null))).subscribe({
      next: (blob: Blob) => {
        const productName = (this.product?.product_name || 'Deal').replace(/\s+/g, '_');
        const today = new Date().toISOString().split('T')[0];
        const tag = mode === 'internal' ? 'InternalComplianceAudit' : 'DisputePack';
        const filename = `Revoxim_${tag}_${productName}_${today}.pdf`;
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = filename;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(url);
        this.toast.success(mode === 'internal' ? 'Internal Compliance Pack exported.' : 'External Dispute/Bank Pack exported (team notes redacted).');
      },
      error: (err: any) => {
        this.toast.error(err?.error?.error || 'Could not export Audit Pack PDF.');
      }
    });
  }
}
