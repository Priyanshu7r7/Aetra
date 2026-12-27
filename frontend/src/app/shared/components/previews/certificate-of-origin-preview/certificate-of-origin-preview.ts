import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-certificate-of-origin-preview',
  imports: [CommonModule],
  templateUrl: './certificate-of-origin-preview.html',
  styleUrl: './certificate-of-origin-preview.css',
})
export class CertificateOfOriginPreview extends BaseDocumentPreviewComponent {}
