import { Component, Input, Output, EventEmitter } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { finalize } from 'rxjs/operators';
import { DealLedgerService } from '../../../../core/services/deal-ledger.service';
import { ToastService } from '../../../../core/services/toast.service';
import { DealCommitment, DealNoteEntry, NoteCategory } from '../../../../core/models/deal-ledger.interface';

@Component({
  selector: 'app-deal-notes-accordion',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './deal-notes-accordion.component.html',
  styleUrls: ['./deal-notes-accordion.component.css']
})
export class DealNotesAccordionComponent {
  @Input() productId = 0;
  @Input() isExpanded = true;
  @Input() notes: DealNoteEntry[] = [];
  @Input() commitments: DealCommitment[] = [];
  @Input() legacyDealNotes = '';

  @Output() toggleExpand = new EventEmitter<void>();
  @Output() ledgerChanged = new EventEmitter<void>();

  // Commitments state
  showAddCommitment = false;
  newCommitmentTitle = '';
  newCommitmentDue = this.getDefaultDueDate();
  isSavingCommitment = false;
  showCompletedCommitments = false;

  // Team Notes composer state
  newNoteCategory: NoteCategory = 'GENERAL';
  newNoteBody = '';
  newNotePinned = false;
  isSavingNote = false;

  // Edit note state
  editingNoteId: number | null = null;
  editBody = '';
  editCategory: string = 'GENERAL';
  editPinned = false;
  editVersion = 1;
  versionConflictNoteId: number | null = null;

  constructor(private ledgerService: DealLedgerService, private toast: ToastService) { }

  getDefaultDueDate(): string {
    const d = new Date(Date.now() + 2 * 24 * 60 * 60 * 1000);
    return d.toISOString().slice(0, 10);
  }

  get openCommitments(): DealCommitment[] {
    return (this.commitments || []).filter(c => c.status === 'OPEN');
  }

  get closedCommitments(): DealCommitment[] {
    return (this.commitments || []).filter(c => c.status !== 'OPEN');
  }

  isOverdue(c: DealCommitment): boolean {
    if (c.status !== 'OPEN' || !c.due_at) return false;
    return new Date(c.due_at).getTime() < Date.now();
  }

  addCommitment(): void {
    if (!this.productId || !this.newCommitmentTitle.trim() || !this.newCommitmentDue) return;
    this.isSavingCommitment = true;
    this.ledgerService.createCommitment(this.productId, {
      title: this.newCommitmentTitle.trim(),
      due_at: new Date(this.newCommitmentDue + 'T17:00:00Z').toISOString()
    }).pipe(finalize(() => (this.isSavingCommitment = false))).subscribe({
      next: () => {
        this.newCommitmentTitle = '';
        this.newCommitmentDue = this.getDefaultDueDate();
        this.showAddCommitment = false;
        this.toast.success('Follow-up commitment scheduled.');
        this.ledgerChanged.emit();
      },
      error: (err: any) => this.toast.error(err?.error?.error || 'Could not create commitment.')
    });
  }

  toggleCommitmentStatus(c: DealCommitment): void {
    const nextStatus = c.status === 'OPEN' ? 'DONE' : 'OPEN';
    this.ledgerService.updateCommitmentStatus(c.id, nextStatus).subscribe({
      next: () => {
        this.toast.success(nextStatus === 'DONE' ? 'Commitment completed.' : 'Commitment reopened.');
        this.ledgerChanged.emit();
      },
      error: (err: any) => this.toast.error(err?.error?.error || 'Could not update commitment.')
    });
  }

  createNote(): void {
    if (!this.productId || !this.newNoteBody.trim()) return;
    this.isSavingNote = true;
    this.ledgerService.createNote(this.productId, {
      category: this.newNoteCategory,
      body: this.newNoteBody.trim(),
      is_pinned: this.newNotePinned,
      visibility: 'TEAM_INTERNAL'
    }).pipe(finalize(() => (this.isSavingNote = false))).subscribe({
      next: () => {
        this.newNoteBody = '';
        this.newNotePinned = false;
        this.toast.success('Internal team note saved.');
        this.ledgerChanged.emit();
      },
      error: (err: any) => this.toast.error(err?.error?.error || 'Could not save note.')
    });
  }

  startEditNote(n: DealNoteEntry): void {
    this.versionConflictNoteId = null;
    this.editingNoteId = n.id;
    this.editBody = n.body;
    this.editCategory = n.category;
    this.editPinned = n.is_pinned;
    this.editVersion = n.version;
  }

  cancelEditNote(): void {
    this.editingNoteId = null;
    this.versionConflictNoteId = null;
  }

  saveEditNote(n: DealNoteEntry): void {
    if (!this.editBody.trim()) return;
    this.ledgerService.updateNote(n.id, {
      body: this.editBody.trim(),
      category: (this.editCategory as NoteCategory) || n.category,
      is_pinned: this.editPinned,
      version: this.editVersion
    }).subscribe({
      next: () => {
        this.editingNoteId = null;
        this.versionConflictNoteId = null;
        this.toast.success('Team note updated.');
        this.ledgerChanged.emit();
      },
      error: (err: any) => {
        if (err?.status === 409) {
          this.versionConflictNoteId = n.id;
          this.toast.error('Teammate updated this note simultaneously — refresh loaded.');
          this.ledgerChanged.emit();
          return;
        }
        this.toast.error(err?.error?.error || 'Could not update note.');
      }
    });
  }

  togglePinNote(n: DealNoteEntry): void {
    this.ledgerService.updateNote(n.id, {
      category: n.category,
      body: n.body,
      is_pinned: !n.is_pinned,
      version: n.version
    }).subscribe({
      next: () => this.ledgerChanged.emit(),
      error: (err: any) => {
        if (err?.status === 409) {
          this.toast.warning('Note was updated elsewhere — refreshing.');
          this.ledgerChanged.emit();
        }
      }
    });
  }

  deleteNote(n: DealNoteEntry): void {
    this.ledgerService.deleteNote(n.id).subscribe({
      next: () => {
        this.toast.success('Internal note deleted.');
        this.ledgerChanged.emit();
      },
      error: (err: any) => this.toast.error(err?.error?.error || 'Could not delete note.')
    });
  }

  formatCategoryLabel(cat: string): string {
    switch (cat) {
      case 'BANKING_LC': return 'Banking / LC';
      case 'CUSTOMS_COMPLIANCE': return 'Compliance';
      case 'COMMERCIAL': return 'Commercial';
      case 'LOGISTICS': return 'Logistics';
      case 'RISK': return 'Risk';
      default: return 'General';
    }
  }
}
