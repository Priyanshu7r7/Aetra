import { Component, ChangeDetectionStrategy, EventEmitter, Input, Output } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import {
  ComplianceAdvisory,
  OptionalCatalogOption,
  WorkspaceDocCard,
  WorkspaceDocumentState
} from '../../../../core/models/document-workspace.models';
import {
  NonDocMilestone,
  PhaseGateResult,
  StageChecklistProjection,
  UnifiedChecklistStep
} from '../../state/deal-workspace-gate.util';
import { resolveWtoNoticeUrl } from '../../../../core/utils/route.util';
import {
  WtoNoticeView,
  classifyWtoAdvisory,
  sortAndDedupeAdvisories
} from '../../../../core/utils/wto-advisory.util';

@Component({
  selector: 'app-workflow-execution-pane',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './workflow-execution-pane.component.html',
  styleUrls: ['./workflow-execution-pane.component.css'],
  changeDetection: ChangeDetectionStrategy.OnPush
})
export class WorkflowExecutionPaneComponent {
  @Input() product: any;
  @Input() workspaceDocState: WorkspaceDocumentState | null = null;
  @Input() viewingStageId = 1;
  @Input() selectedShipmentId: number | null = null;
  @Input() phaseLabels: Record<number, string> = {};
  @Input() phaseDescriptions: Record<number, string> = {};
  @Input() advanceLabels: Record<number, string> = {};

  @Input() stageChecklist: StageChecklistProjection = {
    phaseId: 1,
    nextAction: null,
    actionableMandatory: [],
    completedMandatory: [],
    mandatorySteps: [],
    promotedOptionalSteps: [],
    optionalSteps: [],
    counts: { totalMandatory: 0, remainingMandatory: 0, completedMandatory: 0, optional: 0 }
  };
  @Input() allUploadCards: WorkspaceDocCard[] = [];
  @Input() advisories: ComplianceAdvisory[] = [];
  @Input() availableOptionalCatalog: OptionalCatalogOption[] = [];
  @Input() customDocSlots: string[] = [];
  @Input() activePhaseGate: PhaseGateResult = { canAdvance: false, blockerCount: 0, blockers: [], readyCount: 0, totalRequired: 0 };
  @Input() viewingPhaseGate: PhaseGateResult = { canAdvance: false, blockerCount: 0, blockers: [], readyCount: 0, totalRequired: 0 };

  @Input() isUploadingDoc = false;
  @Input() uploadingSlotKey: string | null = null;
  @Input() verifyingDocId: number | null = null;
  @Input() isUpdatingProduct = false;

  @Output() selectShipment = new EventEmitter<number>();
  @Output() toggleManual = new EventEmitter<{ phase: number; key: string; checked: boolean }>();
  @Output() milestoneAction = new EventEmitter<NonDocMilestone>();
  @Output() triggerUpload = new EventEmitter<{ slotKey: string; event?: Event }>();
  @Output() dropFile = new EventEmitter<{ event: DragEvent; slotKey: string }>();
  @Output() verifyUpload = new EventEmitter<any>();
  @Output() viewUpload = new EventEmitter<any>();
  @Output() finalizeGenerated = new EventEmitter<number>();
  @Output() openStudioDoc = new EventEmitter<string>();
  @Output() downloadGenerated = new EventEmitter<any>();
  @Output() assignLegacy = new EventEmitter<WorkspaceDocCard>();
  @Output() openCollectingBank = new EventEmitter<void>();
  @Output() openHelp = new EventEmitter<void>();
  @Output() advanceStage = new EventEmitter<number>();
  @Output() revertStage = new EventEmitter<number>();
  @Output() addCustomSlot = new EventEmitter<string>();
  @Output() removeCustomSlot = new EventEmitter<string>();
  @Output() dismissAdvisory = new EventEmitter<string>();

  dragOverKey: string | null = null;
  expandedWhyKey: string | null = null;
  showOptionalDrawer = true;
  showAllUploadsDrawer = false;
  showWtoDrawer = false;
  showCustomPicker = false;
  customSlotSearch = '';
  pickerTypeFilter: 'all' | 'generated' | 'upload' = 'all';
  showRevertConfirm = false;

  private filterCatalogByQuery(sourceType?: 'generated' | 'upload'): OptionalCatalogOption[] {
    const q = (this.customSlotSearch || '').trim().toLowerCase();
    return (this.availableOptionalCatalog || []).filter(o => {
      if (sourceType && o.source_type !== sourceType) return false;
      if (!q) return true;
      return (
        (o.name || '').toLowerCase().includes(q) ||
        (o.description || '').toLowerCase().includes(q) ||
        (o.key || '').toLowerCase().includes(q)
      );
    });
  }

  get filteredCustomCatalog(): OptionalCatalogOption[] {
    const typeFilter = this.pickerTypeFilter === 'all' ? undefined : this.pickerTypeFilter;
    return this.filterCatalogByQuery(typeFilter);
  }

  get generatedCatalogItems(): OptionalCatalogOption[] {
    if (this.pickerTypeFilter === 'upload') return [];
    return this.filterCatalogByQuery('generated');
  }

  get uploadCatalogItems(): OptionalCatalogOption[] {
    if (this.pickerTypeFilter === 'generated') return [];
    return this.filterCatalogByQuery('upload');
  }

  get generatedCatalogCount(): number {
    return this.filterCatalogByQuery('generated').length;
  }

  get uploadCatalogCount(): number {
    return this.filterCatalogByQuery('upload').length;
  }

  trackByCatalogKey(_idx: number, item: OptionalCatalogOption): string {
    return item.key;
  }

  isBuyerCustomSlot(key: string): boolean {
    const clean = (key || '').trim().toLowerCase();
    return !!clean && (this.customDocSlots || []).some(s => (s || '').trim().toLowerCase() === clean);
  }

  get addedCustomSlotChips(): { key: string; label: string; phase?: number }[] {
    const slots = this.customDocSlots || [];
    if (slots.length === 0) return [];
    const lookup = new Map<string, WorkspaceDocCard>();
    if (this.workspaceDocState) {
      for (const pg of this.workspaceDocState.master_phases || []) {
        for (const c of pg.docs || []) lookup.set(c.key.toLowerCase(), c);
      }
      for (const v of this.workspaceDocState.shipment_vaults || []) {
        for (const pg of v.phases || []) {
          for (const c of pg.docs || []) lookup.set(c.key.toLowerCase(), c);
        }
      }
    }
    return slots.map(key => {
      const card = lookup.get((key || '').toLowerCase());
      return {
        key,
        label: card?.name || key.replace(/_/g, ' '),
        phase: card?.phase
      };
    });
  }

  get activePipelineStage(): number {
    return this.product?.pipeline_stage || 1;
  }

  get canActOnViewedPhase(): boolean {
    return this.viewingStageId <= this.activePipelineStage;
  }

  get nextStageShortName(): string {
    return this.viewingStageId >= 7 ? 'Close Deal' : (this.phaseLabels[this.viewingStageId + 1] || 'Next Stage');
  }

  get prevStageShortName(): string {
    return this.phaseLabels[Math.max(1, this.activePipelineStage - 1)] || 'Previous Stage';
  }

  toggleWhy(key: string): void {
    this.expandedWhyKey = this.expandedWhyKey === key ? null : key;
  }

  onConfirmRevert(): void {
    this.showRevertConfirm = false;
    this.revertStage.emit(this.activePipelineStage - 1);
  }

  isStepUploading(step: UnifiedChecklistStep): boolean {
    if (!this.isUploadingDoc || !this.uploadingSlotKey) return false;
    const slot = step.dragDropSlotKey || step.docCard?.key || step.complianceSlotKey || '';
    return !!slot && slot.toLowerCase() === this.uploadingSlotKey.toLowerCase();
  }

  isStepVerifying(step: UnifiedChecklistStep): boolean {
    return !!(this.isUpdatingProduct && this.verifyingDocId && step.docCard?.vault_doc?.id === this.verifyingDocId);
  }

  onPrimaryStepAction(step: UnifiedChecklistStep, event?: Event): void {
    if (!this.canActOnViewedPhase && step.status !== 'complete') return;

    if (step.kind === 'task' && step.milestone) {
      const m = step.milestone;
      if (m.key === 'tt_direct_confirm') {
        const card = step.docCard;
        if (!m.isMet && card?.vault_doc && !card.vault_doc.is_verified) {
          this.verifyUpload.emit(card.vault_doc);
        } else if (!m.isMet) {
          this.triggerUpload.emit({ slotKey: step.dragDropSlotKey || 'tt_receipt', event });
        } else if (card?.vault_doc?.file_path) {
          this.viewUpload.emit(card.vault_doc);
        }
        return;
      }
      if (m.isManual && m.manualKey) {
        this.toggleManual.emit({ phase: this.viewingStageId, key: m.manualKey, checked: !m.isMet });
        return;
      }
      if (m.actionType === 'edit_collecting_bank') {
        this.openCollectingBank.emit();
        return;
      }
      if (!m.isMet) {
        this.milestoneAction.emit(m);
      }
      return;
    }

    if (step.complianceSlotKey) {
      if (step.complianceSourceType === 'upload') {
        this.triggerUpload.emit({ slotKey: step.complianceSlotKey, event });
      } else {
        this.openStudioDoc.emit(step.complianceDocType || '');
      }
      return;
    }

    const card = step.docCard;
    if (!card) return;
    this.executeCardPrimary(card, step.status, event);
  }

  onSecondaryStepAction(step: UnifiedChecklistStep, event?: Event): void {
    if (step.kind === 'task' && step.milestone) {
      const m = step.milestone;
      if (m.key === 'tt_direct_confirm') {
        const card = step.docCard;
        if (step.status === 'missing') {
          this.milestoneAction.emit(m);
        } else if (step.status === 'pending' && card?.vault_doc?.file_path) {
          this.viewUpload.emit(card.vault_doc);
        } else if (step.status === 'complete' && card) {
          this.triggerUpload.emit({ slotKey: card.key, event });
        }
        return;
      }
      if (step.canUndo && m.manualKey) {
        this.toggleManual.emit({ phase: this.viewingStageId, key: m.manualKey, checked: false });
      }
      return;
    }

    const card = step.docCard;
    if (!card) return;

    if (card.source_type === 'upload') {
      if (step.status === 'missing' && card.legacy_vault_doc) {
        this.assignLegacy.emit(card);
      } else if (step.status === 'pending' && card.vault_doc?.file_path) {
        this.viewUpload.emit(card.vault_doc);
      } else {
        this.triggerUpload.emit({ slotKey: card.key, event });
      }
      return;
    }

    if (card.source_type === 'generated') {
      if (step.status === 'missing' && card.legacy_generated_doc) {
        this.assignLegacy.emit(card);
      } else {
        this.openStudioDoc.emit(card.doc_type || '');
      }
    }
  }

  executeCardPrimary(card: WorkspaceDocCard, status?: string, event?: Event): void {
    const resolvedStatus = status || (card.vault_doc?.is_verified || ['final', 'finalized', 'sent'].includes((card.generated_doc?.status || card.status || '').toLowerCase())
      ? 'complete'
      : ((card.vault_doc || card.generated_doc) ? 'pending' : 'missing'));

    if (card.source_type === 'upload') {
      if (resolvedStatus === 'missing') {
        this.triggerUpload.emit({ slotKey: card.key, event });
      } else if (resolvedStatus === 'pending' && card.vault_doc) {
        this.verifyUpload.emit(card.vault_doc);
      } else if (card.vault_doc?.file_path) {
        this.viewUpload.emit(card.vault_doc);
      } else {
        this.triggerUpload.emit({ slotKey: card.key, event });
      }
      return;
    }

    if (resolvedStatus === 'missing') {
      this.openStudioDoc.emit(card.doc_type || '');
    } else if (resolvedStatus === 'pending' && card.generated_doc) {
      this.finalizeGenerated.emit(card.generated_doc.id);
    } else if (card.generated_doc) {
      this.downloadGenerated.emit(card.generated_doc);
    }
  }

  onDragOver(event: DragEvent, key?: string): void {
    if (!key) return;
    event.preventDefault();
    event.stopPropagation();
    this.dragOverKey = key;
  }

  onDragLeave(event: DragEvent, key?: string): void {
    if (!key) return;
    event.preventDefault();
    event.stopPropagation();
    if (this.dragOverKey === key) this.dragOverKey = null;
  }

  onDrop(event: DragEvent, key?: string): void {
    if (!key) return;
    event.preventDefault();
    event.stopPropagation();
    this.dragOverKey = null;
    this.dropFile.emit({ event, slotKey: key });
  }

  getSafeWtoUrl(adv: ComplianceAdvisory): string {
    return resolveWtoNoticeUrl(adv.notice_url, adv.document_symbol);
  }

  get sortedAdvisoryViews(): WtoNoticeView[] {
    const originRaw = this.product?.origin_country || '';
    const destRaw = this.product?.destination_country || '';
    return sortAndDedupeAdvisories(this.advisories)
      .map(adv => classifyWtoAdvisory(adv, originRaw, destRaw))
      .sort((a, b) => Number(a.isOtherOrigin) - Number(b.isOtherOrigin) || b.publishedMs - a.publishedMs);
  }

  getWtoScopeLabel(view: WtoNoticeView): string {
    if (view.scope === 'match') return `Applies to ${view.affectedCountries.join(', ')}`;
    if (view.scope === 'other_origin') return `Other Origin: ${view.affectedCountries.join(', ')}`;
    return 'General Rule';
  }

  trackByKey(_idx: number, item: { key: string }): string {
    return item.key;
  }
}
