import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-solas-vgm-preview',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './solas-vgm-preview.html',
  styleUrl: './solas-vgm-preview.css',
})
export class SolasVgmPreview extends BaseDocumentPreviewComponent {
  get containers(): any[] {
    return this.parsedData?.containers || [];
  }

  get cargoLineItems(): any[] {
    return this.parsedData?.cargo_line_items || [];
  }

  isMethod1(): boolean {
    const m = (this.parsedData?.vgm_method || '').toLowerCase();
    return m.includes('method 1') || m.includes('weighing');
  }
}
