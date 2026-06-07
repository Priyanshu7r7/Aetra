import { Component, EventEmitter, Output, Input, OnChanges, SimpleChanges, Renderer2, Inject } from '@angular/core';
import { CommonModule, DOCUMENT } from '@angular/common';
import { Router, RouterModule } from '@angular/router';
import { DOCUMENT_CATALOG, TradeDocument } from '../../../core/constants/document-masterclass.constants';
import { PIPELINE_STAGES, PipelineStage } from '../../../core/constants/pipeline.constants';

@Component({
  selector: 'app-trade-academy-hub',
  standalone: true,
  imports: [CommonModule, RouterModule],
  templateUrl: './trade-academy-hub.component.html',
  styleUrl: './trade-academy-hub.component.css'
})
export class TradeAcademyHubComponent implements OnChanges {
  @Input() isOpen = false;
  @Output() close = new EventEmitter<void>();

  activeTab: 'process' | 'docs' | 'incoterms' | 'finance' = 'process';
  pipelineStages: PipelineStage[] = PIPELINE_STAGES;
  docCatalog: TradeDocument[] = DOCUMENT_CATALOG;
  selectedDoc: TradeDocument | null = null;

  incotermOptions = ['FOB', 'CIF', 'EXW', 'CIP', 'DDP', 'CFR', 'DAT', 'DAP', 'FAS', 'FCA'];

  constructor(
    private renderer: Renderer2,
    private router: Router,
    @Inject(DOCUMENT) private document: Document
  ) {}

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['isOpen']) {
      if (this.isOpen) {
        this.renderer.addClass(this.document.body, 'modal-open');
      } else {
        this.renderer.removeClass(this.document.body, 'modal-open');
      }
    }
  }

  onClose() {
    this.renderer.removeClass(this.document.body, 'modal-open');
    this.close.emit();
  }

  setTab(tab: 'process' | 'docs' | 'incoterms' | 'finance') {
    this.activeTab = tab;
  }

  openDocPreview(id: string) {
    // Close the academy hub before navigating to the new page
    this.renderer.removeClass(this.document.body, 'modal-open');
    this.router.navigate(['/academy/document', id]);
  }

  closeDocPreview() {
    this.selectedDoc = null;
  }
}
