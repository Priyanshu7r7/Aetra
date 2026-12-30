import {
  ApplicationRef,
  ChangeDetectorRef,
  Component,
  ElementRef,
  HostListener,
  NgZone,
  OnDestroy,
  OnInit,
  ViewChild,
  inject
} from '@angular/core';
import { CommonModule, Location } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterModule } from '@angular/router';
import { EMPTY, Subject, Subscription } from 'rxjs';
import { debounceTime, distinctUntilChanged, finalize, map, switchMap } from 'rxjs/operators';
import { buildDealDocumentsRoute, buildDealRoute, buildLeadRoute } from '../../core/utils/route.util';

import { ApiService } from '../../core/services/api.service';
import { AuthService } from '../../core/services/auth.service';
import { DocumentCatalogService } from '../../core/services/document-catalog.service';
import { DocumentWorkspaceStateService } from '../../core/services/document-workspace-state.service';
import { GlobalRemindersService } from '../../core/services/global-reminders.service';
import { ConfirmService } from '../../shared/components/confirm-modal/confirm.service';
import { Shipment, ShipmentService } from '../../core/services/shipment';
import { ShortcutService } from '../../core/services/shortcut.service';
import { ToastService } from '../../core/services/toast.service';
import { COUNTRIES } from '../../core/constants/countries.constants';
import { PIPELINE_STAGES } from '../../core/constants/pipeline.constants';
import { DocumentRequirement } from '../../core/models/compliance-rule.interface';
import { WorkspaceDocCard } from '../../core/models/document-workspace.models';
import { DealHealthAnalysis, HealthCriterionItem, LeadProduct } from '../../core/models/lead-product.interface';
import { LeadNoteEntry, LEAD_NOTE_CATEGORY_META } from '../../core/models/lead-note.interface';
import { ProductDocument } from '../../core/models/product-document.interface';
import { SanctionsScreeningLog } from '../../core/models/sanctions-screening-log.interface';
import {
  buildCatalogAliasMap,
  resolveActiveShipmentVault,
  resolveCanonicalSlotKey
} from '../../core/utils/document-index.util';

import { DealWorkspaceStore } from './state/deal-workspace.store';
import { DealPnlFacade, PNL_CURRENCIES } from './state/deal-pnl.facade';
import { NonDocMilestone, WorkspaceTab } from './state/deal-workspace-gate.util';

import { DealHeaderComponent } from './components/deal-header/deal-header.component';
import { BentoTelemetryStripComponent } from './components/bento-telemetry-strip/bento-telemetry-strip.component';
import { PhasePaymentControlsComponent } from './components/phase-payment-controls/phase-payment-controls.component';
import { WorkflowExecutionPaneComponent } from './components/workflow-execution-pane/workflow-execution-pane.component';
import { CargoTrackingWorkspaceComponent } from './components/cargo-tracking-workspace/cargo-tracking-workspace.component';
import { ComplianceWorkspaceComponent } from './components/compliance-workspace/compliance-workspace.component';
import { FinancialsWorkspaceComponent } from './components/financials-workspace/financials-workspace.component';
import { ActivityNotesWorkspaceComponent } from './components/activity-notes-workspace/activity-notes-workspace.component';
import { CommandCategory, CommandPaletteComponent } from './components/command-palette/command-palette.component';
import { ContextualHelpDrawerComponent } from './components/contextual-help-drawer/contextual-help-drawer.component';
import { ProductIntelligenceModalComponent } from './components/product-intelligence-modal/product-intelligence-modal.component';
import { MatchIntelligenceCardComponent } from '../../shared/components/match-intelligence-card/match-intelligence-card.component';
import { ComplianceOverrideModalComponent } from '../../shared/components/compliance-override-modal/compliance-override-modal.component';
import { EditDealModalComponent } from '../lead-detail/components/edit-deal-modal/edit-deal-modal.component';
import { ReassignOwnerModalComponent } from './components/reassign-owner-modal/reassign-owner-modal.component';
import { ReassignDealResponse } from '../../core/services/access-control.service';
import { NormalizeInputDirective } from '../../shared/directives/normalize-input.directive';
import {
  cleanSingleLine,
  normalizeCompactCode,
  normalizeEntityTitle,
  normalizeSentence,
  normalizeSmartTitle
} from '../../core/utils/text-normalize.util';

@Component({
  selector: 'app-deal-workspace',
  standalone: true,
  providers: [DealWorkspaceStore, DealPnlFacade],
  imports: [
    CommonModule,
    FormsModule,
    RouterModule,
    DealHeaderComponent,
    BentoTelemetryStripComponent,
    PhasePaymentControlsComponent,
    WorkflowExecutionPaneComponent,
    CargoTrackingWorkspaceComponent,
    ComplianceWorkspaceComponent,
    FinancialsWorkspaceComponent,
    ActivityNotesWorkspaceComponent,
    CommandPaletteComponent,
    ContextualHelpDrawerComponent,
    ProductIntelligenceModalComponent,
    MatchIntelligenceCardComponent,
    ComplianceOverrideModalComponent,
    EditDealModalComponent,
    ReassignOwnerModalComponent,
    NormalizeInputDirective
  ],
  templateUrl: './deal-workspace.component.html',
  styleUrls: ['./deal-workspace.css']
})
export class DealWorkspaceComponent implements OnInit, OnDestroy {
  readonly store = inject(DealWorkspaceStore);
  readonly pnl = inject(DealPnlFacade);

  private route = inject(ActivatedRoute);
  private router = inject(Router);
  private location = inject(Location);
  private api = inject(ApiService);
  private catalogService = inject(DocumentCatalogService);
  private workspaceStateSvc = inject(DocumentWorkspaceStateService);
  private shipmentService = inject(ShipmentService);
  private shortcutService = inject(ShortcutService);
  private confirmSvc = inject(ConfirmService);
  private toast = inject(ToastService);
  private authService = inject(AuthService);
  private cdr = inject(ChangeDetectorRef);
  private zone = inject(NgZone);
  private appRef = inject(ApplicationRef);

  @ViewChild('activityNotesRef') activityNotesRef?: ActivityNotesWorkspaceComponent;
  @ViewChild('globalDocUploadInput') globalDocUploadInput?: ElementRef<HTMLInputElement>;

  leadId!: number;
  dealId!: number;
  firmProfile: any = null;
  loading = true;
  errorMessage = '';

  linkBlNumber = '';
  isLinkingShipment = false;
  isUpdatingProduct = false;
  isUploadingDoc = false;
  uploadingSlotKey: string | null = null;
  verifyingDocId: number | null = null;
  currentUploadSlot: string | null = null;
  isSettingPayment = false;
  showPaymentConfirm = false;

  originFullName = '';
  destinationFullName = '';
  complianceMessage = '';
  highlightedAdvisorySymbol = '';
  isFetchingCompliance = false;
  isScreening = false;
  isRefreshingNews = false;
  isAcknowledgingFlag = false;
  isViewingCompliancePdf = false;
  isDownloadingCompliancePdf = false;

  showHealthPanel = false;
  showPassingHealth = false;
  isCommandPaletteOpen = false;
  isHelpDrawerOpen = false;
  showProductIntelligence = false;
  isEditDealModalOpen = false;
  isReassignModalOpen = false;

  get canReassignDeal(): boolean {
    const role = (this.authService.getUserRole() || '').toLowerCase();
    return role === 'firm_owner' || role === 'manager' || role === 'super_admin';
  }
  showMatchIntelligenceModal = false;
  selectedScreeningLog: SanctionsScreeningLog | null = null;
  showOverrideModal = false;
  overrideLog: SanctionsScreeningLog | null = null;

  showSharePopup = false;
  shareUrl = '';
  isGeneratingToken = false;
  showDataPackModal = false;
  dataPackUrl = '';

  isCollectingBankModalOpen = false;
  pinnedBuyerNotes: LeadNoteEntry[] = [];
  hideBuyerPlaybookBanner = false;
  isSavingCollectingBank = false;
  collectingBankForm = {
    bank_name: '',
    bank_swift: '',
    collecting_bank_branch: '',
    collecting_bank_address: '',
    payment_tenor: ''
  };

  dealNotes = '';
  dealNotesSavingStatus: 'idle' | 'saving' | 'saved' | 'error' = 'idle';
  private notesSubject = new Subject<string>();

  commandCategories: CommandCategory[] = [];
  readonly reminders = inject(GlobalRemindersService);
  private reminderChangesSub?: Subscription;
  private routeLoadSub?: Subscription;
  private shortcutsSub?: Subscription;
  private notesSub?: Subscription;
  private firmProfileSub?: Subscription;
  private catalogSub?: Subscription;
  private queryParamSub?: Subscription;
  private syncScheduled = false;
  private isDestroyed = false;
  private advisoryRetryTimer: ReturnType<typeof setTimeout> | null = null;
  private advisoryRetryAttempt = 0;
  private static readonly ADVISORY_RETRY_DELAYS_MS = [1500, 2500, 4000];
  readonly pipelineStages = PIPELINE_STAGES;
  readonly costCurrencies = PNL_CURRENCIES;

  readonly PHASE_LABELS: Record<number, string> = {
    1: 'Quote & PI',
    2: 'Payment Setup',
    3: 'Prepare Goods',
    4: 'Customs',
    5: 'Shipped',
    6: 'Final Docs',
    7: 'Paid'
  };

  readonly PHASE_DESCRIPTIONS: Record<number, string> = {
    1: 'Agree on price and terms, then create and approve your official Proforma Invoice.',
    2: 'Choose how your buyer pays: advance wire transfer, Letter of Credit (LC), or bank collection.',
    3: 'Finish packing your goods, prepare packing lists, and send instructions to your freight forwarder.',
    4: 'Your customs broker files export clearance. Upload and verify the approved customs document.',
    5: 'Check your shipping draft carefully, then upload and verify the final Bill of Lading.',
    6: 'Create the Commercial Invoice with shipment details and collect final stamped certificates.',
    7: 'Confirm buyer payment landed in your bank and authorize cargo release.'
  };

  readonly ADVANCE_LABELS: Record<number, string> = {
    1: 'Move to Payment Setup →',
    2: 'Move to Prepare Goods →',
    3: 'Move to Customs →',
    4: 'Move to Shipped →',
    5: 'Move to Final Docs →',
    6: 'Move to Paid →',
    7: 'Finish & Close Deal →'
  };

  get dealAttentionAlerts() {
    if (!this.dealId) return [];
    return this.reminders
      .liveAlerts()
      .filter((a) => a.product_id === this.dealId && a.urgency.tier !== 'CALM' && a.urgency.tier !== 'DONE');
  }

  get mostUrgentDealAlert() {
    return this.dealAttentionAlerts[0] || null;
  }

  get dealHasOverdueReminder(): boolean {
    return this.dealAttentionAlerts.some((a) => a.urgency.tier === 'OVERDUE' || a.urgency.tier === 'CRITICAL');
  }

  get canEditPaymentTerms(): boolean {
    const role = (this.authService.getUserRole() || '').toLowerCase();
    return !role || role === 'firm_owner' || role === 'super_admin' || role === 'admin' || role === 'individual';
  }

  get activeVaultSummary(): any {
    return resolveActiveShipmentVault(this.store.workspaceDocState(), this.store.selectedShipmentId());
  }

  get activeBlNumberDisplay(): string | null {
    const ship = this.store.activeShipment();
    const vaultShip = this.activeVaultSummary?.shipment;
    return ship?.bl_number || vaultShip?.bl_awb_number || (this.store.product() as any)?.bl_number || null;
  }

  get phaseCompletionDatesMap(): Record<number, string | null> {
    const map: Record<number, string | null> = {};
    const prod = this.store.product();
    const history = prod?.stage_history;
    if (!prod || !history?.length) return map;
    for (let id = 1; id <= 7; id++) {
      if ((prod.pipeline_stage || 1) > id) {
        const entry = history.find((h: any) => h.stage_id === id + 1);
        if (entry?.created_at) {
          map[id] = new Date(entry.created_at).toLocaleDateString('en-IN', { day: 'numeric', month: 'short' });
        }
      }
    }
    return map;
  }

  @HostListener('window:keydown.control.shift.l', ['$event'])
  @HostListener('window:keydown.meta.shift.l', ['$event'])
  handleQuickLogShortcut(event: any): void {
    event.preventDefault();
    this.setActiveTab('activity');
    setTimeout(() => {
      const el = document.getElementById('activitySummaryTextarea') as HTMLTextAreaElement;
      if (el) el.focus();
    }, 80);
  }

  @HostListener('window:keydown.control.k', ['$event'])
  @HostListener('window:keydown.meta.k', ['$event'])
  handleCommandPaletteShortcut(event: any): void {
    event.preventDefault();
    this.initCommandPalette();
    this.isCommandPaletteOpen = !this.isCommandPaletteOpen;
  }

  ngOnInit(): void {
    // Warm firm profile & unified doc catalog immediately in parallel (cached in service)
    this.firmProfileSub = this.api.getFirmProfile().subscribe({
      next: fp => {
        this.firmProfile = fp;
        this.store.firmProfile.set(fp);
        if (this.store.product()) {
          this.pnl.calculate(this.store.product(), this.firmProfile, () => this.syncView());
        }
      },
      error: e => console.error('Could not load firm profile', e)
    });
    this.catalogSub = this.catalogService.getUnifiedCatalog().subscribe({
      next: docs => this.store.catalogAliasMap.set(buildCatalogAliasMap(docs))
    });

    this.routeLoadSub = this.route.paramMap.pipe(
      map(params => ({
        leadRef: params.get('id') || '',
        dealRef: params.get('dealId') || ''
      })),
      distinctUntilChanged((a, b) => a.leadRef === b.leadRef && a.dealRef === b.dealRef),
      switchMap(({ leadRef, dealRef }) => {
        if (!leadRef || !dealRef) return EMPTY;
        this.loading = true;
        this.errorMessage = '';
        this.syncView();
        return this.api.resolveDealRef(dealRef).pipe(
          map(res => ({ res, leadRef, dealRef }))
        );
      })
    ).subscribe({
      next: ({ res, leadRef, dealRef }) => {
        this.zone.run(() => {
          this.leadId = res.lead_id;
          this.dealId = res.deal_id;
          if (
            res.lead_public_id &&
            res.deal_public_id &&
            (leadRef !== res.lead_public_id || dealRef !== res.deal_public_id)
          ) {
            const canonicalUrl = this.router.serializeUrl(
              this.router.createUrlTree(
                buildDealRoute(res.lead_public_id, res.deal_public_id, this.router.url),
                { queryParams: this.route.snapshot.queryParams }
              )
            );
            this.location.replaceState(canonicalUrl);
          }
          this.fetchWorkspaceDetails();
        });
      },
      error: err => {
        this.zone.run(() => {
          this.loading = false;
          this.errorMessage = err?.status === 404
            ? 'Deal Workspace not found or access denied.'
            : 'Failed to resolve deal workspace. Is the server running?';
          this.syncView();
        });
      }
    });

    this.queryParamSub = this.route.queryParamMap.subscribe(q => {
      const requestedTab = q.get('tab') as WorkspaceTab | null;
      this.highlightedAdvisorySymbol = (q.get('alert') || '').trim();
      if (requestedTab && ['workflow', 'cargo', 'compliance', 'financials', 'activity'].includes(requestedTab)) {
        this.store.activeTab.set(requestedTab);
        this.syncView();
      }
    });

    this.reminderChangesSub = this.reminders.changes$.subscribe(() => {
      this.fetchHealth();
    });

    this.notesSub = this.notesSubject.pipe(debounceTime(1500), distinctUntilChanged()).subscribe(notes => {
      this.saveDealNotes(notes);
    });

    this.shortcutsSub = this.shortcutService.shortcuts$.subscribe(action => {
      if (action === 'SAVE' && this.pnl.editingCosts) this.saveCosts();
      if (action === 'CLOSE') this.pnl.editingCosts = false;
    });
  }

  ngOnDestroy(): void {
    this.isDestroyed = true;
    this.clearAdvisoryRetryTimer();
    this.routeLoadSub?.unsubscribe();
    this.queryParamSub?.unsubscribe();
    this.reminderChangesSub?.unsubscribe();
    this.shortcutsSub?.unsubscribe();
    this.notesSub?.unsubscribe();
    this.firmProfileSub?.unsubscribe();
    this.catalogSub?.unsubscribe();
  }

  private syncView(): void {
    if (this.isDestroyed) return;
    this.cdr.markForCheck();
    if (this.syncScheduled) return;
    this.syncScheduled = true;
    queueMicrotask(() => {
      this.syncScheduled = false;
      if (this.isDestroyed) return;
      try {
        this.cdr.detectChanges();
      } catch (_) {
        // Guard against re-entrant or destroyed view detection errors
      }
    });
  }

  fetchWorkspaceDetails(): void {
    this.loading = true;
    this.errorMessage = '';
    this.clearAdvisoryRetryTimer();

    // Clear stale signals when navigating between deals
    this.store.lead.set(null);
    this.store.product.set(null);
    this.store.workspaceDocState.set(null);
    this.store.complianceStatus.set(null);
    this.store.complianceMatrix.set(null);
    this.store.complianceRule.set(null);
    this.store.activeShipment.set(null);
    this.store.healthAnalysis.set(null);
    this.store.healthBreakdown.set([]);
    this.store.manualConfirmations.set([]);
    this.pnl.dealCosts = null;
    this.pinnedBuyerNotes = [];

    // Ensure cached firm profile is populated if missing
    if (!this.firmProfile) {
      this.api.getFirmProfile().subscribe({
        next: fp => {
          this.firmProfile = fp;
          this.store.firmProfile.set(fp);
        },
        error: e => console.error('Could not load firm profile', e)
      });
    }

    // Fire ALL deal/lead endpoints concurrently instead of serially waiting behind getLead()
    this.loadWorkspaceDocState();
    this.loadShipment(this.dealId);
    this.fetchHealth(this.dealId);
    this.preloadDealCosts(this.dealId);
    this.loadDealConfirmations(this.dealId);
    this.loadComplianceStatus(this.dealId);
    this.loadDealComplianceMatrix(this.dealId);
    this.loadBuyerPlaybookNotes();

    this.api.getLead(this.leadId).subscribe({
      next: lead => {
        this.zone.run(() => {
          if (!lead) {
            this.errorMessage = 'Empty lead data returned from server.';
            this.loading = false;
            return;
          }
          this.store.lead.set(lead);
          const prod = lead.products?.find(p => p.id === this.dealId) || null;
          if (!prod) {
            this.errorMessage = 'Deal Workspace could not be loaded.';
            this.loading = false;
            return;
          }
          if ((prod.pipeline_stage || 1) > 8) prod.pipeline_stage = 8;
          const preloadedHealth = this.store.healthAnalysis();
          if (preloadedHealth && typeof preloadedHealth.score === 'number') {
            prod.health_score = preloadedHealth.score;
          }
          const preloadedComp = this.store.complianceStatus();
          if (preloadedComp?.entities?.BUYER && preloadedComp?.overall_status) {
            prod.overall_compliance_status = preloadedComp.overall_status;
          }

          this.dealNotes = prod.deal_notes || '';
          this.store.product.set(prod);

          const stage = prod.pipeline_stage || 1;
          this.store.viewingStageId.set(stage);
          this.store.selectedDocTabPhase.set(stage <= 7 ? stage : 0);

          this.fetchComplianceRule();
          this.pnl.calculate(prod, this.firmProfile, () => this.syncView());

          this.loading = false;
          this.syncView();
        });
      },
      error: err => {
        this.zone.run(() => {
          this.errorMessage = err.status === 404
            ? 'Lead not found in the database.'
            : 'Failed to load workspace details. Is the server running?';
          this.loading = false;
          this.syncView();
        });
      }
    });
  }

  loadBuyerPlaybookNotes(): void {
    if (!this.leadId) return;
    this.api.getBuyerNotes(this.leadId).subscribe({
      next: notes => {
        this.zone.run(() => {
          this.pinnedBuyerNotes = (Array.isArray(notes) ? notes : []).filter(n => n.is_pinned);
          this.syncView();
        });
      },
      error: () => {}
    });
  }

  buyerPlaybookCategoryLabel(cat: string): string {
    return LEAD_NOTE_CATEGORY_META[(cat as keyof typeof LEAD_NOTE_CATEGORY_META) || 'GENERAL']?.label || 'Rule';
  }

  openBuyerPlaybookPage(): void {
    const leadRef = this.store.lead()?.public_id || this.leadId;
    this.router.navigate(buildLeadRoute(leadRef, this.router.url));
  }

  loadWorkspaceDocState(): void {
    if (!this.dealId) return;
    this.catalogService.getUnifiedCatalog().subscribe({
      next: docs => this.store.catalogAliasMap.set(buildCatalogAliasMap(docs))
    });
    this.workspaceStateSvc.getWorkspaceDocumentState(this.dealId).subscribe({
      next: state => {
        this.zone.run(() => {
          this.store.workspaceDocState.set(state);
          if (state?.has_shipments && state.shipment_vaults?.length) {
            const remembered = this.workspaceStateSvc.getSelectedShipmentId(this.dealId);
            const activeVault = resolveActiveShipmentVault(state, this.store.selectedShipmentId() || remembered);
            const shipId = activeVault?.shipment?.id ?? state.shipment_vaults[0].shipment.id;
            this.store.selectedShipmentId.set(shipId);
            if (shipId) this.workspaceStateSvc.setSelectedShipmentId(this.dealId, shipId);
          } else {
            this.store.selectedShipmentId.set(null);
          }
          if (state?.advisories_pending) {
            this.scheduleAdvisoryRefresh(this.dealId);
          } else {
            this.clearAdvisoryRetryTimer();
          }
          this.syncView();
        });
      },
      error: err => console.warn('Could not load unified workspace document state', err)
    });
  }

  private clearAdvisoryRetryTimer(): void {
    if (this.advisoryRetryTimer !== null) {
      clearTimeout(this.advisoryRetryTimer);
      this.advisoryRetryTimer = null;
    }
    this.advisoryRetryAttempt = 0;
  }

  private scheduleAdvisoryRefresh(expectedDealId: number): void {
    if (this.isDestroyed || this.advisoryRetryTimer !== null) return;
    const delays = DealWorkspaceComponent.ADVISORY_RETRY_DELAYS_MS;
    if (this.advisoryRetryAttempt >= delays.length) return;
    const delay = delays[this.advisoryRetryAttempt++];
    this.advisoryRetryTimer = setTimeout(() => {
      this.advisoryRetryTimer = null;
      if (this.isDestroyed || this.dealId !== expectedDealId) return;
      this.workspaceStateSvc.getWorkspaceDocumentState(expectedDealId).subscribe({
        next: state => {
          if (this.isDestroyed || this.dealId !== expectedDealId) return;
          this.zone.run(() => {
            this.store.workspaceDocState.set(state);
            if (state?.advisories_pending) {
              this.scheduleAdvisoryRefresh(expectedDealId);
            } else {
              this.clearAdvisoryRetryTimer();
            }
            this.syncView();
          });
        },
        error: () => {
          this.clearAdvisoryRetryTimer();
        }
      });
    }, delay);
  }

  setActiveTab(tab: WorkspaceTab): void {
    if (this.store.activeTab() === tab) {
      this.cdr.markForCheck();
      return;
    }
    this.store.activeTab.set(tab);
    this.syncView();
  }

  openNotesTab(): void {
    this.setActiveTab('activity');
    setTimeout(() => document.getElementById('notes-accordion')?.scrollIntoView({ behavior: 'smooth' }), 60);
  }

  selectStage(stageId: number): void {
    this.store.viewingStageId.set(stageId);
    if (stageId >= 1 && stageId <= 7) {
      this.store.selectedDocTabPhase.set(stageId);
    }
    this.syncView();
  }

  openClosedDealDocuments(): void {
    this.store.viewingStageId.set(7);
    this.store.selectedDocTabPhase.set(0);
    this.syncView();
  }

  onSelectWorkspaceShipment(shipmentId: number): void {
    this.store.selectedShipmentId.set(shipmentId);
    if (this.dealId) this.workspaceStateSvc.setSelectedShipmentId(this.dealId, shipmentId);
    this.syncView();
  }

  onManageCustomSlot(slotKey: string, action: 'add' | 'remove'): void {
    if (!this.dealId || !slotKey) return;
    this.workspaceStateSvc.manageCustomDocSlot(this.dealId, slotKey, action).subscribe({
      next: state => {
        this.zone.run(() => {
          this.store.workspaceDocState.set(state);
          this.toast.success(action === 'add' ? 'Added certificate to checklist' : 'Removed optional certificate');
          this.syncView();
        });
      },
      error: err => this.toast.error(err.error?.error || 'Could not update optional certificate')
    });
  }

  onDismissAdvisory(advisoryId: string): void {
    if (!this.dealId || !advisoryId) return;
    this.workspaceStateSvc.dismissAdvisory(this.dealId, advisoryId, true).subscribe({
      next: state => {
        this.zone.run(() => {
          this.store.workspaceDocState.set(state);
          this.toast.success('Notice dismissed for this deal');
          this.syncView();
        });
      },
      error: err => this.toast.error(err.error?.error || 'Could not dismiss notice')
    });
  }

  getDocForSlot(slotKey: string): ProductDocument | undefined {
    const clean = resolveCanonicalSlotKey(slotKey, this.store.catalogAliasMap()) || slotKey.toLowerCase();
    const card = this.store.snapshotIndex().cardsBySlotKey.get(clean) || this.store.snapshotIndex().cardsBySlotKey.get(slotKey.toLowerCase());
    return card?.vault_doc;
  }

  // ── Non-Doc Milestone Handlers ────────────────────────────────────────────
  loadDealConfirmations(targetDealId?: number): void {
    const id = targetDealId || this.store.product()?.id || this.dealId;
    if (!id) return;
    this.api.getDealConfirmations(id).subscribe({
      next: confs => {
        this.store.manualConfirmations.set((confs || []).map((c: any) => c.confirmation_key));
        this.syncView();
      },
      error: e => console.error('Failed to load deal confirmations', e)
    });
  }

  setManualConfirmation(phaseNumber: number, key: string, isChecked: boolean): void {
    const prod = this.store.product();
    if (!prod) return;
    const prev = this.store.manualConfirmations();
    if (isChecked) {
      if (!prev.includes(key)) this.store.manualConfirmations.set([...prev, key]);
      this.api.saveDealConfirmation(prod.id, phaseNumber, key).subscribe({
        error: () => this.toast.error('Failed to save confirmation')
      });
    } else {
      this.store.manualConfirmations.set(prev.filter(k => k !== key));
      this.api.deleteDealConfirmation(prod.id, key).subscribe({
        error: () => this.toast.error('Failed to remove confirmation')
      });
    }
    this.syncView();
  }

  handleMilestoneAction(item: NonDocMilestone): void {
    switch (item.actionType) {
      case 'finalize_pi': {
        const piCard = this.store.snapshotIndex().cardsByDocType.get('proformainvoice');
        if (piCard?.generated_doc?.id) this.finalizeDocById(piCard.generated_doc.id);
        break;
      }
      case 'select_payment':
        document.getElementById('payment-selector-node')?.scrollIntoView({ behavior: 'smooth', block: 'center' });
        break;
      case 'confirm_tt_direct':
        this.markTTReceivedDirectly();
        break;
      case 'mark_payment_received':
        this.showPaymentConfirm = true;
        break;
      case 'mark_export_declaration_filed':
        this.markExportDeclarationFiled();
        break;
      case 'authorize_telex':
        this.authorizeTelexRelease();
        break;
    }
  }

  // ── Document Upload, Verification & Generation Actions ───────────────────
  triggerDocUpload(slotKey: string, event?: Event): void {
    if (event) {
      event.preventDefault();
      event.stopPropagation();
    }
    this.currentUploadSlot = slotKey;
    if (this.globalDocUploadInput?.nativeElement) {
      this.globalDocUploadInput.nativeElement.value = '';
      this.globalDocUploadInput.nativeElement.click();
    }
  }

  onGlobalFileSelected(event: any): void {
    const file = event?.target?.files?.[0];
    if (file && this.currentUploadSlot) {
      this.uploadVaultDocument(file, this.currentUploadSlot);
    }
  }

  onDropFile(event: DragEvent, slotKey: string): void {
    const file = event?.dataTransfer?.files?.[0];
    if (file) this.uploadVaultDocument(file, slotKey);
  }

  uploadVaultDocument(eventOrFile: any, slotKey: string): void {
    const prod = this.store.product();
    if (!prod) return;
    const file = (eventOrFile instanceof File)
      ? eventOrFile
      : (eventOrFile?.target?.files?.[0] || eventOrFile?.dataTransfer?.files?.[0] || null);
    if (!file) return;

    if (file.size > 10 * 1024 * 1024) {
      this.toast.error('File exceeds maximum 10MB limit');
      return;
    }

    const aliasMap = this.store.catalogAliasMap();
    const canonicalSlot = resolveCanonicalSlotKey(slotKey, aliasMap) || slotKey;
    const card = this.store.snapshotIndex().cardsBySlotKey.get(canonicalSlot.toLowerCase());
    const desc = aliasMap.get(canonicalSlot.toLowerCase());
    const stage = card?.phase || desc?.phase || 1;
    const scope = card?.scope || desc?.scope || (stage <= 2 ? 'ORDER' : 'SHIPMENT');
    const targetShipmentId = scope === 'SHIPMENT'
      ? (this.store.selectedShipmentId() || this.store.workspaceDocState()?.shipment_vaults?.[0]?.shipment?.id || null)
      : null;

    this.isUploadingDoc = true;
    this.uploadingSlotKey = canonicalSlot;
    this.syncView();

    const resetUi = () => {
      this.isUploadingDoc = false;
      this.uploadingSlotKey = null;
      this.currentUploadSlot = null;
      if (this.globalDocUploadInput?.nativeElement) this.globalDocUploadInput.nativeElement.value = '';
    };

    this.workspaceStateSvc.uploadSlotDocument(prod.id, canonicalSlot, stage, file, scope, targetShipmentId).pipe(
      finalize(() => this.zone.run(() => { resetUi(); this.syncView(); }))
    ).subscribe({
      next: doc => {
        this.zone.run(() => {
          resetUi();
          prod.documents = [doc, ...(prod.documents || []).filter(d => d.id !== doc.id)];
          this.store.touchProduct(prod);
          this.patchUploadedDocInState(slotKey, canonicalSlot, doc, targetShipmentId);
          this.fetchHealth();
          this.loadWorkspaceDocState();
          this.toast.success(`Document uploaded: ${doc.file_name || doc.doc_slot || 'Success'}`);
        });
      },
      error: err => {
        this.zone.run(() => {
          resetUi();
          this.syncView();
          this.toast.error(err.error?.error || 'Upload failed — file must be PDF, PNG, or JPG under 10MB');
        });
      }
    });
  }

  private patchUploadedDocInState(slotKey: string, canonicalSlot: string, doc: ProductDocument, shipmentId: number | null): void {
    const state = this.store.workspaceDocState();
    if (!state || !doc) return;
    const status = doc.is_verified ? 'verified' : 'uploaded';
    const apply = (groups?: any[]) => {
      for (const pg of groups || []) {
        for (const c of pg.docs || []) {
          if (c.source_type === 'upload' && (c.key === canonicalSlot || c.key === slotKey)) {
            c.vault_doc = doc;
            c.status = status;
            c.status_label = doc.is_verified ? 'Verified' : 'Uploaded';
            c.status_class = doc.is_verified ? 'badge-green' : 'badge-amber';
          }
        }
      }
    };
    apply(state.master_phases);
    for (const v of state.shipment_vaults || []) {
      if (!shipmentId || v.shipment?.id === shipmentId) apply(v.phases);
    }
    this.store.touchWorkspaceState(state);
  }

  verifyDocument(doc: ProductDocument): void {
    if (this.isUpdatingProduct) return;
    this.isUpdatingProduct = true;
    this.verifyingDocId = doc.id;
    this.api.verifyDocument(doc.id).pipe(
      finalize(() => this.zone.run(() => { this.isUpdatingProduct = false; this.verifyingDocId = null; this.syncView(); }))
    ).subscribe({
      next: updatedDoc => {
        this.zone.run(() => {
          const prod = this.store.product();
          if (prod?.documents) {
            const idx = prod.documents.findIndex(d => d.id === doc.id);
            if (idx !== -1) prod.documents[idx] = updatedDoc;
            this.store.touchProduct(prod);
          }
          if (updatedDoc?.doc_slot) {
            this.patchUploadedDocInState(updatedDoc.doc_slot, updatedDoc.doc_slot, updatedDoc, updatedDoc.shipment_id ?? null);
          }
          this.fetchHealth();
          this.loadWorkspaceDocState();
          this.toast.success('Document verified and recorded.');
        });
      },
      error: () => this.zone.run(() => this.toast.error('Could not verify document'))
    });
  }

  openDocument(doc: ProductDocument): void {
    if (doc.file_path) window.open(doc.file_path, '_blank');
  }

  finalizeDocById(docId: number): void {
    this.api.finalizeDocument(docId).subscribe({
      next: () => {
        this.toast.success('Document finalised — ready to send.');
        this.loadWorkspaceDocState();
      },
      error: () => this.toast.error('Failed to finalise document')
    });
  }

  openDoc(doc: any): void {
    if (!doc) return;
    if (doc.file_path) { this.openDocument(doc); return; }
    if (doc.id && doc.doc_type) {
      this.api.downloadPDF(doc.id).subscribe({
        next: (blob: Blob) => {
          const url = URL.createObjectURL(blob);
          const a = document.createElement('a');
          a.href = url;
          a.download = `${doc.doc_number || doc.doc_type || 'document'}.pdf`;
          document.body.appendChild(a);
          a.click();
          document.body.removeChild(a);
          URL.revokeObjectURL(url);
        },
        error: () => this.toast.error('Could not download PDF — try opening in Document Studio')
      });
    }
  }

  assignLegacyCard(card: WorkspaceDocCard): void {
    const prod = this.store.product();
    const targetShipmentId = this.store.selectedShipmentId() || this.store.workspaceDocState()?.shipment_vaults?.[0]?.shipment?.id;
    const legacyDoc = card.legacy_generated_doc || card.legacy_vault_doc;
    if (!prod || !targetShipmentId || !legacyDoc?.id) return;
    const sourceType: 'upload' | 'generated' = card.legacy_generated_doc ? 'generated' : 'upload';
    this.workspaceStateSvc.assignDocumentShipment(prod.id, legacyDoc.id, targetShipmentId, sourceType).subscribe({
      next: () => {
        this.toast.success(`Assigned "${card.name}" to Shipment.`);
        this.loadWorkspaceDocState();
      },
      error: err => this.toast.error(err?.error?.error || 'Could not assign document to shipment.')
    });
  }

  goToStudio(docType?: string): void {
    const queryParams: any = {};
    if (docType) queryParams.type = docType;
    const shipId = this.store.selectedShipmentId();
    if (shipId) queryParams.shipment_id = shipId;
    const leadRef = this.store.lead()?.public_id || this.leadId;
    const dealRef = this.store.product()?.public_id || this.dealId;
    this.router.navigate(buildDealDocumentsRoute(leadRef, dealRef, this.router.url), { queryParams });
  }

  // ── Payment & Split TT Handlers ───────────────────────────────────────────
  setPaymentMethod(method: string): void {
    const prod = this.store.product();
    if (!prod || this.isSettingPayment) return;
    this.isSettingPayment = true;
    this.api.updatePaymentMethod(prod.id, method).subscribe({
      next: () => {
        this.zone.run(() => {
          prod.payment_method = method;
          this.store.touchProduct(prod);
          this.isSettingPayment = false;
          this.loadDealComplianceMatrix();
          this.loadWorkspaceDocState();
          this.loadBuyerPlaybookNotes();
          this.syncView();
        });
      },
      error: () => {
        this.isSettingPayment = false;
        this.toast.error('Failed to set payment method');
      }
    });
  }

  async confirmAndSaveDepositPercent(percent: number): Promise<void> {
    const prod = this.store.product();
    if (!prod || this.isSettingPayment || !this.canEditPaymentTerms) return;

    const currentAdv = prod.payment_deposit_percent ?? 100;
    if (currentAdv === percent) return;

    const curr = prod.target_currency || 'USD';
    const total = this.store.totalDealValue();
    const fmt = (p: number) => ((total * p) / 100).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });

    const confirmed = await this.confirmSvc.confirm({
      title: 'Confirm Payment Structure Revision',
      message: `Previous: ${currentAdv}% Advance (${fmt(currentAdv)} ${curr}) + ${100 - currentAdv}% Balance (${fmt(100 - currentAdv)} ${curr})\n\nNew: ${percent}% Advance (${fmt(percent)} ${curr}) + ${100 - percent}% Balance (${fmt(100 - percent)} ${curr})\n\nApply this payment structure?`,
      type: 'warning',
      confirmLabel: 'Confirm & Apply',
      cancelLabel: 'Keep Current Terms'
    });
    if (!confirmed) return;

    this.isSettingPayment = true;
    const user = this.authService.getCurrentUser();
    const userName = user?.name || user?.email || 'Authorized User';

    this.api.updateLeadProduct(prod.id, { payment_deposit_percent: percent, updated_by: userName }).subscribe({
      next: () => {
        this.zone.run(() => {
          prod.payment_deposit_percent = percent;
          const now = new Date().toISOString();
          prod.activities = [
            {
              id: Date.now(),
              product_id: prod.id,
              platform: 'System Audit',
              activity_type: 'Terms Revision',
              summary: `${userName} changed payment structure to ${percent}% Advance / ${100 - percent}% Balance`,
              remarks: `Payment terms revised to ${percent}% Advance Deposit + ${100 - percent}% Balance against B/L Copy`,
              occurred_at: now,
              created_at: now,
              stage_id: prod.pipeline_stage || 2
            },
            ...(prod.activities || [])
          ];
          this.store.touchProduct(prod);
          this.isSettingPayment = false;
          this.loadDealComplianceMatrix();
          this.loadWorkspaceDocState();
          this.loadBuyerPlaybookNotes();
          this.toast.success(percent >= 100 ? 'Set to 100% Upfront Advance' : `Set to Split TT: ${percent}% Advance / ${100 - percent}% Balance`);
          this.syncView();
        });
      },
      error: err => {
        this.isSettingPayment = false;
        this.toast.error(err?.error?.error || 'Failed to update payment structure.');
        this.syncView();
      }
    });
  }

  openCollectingBankModal(): void {
    const prod = this.store.product();
    if (!prod) return;
    this.collectingBankForm = {
      bank_name: prod.bank_name || '',
      bank_swift: prod.bank_swift || '',
      collecting_bank_branch: prod.collecting_bank_branch || '',
      collecting_bank_address: prod.collecting_bank_address || '',
      payment_tenor: prod.payment_tenor || (prod.payment_method === 'DA' ? '60 Days from B/L' : 'At Sight')
    };
    this.isCollectingBankModalOpen = true;
    this.syncView();
  }

  closeCollectingBankModal(): void {
    this.isCollectingBankModalOpen = false;
    this.syncView();
  }

  saveCollectingBank(): void {
    const prod = this.store.product();
    if (!prod || this.isSavingCollectingBank) return;
    this.collectingBankForm = {
      ...this.collectingBankForm,
      bank_name: normalizeEntityTitle(this.collectingBankForm.bank_name),
      bank_swift: normalizeCompactCode(this.collectingBankForm.bank_swift),
      collecting_bank_branch: normalizeSmartTitle(this.collectingBankForm.collecting_bank_branch),
      collecting_bank_address: normalizeSentence(this.collectingBankForm.collecting_bank_address),
      payment_tenor: cleanSingleLine(this.collectingBankForm.payment_tenor)
    };
    this.isSavingCollectingBank = true;
    this.api.updateLeadProduct(prod.id, { ...this.collectingBankForm }).subscribe({
      next: () => {
        this.zone.run(() => {
          Object.assign(prod, this.collectingBankForm);
          this.store.touchProduct(prod);
          this.isSavingCollectingBank = false;
          this.isCollectingBankModalOpen = false;
          this.loadWorkspaceDocState();
          this.toast.success('Collecting bank & payment terms updated.');
          this.syncView();
        });
      },
      error: () => {
        this.isSavingCollectingBank = false;
        this.toast.error('Failed to save collecting bank details.');
      }
    });
  }

  async markTTReceivedDirectly(): Promise<void> {
    const prod = this.store.product();
    if (!prod) return;
    const confirmed = await this.confirmSvc.confirm({
      title: 'Confirm Wire Transfer Receipt',
      message: 'Confirm you have received the advance wire transfer in your bank account?',
      type: 'info',
      confirmLabel: 'Yes, Funds Received',
      cancelLabel: 'Cancel'
    });
    if (!confirmed) return;
    const now = new Date().toISOString();
    this.api.updateLeadProduct(prod.id, { payment_verified_at: now, payment_received_at: now }).subscribe({
      next: () => {
        this.zone.run(() => {
          prod.payment_verified_at = now;
          prod.payment_received_at = now;
          this.store.touchProduct(prod);
          this.setManualConfirmation(2, 'tt_confirmed', true);
          this.loadWorkspaceDocState();
          this.toast.success('TT Advance payment confirmed.');
        });
      },
      error: () => this.toast.error('Failed to update payment status.')
    });
  }

  async markBalancePaymentReceived(): Promise<void> {
    const prod = this.store.product();
    if (!prod) return;
    const balPct = 100 - (prod.payment_deposit_percent ?? 100);
    const confirmed = await this.confirmSvc.confirm({
      title: 'Confirm Balance Wire (MT103)',
      message: `Confirm the remaining ${balPct}% balance remittance is credited to your bank account? This unlocks Telex Release.`,
      type: 'info',
      confirmLabel: 'Confirm Funds Credited',
      cancelLabel: 'Cancel'
    });
    if (!confirmed) return;
    const now = new Date().toISOString();
    const payload = {
      balance_payment_confirmed: true,
      balance_payment_verified_at: now,
      payment_received_at: now,
      balance_payment_reference: prod.balance_payment_reference || 'DIRECT-CONFIRMED'
    };
    this.api.updateLeadProduct(prod.id, payload).subscribe({
      next: () => {
        this.zone.run(() => {
          Object.assign(prod, payload);
          this.store.touchProduct(prod);
          this.toast.success(`Part 2 (${balPct}%) balance payment confirmed.`);
          this.syncView();
        });
      },
      error: () => this.toast.error('Failed to update balance payment status.')
    });
  }

  async authorizeTelexRelease(): Promise<void> {
    const prod = this.store.product();
    if (!prod) return;
    const confirmed = await this.confirmSvc.confirm({
      title: 'Authorize Telex Release',
      message: 'Ensure cleared funds have arrived. Once authorized, carrier can release physical cargo possession to the buyer.',
      type: 'warning',
      confirmLabel: 'Authorize Telex Release',
      cancelLabel: 'Keep On Hold'
    });
    if (!confirmed) return;
    this.api.updateLeadProduct(prod.id, { telex_release_authorized: true }).subscribe({
      next: () => {
        this.zone.run(() => {
          prod.telex_release_authorized = true;
          this.store.touchProduct(prod);
          this.toast.success('Telex Release authorized.');
          this.syncView();
        });
      },
      error: () => this.toast.error('Failed to authorize telex release.')
    });
  }

  doMarkPaymentReceived(): void {
    const prod = this.store.product();
    if (!prod) return;
    this.api.markPaymentReceived(prod.id).subscribe({
      next: updated => {
        this.zone.run(() => {
          this.store.product.set({ ...prod, ...updated });
          this.showPaymentConfirm = false;
          this.toast.success('Payment marked as received.');
          this.syncView();
        });
      },
      error: err => this.toast.error(err?.error?.error || 'Failed to mark payment received.')
    });
  }

  markExportDeclarationFiled(): void {
    const prod = this.store.product();
    if (!prod) return;
    this.api.updateExportDeclarationStatus(prod.id, 'SUBMITTED_TO_BANK').subscribe({
      next: () => {
        prod.export_declaration_filed = true;
        this.store.touchProduct(prod);
        this.toast.success('Declaration marked as filed');
        this.syncView();
      },
      error: () => this.toast.error('Failed to mark declaration filed')
    });
  }

  // ── Pipeline Stage Advance / Close ────────────────────────────────────────
  async updateProductStage(newStage: number): Promise<void> {
    const prod = this.store.product();
    if (!prod || newStage < 1 || newStage > 8 || this.isUpdatingProduct) return;

    const currentStage = prod.pipeline_stage || 1;
    const isAdvancing = newStage > currentStage;

    if (isAdvancing && currentStage === 2) {
      if (!prod.payment_method) {
        await this.confirmSvc.confirm({
          title: 'Payment Method Required',
          message: 'Please select a payment method before advancing to Pre-Shipment.',
          type: 'warning',
          confirmLabel: 'OK',
          cancelLabel: ''
        });
        return;
      }
      if ((prod.payment_method === 'DP' || prod.payment_method === 'DA') && !prod.bank_name) {
        const enterNow = await this.confirmSvc.confirm({
          title: 'Buyer Collecting Bank Missing',
          message: 'No collecting bank is recorded yet under ICC URC 522. Enter it now?',
          type: 'warning',
          confirmLabel: 'Enter Bank Details',
          cancelLabel: 'Proceed Without Bank'
        });
        if (enterNow) { this.openCollectingBankModal(); return; }
      }
    }

    if (isAdvancing && this.store.complianceMatrix()?.checklist) {
      const currentReqs = this.store.complianceMatrix()!.checklist.filter(
        r => r.phase === currentStage && r.is_mandatory
      );
      const idx = this.store.snapshotIndex();
      const missingMandatory: DocumentRequirement[] = currentReqs.filter(req => {
        if (req.source_type === 'upload') return !idx.cardsBySlotKey.get(req.slot_key.toLowerCase())?.vault_doc;
        const card = idx.cardsByDocType.get((req.doc_type || req.slot_key).toLowerCase());
        return !card?.generated_doc;
      });
      if (missingMandatory.length > 0) {
        const docList = missingMandatory.map(d => `• ${d.name} (${d.statute})`).join('\n');
        const confirmed = await this.confirmSvc.confirm({
          title: 'Statutory Compliance Gatekeeper',
          message: `Phase ${currentStage} has ${missingMandatory.length} mandatory document(s) missing:\n\n${docList}\n\nProceed anyway?`,
          type: 'warning',
          confirmLabel: 'Proceed Anyway',
          cancelLabel: 'Resolve First'
        });
        if (!confirmed) return;
      }
    }

    if (newStage === 8) {
      this.completeTransaction();
      return;
    }

    const currentPhaseDef = this.pipelineStages.find(s => s.id === currentStage);
    if (isAdvancing && currentPhaseDef?.crucial) {
      const confirmed = await this.confirmSvc.confirm({
        title: 'Critical Phase Checkpoint',
        message: `Advancing from "${currentPhaseDef.label}". Ensure all prerequisites are satisfied.`,
        type: 'warning',
        confirmLabel: 'Yes, Advance',
        cancelLabel: 'Go Back'
      });
      if (!confirmed) return;
    }

    this.isUpdatingProduct = true;
    this.api.updateProductStage(prod.id, newStage).subscribe({
      next: () => {
        this.zone.run(() => {
          prod.pipeline_stage = newStage;
          prod.stage_history = [...(prod.stage_history || []), { id: 0, product_id: prod.id, stage_id: newStage, created_at: new Date().toISOString() }];
          this.store.touchProduct(prod);
          this.store.viewingStageId.set(newStage);
          this.store.selectedDocTabPhase.set(newStage <= 7 ? newStage : 0);
          this.isUpdatingProduct = false;
          this.loadWorkspaceDocState();
          const phaseName = this.PHASE_LABELS[newStage] || `Phase ${newStage}`;
          this.toast.success(isAdvancing ? `Advanced to ${phaseName}.` : `Reverted to ${phaseName}.`);
          this.syncView();
        });
      },
      error: () => {
        this.zone.run(() => {
          this.isUpdatingProduct = false;
          this.toast.error('Could not update phase — please try again.');
          this.syncView();
        });
      }
    });
  }

  async completeTransaction(): Promise<void> {
    const prod = this.store.product();
    if (!prod) return;
    const confirmed = await this.confirmSvc.confirm({
      title: 'Close Completed Export Deal',
      message: `Product: ${prod.product_name}\nPayment: ${prod.payment_method || 'Agreed Terms'}\nIncoterm: ${prod.incoterm || 'FOB'}\n\nMark deal closed?`,
      type: 'success',
      confirmLabel: 'Close Deal',
      cancelLabel: 'Keep Open'
    });
    if (!confirmed) return;

    this.isUpdatingProduct = true;
    this.api.updateProductStage(prod.id, 8).subscribe({
      next: () => {
        this.zone.run(() => {
          prod.pipeline_stage = 8;
          this.store.touchProduct(prod);
          this.store.viewingStageId.set(8);
          this.isUpdatingProduct = false;
          this.toast.success('Deal successfully closed!');
          this.syncView();
        });
      },
      error: () => {
        this.isUpdatingProduct = false;
        this.toast.error('Failed to close deal.');
      }
    });
  }

  // ── Cargo & Live Tracking Sync ────────────────────────────────────────────
  loadShipment(targetDealId?: number): void {
    const id = targetDealId || this.store.product()?.id || this.dealId;
    if (!id) return;
    this.shipmentService.getDealShipment(id).subscribe({
      next: (res: Shipment) => {
        this.store.activeShipment.set(res);
        if (res?.bl_number) this.linkBlNumber = res.bl_number;
        this.syncView();
      },
      error: () => this.store.activeShipment.set(null)
    });
  }

  linkShipment(): void {
    const prod = this.store.product();
    if (!this.linkBlNumber.trim() || !prod) return;
    this.isLinkingShipment = true;
    this.shipmentService.trackShipment(this.linkBlNumber.trim(), prod.id).subscribe({
      next: (res: Shipment) => {
        this.zone.run(() => {
          this.store.activeShipment.set(res);
          this.isLinkingShipment = false;
          this.toast.success('Live vessel tracking linked!');
          this.syncView();
        });
      },
      error: (err: any) => {
        this.zone.run(() => {
          this.isLinkingShipment = false;
          this.toast.error(err.error?.error || 'Failed to link shipment');
          this.syncView();
        });
      }
    });
  }

  onShipmentChange(details?: any): void {
    const prod = this.store.product();
    if (!prod) return;
    const masterId = this.dealId || prod.id;
    prod.id = masterId;
    if (details?.bl_awb_number) this.linkBlNumber = details.bl_awb_number;

    if (details) {
      const { id, product_id, firm_id, created_at, updated_at, containers, events, line_items, containers_data, _shipmentCount, ...cleanDetails } = details;
      const isSingle = (_shipmentCount === undefined || _shipmentCount <= 1);
      if (!isSingle) {
        const routeBackfill: any = {};
        if (cleanDetails.port_of_discharge && !prod.destination_port) routeBackfill.destination_port = cleanDetails.port_of_discharge;
        if (cleanDetails.port_of_loading && !prod.loading_port) routeBackfill.loading_port = cleanDetails.port_of_loading;
        if (Object.keys(routeBackfill).length > 0) {
          this.api.updateLeadProduct(masterId, routeBackfill).subscribe({
            next: () => {
              Object.assign(prod, routeBackfill);
              this.store.touchProduct(prod);
              this.fetchHealth();
              this.loadWorkspaceDocState();
            }
          });
        } else {
          this.fetchHealth();
          this.loadWorkspaceDocState();
        }
        return;
      }

      const payload: any = { ...prod, ...cleanDetails, id: masterId };
      if (cleanDetails.port_of_discharge) payload.destination_port = cleanDetails.port_of_discharge;
      if (cleanDetails.port_of_loading) payload.loading_port = cleanDetails.port_of_loading;
      if (cleanDetails.package_type && !cleanDetails.packaging_type) payload.packaging_type = cleanDetails.package_type;
      ['gross_weight', 'net_weight', 'cbm', 'total_packages', 'target_price', 'estimated_qty'].forEach(f => {
        if (typeof payload[f] === 'string') payload[f] = payload[f].trim() === '' ? 0 : Number(payload[f]);
      });
      this.api.updateLeadProduct(masterId, payload).subscribe({
        next: () => {
          Object.assign(prod, cleanDetails);
          prod.id = masterId;
          this.store.touchProduct(prod);
          this.fetchHealth();
          this.loadWorkspaceDocState();
        }
      });
    } else {
      this.fetchHealth();
      this.loadWorkspaceDocState();
    }
  }

  // ── Compliance & Screening ────────────────────────────────────────────────
  loadComplianceStatus(targetDealId?: number): void {
    const prod = this.store.product();
    const id = targetDealId || prod?.id || this.dealId;
    if (!id) return;
    this.api.getDealComplianceStatus(id).subscribe({
      next: (res: any) => {
        this.zone.run(() => {
          this.store.complianceStatus.set(res);
          const currentProd = this.store.product();
          if (currentProd && res?.entities?.BUYER) {
            currentProd.overall_compliance_status = res.overall_status;
            this.store.touchProduct(currentProd);
          }
          this.syncView();
        });
      },
      error: (e: any) => console.error('Failed loading compliance status', e)
    });
  }

  runManualScreening(): void {
    const prod = this.store.product();
    if (!prod || this.isScreening) return;
    const buyer = this.store.complianceStatus()?.entities?.BUYER;
    const buyerAlreadyScreened = !!buyer?.status && !['UNSCREENED', 'ERROR'].includes(buyer.status);
    const targetType = buyerAlreadyScreened ? 'DEAL_PARTIES' : undefined;

    this.isScreening = true;
    this.api.runManualScreening(prod.id, targetType).subscribe({
      next: (res: any) => {
        this.zone.run(() => {
          this.isScreening = false;
          this.loadComplianceStatus();
          this.fetchHealth();
          this.toast.success(
            res?.screened_buyer
              ? 'Buyer & shipment parties screened (1 token used).'
              : 'Shipment parties checked against official watchlists (0 tokens used).'
          );
        });
      },
      error: (err: any) => {
        this.zone.run(() => {
          this.isScreening = false;
          if (err?.status === 402) {
            this.toast.error(err?.error?.error || 'Insufficient screening tokens remaining.');
          } else {
            this.toast.error('Screening request failed.');
          }
        });
      }
    });
  }

  refreshBuyerOSINT(): void {
    const leadId = this.store.lead()?.id || this.store.product()?.lead_id;
    if (!leadId || this.isRefreshingNews) return;
    this.isRefreshingNews = true;
    this.api.refreshLeadOSINT(leadId).subscribe({
      next: (res: any) => {
        this.zone.run(() => {
          this.isRefreshingNews = false;
          this.loadComplianceStatus();
          this.fetchHealth();
          if (res?.osint_result?.status === 'UNAVAILABLE') {
            this.toast.warning('News & AI service is still busy. Try again shortly.');
          } else {
            this.toast.success('Background news check updated (0 tokens used).');
          }
        });
      },
      error: (err: any) => {
        this.zone.run(() => {
          this.isRefreshingNews = false;
          this.toast.error(err?.error?.error || 'Could not refresh background news.');
        });
      }
    });
  }

  private pickActiveDealComplianceLog(): SanctionsScreeningLog | null {
    const entities = this.store.complianceStatus()?.entities;
    const list = [entities?.BUYER, entities?.PERSON, entities?.BANK, entities?.VESSEL, entities?.NOTIFY_PARTY];
    for (const target of ['MATCH', 'POSSIBLE']) {
      const hit = list.find((e) => e && !e.overridden && e.status === target && e.latest_log);
      if (hit?.latest_log) return hit.latest_log;
    }
    return entities?.BUYER?.latest_log || entities?.PERSON?.latest_log || null;
  }

  openMatchIntelligenceForFirstPossible(specificLog?: SanctionsScreeningLog): void {
    const log = specificLog || this.pickActiveDealComplianceLog();
    if (log) {
      this.selectedScreeningLog = log;
      this.showMatchIntelligenceModal = true;
    }
  }

  closeMatchIntelligenceModal(): void {
    this.showMatchIntelligenceModal = false;
    this.selectedScreeningLog = null;
  }

  requestOverride(specificLog?: SanctionsScreeningLog): void {
    const log = specificLog || this.pickActiveDealComplianceLog();
    if (log) {
      this.overrideLog = log;
      this.showOverrideModal = true;
    }
  }

  onOverrideRequested(log: SanctionsScreeningLog): void {
    this.closeMatchIntelligenceModal();
    this.overrideLog = log;
    this.showOverrideModal = true;
  }

  closeOverrideModal(): void {
    this.showOverrideModal = false;
    this.overrideLog = null;
  }

  onOverrideSubmitted(): void {
    this.closeOverrideModal();
    this.loadComplianceStatus();
    this.fetchHealth();
    this.toast.success('Compliance override recorded.');
  }

  onAcknowledgeRedFlag(ev: { patternCode: string; note: string }): void {
    const prod = this.store.product();
    if (!prod || this.isAcknowledgingFlag) return;
    this.isAcknowledgingFlag = true;
    this.api.acknowledgeRedFlag(prod.id, ev.patternCode, ev.note).subscribe({
      next: (res: any) => {
        this.zone.run(() => {
          this.isAcknowledgingFlag = false;
          const curStatus = this.store.complianceStatus();
          if (curStatus && Array.isArray(res?.red_flags)) {
            const active = res.red_flags.filter((f: any) => !f.acknowledged).length;
            this.store.complianceStatus.set({ ...curStatus, red_flags: res.red_flags, red_flag_count: active });
          }
          this.loadComplianceStatus();
          this.fetchHealth();
          this.toast.success('Advisory check verified & Deal Health updated');
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.isAcknowledgingFlag = false;
          this.toast.error(err?.error?.error || 'Could not verify advisory check.');
        });
      }
    });
  }

  viewComplianceCertificate(): void {
    const prod = this.store.product();
    if (!prod) return;
    this.isViewingCompliancePdf = true;
    this.api.getComplianceCertificatePdf(prod.id).subscribe({
      next: (blob: Blob) => {
        this.isViewingCompliancePdf = false;
        window.open(URL.createObjectURL(blob), '_blank');
        this.syncView();
      },
      error: () => { this.isViewingCompliancePdf = false; this.toast.error('Failed to open compliance report'); }
    });
  }

  downloadComplianceCertificate(): void {
    const prod = this.store.product();
    if (!prod) return;
    this.isDownloadingCompliancePdf = true;
    this.api.getComplianceCertificatePdf(prod.id).subscribe({
      next: (blob: Blob) => {
        this.isDownloadingCompliancePdf = false;
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = `Compliance_Audit_Deal_${prod.id}.pdf`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(url);
        this.syncView();
      },
      error: () => { this.isDownloadingCompliancePdf = false; this.toast.error('Failed to download report'); }
    });
  }

  fetchComplianceRule(): void {
    const prod = this.store.product();
    if (!prod?.origin_country || !prod?.destination_country) return;
    this.originFullName = COUNTRIES.find(c => c.code === prod.origin_country)?.name || prod.origin_country;
    this.destinationFullName = COUNTRIES.find(c => c.code === prod.destination_country)?.name || prod.destination_country;
    this.isFetchingCompliance = true;
    this.api.getComplianceRule(prod.origin_country, prod.destination_country).subscribe({
      next: (res: any) => {
        this.zone.run(() => {
          this.isFetchingCompliance = false;
          if (res?.rule) {
            this.store.complianceRule.set(res.rule);
            this.complianceMessage = '';
          } else {
            this.complianceMessage = res?.message || 'No country rules on file for this corridor.';
          }
          this.syncView();
        });
      },
      error: () => { this.isFetchingCompliance = false; this.syncView(); }
    });
  }

  loadDealComplianceMatrix(targetDealId?: number): void {
    const id = targetDealId || this.store.product()?.id || this.dealId;
    if (!id) return;
    this.api.getDealComplianceMatrix(id).subscribe({
      next: matrix => this.zone.run(() => { this.store.complianceMatrix.set(matrix); this.syncView(); }),
      error: e => console.error('Failed to load compliance matrix', e)
    });
  }

  // ── Health, P&L Forwarding, Notes, Share & Command Palette ───────────────
  fetchHealth(targetDealId?: number): void {
    const id = targetDealId || this.store.product()?.id || this.dealId;
    if (!id) return;
    this.api.getProductHealth(id).subscribe({
      next: (data: DealHealthAnalysis) => {
        this.store.healthAnalysis.set(data);
        this.store.healthBreakdown.set(data.breakdown || []);
        const currentProd = this.store.product();
        if (currentProd) {
          currentProd.health_score = data.score;
          this.store.touchProduct(currentProd);
        }
        this.syncView();
      }
    });
  }

  toggleHealthPanel(): void {
    this.showHealthPanel = !this.showHealthPanel;
    if (this.showHealthPanel) this.fetchHealth();
    this.syncView();
  }

  navigateFromHealth(tab?: string, targetStage?: number, criterionKey?: string): void {
    const validTabs: WorkspaceTab[] = ['workflow', 'cargo', 'compliance', 'financials', 'activity'];
    if (tab && validTabs.includes(tab as WorkspaceTab)) {
      this.setActiveTab(tab as WorkspaceTab);
    }
    if (targetStage && targetStage >= 1 && targetStage <= 7) {
      this.selectStage(targetStage);
    }
    if (criterionKey === 'behavioral_risk_flags') {
      setTimeout(() => {
        document.querySelector('.flag-item')?.scrollIntoView({ behavior: 'smooth', block: 'center' });
      }, 80);
    }
  }

  fixHealthCriterion(item: HealthCriterionItem): void {
    this.navigateFromHealth(item.action_tab, item.target_stage, item.key);
  }

  onHsCodeUpdated(newHsCode: string): void {
    const clean = (newHsCode || '').trim();
    if (!clean) return;
    const prod = this.store.product();
    if (prod) {
      this.store.product.set({ ...prod, hs_code: clean });
      this.syncView();
    }
  }

  preloadDealCosts(dealId: number): void {
    if (!dealId) return;
    this.api.getDealCosts(dealId).subscribe({
      next: costs => {
        this.zone.run(() => {
          this.pnl.costsRestricted = false;
          this.pnl.dealCosts = costs;
          if (this.store.product()) {
            this.pnl.calculate(this.store.product(), this.firmProfile, () => this.syncView());
          }
          this.syncView();
        });
      },
      error: err => {
        this.zone.run(() => {
          if (err?.status === 403) {
            this.pnl.costsRestricted = true;
            this.pnl.dealCosts = null;
            this.pnl.editingCosts = false;
            this.syncView();
            return;
          }
          console.error('Failed to preload deal costs', err);
        });
      }
    });
  }

  loadDealCosts(): void { this.pnl.load(this.store.product(), this.firmProfile, () => this.syncView()); }
  toggleEditCosts(): void { this.pnl.toggleEdit(this.store.product(), this.firmProfile, () => this.syncView()); }
  onCostFieldChange(ev: { key: string; value: any }): void { this.pnl.onCostFieldChange(ev, this.store.product(), this.firmProfile, () => this.syncView()); }
  onCostCurrencyChange(curr: string): void { this.pnl.onCostCurrencyChange(curr, this.store.product(), this.firmProfile, () => this.syncView()); }
  applyLiveRate(): void { this.pnl.applyLiveRate(this.store.product(), this.firmProfile, () => this.syncView()); }
  onConvertCostAmounts(dir: 'multiply' | 'divide'): void { this.pnl.convertAmounts(dir, this.store.product(), this.firmProfile, () => this.syncView()); }
  resetCostAmounts(): void { this.pnl.resetAmounts(this.store.product(), this.firmProfile, () => this.syncView()); }
  onManualFxChange(rate: any): void { this.pnl.onManualFxChange(rate, this.store.product(), this.firmProfile, () => this.syncView()); }
  saveCosts(): void { this.pnl.save(this.store.product(), this.firmProfile, () => this.syncView()); }

  triggerQuickLog(summary: string): void {
    this.setActiveTab('activity');
    setTimeout(() => this.activityNotesRef?.quickLog(summary), 60);
  }

  onNotesChange(val: string): void {
    this.dealNotes = val;
    if (val.length <= 2000) {
      this.dealNotesSavingStatus = 'saving';
      this.notesSubject.next(val);
    }
  }

  saveDealNotes(notes: string): void {
    const prod = this.store.product();
    if (!prod) return;
    this.api.updateProductNotes(prod.id, notes).subscribe({
      next: () => {
        this.dealNotesSavingStatus = 'saved';
        this.syncView();
        setTimeout(() => {
          if (this.dealNotesSavingStatus === 'saved') { this.dealNotesSavingStatus = 'idle'; this.syncView(); }
        }, 2000);
      },
      error: () => {
        this.dealNotesSavingStatus = 'error';
        this.toast.error('Notes could not be saved.');
      }
    });
  }

  exportDealDiary(): void {
    const prod = this.store.product();
    if (!prod) return;
    this.api.exportDealDiary(prod.id).subscribe({
      next: (blob: Blob) => {
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = `Deal_Diary_${prod.product_name || prod.id}.pdf`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(url);
      },
      error: () => this.toast.error('Could not export deal diary')
    });
  }

  generateShareLink(): void {
    const prod = this.store.product();
    if (!prod) return;
    this.showSharePopup = true;
    this.isGeneratingToken = true;
    this.api.generateShareToken(prod.id).subscribe({
      next: (res: { token: string }) => {
        this.zone.run(() => {
          this.shareUrl = `${window.location.origin}/share/${res.token}`;
          this.isGeneratingToken = false;
          this.syncView();
        });
      },
      error: () => { this.isGeneratingToken = false; this.toast.error('Failed to generate share link'); }
    });
  }

  copyShareUrl(): void {
    navigator.clipboard.writeText(this.shareUrl).then(() => this.toast.success('Buyer link copied!'));
  }

  generateDataPackLink(): void {
    const prod = this.store.product();
    if (!prod) return;
    this.showDataPackModal = true;
    this.isGeneratingToken = true;
    this.api.generateDataPackToken(prod.id).subscribe({
      next: (res: { token: string }) => {
        this.zone.run(() => {
          this.dataPackUrl = `${window.location.origin}/share/data-pack/${res.token}`;
          this.isGeneratingToken = false;
          this.syncView();
        });
      },
      error: () => { this.isGeneratingToken = false; this.toast.error('Failed to generate data pack'); }
    });
  }

  copyDataPackUrl(): void {
    navigator.clipboard.writeText(this.dataPackUrl).then(() => this.toast.success('Forwarder Data Pack copied!'));
  }

  onDealConfigUpdated(updatedProduct: any): void {
    this.isEditDealModalOpen = false;
    const current = this.store.product();
    if (updatedProduct && current) {
      this.store.product.set({ ...current, ...updatedProduct });
    }
    this.fetchWorkspaceDetails();
    this.loadDealCosts();
    this.toast.success('Deal details updated successfully.');
  }

  onDealOwnerReassigned(res: ReassignDealResponse): void {
    const current = this.store.product();
    if (current) {
      this.store.product.set({
        ...current,
        owner_user_id: res.owner_user_id,
        owner_name: res.owner_name,
        owner_role: res.owner_role,
        owner_manager_name: res.owner_manager_name || ''
      });
    }
    this.toast.success(`Deal reassigned to ${res.owner_name}`);
    this.fetchWorkspaceDetails();
  }

  initCommandPalette(): void {
    const hasBL = !!this.getDocForSlot('bill_of_lading');
    this.commandCategories = [
      {
        name: 'Workspace Views',
        items: [
          { id: 'tab_wf', label: 'Switch to Workflow & Docs', icon: '⚡', action: () => this.setActiveTab('workflow') },
          { id: 'tab_cargo', label: 'Switch to Cargo & Live Tracking', icon: '🚢', action: () => this.setActiveTab('cargo') },
          { id: 'tab_comp', label: 'Switch to Compliance & Trade Rules', icon: '🛡️', action: () => this.setActiveTab('compliance') },
          { id: 'tab_fin', label: 'Switch to Financials (P&L)', icon: '💰', action: () => this.setActiveTab('financials') },
          { id: 'tab_act', label: 'Switch to Activity & Notes', icon: '📝', action: () => this.setActiveTab('activity') }
        ]
      },
      {
        name: 'Generate Documents',
        items: [
          { id: 'gen_pi', label: 'Generate Proforma Invoice', icon: '📄', action: () => this.goToStudio('ProformaInvoice') },
          { id: 'gen_pl', label: 'Generate Packing List', icon: '📦', action: () => this.goToStudio('PackingList') },
          { id: 'gen_si', label: 'Generate Shipping Instructions', icon: '🚢', action: () => this.goToStudio('ShippingInstructions') },
          { id: 'gen_ci', label: 'Generate Commercial Invoice', icon: '📄', disabled: !hasBL, disabledReason: 'Requires Bill of Lading', action: () => this.goToStudio('CommercialInvoice') },
          { id: 'gen_coo', label: 'Generate Certificate of Origin', icon: '🌍', action: () => this.goToStudio('CertificateOfOrigin') }
        ]
      },
      {
        name: 'Deal Actions',
        items: [
          {
            id: 'advance_phase', label: 'Advance to next phase', icon: '⏭️', action: () => {
              if (!this.store.activePhaseGate().canAdvance) {
                this.toast.error('Cannot advance: complete remaining mandatory blockers first.');
              } else {
                this.updateProductStage((this.store.product()?.pipeline_stage || 1) + 1);
              }
            }
          },
          { id: 'open_studio', label: 'Open Document Studio', icon: '🎨', action: () => this.goToStudio() },
          { id: 'view_health', label: 'Toggle Deal Health Breakdown', icon: '❤️', action: () => this.toggleHealthPanel() },
          { id: 'edit_deal', label: 'Edit Deal Config & Pricing', icon: '✏️', action: () => { this.isEditDealModalOpen = true; } }
        ]
      }
    ];
  }
}
