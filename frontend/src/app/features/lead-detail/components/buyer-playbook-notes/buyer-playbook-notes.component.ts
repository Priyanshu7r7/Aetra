import { ChangeDetectionStrategy, Component, EventEmitter, Input, Output } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import {
  LEAD_NOTE_CATEGORY_META,
  LeadNoteCategory,
  LeadNoteEntry,
} from '../../../../core/models/lead-note.interface';

@Component({
  selector: 'app-buyer-playbook-notes',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './buyer-playbook-notes.component.html',
  styleUrls: ['./buyer-playbook-notes.component.css'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BuyerPlaybookNotesComponent {
  @Input() buyerName = '';
  @Input() notes: LeadNoteEntry[] = [];
  @Input() isLoading = false;
  @Input() isSaving = false;

  @Output() createNote = new EventEmitter<{ category: LeadNoteCategory; body: string; is_pinned: boolean }>();
  @Output() updateNote = new EventEmitter<{ note: LeadNoteEntry; category?: LeadNoteCategory; body?: string; is_pinned?: boolean }>();
  @Output() deleteNote = new EventEmitter<LeadNoteEntry>();

  readonly categories: Array<{ key: LeadNoteCategory; label: string }> = [
    { key: 'PAYMENT_RISK', label: 'Payment Risk' },
    { key: 'PREFERENCE', label: 'Preference' },
    { key: 'INSPECTION', label: 'Inspection' },
    { key: 'GENERAL', label: 'General' },
  ];

  showComposer = false;
  draftCategory: LeadNoteCategory = 'PAYMENT_RISK';
  draftBody = '';
  draftPinned = true;

  editingId: number | null = null;
  editCategory: LeadNoteCategory = 'GENERAL';
  editBody = '';
  editPinned = false;

  get pinnedCount(): number {
    return (this.notes || []).filter((n) => n.is_pinned).length;
  }

  openComposer(defaultCategory: LeadNoteCategory = 'PAYMENT_RISK'): void {
    this.draftCategory = defaultCategory;
    this.draftPinned = defaultCategory === 'PAYMENT_RISK' || defaultCategory === 'INSPECTION';
    this.showComposer = true;
  }

  onSelectCategory(cat: LeadNoteCategory): void {
    this.draftCategory = cat;
    this.draftPinned = cat === 'PAYMENT_RISK' || cat === 'INSPECTION';
  }

  submitNote(): void {
    const body = (this.draftBody || '').trim();
    if (!body || this.isSaving) return;
    this.createNote.emit({
      category: this.draftCategory,
      body,
      is_pinned: this.draftPinned,
    });
    this.draftBody = '';
    this.showComposer = false;
  }

  startEdit(note: LeadNoteEntry): void {
    this.editingId = note.id;
    this.editCategory = note.category;
    this.editBody = note.body;
    this.editPinned = note.is_pinned;
  }

  cancelEdit(): void {
    this.editingId = null;
  }

  saveEdit(note: LeadNoteEntry): void {
    const body = (this.editBody || '').trim();
    if (!body || this.isSaving) return;
    this.updateNote.emit({
      note,
      category: this.editCategory,
      body,
      is_pinned: this.editPinned,
    });
    this.editingId = null;
  }

  togglePin(note: LeadNoteEntry): void {
    if (this.isSaving) return;
    this.updateNote.emit({
      note,
      is_pinned: !note.is_pinned,
    });
  }

  categoryLabel(cat: string): string {
    return LEAD_NOTE_CATEGORY_META[(cat as LeadNoteCategory) || 'GENERAL']?.label || 'General';
  }

  categoryTone(cat: string): 'bad' | 'info' | 'warn' | 'muted' {
    return LEAD_NOTE_CATEGORY_META[(cat as LeadNoteCategory) || 'GENERAL']?.tone || 'muted';
  }

  formatRole(role: string): string {
    if (!role || role === 'legacy_import') return '';
    return role.replace(/_/g, ' ').replace(/\b\w/g, (m) => m.toUpperCase());
  }
}
