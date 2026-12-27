import { Component, EventEmitter, Input, Output } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { DealLedgerStore } from '../../state/deal-ledger.store';
import { DealLedgerService } from '../../../../core/services/deal-ledger.service';
import { GlobalRemindersService } from '../../../../core/services/global-reminders.service';
import { ToastService } from '../../../../core/services/toast.service';
import { DealCommitment, DealNoteEntry, NoteCategory } from '../../../../core/models/deal-ledger.interface';
import {
  ReminderPresetKey,
  computeCommitmentUrgency,
  computePresetLocalDateTime,
  localDateTimeToUtcIso,
} from '../../../../core/utils/commitment-urgency.util';

const CATEGORY_LABELS: Record<NoteCategory, string> = {
  GENERAL: 'General',
  COMMERCIAL: 'Pricing',
  BANKING_LC: 'Bank & LC',
  CUSTOMS_COMPLIANCE: 'Customs',
  LOGISTICS: 'Shipping',
  RISK: 'Risk',
};

@Component({
  selector: 'app-team-notes-panel',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './team-notes-panel.component.html',
  styleUrls: ['./team-notes-panel.component.css'],
})
export class TeamNotesPanelComponent {
  @Input() productId!: number;
  @Output() updated = new EventEmitter<void>();

  newCategory: NoteCategory = 'GENERAL';
  newBody = '';
  savingNote = false;

  editingNoteId: number | null = null;
  editBody = '';
  editCategory: NoteCategory = 'GENERAL';
  editPinned = false;
  editVersion = 1;
  conflictWarning = '';

  showNewReminder = false;
  reminderTitle = '';
  reminderDueDate = '';

  readonly categories: { value: NoteCategory; label: string }[] = [
    { value: 'GENERAL', label: 'General' },
    { value: 'COMMERCIAL', label: 'Pricing' },
    { value: 'BANKING_LC', label: 'Bank & LC' },
    { value: 'CUSTOMS_COMPLIANCE', label: 'Customs' },
    { value: 'LOGISTICS', label: 'Shipping' },
    { value: 'RISK', label: 'Risk' },
  ];

  constructor(
    public store: DealLedgerStore,
    public reminders: GlobalRemindersService,
    private ledgerSvc: DealLedgerService,
    private toast: ToastService
  ) {}

  categoryLabel(cat: NoteCategory): string {
    return CATEGORY_LABELS[cat] || 'General';
  }

  urgency(c: DealCommitment) {
    return computeCommitmentUrgency(c.due_at, c.status, this.reminders.nowMs());
  }

  isOverdue(c: DealCommitment): boolean {
    return this.urgency(c).tier === 'OVERDUE';
  }

  toggleNewReminderForm(): void {
    this.showNewReminder = !this.showNewReminder;
    if (this.showNewReminder && !this.reminderDueDate) {
      this.reminderDueDate = computePresetLocalDateTime('tomorrow10am');
    }
  }

  applyPreset(preset: ReminderPresetKey): void {
    this.reminderDueDate = computePresetLocalDateTime(preset);
  }

  addReminder(): void {
    if (!this.reminderTitle.trim()) return;
    const due = localDateTimeToUtcIso(this.reminderDueDate, 2);
    this.ledgerSvc
      .createCommitment(this.productId, { title: this.reminderTitle.trim(), due_at: due })
      .subscribe({
        next: () => {
          this.reminderTitle = '';
          this.reminderDueDate = '';
          this.showNewReminder = false;
          this.toast.success('Reminder added');
          this.reminders.refresh();
          this.updated.emit();
        },
        error: (err) => this.toast.error(err?.error?.error || 'Could not add reminder'),
      });
  }

  snoozeReminder(c: DealCommitment, minutes: number = 60): void {
    this.ledgerSvc.snoozeCommitment(c.id, { snooze_minutes: minutes }).subscribe({
      next: () => {
        this.toast.success(`Snoozed by ${minutes >= 60 ? `${minutes / 60}h` : `${minutes}m`}`);
        this.reminders.refresh();
        this.updated.emit();
      },
      error: () => this.toast.error('Failed to snooze reminder'),
    });
  }

  toggleReminderDone(c: DealCommitment): void {
    const nextStatus = c.status === 'DONE' ? 'OPEN' : 'DONE';
    this.ledgerSvc.updateCommitmentStatus(c.id, nextStatus).subscribe({
      next: () => {
        this.toast.success(nextStatus === 'DONE' ? 'Done!' : 'Reopened');
        this.reminders.refresh();
        this.updated.emit();
      },
      error: () => this.toast.error('Failed to update reminder'),
    });
  }

  addNote(): void {
    const body = this.newBody.trim();
    if (!body || this.savingNote) return;
    this.savingNote = true;
    this.ledgerSvc
      .createNote(this.productId, {
        category: this.newCategory,
        body,
        is_pinned: false,
        visibility: 'TEAM_INTERNAL',
      })
      .subscribe({
        next: () => {
          this.newBody = '';
          this.newCategory = 'GENERAL';
          this.savingNote = false;
          this.toast.success('Private note saved');
          this.updated.emit();
        },
        error: (err) => {
          this.savingNote = false;
          this.toast.error(err?.error?.error || 'Could not save note');
        },
      });
  }

  startEdit(note: DealNoteEntry): void {
    this.conflictWarning = '';
    this.editingNoteId = note.id;
    this.editBody = note.body;
    this.editCategory = note.category;
    this.editPinned = note.is_pinned;
    this.editVersion = note.version;
  }

  saveEdit(note: DealNoteEntry): void {
    if (!this.editBody.trim()) return;
    this.conflictWarning = '';
    this.ledgerSvc
      .updateNote(note.id, {
        category: this.editCategory,
        body: this.editBody.trim(),
        is_pinned: this.editPinned,
        version: this.editVersion,
        visibility: 'TEAM_INTERNAL',
      })
      .subscribe({
        next: () => {
          this.editingNoteId = null;
          this.toast.success('Note updated');
          this.updated.emit();
        },
        error: (err) => {
          if (err?.status === 409) {
            this.conflictWarning = 'A teammate edited this note just now. Click Refresh to avoid losing their changes.';
          } else {
            this.toast.error(err?.error?.error || 'Could not update note');
          }
        },
      });
  }

  togglePin(note: DealNoteEntry): void {
    this.ledgerSvc
      .updateNote(note.id, {
        category: note.category,
        body: note.body,
        is_pinned: !note.is_pinned,
        version: note.version,
        visibility: note.visibility,
      })
      .subscribe({
        next: () => this.updated.emit(),
        error: (err) => this.toast.error(err?.error?.error || 'Could not update pin'),
      });
  }

  deleteNote(note: DealNoteEntry): void {
    this.ledgerSvc.deleteNote(note.id).subscribe({
      next: () => {
        this.toast.success('Note deleted');
        this.updated.emit();
      },
      error: () => this.toast.error('Could not delete note'),
    });
  }
}
