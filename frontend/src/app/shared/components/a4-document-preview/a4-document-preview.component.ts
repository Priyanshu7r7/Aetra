import { Component, Input, Output, EventEmitter, OnInit } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-a4-document-preview',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './a4-document-preview.component.html',
  styleUrls: ['./a4-document-preview.component.css']
})
export class A4DocumentPreviewComponent implements OnInit {
  @Input() doc: any;
  @Input() parsedData: any;
  @Output() close = new EventEmitter<void>();
  @Output() download = new EventEmitter<{id: number, doc_number: string}>();

  userMustFill: string[] = [];

  ngOnInit() {
    if (this.parsedData && this.parsedData.user_must_fill) {
      this.userMustFill = this.parsedData.user_must_fill;
    }
  }

  isDraft(): boolean {
    return this.doc && this.doc.status === 'draft';
  }

  isFieldWaiting(key: string): boolean {
    if (!this.parsedData) return true;
    const val = this.parsedData[key];
    
    // Check if empty or only whitespace
    if (val === undefined || val === null || (typeof val === 'string' && val.trim() === '')) {
      return true;
    }

    // Check if in user_must_fill list
    if (this.userMustFill.includes(key)) {
      // If it's a default placeholder like "TBA" or "To be confirmed", consider it waiting
      const strVal = String(val).toUpperCase();
      return strVal === 'TBA' || strVal === 'TO BE CONFIRMED' || strVal === '0' || strVal === '0.00';
    }

    return false;
  }

  getValue(key: string, fallback: string = '[Not provided]'): string {
    if (this.isFieldWaiting(key)) {
      return fallback;
    }
    return this.parsedData[key];
  }

  isExtraField(key: string): boolean {
    const extraFields = [
      'container_no', 'seal_no', 'bl_number', 'vessel_name', 
      'voyage_no', 'freight_terms', 'port_loading', 'port_discharge',
      'gross_weight_kg', 'net_weight_kg', 'number_of_packages'
    ];
    return extraFields.includes(key);
  }

  onPrint() {
    window.print();
  }

  onDownload() {
    if (this.doc) {
      this.download.emit({ id: this.doc.id, doc_number: this.doc.doc_number });
    }
  }

  onClose() {
    this.close.emit();
  }
}
