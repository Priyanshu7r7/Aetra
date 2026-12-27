import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';
import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { InlineDocFieldComponent } from '../../inline-doc-field/inline-doc-field.component';

@Component({
  selector: 'app-warehouse-release-preview',
  standalone: true,
  imports: [CommonModule, InlineDocFieldComponent],
  templateUrl: './warehouse-release-preview.html',
  styleUrl: './warehouse-release-preview.css',
})
export class WarehouseReleasePreview extends BaseDocumentPreviewComponent { }
