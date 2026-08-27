import { Component, OnInit, ChangeDetectorRef, NgZone, HostListener, ViewChild, ElementRef, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterModule, Router } from '@angular/router';
import { ApiService } from '../../core/services/api.service';
import { ShortcutService } from '../../core/services/shortcut.service';
import { ConfirmService } from '../../shared/components/confirm-modal/confirm.service';
import { ToastService } from '../../core/services/toast.service';
import { Lead } from '../../core/models/lead.interface';
import { LeadProduct } from '../../core/models/lead-product.interface';
import { ProductDocument } from '../../core/models/product-document.interface';
import { finalize, debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { Subject } from 'rxjs';
import { PIPELINE_STAGES } from '../../core/constants/pipeline.constants';

import { ComplianceRule, ComplianceResult } from '../../core/models/compliance-rule.interface';
import { DealCosts } from '../../core/models/deal-costs.interface';
import { COUNTRIES } from '../../core/constants/countries.constants';

import { CommandPaletteComponent, CommandCategory, CommandItem } from './components/command-palette/command-palette.component';
import { ContextualHelpDrawerComponent } from './components/contextual-help-drawer/contextual-help-drawer.component';
import { DealHeaderComponent } from './components/deal-header/deal-header.component';
import { PnlAccordionComponent } from './components/pnl-accordion/pnl-accordion.component';
import { ComplianceAccordionComponent } from './components/compliance-accordion/compliance-accordion.component';
import { DealNotesAccordionComponent } from './components/deal-notes-accordion/deal-notes-accordion.component';
import { ActivityLogComponent } from './components/activity-log/activity-log.component';
import { ShipmentDetailsAccordionComponent } from './components/shipment-details-accordion/shipment-details-accordion.component';
import { MatchIntelligenceCardComponent } from '../../shared/components/match-intelligence-card/match-intelligence-card.component';
import { ComplianceOverrideModalComponent } from '../../shared/components/compliance-override-modal/compliance-override-modal.component';
import { SanctionsScreeningLog } from '../../core/models/sanctions-screening-log.interface';
import { ProductIntelligenceModalComponent } from './components/product-intelligence-modal/product-intelligence-modal.component';
import { ShipmentTimelineComponent } from '../shipments/components/shipment-timeline/shipment-timeline';
import { ShipmentService, Shipment } from '../../core/services/shipment';

@Component({
  selector: 'app-deal-workspace',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, CommandPaletteComponent, ContextualHelpDrawerComponent, DealHeaderComponent, PnlAccordionComponent, ComplianceAccordionComponent, DealNotesAccordionComponent, ActivityLogComponent, ShipmentDetailsAccordionComponent, MatchIntelligenceCardComponent, ComplianceOverrideModalComponent, ProductIntelligenceModalComponent, ShipmentTimelineComponent],
  templateUrl: './deal-workspace.component.html',
  styleUrls: ['./deal-workspace.css']
})
export class DealWorkspaceComponent implements OnInit {
  leadId!: number;
  dealId!: number;
  lead: Lead | null = null;
  product: LeadProduct | null = null;
  firmProfile: any = null;
  activeShipment: Shipment | null = null;
  linkBlNumber = '';
  isLinkingShipment = false;
  private shipmentService = inject(ShipmentService);

  @ViewChild('activityLog') activityLogComponent!: ActivityLogComponent;
  @ViewChild('actionCardFileInput') actionCardFileInput!: ElementRef<HTMLInputElement>;

  loading = true;
  errorMessage = '';

  viewingStageId = 1;
  isUpdatingProduct = false;
  isUploadingDoc = false;
  isDeletingDoc = false;
  isSettingPayment = false;
  actionCardLoading = false;
  actionCardUploadSlot = '';
  
  showProductIntelligence = false;
  activeAcademyTab: 'process' | 'docs' | 'incoterms' = 'process';

  // Physical Export Pipeline Phases
  pipelineStages = PIPELINE_STAGES;
  readonly PHASE_LABELS: { [key: number]: string } = {
    1: 'Buyer Qualification',
    2: 'Payment Arrangement',
    3: 'Pre-Shipment',
    4: 'Export Clearance',
    5: 'Shipment',
    6: 'Post-Shipment',
    7: 'Payment Collection'
  };

  readonly PHASE_DESCRIPTIONS: { [key: number]: string } = {
    1: 'You have a buyer interested in your product. Your goal here is to agree on price and terms, then send a formal Proforma Invoice. The buyer uses the PI to arrange payment or open a Letter of Credit at their bank. Do not move to Phase 2 until the buyer has confirmed they accept your PI.',
    2: 'The buyer is now arranging to pay you. If paying by TT Advance they will wire the money. If paying by Letter of Credit their bank will issue an LC via SWIFT. Wait for written or bank confirmation before preparing the shipment.',
    3: 'Goods are being prepared for export. Arrange quality inspection if your buyer or their LC requires it. Pack goods into containers or bags. Generate the Packing List for your freight forwarder. Send Shipping Instructions so your forwarder knows exactly how to handle the cargo.',
    4: 'Your Customs House Agent (CHA) or freight forwarder files the export declaration with your country\'s customs. In India this is the Shipping Bill on ICEGATE. Goods cannot leave the country without customs approval. Upload the approved Shipping Bill when your CHA confirms clearance.',
    5: 'Your goods are being loaded onto the vessel. The shipping line will send you a Bill of Lading draft — check every field against your PI and LC before approving. Any error causes LC payment rejection. Upload the final BL the moment you receive it.',
    6: 'The vessel has sailed. Generate the final Commercial Invoice using the actual BL number and ship date. Get the Certificate of Origin stamped by your Chamber of Commerce. Every document must be consistent — the bank rejects the entire presentation if anything conflicts.',
    7: 'Present all documents to your bank (for LC payment) or send directly to your buyer (for TT balance). Once payment arrives in your bank account, mark it received to close the deal.'
  };

  readonly ADVANCE_LABELS: { [key: number]: string } = {
    1: 'Confirmed — move to Payment Arrangement →',
    2: 'Payment confirmed — move to Pre-Shipment →',
    3: 'Goods ready — move to Export Clearance →',
    4: 'Cleared — move to Shipment →',
    5: 'BL received — move to Post-Shipment Docs →',
    6: 'Documents ready — move to Payment Collection →',
    7: 'Payment received — close deal →'
  };

  readonly PAYMENT_OPTIONS = [
    { value: 'TT Advance', label: 'TT Advance', icon: '⚡', desc: 'Buyer wires funds before shipment' },
    { value: 'Letter of Credit', label: 'Letter of Credit', icon: '🏛️', desc: 'Bank guarantee — safest option' },
    { value: 'DP', label: 'DP', icon: '📄', desc: 'Documents Against Payment' },
    { value: 'DA', label: 'DA', icon: '🤝', desc: 'Documents Against Acceptance' },
  ];

  readonly PHASE_DOC_CARDS: { [key: number]: { key: string; name: string; type: 'generated' | 'upload'; docType?: string; required: boolean; indiaOnly?: boolean }[] } = {
    1: [
      { key: 'quotation',       name: 'Quotation',         type: 'generated', docType: 'Quotation',        required: false },
      { key: 'proforma_invoice',name: 'Proforma Invoice',  type: 'generated', docType: 'ProformaInvoice',  required: true },
      { key: 'sales_contract',  name: 'Sales Contract',    type: 'generated', docType: 'SalesContract',    required: true },
    ],
    2: [
      { key: 'lc',               name: 'Letter of Credit',      type: 'upload',    required: true },
      { key: 'lc_compliance_report', name: 'LC Compliance Report', type: 'generated', docType: 'LcComplianceReport', required: false },
    ],
    3: [
      { key: 'inspection_cert', name: 'Inspection Certificate',    type: 'upload',    required: false },
      { key: 'phytosanitary',   name: 'Phytosanitary Certificate', type: 'upload',    required: false },
      { key: 'packing_list',    name: 'Packing List',              type: 'generated', docType: 'PackingList', required: true },
      { key: 'shipping_instructions', name: 'Shipping Instructions', type: 'generated', docType: 'ShippingInstructions', required: true },
    ],
    4: [
      { key: 'shipping_bill',   name: 'Shipping Bill',     type: 'upload',    required: true },
      { key: 'eway_bill',       name: 'e-Way Bill',        type: 'upload',    required: false, indiaOnly: true },
    ],
    5: [
      { key: 'bl_draft',        name: 'BL Draft',          type: 'upload',    required: true },
      { key: 'bill_of_lading',  name: 'Final Bill of Lading', type: 'upload', required: true },
    ],
    6: [
      { key: 'commercial_invoice', name: 'Commercial Invoice',   type: 'generated', docType: 'CommercialInvoice',  required: true },
      { key: 'coo',                name: 'Certificate of Origin', type: 'generated', docType: 'CertificateOfOrigin', required: true },
      { key: 'non_dg_declaration', name: 'Non-DG Declaration',   type: 'generated', docType: 'NonDgDeclaration',   required: false },
      { key: 'insurance_cert',     name: 'Insurance Certificate', type: 'upload',    required: false },
    ],
    7: [
      { key: 'bank_cover_letter', name: 'Bank Cover Letter', type: 'generated', docType: 'BankCoverLetter',  required: true },
      { key: 'bill_of_exchange',  name: 'Bill of Exchange',  type: 'generated', docType: 'BillOfExchange',  required: false },
      { key: 'ebrc',              name: 'eBRC',              type: 'upload',    required: false, indiaOnly: true },
    ],
  };

  isRfqModalOpen = false;
  isSaving = false;
  rfqQuantity = '';
  rfqQuality = '';
  rfqDuration = '';
  editingRfq = false;

  getPhaseCompletionDate(phaseId: number): string | null {
    if (!this.product?.stage_history) return null;
    const history = this.product.stage_history.find(h => h.stage_id === phaseId);
    if (!history) return null;
    const date = new Date(history.created_at);
    return `Done ${date.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })}`;
  }

  // Real-time Deal Story Cache
  groupedStory: any[] = [];

  // Health Score System
  showHealthPanel = false;
  healthBreakdown: any[] = [];
  fetchingHealth = false;

  showRevertConfirm = false;

  @HostListener('document:click', ['$event'])
  onClickOutside(event: Event) {
    // If the click is outside the revert button container, close the confirm
    const target = event.target as HTMLElement;
    if (this.showRevertConfirm && !target.closest('.revert-container')) {
      this.showRevertConfirm = false;
    }
  }

  // Inline Document Vault Data
  // ─── DOCUMENTS SECTION STATE ───
  selectedDocTabPhase = 1;

  // Compliance Engine
  complianceRule: ComplianceRule | null = null;
  complianceMessage: string = '';
  originFullName: string = '';
  destinationFullName: string = '';
  isFetchingCompliance: boolean = false;
  showComplianceCheck: boolean = false;

  // Tabs
  activeTab: 'OVERVIEW' | 'COMPLIANCE' = 'OVERVIEW';

  // Compliance
  complianceStatus: any = null;
  showMatchIntelligenceModal = false;
  selectedScreeningLog: SanctionsScreeningLog | null = null;

  showOverrideModal = false;
  overrideLog: SanctionsScreeningLog | null = null;

  // P&L Engine
  dealCosts: DealCosts | null = null;
  editingCosts = false;

  // Command Palette & Contextual Help
  isCommandPaletteOpen = false;
  isHelpDrawerOpen = false;
  commandCategories: CommandCategory[] = [];
  costsForm: Partial<DealCosts> & { manual_fx_rate?: number | null } = {};
  savingCosts = false;
  readonly costCurrencies = ['USD', 'EUR', 'GBP', 'AED', 'INR', 'CNY', 'AUD', 'CAD', 'SGD', 'JPY', 'CHF', 'ZAR', 'BRL', 'NGN', 'KES', 'MYR', 'THB', 'IDR', 'PKR', 'BDT'];
  
  estimatedRevenue: number | null = null;
  totalCosts: number = 0;
  actualTotalCosts: number = 0;
  grossProfit: number = 0;
  actualGrossProfit: number = 0;
  marginPercentage: number = 0;
  actualMarginPercentage: number = 0;
  hasActualCosts: boolean = false;
  
  // Live FX Margin Tracking
  liveMarginPercentage: number | null = null;
  showMarginAlert: boolean = false;
  liveExchangeRate: number | null = null;
  liveGrossProfit: number | null = null;
  liveEstimatedRevenue: number | null = null;

  // India Compliance (only rendered when firmProfile.firm_country === 'IN')
  showPaymentConfirm = false;
  markingPayment = false;

  // Share Deal State
  showSharePopup = false;
  shareUrl = '';
  isGeneratingToken = false;
  showInviteModal = false;
  showShareTokenModal = false;
  dataPackUrl = '';
  isGeneratingDataPack = false;
  showDataPackModal = false;



  // Notes state
  dealNotes = '';
  dealNotesSavingStatus: 'idle' | 'saving' | 'saved' | 'error' = 'idle';
  private notesSubject = new Subject<string>();

  // Accordion expansion states
  isPnlExpanded = false;
  isComplianceExpanded = false;
  isNotesExpanded = false;
  isShipmentExpanded = false;
  shipmentSavingStatus: 'idle' | 'saving' | 'saved' | 'error' = 'idle';

  // Document/Generation UI
  generatedDocs: any[] = [];


  manualConfirmations: string[] = [];

  // ── Guided Tour (First Run) ──
	showGuidedTour = false;
	tourStep = 1;
	isScreening = false;
  isDownloadingCompliancePdf = false;
  isViewingCompliancePdf = false;

	loadComplianceStatus() {
    if (!this.product) return;
    this.api.getDealComplianceStatus(this.product.id).subscribe({
      next: (status) => {
        this.zone.run(() => {
          this.complianceStatus = status;
          this.cdr.detectChanges();
        });
      },
			error: (e) => console.error('Could not load compliance status', e)
		});
	}

	get hasPendingOfac50(): boolean {
		if (!this.complianceStatus?.entities) return false;
		return Object.values(this.complianceStatus.entities).some((e: any) => e.ofac50_status === 'PENDING');
	}

	downloadComplianceCertificate() {
		if (!this.product || this.hasPendingOfac50 || this.isDownloadingCompliancePdf) return;
		this.isDownloadingCompliancePdf = true;
		this.api.getComplianceCertificatePdf(this.product.id).pipe(
			finalize(() => {
				this.isDownloadingCompliancePdf = false;
				this.cdr.detectChanges();
			})
		).subscribe({
			next: (blob) => {
				const url = window.URL.createObjectURL(blob);
				const a = document.createElement('a');
				a.href = url;
				a.download = `Compliance_Certificate_${this.product?.id}.pdf`;
				a.click();
				window.URL.revokeObjectURL(url);
				this.toast.success('Compliance Certificate downloaded successfully.');
			},
			error: (e) => {
				this.toast.error('Failed to download Compliance Certificate.');
				console.error(e);
			}
		});
	}

	viewComplianceCertificate() {
		if (!this.product || this.hasPendingOfac50 || this.isViewingCompliancePdf) return;
		this.isViewingCompliancePdf = true;

		// Open window immediately to prevent popup blocker
		const newWindow = window.open('', '_blank');
		if (newWindow) {
			newWindow.document.write('<div style="display:flex;justify-content:center;align-items:center;height:100vh;font-family:sans-serif;color:#333;background:#f8f9fa;">Generating Compliance Report... Please wait.</div>');
		}

		this.api.getComplianceCertificatePdf(this.product.id).pipe(
			finalize(() => {
				this.isViewingCompliancePdf = false;
				this.cdr.detectChanges();
			})
		).subscribe({
			next: (blob) => {
				const url = window.URL.createObjectURL(blob);
				if (newWindow) {
					newWindow.location.href = url;
				} else {
					window.open(url, '_blank');
				}
				// Clean up the object URL after a while so the browser can GC it,
				// but give the new tab time to load it first.
				setTimeout(() => window.URL.revokeObjectURL(url), 10000);
			},
			error: (e) => {
				if (newWindow) {
					newWindow.close();
				}
				this.toast.error('Failed to generate Compliance Certificate.');
				console.error(e);
			}
		});
	}

	getPossibleEntities(): any[] {
    if (!this.complianceStatus?.entities) return [];
    return Object.values(this.complianceStatus.entities).filter((e: any) => e.status === 'POSSIBLE' && !e.overridden);
  }

  getMatchedEntities(): any[] {
    if (!this.complianceStatus?.entities) return [];
    return Object.values(this.complianceStatus.entities).filter((e: any) => e.status === 'MATCH' && !e.overridden);
  }

  getOfac50MatchEntities(): any[] {
    if (!this.complianceStatus?.entities) return [];
    return Object.values(this.complianceStatus.entities).filter((e: any) => e.ofac50_status === 'MATCH' && !e.overridden);
  }

  getPendingOfac50Entities(): any[] {
    if (!this.complianceStatus?.entities) return [];
    return Object.values(this.complianceStatus.entities).filter((e: any) => e.ofac50_status === 'PENDING');
  }

  openMatchIntelligenceForFirstPossible() {
    const possible = this.getPossibleEntities();
    if (possible.length > 0) {
      this.selectedScreeningLog = possible[0] as SanctionsScreeningLog;
      this.showMatchIntelligenceModal = true;
    }
  }

  requestOverride() {
    const matched = this.getMatchedEntities();
    if (matched.length > 0) {
      this.overrideLog = matched[0] as SanctionsScreeningLog;
      this.showOverrideModal = true;
    }
  }

  closeOverrideModal() {
    this.showOverrideModal = false;
    this.overrideLog = null;
  }

  onOverrideSubmitted() {
    this.closeOverrideModal();
    // Reload compliance status to reflect the override
    this.loadComplianceStatus();
    // Re-fetch the product health and workspace details to refresh overall status
    this.fetchWorkspaceDetails();
  }

  closeMatchIntelligenceModal() {
    this.showMatchIntelligenceModal = false;
    this.selectedScreeningLog = null;
  }

  onOverrideRequested(log: SanctionsScreeningLog) {
    this.closeMatchIntelligenceModal();
    this.overrideLog = log;
    this.showOverrideModal = true;
  }

  // ── "What To Do Now" Action Card ──
  getActionCardState(): any {
    if (!this.product) return null;
    const stage = this.product.pipeline_stage || 1;

    const piDoc = this.generatedDocs.find(d => d.doc_type === 'PI' || d.doc_type === 'ProformaInvoice');

    // CONDITION 12 — Deal closed
    if (stage >= 8 || (stage === 7 && this.product.payment_received_at)) {
      return {
        conditionId: 12, eyebrow: 'DEAL COMPLETE', eyebrowColor: '#27C97E',
        title: 'Payment received \u2014 this deal is closed',
        explanation: 'Congratulations. All phases complete. Documents are archived in your vault.',
        buttonLabel: '', accentColor: '#27C97E',
        cardBg: 'rgba(39,201,126,0.07)', borderColor: '#27C97E', isComplete: true
      };
    }

    // CONDITION 1 — Phase 1, no PI
    if (stage === 1 && !piDoc) {
      return {
        conditionId: 1, eyebrow: 'PHASE 1 \u2014 NEXT ACTION', eyebrowColor: '#00C896',
        title: 'Generate your Proforma Invoice',
        explanation: 'Your buyer needs this to arrange payment or open a Letter of Credit. Takes one click.',
        buttonLabel: 'Generate PI', accentColor: '#00C896',
        cardBg: 'rgba(0,200,150,0.07)', borderColor: '#00C896', isComplete: false
      };
    }

    // CONDITION 2 — Phase 1, PI exists but not final
    if (stage === 1 && piDoc && piDoc.status !== 'final') {
      return {
        conditionId: 2, eyebrow: 'PHASE 1 \u2014 ACTION NEEDED', eyebrowColor: '#F6A623',
        title: 'Finalise your Proforma Invoice',
        explanation: 'PI has been generated. Review it carefully, then finalise it to give your buyer an official document.',
        buttonLabel: 'Finalise PI', accentColor: '#F6A623',
        cardBg: 'rgba(246,166,35,0.07)', borderColor: '#F6A623', isComplete: false
      };
    }

    // CONDITION 3 — Phase 1, PI is final
    if (stage === 1 && piDoc && piDoc.status === 'final') {
      return {
        conditionId: 3, eyebrow: 'PHASE 1 \u2014 READY TO ADVANCE', eyebrowColor: '#27C97E',
        title: 'PI finalised \u2014 confirm and move to payment',
        explanation: 'Your buyer has the Proforma Invoice. When they confirm the terms, advance to the Payment Arrangement phase.',
        buttonLabel: 'Advance to Phase 2 \u2192', accentColor: '#27C97E',
        cardBg: 'rgba(39,201,126,0.07)', borderColor: '#27C97E', isComplete: false
      };
    }

    // CONDITION 4 — Phase 2, no payment method
    if (stage === 2 && !this.product.payment_method) {
      return {
        conditionId: 4, eyebrow: 'PHASE 2 \u2014 FIRST STEP', eyebrowColor: '#4FACFE',
        title: 'Select how your buyer will pay',
        explanation: 'Payment method determines which documents are required for the rest of this deal.',
        buttonLabel: 'Set payment method', accentColor: '#4FACFE',
        cardBg: 'rgba(79,172,254,0.07)', borderColor: '#4FACFE', isComplete: false
      };
    }

    // CONDITION 5 — Phase 2, LC payment, no LC uploaded
    const lcDoc = this.getDocForSlot('lc');
    if (stage === 2 && this.product.payment_method === 'Letter of Credit' && !lcDoc) {
      return {
        conditionId: 5, eyebrow: 'PHASE 2 \u2014 WAITING', eyebrowColor: '#F6A623',
        title: 'Upload Letter of Credit when received',
        explanation: "Your buyer's bank will send the LC via SWIFT to your bank. Upload it here as soon as you receive it.",
        buttonLabel: 'Upload LC', accentColor: '#F6A623',
        cardBg: 'rgba(246,166,35,0.07)', borderColor: '#F6A623', isComplete: false,
        uploadDocSlot: 'lc'
      };
    }

    // CONDITION 6 — Phase 2, TT Advance OR LC uploaded
    if (stage === 2 && (this.product.payment_method === 'TT Advance' || (this.product.payment_method === 'Letter of Credit' && lcDoc))) {
      return {
        conditionId: 6, eyebrow: 'PHASE 2 \u2014 READY TO ADVANCE', eyebrowColor: '#27C97E',
        title: 'Payment confirmed \u2014 move to pre-shipment',
        explanation: 'Payment arrangement is in place. Begin preparing goods and shipment documentation.',
        buttonLabel: 'Advance to Phase 3 \u2192', accentColor: '#27C97E',
        cardBg: 'rgba(39,201,126,0.07)', borderColor: '#27C97E', isComplete: false
      };
    }

    // CONDITION 7 — Phase 3, no Packing List
    const packingList = this.generatedDocs.find(d => d.doc_type === 'PackingList');
    if (stage === 3 && !packingList) {
      return {
        conditionId: 7, eyebrow: 'PHASE 3 \u2014 NEXT ACTION', eyebrowColor: '#00C896',
        title: 'Generate your Packing List',
        explanation: 'Your freight forwarder needs this to book the container and arrange loading.',
        buttonLabel: 'Generate Packing List', accentColor: '#00C896',
        cardBg: 'rgba(0,200,150,0.07)', borderColor: '#00C896', isComplete: false
      };
    }

    // CONDITION 8 — Phase 4
    if (stage === 4) {
      return {
        conditionId: 8, eyebrow: 'PHASE 4 \u2014 ACTION NEEDED', eyebrowColor: '#4FACFE',
        title: 'Brief your Customs Agent for export clearance',
        explanation: 'Your CHA will file the export declaration. Upload the approved Shipping Bill when received.',
        buttonLabel: 'Upload Shipping Bill', accentColor: '#4FACFE',
        cardBg: 'rgba(79,172,254,0.07)', borderColor: '#4FACFE', isComplete: false,
        uploadDocSlot: 'shipping_bill'
      };
    }

    // CONDITION 9 — Phase 5, no BL
    const blDoc = this.getDocForSlot('bill_of_lading');
    if (stage === 5 && !blDoc) {
      return {
        conditionId: 9, eyebrow: 'PHASE 5 \u2014 CRITICAL ACTION', eyebrowColor: '#F05454',
        title: 'Upload the Bill of Lading immediately',
        explanation: 'The BL is the title document for your goods. Upload it the moment you receive it from your freight forwarder.',
        buttonLabel: 'Upload BL', accentColor: '#F05454',
        cardBg: 'rgba(240,84,84,0.07)', borderColor: '#F05454', isComplete: false,
        uploadDocSlot: 'bill_of_lading'
      };
    }

    // CONDITION 10 — Phase 6, no Commercial Invoice
    const ciDoc = this.generatedDocs.find(d => d.doc_type === 'CommercialInvoice');
    if (stage === 6 && !ciDoc) {
      return {
        conditionId: 10, eyebrow: 'PHASE 6 \u2014 NEXT ACTION', eyebrowColor: '#00C896',
        title: 'Generate your final Commercial Invoice',
        explanation: 'Add the actual BL number and ship date. This is the invoice your bank or buyer uses for clearance.',
        buttonLabel: 'Generate Commercial Invoice', accentColor: '#00C896',
        cardBg: 'rgba(0,200,150,0.07)', borderColor: '#00C896', isComplete: false
      };
    }

    // CONDITION 11 — Phase 7, payment not received
    if (stage === 7 && !this.product.payment_received_at) {
      return {
        conditionId: 11, eyebrow: 'PHASE 7 \u2014 FINAL STEP', eyebrowColor: '#F6A623',
        title: 'Present documents and confirm payment received',
        explanation: 'Submit all documents to your bank. Once payment arrives in your account, mark this deal closed.',
        buttonLabel: 'Mark payment received', accentColor: '#F6A623',
        cardBg: 'rgba(246,166,35,0.07)', borderColor: '#F6A623', isComplete: false
      };
    }



    // CONDITION 13 — Default fallback
    return {
      conditionId: 13, eyebrow: 'ON TRACK', eyebrowColor: 'rgba(255,255,255,0.5)',
      title: `${this.PHASE_LABELS[stage]} in progress`,
      explanation: 'Complete the steps in the phase checklist below, then advance when ready.',
      buttonLabel: 'View checklist', accentColor: 'rgba(255,255,255,0.15)',
      cardBg: 'rgba(255,255,255,0.03)', borderColor: 'rgba(255,255,255,0.2)', isComplete: false
    };
  }

  onActionCardClick() {
    const state = this.getActionCardState();
    if (!state) return;

    switch (state.conditionId) {
      case 1: this.goToStudio('ProformaInvoice'); break;
      case 2: {
        const piDoc = this.generatedDocs.find(d => d.doc_type === 'PI' || d.doc_type === 'ProformaInvoice');
        if (piDoc) {
          this.actionCardLoading = true;
          this.api.finalizeDocument(piDoc.id).subscribe({
            next: () => {
              this.zone.run(() => {
                piDoc.status = 'final';
                this.actionCardLoading = false;
                this.toast.success('Proforma Invoice finalised — ready to send.');
                this.cdr.detectChanges();
              });
            },
            error: () => {
              this.actionCardLoading = false;
              this.toast.error('Failed to finalise PI');
            }
          });
        }
        break;
      }
      case 3: this.advanceStage(); break;
      case 4: this.scrollToElement('payment-selector-node'); break;
      case 5: this.triggerActionCardUpload('lc'); break;
      case 6: this.advanceStage(); break;
      case 7: this.goToStudio('PackingList'); break;
      case 8: this.triggerActionCardUpload('shipping_bill'); break;
      case 9: this.triggerActionCardUpload('bill_of_lading'); break;
      case 10: this.goToStudio('CommercialInvoice'); break;
      case 11: this.showPaymentConfirm = true; this.scrollToElement('phase-detail-section'); break;
      case 13: this.scrollToElement('phase-detail-section'); break;
    }
  }

  triggerActionCardUpload(docSlot: string) {
    this.actionCardUploadSlot = docSlot;
    if (this.actionCardFileInput) {
      this.actionCardFileInput.nativeElement.value = '';
      this.actionCardFileInput.nativeElement.click();
    }
  }

  onActionCardFileSelected(event: any) {
    if (this.actionCardUploadSlot) {
      this.uploadVaultDocument(event, this.actionCardUploadSlot);
    }
  }

  isActivityStale(): boolean {
    if (!this.groupedStory || this.groupedStory.length === 0) return true;
    let mostRecentDate = 0;
    for (const group of this.groupedStory) {
      if (group.events) {
        for (const event of group.events) {
          const eventTime = new Date(event.timestamp).getTime();
          if (eventTime > mostRecentDate) {
            mostRecentDate = eventTime;
          }
        }
      }
    }
    if (mostRecentDate === 0) return true;
    const fiveDaysInMs = 5 * 24 * 60 * 60 * 1000;
    return (Date.now() - mostRecentDate) > fiveDaysInMs;
  }

  loadDealConfirmations() {
    if (!this.product) return;
    this.api.getDealConfirmations(this.product.id).subscribe({
      next: (confs) => {
        this.zone.run(() => {
          this.manualConfirmations = confs.map(c => c.confirmation_key);
        });
      },
      error: (e) => console.error('Could not load deal confirmations', e)
    });
  }

  isManualChecked(key: string): boolean {
    return this.manualConfirmations.includes(key);
  }

  setManualConfirmation(phaseNumber: number, key: string, isChecked: boolean) {
    if (!this.product) return;

    if (isChecked) {
      if (!this.manualConfirmations.includes(key)) {
        this.manualConfirmations.push(key);
      }
      this.api.saveDealConfirmation(this.product.id, phaseNumber, key).subscribe({
        error: (e) => console.error('Failed to save confirmation', e)
      });
    } else {
      this.manualConfirmations = this.manualConfirmations.filter(k => k !== key);
      this.api.deleteDealConfirmation(this.product.id, key).subscribe({
        error: (e) => console.error('Failed to delete confirmation', e)
      });
    }
  }

  getPhaseChecklist(phaseId: number): any[] {
    return this.getSelectedPhaseChecklist(phaseId);
  }

  getSelectedPhaseChecklist(phaseId: number): any[] {
    if (!this.product) return [];

    switch (phaseId) {
      case 1: {
        const piDoc = this.generatedDocs.find(d => d.doc_type === 'PI' || d.doc_type === 'ProformaInvoice');
        const piExists = !!piDoc;
        const piFinal = piDoc?.status === 'final';
        return [
          {
            key: 'send_quotation',
            label: 'Generate Quotation',
            isMet: this.generatedDocs.some(d => d.doc_type === 'Quotation'),
            isRequired: true,
            isManual: false,
            actionType: 'generate_quotation'
          },
          {
            key: 'generate_pi',
            label: 'Generate Proforma Invoice',
            isMet: piExists,
            isRequired: true,
            isManual: false,
            actionType: 'generate_pi'
          },
          {
            key: 'buyer_confirmed_pi',
            label: 'PI finalised and accepted by buyer',
            isMet: piFinal,
            isRequired: true,
            isManual: false,
            isHidden: !piExists,
            actionType: 'finalize_pi',
            note: 'Buyer must confirm they accept the PI terms before you advance.'
          }
        ];
      }
      case 2: {
        const lcDoc = this.getDocForSlot('lc');
        const isLc = this.product.payment_method === 'Letter of Credit';
        const isTt = this.product.payment_method === 'TT Advance';
        const hasPaymentMethod = !!this.product.payment_method;
        return [
          {
            key: 'payment_selected',
            label: 'Payment method selected',
            isMet: hasPaymentMethod,
            isRequired: true,
            isManual: false,
            actionType: 'select_payment'
          },
          {
            key: 'lc_received',
            label: 'Letter of Credit received and uploaded',
            isMet: !!lcDoc,
            isRequired: true,
            isManual: false,
            isHidden: !isLc,
            actionType: 'upload_lc'
          },
          {
            key: 'tt_received',
            label: 'TT payment confirmation received',
            isMet: !!this.product.activities?.some((a: any) => a.summary?.toLowerCase().includes('tt') || a.summary?.toLowerCase().includes('transfer')) || 
                   this.isManualChecked('tt_confirmed'),
            isRequired: false,
            isManual: true,
            isHidden: !isTt,
            actionType: 'confirm_tt',
            manualKey: 'tt_confirmed'
          }
        ];
      }
      case 3: {
        const hasPackingList = this.generatedDocs.some(d => d.doc_type === 'PackingList');
        const hasSI = this.generatedDocs.some(d => d.doc_type === 'ShippingInstructions' && !!d.sent_at) || 
                      this.isManualChecked('si_sent');
        return [
          {
            key: 'inspection_done',
            label: 'Quality inspection arranged (if required by buyer)',
            isMet: this.isManualChecked('inspection_done'),
            isRequired: false,
            isManual: true,
            note: 'Tick if inspection is not required for this product.',
            manualKey: 'inspection_done'
          },
          {
            key: 'packing_list',
            label: 'Packing List generated',
            isMet: hasPackingList,
            isRequired: true,
            isManual: false,
            actionType: 'generate_pl'
          },
          {
            key: 'si_sent',
            label: 'Shipping Instructions sent to freight forwarder',
            isMet: hasSI,
            isRequired: true,
            isManual: false,
            actionType: 'generate_si',
            manualKey: 'si_sent'
          }
        ];
      }
      case 4: {
        return [
          {
            key: 'cha_briefed',
            label: 'Cargo data provided to Customs Agent',
            isMet: this.isManualChecked('cha_briefed'),
            isRequired: false,
            isManual: true,
            manualKey: 'cha_briefed'
          },
          {
            key: 'shipping_bill',
            label: 'Shipping Bill uploaded from Customs',
            isMet: !!this.getDocForSlot('shipping_bill'),
            isRequired: true,
            isManual: false,
            actionType: 'upload_sb'
          }
        ];
      }
      case 5: {
        const hasBL = !!this.getDocForSlot('bill_of_lading');
        return [
          {
            key: 'bl_reviewed',
            label: 'BL draft reviewed for errors against PI and LC',
            isMet: this.isManualChecked('bl_reviewed'),
            isRequired: false,
            isManual: true,
            manualKey: 'bl_reviewed',
            note: 'Check: consignee name, port names, goods description, quantity, and BL date all match your PI and LC exactly.',
            noteColor: 'amber'
          },
          {
            key: 'bill_of_lading',
            label: 'Final Bill of Lading uploaded',
            isMet: hasBL,
            isRequired: true,
            isManual: false,
            actionType: 'upload_bl'
          },
          {
            key: 'bl_confirmed',
            label: 'BL details confirmed matching PI and LC',
            isMet: this.isManualChecked('bl_confirmed'),
            isRequired: false,
            isManual: true,
            isHidden: !hasBL,
            manualKey: 'bl_confirmed'
          }
        ];
      }
      case 6: {
        return [
          {
            key: 'commercial_invoice',
            label: 'Commercial Invoice generated with BL number',
            isMet: this.generatedDocs.some(d => d.doc_type === 'CommercialInvoice'),
            isRequired: true,
            isManual: false,
            actionType: 'generate_ci'
          },
          {
            key: 'coo',
            label: 'Certificate of Origin generated',
            isMet: this.generatedDocs.some(d => d.doc_type === 'CertificateOfOrigin'),
            isRequired: true,
            isManual: false,
            actionType: 'generate_coo'
          },
          {
            key: 'coo_certified',
            label: 'CoO certified by Chamber of Commerce',
            isMet: this.isManualChecked('coo_certified'),
            isRequired: false,
            isManual: true,
            manualKey: 'coo_certified',
            note: '\u26A0 Take your printed CoO draft to your Chamber of Commerce for official stamping before presenting to the bank.',
            noteColor: 'amber'
          },
          {
            key: 'docs_ready',
            label: 'Full document set prepared for bank or buyer',
            isMet: this.isManualChecked('docs_ready'),
            isRequired: false,
            isManual: true,
            manualKey: 'docs_ready'
          }
        ];
      }
      case 7: {
        const isIndia = this.firmProfile?.firm_country === 'IN';
        const hasPaymentReceived = !!this.product.payment_received_at;
        return [
          {
            key: 'docs_presented',
            label: 'Documents presented to bank or buyer',
            isMet: this.isManualChecked('docs_presented'),
            isRequired: false,
            isManual: true,
            manualKey: 'docs_presented'
          },
          {
            key: 'payment_received',
            label: 'Payment received in bank account',
            isMet: isIndia ? hasPaymentReceived : (this.isManualChecked('payment_received') || hasPaymentReceived),
            isRequired: isIndia,
            isManual: !isIndia,
            actionType: isIndia ? 'mark_payment_received' : undefined,
            manualKey: isIndia ? undefined : 'payment_received'
          },
          {
            key: 'ebrc_filed',
            label: 'Export Declaration Filed',
            isMet: !!this.product.export_declaration_filed,
            isRequired: true,
            isManual: false,
            isHidden: false,
            actionType: 'mark_export_declaration_filed'
          }
        ];
      }
      default:
        return [];
    }
  }

  canActivePhaseAdvance(): boolean {
    if (!this.product) return false;
    const stage = this.product.pipeline_stage || 1;
    const items = this.getSelectedPhaseChecklist(stage);
    const requiredItems = items.filter(item => item.isRequired && !item.isManual && !item.isHidden);
    return requiredItems.every(item => item.isMet);
  }

  isPhaseComplete(phaseId: number): boolean {
    const checklist = this.getSelectedPhaseChecklist(phaseId);
    return checklist.filter(item => item.isRequired && !item.isHidden).every(item => item.isMet);
  }

  getPhaseDocCards(phaseId: number): { key: string; name: string; type: 'generated' | 'upload'; docType?: string; required: boolean; indiaOnly?: boolean }[] {
    let cards: { key: string; name: string; type: 'generated' | 'upload'; docType?: string; required: boolean; indiaOnly?: boolean }[] = [];
    if (phaseId === 0) {
      Object.keys(this.PHASE_DOC_CARDS).forEach(key => {
        cards = cards.concat(this.PHASE_DOC_CARDS[parseInt(key)] || []);
      });
      // Filter out 'generated' documents so the Vault Uploads tab only shows manual uploads
      cards = cards.filter(c => c.type === 'upload');
    } else {
      cards = this.PHASE_DOC_CARDS[phaseId] || [];
    }
    return cards.filter(c => !c.indiaOnly || this.firmProfile?.firm_country === 'IN');
  }

  getGeneratedDocStatus(docType: string): { exists: boolean; status?: string; doc?: any } {
    const doc = this.generatedDocs.find(d => d.doc_type === docType);
    if (!doc) return { exists: false };
    return { exists: true, status: doc.status, doc };
  }

  advanceStage() {
    this.updateProductStage((this.product!.pipeline_stage || 1) + 1);
  }

  scrollToElement(elementId: string) {
    this.cdr.detectChanges();
    setTimeout(() => {
      const el = document.getElementById(elementId);
      if (el) el.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }, 50);
  }

  openNotesAccordion() {
    this.cdr.detectChanges();
    setTimeout(() => {
      const accordion = document.getElementById('notes-accordion') as HTMLDetailsElement;
      if (accordion) {
        accordion.open = true;
      }
    }, 50);
  }

  readonly DOCUMENT_TYPES = [
    { type: 'Quotation', label: 'Quotation', icon: '📝', desc: 'Initial offer to buyer' },
    { type: 'ProformaInvoice', label: 'Proforma Invoice (PI)', icon: '📄', desc: 'Binding sales offer', subtitle: 'Sent before shipment. Used by the buyer to arrange payment or open a Letter of Credit. Not used for customs clearance at the destination.' },
    { type: 'SalesContract', label: 'Sales Contract (SPA)', icon: '🤝', desc: 'Legally binding agreement' },
    { type: 'CommercialInvoice', label: 'Commercial Invoice', icon: '💰', desc: 'Final export invoice', subtitle: 'Sent after shipment. Contains the actual Bill of Lading number and ship date. Used for customs clearance at the destination. Must match the Proforma Invoice in price, quantity, and terms.' },
    { type: 'PackingList', label: 'Packing List', icon: '📦', desc: 'Detailed cargo breakdown' },
    { type: 'ShippingInstructions', label: 'Shipping Instructions', icon: '🚢', desc: 'Carrier instructions', warning: 'Send this document to your freight forwarder after generating. Your freight forwarder uses these instructions to request the Bill of Lading from the shipping line on your behalf. Do not send Shipping Instructions directly to the shipping line.' },
    { type: 'CertificateOfOrigin', label: 'Certificate of Origin', icon: '🌍', desc: 'Customs declaration', warning: 'This is a draft Certificate of Origin. Before it is legally valid you must have it certified by the Chamber of Commerce or authorised trade body in your country. Take the printed draft to your local Chamber of Commerce for stamping. Processing typically takes 1 to 3 business days. Some countries also require the CoO to be attested by the destination country\'s embassy — confirm this requirement with your buyer before shipment.' },
    { type: 'BillOfExchange', label: 'Bill of Exchange', icon: '🏦', desc: 'Draft for payment' },
    { type: 'BankCoverLetter', label: 'Bank Cover Letter', icon: '🏛️', desc: 'LC submission letter' }
  ];

  loadGeneratedDocs() {
    if (!this.product) return;
    this.api.getGeneratedDocs(this.product.id).subscribe({
      next: (docs) => {
        this.zone.run(() => {
          this.generatedDocs = docs || [];
          this.cdr.detectChanges();
        });
      },
      error: (err) => console.error('Failed to load generated docs', err)
    });
  }

  getDocStatus(type: string): any {
    const docs = this.generatedDocs.filter(d => d.doc_type === type);
    if (!docs.length) return { status: 'Not Started', class: 'badge-inactive', doc: null };
    const latest = docs.reduce((prev, current) => (prev.doc_version > current.doc_version) ? prev : current);
    
    if (latest.status === 'final') return { status: 'Final', class: 'badge-success', doc: latest };
    return { status: 'Draft', class: 'badge-draft', doc: latest };
  }



  printDocument() {
    window.print();
  }



  exportDealDiary() {
    if (!this.product) return;
    this.api.exportDealDiary(this.product.id).subscribe({
      next: (blob: Blob) => {
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        const date = new Date().toISOString().split('T')[0];
        const pName = (this.product?.product_name || 'Deal').replace(/ /g, '_');
        a.href = url;
        a.download = `Revoxim_DealDiary_${pName}_${date}.pdf`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(url);
      },
      error: (err) => console.error('Failed to export diary:', err)
    });
  }

  generateShareLink() {
    if (!this.product) return;
    
    // Open the popup immediately to provide instant visual feedback
    this.showSharePopup = true;
    this.shareUrl = ''; // Clear previous URL so we can show loading state
    this.isGeneratingToken = true;
    this.cdr.detectChanges();

    this.api.generateShareToken(this.product.id).subscribe({
      next: (res) => {
        const baseUrl = window.location.origin;
        this.shareUrl = `${baseUrl}/share/${res.token}`;
        this.isGeneratingToken = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Failed to generate share token:', err);
        this.isGeneratingToken = false;
      }
    });
  }

  copyShareUrl() {
    navigator.clipboard.writeText(this.shareUrl).then(() => {
      this.toast.success('Link copied to clipboard');
    });
  }

  generateDataPackLink() {
    if (!this.product) return;
    
    this.showDataPackModal = true;
    this.dataPackUrl = '';
    this.isGeneratingToken = true;
    this.cdr.detectChanges();

    this.api.generateDataPackToken(this.product.id).subscribe({
      next: (res) => {
        const baseUrl = window.location.origin;
        this.dataPackUrl = `${baseUrl}/pack/${res.token}`;
        this.isGeneratingToken = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Failed to generate data pack token:', err);
        this.isGeneratingToken = false;
      }
    });
  }

  copyDataPackUrl() {
    navigator.clipboard.writeText(this.dataPackUrl).then(() => {
      this.toast.success('Data Pack link copied');
    });
  }

  constructor(
    private route: ActivatedRoute,
    private router: Router,
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private confirmSvc: ConfirmService,
    private shortcutService: ShortcutService,
    private toast: ToastService
  ) {}

  isMac(): boolean {
    if (typeof navigator === 'undefined') return false;
    return navigator.platform.toUpperCase().indexOf('MAC') >= 0;
  }

  @HostListener('document:keydown.alt.a', ['$event'])
  handleQuickLogShortcut(event: any) {
    if (this.lead && this.product && !this.isCommandPaletteOpen) {
      event.preventDefault();
      // Scroll to activity log
      this.scrollToElement('activity-log-section');
      
      if (this.activityLogComponent) {
        if (!this.activityLogComponent.isFormExpanded) {
          this.activityLogComponent.isFormExpanded = true;
          setTimeout(() => {
            const ta = document.getElementById('activitySummaryTextarea');
            if (ta) ta.focus();
          }, 50);
        } else {
          const ta = document.getElementById('activitySummaryTextarea');
          if (ta) ta.focus();
        }
      }
    }
  }

  @HostListener('document:keydown.control.k', ['$event'])
  @HostListener('document:keydown.meta.k', ['$event'])
  handleCommandPaletteShortcut(event: any) {
    if (this.lead && this.product) {
      event.preventDefault();
      event.stopPropagation();
      this.initCommandPalette();
      this.isCommandPaletteOpen = true;
    }
  }

  goToStudio(docType?: string) {
    const queryParams = docType ? { type: docType } : {};
    this.router.navigate(['/firm/lead', this.leadId, 'deal', this.dealId, 'documents'], { queryParams });
  }

  goToVault() {
    this.router.navigate(['/firm/lead', this.leadId, 'deal', this.dealId, 'vault']);
  }

  initCommandPalette() {
    // Check for BL existence
    let hasBL = false;
    if (this.product && this.product.documents) {
      hasBL = this.product.documents.some(d => d.doc_slot === 'billOfLading');
    }

    this.commandCategories = [
      {
        name: 'Generate documents',
        items: [
          { id: 'gen_quotation', label: 'Generate Quotation', icon: '📄', action: () => this.goToStudio('Quotation') },
          { id: 'gen_pi', label: 'Generate Proforma Invoice', icon: '📄', action: () => this.goToStudio('ProformaInvoice') },
          { id: 'gen_sc', label: 'Generate Sales Contract', icon: '📄', action: () => this.goToStudio('SalesContract') },
          { id: 'gen_ci', label: 'Generate Commercial Invoice', icon: '📄', disabled: !hasBL, disabledReason: 'Requires BL number', action: () => this.goToStudio('CommercialInvoice') },
          { id: 'gen_pl', label: 'Generate Packing List', icon: '📄', action: () => this.goToStudio('PackingList') },
          { id: 'gen_si', label: 'Generate Shipping Instructions', icon: '📄', action: () => this.goToStudio('ShippingInstructions') },
          { id: 'gen_coo', label: 'Generate Certificate of Origin', icon: '📄', action: () => this.goToStudio('CertificateOfOrigin') },
          { id: 'gen_boe', label: 'Generate Bill of Exchange', icon: '📄', action: () => this.goToStudio('BillOfExchange') },
          { id: 'gen_bcl', label: 'Generate Bank Cover Letter', icon: '📄', action: () => this.goToStudio('BankCoverLetter') }
        ]
      },
      {
        name: 'Document vault',
        items: [
          { id: 'open_vault_direct', label: '🛡️ View Document Vault', icon: '🔒', action: () => this.goToVault() },
          { id: 'up_generic', label: 'Upload document to vault', icon: '📤', action: () => this.goToVault() }
        ]
      },
      {
        name: 'Deal actions',
        items: [
          { id: 'log_call', label: 'Log a phone call', icon: '📞', action: () => { this.scrollToElement('activity-log-section'); if(this.activityLogComponent) this.activityLogComponent.quickLog('Phone Call', 'Called buyer. '); } },
          { id: 'log_wa', label: 'Log a WhatsApp update', icon: '💬', action: () => { this.scrollToElement('activity-log-section'); if(this.activityLogComponent) this.activityLogComponent.quickLog('WhatsApp', 'WhatsApp conversation. '); } },
          { id: 'open_studio', label: '✨ Open Document Studio', icon: '🎨', action: () => this.goToStudio() },
          { id: 'open_vault', label: '🛡️ Open Document Vault', icon: '🔒', action: () => this.goToVault() },
          { id: 'set_payment', label: 'Set payment method', icon: '💳', action: () => { this.updateProductStage(2); setTimeout(() => this.scrollToElement('payment-method-cards'), 100); } },
          { id: 'advance_phase', label: 'Advance to next phase', icon: '⏭️', action: () => { 
              const cardState = this.getActionCardState();
              if (cardState && ![3, 6, 12].includes(cardState.conditionId)) {
                this.toast.error('Cannot advance: ' + cardState.title);
              } else {
                this.updateProductStage((this.product?.pipeline_stage || 1) + 1);
              }
            } 
          },
          { id: 'view_health', label: 'View deal health breakdown', icon: '❤️', action: () => { if (!this.showHealthPanel) this.toggleHealthPanel(); } },
          { id: 'copy_link', label: 'Copy share link', icon: '🔗', action: () => { this.generateShareLink(); setTimeout(() => this.copyShareUrl(), 500); } }
        ]
      },
      {
        name: 'Navigation',
        items: [
          { id: 'nav_p1', label: 'Switch to phase 1: Buyer Qualification', icon: '📍', action: () => this.updateProductStage(1) },
          { id: 'nav_p2', label: 'Switch to phase 2: Payment Arrangement', icon: '📍', action: () => this.updateProductStage(2) },
          { id: 'nav_p3', label: 'Switch to phase 3: Pre-Shipment', icon: '📍', action: () => this.updateProductStage(3) },
          { id: 'nav_p4', label: 'Switch to phase 4: Export Clearance', icon: '📍', action: () => this.updateProductStage(4) },
          { id: 'nav_p5', label: 'Switch to phase 5: Shipment', icon: '📍', action: () => this.updateProductStage(5) },
          { id: 'nav_p6', label: 'Switch to phase 6: Post-Shipment', icon: '📍', action: () => this.updateProductStage(6) },
          { id: 'nav_p7', label: 'Switch to phase 7: Payment Collection', icon: '📍', action: () => this.updateProductStage(7) }
        ]
      }
    ];
  }


  ngOnInit() {
    this.checkTourState();


    this.route.paramMap.subscribe(params => {
      this.leadId = Number(params.get('id'));
      this.dealId = Number(params.get('dealId'));
      if (this.leadId && this.dealId) {
        this.fetchWorkspaceDetails();
      }
    });

    this.notesSubject.pipe(
      debounceTime(1500),
      distinctUntilChanged()
    ).subscribe(notes => {
      this.saveDealNotes(notes);
    });

    this.shortcutService.shortcuts$.subscribe(action => {
      if (action === 'SAVE' && this.editingCosts) {
        this.saveCosts();
      }
      if (action === 'CLOSE') {
        this.editingCosts = false;
        this.showInviteModal = false;
        this.showShareTokenModal = false;
        this.editingRfq = false;
        this.showComplianceCheck = false;
      }
    });
  }

  checkTourState() {
    if (localStorage.getItem('revoxim_deal_tour_v1') !== '1') {
      this.showGuidedTour = true;
      this.tourStep = 1;
    }
  }

  nextTourStep() {
    if (this.tourStep < 3) {
      this.tourStep++;
    } else {
      this.closeTour();
    }
  }

  skipTour() {
    this.closeTour();
  }

  closeTour() {
    localStorage.setItem('revoxim_deal_tour_v1', 'hidden');
    this.showGuidedTour = false;
  }

  checkPhaseCompletion(stageId: number): boolean {
    const items = this.getPhaseChecklist(stageId);
    return items.filter((i: any) => i.isRequired && !i.isHidden).every((i: any) => i.isChecked);
  }

  fetchWorkspaceDetails() {
    this.loading = true;
    this.errorMessage = '';
    
    // Fetch Firm Profile for Document Vault features 
    this.api.getFirmProfile().subscribe({
      next: (firmProfile: any) => {
        this.firmProfile = firmProfile;
      },
      error: (e) => console.error('Could not load firm profile', e)
    });

    this.api.getLead(this.leadId).subscribe({
      next: (lead) => {
        this.zone.run(() => {
          try {
            if (!lead) { this.errorMessage = 'Empty lead data returned from server.'; return; }
            this.lead = lead;
            if (this.lead.products && Array.isArray(this.lead.products)) {
              this.product = this.lead.products.find(p => p.id === this.dealId) || null;
              if (this.product) {
                this.dealNotes = this.product.deal_notes || '';
                // Map stage 9 (legacy closed) to 8
                if ((this.product.pipeline_stage || 1) > 8) this.product.pipeline_stage = 8;
                this.viewingStageId = this.product.pipeline_stage || 1;
                this.selectedDocTabPhase = this.product.pipeline_stage || 1;
                this.refreshProductStory(this.product);
                this.fetchHealth(); // Fetch health score
                this.fetchComplianceRule(); // Fetch compliance rule
                this.loadDealCosts();
                this.loadGeneratedDocs();
                this.loadDealConfirmations(); // NEW
                this.loadComplianceStatus();
              } else {
                this.errorMessage = 'Deal Workspace could not be loaded. Contract might have been deleted.';
              }
            } else {
              this.errorMessage = 'No active contracts found for this lead.';
            }
          } catch (e) {
            this.errorMessage = 'Error processing workspace data. Please contact support.';
          } finally {
            this.loading = false;
            this.cdr.detectChanges();
          }
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.errorMessage = err.status === 404
            ? 'Lead not found in the database.'
            : 'Failed to load workspace details. Is the server running?';
          this.loading = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  selectStage(stageId: number) {
    this.viewingStageId = stageId;
    this.cdr.detectChanges();
  }

  openRfqModal() {
    if (!this.product) return;
    this.rfqQuantity = this.product.rfq_quantity || '';
    this.rfqQuality = this.product.rfq_quality || '';
    this.rfqDuration = this.product.rfq_duration || '';
    this.isRfqModalOpen = true;
  }

  saveRfqDetails() {
    if (!this.product) return;
    this.isSaving = true;
    this.api.updateProductRFQ(this.product.id, {
      quantity: this.rfqQuantity,
      quality: this.rfqQuality,
      duration: this.rfqDuration
    }).subscribe({
      next: () => { this.isRfqModalOpen = false; this.isSaving = false; this.fetchWorkspaceDetails(); },
      error: (err) => { console.error(err); this.isSaving = false; }
    });
  }

  // ── Payment Method ─────────────────────────────────────────────
  needsPaymentSelection(): boolean {
    if (!this.product) return false;
    const stage = this.product.pipeline_stage || 1;
    return stage >= 2 && !this.product.payment_method;
  }

  setPaymentMethod(method: string) {
    if (!this.product || this.isSettingPayment) return;
    this.isSettingPayment = true;
    this.api.updatePaymentMethod(this.product.id, method).subscribe({
      next: () => {
        this.zone.run(() => {
          if (this.product) this.product.payment_method = method;
          this.isSettingPayment = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error('Failed to set payment method', err);
        this.isSettingPayment = false;
      }
    });
  }

  getPhase2SubLabel(): string {
    const m = this.product?.payment_method;
    if (m === 'TT Advance') return 'TT Advance — waiting for wire transfer confirmation';
    if (m === 'Letter of Credit') return 'Letter of Credit — waiting for LC from buyer\'s bank';
    if (m === 'DP') return 'Documents Against Payment — documents released upon payment';
    if (m === 'DA') return 'Documents Against Acceptance — documents released upon acceptance';
    return 'Select payment method below';
  }

  getAdvanceLabel(): string {
    const stage = this.product?.pipeline_stage || 1;
    const found = this.pipelineStages.find(s => s.id === stage);
    if (!found) return 'Advance';
    if (stage === 2) {
      const m = this.product?.payment_method;
      if (m === 'TT Advance') return 'Mark TT Received';
      if (m === 'Letter of Credit') return 'LC Received';
    }
    return found.advanceLabel;
  }

  // ── Stage Navigation ───────────────────────────────────────────
  async updateProductStage(newStage: number) {
    if (!this.product || newStage < 1 || newStage > 8 || this.isUpdatingProduct) return;

    const currentStage = this.product.pipeline_stage || 1;
    const isAdvancing = newStage > currentStage;

    // Phase 2 gate: must select payment method before advancing past phase 2
    if (isAdvancing && currentStage === 2 && !this.product.payment_method) {
      await this.confirmSvc.confirm({
        title: '⚠️ Payment Method Required',
        message: 'Please select a payment method (TT Advance, Letter of Credit, DP, or DA) before advancing to Pre-Shipment Preparation.',
        type: 'warning',
        confirmLabel: 'OK',
        cancelLabel: ''
      });
      return;
    }

    // Closing deal (phase 7 → 8)
    if (newStage === 8) {
      this.completeTransaction();
      return;
    }

    // Crucial phase warning
    const currentPhaseDef = this.pipelineStages.find(s => s.id === currentStage);
    if (isAdvancing && currentPhaseDef?.crucial) {
      const confirmed = await this.confirmSvc.confirm({
        title: '⚠️ Critical Phase Checkpoint',
        message: `You are advancing from "${currentPhaseDef.label}". Ensure all requirements are complete before proceeding.`,
        type: 'warning',
        confirmLabel: 'Yes, Advance',
        cancelLabel: 'Go Back'
      });
      if (!confirmed) return;
    }

    this.isUpdatingProduct = true;
    this.api.updateProductStage(this.product.id, newStage).subscribe({
      next: () => {
        this.zone.run(() => {
          if (this.product) {
            this.product.pipeline_stage = newStage;
            if (!this.product.stage_history) this.product.stage_history = [];
            this.product.stage_history.push({
              id: 0, product_id: this.product.id, stage_id: newStage, created_at: new Date().toISOString()
            });
            this.refreshProductStory(this.product);
            this.viewingStageId = newStage;
            const phaseName = this.pipelineStages.find(s => s.id === newStage)?.label || `Phase ${newStage}`;
            if (isAdvancing) {
               this.toast.success(`Advanced to ${phaseName}. See your next steps above.`);
             } else {
               this.toast.success(`Reverted to ${phaseName}.`);
             }
          }
          this.isUpdatingProduct = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          console.error('Update failed:', err);
          this.toast.error('Could not advance phase — please refresh and try again');
          this.isUpdatingProduct = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  async completeTransaction() {
    if (!this.product) return;
    const payLabel = this.product.payment_method || 'Agreed Payment Method';
    const confirmed = await this.confirmSvc.confirm({
      title: '🎉 Deal Successfully Closed',
      message: `Product: ${this.product.product_name}
Destination: ${this.product.destination_port || 'Not Specified'}
Payment: ${payLabel}
Incoterm: ${this.product.incoterm || 'FOB'}
Documents: ${this.product.documents?.length || 0} on record

Congratulations on completing this export deal via Revoxim.`,
      type: 'success',
      confirmLabel: 'Close Deal 🔗',
      cancelLabel: 'Keep Viewing'
    });

    if (confirmed) {
      this.isUpdatingProduct = true;
      this.api.updateProductStage(this.product.id, 8).subscribe({
        next: () => {
          this.zone.run(() => {
            if (this.product) {
              this.product.pipeline_stage = 8;
              this.refreshProductStory(this.product);
            }
            this.isUpdatingProduct = false;
            this.toast.success('Deal successfully closed — congratulations!');
            this.cdr.detectChanges();
          });
        },
        error: (err) => {
          this.zone.run(() => {
            console.error('Failed to close deal:', err);
            this.isUpdatingProduct = false;
            this.toast.error('Failed to close deal — please try again');
            this.cdr.detectChanges();
          });
        }
      });
    }
  }

  onNotesChange(val: string) {
    this.dealNotes = val;
    if (this.dealNotes.length <= 2000) {
      this.dealNotesSavingStatus = 'saving';
      this.notesSubject.next(val);
    }
  }

  onShipmentChange(details: Partial<LeadProduct>) {
    if (!this.product) return;
    this.shipmentSavingStatus = 'saving';
    
    // Merge details with existing product to satisfy backend validation
    const payload = { ...this.product, ...details };

    this.api.updateLeadProduct(this.product.id, payload).subscribe({
      next: (res) => {
        Object.assign(this.product!, details);
        this.shipmentSavingStatus = 'saved';
        this.cdr.detectChanges();
        setTimeout(() => {
          if (this.shipmentSavingStatus === 'saved') {
            this.shipmentSavingStatus = 'idle';
            this.cdr.detectChanges();
          }
        }, 2000);
      },
      error: (err) => {
        console.error('Failed to save shipment details:', err);
        this.shipmentSavingStatus = 'error';
        this.cdr.detectChanges();
        this.toast.error('Failed to save shipment details');
        setTimeout(() => {
          this.shipmentSavingStatus = 'idle';
          this.cdr.detectChanges();
        }, 3000);
      }
    });
  }

  saveDealNotes(notes: string) {
    if (!this.product) return;
    this.api.updateProductNotes(this.product.id, notes).subscribe({
      next: () => {
        this.dealNotesSavingStatus = 'saved';
        this.cdr.detectChanges();
        setTimeout(() => {
          if (this.dealNotesSavingStatus === 'saved') {
            this.dealNotesSavingStatus = 'idle';
            this.cdr.detectChanges();
          }
        }, 2000);
      },
      error: (err) => {
        console.error('Failed to save notes:', err);
        this.dealNotesSavingStatus = 'error';
        this.cdr.detectChanges();
        this.toast.error('Notes could not be saved — check your connection');
        setTimeout(() => {
          this.dealNotesSavingStatus = 'idle';
          this.cdr.detectChanges();
        }, 3000);
      }
    });
  }

  isClosed(): boolean {
    return (this.product?.pipeline_stage || 0) >= 8;
  }

  // ── Documents ─────────────────────────────────────────────────
  getDocForStage(stage: number): ProductDocument | undefined {
    return this.product?.documents?.find(d => d.stage === stage);
  }

  canAdvanceStage(stageId: number): boolean {
    if (!this.product) return false;
    if (stageId === 1) {
      const hasDoc = !!this.getDocForStage(1);
      const hasData = !!(this.product.rfq_quantity && this.product.rfq_quality && this.product.rfq_duration);
      return hasDoc || hasData;
    }
    return !!this.getDocForStage(stageId);
  }

  onFileSelected(event: any, stage: number) {
    if (!this.product) return;
    const file = event.target.files[0];
    if (!file) return;

    this.isUploadingDoc = true;
    const formData = new FormData();
    formData.append('document', file);
    formData.append('stage', stage.toString());

    this.api.uploadProductDocument(this.product.id, formData).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isUploadingDoc = false;
          if (event.target) event.target.value = '';
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: (doc) => {
        this.zone.run(() => {
          if (this.product) {
            if (!this.product.documents) this.product.documents = [];
            this.product.documents.push(doc);
            this.refreshProductStory(this.product);
          }
          this.toast.success(`Document uploaded: ${doc.doc_type}`);
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.isUploadingDoc = false;
          this.cdr.detectChanges();
          const errorMsg = err.error?.error || 'Upload failed — file must be PDF, PNG, or JPG under 10MB';
          this.toast.error(errorMsg);
        });
      }
    });
  }

  uploadVaultDocument(event: any, slotKey: string) {
    if (!this.product) return;
    const file = event.target.files[0];
    if (!file) return;

    let stage = 1;
    for (const [phaseKey, cards] of Object.entries(this.PHASE_DOC_CARDS)) {
      if (cards.some(c => c.key === slotKey)) {
        stage = parseInt(phaseKey);
        break;
      }
    }

    this.isUploadingDoc = true;
    const formData = new FormData();
    formData.append('document', file);
    formData.append('stage', stage.toString());
    formData.append('doc_slot', slotKey);

    this.api.uploadProductDocument(this.product.id, formData).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isUploadingDoc = false;
          if (event.target) event.target.value = '';
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: (doc) => {
        this.zone.run(() => {
          if (this.product) {
            if (!this.product.documents) this.product.documents = [];
            this.product.documents.push(doc);
            this.refreshProductStory(this.product);
          }
          this.toast.success(`Document uploaded: ${doc.doc_type}`);
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.isUploadingDoc = false;
          this.cdr.detectChanges();
          const errorMsg = err.error?.error || 'Upload failed — file must be PDF, PNG, or JPG under 10MB';
          this.toast.error(errorMsg);
        });
      }
    });
  }

  handleDocCardClick(slotKey: string, fileInputElement: HTMLInputElement) {
    const generatorMap: { [key: string]: string } = {
      'quotation': 'Quotation',
      'proforma_invoice': 'ProformaInvoice',
      'sales_contract': 'SalesContract',
      'commercial_invoice': 'CommercialInvoice',
      'packing_list': 'PackingList',
      'shipping_instructions': 'ShippingInstructions',
      'coo': 'CertificateOfOrigin',
      'bill_of_exchange': 'BillOfExchange',
      'bank_cover_letter': 'BankCoverLetter'
    };
    
    const docType = generatorMap[slotKey];
    if (docType) {
      this.goToStudio(docType);
    } else {
      fileInputElement.click();
    }
  }

  async removeDocument(stage: number) {
    if (!this.product) return;
    const stageName = this.pipelineStages.find(s => s.id === stage)?.label || 'Document';
    const confirmed = await this.confirmSvc.confirm({
      title: 'Delete Document?',
      message: `Permanently remove the ${stageName} document?`,
      type: 'danger',
      confirmLabel: 'Delete Permanently',
      cancelLabel: 'Cancel'
    });

    if (!confirmed || this.isDeletingDoc) return;
    this.isDeletingDoc = true;
    this.api.deleteProductDocument(this.product.id, stage).pipe(
      finalize(() => {
        this.zone.run(() => { this.isDeletingDoc = false; this.cdr.detectChanges(); })
      })
    ).subscribe({
      next: () => {
        this.zone.run(() => {
          if (this.product) {
            this.product.documents = (this.product.documents || []).filter(d => d.stage !== stage);
            this.refreshProductStory(this.product);
          }
          this.toast.success('Document removed');
        });
      },
      error: (err) => {
        console.error('Error deleting document:', err);
        this.toast.error('Could not delete document');
      }
    });
  }

  openDocument(doc: ProductDocument) {
    window.open(`http://localhost:8080/${doc.file_path}`, '_blank');
  }

  // ── Deal Story ─────────────────────────────────────────────────
  refreshProductStory(product: LeadProduct) {
    if (!product) return;
    const groups: any[] = [];
    const currentStage = product.pipeline_stage || 1;
    const getTime = (ts: any) => ts ? new Date(ts).getTime() : 0;
    const history = [...(product.stage_history || [])].sort((a, b) => getTime(a.created_at) - getTime(b.created_at));

    this.pipelineStages.forEach(stageDef => {
      const stageId = stageDef.id;
      const stageEvents: any[] = [];

      const entryRecord = history.find(h => h.stage_id === stageId);
      if (entryRecord) {
        stageEvents.push({ type: 'milestone', label: `Milestone Reached: ${stageDef.label}`, icon: '🚩', timestamp: entryRecord.created_at });
      }

      (product.documents || []).filter(d => d.stage === stageId).forEach(d => {
        stageEvents.push({ type: 'macro', label: `Document Uploaded: ${stageDef.label}`, icon: '📄', timestamp: d.created_at });
      });

      (product.activities || []).filter(a => a.stage_id === stageId).forEach(a => {
        stageEvents.push({ type: 'micro', id: a.id, platform: a.platform, summary: a.summary, remarks: a.remarks, timestamp: a.occurred_at || a.created_at, nextAction: a.next_action, followUpDate: a.follow_up_date });
      });

      stageEvents.sort((a, b) => getTime(a.timestamp) - getTime(b.timestamp));

      let durationDays = 0;
      if (entryRecord) {
        const entryTime = getTime(entryRecord.created_at);
        const nextEntry = history.find(h => getTime(h.created_at) > entryTime);
        const endTime = nextEntry ? getTime(nextEntry.created_at) : new Date().getTime();
        if (entryTime > 0) durationDays = Math.ceil((endTime - entryTime) / (1000 * 60 * 60 * 24));
      }

      const existingGroup = this.groupedStory.find(g => g.stageId === stageId);
      groups.push({
        stageId, label: stageDef.label, icon: stageDef.icon,
        events: stageEvents,
        isExpanded: existingGroup ? existingGroup.isExpanded : (currentStage === stageId),
        durationDays, isCurrent: currentStage === stageId, totalUpdates: stageEvents.length,
        hasDocument: product.documents?.some(d => d.stage === stageId) || false
      });
    });

    this.groupedStory = groups;
  }

  toggleStageCollapse(stageId: number) {
    const group = this.groupedStory.find(g => g.stageId === stageId);
    if (group) { group.isExpanded = !group.isExpanded; this.cdr.detectChanges(); }
  }

  getPlatformIcon(platform: string): string {
    const p = platform.toLowerCase();
    if (p.includes('whatsapp')) return '💬';
    if (p.includes('linkedin')) return '🔗';
    if (p.includes('email')) return '📧';
    return '🌐';
  }

  getRelativeTime(dateStr: string | Date | undefined): string {
    if (!dateStr) return '';
    const date = new Date(dateStr);
    const now = new Date();
    const diffMs = now.getTime() - date.getTime();
    const diffMins = Math.floor(diffMs / 60000);
    const diffHours = Math.floor(diffMs / 3600000);
    if (diffMins < 1) return 'Just now';
    if (diffMins < 60) return `${diffMins}m ago`;
    if (diffHours < 24) return `${diffHours}h ago`;
    return date.toLocaleDateString('en-IN', { day: 'numeric', month: 'short' });
  }

  getFormattedTitle(docType: string): string {
    const titles: { [key: string]: string } = {
      'Quotation': 'QUOTATION',
      'ProformaInvoice': 'PROFORMA INVOICE',
      'SalesContract': 'SALES CONTRACT',
      'PackingList': 'PACKING LIST',
      'ShippingInstructions': 'SHIPPING INSTRUCTIONS',
      'CommercialInvoice': 'COMMERCIAL INVOICE',
      'CertificateOfOrigin': 'CERTIFICATE OF ORIGIN',
      'BillOfExchange': 'BILL OF EXCHANGE',
      'BankCoverLetter': 'BANK COVER LETTER'
    };
    return titles[docType] || docType.toUpperCase();
  }

  // --- Shipment Tracking ---
  loadShipment(): void {
    if (!this.product) return;
    this.shipmentService.getDealShipment(this.product.id).subscribe({
      next: (res: Shipment) => {
        this.activeShipment = res;
      },
      error: () => {
        this.activeShipment = null;
      }
    });
  }

  linkShipment(): void {
    if (!this.linkBlNumber.trim() || !this.product) return;
    this.isLinkingShipment = true;
    this.shipmentService.trackShipment(this.linkBlNumber, this.product.id).subscribe({
      next: (res: Shipment) => {
        this.zone.run(() => {
          this.activeShipment = res;
          this.isLinkingShipment = false;
          this.toast.success('Shipment linked to deal!');
          this.cdr.detectChanges();
        });
      },
      error: (err: any) => {
        this.zone.run(() => {
          this.isLinkingShipment = false;
          this.toast.error(err.error?.error || 'Failed to link shipment');
          this.cdr.detectChanges();
        });
      }
    });
  }

  // --- Helpers ---Score Actions ───────────────────────────────────
  fetchHealth() {
    if (!this.product) return;
    this.api.getProductHealth(this.product.id).subscribe({
      next: (data) => {
        this.healthBreakdown = data.breakdown;
        if (this.product) {
          this.product.health_score = data.score;
        }
        this.cdr.detectChanges();
      }
    });
  }

  toggleHealthPanel() {
    this.showHealthPanel = !this.showHealthPanel;
    if (this.showHealthPanel) {
      this.fetchHealth();
    }
  }

  runManualScreening() {
    if (!this.dealId || this.isScreening) return;
    this.isScreening = true;
    this.api.runManualScreening(this.dealId).subscribe({
      next: () => {
        // Reload compliance status and wait for fresh data before acting
        this.api.getDealComplianceStatus(this.dealId!).subscribe({
          next: (status) => {
            this.zone.run(() => {
              this.complianceStatus = status;
              this.cdr.detectChanges();
              this.isScreening = false;

              const entities = Object.values(status.entities || {}) as any[];
              const hasMatch = entities.some(e => e.status === 'MATCH' || e.status === 'POSSIBLE');
              const hasPending = entities.some(e => e.ofac50_status === 'PENDING');

              if (hasMatch) {
                this.toast.warning('Sanctions issue detected — review required before proceeding.');
              } else if (!hasPending) {
                this.toast.success('Buyer screening passed — no sanctions found.');
                // Auto-generate compliance report
                this.downloadComplianceCertificate();
              } else {
                this.toast.success('Screening complete. UBO analysis is still running...');
              }
            });
          },
          error: () => {
            this.isScreening = false;
            this.toast.success('Sanctions screening complete.');
          }
        });
        this.fetchHealth();
        this.loadShipment();
      },
      error: () => {
        this.toast.error('Failed to run manual sanctions screening.');
        this.isScreening = false;
      }
    });
  }

  // ── Compliance Rules Actions ───────────────────────────────
  fetchComplianceRule() {
    if (!this.product || !this.product.origin_country || !this.product.destination_country) {
      this.complianceRule = null;
      this.complianceMessage = '';
      return;
    }

    this.isFetchingCompliance = true;
    const origin = this.product.origin_country;
    const dest = this.product.destination_country;
    
    this.originFullName = COUNTRIES.find(c => c.code === origin)?.name || origin;
    this.destinationFullName = COUNTRIES.find(c => c.code === dest)?.name || dest;

    this.api.getComplianceRule(origin, dest).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isFetchingCompliance = false;
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: (res: ComplianceResult) => {
        this.zone.run(() => {
          this.complianceRule = res.rule;
          this.complianceMessage = res.message;
        });
      },
      error: (err) => console.error('Failed to fetch compliance rules', err)
    });
  }

  isComplianceDocVerified(slotName: string): boolean {
    if (!this.product || !this.product.documents) return false;
    return this.product.documents.some(d => d.doc_slot === slotName && d.is_verified);
  }

  hasComplianceDoc(slotName: string): boolean {
    if (!this.product || !this.product.documents) return false;
    return this.product.documents.some(d => d.doc_slot === slotName);
  }

  formatVaultSlotName(slot: string): string {
    return slot.replace(/_/g, ' ').replace(/\b\w/g, l => l.toUpperCase());
  }

  getHealthColor(score: number): string {
    if (score >= 70) return '#22c55e'; // Green
    if (score >= 40) return '#f59e0b'; // Amber
    return '#ef4444'; // Red
  }

  getDashOffset(score: number): number {
    const circumference = 176;
    return circumference - (score / 100) * circumference;
  }

  // ── P&L Tracker ─────────────────────────────────────────────
  loadDealCosts() {
    if (!this.product) return;
    this.api.getDealCosts(this.product.id).subscribe({
      next: (costs) => {
        this.zone.run(() => {
          this.dealCosts = costs;
          this.calculatePnL();
          this.cdr.detectChanges();
        });
      },
      error: (err) => console.error('Failed to load deal costs', err)
    });
  }

  calculatePnL() {
    if (!this.product) return;

    this.estimatedRevenue = null;
    if (this.product.target_price && this.product.estimated_qty) {
      const priceStr = String(this.product.target_price).replace(/,/g, '');
      const qtyStr = String(this.product.estimated_qty).replace(/,/g, '');
      const price = parseFloat(priceStr);
      const qty = parseFloat(qtyStr);
      if (!isNaN(price) && !isNaN(qty)) {
        this.estimatedRevenue = price * qty;
      }
    }

    this.totalCosts = 0;
    this.actualTotalCosts = 0;
    this.hasActualCosts = false;
    if (this.dealCosts) {
      this.totalCosts = (this.dealCosts.cost_of_goods || 0) +
                        (this.dealCosts.freight_cost || 0) +
                        (this.dealCosts.insurance_cost || 0) +
                        (this.dealCosts.inspection_fees || 0) +
                        (this.dealCosts.customs_fees || 0) +
                        (this.dealCosts.bank_charges || 0) +
                        (this.dealCosts.other_costs || 0);

      this.actualTotalCosts = (this.dealCosts.actual_cost_of_goods || 0) +
                              (this.dealCosts.actual_freight_cost || 0) +
                              (this.dealCosts.actual_insurance_cost || 0) +
                              (this.dealCosts.actual_inspection_fees || 0) +
                              (this.dealCosts.actual_customs_fees || 0) +
                              (this.dealCosts.actual_bank_charges || 0) +
                              (this.dealCosts.actual_other_costs || 0);
                              
      this.hasActualCosts = this.actualTotalCosts > 0 || (this.dealCosts.actual_cost_of_goods !== undefined && this.dealCosts.actual_cost_of_goods > 0);
    }

    if (this.estimatedRevenue !== null) {
      let contractedEstimatedRevenue = this.estimatedRevenue;
      const revCurrency = this.product.target_currency || 'USD';
      const costCurrency = this.dealCosts?.currency || 'USD';
      
      // If currencies differ, apply the manual FX rate to calculate the contracted margin correctly in the cost currency
      if (revCurrency !== costCurrency && this.product.manual_fx_rate) {
        contractedEstimatedRevenue = this.estimatedRevenue * this.product.manual_fx_rate;
      }

      this.grossProfit = contractedEstimatedRevenue - this.totalCosts;
      this.marginPercentage = contractedEstimatedRevenue > 0 ? (this.grossProfit / contractedEstimatedRevenue) * 100 : 0;
      
      this.actualGrossProfit = contractedEstimatedRevenue - this.actualTotalCosts;
      this.actualMarginPercentage = contractedEstimatedRevenue > 0 ? (this.actualGrossProfit / contractedEstimatedRevenue) * 100 : 0;
    } else {
      this.grossProfit = 0 - this.totalCosts;
      this.marginPercentage = 0;
      this.actualGrossProfit = 0 - this.actualTotalCosts;
      this.actualMarginPercentage = 0;
    }

    this.checkLiveMargin();
  }

  checkLiveMargin() {
    if (!this.product || !this.dealCosts || this.estimatedRevenue === null || this.estimatedRevenue <= 0) {
      this.liveMarginPercentage = null;
      this.showMarginAlert = false;
      return;
    }

    const revCurrency = this.product.target_currency || 'USD';
    const costCurrency = this.dealCosts.currency || 'USD';

    // If they are the same, margin is perfectly tracked
    if (revCurrency === costCurrency) {
      this.liveMarginPercentage = this.marginPercentage;
      this.showMarginAlert = false;
      return;
    }

    // Otherwise, fetch the live exchange rate
    this.api.getLiveExchangeRate(revCurrency).subscribe({
      next: (data) => {
        if (data && data.rates && data.rates[costCurrency]) {
          this.liveExchangeRate = data.rates[costCurrency];
          
          // Cost is in costCurrency (e.g., INR)
          // Rev is in revCurrency (e.g., USD)
          // Live Revenue in costCurrency = estimatedRevenue * liveExchangeRate
          const rate = this.liveExchangeRate || 1;
          this.liveEstimatedRevenue = (this.estimatedRevenue || 0) * rate;
          this.liveGrossProfit = this.liveEstimatedRevenue - this.totalCosts;
          
          if (this.liveEstimatedRevenue > 0) {
            this.liveMarginPercentage = (this.liveGrossProfit / this.liveEstimatedRevenue) * 100;
          } else {
            this.liveMarginPercentage = 0;
          }

          const threshold = this.firmProfile?.margin_drop_alert_threshold ?? 2.0;
          
          // If the LIVE margin drops MORE than [threshold]% below the recorded/expected margin
          this.showMarginAlert = this.liveMarginPercentage < (this.marginPercentage - threshold);
          this.cdr.detectChanges();
        }
      },
      error: (err) => console.error('Failed to fetch live FX rate', err)
    });
  }

  getMarginColor(margin: number): string {
    if (margin >= 15) return '#3B6D11';
    if (margin >= 5) return '#854F0B';
    return '#A32D2D';
  }

  toggleEditCosts() {
    this.editingCosts = !this.editingCosts;
    if (this.editingCosts && this.dealCosts) {
      this.costsForm = { ...this.dealCosts };
      this.costsForm['manual_fx_rate'] = this.product?.manual_fx_rate;
      if (!this.costsForm.currency) {
        const tgt = this.product?.target_currency;
        this.costsForm.currency = tgt && this.costCurrencies.includes(tgt) ? tgt : 'USD';
      }
    } else if (this.editingCosts) {
      const tgt = this.product?.target_currency;
      this.costsForm = {
        cost_of_goods: 0,
        actual_cost_of_goods: 0,
        freight_cost: 0,
        actual_freight_cost: 0,
        insurance_cost: 0,
        actual_insurance_cost: 0,
        inspection_fees: 0,
        actual_inspection_fees: 0,
        customs_fees: 0,
        actual_customs_fees: 0,
        bank_charges: 0,
        actual_bank_charges: 0,
        other_costs: 0,
        actual_other_costs: 0,
        other_costs_description: '',
        currency: tgt && this.costCurrencies.includes(tgt) ? tgt : 'USD',
        manual_fx_rate: this.product?.manual_fx_rate
      };
    }

    // Proactively fetch live rate whenever form opens
    if (this.editingCosts) {
      this.fetchLiveRateForForm();
    }
  }

  /** Fetch the live FX rate proactively when the cost form opens */
  fetchLiveRateForForm() {
    const revCurrency = this.product?.target_currency || 'USD';
    const costCurrency = this.costsForm?.currency || this.dealCosts?.currency || 'USD';

    if (revCurrency === costCurrency) {
      this.liveExchangeRate = null;
      return;
    }

    this.api.getLiveExchangeRate(revCurrency).subscribe({
      next: (data) => {
        if (data && data.rates && data.rates[costCurrency]) {
          this.liveExchangeRate = data.rates[costCurrency];
          this.cdr.detectChanges();
        }
      },
      error: (err) => console.error('Failed to fetch live FX rate for form', err)
    });
  }

  /** One-click apply the live rate into the manual FX rate field */
  applyLiveRate() {
    if (this.liveExchangeRate) {
      this.costsForm['manual_fx_rate'] = this.liveExchangeRate;
      this.cdr.detectChanges();
    }
  }

  saveCosts() {
    if (!this.product) return;
    this.savingCosts = true;
    
    const payload: DealCosts = {
      id: this.dealCosts?.id || 0,
      product_id: this.product.id,
      cost_of_goods: Number(this.costsForm.cost_of_goods) || 0,
      actual_cost_of_goods: Number(this.costsForm.actual_cost_of_goods) || 0,
      freight_cost: Number(this.costsForm.freight_cost) || 0,
      actual_freight_cost: Number(this.costsForm.actual_freight_cost) || 0,
      insurance_cost: Number(this.costsForm.insurance_cost) || 0,
      actual_insurance_cost: Number(this.costsForm.actual_insurance_cost) || 0,
      inspection_fees: Number(this.costsForm.inspection_fees) || 0,
      actual_inspection_fees: Number(this.costsForm.actual_inspection_fees) || 0,
      customs_fees: Number(this.costsForm.customs_fees) || 0,
      actual_customs_fees: Number(this.costsForm.actual_customs_fees) || 0,
      bank_charges: Number(this.costsForm.bank_charges) || 0,
      actual_bank_charges: Number(this.costsForm.actual_bank_charges) || 0,
      other_costs: Number(this.costsForm.other_costs) || 0,
      actual_other_costs: Number(this.costsForm.actual_other_costs) || 0,
      other_costs_description: this.costsForm.other_costs_description || '',
      currency: this.costsForm.currency || 'USD'
    };

    this.api.updateDealCosts(this.product.id, payload).subscribe({
      next: (savedCosts) => {
        // Also save manual_fx_rate if it was entered
        const newFx = this.costsForm['manual_fx_rate'];
        const oldFx = this.product?.manual_fx_rate || null;
        if (newFx !== undefined && newFx !== oldFx) {
          const productPayload = { ...this.product, manual_fx_rate: newFx };
          this.api.updateLeadProduct(this.product!.id, productPayload).subscribe({
            next: () => {
              this.product!.manual_fx_rate = newFx === null ? undefined : newFx;
              this.zone.run(() => {
                this.dealCosts = savedCosts;
                this.calculatePnL();
                this.savingCosts = false;
                this.editingCosts = false;
                this.cdr.detectChanges();
                this.toast.success('Costs saved — margin updated.');
              });
            }
          });
        } else {
          this.zone.run(() => {
            this.dealCosts = savedCosts;
            this.calculatePnL();
            this.savingCosts = false;
            this.editingCosts = false;
            this.cdr.detectChanges();
            this.toast.success('Costs saved — margin updated.');
          });
        }
      },
      error: (err) => {
        console.error('Failed to save costs', err);
        this.savingCosts = false;
        this.toast.error('Changes not saved — your connection may be interrupted');
      }
    });
  }

  // ── India Compliance ─────────────────────────────────────────
  // Guard: UI only renders when firmProfile?.firm_country === 'IN'.
  // Backend also enforces 403 for non-IN firms.

  confirmMarkPayment() {
    this.showPaymentConfirm = true;
  }

  cancelMarkPayment() {
    this.showPaymentConfirm = false;
  }

  doMarkPaymentReceived() {
    if (!this.product) return;
    this.markingPayment = true;
    this.api.markPaymentReceived(this.product.id).subscribe({
      next: (res: any) => {
        this.zone.run(() => {
          if (this.product) {
            this.product.payment_received_at = res.payment_received_at;
            this.product.pipeline_stage = 8;
          }
          this.showPaymentConfirm = false;
          this.markingPayment = false;
          this.cdr.detectChanges();
          this.toast.success('Payment received recorded. Deal closed.');
        });
      },
      error: (err) => {
        console.error('Failed to mark payment received', err);
        this.markingPayment = false;
        this.showPaymentConfirm = false;
        this.toast.error('Could not advance phase — please refresh and try again');
      }
    });
  }

  formatIndiaDate(dateStr: string | null | undefined): string {
    if (!dateStr) return '';
    const d = new Date(dateStr);
    const day = String(d.getDate()).padStart(2, '0');
    const months = ['Jan','Feb','Mar','Apr','May','Jun','Jul','Aug','Sep','Oct','Nov','Dec'];
    return `${day} ${months[d.getMonth()]} ${d.getFullYear()}`;
  }

  // ─── INLINE VAULT HELPERS ───
  getDocForSlot(slotKey: string): ProductDocument | undefined {
    return this.product?.documents?.find(d => d.doc_slot === slotKey);
  }

  getPhaseTabDotColor(phaseId: number): 'green' | 'amber' | 'red' | 'grey' {
    if (!this.product || phaseId > (this.product.pipeline_stage || 1)) {
      return 'grey';
    }
    const cards = this.getPhaseDocCards(phaseId);
    if (cards.length === 0) return 'grey';

    let hasMissingRequired = false;
    let hasAllRequiredVerified = true;
    let hasAnyRequired = false;

    for (const card of cards) {
      if (!card.required) continue;
      hasAnyRequired = true;

      if (card.type === 'generated') {
        const status = this.getGeneratedDocStatus(card.docType!);
        if (!status.exists) {
          hasMissingRequired = true;
          hasAllRequiredVerified = false;
        } else if (status.status !== 'final') {
          hasAllRequiredVerified = false;
        }
      } else {
        const doc = this.getDocForSlot(card.key);
        if (!doc) {
          hasMissingRequired = true;
          hasAllRequiredVerified = false;
        } else if (!doc.is_verified) {
          hasAllRequiredVerified = false;
        }
      }
    }

    if (!hasAnyRequired) return 'grey';
    if (hasMissingRequired) return 'red';
    if (hasAllRequiredVerified) return 'green';
    return 'amber';
  }

  get verifiedDocumentCount(): number {
    if (!this.product?.documents) return 0;
    return this.product.documents.filter(d => d.product_id === this.product?.id && d.is_verified === true).length;
  }

  getGlobalDocProgress() {
    let requiredTotal = 0;
    let readyTotal = 0;

    for (let phaseId = 1; phaseId <= 7; phaseId++) {
      const cards = this.getPhaseDocCards(phaseId);
      for (const card of cards) {
        if (!card.required) continue;
        requiredTotal++;
        
        if (card.type === 'generated') {
          const status = this.getGeneratedDocStatus(card.docType!);
          if (status.exists && status.status === 'final') readyTotal++;
        } else {
          const doc = this.getDocForSlot(card.key);
          if (doc && doc.is_verified) readyTotal++;
        }
      }
    }

    return {
      ready: readyTotal,
      total: requiredTotal,
      percent: requiredTotal > 0 ? (readyTotal / requiredTotal) * 100 : 0
    };
  }

  getFriendlyDocName(docType: string): string {
    const mapping: { [key: string]: string } = {
      'Quotation': 'Quotation',
      'PI': 'Proforma Invoice',
      'ProformaInvoice': 'Proforma Invoice',
      'SalesContract': 'Sales Contract',
      'CommercialInvoice': 'Commercial Invoice',
      'PackingList': 'Packing List',
      'ShippingInstructions': 'Shipping Instructions',
      'CertificateOfOrigin': 'Certificate of Origin',
      'BillOfExchange': 'Bill of Exchange',
      'BankCoverLetter': 'Bank Cover Letter'
    };
    return mapping[docType] || docType;
  }

  async verifyDocument(doc: ProductDocument) {
    if (this.isUpdatingProduct) return;
    this.isUpdatingProduct = true;
    this.api.verifyDocument(doc.id).pipe(
      finalize(() => this.isUpdatingProduct = false)
    ).subscribe({
      next: (updatedDoc) => {
        const idx = this.product?.documents?.findIndex(d => d.id === doc.id) ?? -1;
        if (idx !== -1 && this.product?.documents) this.product.documents[idx] = updatedDoc;
        this.toast.success('Document verified and recorded.');
        this.cdr.detectChanges();
      },
      error: () => this.toast.error('Could not verify document')
    });
  }

  formatDatasetName(raw: string): string {
    const mapping: Record<string, string> = {
      'us_ofac_cons': 'US OFAC Consolidated',
      'ext_eu_esma_firds': 'EU ESMA FIRDS',
      'ext_ru_egrul': 'Russia EGRUL Registry',
      'ext_gb_coh_psc': 'UK Companies House (PSC)',
      'us_trade_csl': 'US Trade Consolidated',
      'us_sam_exclusions': 'US SAM Exclusions',
      'nz_russia_sanctions': 'New Zealand Russia Sanctions',
      'ca_dfatd_sema_sanctions': 'Canada DFATD SEMA',
      'au_dfat_sanctions': 'Australia DFAT Sanctions',
      'eu_esma_saris': 'EU ESMA SARIS',
      'pl_mswia_sanctions': 'Poland MSWiA Sanctions',
      'ext_ua_edr': 'Ukraine EDR Registry',
      'ua_war_sanctions': 'Ukraine War Sanctions',
      'ext_gleif': 'Global LEI Foundation',
      'gcm_energy_ownership': 'GCM Energy Ownership',
      'permid': 'OpenPermID',
      'ir_uani_business_registry': 'Iran UANI Registry',
      'ext_us_ofac_press_releases': 'US OFAC Press Releases',
      'ext_icij_offshoreleaks': 'ICIJ Offshore Leaks',
      'ext_gb_fca_firds': 'UK FCA FIRDS'
    };
    return mapping[raw] || raw.split('_').map(w => w.charAt(0).toUpperCase() + w.slice(1)).join(' ');
  }

  formatCountries(codes: string[]): string {
    if (!codes || !codes.length) return '';
    try {
      const displayNames = new Intl.DisplayNames(['en'], { type: 'region' });
      return codes.map(code => {
        if (code.length === 2) return displayNames.of(code.toUpperCase()) || code.toUpperCase();
        return code;
      }).join(', ');
    } catch {
      return codes.map(c => c.toUpperCase()).join(', ');
    }
  }

  // ─── PDP Helper Aliases ───
  finalizeDocById(docId: number) {
    this.api.finalizeDocument(docId).subscribe({
      next: () => {
        const doc = this.generatedDocs.find(d => d.id === docId);
        if (doc) doc.status = 'final';
        const docName = doc ? this.getFriendlyDocName(doc.doc_type) : 'Document';
        this.toast.success(`${docName} finalised — ready to send.`);
        this.cdr.detectChanges();
      },
      error: () => this.toast.error('Failed to finalise document')
    });
  }

  markExportDeclarationFiled() {
    if (!this.product) return;
    this.api.updateExportDeclarationStatus(this.product.id, 'SUBMITTED_TO_BANK').subscribe({
      next: () => {
        if (this.product) this.product.export_declaration_filed = true;
        this.toast.success('Declaration marked as filed');
        this.cdr.detectChanges();
      },
      error: () => this.toast.error('Failed to mark declaration filed')
    });
  }

  openDoc(doc: any) {
    this.openDocument(doc as any);
  }

  sendDoc(doc: any) {
    // Placeholder: route to send flow for the generated document
    this.goToStudio(doc?.doc_type);
  }
}
