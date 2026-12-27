import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-lc-compliance-report-preview',
  imports: [CommonModule],
  templateUrl: './lc-compliance-report-preview.html',
  styleUrl: './lc-compliance-report-preview.css',
})
export class LcComplianceReportPreview extends BaseDocumentPreviewComponent {
  get lcChecklistChunks(): any[][] {
    const list = this.parsedData?.lc_checklist || [];
    if (list.length === 0) return [[]];
    
    const chunks = [];
    const chunkSize = 15;
    for (let i = 0; i < list.length; i += chunkSize) {
      chunks.push(list.slice(i, i + chunkSize));
    }
    return chunks;
  }

  get totalLcPages(): number {
    return 6 + this.lcChecklistChunks.length;
  }
}
