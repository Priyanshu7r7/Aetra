import { Component, ElementRef, EventEmitter, Input, OnChanges, Output, SimpleChanges, ViewChild } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';

const PLACEHOLDER_PATTERNS = [
  '—',
  'to be recorded',
  'id / license verified',
  'id verified on pickup',
  'plate no. at gate',
  'plate / chassis no.',
  'pending entry',
  'per carrier sailing schedule',
  '________________________',
  '_______________________'
];

@Component({
  selector: 'app-inline-doc-field',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <span *ngIf="!showInput"
      class="inline-field-display"
      [class.is-editable]="editable"
      [class.is-placeholder]="editable && isPlaceholderText()"
      [class.is-bold]="bold"
      [attr.title]="editable ? 'Click to fill / edit inline' : null"
      (click)="startEdit($event)">
      <span>{{ value || placeholder }}</span>
      <span *ngIf="editable" class="inline-edit-cue" aria-hidden="true">✎</span>
    </span>

    <ng-container *ngIf="showInput">
      <input *ngIf="!multiline"
        #inputEl
        type="text"
        class="inline-field-input"
        [class.is-bold]="bold"
        [(ngModel)]="draftValue"
        [placeholder]="placeholder"
        (click)="$event.stopPropagation()"
        (keydown.enter)="saveAndClose()"
        (keydown.escape)="cancelEdit()"
        (blur)="saveAndClose()" />

      <textarea *ngIf="multiline"
        #textareaEl
        rows="3"
        class="inline-field-textarea"
        [(ngModel)]="draftValue"
        [placeholder]="placeholder"
        (click)="$event.stopPropagation()"
        (keydown.control.enter)="saveAndClose()"
        (keydown.escape)="cancelEdit()"
        (blur)="saveAndClose()">
      </textarea>
    </ng-container>
  `,
  styles: [`
    :host {
      display: inline-block;
      max-width: 100%;
    }
    .inline-field-display {
      display: inline-flex;
      align-items: center;
      gap: 3px;
      border-radius: 3px;
      transition: background 0.15s ease, border-color 0.15s ease;
    }
    .inline-field-display.is-bold {
      font-weight: 700;
    }
    .inline-field-display.is-editable {
      cursor: text;
      border-bottom: 1px dashed #94a3b8;
      padding: 0 3px;
      margin: 0 -2px;
    }
    .inline-field-display.is-editable:hover {
      background: #eff6ff;
      border-bottom-color: #2563eb;
    }
    .inline-field-display.is-placeholder {
      background: #fffbeb;
      border: 1px dashed #d97706;
      color: #b45309;
      padding: 1px 5px;
      margin: 0;
      font-weight: 600;
    }
    .inline-field-display.is-placeholder:hover {
      background: #fef3c7;
      border-color: #b45309;
    }
    .inline-edit-cue {
      font-size: 0.72em;
      opacity: 0.45;
      color: #2563eb;
      user-select: none;
    }
    .inline-field-display.is-editable:hover .inline-edit-cue,
    .inline-field-display.is-placeholder .inline-edit-cue {
      opacity: 0.95;
    }
    .inline-field-input,
    .inline-field-textarea {
      font-family: inherit;
      font-size: inherit;
      line-height: 1.3;
      color: #0f172a;
      background: #ffffff;
      border: 1.5px solid #2563eb;
      border-radius: 3px;
      padding: 2px 5px;
      outline: none;
      box-shadow: 0 0 0 2px rgba(37, 99, 235, 0.14);
      min-width: 110px;
      width: 100%;
      box-sizing: border-box;
    }
    .inline-field-input.is-bold {
      font-weight: 700;
    }
    .inline-field-textarea {
      min-width: 240px;
      resize: vertical;
    }
    @media print {
      .inline-field-display.is-editable,
      .inline-field-display.is-placeholder {
        background: transparent !important;
        border: none !important;
        color: inherit !important;
        padding: 0 !important;
        margin: 0 !important;
      }
      .inline-edit-cue {
        display: none !important;
      }
    }
  `]
})
export class InlineDocFieldComponent implements OnChanges {
  @Input() value: string = '—';
  @Input() rawValue: any;
  @Input() placeholder: string = 'Click to fill';
  @Input() editable: boolean = false;
  @Input() editAll: boolean = false;
  @Input() multiline: boolean = false;
  @Input() bold: boolean = false;
  @Output() commit = new EventEmitter<string>();

  @ViewChild('inputEl') inputEl?: ElementRef<HTMLInputElement>;
  @ViewChild('textareaEl') textareaEl?: ElementRef<HTMLTextAreaElement>;

  isEditing = false;
  draftValue = '';
  private baselineValue = '';

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['editAll'] || changes['value'] || changes['rawValue']) {
      if (this.editAll && this.editable) {
        this.syncDraftFromValue();
      }
    }
  }

  get showInput(): boolean {
    return this.editable && (this.isEditing || this.editAll);
  }

  isPlaceholderText(): boolean {
    const v = String(this.value || '').trim().toLowerCase();
    if (!v) return true;
    return PLACEHOLDER_PATTERNS.some((pat) => v === pat || v.includes(pat));
  }

  private syncDraftFromValue(): void {
    const src = this.rawValue !== undefined && this.rawValue !== null ? String(this.rawValue).trim() : String(this.value || '').trim();
    const lower = src.toLowerCase();
    const isDefaultPlaceholder = !src || PLACEHOLDER_PATTERNS.some((pat) => lower === pat || lower.includes(pat));
    this.draftValue = isDefaultPlaceholder ? '' : src;
    this.baselineValue = this.draftValue;
  }

  startEdit(event: MouseEvent): void {
    if (!this.editable) return;
    event.stopPropagation();
    this.syncDraftFromValue();
    this.isEditing = true;
    setTimeout(() => {
      const target = this.multiline ? this.textareaEl?.nativeElement : this.inputEl?.nativeElement;
      if (target) {
        target.focus();
        target.select();
      }
    }, 0);
  }

  saveAndClose(): void {
    const trimmed = (this.draftValue || '').trim();
    this.isEditing = false;
    if (trimmed !== this.baselineValue) {
      this.baselineValue = trimmed;
      this.commit.emit(trimmed);
    }
  }

  cancelEdit(): void {
    this.draftValue = this.baselineValue;
    this.isEditing = false;
  }
}
