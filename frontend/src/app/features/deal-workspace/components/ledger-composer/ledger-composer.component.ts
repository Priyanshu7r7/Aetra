import { Component, EventEmitter, Input, Output } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { finalize } from 'rxjs/operators';
import { DealLedgerService } from '../../../../core/services/deal-ledger.service';
import { ToastService } from '../../../../core/services/toast.service';
import { DealLedgerEvent } from '../../../../core/models/deal-ledger.interface';
import {
  ReminderPresetKey,
  computePresetLocalDateTime,
  localDateTimeToUtcIso,
} from '../../../../core/utils/commitment-urgency.util';

interface ChannelTab {
  label: string;
  platform: string;
  placeholder: string;
}

@Component({
  selector: 'app-ledger-composer',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './ledger-composer.component.html',
  styleUrls: ['./ledger-composer.component.css'],
})
export class LedgerComposerComponent {
  @Input() productId!: number;
  @Input() pipelineStage = 1;
  @Output() eventCreated = new EventEmitter<DealLedgerEvent>();

  readonly channels: ChannelTab[] = [
    { label: '📞 Call', platform: 'Phone Call', placeholder: 'What did you discuss on the call?' },
    { label: '💬 WhatsApp', platform: 'WhatsApp', placeholder: 'What did you message or agree on WhatsApp?' },
    { label: '📧 Email', platform: 'Email', placeholder: 'Summarize the email sent or received...' },
    { label: '🏦 Bank / LC', platform: 'Bank / LC', placeholder: 'Record advising bank, LC, or SWIFT update...' },
    { label: '🎥 Meeting', platform: 'Video Call (Zoom / Teams / Meet)', placeholder: 'Key takeaways from the video meeting...' },
  ];

  selectedChannel = this.channels[0];
  platform = 'Phone Call';
  direction: 'OUTBOUND' | 'INBOUND' = 'OUTBOUND';
  outcome = 'INFO';
  counterpartyContact = '';
  summary = '';
  remarks = '';
  buyerResponse = '';
  nextAction = '';
  followUpDate = '';
  occurredAt = this.nowLocal();
  evidenceFile: File | null = null;

  showReminder = false;
  showMoreDetails = false;
  isSubmitting = false;
  errorMessage = '';

  constructor(
    private ledgerSvc: DealLedgerService,
    private toast: ToastService
  ) {}

  nowLocal(): string {
    const offset = new Date().getTimezoneOffset() * 60000;
    return new Date(Date.now() - offset).toISOString().slice(0, 16);
  }

  selectChannel(ch: ChannelTab): void {
    this.selectedChannel = ch;
    this.platform = ch.platform;
  }

  quickStart(preset: string, customSummary?: string): void {
    const found = this.channels.find(
      (c) => c.platform.toLowerCase().includes(preset.toLowerCase()) || c.label.toLowerCase().includes(preset.toLowerCase())
    );
    if (found) {
      this.selectChannel(found);
    } else {
      this.platform = preset;
    }
    if (customSummary !== undefined) {
      this.summary = customSummary;
    }
    setTimeout(() => {
      const el = document.getElementById('simpleUpdateInput') as HTMLTextAreaElement | null;
      if (el) {
        el.focus();
        el.setSelectionRange(el.value.length, el.value.length);
      }
    }, 30);
  }

  setDueDays(days: number): void {
    const d = new Date(Date.now() + days * 86400000);
    this.followUpDate = d.toISOString().slice(0, 16);
  }

  applyDuePreset(preset: ReminderPresetKey): void {
    this.followUpDate = computePresetLocalDateTime(preset);
  }

  toggleReminderDrawer(): void {
    this.showReminder = !this.showReminder;
    if (this.showReminder && !this.followUpDate) {
      this.followUpDate = computePresetLocalDateTime('tomorrow10am');
    }
  }

  onEvidenceSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0] || null;
    if (!file) {
      this.evidenceFile = null;
      return;
    }
    if (file.size > 5 * 1024 * 1024) {
      this.errorMessage = 'File is too large (max 5 MB).';
      input.value = '';
      this.evidenceFile = null;
      return;
    }
    this.errorMessage = '';
    this.evidenceFile = file;
  }

  submit(): void {
    if (this.isSubmitting) return;
    this.errorMessage = '';

    const cleanSummary = this.summary.trim();
    if (cleanSummary.length < 3) {
      this.errorMessage = 'Write a quick note about what happened first.';
      return;
    }

    this.isSubmitting = true;
    this.ledgerSvc
      .addCommsActivity(this.productId, {
        platform: this.platform,
        activity_type: 'Interaction',
        direction: this.direction,
        outcome: this.outcome,
        counterparty_contact: this.counterpartyContact.trim(),
        summary: cleanSummary,
        remarks: this.remarks.trim(),
        buyer_response: this.buyerResponse.trim(),
        next_action: this.nextAction.trim(),
        follow_up_date: this.followUpDate ? localDateTimeToUtcIso(this.followUpDate) : null,
        stage_id: this.pipelineStage || 1,
        occurred_at: new Date(this.occurredAt).toISOString(),
        evidence: this.evidenceFile,
      })
      .pipe(finalize(() => (this.isSubmitting = false)))
      .subscribe({
        next: (created) => {
          this.summary = '';
          this.remarks = '';
          this.buyerResponse = '';
          this.counterpartyContact = '';
          this.nextAction = '';
          this.followUpDate = '';
          this.evidenceFile = null;
          this.occurredAt = this.nowLocal();
          this.showReminder = false;
          this.showMoreDetails = false;
          this.toast.success('Update saved');
          this.eventCreated.emit(created);
        },
        error: (err) => {
          const msg = err?.error?.error || 'Could not save update.';
          this.errorMessage = msg;
          this.toast.error(msg);
        },
      });
  }
}
