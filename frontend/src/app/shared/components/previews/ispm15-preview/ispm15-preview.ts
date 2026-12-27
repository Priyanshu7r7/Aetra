import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

export interface PackagingContainerItem {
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

@Component({
  selector: 'app-ispm15-preview',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './ispm15-preview.html',
  styleUrl: './ispm15-preview.css',
})
export class Ispm15Preview extends BaseDocumentPreviewComponent {
  get containers(): PackagingContainerItem[] {
    return this.parsedData?.containers || [];
  }

  get isTreatedWood(): boolean {
    return !!this.parsedData?.is_treated_wood;
  }

  get isNonWood(): boolean {
    return !this.isTreatedWood;
  }

  get isDaffDestination(): boolean {
    return !!this.parsedData?.is_daff_destination;
  }

  getContainerNo(c: PackagingContainerItem): string {
    return c.container_number || c.ContainerNumber || 'FCL Container';
  }

  getSealNo(c: PackagingContainerItem): string {
    return c.seal_number || c.SealNumber || 'SEAL-VERIFIED';
  }

  getContainerType(c: PackagingContainerItem): string {
    return c.container_type || c.ContainerType || "40' Standard FCL";
  }

  getPackageCount(c: PackagingContainerItem): string {
    const cnt = c.package_count ?? c.PackageCount;
    return cnt ? String(cnt) : 'As Declared';
  }

  getPackageType(c: PackagingContainerItem): string {
    return c.package_type || c.PackageType || this.getValue('package_type', 'Standard Packaging');
  }
}
