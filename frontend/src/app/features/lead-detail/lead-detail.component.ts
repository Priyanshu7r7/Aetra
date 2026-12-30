import { Component, OnInit, OnDestroy, ChangeDetectorRef, NgZone, inject } from '@angular/core';
import { CommonModule, Location } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterModule, Router } from '@angular/router';
import { buildDealRoute, buildLeadRoute } from '../../core/utils/route.util';
import { formatDealCode } from '../../core/utils/deal-format.util';
import { formatOwnerRole } from '../dashboard/dashboard.util';
import { ApiService } from '../../core/services/api.service';
import { AuthService } from '../../core/services/auth.service';
import { AccessControlService, AssignableOwner } from '../../core/services/access-control.service';
import { ConfirmService } from '../../shared/components/confirm-modal/confirm.service';
import { ToastService } from '../../core/services/toast.service';
import { Lead } from '../../core/models/lead.interface';
import { LeadNoteCategory, LeadNoteEntry } from '../../core/models/lead-note.interface';
import { LeadProduct, LeadDealsPageResult, LeadMinimalItem } from '../../core/models/lead-product.interface';
import { ProductDocument } from '../../core/models/product-document.interface';
import { Subject, Subscription } from 'rxjs';
import { debounceTime, distinctUntilChanged, finalize } from 'rxjs/operators';
import { PIPELINE_STAGES } from '../../core/constants/pipeline.constants';
import { ProductTrashModalComponent } from './components/product-trash-modal/product-trash-modal.component';
import { AddDealWizardComponent, AddDealDraft, blankDraft } from './components/add-deal-wizard/add-deal-wizard.component';
import { EditDealModalComponent } from './components/edit-deal-modal/edit-deal-modal.component';
import { EmptyStateComponent } from '../../shared/components/empty-state/empty-state.component';
import { ComplianceDotComponent } from '../../shared/components/compliance-dot/compliance-dot.component';
import { BuyerTrustRailComponent } from './components/buyer-trust-rail/buyer-trust-rail.component';
import { BuyerPlaybookNotesComponent } from './components/buyer-playbook-notes/buyer-playbook-notes.component';
import { MatchIntelligenceCardComponent } from '../../shared/components/match-intelligence-card/match-intelligence-card.component';
import { ComplianceOverrideModalComponent } from '../../shared/components/compliance-override-modal/compliance-override-modal.component';
import { EntityEditorModalComponent } from '../../shared/components/entity-editor-modal/entity-editor-modal.component';
import { SanctionsScreeningLog } from '../../core/models/sanctions-screening-log.interface';
import {
  cleanSingleLine,
  normalizePortNameOrCode,
  normalizeSentence,
  normalizeSmartTitle
} from '../../core/utils/text-normalize.util';

@Component({
  selector: 'app-lead-detail',
  standalone: true,
  imports: [
    CommonModule,
    FormsModule,
    RouterModule,
    ProductTrashModalComponent,
    AddDealWizardComponent,
    EditDealModalComponent,
    EmptyStateComponent,
    ComplianceDotComponent,
    BuyerTrustRailComponent,
    BuyerPlaybookNotesComponent,
    MatchIntelligenceCardComponent,
    ComplianceOverrideModalComponent,
    EntityEditorModalComponent,
  ],
  templateUrl: './lead-detail.component.html',
  styleUrls: ['./lead-detail.component.css']
})
export class LeadDetailComponent implements OnInit, OnDestroy {
  leadId!: number;
  lead: Lead | null = null;
  kybRefreshTick = 0;
  loading = true;
  errorMessage = '';
  
  allLeads: LeadMinimalItem[] = [];
  hasLoadedMinimalLeads = false;
  loadingMinimalLeads = false;
  isDuplicatingDealId: number | null = null;
  duplicationTarget: 'same' | 'different' = 'same';
  duplicationTargetLeadId: number | null = null;

  dealsPageItems: LeadProduct[] = [];
  dealsLoading = false;
  currentPage = 1;
  readonly dealsPageSize = 8;
  dealsFilteredTotal = 0;
  dealsTotalPages = 0;
  allDealsTotalCount = 0;
  runningDealsTotalCount = 0;
  closedDealsTotalCount = 0;
  archivedDealsCount = 0;
  totalPipelineValueUsd = 0;
  private currentLeadRef: string | number = '';
  private searchSubject = new Subject<string>();
  private searchSub?: Subscription;
  private dealsRequestSeq = 0;
  
  
  viewingStageIdMap: { [productId: number]: number } = {};
  
  activeAcademyTab: 'process' | 'docs' | 'incoterms' = 'process';
  showProductForm = false;        // kept for backward compat, unused

  showWizard = false;
  wizardDraft: AddDealDraft = blankDraft();

  editingProduct: any = null;

  showProductTrashModal = false;
  isRfqModalOpen = false;
  rfqTargetProduct: any = null;
  rfqForm = {
    quantity: '',
    quality: '',
    duration: ''
  };

  firmProfile: any = null;

  currentFilter: 'all' | 'running' | 'closed' = 'all';
  dealSearchQuery = '';

  // Edit Buyer Modal State
  showEditBuyerModal = false;

  // KYB & Context Hub State
  kybAssessment: any = null;
  kybDocuments: any[] = [];
  historyLogs: any[] = [];
  isLoadingKyb = false;
  isSavingKybNumbers = false;
  uploadingBackupFile = false;

  // Lead Owner Reassignment (firm_owner / manager / super_admin only)
  private accessControl = inject(AccessControlService);
  showReassignLeadModal = false;
  leadAssignableUsers: AssignableOwner[] = [];
  selectedLeadOwnerId = 0;
  loadingLeadOwners = false;
  savingLeadOwner = false;
  reassignLeadError = '';

  readonly pipelineSegmentIndices = [1, 2, 3, 4, 5, 6, 7];

  get allDealsCount(): number {
    return this.allDealsTotalCount;
  }

  get runningDealsCount(): number {
    return this.runningDealsTotalCount;
  }

  get closedDealsCount(): number {
    return this.closedDealsTotalCount;
  }

  isDealClosed(p: LeadProduct): boolean {
    const st = p.pipeline_stage || 1;
    return st >= 8 || (st >= 7 && !!p.payment_received_at && !!p.export_declaration_filed);
  }

  get filteredProducts(): LeadProduct[] {
    return this.dealsPageItems;
  }

  get dealsRangeStart(): number {
    if (this.dealsFilteredTotal === 0) return 0;
    return (this.currentPage - 1) * this.dealsPageSize + 1;
  }

  get dealsRangeEnd(): number {
    return Math.min(this.currentPage * this.dealsPageSize, this.dealsFilteredTotal);
  }

  setFilter(filter: 'all' | 'running' | 'closed') {
    if (this.currentFilter === filter) return;
    this.currentFilter = filter;
    this.loadDealsPage(1);
  }

  onSearchQueryChange(query: string) {
    this.dealSearchQuery = query;
    this.searchSubject.next(query);
  }

  clearDealsFilters() {
    this.currentFilter = 'all';
    this.dealSearchQuery = '';
    this.loadDealsPage(1);
  }

  goToDealsPage(page: number) {
    if (page < 1 || (this.dealsTotalPages > 0 && page > this.dealsTotalPages) || page === this.currentPage) {
      return;
    }
    this.loadDealsPage(page);
  }

  effectivePipelineStage(p: LeadProduct): number {
    const raw = p.pipeline_stage || 1;
    if (raw === 9 || raw >= 7) return 7;
    return Math.max(1, raw);
  }

  shortStageLabel(p: LeadProduct): string {
    const st = this.effectivePipelineStage(p);
    switch (st) {
      case 1: return 'RFQ';
      case 2: return 'Payment';
      case 3: return 'Prepare';
      case 4: return 'Customs';
      case 5: return 'Shipped';
      case 6: return 'Final Docs';
      default: return this.isDealClosed(p) || (p.pipeline_stage || 1) >= 7 ? 'Paid ✓' : 'Paid';
    }
  }

  dealValueUsd(p: LeadProduct): number {
    const qty = Number(p.estimated_qty || 0);
    const price = Number(p.target_price || 0);
    return qty > 0 && price > 0 ? qty * price : 0;
  }

  formatCompactCurrency(amount: number, currency = 'USD'): string {
    const sym = currency === 'EUR' ? '€' : currency === 'INR' ? '₹' : '$';
    if (!amount || amount <= 0) return '';
    if (amount >= 1_000_000) return `${sym}${(amount / 1_000_000).toFixed(1)}M`;
    if (amount >= 1_000) return `${sym}${(amount / 1_000).toFixed(1)}K`.replace('.0K', 'K');
    return `${sym}${Math.round(amount).toLocaleString()}`;
  }

  formatDealCode(p: LeadProduct): string {
    return formatDealCode(p);
  }

  copyDealCode(p: LeadProduct, event: Event): void {
    event.preventDefault();
    event.stopPropagation();
    const code = this.formatDealCode(p);
    if (!code) return;
    if (navigator?.clipboard?.writeText) {
      navigator.clipboard.writeText(code).then(
        () => this.toast.success(`Copied ${code}`),
        () => this.toast.success(`Reference: ${code}`)
      );
    } else {
      this.toast.success(`Reference: ${code}`);
    }
  }

  dealQuantityLabel(p: LeadProduct): string {
    const qty = Number(p.estimated_qty || 0);
    if (qty > 0) {
      return `${qty.toLocaleString()} ${p.estimated_qty_unit || 'Units'}`;
    }
    return '';
  }

  dealPaymentSummary(p: LeadProduct): string {
    const parts: string[] = [];
    if (p.payment_method) {
      if (p.payment_method === 'TT Advance' && (p.payment_deposit_percent ?? 100) < 100) {
        const dep = p.payment_deposit_percent ?? 0;
        parts.push(`TT ${dep}/${100 - dep}`);
      } else {
        parts.push(p.payment_method);
      }
    }
    const val = this.dealValueUsd(p);
    if (val > 0) {
      const sym = p.target_currency === 'EUR' ? '€' : p.target_currency === 'INR' ? '₹' : '$';
      parts.push(`${sym}${Math.round(val).toLocaleString()}`);
    }
    return parts.length ? parts.join(' · ') : (p.category || 'Terms Pending');
  }

  get totalPipelineFormatted(): string {
    return this.formatCompactCurrency(this.totalPipelineValueUsd) || '$0';
  }

  get headerCompletenessPct(): number {
    return this.kybAssessment?.completeness?.completeness_pct
      ?? this.buyerComplianceStatus?.kyb_summary?.completeness?.completeness_pct
      ?? 0;
  }

  get headerTrustStatusLabel(): string {
    if (!this.lead) return 'Pending';
    if (this.lead.status === 'scam') return 'Flagged · Scam Risk';
    const buyer = this.buyerComplianceStatus?.buyer;
    const person = this.buyerComplianceStatus?.person;
    const statuses = [buyer, person].filter(Boolean).map(e =>
      e.overridden && (e.status === 'POSSIBLE' || e.status === 'MATCH') ? 'CLEAR' : (e.status || 'UNSCREENED')
    );
    const worst = statuses.includes('MATCH') ? 'MATCH'
      : statuses.includes('POSSIBLE') ? 'POSSIBLE'
      : statuses.includes('ERROR') ? 'ERROR'
      : statuses.includes('CLEAR') ? 'CLEAR'
      : (this.lead.sanctions_status || 'UNSCREENED').toUpperCase();
    if (worst === 'MATCH') return 'Sanctions Hit · Hold';
    if (worst === 'POSSIBLE') return 'Possible Match · Review';
    if (worst === 'ERROR') return 'Check Error · Retry';
    if (worst === 'CLEAR' || this.lead.status === 'verified') return 'Verified · Safe to Trade';
    return 'Unscreened';
  }

  get headerTrustBadgeClass(): 'ok' | 'warn' | 'bad' | 'muted' {
    if (!this.lead) return 'muted';
    if (this.lead.status === 'scam') return 'bad';
    const lbl = this.headerTrustStatusLabel;
    if (lbl.includes('Hit') || lbl.includes('Error')) return 'bad';
    if (lbl.includes('Review')) return 'warn';
    if (lbl.includes('Verified')) return 'ok';
    return 'muted';
  }

  get isLeadVerifiedShield(): boolean {
    return this.headerTrustBadgeClass === 'ok';
  }

  get headerEmailChipMeta(): { text: string; tone: 'ok' | 'warn' | 'bad' | 'muted' } {
    const ec = this.kybAssessment?.email_check || this.buyerComplianceStatus?.kyb_summary?.email_check;
    const st = (ec?.status || '').toUpperCase();
    if (st === 'VERIFIED') return { text: 'MX OK ✓', tone: 'ok' };
    if (st === 'FREE_WEBMAIL') return { text: 'Free Webmail', tone: 'warn' };
    if (st === 'INVALID_DOMAIN') return { text: 'Invalid DNS', tone: 'bad' };
    return { text: '', tone: 'muted' };
  }

  copyToClipboard(value: string | undefined, label: string): void {
    if (!value) return;
    if (navigator?.clipboard?.writeText) {
      navigator.clipboard.writeText(value).then(
        () => this.toast.success(`${label} copied to clipboard.`),
        () => this.toast.warning('Clipboard unavailable — please copy manually.')
      );
    } else {
      this.toast.warning('Clipboard unavailable — please copy manually.');
    }
  }

  openEditBuyerModal(): void {
    if (!this.lead) return;
    this.showEditBuyerModal = true;
    this.cdr.detectChanges();
  }

  onBuyerProfileSaved(): void {
    this.showEditBuyerModal = false;
    this.fetchLeadDetails();
  }

  loadKybAssessment(): void {
    if (!this.leadId) return;
    this.isLoadingKyb = true;
    this.api.getLeadKYB(this.leadId).pipe(
      finalize(() => this.zone.run(() => { this.isLoadingKyb = false; this.cdr.detectChanges(); }))
    ).subscribe({
      next: (res) => {
        this.zone.run(() => {
          this.kybAssessment = res?.assessment || null;
          this.kybDocuments = res?.documents || [];
          if (Array.isArray(res?.history)) {
            this.historyLogs = res.history;
          }
          this.cdr.detectChanges();
        });
      },
      error: () => {}
    });
  }

  saveKybIdentifiers(payload: { tax_id: string; registration_number: string }): void {
    if (!this.leadId || this.isSavingKybNumbers) return;
    this.isSavingKybNumbers = true;
    this.api.updateLead(this.leadId, payload).pipe(
      finalize(() => this.zone.run(() => { this.isSavingKybNumbers = false; this.cdr.detectChanges(); }))
    ).subscribe({
      next: () => {
        this.zone.run(() => {
          this.toast.success('Buyer registration & tax numbers saved (synced to invoices & screening).');
          this.loadKybAssessment();
          this.loadBuyerCompliance();
          this.fetchLeadDetails();
        });
      },
      error: (err) => this.toast.error(err?.error?.error || 'Failed to save registration numbers.')
    });
  }

  onBackupFileSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input?.files?.[0];
    if (!file || !this.leadId) return;
    this.uploadingBackupFile = true;
    this.api.uploadKybDocument(this.leadId, 'trade_license', file).pipe(
      finalize(() => this.zone.run(() => {
        this.uploadingBackupFile = false;
        if (input) input.value = '';
        this.cdr.detectChanges();
      }))
    ).subscribe({
      next: () => {
        this.zone.run(() => {
          this.toast.success('Optional file attached.');
          this.loadKybAssessment();
          this.loadBuyerCompliance();
        });
      },
      error: (err) => this.toast.error(err?.error?.error || 'Failed to upload file.')
    });
  }

  downloadKybDoc(doc: any): void {
    if (!doc?.id) return;
    this.api.downloadKybDocumentBlob(doc.id).subscribe({
      next: (blob) => {
        const url = window.URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = doc.file_name || 'backup-file.pdf';
        a.click();
        window.URL.revokeObjectURL(url);
      },
      error: () => this.toast.error('Failed to download file.')
    });
  }

  deleteKybDoc(doc: any): void {
    if (!doc?.id) return;
    this.api.deleteKybDocument(doc.id).subscribe({
      next: () => {
        this.zone.run(() => {
          this.toast.success('Attachment removed.');
          this.loadKybAssessment();
          this.loadBuyerCompliance();
        });
      },
      error: (err) => this.toast.error(err?.error?.error || 'Failed to remove file.')
    });
  }

  get visibleHistoryLogs(): any[] {
    return (this.historyLogs || []).filter((h) => {
      const trig = (h?.trigger_event || '').toUpperCase();
      if (trig !== 'MANUAL') return false;
      const eng = (h?.engine_mode || '').toUpperCase();
      if (eng === 'LEGACY_SIMULATOR' || eng === 'SIMULATOR') return false;
      const res = (h?.result || '').toUpperCase();
      if (res === 'ERROR') return false;
      const etype = (h?.entity_type || '').toUpperCase();
      return etype !== 'PERSON' || res === 'POSSIBLE' || res === 'MATCH';
    });
  }

  // RFQ Modal Logic
  openRfqModal(product: any) {
    this.rfqProductId = product.id;
    this.rfqQuantity = product.rfq_quantity || (product.estimated_qty ? `${product.estimated_qty} ${product.estimated_qty_unit || 'MT'}` : '');
    this.rfqQuality = product.rfq_quality || product.specifications || '';
    this.rfqDuration = product.rfq_duration || product.validity_period || '30 Days';
    this.isRfqModalOpen = true;
    this.cdr.detectChanges();
  }

  saveRfqDetails() {
    if (!this.rfqProductId) return;
    this.isSaving = true;
    
    this.api.updateProductRFQ(this.rfqProductId, {
      quantity: this.rfqQuantity,
      quality: this.rfqQuality,
      duration: this.rfqDuration
    }).subscribe({
      next: () => {
        this.isRfqModalOpen = false;
        this.isSaving = false;
        this.loadDealsPage(this.currentPage);
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error(err);
        this.isSaving = false;
        this.cdr.detectChanges();
      }
    });
  }
  

  newProductName = '';
  newProductCategory = '';
  newProductSubCategory = '';
  newProductDestinationPort = '';
  newProductSpecs = '';
  newProductIncoterm = 'FOB';
  incotermDropdownOpen = false;
  incotermOptions = ['FAS', 'FOB', 'CFR', 'CIF', 'EXW', 'FCA', 'CPT', 'CIP', 'DAP', 'DPU', 'DDP'];
  
  editingProductId: number | null = null;
  editProductName = '';
  editProductCategory = '';
  editProductSubCategory = '';
  editProductDestinationPort = '';
  editProductSpecs = '';
  editProductIncoterm = '';

  // Smart Categorization Data
  eximCategories: { [key: string]: string[] } = {
    'Agri Products':            ['Grains', 'Sugar', 'Oil Seeds', 'Spices', 'Fruits', 'Vegetables', 'Dairy'],
    'Animal & Animal Products': ['Meat', 'Seafood', 'Live Animals', 'Other Animal Products'],
    'Chemicals':                ['Industrial Chemicals', 'Fertilizers', 'Polymers', 'Dyes & Pigments', 'Pharmaceuticals'],
    'Electronics':              ['Consumer Electronics', 'Components', 'Telecommunications', 'Computers & IT', 'Semiconductors'],
    'Energy':                   ['Crude Oil', 'Natural Gas', 'Refined Petroleum'],
    'Machinery':                ['Industrial Machinery', 'Spare Parts', 'Heavy Machinery'],
    'Metals & Minerals':        ['Iron & Steel', 'Copper', 'Coal', 'Precious Metals', 'Ores'],
    'Plastics & Rubbers':       ['Plastics', 'Rubber Products', 'Polymers'],
    'Stone & Glass':            ['Stone', 'Ceramics', 'Glass & Glassware'],
    'Textiles':                 ['Cotton', 'Fabrics', 'Garments', 'Yarn', 'Footwear'],
    'Vehicles & Transport':     ['Automobiles', 'Auto Parts', 'Aircraft', 'Vessels'],
    'Wood & Paper':             ['Wood & Timber', 'Paper & Cardboard', 'Pulp'],
    'Miscellaneous':            ['Furniture', 'Toys', 'Medical Equipment', 'Arms', 'Art'],
    'Other':                    []
  };

  categoryOptions = Object.keys(this.eximCategories);
  subCategoryOptions: string[] = [];
  editSubCategoryOptions: string[] = [];

  showOtherCategory = false;
  showOtherSubCategory = false;
  showEditOtherCategory = false;
  showEditOtherSubCategory = false;
  editIncotermDropdownOpen = false;
  isUpdatingProduct = false;
  isUploadingDoc = false;
  isDeletingDoc = false;
  statusReason = '';
  statusRemarks = '';
  selectedRole = 'Exporter';
  isSaving = false;
  isAddingProduct = false;

  // Live Buyer Watchlist & Fraud State (replaces manual Verification Protocol)
  buyerComplianceStatus: any = null;
  isScreeningBuyer = false;
  isRefreshingNews = false;
  showScamForm = false;
  showBuyerMatchModal = false;
  showBuyerOverrideModal = false;
  buyerScreeningLog: SanctionsScreeningLog | null = null;

  // Buyer Playbook & Timestamped Team Notes state
  buyerNotes: LeadNoteEntry[] = [];
  isLoadingBuyerNotes = false;
  isSavingBuyerNote = false;

  get pinnedBuyerNotes(): LeadNoteEntry[] {
    return (this.buyerNotes || []).filter(n => n.is_pinned);
  }

  loadBuyerNotes(): void {
    if (!this.leadId) return;
    this.isLoadingBuyerNotes = true;
    this.api.getBuyerNotes(this.leadId).pipe(
      finalize(() => this.zone.run(() => { this.isLoadingBuyerNotes = false; this.cdr.detectChanges(); }))
    ).subscribe({
      next: (notes) => {
        this.zone.run(() => {
          this.buyerNotes = Array.isArray(notes) ? notes : [];
          this.cdr.detectChanges();
        });
      },
      error: () => {}
    });
  }

  onCreateBuyerNote(ev: { category: LeadNoteCategory; body: string; is_pinned: boolean }): void {
    if (!this.leadId || this.isSavingBuyerNote) return;
    this.isSavingBuyerNote = true;
    this.api.createBuyerNote(this.leadId, ev).pipe(
      finalize(() => this.zone.run(() => { this.isSavingBuyerNote = false; this.cdr.detectChanges(); }))
    ).subscribe({
      next: (created) => {
        this.zone.run(() => {
          this.buyerNotes = [created, ...this.buyerNotes].sort((a, b) => Number(b.is_pinned) - Number(a.is_pinned));
          this.toast.success(created.is_pinned ? 'Buyer rule pinned across deals.' : 'Buyer note saved.');
        });
      },
      error: (err) => this.toast.error(err?.error?.error || 'Failed to save buyer note.')
    });
  }

  onUpdateBuyerNote(ev: { note: LeadNoteEntry; category?: LeadNoteCategory; body?: string; is_pinned?: boolean }): void {
    if (!ev?.note?.id || this.isSavingBuyerNote) return;
    this.isSavingBuyerNote = true;
    this.api.updateBuyerNote(ev.note.id, {
      category: ev.category ?? ev.note.category,
      body: ev.body ?? ev.note.body,
      is_pinned: ev.is_pinned ?? ev.note.is_pinned,
      version: ev.note.version,
    }).pipe(
      finalize(() => this.zone.run(() => { this.isSavingBuyerNote = false; this.cdr.detectChanges(); }))
    ).subscribe({
      next: (updated) => {
        this.zone.run(() => {
          this.buyerNotes = this.buyerNotes
            .map(n => n.id === updated.id ? updated : n)
            .sort((a, b) => Number(b.is_pinned) - Number(a.is_pinned));
          this.toast.success('Buyer note updated.');
        });
      },
      error: (err) => {
        if (err?.status === 409) {
          this.toast.warning('A teammate updated this note first — refreshing.');
          this.loadBuyerNotes();
          return;
        }
        this.toast.error(err?.error?.error || 'Failed to update note.');
      }
    });
  }

  onDeleteBuyerNote(note: LeadNoteEntry): void {
    if (!note?.id || this.isSavingBuyerNote) return;
    this.isSavingBuyerNote = true;
    this.api.deleteBuyerNote(note.id).pipe(
      finalize(() => this.zone.run(() => { this.isSavingBuyerNote = false; this.cdr.detectChanges(); }))
    ).subscribe({
      next: () => {
        this.zone.run(() => {
          this.buyerNotes = this.buyerNotes.filter(n => n.id !== note.id);
          this.toast.success('Buyer note removed.');
        });
      },
      error: (err) => this.toast.error(err?.error?.error || 'Failed to delete note.')
    });
  }

  scrollToPlaybook(): void {
    document.getElementById('buyer-playbook-section')?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
  }

  rfqProductId: number | null = null;
  rfqQuantity = '';
  rfqQuality = '';
  rfqDuration = '';

  newEstimatedQty: number | '' = '';
  newEstimatedQtyUnit = 'MT';
  newTargetPrice: number | '' = '';
  newTargetCurrency = 'USD';
  newEstimatedUnitCost: number | '' = '';
  newUnitCostCurrency = 'USD';
  newOriginCountry = '';
  newDestinationCountry = '';
  newPackagingType = '';
  newLoadingPort = '';
  newValidityPeriod = '';
  newProductStage = 1;
  newProductMode = 'physical';
  newProductPaymentMethod = '';

  pipelineStages = PIPELINE_STAGES;
  pipelineStagesMap: { [key: number]: string } = {
    1: 'RFQ', 2: 'LOI & BCL', 3: 'ICPO', 4: 'Signed SPA', 
    5: 'Active L/C', 6: 'SGS REPORT', 7: 'Bill of Lading', 8: 'PAID', 9: 'Completed'
  };

  constructor(
    private route: ActivatedRoute,
    private api: ApiService,
    private authService: AuthService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private confirmSvc: ConfirmService,
    private router: Router,
    private toast: ToastService,
    private location: Location
  ) {}

  goBack() {
    if (this.router.url.startsWith('/individual')) {
      this.router.navigate(['/individual']);
      return;
    }
    this.router.navigate(['/firm/contacts']);
  }

  ngOnInit() {
    this.searchSub = this.searchSubject
      .pipe(debounceTime(250), distinctUntilChanged())
      .subscribe(() => {
        if (this.leadId) {
          this.loadDealsPage(1);
        }
      });

    this.route.paramMap.subscribe(params => {
      const leadRef = params.get('id') || '';
      if (leadRef) {
        this.currentLeadRef = leadRef;
        const parsed = Number(leadRef);
        this.leadId = !Number.isNaN(parsed) && parsed > 0 ? parsed : 0;
        this.currentPage = 1;
        this.currentFilter = 'all';
        this.dealSearchQuery = '';
        this.fetchLeadDetails(leadRef);
      }
    });
    // Load firm profile once for wizard pre-fills (origin country, loading port, currency)
    this.api.getFirmProfile().subscribe({
      next: (fp) => { this.firmProfile = fp; this.cdr.detectChanges(); },
      error: () => { /* non-fatal — wizard still works without pre-fills */ }
    });
  }

  ngOnDestroy() {
    this.searchSub?.unsubscribe();
    this.searchSubject.complete();
  }

  ensureMinimalLeadsLoaded() {
    if (this.hasLoadedMinimalLeads || this.loadingMinimalLeads) return;
    this.loadingMinimalLeads = true;
    this.api.getMinimalLeads().subscribe({
      next: (leads) => {
        this.allLeads = leads || [];
        this.hasLoadedMinimalLeads = true;
        this.loadingMinimalLeads = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Failed to load minimal leads for duplication', err);
        this.loadingMinimalLeads = false;
        this.cdr.detectChanges();
      }
    });
  }

  fetchLeadDetails(leadRef: string | number = this.currentLeadRef || this.leadId) {
    if (!leadRef) return;
    this.loading = true;
    this.errorMessage = '';
    this.api.getLeadSummary(leadRef).subscribe({
      next: (lead) => {
        this.zone.run(() => {
          try {
            if (!lead) {
              this.errorMessage = 'Empty lead data returned from server.';
              this.loading = false;
              return;
            }

            this.lead = lead;
            this.leadId = lead.id;
            if (lead.public_id && String(leadRef) !== lead.public_id) {
              const canonical = this.router.serializeUrl(
                this.router.createUrlTree(buildLeadRoute(lead.public_id, this.router.url), {
                  queryParams: this.route.snapshot.queryParams
                })
              );
              this.location.replaceState(canonical);
              this.currentLeadRef = lead.public_id;
            }
            if (!this.lead.products) {
              this.lead.products = [];
            }

            // Defensive Sort
            if (this.lead.platform_history && Array.isArray(this.lead.platform_history)) {
              this.lead.platform_history.sort((a,b) => {
                const dateA = a.date_added ? new Date(a.date_added).getTime() : 0;
                const dateB = b.date_added ? new Date(b.date_added).getTime() : 0;
                return dateB - dateA;
              });
            }

            this.statusReason = lead.scam_reason || '';
            this.statusRemarks = lead.remarks || '';
            this.selectedRole = lead.lead_role || 'Exporter';
            this.loadBuyerCompliance();
            this.loadKybAssessment();
            this.loadBuyerNotes();
            this.loadDealsPage(this.currentPage);

            this.loading = false;
            this.cdr.detectChanges();
          } catch (e) {
            console.error('Error processing lead data:', e);
            this.errorMessage = 'Error processing lead data. Please contact support.';
            this.loading = false;
            this.cdr.detectChanges();
          }
        });
      },
      error: (err) => {
        this.zone.run(() => {
          console.error('API Error:', err);
          this.errorMessage = err.status === 404 ? 'Lead not found.' : 'Failed to load details.';
          this.loading = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  loadDealsPage(page: number = this.currentPage) {
    if (!this.leadId) return;
    const reqSeq = ++this.dealsRequestSeq;
    this.dealsLoading = true;
    this.api.getLeadDealsPage(this.leadId, {
      status: this.currentFilter,
      q: this.dealSearchQuery,
      page,
      limit: this.dealsPageSize
    }).subscribe({
      next: (res: LeadDealsPageResult) => {
        this.zone.run(() => {
          if (reqSeq !== this.dealsRequestSeq) return;
          this.dealsPageItems = res.items || [];
          this.currentPage = res.page || 1;
          this.dealsFilteredTotal = res.filtered_total || 0;
          this.dealsTotalPages = res.total_pages || 0;
          this.allDealsTotalCount = res.all_count || 0;
          this.runningDealsTotalCount = res.running_count || 0;
          this.closedDealsTotalCount = res.closed_count || 0;
          this.archivedDealsCount = res.archived_count || 0;
          this.totalPipelineValueUsd = res.total_pipeline_value || 0;
          this.dealsLoading = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          if (reqSeq !== this.dealsRequestSeq) return;
          console.error('Failed to load deals page', err);
          this.dealsLoading = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  openProductTrash() {
    this.showProductTrashModal = true;
    this.cdr.detectChanges();
  }

  onProductRestored() {
    this.loadDealsPage(this.currentPage);
  }

  loadBuyerCompliance(): void {
    if (!this.leadId) return;
    this.api.getLeadComplianceStatus(this.leadId).subscribe({
      next: (res) => {
        this.zone.run(() => {
          this.buyerComplianceStatus = res;
          if (this.lead && res?.status) {
            this.lead.sanctions_status = res.overridden ? 'CLEAR' : res.status;
          }
          if (this.lead && res?.lead_status) {
            this.lead.status = res.lead_status;
          }
          this.cdr.detectChanges();
        });
      },
      error: () => {}
    });
  }

  screenBuyer(): void {
    if (!this.leadId || this.isScreeningBuyer) return;
    this.isScreeningBuyer = true;
    this.api.screenLeadBuyer(this.leadId).pipe(
      finalize(() => this.zone.run(() => { this.isScreeningBuyer = false; this.cdr.detectChanges(); }))
    ).subscribe({
      next: (res) => {
        this.zone.run(() => {
          if (this.lead) {
            if (res?.sanctions_status) this.lead.sanctions_status = res.sanctions_status;
            if (res?.lead_status) this.lead.status = res.lead_status;
          }
          this.loadBuyerCompliance();
          this.loadKybAssessment();
          this.kybRefreshTick++;
          if (res?.engine_mode === 'API_ERROR' || res?.sanctions_status === 'ERROR') {
            this.toast.error(res?.error_message || 'Live sanctions watchlist returned an API error (0 tokens charged).');
          } else if ((res?.tokens_used ?? 0) > 0) {
            this.toast.success(`Buyer screening updated (-${res.tokens_used} token).`);
          } else {
            this.toast.success('Buyer sanctions screening updated.');
          }
        });
      },
      error: (err) => {
        this.toast.error(err?.error?.error || 'Buyer screening failed.');
      }
    });
  }

  refreshBuyerNews(): void {
    if (!this.leadId || this.isRefreshingNews) return;
    this.isRefreshingNews = true;
    this.api.refreshLeadOSINT(this.leadId).pipe(
      finalize(() => this.zone.run(() => { this.isRefreshingNews = false; this.cdr.detectChanges(); }))
    ).subscribe({
      next: (res) => {
        this.zone.run(() => {
          this.loadBuyerCompliance();
          if (res?.osint_result?.status === 'UNAVAILABLE') {
            this.toast.warning('News & AI service is still temporarily busy. Please try again in a minute.');
          } else {
            this.toast.success('Background news check updated (0 tokens used).');
          }
        });
      },
      error: (err) => {
        this.toast.error(err?.error?.error || 'Failed to refresh background news.');
      }
    });
  }

  private pickActiveBuyerScreeningLog(): SanctionsScreeningLog | null {
    const buyer = this.buyerComplianceStatus?.buyer;
    const person = this.buyerComplianceStatus?.person;
    for (const target of ['MATCH', 'POSSIBLE']) {
      if (buyer && !buyer.overridden && buyer.status === target && buyer.latest_log) return buyer.latest_log;
      if (person && !person.overridden && person.status === target && person.latest_log) return person.latest_log;
    }
    return this.buyerComplianceStatus?.latest_log || buyer?.latest_log || person?.latest_log || null;
  }

  openBuyerMatchModal(specificLog?: SanctionsScreeningLog): void {
    const log = specificLog || this.pickActiveBuyerScreeningLog();
    if (log) {
      this.buyerScreeningLog = log;
      this.showBuyerMatchModal = true;
    }
  }

  openBuyerOverrideModal(specificLog?: SanctionsScreeningLog): void {
    const log = specificLog || this.pickActiveBuyerScreeningLog();
    if (log) {
      this.buyerScreeningLog = log;
      this.showBuyerOverrideModal = true;
    }
  }

  onBuyerOverrideRequested(log: SanctionsScreeningLog): void {
    this.showBuyerMatchModal = false;
    this.buyerScreeningLog = log;
    this.showBuyerOverrideModal = true;
  }

  onBuyerOverrideSubmitted(): void {
    this.showBuyerOverrideModal = false;
    this.buyerScreeningLog = null;
    this.loadBuyerCompliance();
    this.fetchLeadDetails();
    this.toast.success('Compliance override saved and synced to deals.');
  }

  flagAsScam(reasonOverride?: string): void {
    const reason = (reasonOverride ?? this.statusReason ?? '').trim();
    if (!reason) {
      this.toast.error('Enter a brief reason before flagging this buyer.');
      return;
    }
    this.statusReason = reason;
    this.isSaving = true;
    this.api.updateLeadStatus(this.leadId, 'scam', reason, this.statusRemarks, this.selectedRole).pipe(
      finalize(() => this.zone.run(() => { this.isSaving = false; this.cdr.detectChanges(); }))
    ).subscribe({
      next: (updatedLead) => {
        this.zone.run(() => {
          this.lead = updatedLead;
          this.showScamForm = false;
          this.toast.warning('Contact flagged as Fraud / Scam.');
        });
      },
      error: () => this.toast.error('Failed to flag contact.')
    });
  }

  clearScamFlag(): void {
    this.isSaving = true;
    this.api.updateLeadStatus(this.leadId, 'potential', '', this.statusRemarks, this.selectedRole).pipe(
      finalize(() => this.zone.run(() => { this.isSaving = false; this.cdr.detectChanges(); }))
    ).subscribe({
      next: (updatedLead) => {
        this.zone.run(() => {
          this.lead = updatedLead;
          this.statusReason = '';
          this.loadBuyerCompliance();
          this.toast.success('Scam flag cleared.');
        });
      },
      error: () => this.toast.error('Failed to clear flag.')
    });
  }

  getStatusBadgeClass(status: string): string {
    const s = status ? status.toLowerCase() : 'potential';
    switch (s) {
      case 'scam': return 'badge-danger';
      case 'suspicious': return 'badge-warning';
      case 'verified': return 'badge-success';
      default: return 'badge-potential';
    }
  }

  getRoleBadgeClass(role: string): string {
    const r = role ? role.toLowerCase() : '';
    if (r.includes('exporter')) return 'badge-exporter';
    if (r.includes('importer')) return 'badge-importer';
    if (r.includes('broker')) return 'badge-broker';
    if (r.includes('mandate')) return 'badge-mandate';
    return 'badge-other';
  }



  private formatTitleCase(str: string | undefined): string {
    return normalizeSmartTitle(str);
  }

  onProductNameChange() { this.newProductName = normalizeSmartTitle(this.newProductName); }
  
  onCategoryChange() {
    this.showOtherCategory = this.newProductCategory === 'Other';
    this.subCategoryOptions = this.eximCategories[this.newProductCategory] || [];
    this.newProductSubCategory = '';
    this.showOtherSubCategory = false;
  }

  onSubCategoryChange() {
    this.showOtherSubCategory = this.newProductSubCategory === 'Other';
  }

  onDestinationPortChange() { this.newProductDestinationPort = this.formatTitleCase(this.newProductDestinationPort); }
  onEditNameChange() { this.editProductName = this.formatTitleCase(this.editProductName); }
  
  onEditCategoryChange() {
    this.showEditOtherCategory = this.editProductCategory === 'Other';
    this.editSubCategoryOptions = this.eximCategories[this.editProductCategory] || [];
    this.editProductSubCategory = '';
    this.showEditOtherSubCategory = false;
  }

  onEditSubCategoryChange() {
    this.showEditOtherSubCategory = this.editProductSubCategory === 'Other';
  }

  onEditDestinationPortChange() { this.editProductDestinationPort = this.formatTitleCase(this.editProductDestinationPort); }


  // ── Wizard callbacks ─────────────────────────────────────────────────────
  // Add Deal Wizard
  openAddDealWizard(): void {
    // Intentionally keeping the draft intact here provides an "auto-save" experience.
    // If the user accidentally closes the modal, their progress is preserved.
    // The draft is only cleared upon successful deal creation in onDealCreated().
    this.showWizard = true;
  }

  closeWizard(): void {
    this.showWizard = false;
  }

  // Edit Deal Modal
  openEditModal(product: any): void {
    this.editingProduct = product;
  }

  onProductUpdated(updatedProduct: any): void {
    this.editingProduct = null;
    this.loadDealsPage(this.currentPage);
    this.toast.success('Deal details updated successfully.');
  }

  /** Called when wizard creates a deal; refresh list (router navigation happens inside wizard). */
  onDealCreated(product: LeadProduct) {
    this.zone.run(() => {
      this.showWizard = false;
      this.wizardDraft = blankDraft();  // reset for next time
      this.loadDealsPage(1);
      this.cdr.detectChanges();
    });
  }

  addProduct() {
    if (!this.newProductName || this.isAddingProduct) return;
    
    this.isAddingProduct = true;
    const payload = {
      product_name: normalizeSmartTitle(this.newProductName),
      category: cleanSingleLine(this.newProductCategory),
      sub_category: cleanSingleLine(this.newProductSubCategory),
      destination_port: normalizePortNameOrCode(this.newProductDestinationPort),
      specifications: normalizeSentence(this.newProductSpecs),
      incoterm: this.newProductIncoterm,
      estimated_qty: this.newEstimatedQty === '' ? 0 : this.newEstimatedQty,
      estimated_qty_unit: this.newEstimatedQtyUnit,
      target_price: this.newTargetPrice === '' ? 0 : this.newTargetPrice,
      target_currency: this.newTargetCurrency,
      estimated_unit_cost: this.newEstimatedUnitCost === '' ? 0 : this.newEstimatedUnitCost,
      unit_cost_currency: this.newUnitCostCurrency,
      origin_country: cleanSingleLine(this.newOriginCountry).toUpperCase(),
      destination_country: cleanSingleLine(this.newDestinationCountry).toUpperCase(),
      packaging_type: this.newPackagingType,
      loading_port: normalizePortNameOrCode(this.newLoadingPort),
      validity_period: this.newValidityPeriod
    };

    this.isSaving = true;
    this.api.addLeadProduct(this.leadId, payload).pipe(
      finalize(() => {
        this.isSaving = false;
        this.isAddingProduct = false;
      })
    ).subscribe({
      next: (product) => {
        this.zone.run(() => {
          this.newProductName = '';
          this.newProductCategory = '';
          this.newProductSubCategory = '';
          this.showOtherCategory = false;
          this.showOtherSubCategory = false;
          this.newProductDestinationPort = '';
          this.newProductSpecs = '';
          this.newProductIncoterm = 'FOB';
          this.newEstimatedQty = '';
          this.newTargetPrice = '';
          this.newEstimatedUnitCost = '';
          this.newOriginCountry = '';
          this.newDestinationCountry = '';
          this.newPackagingType = '';
          this.newLoadingPort = '';
          this.newValidityPeriod = '';
          this.loadDealsPage(1);
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error(err);
        this.cdr.detectChanges();
      }
    });
  }

  trackByProductId(index: number, product: LeadProduct) {
    return product.id;
  }

  get canViewArchive(): boolean {
    const role = (this.authService.getUserRole() || '').toLowerCase();
    return role === 'firm_owner' || role === 'individual' || role === 'manager' || role === 'super_admin';
  }

  get assignedOwnerLabel(): string {
    const name = String(this.lead?.owner_name || '').trim();
    if (!name) return 'Unassigned';
    const roleLabel = formatOwnerRole(this.lead?.owner_role);
    const base = roleLabel ? `${name} (${roleLabel})` : name;
    const mgr = String(this.lead?.owner_manager_name || '').trim();
    return mgr ? `${base} · Manager: ${mgr}` : base;
  }

  get canReassignLead(): boolean {
    const role = (this.authService.getUserRole() || '').toLowerCase();
    return role === 'firm_owner' || role === 'manager' || role === 'super_admin';
  }

  openReassignLeadModal(): void {
    if (!this.lead?.id) return;
    this.showReassignLeadModal = true;
    this.loadingLeadOwners = true;
    this.reassignLeadError = '';
    this.selectedLeadOwnerId = (this.lead as any)?.user_id || 0;
    this.accessControl.getAssignableUsers().subscribe({
      next: (users) => {
        this.zone.run(() => {
          this.leadAssignableUsers = Array.isArray(users) ? users : [];
          if (!this.selectedLeadOwnerId && this.leadAssignableUsers.length > 0) {
            this.selectedLeadOwnerId = this.leadAssignableUsers[0].id;
          }
          this.loadingLeadOwners = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.reassignLeadError = err?.error?.error || 'Failed to load eligible owners.';
          this.loadingLeadOwners = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  submitReassignLead(): void {
    if (!this.lead?.id || !this.selectedLeadOwnerId) return;
    this.savingLeadOwner = true;
    this.reassignLeadError = '';
    this.accessControl.reassignLeadOwner(this.lead.id, this.selectedLeadOwnerId).subscribe({
      next: (res) => {
        this.zone.run(() => {
          if (this.lead) {
            this.lead.user_id = res.owner_user_id;
            this.lead.owner_name = res.owner_name;
            this.lead.owner_role = res.owner_role;
            this.lead.owner_manager_name = res.owner_manager_name || '';
          }
          this.savingLeadOwner = false;
          this.showReassignLeadModal = false;
          this.toast.success(`Buyer lead assigned to ${res.owner_name}`);
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.reassignLeadError = err?.error?.error || 'Failed to reassign buyer lead.';
          this.savingLeadOwner = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  async removeProduct(id: number) {
    const isEmployee = (this.authService.getUserRole() || '').toLowerCase() === 'employee';
    const confirmed = await this.confirmSvc.confirm({
      title: 'Archive Deal?',
      message: 'This will move the deal to the Archive Bin with an audit log. Managers and the Firm Owner can restore it anytime.',
      type: 'danger',
      confirmLabel: 'Archive Deal',
      cancelLabel: 'Keep Deal'
    });

    if (!confirmed) return;

    const reasonInput = window.prompt(
      isEmployee
        ? 'Reason for archiving (required — e.g. fake inquiry, duplicate deal):'
        : 'Reason for archiving (optional — e.g. fake inquiry, duplicate deal):',
      ''
    );
    if (reasonInput === null) return;
    const reason = reasonInput.trim();
    if (isEmployee && !reason) {
      this.toast.error('Please enter a short reason before archiving this deal.');
      return;
    }

    this.api.removeLeadProduct(id, reason).subscribe({
      next: () => {
        this.zone.run(() => {
          this.toast.success('Deal archived successfully');
          this.loadDealsPage(this.currentPage);
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error(err);
        this.toast.error(err?.error?.error || 'Failed to archive deal');
      }
    });
  }

  openDuplicatePanel(product: any) {
    this.isDuplicatingDealId = product.id;
    this.duplicationTarget = 'same';
    this.duplicationTargetLeadId = null;
    this.ensureMinimalLeadsLoaded();
    this.cdr.detectChanges();
  }

  confirmDuplicate(product: any) {
    const targetLeadId = this.duplicationTarget === 'same' ? this.lead?.id : this.duplicationTargetLeadId;
    if (!targetLeadId) return;

    this.api.duplicateDeal(product.id, targetLeadId).subscribe({
      next: (clonedProduct) => {
        this.zone.run(() => {
          this.isDuplicatingDealId = null;
          this.cdr.detectChanges();
          
          // Toast fallback directly rendering native or custom
          const toast = document.createElement('div');
          toast.innerText = 'Deal duplicated — review and update the details for this new deal.';
          toast.style.cssText = 'position:fixed; bottom:20px; right:20px; background:#4ade80; color:#064e3b; padding:15px; border-radius:8px; font-weight:bold; box-shadow:0 4px 6px rgba(0,0,0,0.1); z-index:9999;';
          document.body.appendChild(toast);
          setTimeout(() => toast.remove(), 4000);

          // Route cleanly into the duplicated deal workspace using opaque public_id slugs
          const targetLeadRef =
            this.duplicationTarget === 'same'
              ? (this.lead?.public_id || this.lead?.id || targetLeadId)
              : (this.allLeads.find(l => l.id === targetLeadId)?.public_id || targetLeadId);
          const clonedDealRef = clonedProduct.public_id || clonedProduct.id;
          this.router.navigate(buildDealRoute(targetLeadRef, clonedDealRef, this.router.url));
        });
      },
      error: (err) => {
        console.error('Duplication failed', err);
        alert('Failed to duplicate deal.');
      }
    });
  }

  openDocument(doc: ProductDocument) {
    const url = `http://localhost:8080/${doc.file_path}`;
    window.open(url, '_blank');
  }

  getPlatformBadgeClass(platform: string): string {
    const p = platform.toLowerCase();
    if(p.includes('linkedin')) return 'badge-linkedin';
    if(p.includes('whatsapp')) return 'badge-whatsapp';
    if(p.includes('go4')) return 'badge-go4worldbusiness';
    return 'badge-other';
  }

  toggleIncotermDropdown() { this.incotermDropdownOpen = !this.incotermDropdownOpen; }
  selectIncoterm(option: string) {
    this.newProductIncoterm = option;
    this.incotermDropdownOpen = false;
  }

  hideIncotermDropdownWithDelay() {
    setTimeout(() => { this.incotermDropdownOpen = false; }, 200);
  }

  startEdit(product: any) {
    this.editingProductId = product.id;
    this.editProductName = product.product_name;
    const isPredefined = this.eximCategories[product.category];
    if (isPredefined) {
      this.editProductCategory = product.category;
      this.showEditOtherCategory = false;
      this.editSubCategoryOptions = this.eximCategories[product.category] || [];
    } else if (product.category) {
      this.editProductCategory = product.category;
      this.showEditOtherCategory = true;
      this.editSubCategoryOptions = [];
    }
    this.editProductSubCategory = product.sub_category || '';
    this.showEditOtherSubCategory = false;
    this.editProductDestinationPort = product.destination_port || '';
    this.editProductSpecs = product.specifications || '';
    this.editProductIncoterm = product.incoterm || 'FOB';
  }

  cancelEdit() { this.editingProductId = null; }

  saveEdit(product: any) {
    if (!this.editProductName) return;
    const payload = {
      product_name: normalizeSmartTitle(this.editProductName),
      category: cleanSingleLine(this.editProductCategory),
      sub_category: cleanSingleLine(this.editProductSubCategory),
      destination_port: normalizePortNameOrCode(this.editProductDestinationPort),
      specifications: normalizeSentence(this.editProductSpecs),
      incoterm: this.editProductIncoterm
    };

    const originalProduct = { ...product };
    const index = this.dealsPageItems.findIndex(p => p.id === product.id);
    if (index !== -1) {
      this.dealsPageItems[index] = { ...product, ...payload };
    }
    
    this.editingProductId = null;
    this.isSaving = true;

    this.api.updateLeadProduct(product.id, payload).pipe(
      finalize(() => this.isSaving = false)
    ).subscribe({
      next: (updatedProduct) => {
        this.zone.run(() => {
          const idx = this.dealsPageItems.findIndex(p => p.id === product.id);
          if (idx !== -1) {
            this.dealsPageItems[idx] = updatedProduct;
          }
          this.loadDealsPage(this.currentPage);
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error('Update failed:', err);
        this.zone.run(() => {
          const idx = this.dealsPageItems.findIndex(p => p.id === product.id);
          if (idx !== -1) {
            this.dealsPageItems[idx] = originalProduct;
            this.cdr.detectChanges();
          }
        });
      }
    });
  }

  selectEditIncoterm(option: string) {
    this.editProductIncoterm = option;
    this.editIncotermDropdownOpen = false;
  }

  hideEditIncotermDropdownWithDelay() {
    setTimeout(() => { this.editIncotermDropdownOpen = false; }, 200);
  }
}
