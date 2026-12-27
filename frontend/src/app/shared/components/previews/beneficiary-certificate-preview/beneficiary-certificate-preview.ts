import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

export interface BeneficiaryClause {
  index?: number;
  category?: string;
  Category?: string;
  title?: string;
  Title?: string;
  content_text?: string;
  ContentText?: string;
}

@Component({
  selector: 'app-beneficiary-certificate-preview',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './beneficiary-certificate-preview.html',
  styleUrl: './beneficiary-certificate-preview.css',
})
export class BeneficiaryCertificatePreview extends BaseDocumentPreviewComponent {
  get clauses(): BeneficiaryClause[] {
    return this.parsedData?.statement_clauses || [];
  }

  getClauseTitle(clause: BeneficiaryClause): string {
    return clause.title || clause.Title || 'STATEMENT';
  }

  getClauseCategory(clause: BeneficiaryClause): string {
    return clause.category || clause.Category || 'GENERAL';
  }

  getClauseContent(clause: BeneficiaryClause): string {
    return clause.content_text || clause.ContentText || '';
  }
}
