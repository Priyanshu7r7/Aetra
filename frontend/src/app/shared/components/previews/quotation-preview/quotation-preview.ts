import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-quotation-preview',
  imports: [CommonModule],
  templateUrl: './quotation-preview.html',
  styleUrl: './quotation-preview.css',
})
export class QuotationPreview extends BaseDocumentPreviewComponent {
  formatNumber(val: string): string {
    if (val === '—' || !val) return val;
    const num = Number(val.replace(/,/g, ''));
    if (isNaN(num)) return val;
    return num.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  }

  formatQty(val: string): string {
    if (val === '—' || !val) return val;
    const num = Number(val.replace(/,/g, ''));
    if (isNaN(num)) return val;
    return num.toLocaleString('en-US');
  }

  getSpecialConditions(): string[] {
    const raw = this.getValue('special_conditions', '');
    const incoterm = this.getValue('incoterm');
    const pol = this.getValue('port_of_loading');

    const defaultConditions = [
      `Price basis: ${incoterm !== '—' ? incoterm : ''} ${pol !== '—' ? pol : ''}`.trim() || 'Price is basis agreed delivery term.',
      'Payment terms strictly as stated in Commercial Terms.',
      "Quantity tolerance of ±5% at Seller's option as per international trade custom.",
      'Quotation subject to final written confirmation upon receipt of formal Purchase Order.'
    ];

    if (!raw || raw === '—') {
      return defaultConditions;
    }

    // If string has newlines, split by line
    const lines = raw.split(/\r?\n/).map(s => s.trim()).filter(s => s.length > 0);
    if (lines.length > 1) {
      return lines;
    }

    // If it's a merged numbered string like "1. ... 2. ... 3. ...", split on numbered markers
    const parts = raw.split(/(?:\s*(?:^|\b)\d+[\.\)]\s*)/).map(s => s.trim()).filter(s => s.length > 0);
    if (parts.length > 1) {
      return parts;
    }

    return [raw];
  }
}

