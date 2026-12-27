import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-bill-of-exchange-preview',
  imports: [CommonModule],
  templateUrl: './bill-of-exchange-preview.html',
  styleUrl: './bill-of-exchange-preview.css',
})
export class BillOfExchangePreview extends BaseDocumentPreviewComponent {}
