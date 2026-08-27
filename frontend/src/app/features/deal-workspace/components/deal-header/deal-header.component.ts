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
  @Input() complianceStatus: any;
  @Input() activeTab: 'OVERVIEW' | 'COMPLIANCE' = 'OVERVIEW';
  
  @Output() activeTabChange = new EventEmitter<'OVERVIEW' | 'COMPLIANCE'>();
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

  getComplianceClass(status: string, redFlags: number): string {
    if (status === 'MATCH') return 'comp-critical';
    if (status === 'POSSIBLE' || (status === 'CLEAR' && redFlags > 0)) return 'comp-warning';
    if (status === 'CLEAR') return 'comp-clear';
    return 'comp-unscreened';
  }

  getComplianceLabel(status: string, redFlags: number): string {
    if (status === 'MATCH') return '🔴 Blocked - Sanctions';
    if (status === 'POSSIBLE') return '⚠️ Possible Match';
    if (status === 'CLEAR' && redFlags > 0) return `⚠️ ${redFlags} Red Flags`;
    if (status === 'CLEAR') return '✅ Compliant';
    return '🛡️ Unscreened';
  }
}
