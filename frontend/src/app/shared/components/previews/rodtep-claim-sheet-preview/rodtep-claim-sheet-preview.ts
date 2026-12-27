import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { CommonModule } from '@angular/common';
import { Component } from '@angular/core';

@Component({
  selector: 'app-rodtep-claim-sheet-preview',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './rodtep-claim-sheet-preview.html',
  styleUrls: ['./rodtep-claim-sheet-preview.css'],
})
export class RodtepClaimSheetPreview extends BaseDocumentPreviewComponent {
}
