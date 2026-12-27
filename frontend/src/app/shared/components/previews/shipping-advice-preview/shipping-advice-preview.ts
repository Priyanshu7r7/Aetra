import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';
import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { InlineDocFieldComponent } from '../../inline-doc-field/inline-doc-field.component';

@Component({
  selector: 'app-shipping-advice-preview',
  standalone: true,
  imports: [CommonModule, InlineDocFieldComponent],
  templateUrl: './shipping-advice-preview.html',
  styleUrl: './shipping-advice-preview.css',
})
export class ShippingAdvicePreview extends BaseDocumentPreviewComponent {
  getIncotermCode(): string {
    const raw = (this.getValue('incoterm', '') || this.getValue('incoterm_rule', '')).trim().toUpperCase();
    const token = raw.split(/\s+/)[0] || 'CFR';
    return token;
  }

  get isInsuredIncoterm(): boolean {
    const code = this.getIncotermCode();
    return code === 'CIF' || code === 'CIP';
  }

  get isDeliveredIncoterm(): boolean {
    const code = this.getIncotermCode();
    return code === 'DAP' || code === 'DPU' || code === 'DDP';
  }

  get formattedIncotermRule(): string {
    const raw = this.getValue('incoterm_rule', '');
    if (!raw || raw === '—') return `${this.getIncotermCode()} — Incoterms® 2020`;
    return raw.replace(/\b([a-z]{3,})\b/g, (w) => {
      if (['to', 'of', 'at', 'in', 'or', 'and', 'by', 'for'].includes(w)) return w;
      return w.charAt(0).toUpperCase() + w.slice(1);
    });
  }

  formatLocation(key: string, fallbackKey?: string): string {
    const v = this.getValue(key, fallbackKey ? this.getValue(fallbackKey, '—') : '—');
    if (!v || v === '—') return '—';
    if (v === v.toLowerCase()) {
      return v.replace(/\b\w/g, (c) => c.toUpperCase());
    }
    return v;
  }

  getInsuranceStatusText(): string {
    const stored = this.getValue('insurance_status', '');
    if (stored && stored !== '—') {
      if (!(this.isInsuredIncoterm && stored.toUpperCase().includes('NOT INSURED'))) {
        return stored;
      }
    }
    const code = this.getIncotermCode();
    if (this.isInsuredIncoterm) return `SELLER-INSURED (${code} — 110% CARGO VALUE)`;
    if (this.isDeliveredIncoterm) return `SELLER RISK TO NAMED DESTINATION (${code})`;
    return `NOT INSURED BY SELLER — BUYER MUST INSURE (${code})`;
  }

  getEffectiveInsuranceNotice(): string {
    const stored = this.getValue('insurance_warning', this.getValue('notes', ''));
    const code = this.getIncotermCode();
    if (this.isInsuredIncoterm && (!stored || stored === '—' || stored.toUpperCase().includes('NOT PROCURED'))) {
      return `MARINE CARGO INSURANCE CONFIRMATION (${code} INCOTERMS® 2020): Under ${code} terms, Seller has arranged and paid for transit cargo insurance covering 110% of contract value to the named destination. While risk of loss/damage transfers to Buyer upon on-board handover at origin, the endorsed insurance policy/certificate is enclosed for direct claim protection.`;
    }
    if (this.isDeliveredIncoterm && (!stored || stored === '—' || stored.toUpperCase().includes('NOT PROCURED'))) {
      return `DESTINATION DELIVERY NOTICE (${code} INCOTERMS® 2020): Seller bears transit risk up to the named place of destination. Buyer should initiate import customs clearance arrangements ahead of the ETA listed above.`;
    }
    if (stored && stored !== '—') return stored;
    return `IMPORTANT INSURANCE NOTICE (${code} INCOTERMS® 2020): Under ${code} terms, seller arranges and pays for main carriage to the named destination, while risk of loss or damage transfers to the buyer upon handover to the carrier at origin. Seller has NOT procured transit cargo insurance. Buyer should immediately declare this shipment to their marine/cargo insurer.`;
  }

  getDocsEnclosedDefault(): string {
    const items = [
      'Original B/L or Sea Waybill (3/3)',
      'Signed Commercial Invoice',
      'Detailed Packing List',
      'Certificate of Origin'
    ];
    if (this.isInsuredIncoterm) {
      items.push('Marine Cargo Insurance Policy / Certificate (110%)');
    }
    return items.join(' • ');
  }
}
