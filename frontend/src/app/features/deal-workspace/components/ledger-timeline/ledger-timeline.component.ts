import { Component, EventEmitter, Input, Output } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { DealLedgerStore, LedgerFilterKey, parseEventDiffs } from '../../state/deal-ledger.store';
import { DealLedgerEvent, FieldDiff } from '../../../../core/models/deal-ledger.interface';
import { DealLedgerService } from '../../../../core/services/deal-ledger.service';
import { ToastService } from '../../../../core/services/toast.service';

@Component({
  selector: 'app-ledger-timeline',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './ledger-timeline.component.html',
  styleUrls: ['./ledger-timeline.component.css'],
})
export class LedgerTimelineComponent {
  @Input() productId!: number;
  @Output() loadMore = new EventEmitter<void>();
  @Output() ledgerMutated = new EventEmitter<void>();

  expandedIds = new Set<number>();
  amendingId: number | null = null;
  amendSummary = '';
  amendRemarks = '';
  amendBuyerResponse = '';

  retractingId: number | null = null;
  retractReason = '';
  busyActionId: number | null = null;

  readonly filterTabs: { key: LedgerFilterKey; label: string }[] = [
    { key: 'ALL', label: 'All' },
    { key: 'COMMS', label: 'Calls & Messages' },
    { key: 'SYSTEM', label: 'Auto Updates' },
    { key: 'BANK', label: 'Bank & LC' },
  ];

  constructor(
    public store: DealLedgerStore,
    private ledgerSvc: DealLedgerService,
    private toast: ToastService
  ) {}

  isImmutable(ev: DealLedgerEvent): boolean {
    return (
      ev.event_class === 'COMPLIANCE_AUDIT' ||
      ev.event_class === 'SYSTEM_DIFF' ||
      ev.event_class === 'MILESTONE' ||
      ev.event_class === 'RETRACTION'
    );
  }

  channelBadgeLabel(ev: DealLedgerEvent): string {
    if (this.isImmutable(ev)) {
      if (ev.event_class === 'MILESTONE') return '🏁 Stage Milestone';
      if (ev.event_class === 'COMPLIANCE_AUDIT') return '🛡️ Compliance Check';
      if (ev.event_class === 'RETRACTION') return '↩ Removed Entry';
      return '⚙️ Auto Update';
    }
    const p = (ev.platform || '').toLowerCase();
    if (p.includes('whatsapp')) return '💬 WhatsApp';
    if (p.includes('phone') || p === 'call') return '📞 Phone Call';
    if (p.includes('email')) return '📧 Email';
    if (p.includes('video')) return '🎥 Meeting';
    if (p.includes('bank')) return '🏦 Bank / LC';
    return ev.platform || '💬 Update';
  }

  friendlyActor(ev: DealLedgerEvent): string {
    if (!ev.actor_name || ev.actor_name === 'System Engine') return 'Revoxim';
    return ev.actor_name;
  }

  getDiffs(ev: DealLedgerEvent): FieldDiff[] {
    return parseEventDiffs(ev.diff_json);
  }

  parentSeqLabel(ev: DealLedgerEvent): string {
    if (!ev.amended_from_id) return '';
    const parent = this.store.eventByIdMap().get(ev.amended_from_id);
    return parent ? `#${parent.seq_no}` : `#${ev.amended_from_id}`;
  }

  toggleExpand(id: number): void {
    if (this.expandedIds.has(id)) {
      this.expandedIds.delete(id);
    } else {
      this.expandedIds.add(id);
    }
  }

  startAmend(ev: DealLedgerEvent, e: Event): void {
    e.stopPropagation();
    this.retractingId = null;
    this.amendingId = ev.id;
    this.amendSummary = ev.summary || '';
    this.amendRemarks = ev.remarks || '';
    this.amendBuyerResponse = ev.buyer_response || '';
  }

  submitAmend(ev: DealLedgerEvent, e: Event): void {
    e.stopPropagation();
    if (!this.amendSummary.trim() || this.busyActionId === ev.id) return;
    this.busyActionId = ev.id;
    this.ledgerSvc
      .amendActivity(ev.id, {
        summary: this.amendSummary.trim(),
        remarks: this.amendRemarks.trim(),
        buyer_response: this.amendBuyerResponse.trim(),
      })
      .subscribe({
        next: () => {
          this.amendingId = null;
          this.busyActionId = null;
          this.toast.success('Correction saved');
          this.ledgerMutated.emit();
        },
        error: (err) => {
          this.busyActionId = null;
          this.toast.error(err?.error?.error || 'Could not save correction');
        },
      });
  }

  startRetract(ev: DealLedgerEvent, e: Event): void {
    e.stopPropagation();
    this.amendingId = null;
    this.retractingId = ev.id;
    this.retractReason = '';
  }

  confirmRetract(ev: DealLedgerEvent, e: Event): void {
    e.stopPropagation();
    if (this.busyActionId === ev.id) return;
    this.busyActionId = ev.id;
    this.ledgerSvc
      .retractActivity(ev.id, this.retractReason.trim() || 'Removed by team member')
      .subscribe({
        next: () => {
          this.retractingId = null;
          this.busyActionId = null;
          this.toast.success('Entry marked as removed');
          this.ledgerMutated.emit();
        },
        error: (err) => {
          this.busyActionId = null;
          this.toast.error(err?.error?.error || 'Could not remove entry');
        },
      });
  }

  downloadEvidence(ev: DealLedgerEvent, e: Event): void {
    e.stopPropagation();
    this.ledgerSvc.downloadEvidence(ev.id).subscribe({
      next: (blob) => {
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = ev.evidence_file_name || `attachment_${ev.seq_no}`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(url);
      },
      error: () => this.toast.error('Failed to download attachment'),
    });
  }
}
