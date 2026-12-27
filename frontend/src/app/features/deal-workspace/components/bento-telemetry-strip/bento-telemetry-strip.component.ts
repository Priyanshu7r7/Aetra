import { Component, ChangeDetectionStrategy, EventEmitter, Input, Output } from '@angular/core';
import { CommonModule } from '@angular/common';
import { PhaseGateResult, WorkspaceTab } from '../../state/deal-workspace-gate.util';
import { WorkspaceProgress } from '../../../../core/models/document-workspace.models';

@Component({
  selector: 'app-bento-telemetry-strip',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './bento-telemetry-strip.component.html',
  styleUrls: ['./bento-telemetry-strip.component.css'],
  changeDetection: ChangeDetectionStrategy.OnPush
})
export class BentoTelemetryStripComponent {
  @Input() product: any;
  @Input() pipelineStages: any[] = [];
  @Input() phaseLabels: Record<number, string> = {};
  @Input() advanceLabels: Record<number, string> = {};
  @Input() viewingStageId = 1;
  @Input() activePhaseGate: PhaseGateResult = { canAdvance: false, blockerCount: 0, blockers: [], readyCount: 0, totalRequired: 0 };
  @Input() viewingPhaseGate: PhaseGateResult = { canAdvance: false, blockerCount: 0, blockers: [], readyCount: 0, totalRequired: 0 };
  @Input() globalProgress: WorkspaceProgress = { ready: 0, total: 0, percent: 0 };
  @Input() isUpdatingProduct = false;
  @Input() phaseCompletionDates: Record<number, string | null> = {};

  // Right-side Bento summaries
  @Input() activeShipmentCode: string | null = null;
  @Input() shipmentCount = 0;
  @Input() allocatedQty = 0;
  @Input() transportMode = 'Sea';
  @Input() activeBlNumber: string | null = null;
  @Input() totalDealValue = 0;
  @Input() netProfit: number | null = null;
  @Input() netMarginPct: number | null = null;
  @Input() costCurrency = 'USD';

  @Output() stageSelected = new EventEmitter<number>();
  @Output() advanceStage = new EventEmitter<number>();
  @Output() revertStage = new EventEmitter<number>();
  @Output() jumpTab = new EventEmitter<WorkspaceTab>();
  @Output() viewClosedDocs = new EventEmitter<void>();
  @Output() exportDiary = new EventEmitter<void>();

  showRevertConfirm = false;

  get currentPipelineStage(): number {
    return this.product?.pipeline_stage || 1;
  }

  onConfirmRevert(): void {
    this.showRevertConfirm = false;
    this.revertStage.emit(this.currentPipelineStage - 1);
  }
}
