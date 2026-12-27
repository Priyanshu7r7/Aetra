import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { CommonModule } from '@angular/common';
import { Component } from '@angular/core';

@Component({
  selector: 'app-shipping-bill-data-sheet-preview',
  imports: [CommonModule],
  templateUrl: './shipping-bill-data-sheet-preview.html',
  styleUrl: './shipping-bill-data-sheet-preview.css',
})
export class ShippingBillDataSheetPreview extends BaseDocumentPreviewComponent {
}
