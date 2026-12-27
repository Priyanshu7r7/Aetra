import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';
import { InlineDocFieldComponent } from '../../inline-doc-field/inline-doc-field.component';

export interface AsbestosContainerItem {
  index?: number;
  Index?: number;
  container_number?: string;
  ContainerNumber?: string;
  seal_number?: string;
  SealNumber?: string;
  container_type?: string;
  ContainerType?: string;
  package_count?: number;
  PackageCount?: number;
  package_type?: string;
  PackageType?: string;
}

export interface ProhibitedMineralItem {
  name?: string;
  Name?: string;
  common?: string;
  Common?: string;
  cas_number?: string;
  CasNumber?: string;
  status?: string;
  Status?: string;
}

const DEFAULT_ABF_MINERALS: ProhibitedMineralItem[] = [
  { name: 'Chrysotile', common: 'White Asbestos', cas_number: 'CAS 12001-29-5', status: 'NIL (0.00%)' },
  { name: 'Amosite / Grunerite', common: 'Brown Asbestos', cas_number: 'CAS 12172-73-5', status: 'NIL (0.00%)' },
  { name: 'Crocidolite', common: 'Blue Asbestos', cas_number: 'CAS 12001-28-4', status: 'NIL (0.00%)' },
  { name: 'Anthophyllite', common: 'Anthophyllite Asbestos', cas_number: 'CAS 77536-67-5', status: 'NIL (0.00%)' },
  { name: 'Tremolite', common: 'Tremolite Asbestos', cas_number: 'CAS 77536-68-6', status: 'NIL (0.00%)' },
  { name: 'Actinolite', common: 'Actinolite Asbestos', cas_number: 'CAS 77536-66-4', status: 'NIL (0.00%)' },
];

@Component({
  selector: 'app-non-asbestos-preview',
  standalone: true,
  imports: [CommonModule, InlineDocFieldComponent],
  templateUrl: './non-asbestos-preview.html',
  styleUrl: './non-asbestos-preview.css',
})
export class NonAsbestosPreview extends BaseDocumentPreviewComponent {
  get containers(): AsbestosContainerItem[] {
    return this.parsedData?.containers || [];
  }

  get prohibitedMinerals(): ProhibitedMineralItem[] {
    return this.parsedData?.prohibited_minerals || DEFAULT_ABF_MINERALS;
  }

  getMineralStatus(m: ProhibitedMineralItem): string {
    return m.status || m.Status || 'NIL (0.00%)';
  }

  private getNormalizedMinerals(): { name: string; common: string; cas_number: string; status: string }[] {
    return this.prohibitedMinerals.map((m) => ({
      name: m.name || m.Name || '',
      common: m.common || m.Common || '',
      cas_number: m.cas_number || m.CasNumber || '',
      status: m.status || m.Status || 'NIL (0.00%)',
    }));
  }

  commitMineralCell(index: number, field: 'name' | 'common' | 'cas_number' | 'status', value: string): void {
    const next = this.getNormalizedMinerals();
    if (!next[index]) return;
    next[index] = { ...next[index], [field]: value || (field === 'status' ? 'NIL (0.00%)' : '—') };
    this.commitField('prohibited_minerals', next);
  }

  addMineralRow(): void {
    const next = this.getNormalizedMinerals();
    next.push({ name: 'Custom Silicate / Mineral', common: 'Specify material', cas_number: 'CAS N/A', status: 'NIL (0.00%)' });
    this.commitField('prohibited_minerals', next);
  }

  removeMineralRow(index: number): void {
    const next = this.getNormalizedMinerals();
    if (next.length <= 1) return;
    next.splice(index, 1);
    this.commitField('prohibited_minerals', next);
  }

  resetDefaultMinerals(): void {
    this.commitField('prohibited_minerals', DEFAULT_ABF_MINERALS.map((m) => ({
      name: m.name || '',
      common: m.common || '',
      cas_number: m.cas_number || '',
      status: m.status || 'NIL (0.00%)',
    })));
  }

  private getNormalizedContainers(): { index: number; container_number: string; seal_number: string; container_type: string; package_count: number; package_type: string }[] {
    const base = this.containers.length > 0
      ? this.containers
      : [{
          index: 1,
          container_number: this.getValue('container_number', 'MSCU-8829104'),
          seal_number: this.getValue('seal_no', 'SEAL-VERIFIED'),
          container_type: "40' High Cube Dry Standard",
          package_count: Number(this.getValue('total_packages', '100')) || 100,
          package_type: this.getValue('package_type', 'Cartons'),
        }];
    return base.map((c, i) => ({
      index: c.index || c.Index || i + 1,
      container_number: c.container_number || c.ContainerNumber || 'FCL Container',
      seal_number: c.seal_number || c.SealNumber || 'SEAL-VERIFIED',
      container_type: c.container_type || c.ContainerType || "40' Standard FCL",
      package_count: Number(c.package_count ?? c.PackageCount ?? 0) || 0,
      package_type: c.package_type || c.PackageType || this.getValue('package_type', 'Standard Packaging'),
    }));
  }

  commitContainerCell(index: number, field: 'container_number' | 'seal_number' | 'container_type' | 'package_count', value: string): void {
    const next = this.getNormalizedContainers();
    if (!next[index]) return;
    if (field === 'package_count') {
      const n = parseInt(value, 10);
      next[index] = { ...next[index], package_count: isNaN(n) ? 0 : n };
    } else {
      next[index] = { ...next[index], [field]: value };
    }
    this.commitField('containers', next);
  }

  getDefaultClauseText(clauseNum: 1 | 2 | 3 | 4): string {
    const shipper = this.getValue('shipper_name', this.getValue('seller_name', 'Exporter'));
    const customs = this.getValue('customs_authority', 'Australian Border Force');
    switch (clauseNum) {
      case 1:
        return `1. NORM OF ZERO TOLERANCE: We, ${shipper}, hereby certify under penalty of perjury and international trade law that the goods itemized above, including all raw materials, components, gaskets, friction materials, spare parts, thermal insulation, and securing materials, contain ZERO (0.00%) ASBESTOS or Asbestos-Containing Materials (ACM).`;
      case 2:
        return '2. EXCLUSION OF PROHIBITED SILICATES: The consignment has been manufactured, assembled, and packed strictly without the use of any of the six prohibited mineral fiber types listed in the Schedule below, pursuant to Regulation 4C of the Australian Customs (Prohibited Imports) Regulations 1956 and equivalent international environmental directives.';
      case 3:
        return '3. PACKAGING & DUNNAGE WARRANTY: We further warrant that all crates, wooden pallets, plastic wrapping, thermal dunnage, and lining materials used in this consignment are 100% free from synthetic mineral fibers and asbestos contamination.';
      case 4:
        return `4. BORDER INTERVENTION ACCEPTANCE: We acknowledge that destination border authorities (including ${customs}) enforce zero-tolerance border inspections and that this consignment is subject to random sample testing at our or the importer's expense.`;
    }
  }

  getContainerNo(c: AsbestosContainerItem): string {
    return c.container_number || c.ContainerNumber || 'FCL Container';
  }

  getSealNo(c: AsbestosContainerItem): string {
    return c.seal_number || c.SealNumber || 'SEAL-VERIFIED';
  }

  getContainerType(c: AsbestosContainerItem): string {
    return c.container_type || c.ContainerType || "40' Standard FCL";
  }

  getPackageCount(c: AsbestosContainerItem): string {
    const cnt = c.package_count ?? c.PackageCount;
    return cnt ? String(cnt) : 'As Declared';
  }

  getPackageType(c: AsbestosContainerItem): string {
    return c.package_type || c.PackageType || this.getValue('package_type', 'Standard Packaging');
  }
}
