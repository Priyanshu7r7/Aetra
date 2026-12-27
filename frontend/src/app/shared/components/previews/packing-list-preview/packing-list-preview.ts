import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { ContinuationSheetsPreviewComponent } from '../continuation-sheets-preview/continuation-sheets-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-packing-list-preview',
  imports: [CommonModule, ContinuationSheetsPreviewComponent],
  templateUrl: './packing-list-preview.html',
  styleUrl: './packing-list-preview.css',
})
export class PackingListPreview extends BaseDocumentPreviewComponent {
  
  getContainers(): any[] {
    if (this.parsedData?.containers && Array.isArray(this.parsedData.containers)) {
      return this.parsedData.containers;
    }
    return [];
  }

  getLineItems(): any[] {
    if (this.parsedData?.line_items && Array.isArray(this.parsedData.line_items)) {
      return this.parsedData.line_items;
    }
    return [];
  }

  getItemsForContainer(containerNo: string): any[] {
    const items = this.getLineItems();
    return items.filter((item: any) => (item.container_no || '') === (containerNo || ''));
  }
  
  getUnassignedItems(): any[] {
    const items = this.getLineItems();
    return items.filter((item: any) => !item.container_no);
  }

  hasUnassignedItems(): boolean {
    return this.getUnassignedItems().length > 0;
  }

  hasValue(key: string): boolean {
    const val = this.getValue(key, '');
    return !!val && val !== '—' && val !== 'undefined' && val !== 'null';
  }

  getItemQuantity(item: any): string {
    const itemUnit = (item?.unit || '').toUpperCase();
    const pkgType = (item?.pkg_type || '').toUpperCase();
    const isPackageBased = itemUnit === 'BAGS' || itemUnit === 'PKGS' || itemUnit === 'CARTONS' || itemUnit === 'PIECES' || itemUnit === 'PCS' || itemUnit === 'BOXES' || itemUnit === 'DRUMS' || pkgType.includes('BAG');

    if (isPackageBased && item?.pkgs && parseFloat(item.pkgs) > 0) {
      return parseFloat(item.pkgs).toLocaleString();
    }
    if (item?.quantity && parseFloat(item.quantity) > 0) {
      return parseFloat(item.quantity).toLocaleString(undefined, { minimumFractionDigits: 3, maximumFractionDigits: 3 });
    }
    if (item?.units_per_pkg && item?.pkgs && parseFloat(item.units_per_pkg) > 1 && parseFloat(item.pkgs) > 0) {
      return (parseFloat(item.units_per_pkg) * parseFloat(item.pkgs)).toLocaleString();
    }
    if (item?.pkgs && parseFloat(item.pkgs) > 0) {
      return parseFloat(item.pkgs).toLocaleString();
    }
    if (item?.net_weight && parseFloat(item.net_weight) > 0) {
      return parseFloat(item.net_weight).toLocaleString(undefined, { minimumFractionDigits: 3, maximumFractionDigits: 3 });
    }
    return '—';
  }

  getItemPackageDescription(item: any): string {
    const pkgs = item?.pkgs || '—';
    let pkgType = item?.pkg_type || 'Pkgs';
    const unitsPerPkg = Number(item?.units_per_pkg) || 0;
    const unit = (item?.unit || 'KG').trim().toLowerCase();
    const isWeight = ['kg', 'mt', 'ton', 'tons', 'g', 'gram', 'grams', 'lbs'].includes(unit);
    if (unitsPerPkg > 0 && isWeight && !/\d/.test(pkgType)) {
      const uLabel = (unit === 'grams' || unit === 'gram') ? 'g' : (unit === 'bags' || unit === 'pkgs' ? 'kg' : unit);
      pkgType = `${unitsPerPkg}${uLabel} ${pkgType}`;
    }
    return `${pkgs} ${pkgType}`;
  }

  getTotalQuantity(): string {
    const tq = this.getValue('total_quantity', '');
    if (tq && tq !== '—' && parseFloat(tq) > 0) {
      return parseFloat(tq).toLocaleString(undefined, { minimumFractionDigits: 3, maximumFractionDigits: 3 });
    }
    const pkgs = this.getValue('total_packages', this.getValue('number_of_packages', ''));
    if (pkgs && pkgs !== '—' && parseFloat(pkgs) > 0) {
      return parseFloat(pkgs).toLocaleString();
    }
    const nw = this.getValue('net_weight', this.getValue('net_weight_kg', ''));
    if (nw && nw !== '—' && parseFloat(nw) > 0) {
      return parseFloat(nw).toLocaleString(undefined, { minimumFractionDigits: 3, maximumFractionDigits: 3 });
    }
    const sq = this.getValue('shipment_qty', '');
    if (sq && sq !== '—' && parseFloat(sq) > 0) {
      return parseFloat(sq).toLocaleString(undefined, { minimumFractionDigits: 3, maximumFractionDigits: 3 });
    }
    return this.getValue('quantity_with_unit', '—');
  }
}
