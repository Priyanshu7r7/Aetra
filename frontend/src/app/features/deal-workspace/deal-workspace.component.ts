import { Component, OnInit, ChangeDetectorRef, NgZone, HostListener } from '@angular/core';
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

@Component({
  selector: 'app-deal-workspace',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, CommandPaletteComponent, ContextualHelpDrawerComponent, DealHeaderComponent, PnlAccordionComponent, ComplianceAccordionComponent, DealNotesAccordionComponent],
  templateUrl: './deal-workspace.component.html',
  styleUrls: ['./deal-workspace.css']
})
export class DealWorkspaceComponent implements OnInit {
  leadId!: number;
  dealId!: number;
  lead: Lead | null = null;
  product: LeadProduct | null = null;
  firmProfile: any = null;

  loading = true;
  errorMessage = '';

  viewingStageId = 1;
  isUpdatingProduct = false;
  isUploadingDoc = false;
  isDeletingDoc = false;
  isSettingPayment = false;
  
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

  readonly ADVANCE_LABELS: { [key: number]: string } = {
    1: 'Confirmed — move to Payment Arrangement →',
    2: 'Payment confirmed — move to Pre-Shipment →',
    3: 'Goods ready — move to Export Clearance →',
    4: 'Customs cleared — move to Shipment →',
    5: 'BL received — move to Post-Shipment →',
    6: 'Documents ready — move to Payment Collection →',
    7: 'Deal closed — mark as complete →'
  };

  readonly PAYMENT_OPTIONS = [
    { value: 'TT Advance', label: 'TT Advance', icon: '⚡', desc: 'Buyer wires funds before shipment' },
    { value: 'Letter of Credit', label: 'Letter of Credit', icon: '🏛️', desc: 'Bank guarantee — safest option' },
    { value: 'DP', label: 'DP', icon: '📄', desc: 'Documents Against Payment' },
    { value: 'DA', label: 'DA', icon: '🤝', desc: 'Documents Against Acceptance' },
  ];

  isRfqModalOpen = false;
  isSaving = false;
  rfqQuantity = '';
  rfqQuality = '';
  rfqDuration = '';
  editingRfq = false;

  activityPlatform = 'WhatsApp';
  activitySummary = '';
  activityRemarks = '';
  activityOccurredAt = this.getNowLocal();
  activityFollowUpDate = '';
  activityNextAction = '';
  isAddingActivity = false;
  activityError = '';

  getNowLocal(): string {
    const d = new Date();
    d.setMinutes(d.getMinutes() - d.getTimezoneOffset());
    return d.toISOString().slice(0, 16);
  }

  getPhaseCompletionDate(phaseId: number): string | null {
    if (!this.product?.stage_history) return null;
    const history = this.product.stage_history.find(h => h.stage_id === phaseId);
    if (!history) return null;
    const date = new Date(history.created_at);
    return `Completed ${date.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })}`;
  }

  getDaysSinceLastActivity(): number | null {
    if (!this.product?.activities || this.product.activities.length === 0) return null;
    
    const newestActivity = [...this.product.activities].sort((a, b) => {
      const timeA = new Date(a.occurred_at || a.created_at).getTime();
      const timeB = new Date(b.occurred_at || b.created_at).getTime();
      return timeB - timeA;
    })[0];
    
    const lastDate = new Date(newestActivity.occurred_at || newestActivity.created_at);
    const now = new Date();
    const diffMs = now.getTime() - lastDate.getTime();
    return Math.floor(diffMs / (1000 * 60 * 60 * 24));
  }

  // Real-time Deal Story Cache
  groupedStory: any[] = [];
  
  // Activity Log Improvements
  activeQuickLog: string | null = null;
  quickLogPlatform = '';
  quickLogSummary = '';
  isQuickLogging = false;

  activitySearchQuery = '';
  activityFilter = 'All';
  expandedActivities: Set<number> = new Set<number>();
  showFollowUpForm = false;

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
  selectedDocumentPhase = 1;
  vaultPhases = [
    {
      id: 1, name: "Buyer Qualification", slots: [
        { key: "quotation", name: "Quotation", phase: 1, required: false, help: "Your initial price offer to the buyer before the Proforma Invoice." },
        { key: "proforma_invoice", name: "Proforma Invoice", phase: 1, required: true, help: "The formal invoice the buyer needs to arrange payment or open an LC." },
        { key: "sales_contract", name: "Sales Contract", phase: 1, required: true, help: "The legally binding signed agreement between you and your buyer." }
      ]
    },
    {
      id: 2, name: "Payment Arrangement", slots: [
        { key: "lc", name: "Letter of Credit", phase: 2, required: true, help: "The bank-issued payment guarantee from the buyer's bank. Upload this as soon as you receive it." },
        { key: "lc_compliance_report", name: "LC Compliance Checklist", phase: 2, required: false, help: "Generated when you check your documents against the LC terms." }
      ]
    },
    {
      id: 3, name: "Pre-Shipment", slots: [
        { key: "inspection_cert", name: "Pre-Shipment Inspection Certificate", phase: 3, required: false, help: "Issued by SGS, Intertek, or Bureau Veritas after inspecting goods at your port." },
        { key: "phytosanitary", name: "Phytosanitary Certificate", phase: 3, required: false, help: "Required for all plants, food crops, and agricultural products." },
        { key: "health_cert", name: "Health Certificate", phase: 3, required: false, help: "Required for food and consumable products. Issued by food safety authority." },
        { key: "fumigation_cert", name: "Fumigation Certificate", phase: 3, required: false, help: "Required for grains, wood, wood packaging materials." },
        { key: "coa", name: "Certificate of Analysis", phase: 3, required: false, help: "Lab test results confirming product quality meets agreed specifications." },
        { key: "packing_list", name: "Packing List", phase: 3, required: true, help: "Lists every package with weight and dimensions. Freight forwarder needs this." },
        { key: "shipping_instructions", name: "Shipping Instructions", phase: 3, required: true, help: "Your formal instructions to the freight forwarder on how to handle the cargo." }
      ]
    },
    {
      id: 4, name: "Export Clearance", slots: [
        { key: "shipping_bill", name: "Shipping Bill / Export Declaration", phase: 4, required: true, help: "Your Shipping Bill or Export Declaration confirmation after customs clearance." }
      ]
    },
    {
      id: 5, name: "Shipment", slots: [
        { key: "bl_draft", name: "Bill of Lading Draft", phase: 5, required: true, help: "Review this very carefully before approving." },
        { key: "bill_of_lading", name: "Final Bill of Lading", phase: 5, required: true, help: "Title document for the goods. Issued by shipping line after vessel departs." }
      ]
    },
    {
      id: 6, name: "Post-Shipment Documents", slots: [
        { key: "commercial_invoice", name: "Commercial Invoice (Final)", phase: 6, required: true, help: "Final invoice with actual BL number and ship date." },
        { key: "coo", name: "Certificate of Origin", phase: 6, required: true, help: "Proves where goods were produced. Required by destination countries." },
        { key: "insurance_cert", name: "Insurance Certificate", phase: 6, required: false, help: "Required for CIF or CIP incoterms." }
      ]
    },
    {
      id: 7, name: "Payment Collection", slots: [
        { key: "bank_cover_letter", name: "Bank Cover Letter", phase: 7, required: true, help: "Cover letter submitted with all LC documents to your bank for payment." },
        { key: "bill_of_exchange", name: "Bill of Exchange", phase: 7, required: false, help: "Required for DP and DA payment terms." },
        { key: "other", name: "Other Document", phase: 7, required: false, help: "Any additional document required specifically for this deal." }
      ]
    }
  ];

  // Compliance Engine
  complianceRule: ComplianceRule | null = null;
  complianceMessage: string = '';
  originFullName: string = '';
  destinationFullName: string = '';
  isFetchingCompliance: boolean = false;
  showComplianceCheck: boolean = false;

  // P&L Engine
  dealCosts: DealCosts | null = null;
  editingCosts = false;

  // Command Palette & Contextual Help
  isCommandPaletteOpen = false;
  isHelpDrawerOpen = false;
  commandCategories: CommandCategory[] = [];
  savingCosts = false;
  costsForm: Partial<DealCosts> = {};
  readonly costCurrencies = ['USD', 'EUR', 'GBP', 'AED', 'INR', 'CNY', 'AUD', 'CAD', 'SGD', 'JPY', 'CHF', 'ZAR', 'BRL', 'NGN', 'KES', 'MYR', 'THB', 'IDR', 'PKR', 'BDT'];
  
  estimatedRevenue: number | null = null;
  totalCosts: number = 0;
  grossProfit: number = 0;
  marginPercentage: number = 0;

  // India Compliance (only rendered when firmProfile.firm_country === 'IN')
  showPaymentConfirm = false;
  markingPayment = false;

  // Share Deal State
  showSharePopup = false;
  shareUrl = '';
  isGeneratingToken = false;
  showInviteModal = false;
  showShareTokenModal = false;



  // Notes state
  dealNotes = '';
  dealNotesSavingStatus: 'idle' | 'saving' | 'saved' = 'idle';
  private notesSubject = new Subject<string>();

  // Accordion expansion states
  isPnlExpanded = false;
  isComplianceExpanded = false;
  isNotesExpanded = false;

  // Document/Generation UI
  generatedDocs: any[] = [];


  manualConfirmations: string[] = [];

  // ── Guided Tour (First Run) ──
  showGuidedTour = false;
  tourStep = 1;

  // ── Progressive Deal Nudges ──
  get activeNudge() {
    if (!this.product) return null;
    const stage = this.product.pipeline_stage || 1;

    // 1. Payment method
    if (!this.product.payment_method) {
      return {
        title: 'Select how your buyer will pay',
        explanation: 'Payment method determines the required documents and compliance steps for the rest of the deal.',
        buttonText: 'Set payment method',
        action: () => this.scrollToElement('payment-selector-node'),
        status: 'action'
      };
    }

    // 2. Phase 1 PI
    if (stage === 1 && !this.getDocForStage(1) && !this.generatedDocs.some(d => d.doc_type === 'ProformaInvoice')) {
      return {
        title: 'Generate your Proforma Invoice',
        explanation: 'Your buyer needs this to arrange payment or open a Letter of Credit.',
        buttonText: 'Generate now',
        action: () => this.goToStudio('ProformaInvoice'),
        status: 'action'
      };
    }

    // 3. Phase 2 LC
    if (stage === 2 && this.product.payment_method === 'Letter of Credit' && !this.getDocForStage(2)) {
      return {
        title: 'Upload the Letter of Credit you received',
        explanation: 'Your buyer\'s bank should have sent you an LC. Upload it for verification.',
        buttonText: 'Upload LC',
        action: () => this.scrollToElement('doc-vault-section'),
        status: 'action'
      };
    }

    // 4. Phase 3 Packing List
    if (stage === 3 && !this.getDocForStage(3) && !this.generatedDocs.some(d => d.doc_type === 'PackingList')) {
      return {
        title: 'Generate your Packing List',
        explanation: 'Your freight forwarder needs this to book the container.',
        buttonText: 'Generate now',
        action: () => this.goToStudio('PackingList'),
        status: 'action'
      };
    }

    // 5. Phase 5 BL
    if (stage === 5 && !this.getDocForStage(5)) {
      return {
        title: 'Upload the Bill of Lading',
        explanation: 'The shipping line issues this when your cargo is loaded. It is the most important trade document.',
        buttonText: 'Upload BL',
        action: () => this.scrollToElement('doc-vault-section'),
        status: 'action'
      };
    }

    // 6. Phase 6 Commercial Invoice
    if (stage === 6 && !this.getDocForStage(6) && !this.generatedDocs.some(d => d.doc_type === 'CommercialInvoice')) {
      return {
        title: 'Generate your Commercial Invoice',
        explanation: 'This is the final invoice used for customs clearance at the destination.',
        buttonText: 'Generate now',
        action: () => this.goToStudio('CommercialInvoice'),
        status: 'action'
      };
    }

    // 7. No activity in last 5 days
    if (this.isActivityStale()) {
      return {
        title: 'Log your latest update on this deal',
        explanation: 'It has been more than 5 days since your last recorded activity. Keep the deal moving.',
        buttonText: 'Log activity',
        action: () => this.scrollToElement('activity-log-section'),
        status: 'action'
      };
    }

    // 8. Default
    return {
      title: 'Deal is on track',
      explanation: 'All priority actions are complete for the current phase.',
      buttonText: '',
      action: () => {},
      status: 'success'
    };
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

  toggleManualConfirmation(phaseNumber: number, key: string, event: Event) {
    const isChecked = (event.target as HTMLInputElement).checked;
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
    if (!this.product) return [];
    
    switch (phaseId) {
      case 1:
        return [
          {
            key: 'send_quotation',
            label: 'Send quotation to buyer',
            isManual: false,
            isOptional: false,
            isChecked: this.groupedStory.some(group => group.events?.some((e: any) => e.platform === 'Email' || e.action.toLowerCase().includes('email')))
          },
          {
            key: 'generate_pi',
            label: 'Generate Proforma Invoice',
            isManual: false,
            isOptional: false,
            actionType: 'generate_pi',
            isChecked: this.generatedDocs.some(d => d.doc_type === 'ProformaInvoice')
          },
          {
            key: 'agree_price',
            label: 'Agree on price and terms',
            isManual: false,
            isOptional: false,
            isChecked: this.generatedDocs.some(d => d.doc_type === 'ProformaInvoice' && d.status === 'final')
          }
        ];
      case 2:
        return [
          {
            key: 'select_payment',
            label: 'Select payment method',
            isManual: false,
            isOptional: false,
            isChecked: !!this.product.payment_method
          },
          {
            key: 'receive_payment',
            label: 'Receive payment confirmation or LC',
            isManual: false,
            isOptional: false,
            actionType: this.product.payment_method === 'Letter of Credit' ? 'upload_lc' : undefined,
            isChecked: (this.product.payment_method === 'TT Advance' && (!!this.product.payment_received_at || this.groupedStory.some(g => g.events?.some((e: any) => e.action.toLowerCase().includes('payment') || e.action.toLowerCase().includes('remittance'))))) ||
                       (this.product.payment_method === 'Letter of Credit' && this.getDocForStage(2) !== null)
          },
          {
            key: 'verify_payment',
            label: 'Verify payment arrangement before proceeding',
            isManual: true,
            isOptional: false,
            isChecked: this.isManualChecked('verify_payment')
          }
        ];
      case 3:
        return [
          {
            key: 'arrange_inspection',
            label: 'Arrange quality inspection if required',
            isManual: true,
            isOptional: true,
            isChecked: this.isManualChecked('arrange_inspection')
          },
          {
            key: 'generate_packing_list',
            label: 'Generate Packing List',
            isManual: false,
            isOptional: false,
            actionType: 'generate_pl',
            isChecked: this.generatedDocs.some(d => d.doc_type === 'PackingList')
          },
          {
            key: 'send_si',
            label: 'Send Shipping Instructions to freight forwarder',
            isManual: false,
            isOptional: false,
            isChecked: this.generatedDocs.some(d => d.doc_type === 'ShippingInstructions' && (d.status === 'final' || !!d.sent_at))
          }
        ];
      case 4:
        return [
          {
            key: 'provide_cargo_data',
            label: 'Provide cargo data to your Customs House Agent',
            isManual: true,
            isOptional: false,
            isChecked: this.isManualChecked('provide_cargo_data')
          },
          {
            key: 'upload_sb',
            label: 'Upload approved Shipping Bill from customs',
            isManual: false,
            isOptional: false,
            isChecked: this.getDocForStage(4) !== null
          }
        ];
      case 5:
        return [
          {
            key: 'confirm_vessel',
            label: 'Confirm vessel loading with freight forwarder',
            isManual: true,
            isOptional: false,
            isChecked: this.isManualChecked('confirm_vessel')
          },
          {
            key: 'review_bl_draft',
            label: 'Review Bill of Lading draft for errors',
            isManual: true,
            isOptional: false,
            isChecked: this.isManualChecked('review_bl_draft')
          },
          {
            key: 'upload_bl',
            label: 'Upload final Bill of Lading',
            isManual: false,
            isOptional: false,
            actionType: 'upload_bl',
            isChecked: this.getDocForStage(5) !== null
          }
        ];
      case 6:
        return [
          {
            key: 'generate_ci',
            label: 'Generate Commercial Invoice with BL number',
            isManual: false,
            isOptional: false,
            isChecked: this.generatedDocs.some(d => d.doc_type === 'CommercialInvoice')
          },
          {
            key: 'generate_coo',
            label: 'Generate Certificate of Origin draft',
            isManual: false,
            isOptional: false,
            isChecked: this.generatedDocs.some(d => d.doc_type === 'CertificateOfOrigin')
          },
          {
            key: 'certify_coo',
            label: 'Get Certificate of Origin certified by Chamber of Commerce',
            isManual: true,
            isOptional: false,
            isChecked: this.isManualChecked('certify_coo')
          },
          {
            key: 'prepare_docs',
            label: 'Prepare all documents for bank or buyer',
            isManual: true,
            isOptional: false,
            isChecked: this.isManualChecked('prepare_docs')
          }
        ];
      case 7:
        return [
          {
            key: 'present_docs',
            label: 'Present documents to bank or send to buyer',
            isManual: true,
            isOptional: false,
            isChecked: this.isManualChecked('present_docs')
          },
          {
            key: 'confirm_payment_receipt',
            label: 'Confirm payment received in bank account',
            isManual: this.firmProfile?.firm_country !== 'IN',
            isOptional: false,
            isChecked: this.firmProfile?.firm_country === 'IN' ? !!this.product.payment_received_at : this.isManualChecked('confirm_payment_receipt')
          },
          {
            key: 'file_ebrc',
            label: 'File eBRC if required',
            isManual: false,
            isOptional: false,
            isHidden: this.firmProfile?.firm_country !== 'IN',
            isChecked: !!this.product.ebrc_filed
          }
        ];
      default:
        return [];
    }
  }

  isPhaseComplete(phaseId: number): boolean {
    const checklist = this.getPhaseChecklist(phaseId);
    return checklist.filter(item => !item.isOptional && !item.isHidden).every(item => item.isChecked);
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
        a.download = `Aetra_DealDiary_${pName}_${date}.pdf`;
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
    this.isGeneratingToken = true;
    this.api.generateShareToken(this.product.id).subscribe({
      next: (res) => {
        const baseUrl = window.location.origin;
        this.shareUrl = `${baseUrl}/share/${res.token}`;
        this.showSharePopup = true;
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
      this.scrollToElement('quick-log-row');
      // Focus first quick log button if not already quick-logging
      if (!this.activeQuickLog) {
        const firstBtn = document.querySelector('.quick-log-btn') as HTMLElement;
        if (firstBtn) firstBtn.focus();
      } else {
        const input = document.getElementById('quick-log-input') as HTMLElement;
        if (input) input.focus();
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
          { id: 'log_call', label: 'Log a phone call', icon: '📞', action: () => { this.scrollToElement('quick-log-row'); this.openQuickLog('Phone Call', 'Called buyer. '); } },
          { id: 'log_wa', label: 'Log a WhatsApp update', icon: '💬', action: () => { this.scrollToElement('quick-log-row'); this.openQuickLog('WhatsApp', 'WhatsApp conversation. '); } },
          { id: 'open_studio', label: '✨ Open Document Studio', icon: '🎨', action: () => this.goToStudio() },
          { id: 'open_vault', label: '🛡️ Open Document Vault', icon: '🔒', action: () => this.goToVault() },
          { id: 'set_payment', label: 'Set payment method', icon: '💳', action: () => { this.updateProductStage(2); setTimeout(() => this.scrollToElement('payment-method-cards'), 100); } },
          { id: 'advance_phase', label: 'Advance to next phase', icon: '⏭️', action: () => { 
              const nudge = this.activeNudge;
              if (nudge && nudge.status !== 'success') {
                this.toast.error('Cannot advance: ' + nudge.title);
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
    if (localStorage.getItem('aetra_deal_tour_v1') !== '1') {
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
    localStorage.setItem('aetra_deal_tour_v1', 'hidden');
    this.showGuidedTour = false;
  }

  checkPhaseCompletion(stageId: number): boolean {
    const items = this.getPhaseChecklist(stageId);
    return items.filter((i: any) => !i.isOptional).every((i: any) => i.isChecked);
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
                this.refreshProductStory(this.product);
                this.fetchHealth(); // Fetch health score
                this.fetchComplianceRule(); // Fetch compliance rule
                this.loadDealCosts();
                this.loadGeneratedDocs();
                this.loadDealConfirmations(); // NEW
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
            this.toast.success(`Advanced to ${phaseName} — see your next actions above`);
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

Congratulations on completing this export deal via Aetra.`,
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

  saveDealNotes(notes: string) {
    if (!this.product) return;
    this.api.updateProductNotes(this.product.id, notes).subscribe({
      next: () => {
        this.dealNotesSavingStatus = 'saved';
        setTimeout(() => {
          if (this.dealNotesSavingStatus === 'saved') {
            this.dealNotesSavingStatus = 'idle';
          }
        }, 2000);
      },
      error: (err) => {
        console.error('Failed to save notes:', err);
        this.dealNotesSavingStatus = 'idle';
        this.toast.error('Notes could not be saved — check your connection');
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
          this.toast.error('Upload failed — file must be PDF, PNG, or JPG under 10MB');
        });
      }
    });
  }

  uploadVaultDocument(event: any, slotKey: string) {
    if (!this.product) return;
    const file = event.target.files[0];
    if (!file) return;

    this.isUploadingDoc = true;
    const formData = new FormData();
    formData.append('document', file);
    formData.append('doc_type', slotKey);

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
          this.toast.error('Upload failed — file must be PDF, PNG, or JPG under 10MB');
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

  // --- Quick Log & Smart Dates ---
  openQuickLog(type: string, prefix: string) {
    this.activeQuickLog = type;
    this.quickLogPlatform = type;
    this.quickLogSummary = prefix;
    
    // Auto-focus input after view updates
    setTimeout(() => {
      const input = document.getElementById('quick-log-input');
      if (input) input.focus();
    });
  }

  cancelQuickLog() {
    this.activeQuickLog = null;
    this.quickLogSummary = '';
  }

  submitQuickLog(stageId: number) {
    if (!this.quickLogSummary.trim() || this.isQuickLogging) return;
    
    this.isQuickLogging = true;
    const payload = {
      platform: this.quickLogPlatform,
      activity_type: 'Interaction',
      summary: this.quickLogSummary.trim(),
      remarks: '',
      stage_id: stageId,
      occurred_at: this.getNowLocal(),
      next_action: '',
      follow_up_date: null
    };

    this.api.addDealActivity(this.product!.id, payload).pipe(finalize(() => this.isQuickLogging = false)).subscribe({
      next: (newActivity) => {
        if (this.product) {
          if (!this.product.activities) this.product.activities = [];
          this.product.activities.unshift(newActivity);
          this.refreshProductStory(this.product);
        }
        this.cancelQuickLog();
        this.cdr.detectChanges();
        this.toast.success(`Activity logged instantly`);
      },
      error: (err) => {
        console.error('Failed to quick-log activity:', err);
        this.toast.error('Changes not saved — your connection may be interrupted');
      }
    });
  }

  setSmartDate(type: 'now' | '1h' | 'yesterday') {
    const d = new Date();
    if (type === '1h') d.setHours(d.getHours() - 1);
    else if (type === 'yesterday') d.setDate(d.getDate() - 1);
    
    d.setMinutes(d.getMinutes() - d.getTimezoneOffset());
    this.activityOccurredAt = d.toISOString().slice(0, 16);
  }

  // --- Activity History Filter & Search ---
  getFilteredActivities(events: any[]): any[] {
    if (!events) return [];
    let filtered = events;
    
    // Filter by type
    if (this.activityFilter !== 'All') {
      if (this.activityFilter === 'System') {
        filtered = filtered.filter(e => e.type === 'milestone' || e.type === 'macro');
      } else {
        filtered = filtered.filter(e => e.type === 'micro' && e.platform === this.activityFilter);
      }
    }
    
    // Filter by search query
    if (this.activitySearchQuery.trim()) {
      const q = this.activitySearchQuery.toLowerCase();
      filtered = filtered.filter(e => 
        (e.summary && e.summary.toLowerCase().includes(q)) || 
        (e.remarks && e.remarks.toLowerCase().includes(q)) ||
        (e.label && e.label.toLowerCase().includes(q))
      );
    }
    
    return filtered;
  }

  toggleActivityExpand(activityId: number | undefined) {
    if (!activityId) return;
    if (this.expandedActivities.has(activityId)) {
      this.expandedActivities.delete(activityId);
    } else {
      this.expandedActivities.add(activityId);
    }
  }

  deleteActivity(activityId: number | undefined) {
    if (!activityId || !confirm('Are you sure you want to delete this activity record?')) return;
    
    this.api.deleteDealActivity(activityId).subscribe({
      next: () => {
        if (this.product && this.product.activities) {
          this.product.activities = this.product.activities.filter(a => a.id !== activityId);
          this.refreshProductStory(this.product);
        }
        this.toast.success('Activity deleted');
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Failed to delete activity:', err);
        this.toast.error('Could not delete activity');
      }
    });
  }

  getTotalActivityCount(): number {
    if (!this.product || !this.product.activities) return 0;
    return this.product.activities.length;
  }

  addActivity(stageId: number) {
    if (this.isAddingActivity) return;
    this.activityError = '';

    if (!this.activityPlatform) {
      this.activityError = 'Select where this interaction happened — WhatsApp, Email, Call, or another platform.';
      return;
    }

    if (!this.activitySummary?.trim() || this.activitySummary.trim().length < 5) {
      this.activityError = 'Summarize what happened in at least 5 characters — for example: "Sent RFQ to supplier" or "Confirmed pricing".';
      return;
    }

    if (!this.product) {
      this.activityError = 'Product context is missing. Please reload the deal.';
      return;
    }

    this.isAddingActivity = true;
    const payload = {
      platform: this.activityPlatform,
      activity_type: 'Interaction',
      summary: this.activitySummary.trim(),
      remarks: this.activityRemarks.trim(),
      stage_id: stageId,
      occurred_at: this.activityOccurredAt,
      next_action: this.activityNextAction.trim(),
      follow_up_date: this.activityFollowUpDate || null
    };

    this.api.addDealActivity(this.product.id, payload).pipe(finalize(() => this.isAddingActivity = false)).subscribe({
      next: (newActivity) => {
        if (this.product) {
          if (!this.product.activities) this.product.activities = [];
          this.product.activities.unshift(newActivity);
          this.refreshProductStory(this.product);
        }
        this.toast.success('Activity logged');
        this.activitySummary = '';
        this.activityRemarks = '';
        this.activityNextAction = '';
        this.activityFollowUpDate = '';
        this.activityOccurredAt = this.getNowLocal();
        this.cdr.detectChanges();
        this.toast.success('Activity logged');
      },
      error: (err) => {
        console.error('Failed to log activity:', err);
        this.toast.error('Changes not saved — your connection may be interrupted');
      }
    });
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

  // ── Health Score Actions ───────────────────────────────────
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
    if (this.dealCosts) {
      this.totalCosts = (this.dealCosts.cost_of_goods || 0) +
                        (this.dealCosts.freight_cost || 0) +
                        (this.dealCosts.insurance_cost || 0) +
                        (this.dealCosts.inspection_fees || 0) +
                        (this.dealCosts.customs_fees || 0) +
                        (this.dealCosts.bank_charges || 0) +
                        (this.dealCosts.other_costs || 0);
    }

    if (this.estimatedRevenue !== null) {
      this.grossProfit = this.estimatedRevenue - this.totalCosts;
      this.marginPercentage = this.estimatedRevenue > 0 ? (this.grossProfit / this.estimatedRevenue) * 100 : 0;
    } else {
      this.grossProfit = 0 - this.totalCosts;
      this.marginPercentage = 0;
    }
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
      if (!this.costsForm.currency) {
        const tgt = this.product?.target_currency;
        this.costsForm.currency = tgt && this.costCurrencies.includes(tgt) ? tgt : 'USD';
      }
    } else if (this.editingCosts) {
      const tgt = this.product?.target_currency;
      this.costsForm = {
        cost_of_goods: 0,
        freight_cost: 0,
        insurance_cost: 0,
        inspection_fees: 0,
        customs_fees: 0,
        bank_charges: 0,
        other_costs: 0,
        other_costs_description: '',
        currency: tgt && this.costCurrencies.includes(tgt) ? tgt : 'USD'
      };
    }
  }

  saveCosts() {
    if (!this.product) return;
    this.savingCosts = true;
    
    const payload: DealCosts = {
      id: this.dealCosts?.id || 0,
      product_id: this.product.id,
      cost_of_goods: Number(this.costsForm.cost_of_goods) || 0,
      freight_cost: Number(this.costsForm.freight_cost) || 0,
      insurance_cost: Number(this.costsForm.insurance_cost) || 0,
      inspection_fees: Number(this.costsForm.inspection_fees) || 0,
      customs_fees: Number(this.costsForm.customs_fees) || 0,
      bank_charges: Number(this.costsForm.bank_charges) || 0,
      other_costs: Number(this.costsForm.other_costs) || 0,
      other_costs_description: this.costsForm.other_costs_description || '',
      currency: this.costsForm.currency || 'USD'
    };

    this.api.updateDealCosts(this.product.id, payload).subscribe({
      next: (savedCosts) => {
        this.zone.run(() => {
          this.dealCosts = savedCosts;
          this.calculatePnL();
          this.savingCosts = false;
          this.editingCosts = false;
          this.cdr.detectChanges();
          this.toast.success('P&L costs saved — margin updated');
        });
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
          this.toast.success('Payment recorded — deal advanced to closed');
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

  getSlotStatus(slot: any): 'Missing' | 'Optional' | 'Uploaded' | 'Verified' {
    const doc = this.getDocForSlot(slot.key);
    if (!doc) return slot.required ? 'Missing' : 'Optional';
    if (doc.is_verified) return 'Verified';
    return 'Uploaded';
  }

  getPhaseDocStatus(phaseId: number): 'green' | 'amber' | 'red' {
    const phase = this.vaultPhases.find(p => p.id === phaseId);
    if (!phase) return 'red';
    
    const slots = phase.slots;
    const statuses = slots.map(s => this.getSlotStatus(s));
    
    if (statuses.every(s => s === 'Verified' || s === 'Optional')) {
      const hasAnyUploaded = slots.some(s => this.getDocForSlot(s.key));
      return hasAnyUploaded ? 'green' : (slots.some(s => s.required) ? 'red' : 'green');
    }
    
    if (statuses.some(s => s === 'Missing')) return 'red';
    return 'amber';
  }

  getDocProgress() {
    const allSlots = this.vaultPhases.flatMap(p => p.slots);
    const requiredSlots = allSlots.filter(s => s.required);
    const readyCount = requiredSlots.filter(s => {
      const doc = this.getDocForSlot(s.key);
      return doc && doc.is_verified;
    }).length;
    
    return {
      ready: readyCount,
      total: requiredSlots.length,
      percent: requiredSlots.length > 0 ? (readyCount / requiredSlots.length) * 100 : 0
    };
  }

  getDaysToExpiryInline(doc: ProductDocument): number | null {
    if (!doc || !doc.expires_at) return null;
    const now = new Date();
    const exp = new Date(doc.expires_at);
    const diffTime = exp.getTime() - now.getTime();
    return Math.ceil(diffTime / (1000 * 60 * 60 * 24));
  }

  isGeneratedDoc(slotKey: string): boolean {
    return ['quotation', 'proforma_invoice', 'sales_contract', 'commercial_invoice', 'packing_list', 'bank_cover_letter'].includes(slotKey);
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
        this.toast.success('Document verified');
        this.cdr.detectChanges();
      },
      error: () => this.toast.error('Could not verify document')
    });
  }
}
