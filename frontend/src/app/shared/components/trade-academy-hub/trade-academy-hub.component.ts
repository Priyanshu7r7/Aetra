import { Component, EventEmitter, Output, Input, OnChanges, SimpleChanges, Renderer2, Inject } from '@angular/core';
import { CommonModule, DOCUMENT } from '@angular/common';
import { PIPELINE_STAGES, PipelineStage } from '../../../core/constants/pipeline.constants';

@Component({
  selector: 'app-trade-academy-hub',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './trade-academy-hub.component.html',
  styleUrl: './trade-academy-hub.component.css'
})
export class TradeAcademyHubComponent implements OnChanges {
  @Input() isOpen = false;
  @Output() close = new EventEmitter<void>();

  activeTab: 'process' | 'docs' | 'incoterms' = 'process';
  pipelineStages: PipelineStage[] = PIPELINE_STAGES;

  incotermOptions = ['FOB', 'CIF', 'EXW', 'CIP', 'DDP', 'CFR', 'DAT', 'DAP', 'FAS', 'FCA'];

  constructor(
    private renderer: Renderer2,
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

  setTab(tab: 'process' | 'docs' | 'incoterms') {
    this.activeTab = tab;
  }
}
