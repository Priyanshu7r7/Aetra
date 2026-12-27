import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-sli-preview',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './sli-preview.html',
  styleUrl: './sli-preview.css',
})
export class SliPreview extends BaseDocumentPreviewComponent {
  isHazardous(): boolean {
    const isHaz = String(this.getValue('is_hazardous') || '').toUpperCase().trim();
    if (isHaz === 'YES' || isHaz === 'TRUE') return true;
    if (isHaz === 'NO' || isHaz === 'FALSE') return false;
    const decl = String(this.getValue('dg_declaration', '') || '').trim();
    return decl.startsWith('REGULATED') || decl.startsWith('HAZARDOUS CARGO');
  }

  getWeightUnit(): string {
    const raw = String(this.getValue('weight_unit', this.getValue('quantity_unit', 'KG')) || 'KG').trim().toUpperCase();
    if (['MT', 'TON', 'TONS', 'MTS'].includes(raw)) return 'MT';
    if (['LBS', 'LB'].includes(raw)) return 'LBS';
    return 'KG';
  }

  formatWeight(val: string): string {
    if (!val || val === '—') return '—';
    const trimmed = String(val).trim();
    const targetUnit = this.getWeightUnit();

    // 1. Handle legacy dual format e.g. "10000.00 KG (10.000 MT)"
    if (trimmed.includes('(') && trimmed.includes(')')) {
      if (targetUnit === 'MT') {
        const mtMatch = trimmed.match(/([0-9.,]+)\s*MT/i);
        if (mtMatch) return `${mtMatch[1]} MT`;
      } else if (targetUnit === 'LBS') {
        const lbsMatch = trimmed.match(/([0-9.,]+)\s*LBS?/i);
        if (lbsMatch) return `${lbsMatch[1]} LBS`;
      } else {
        const kgMatch = trimmed.match(/([0-9.,]+)\s*KG/i);
        if (kgMatch) return `${kgMatch[1]} KG`;
      }
    }

    const numPart = trimmed.replace(/[^0-9.]/g, '');
    const num = parseFloat(numPart);
    if (isNaN(num)) return trimmed;

    const upper = trimmed.toUpperCase();
    if (upper.includes('MT') || upper.includes('TON')) {
      if (targetUnit === 'MT') return `${num.toFixed(3)} MT`;
      if (targetUnit === 'KG') return `${(num * 1000).toFixed(2)} KG`;
      if (targetUnit === 'LBS') return `${(num * 2204.62).toFixed(2)} LBS`;
    } else if (upper.includes('LBS') || upper.includes('LB')) {
      if (targetUnit === 'LBS') return `${num.toFixed(2)} LBS`;
      if (targetUnit === 'KG') return `${(num / 2.20462).toFixed(2)} KG`;
      if (targetUnit === 'MT') return `${(num / 2204.62).toFixed(3)} MT`;
    } else if (upper.includes('KG')) {
      if (targetUnit === 'KG') return `${num.toFixed(2)} KG`;
      if (targetUnit === 'MT') return `${(num / 1000).toFixed(3)} MT`;
      if (targetUnit === 'LBS') return `${(num * 2.20462).toFixed(2)} LBS`;
    }

    // Bare number without unit
    if (targetUnit === 'MT') {
      if (num > 200) {
        return `${(num / 1000).toFixed(3)} MT`;
      }
      return `${num.toFixed(3)} MT`;
    } else if (targetUnit === 'LBS') {
      return `${num.toFixed(2)} LBS`;
    } else {
      return `${num.toFixed(2)} KG`;
    }
  }

  isRouted(): boolean {
    const val = String(this.getValue('routed_export') || '').toUpperCase().trim();
    return val === 'YES' || val === 'TRUE';
  }

  isPartiesRelated(): boolean {
    const val = String(this.getValue('related_parties') || '').toUpperCase().trim();
    return val === 'YES' || val === 'TRUE';
  }

  hasInsurance(): boolean {
    const val = String(this.getValue('cargo_insurance') || '').toUpperCase().trim();
    return val === 'YES' || val === 'TRUE';
  }
}

