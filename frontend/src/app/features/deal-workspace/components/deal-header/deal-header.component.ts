import { Component, Input, Output, EventEmitter } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterModule } from '@angular/router';

@Component({
  selector: 'app-deal-header',
  standalone: true,
  imports: [CommonModule, RouterModule],
  templateUrl: './deal-header.component.html',
  styleUrls: ['./deal-header.component.css']
})
export class DealHeaderComponent {
  @Input() leadId!: number;
  @Input() product: any;
  @Input() lead: any;
  @Input() pipelineStages: any[] = [];
  
  @Output() shareDeal = new EventEmitter<void>();
  @Output() openNotes = new EventEmitter<void>();
  @Output() openHelp = new EventEmitter<void>();
  @Output() openHealthPanel = new EventEmitter<void>();

  get currentStageLabel(): string {
    if (!this.product || !this.pipelineStages) return '';
    const stageId = this.product.pipeline_stage || 1;
    const stage = this.pipelineStages.find(s => s.id === stageId);
    return stage ? stage.label : '';
  }

  getHealthColor(score: number): string {
    if (score >= 70) return '#22c55e'; // Green
    if (score >= 40) return '#f59e0b'; // Amber
    return '#ef4444'; // Red
  }

  getDashOffset(score: number): number {
    const circumference = 100.53; // 2 * PI * 16 (where r=16)
    return circumference - (score / 100) * circumference;
  }
}
