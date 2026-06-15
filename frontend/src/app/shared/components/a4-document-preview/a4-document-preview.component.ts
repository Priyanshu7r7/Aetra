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

  getValue(key: string, fallback: string = '—'): string {
    if (!this.parsedData) return fallback;
    const val = this.parsedData[key];
    if (val === undefined || val === null || (typeof val === 'string' && val.trim() === '')) {
      return fallback;
    }
    return val;
  }

  isExtraField(key: string): boolean {
    const extraFields = [
      'container_no', 'seal_no', 'bl_number', 'vessel_name', 
      'voyage_no', 'freight_terms', 'port_loading', 'port_discharge',
      'gross_weight', 'net_weight', 'total_packages'
    ];
    return extraFields.includes(key);
  }

  onPrint() {
    window.print();
  }

  async onDownload() {
    if (!this.doc) return;
    const filename = `${this.doc.doc_number || this.doc.doc_type}.pdf`;

    // Multi-page documents (SPA, Quotation, Proforma) use their own wrapper
    const multiPageTypes = ['SalesContract', 'SPA', 'Quotation', 'ProformaInvoice'];
    const elementId = multiPageTypes.includes(this.doc?.doc_type)
      ? 'printable-multi-page'
      : 'printable-a4';

    const element = document.getElementById(elementId) as HTMLElement;
    if (!element) return;

    await this.htmlToPdf(element, filename);
  }

  /** Shared HTML-to-PDF utility — usable by external callers (e.g. document generator card). */
  async htmlToPdf(element: HTMLElement, filename: string): Promise<void> {
    const html2pdf = (await import('html2pdf.js')).default || (await import('html2pdf.js'));
    const opt = {
      margin:      [8, 8, 8, 8] as [number, number, number, number],
      filename,
      image:       { type: 'jpeg' as const, quality: 0.98 },
      html2canvas: { scale: 2, useCORS: true, letterRendering: true },
      jsPDF:       { unit: 'mm' as const, format: 'a4' as const, orientation: 'portrait' as const },
      pagebreak:   { mode: ['css', 'legacy'] }
    };
    await html2pdf().set(opt).from(element).save();
  }

  onClose() {
    this.close.emit();
  }
}
