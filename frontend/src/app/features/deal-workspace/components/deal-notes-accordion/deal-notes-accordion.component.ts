import { Component, Input, Output, EventEmitter } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';

@Component({
  selector: 'app-deal-notes-accordion',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './deal-notes-accordion.component.html',
  styleUrls: ['./deal-notes-accordion.component.css']
})
export class DealNotesAccordionComponent {
  @Input() isExpanded = false;
  @Input() dealNotes: string = '';
  @Input() dealNotesSavingStatus: 'idle' | 'saving' | 'saved' | 'error' = 'idle';

  @Output() toggleExpand = new EventEmitter<void>();
  @Output() notesChange = new EventEmitter<string>();

  onNotesChange(newVal: string) {
    this.notesChange.emit(newVal);
  }
}
