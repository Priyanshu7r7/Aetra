import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-shipping-instructions-preview',
  imports: [CommonModule],
  templateUrl: './shipping-instructions-preview.html',
  styleUrl: './shipping-instructions-preview.css',
})
export class ShippingInstructionsPreview extends BaseDocumentPreviewComponent {
  isHazardous(): boolean {
    const isHaz = String(this.getValue('is_hazardous') || '').toUpperCase().trim();
    if (isHaz === 'YES' || isHaz === 'TRUE') return true;
    if (isHaz === 'NO' || isHaz === 'FALSE') return false;
    const decl = String(this.getValue('dg_declaration', '') || '').trim();
    if (decl.startsWith('REGULATED') || decl.startsWith('HAZARDOUS CARGO')) return true;
    return false;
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

  getItemsForContainer(c: any): any[] {
    const items = this.parsedData?.line_items;
    if (Array.isArray(items) && items.length > 0) {
      const filtered = items.filter((it: any) => !it.container_no || it.container_no === c.container_no);
      if (filtered.length > 0) return filtered;
    }
    return [c];
  }

  getContainerPackages(c: any): string {
    if (c.packages) return c.packages;
    if (c.pkgs) return c.pkgs;
    const items = this.getItemsForContainer(c);
    if (items.length > 0 && items[0] !== c) {
      const sum = items.reduce((acc, it) => acc + (parseFloat(it.pkgs || it.packages) || 0), 0);
      if (sum > 0) return `${sum}`;
    }
    if (!this.parsedData?.containers || this.parsedData.containers.length <= 1) {
      const tp = this.getValue('total_packages');
      if (tp !== '—') return tp;
      const qty = this.getValue('quantity');
      if (qty !== '—') return qty;
    }
    return '—';
  }

  getContainerPackageType(c: any): string {
    if (c.package_type) return c.package_type;
    if (c.pkg_type) return c.pkg_type;
    const items = this.getItemsForContainer(c);
    if (items.length > 0 && items[0] !== c && items[0].pkg_type) {
      return items[0].pkg_type;
    }
    if (!this.parsedData?.containers || this.parsedData.containers.length <= 1) {
      return this.getValue('package_type', 'Packages');
    }
    return '';
  }

  getContainerGrossWeight(c: any): string {
    if (c.gross_weight) return this.formatWeight(c.gross_weight);
    const items = this.getItemsForContainer(c);
    if (items.length > 0 && items[0] !== c) {
      const sum = items.reduce((acc, it) => {
        const val = parseFloat(String(it.gross_weight || '').replace(/[^0-9.]/g, '')) || 0;
        return acc + val;
      }, 0);
      if (sum > 0) return `${sum.toFixed(3)} ${this.getWeightUnit()}`;
    }
    if (!this.parsedData?.containers || this.parsedData.containers.length <= 1) {
      return this.formatWeight(this.getValue('gross_weight'));
    }
    return '—';
  }

  getContainerNetWeight(c: any): string {
    if (c.net_weight) return this.formatWeight(c.net_weight);
    const items = this.getItemsForContainer(c);
    if (items.length > 0 && items[0] !== c) {
      const sum = items.reduce((acc, it) => {
        const val = parseFloat(String(it.net_weight || '').replace(/[^0-9.]/g, '')) || 0;
        return acc + val;
      }, 0);
      if (sum > 0) return `${sum.toFixed(3)} ${this.getWeightUnit()}`;
    }
    if (!this.parsedData?.containers || this.parsedData.containers.length <= 1) {
      return this.formatWeight(this.getValue('net_weight'));
    }
    return '—';
  }

  getContainerCbm(c: any): string {
    if (c.cbm && c.cbm !== '—') {
      const s = c.cbm.toString().replace(/CBM/i, '').trim();
      return `${s} CBM`;
    }
    const items = this.getItemsForContainer(c);
    if (items.length > 0 && items[0] !== c) {
      const sum = items.reduce((acc, it) => {
        const val = parseFloat(String(it.cbm || '').replace(/[^0-9.]/g, '')) || 0;
        return acc + val;
      }, 0);
      if (sum > 0) return `${sum.toFixed(3)} CBM`;
    }
    if (!this.parsedData?.containers || this.parsedData.containers.length <= 1) {
      const cbm = this.getValue('cbm');
      if (cbm !== '—' && cbm) {
        const s = cbm.toString().replace(/CBM/i, '').trim();
        return `${s} CBM`;
      }
    }
    return '—';
  }

  getContainerVgm(c: any): string {
    if (c.vgm && c.vgm !== '—' && !c.vgm.toString().includes('Method')) {
      return this.formatWeight(c.vgm);
    }
    let tare = parseFloat(String(c.tare_weight || '').replace(/[^0-9.]/g, '')) || 0;
    if (tare === 0) {
      tare = String(c.container_type || c.type || '').includes('40') ? 3800 : 2200;
    }
    const gwStr = this.getContainerGrossWeight(c);
    const gw = parseFloat(gwStr.replace(/[^0-9.]/g, '')) || 0;
    if (gw > 0 && tare > 0) {
      return `${(gw + tare).toFixed(3)} ${this.getWeightUnit()}`;
    }
    return c.vgm || this.getValue('vgm', 'Method 2 Est.');
  }

  getContainerDescription(c: any): string {
    if (c.description) return c.description;
    const items = this.getItemsForContainer(c);
    if (items.length > 0 && items[0] !== c && items[0].description) {
      return items.map((it: any) => it.description).filter(Boolean).join(', ');
    }
    return this.getValue('product_name');
  }

  getContainerHsCode(c: any): string {
    if (c.hs_code) return c.hs_code;
    const items = this.getItemsForContainer(c);
    if (items.length > 0 && items[0] !== c && items[0].hs_code) {
      return items[0].hs_code;
    }
    return this.getValue('hs_code');
  }

  getContainerShippingMarks(c: any): string {
    if (c.shipping_marks) return c.shipping_marks;
    const items = this.getItemsForContainer(c);
    if (items.length > 0 && items[0] !== c && items[0].shipping_marks) {
      return items[0].shipping_marks;
    }
    return this.getValue('shipping_marks', 'As per cartons');
  }
}
