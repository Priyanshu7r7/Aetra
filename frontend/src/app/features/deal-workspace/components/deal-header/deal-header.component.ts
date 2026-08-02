import { Component, Input, Output, EventEmitter } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterModule } from '@angular/router';
import { ComplianceDotComponent } from '../../../../shared/components/compliance-dot/compliance-dot.component';

@Component({
  selector: 'app-deal-header',
  standalone: true,
  imports: [CommonModule, RouterModule, ComplianceDotComponent],
  templateUrl: './deal-header.component.html',
  styleUrls: ['./deal-header.component.css']
})
export class DealHeaderComponent {
  @Input() leadId!: number;
  @Input() product: any;
  @Input() lead: any;
  @Input() pipelineStages: any[] = [];
  
  @Output() shareDeal = new EventEmitter<void>();
  @Output() shareDataPack = new EventEmitter<void>();
  @Output() openNotes = new EventEmitter<void>();
  @Output() openHelp = new EventEmitter<void>();
  @Output() openHealthPanel = new EventEmitter<void>();
  @Output() openProductIntelligence = new EventEmitter<void>();
  @Output() openStudio = new EventEmitter<void>();

  get currentStageLabel(): string {
    if (!this.product || !this.pipelineStages) return '';
    const stageId = this.product.pipeline_stage || 1;
    const stage = this.pipelineStages.find(s => s.id === stageId);
    return stage ? stage.label : '';
  }

  getHealthClass(score: number): string {
    if (score >= 70) return 'health-good';
    if (score >= 40) return 'health-warning';
    return 'health-critical';
  }
}
