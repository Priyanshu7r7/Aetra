import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

export interface WeightContainerItem {
  index?: number;
  Index?: number;
  container_number?: string;
  ContainerNumber?: string;
  seal_number?: string;
  SealNumber?: string;
  equipment_type?: string;
  EquipmentType?: string;
  package_count?: number;
  PackageCount?: number;
  package_type?: string;
  PackageType?: string;
  net_weight_kg?: number;
  NetWeightKg?: number;
  net_weight_lbs?: number;
  NetWeightLbs?: number;
  tare_weight_kg?: number;
  TareWeightKg?: number;
  tare_weight_lbs?: number;
  TareWeightLbs?: number;
  gross_weight_kg?: number;
  GrossWeightKg?: number;
  gross_weight_lbs?: number;
  GrossWeightLbs?: number;
  cbm?: number;
  Cbm?: number;
  cft?: number;
  Cft?: number;
}

@Component({
  selector: 'app-weight-certificate-preview',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './weight-certificate-preview.html',
  styleUrl: './weight-certificate-preview.css',
})
export class WeightCertificatePreview extends BaseDocumentPreviewComponent {
  get containers(): WeightContainerItem[] {
    return this.parsedData?.containers || [];
  }

  getContainerNo(c: WeightContainerItem): string {
    return c.container_number || c.ContainerNumber || 'FCL Container';
  }

  getSealNo(c: WeightContainerItem): string {
    return c.seal_number || c.SealNumber || 'SEAL-VERIFIED';
  }

  getEquipmentType(c: WeightContainerItem): string {
    return c.equipment_type || c.EquipmentType || "40' Standard FCL";
  }

  getPackageCount(c: WeightContainerItem): number {
    return c.package_count ?? c.PackageCount ?? 0;
  }

  getNetKg(c: WeightContainerItem): string {
    const val = c.net_weight_kg ?? c.NetWeightKg ?? 0;
    return Number(val).toFixed(2);
  }

  getTareKg(c: WeightContainerItem): string {
    const val = c.tare_weight_kg ?? c.TareWeightKg ?? 0;
    return Number(val).toFixed(2);
  }

  getGrossKg(c: WeightContainerItem): string {
    const val = c.gross_weight_kg ?? c.GrossWeightKg ?? 0;
    return Number(val).toFixed(2);
  }

  getGrossLbs(c: WeightContainerItem): string {
    const val = c.gross_weight_lbs ?? c.GrossWeightLbs ?? 0;
    return Number(val).toFixed(2);
  }

  getCbm(c: WeightContainerItem): string {
    const val = c.cbm ?? c.Cbm ?? 0;
    return Number(val).toFixed(3);
  }
}
