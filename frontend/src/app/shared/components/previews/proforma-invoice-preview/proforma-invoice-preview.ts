import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-proforma-invoice-preview',
  imports: [CommonModule],
  templateUrl: './proforma-invoice-preview.html',
  styleUrl: './proforma-invoice-preview.css',
})
export class ProformaInvoicePreview extends BaseDocumentPreviewComponent {

  getInsuranceText(): string {
    const incoterm = (this.parsedData?.incoterm || '').toUpperCase().trim();
    
    if (incoterm.startsWith('CIF')) {
      return 'Marine Insurance covered by Seller (110% CIF value, Institute Cargo Clauses C minimum)';
    }
    if (incoterm.startsWith('CIP')) {
      return 'Covered by Seller (110% CIP value, Institute Cargo Clauses A)';
    }
    if (incoterm.startsWith('DAP') || incoterm.startsWith('DPU') || incoterm.startsWith('DDP')) {
      return 'To be arranged by Seller';
    }
    if (incoterm.startsWith('EXW')) {
      return ''; // No insurance line for EXW
    }
    // FOB, FCA, CFR, CPT — buyer arranges
    return 'To be arranged by Buyer';
  }

  formatNumber(val: string): string {
    if (!val || val === '—') return val;
    // Strip any non-numeric chars except . and -
    const num = parseFloat(val.replace(/[^0-9.\-]/g, ''));
    if (isNaN(num)) return val;
    return num.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  }
}
