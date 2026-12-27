import { Injectable, computed, signal } from '@angular/core';
import { ComplianceMatrix, ComplianceRule } from '../../../core/models/compliance-rule.interface';
import { DocumentDescriptor } from '../../../core/models/document-catalog.interface';
import { ComplianceAdvisory, OptionalCatalogOption, WorkspaceDocCard, WorkspaceDocumentState } from '../../../core/models/document-workspace.models';
import { DealHealthAnalysis, HealthCriterionItem, LeadProduct } from '../../../core/models/lead-product.interface';
import { Lead } from '../../../core/models/lead.interface';
import { Shipment } from '../../../core/services/shipment';
import {
  computeCombinedProgress,
  computePhaseDots
} from '../../../core/utils/document-index.util';
import {
  DocViewMode,
  StageChecklistProjection,
  WorkflowTriageFilter,
  WorkspaceTab,
  bucketDocsByTriage,
  buildStageChecklistProjection,
  buildWorkspaceSnapshotIndex,
  deriveNonDocMilestones,
  evaluatePhaseGate,
  filterVisiblePhaseCards
} from './deal-workspace-gate.util';

/**
 * Component-scoped Signal Store for Deal Workspace.
 * Pre-computes O(1) lookup maps, O(N) triage buckets, phase dots, and advance gates
 * so templates never execute expensive linear scans during change detection.
 */
@Injectable()
export class DealWorkspaceStore {
  readonly lead = signal<Lead | null>(null);
  readonly product = signal<LeadProduct | null>(null);
  readonly firmProfile = signal<any>(null);
  readonly activeShipment = signal<Shipment | null>(null);
  readonly workspaceDocState = signal<WorkspaceDocumentState | null>(null);
  readonly catalogAliasMap = signal<Map<string, DocumentDescriptor>>(new Map());
  readonly complianceMatrix = signal<ComplianceMatrix | null>(null);
  readonly complianceStatus = signal<any>(null);
  readonly complianceRule = signal<ComplianceRule | null>(null);
  readonly manualConfirmations = signal<string[]>([]);
  readonly healthAnalysis = signal<DealHealthAnalysis | null>(null);
  readonly healthBreakdown = signal<HealthCriterionItem[]>([]);

  readonly failingHealthItems = computed<HealthCriterionItem[]>(() =>
    this.healthBreakdown().filter(item => !item.met)
  );

  readonly passingHealthItems = computed<HealthCriterionItem[]>(() =>
    this.healthBreakdown().filter(item => item.met)
  );

  readonly selectedShipmentId = signal<number | null>(null);
  readonly viewingStageId = signal<number>(1);
  readonly selectedDocTabPhase = signal<number>(1);
  readonly activeTab = signal<WorkspaceTab>('workflow');
  readonly triageFilter = signal<WorkflowTriageFilter>('action');
  readonly docViewMode = signal<DocViewMode>('list');
  readonly inspectedKey = signal<string | null>(null);

  /** O(1) lookup maps built once per document/shipment hydration. */
  readonly snapshotIndex = computed(() =>
    buildWorkspaceSnapshotIndex(
      this.workspaceDocState(),
      this.catalogAliasMap(),
      this.selectedShipmentId()
    )
  );

  readonly globalProgress = computed(() =>
    computeCombinedProgress(this.workspaceDocState(), this.selectedShipmentId())
  );

  readonly phaseTabDots = computed(() => {
    const stage = this.product()?.pipeline_stage || 1;
    return computePhaseDots(this.workspaceDocState(), stage, this.selectedShipmentId());
  });

  readonly visibleDocsForSelectedTab = computed<WorkspaceDocCard[]>(() => {
    const tabPhase = this.selectedDocTabPhase();
    const index = this.snapshotIndex();
    const rawDocs = tabPhase === 0
      ? index.allUploadCards
      : (index.phasesById.get(tabPhase)?.docs || []);
    return filterVisiblePhaseCards(
      rawDocs,
      this.product(),
      this.activeShipment()?.transport_mode,
      this.firmProfile()?.firm_country
    );
  });

  /** Single-pass O(N) triage buckets for Action Needed, Mandatory, Ready, Optional. */
  readonly docBuckets = computed(() =>
    bucketDocsByTriage(this.visibleDocsForSelectedTab())
  );

  readonly filteredDocs = computed<WorkspaceDocCard[]>(() => {
    const filter = this.triageFilter();
    const buckets = this.docBuckets();
    if (filter === 'action') return buckets.action;
    if (filter === 'ready') return buckets.ready;
    if (filter === 'optional') return buckets.optional;
    return buckets.allMandatory;
  });

  readonly nonDocMilestones = computed(() =>
    deriveNonDocMilestones(
      this.viewingStageId(),
      this.product(),
      this.snapshotIndex(),
      this.manualConfirmations(),
      this.firmProfile()?.firm_country
    )
  );

  /** Gate state for the currently active pipeline phase (controls Advance button). */
  readonly activePhaseGate = computed(() => {
    const prod = this.product();
    const activeStage = prod?.pipeline_stage || 1;
    return evaluatePhaseGate(
      activeStage,
      prod,
      this.snapshotIndex(),
      this.complianceMatrix(),
      this.manualConfirmations(),
      this.firmProfile()?.firm_country,
      this.activeShipment()?.transport_mode
    );
  });

  /** Gate & blocker summary for whichever phase tab the user is inspecting. */
  readonly viewingPhaseGate = computed(() =>
    evaluatePhaseGate(
      this.viewingStageId(),
      this.product(),
      this.snapshotIndex(),
      this.complianceMatrix(),
      this.manualConfirmations(),
      this.firmProfile()?.firm_country,
      this.activeShipment()?.transport_mode
    )
  );

  /** Single-pass O(M + N) guided checklist for the selected stage (SSOT parity with active/viewing gate). */
  readonly stageChecklist = computed<StageChecklistProjection>(() =>
    buildStageChecklistProjection(
      this.viewingStageId(),
      this.product(),
      this.snapshotIndex(),
      this.complianceMatrix(),
      this.manualConfirmations(),
      this.firmProfile()?.firm_country,
      this.activeShipment()?.transport_mode
    )
  );

  /** All uploaded/uploadable cards across stages for quick cross-stage lookup in optional drawer. */
  readonly allVaultUploadCards = computed<WorkspaceDocCard[]>(() =>
    filterVisiblePhaseCards(
      this.snapshotIndex().allUploadCards,
      this.product(),
      this.activeShipment()?.transport_mode,
      this.firmProfile()?.firm_country
    )
  );

  /** Non-blocking live WTO ePing advisories filtered by per-deal dismissed IDs. */
  readonly visibleAdvisories = computed<ComplianceAdvisory[]>(() => {
    const state = this.workspaceDocState();
    if (!state?.advisories?.length) return [];
    const dismissed = new Set(state.dismissed_advisory_ids || []);
    return state.advisories.filter(a => !dismissed.has(a.id));
  });

  /** True while a cold live WTO ePing fetch is still warming in the background. */
  readonly advisoriesPending = computed<boolean>(() =>
    Boolean(this.workspaceDocState()?.advisories_pending)
  );

  /** Extra optional catalog slots available to attach via "+ Add Buyer / LC Certificate". */
  readonly availableOptionalCatalog = computed<OptionalCatalogOption[]>(() =>
    this.workspaceDocState()?.available_optional_catalog || []
  );

  /** Active card selected in the Side-Peek Inspector, defaulting to first actionable doc. */
  readonly inspectedDocCard = computed<WorkspaceDocCard | null>(() => {
    const key = this.inspectedKey()?.toLowerCase();
    const index = this.snapshotIndex();
    if (key) {
      const hit = index.cardsBySlotKey.get(key) || index.cardsByDocType.get(key);
      if (hit) return hit;
    }
    const buckets = this.docBuckets();
    return buckets.action[0] || buckets.allMandatory[0] || buckets.optional[0] || null;
  });

  readonly totalDealValue = computed(() => {
    const p = this.product();
    return (p?.target_price || 0) * (p?.estimated_qty || 0);
  });

  readonly verifiedDocumentCount = computed(() => {
    const prod = this.product();
    if (!prod?.documents?.length) return 0;
    let count = 0;
    for (const d of prod.documents) {
      if (d.product_id === prod.id && d.is_verified === true) count++;
    }
    return count;
  });

  /** Forces Angular Signals to re-evaluate after in-place product mutations. */
  touchProduct(next?: LeadProduct | null): void {
    const target = next ?? this.product();
    this.product.set(target ? { ...target } : null);
  }

  touchWorkspaceState(next?: WorkspaceDocumentState | null): void {
    const target = next ?? this.workspaceDocState();
    this.workspaceDocState.set(target ? { ...target } : null);
  }
}
