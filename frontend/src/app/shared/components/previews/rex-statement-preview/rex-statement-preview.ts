import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';
import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { InlineDocFieldComponent } from '../../inline-doc-field/inline-doc-field.component';

@Component({
  selector: 'app-rex-statement-preview',
  standalone: true,
  imports: [CommonModule, InlineDocFieldComponent],
  templateUrl: './rex-statement-preview.html',
  styleUrl: './rex-statement-preview.css',
})
export class RexStatementPreview extends BaseDocumentPreviewComponent {
  getCompactCriterion(): string {
    const raw = (this.getValue('origin_criterion', '') || '').trim();
    if (!raw || raw === '—') return '"P"';
    if (raw.toLowerCase().startsWith('p ') || raw.toLowerCase().startsWith('p(')) return '"P"';
    if (/^w\s*\d{4}/i.test(raw)) {
      const m = raw.match(/^w\s*(\d{4})/i);
      return m ? `"W" ${m[1]}` : raw;
    }
    return raw;
  }

  getCriterionDetail(): string {
    const explicit = this.getValue('origin_criterion_detail', '');
    if (explicit && explicit !== '—') return explicit;
    const compact = this.getCompactCriterion();
    if (compact.includes('W')) return `${compact} — Sufficiently worked or processed`;
    return `${compact} — Wholly obtained goods`;
  }

  getDeclaredValueDisplay(): string {
    const preformatted = this.getValue('declared_value_display', '');
    if (preformatted && preformatted !== '—') {
      return preformatted.replace(/^([A-Z]{3})\s+\1\s+/i, '$1 ');
    }
    const curr = this.getValue('currency', 'USD');
    const val = this.getValue('total_value', '—');
    if (!val || val === '—') return '—';
    return `${curr} ${val}`;
  }

  getEffectiveStatementText(): string {
    const seller = this.getValue('seller_name', 'Exporter');
    const rex = this.parsedData?.rex_number
      ? String(this.parsedData.rex_number).trim()
      : '[REX Registration No. — Mandatory > EUR 6,000]';
    const origin = this.getValue('origin_country', 'Origin Country');
    const crit = this.getCompactCriterion();
    const stored = this.getValue('statement_text', '');

    // If the user explicitly edited statement_text cleanly and it already reflects any live REX number, respect it.
    if (
      stored &&
      stored !== '—' &&
      stored.includes('(2)(3)(4)') &&
      (!this.parsedData?.rex_number || stored.includes(rex)) &&
      stored.includes(seller)
    ) {
      return stored;
    }

    return `The exporter ${seller} (Number of Registered Exporter: ${rex} (2)(3)(4)) of the products covered by this document declares that, except where otherwise clearly indicated, these products are of ${origin} preferential origin (5) according to rules of origin of the Generalised System of Preferences of the European Union and that the origin criterion met is ${crit} (6).`;
  }
}
