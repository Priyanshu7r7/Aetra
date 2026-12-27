import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-bank-cover-letter-preview',
  imports: [CommonModule],
  templateUrl: './bank-cover-letter-preview.html',
  styleUrl: './bank-cover-letter-preview.css',
})
export class BankCoverLetterPreview extends BaseDocumentPreviewComponent {}
