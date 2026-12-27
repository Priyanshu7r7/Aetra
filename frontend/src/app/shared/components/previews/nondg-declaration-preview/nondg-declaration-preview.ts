import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-nondg-declaration-preview',
  imports: [CommonModule],
  templateUrl: './nondg-declaration-preview.html',
  styleUrl: './nondg-declaration-preview.css',
})
export class NondgDeclarationPreview extends BaseDocumentPreviewComponent {
  override isLcl(): boolean {
    const shipmentType = (this.parsedData?.shipment_type || this.parsedData?.transport_mode || '').toLowerCase();
    const containerType = (this.parsedData?.container_type || '').toLowerCase();
    return shipmentType.includes('lcl') || containerType.includes('lcl');
  }
}
