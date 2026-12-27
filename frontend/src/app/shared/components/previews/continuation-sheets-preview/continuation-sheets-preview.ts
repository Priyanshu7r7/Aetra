import { Component, Input } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-continuation-sheets-preview',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './continuation-sheets-preview.html',
  styleUrls: ['./continuation-sheets-preview.css']
})
export class ContinuationSheetsPreviewComponent {
  @Input() parsedData: any = null;
  @Input() parentDocLabel = 'Document';
  @Input() docNumber = '';
  @Input() isDraft = true;
  @Input() sellerName = '';
  @Input() stampUrl = '';
  @Input() signatureUrl = '';

  get pages(): any[] {
    return Array.isArray(this.parsedData?.continuation_pages) ? this.parsedData.continuation_pages : [];
  }

  get cols(): any {
    return this.parsedData?.traceability_cols || {
      title: 'IDENTIFICATION ANNEXURE SCHEDULE',
      primary_col: 'Identifier / Tag ID',
      secondary_col: 'Secondary ID',
      group_col: 'Group / Package',
      notes_col: 'Remarks',
      unit_label: 'Units'
    };
  }

  get totalItems(): number {
    if (this.parsedData?.traceability_total_items) {
      return Number(this.parsedData.traceability_total_items) || 0;
    }
    return this.pages.reduce((acc, p) => acc + (p?.rows?.length || 0), 0);
  }

  get annexPdfName(): string {
    return this.parsedData?.traceability_annex_pdf_name || '';
  }

  get annexPdfUrl(): string {
    const p = this.parsedData?.traceability_annex_pdf_path;
    if (!p || typeof p !== 'string') return '';
    return p.startsWith('http') ? p : `http://localhost:8080/${p.replace(/^\/+/, '')}`;
  }
}
