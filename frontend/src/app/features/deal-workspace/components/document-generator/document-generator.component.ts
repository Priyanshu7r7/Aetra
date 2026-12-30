import { Component, OnInit, OnDestroy, ChangeDetectorRef, NgZone, ViewChild } from '@angular/core';
import { DomSanitizer, SafeHtml } from '@angular/platform-browser';
import { CommonModule, Location } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterModule, Router } from '@angular/router';
import { buildDealRoute, buildLeadRoute } from '../../../../core/utils/route.util';
import { ApiService } from '../../../../core/services/api.service';
import { DealHealthService } from '../../../../core/services/deal-health.service';
import { DocumentCatalogService } from '../../../../core/services/document-catalog.service';
import { DocumentWorkspaceStateService } from '../../../../core/services/document-workspace-state.service';
import { WorkspaceDocCard, WorkspaceDocumentState } from '../../../../core/models/document-workspace.models';
import { getCombinedPhasesForShipment } from '../../../../core/utils/document-index.util';
import { getTraceabilityProfile } from '../../../../core/utils/traceability.util';
import { ToastService } from '../../../../core/services/toast.service';
import { GovernanceService } from '../../../../core/services/governance.service';
import { Lead } from '../../../../core/models/lead.interface';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { ComplianceMatrix, DocumentRequirement } from '../../../../core/models/compliance-rule.interface';
import { finalize, takeUntil, filter, catchError } from 'rxjs/operators';
import { Subject, forkJoin, of } from 'rxjs';
import { A4DocumentPreviewComponent } from '../../../../shared/components/a4-document-preview/a4-document-preview.component';
import { DocumentReadinessModalComponent } from '../document-readiness-modal/document-readiness-modal.component';
import { ShipLoaderComponent } from '../../../../shared/components/ship-loader/ship-loader.component';
import { ComplianceVerificationModalComponent } from '../compliance-verification-modal/compliance-verification-modal.component';
import { TRADE_COUNTRIES } from '../../../../features/contacts/contacts.component';
export interface ValidationError {
  field_name: string;
  current_value: string;
  fix_location: string;
  message: string;
}

import { AiExtractionOverlayComponent } from '../ai-extraction-overlay/ai-extraction-overlay';
import { NormalizeInputDirective } from '../../../../shared/directives/normalize-input.directive';
import {
  cleanSingleLine,
  getTradeFieldNormalizeMode,
  normalizeByMode,
  normalizeCompactCode,
  NormalizeInputMode,
  normalizeEntityTitle,
  normalizeSentence,
  normalizeSmartTitle
} from '../../../../core/utils/text-normalize.util';

@Component({
  selector: 'app-document-generator',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, A4DocumentPreviewComponent, DocumentReadinessModalComponent, ShipLoaderComponent, ComplianceVerificationModalComponent, AiExtractionOverlayComponent, NormalizeInputDirective],
  templateUrl: './document-generator.component.html',
  styleUrls: ['./document-generator.component.css']
})
export class DocumentGeneratorComponent implements OnInit, OnDestroy {
  @ViewChild(A4DocumentPreviewComponent) previewRef!: A4DocumentPreviewComponent;
  private destroy$ = new Subject<void>();
  leadId!: number;
  dealId!: number;
  lead: Lead | null = null;
  product: LeadProduct | null = null;
  firmProfile: any = null;
  complianceMatrix: ComplianceMatrix | null = null;

  loading = true;
  errorMessage = '';
  private loadingTimeout: any = null;
  generatedDocs: any[] = [];
  shipments: any[] = [];
  selectedShipmentTab: number | null = null;

  // Shipment selector modal
  isShipmentSelectorModalOpen: boolean = false;
  shipmentSelectorDocType: string = '';
  selectedShipmentIdForGeneration: number | null = null;

  complianceStatus: any = null;

  generatingDocType: string | null = null;
  generatingShipmentId: number | null = null;
  isGeneratingDoc = false;
  generationForm: any = {};
  requiredFields: any[] = [];
  validationErrors: ValidationError[] = [];

  confirmingComplianceDocType: string | null = null;
  confirmingFreightConflictDocType: string | null = null;
  backendComplianceError: string | null = null;

  viewingGenDoc: any = null;
  parsedDocData: any = null;
  downloadingDocId: number | null = null;
  pdfError: string = '';

  // SMTP tracking
  sendingDocId: number | null = null;
  sendForm = { to: '', cc: '', subject: '', message: '' };
  isSendingDoc = false;
  emailErrorStatus: number | null = null;
  emailErrorMessage: string = '';

  // Unified Document Studio State
  selectedPhase: number = 1;
  currentFilter: 'all' | 'upload' | 'generated' | 'missing' = 'all';
  unifiedDocs: any[] = []; // cached — rebuilt only when data/filter changes
  workspaceState: WorkspaceDocumentState | null = null;
  confirmRegenerateDocId: number | null = null;

  isReadinessModalOpen = false;
  readinessDocType = '';
  readinessDocLabel = '';

  // Readiness Scores
  readinessScores: { [docType: string]: any } = {};

  // Copy Modal State
  allDeals: any[] = [];
  // Modals & UI States
  isCopyModalOpen = false;
  copySourceDocType = '';
  copyTargetDealId: number | null = null;

  isComplianceModalOpen = false;
  cachedAvailableDocs: any[] = [];

  // Collecting Bank Modal State (ICC URC 522 DP / DA)
  isCollectingBankModalOpen = false;
  isSavingCollectingBank = false;
  collectingBankForm = {
    bank_name: '',
    bank_swift: '',
    collecting_bank_branch: '',
    collecting_bank_address: '',
    payment_tenor: ''
  };

  // O(1) Fast Lookup Registry: Maps Engine slot_keys to Document Studio generator types
  private readonly GENERATOR_SLOT_MAP: Record<string, string> = {
    'quotation': 'Quotation',
    'proforma_invoice': 'ProformaInvoice',
    'sales_contract': 'SalesContract',
    'commercial_invoice': 'CommercialInvoice',
    'packing_list': 'PackingList',
    'shipping_instructions': 'ShippingInstructions',
    'sli': 'SLI',
    'shippers_letter_of_instruction': 'SLI',
    'solas_vgm': 'SolasVgmDeclaration',
    'solas_vgm_declaration': 'SolasVgmDeclaration',
    'coo': 'CertificateOfOrigin',
    'certificate_of_origin': 'CertificateOfOrigin',
    'non_dg_declaration': 'NonDgDeclaration',
    'dangerous_goods_dec': 'DangerousGoodsDeclaration',
    'dangerous_goods_declaration': 'DangerousGoodsDeclaration',
    'bank_cover_letter': 'BankCoverLetter',
    'beneficiary_certificate': 'BeneficiaryCertificate',
    'beneficiary_statement': 'BeneficiaryCertificate',
    'bill_of_exchange': 'BillOfExchange',
    'lc_compliance_report': 'LcComplianceReport',
    'shipping_bill_data_sheet': 'ShippingBillDataSheet',
    'rodtep_claim_sheet': 'RodtepClaimSheet',
    'wood_packaging_declaration': 'WoodPackagingDeclaration',
    'ispm15_declaration': 'WoodPackagingDeclaration',
    'packing_declaration': 'WoodPackagingDeclaration',
    'weight_certificate': 'WeightCertificate',
    'weight_measurement_certificate': 'WeightCertificate',
    'weight_list': 'WeightCertificate',
    'certificate_of_conformity': 'CertificateOfConformity',
    'coc': 'CertificateOfConformity',
    'sdoc': 'CertificateOfConformity',
    'non_asbestos_declaration': 'NonAsbestosDeclaration',
    'asbestos_free_declaration': 'NonAsbestosDeclaration',
    'nad': 'NonAsbestosDeclaration',
    'warehouse_release': 'WarehouseRelease',
    'notice_of_shipment': 'ShippingAdvice',
    'shipping_advice': 'ShippingAdvice',
    'rex_statement': 'RexStatement',
  };

  // Multi-shipment hierarchical vault (Order-scoped vs Shipment-scoped docs)
  readonly MASTER_DOC_TYPES = ['Quotation', 'ProformaInvoice', 'SalesContract', 'LcComplianceReport', 'WarehouseRelease'];
  shipmentDocSets: { shipment: any; docs: any[] }[] = []; // Per-shipment doc arrays
  masterDocs: any[] = []; // Master-level docs (Phase 1 & 2)

  readonly DOCUMENT_TYPES = [
    { type: 'Quotation', label: 'Quotation', icon: '📝', desc: 'Initial offer to buyer', details: 'Used to provide an estimated cost to the buyer. Contains itemized prices, quantities, and terms. Important for establishing initial trade interest and negotiating the deal.' },
    { type: 'ProformaInvoice', label: 'Proforma Invoice (PI)', icon: '📄', desc: 'Binding sales offer', subtitle: 'Sent before shipment. Used by the buyer to arrange payment or open a Letter of Credit. Not used for customs clearance at the destination.', details: 'Serves as a preliminary bill of sale sent to buyers in advance of a shipment. Contains exact pricing, quantities, and shipping terms. Extremely important as it is often used by buyers to secure import licenses or open a Letter of Credit.' },
    { type: 'SalesContract', label: 'Sales Contract (SPA)', icon: '🤝', desc: 'Legally binding agreement', details: 'A formal agreement between the buyer and seller. Contains all negotiated terms, delivery schedules, and payment conditions. Essential for legal protection and dispute resolution in international trade.' },
    { type: 'CommercialInvoice', label: 'Commercial Invoice', icon: '💰', desc: 'Final export invoice', subtitle: 'Sent after shipment. Contains the actual Bill of Lading number and ship date. Used for customs clearance at the destination. Must match the Proforma Invoice in price, quantity, and terms.', details: 'The final accounting document for the transaction. Contains the definitive value of the shipped goods. Used globally by customs authorities to assess duties and taxes.' },
    { type: 'LcComplianceReport', label: 'LC Compliance Report', icon: '📋', desc: 'Letter of Credit checks', details: 'An internal automated audit report. Contains a discrepancy check between your drafted documents and the Letter of Credit requirements. Important for ensuring guaranteed payment from the bank.' },
    { type: 'NonDgDeclaration', label: 'Non-DG Declaration', icon: '🚫', desc: 'Non-Dangerous Goods statement', warning: 'Ensure your cargo has been correctly classified under the IMDG Code before issuing this declaration. Incorrect declaration of dangerous goods is a criminal offence in most jurisdictions.', details: 'A declaration stating the cargo is safe for transport. Contains shipping details and hazard classifications. Required by airlines and shipping lines to ensure compliance with global safety regulations (IMDG Code, ICAO, IATA).' },
    { type: 'DangerousGoodsDeclaration', label: 'Dangerous Goods Declaration (IMO MDGF)', icon: '☣️', desc: 'IMO Multimodal DG Declaration (FAL Form 7)', warning: 'Strict statutory compliance under SOLAS Chapter VII and IMDG Code Chapter 5.4. Ensure UN Number, IMDG Class, Packing Group, and 24/7 Emergency Contact are verified against the manufacturer\'s MSDS.', details: 'A statutory declaration required for all hazardous maritime and multimodal cargo. Contains mandatory UN numbers, proper shipping names, hazard classes, packing groups, and certified Container Packing Certificate (Box 20).' },
    { type: 'PackingList', label: 'Packing List', icon: '📦', desc: 'Detailed cargo breakdown', details: 'A detailed inventory of the shipment. Contains weights, dimensions, and box quantities. Crucial for freight forwarders booking cargo space and customs officials during physical inspections.' },
    { type: 'ShippingInstructions', label: 'Shipping Instructions', icon: '🚢', desc: 'Carrier instructions', warning: 'Send this document to your freight forwarder ONLY. Do not send to the shipping line directly. Your freight forwarder will arrange the Bill of Lading from the shipping line using these instructions.', details: 'Detailed instructions provided to the freight forwarder. Contains shipper, consignee, and cargo specifics. Used directly to draft the final Bill of Lading, making accuracy paramount.' },
    { type: 'SLI', label: "Shipper's Letter of Instruction (SLI)", icon: '📜', desc: 'Forwarder authority & customs mandate', warning: 'This is a legally binding Power of Attorney mandate instructing your freight forwarder to handle export cargo and declare statutory customs filings on your behalf.', details: "A comprehensive export dispatch and legal authority document for your freight forwarder. Transmits cargo logistics details, statutory customs declarations (US AES/EEI, Indian ICEGATE, UK/EU CDS/ATLAS), and authorizes customs representation." },
    { type: 'CertificateOfOrigin', label: 'Certificate of Origin', icon: '🌍', desc: 'Customs declaration', warning: 'After generating, take the printed document to your Chamber of Commerce for official stamping and certification. The document is not legally valid without this stamp. Processing typically takes 1–3 business days.', details: 'A document verifying where the goods were manufactured. Contains exporter details and product origins. Extremely important as buyers need this to claim preferential tariff rates under free trade agreements.' },
    { type: 'BillOfExchange', label: 'Bill of Exchange', icon: '🏦', desc: 'Draft for payment', details: 'A financial instrument demanding payment. Contains the amount due and payment terms. Used primarily in documentary collections to legally compel the buyer to pay before receiving the Bill of Lading.' },
    { type: 'BankCoverLetter', label: 'Bank Cover Letter', icon: '🏛️', desc: 'LC submission letter', details: 'A formal letter addressed to the negotiating bank. Contains a list of all documents being submitted. Important for establishing a clear paper trail when presenting documents under a Letter of Credit.' },
    { type: 'ShippingBillDataSheet', label: 'Customs Export Declaration', icon: '🗂️', desc: 'National customs filing schedule (Universal)', warning: 'This data sheet is for your licensed Customs Broker to file on the national customs single window. It is not the final customs clearance itself — your broker generates the official clearance using this data.', details: 'A structured data sheet for your Customs Broker containing all fields required to file on the national customs single window (ICEGATE, ACE EEI, EU AES EAD, UK CDS, UAE Mirsal, UNCTAD ASYCUDA).' },
    { type: 'RodtepClaimSheet', label: 'RoDTEP / Drawback Claim Sheet', icon: '💹', desc: 'Export incentive claim (India)', indiaOnly: true, details: 'A calculation sheet for claiming RoDTEP (Remission of Duties and Taxes on Export Products) or Duty Drawback benefits from the Government of India. Generate this after receiving payment and filing the eBRC.' },
    { type: 'SolasVgmDeclaration', label: 'SOLAS VGM Declaration', icon: '⚖️', desc: 'Verified Gross Mass (IMO SOLAS VI/2)', oceanOnly: true, details: 'Statutory container weight declaration required before vessel loading under the "No VGM, No Load" rule.' },
    { type: 'BeneficiaryCertificate', label: 'Beneficiary Certificate', icon: '📜', desc: 'LC compliance statement (UCP 600)', lcOnly: true, details: 'A formal statement issued and signed by the beneficiary certifying compliance with specific LC clauses (courier dispatch, vessel age/class, goods quality, or custom verbatim terms) under ICC UCP 600 / ISBP 745.' },
    { type: 'WoodPackagingDeclaration', label: 'ISPM-15 Wood Packaging Declaration', icon: '🪵', desc: 'Biosecurity & plant health declaration', details: 'A statutory declaration certifying compliance with international plant quarantine standard ISPM-15 or certifying that zero solid timber was used (non-wood exempt).' },
    { type: 'WeightCertificate', label: 'Weight & Measurement Certificate', icon: '⚖️', desc: "Shipper's statutory weight & CBM list", details: "A statutory certificate executed by the exporter certifying exact gross, tare, and net weights, packaging units, and CBM/CFT dimensions required for customs clearance, bulk commodity settlements, and LC banking negotiation under ICC UCP 600 / ISBP 745." },
    { type: 'CertificateOfConformity', label: "Manufacturer's Certificate of Conformity", icon: '🛡️', desc: "Supplier's Declaration of Conformity (ISO/IEC 17050-1 & SDoC)", details: "A statutory declaration executed by the manufacturer certifying that the consignment conforms to declared international standards, safety directives, and contractual specifications. Valid for LC banking negotiation under ICC UCP 600 Art. 14 and customs commercial clearance packs." },
    { type: 'NonAsbestosDeclaration', label: 'Non-Asbestos Declaration', icon: '🛡️', desc: 'Nil-asbestos warranty (ABF Reg 4C)', details: 'A statutory declaration executed by the exporter certifying zero (0.00%) asbestos across all 6 prohibited silicate forms under Australian Border Force Reg 4C and international trade regulations.' },
    { type: 'WarehouseRelease', label: 'Warehouse / Factory Gate Release Note', icon: '🏭', desc: 'EXW factory handover note', details: 'Official handover release proving cargo was placed unconditionally at the buyer\'s disposal at the seller\'s premises under Incoterms 2020 EXW.' },
    { type: 'ShippingAdvice', label: 'Notice of Shipment (Shipping Advice)', icon: '📣', desc: 'CFR / CPT statutory sailing notice', details: 'Immediate vessel/carrier departure notice issued under CFR or CPT Incoterms 2020 enabling the buyer to bind marine cargo insurance.' },
    { type: 'RexStatement', label: 'EU REX Statement on Origin', icon: '🇪🇺', desc: 'EU Registered Exporter origin declaration', details: 'Origin self-certification statement issued by an EU Registered Exporter (REX) supporting preferential FTA duty treatment.' },
  ];

  get availableDocumentTypes(): any[] {
    if (this.workspaceState) {
      const allowedTypes = new Set<string>();
      for (const d of this.unifiedDocs || []) {
        if (d.docType) allowedTypes.add(d.docType);
      }
      for (const opt of this.workspaceState.available_optional_catalog || []) {
        if (opt.source_type === 'generated' && opt.doc_type) {
          allowedTypes.add(opt.doc_type);
        }
      }
      if (allowedTypes.size > 0) {
        return this.DOCUMENT_TYPES.filter(d => allowedTypes.has(d.type));
      }
    }
    const isIndia = (this.firmProfile?.firm_country || this.firmProfile?.country || 'IN').toUpperCase() === 'IN';
    const isOcean = this.isOceanTransport();
    const isLc = this.isLetterOfCredit();
    return this.DOCUMENT_TYPES.filter(d =>
      (!(d as any).indiaOnly || isIndia) &&
      (!(d as any).oceanOnly || isOcean) &&
      (!(d as any).lcOnly || isLc)
    );
  }

  leadPublicId = '';
  dealPublicId = '';

  constructor(
    private route: ActivatedRoute,
    private router: Router,
    private location: Location,
    private api: ApiService,
    private dealHealthService: DealHealthService,
    private catalogService: DocumentCatalogService,
    private workspaceStateSvc: DocumentWorkspaceStateService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private toast: ToastService,
    private sanitizer: DomSanitizer,
    private govService: GovernanceService
  ) { }

  complianceRules: any = null;
  showPiPackaging = false;
  showSliAdvanced = false;
  showFtaOriginAccordion = false;
  includePackingListAnnex = true;

  ngOnInit() {
    // Eagerly initialize Document Catalog SSOT
    this.catalogService.getUnifiedCatalog().pipe(takeUntil(this.destroy$)).subscribe(() => {
      if (!this.workspaceState && this.product) {
        this.rebuildUnifiedDocs();
        this.cdr.detectChanges();
      }
    });

    // Load data when route params are available (supports public_id slugs and legacy numeric IDs)
    this.route.paramMap.pipe(takeUntil(this.destroy$)).subscribe(params => {
      const leadRef = params.get('id') || '';
      const dealRef = params.get('dealId') || '';
      if (leadRef && dealRef) {
        this.loading = true;
        this.errorMessage = '';
        this.api.resolveDealRef(dealRef).pipe(takeUntil(this.destroy$)).subscribe({
          next: res => {
            this.leadId = res.lead_id;
            this.dealId = res.deal_id;
            this.leadPublicId = res.lead_public_id || '';
            this.dealPublicId = res.deal_public_id || '';
            if (
              this.leadPublicId &&
              this.dealPublicId &&
              (leadRef !== this.leadPublicId || dealRef !== this.dealPublicId)
            ) {
              const url = this.router.serializeUrl(
                this.router.createUrlTree(
                  [...buildDealRoute(this.leadPublicId, this.dealPublicId, this.router.url), 'documents'],
                  { queryParams: this.route.snapshot.queryParams }
                )
              );
              this.location.replaceState(url);
            }
            this.loadData();
          },
          error: () => {
            this.loading = false;
            this.errorMessage = 'Deal not found or access denied.';
            this.cdr.detectChanges();
          }
        });
      } else {
        this.loading = false;
        this.errorMessage = 'Invalid route — missing lead or deal ID.';
        this.cdr.detectChanges();
      }
    });

    // Listen to query param changes (e.g. browser back/forward buttons)
    // Only act on them if data is already loaded. The initial load is handled in loadData().
    this.route.queryParams.pipe(
      takeUntil(this.destroy$)
    ).subscribe(params => {
      if (!this.loading) {
        if (params['type']) {
          this.selectDoc(params['type']);
        }

        if (params['gatekeeper'] === 'true') {
          if (!this.isComplianceModalOpen) {
            this.openComplianceModal();
          }
        } else {
          // If gatekeeper param is missing but modal is open, close it
          if (this.isComplianceModalOpen) {
            this.isComplianceModalOpen = false; // Set directly to avoid loop with closeComplianceModal()
          }
        }
      }
    });
  }

  ngOnDestroy() {
    this.destroy$.next();
    this.destroy$.complete();
    if (this.loadingTimeout) {
      clearTimeout(this.loadingTimeout);
    }
  }

  loadData() {
    this.loading = true;
    this.errorMessage = '';

    // Safety timeout — if backend never responds, stop the infinite loader after 15s
    if (this.loadingTimeout) clearTimeout(this.loadingTimeout);
    this.loadingTimeout = setTimeout(() => {
      if (this.loading) {
        this.loading = false;
        this.errorMessage = 'Request timed out — please check your connection and try again.';
        this.cdr.detectChanges();
      }
    }, 15000);

    forkJoin({
      lead: this.api.getLead(this.leadId),
      firmProfile: this.api.getFirmProfile(),
      docs: this.api.getGeneratedDocs(this.dealId),
      leads: this.api.getLeads(),
      complianceRules: this.api.getProductComplianceRules(this.dealId).pipe(catchError(() => of({ required_documents: [], mandatory_banking_forms: [] }))),
      complianceStatus: this.api.getDealComplianceStatus(this.dealId).pipe(catchError(() => of(null))),
      complianceMatrix: this.api.getDealComplianceMatrix(this.dealId).pipe(catchError(() => of(null))),
      shipments: this.api.getDealShipments(this.leadId, this.dealId).pipe(catchError(() => of([]))),
      workspaceState: this.workspaceStateSvc.getWorkspaceDocumentState(this.dealId).pipe(catchError(() => of(null)))
    }).pipe(takeUntil(this.destroy$)).subscribe({
      next: (results) => {
        this.lead = results.lead;
        if (this.lead.products && Array.isArray(this.lead.products)) {
          this.product = this.lead.products.find((p: any) => p.id === this.dealId) || null;
        } else {
          this.product = null;
        }

        if (!this.product) {
          this.loading = false;
          this.errorMessage = 'Deal not found — it may have been deleted.';
          this.cdr.detectChanges();
          return;
        }

        this.selectedPhase = this.product.pipeline_stage || 1;
        this.currentPhaseId = this.product.pipeline_stage || 1;
        this.firmProfile = results.firmProfile;
        this.generatedDocs = results.docs || [];
        this.complianceRules = results.complianceRules;
        this.complianceStatus = results.complianceStatus;
        this.complianceMatrix = results.complianceMatrix;
        this.shipments = results.shipments || [];
        this.workspaceState = results.workspaceState;

        const shipParam = Number(this.route.snapshot.queryParamMap.get('shipmentId'));
        const rememberedShip = this.workspaceStateSvc.getSelectedShipmentId(this.dealId);
        const preferredShip = (shipParam && this.shipments.some(s => s.id === shipParam))
          ? shipParam
          : ((rememberedShip && this.shipments.some(s => s.id === rememberedShip)) ? rememberedShip : null);
        if (preferredShip) {
          this.selectedShipmentTab = preferredShip;
        } else if (this.selectedShipmentTab === null && this.shipments.length > 0) {
          this.selectedShipmentTab = this.shipments[0].id;
        }
        if (this.selectedShipmentTab) {
          this.workspaceStateSvc.setSelectedShipmentId(this.dealId, this.selectedShipmentTab);
        }

        const deals: any[] = [];
        results.leads.forEach(l => {
          if (l.products) {
            l.products.forEach((p: any) => {
              if (p.id !== this.dealId) {
                deals.push({ ...p, lead_contact: l.contact_name });
              }
            });
          }
        });
        this.allDeals = deals;

        this.loading = false;
        if (this.loadingTimeout) {
          clearTimeout(this.loadingTimeout);
          this.loadingTimeout = null;
        }

        this.rebuildUnifiedDocs();
        this.loadReadinessScores();

        // Process initial query params
        const typeParam = this.route.snapshot.queryParamMap.get('type');
        if (typeParam) {
          this.selectDoc(typeParam);
        }
        const gatekeeperParam = this.route.snapshot.queryParamMap.get('gatekeeper');
        if (gatekeeperParam === 'true' && !this.isComplianceModalOpen) {
          this.openComplianceModal();
        }

        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Failed to load data', err);
        this.loading = false;
        this.errorMessage = 'Failed to load deal data — is the server running?';
        this.cdr.detectChanges();
      }
    });
  }

  loadGeneratedDocs() {
    forkJoin({
      docs: this.api.getGeneratedDocs(this.dealId),
      workspaceState: this.workspaceStateSvc.getWorkspaceDocumentState(this.dealId).pipe(catchError(() => of(this.workspaceState)))
    }).subscribe({
      next: ({ docs, workspaceState }) => {
        this.generatedDocs = docs || [];
        this.workspaceState = workspaceState;
        this.rebuildUnifiedDocs();
        this.cdr.detectChanges();
      }
    });
  }

  isCargoHazardous(shipmentId?: number): boolean {
    if (shipmentId && this.shipments && this.shipments.length > 0) {
      const s = this.shipments.find((sh: any) => sh.id === shipmentId);
      if (s && s.is_hazardous !== undefined && s.is_hazardous !== null) {
        return !!s.is_hazardous;
      }
    }
    return !!this.product?.is_hazardous;
  }

  isOceanTransport(shipmentId?: number): boolean {
    if (shipmentId && this.shipments && this.shipments.length > 0) {
      const shp = this.shipments.find((s: any) => s.id === shipmentId);
      if (shp && shp.transport_mode) {
        const m = shp.transport_mode.toLowerCase();
        return !['air', 'road', 'rail', 'truck'].includes(m);
      }
    }
    const mode = (this.shipments?.[0]?.transport_mode || this.product?.transport_mode || 'sea').toLowerCase();
    return !['air', 'road', 'rail', 'truck'].includes(mode);
  }

  isAirTransport(shipmentId?: number): boolean {
    if (shipmentId && this.shipments && this.shipments.length > 0) {
      const shp = this.shipments.find((s: any) => s.id === shipmentId);
      if (shp && shp.transport_mode) {
        return shp.transport_mode.toLowerCase().includes('air');
      }
    }
    const mode = (this.shipments?.[0]?.transport_mode || this.product?.transport_mode || '').toLowerCase();
    return mode.includes('air');
  }

  isLetterOfCredit(): boolean {
    const pm = ((this.product?.payment_method || '') + ' ' + ((this.product as any)?.payment_terms || '')).toUpperCase();
    return pm.includes('LC') || pm.includes('LETTER OF CREDIT') || pm.includes('L/C');
  }

  /** SSOT check for whether a docType belongs to Order/Master scope (Phases 1-2). */
  private isMasterDocType(docType?: string): boolean {
    if (!docType) return false;
    const desc = this.catalogService?.getDescriptor(docType);
    if (desc) {
      return desc.scope === 'ORDER';
    }
    return this.MASTER_DOC_TYPES.includes(docType);
  }

  private projectCardToStudioDef(card: WorkspaceDocCard): any {
    const meta = card.doc_type ? this.DOCUMENT_TYPES.find((d: any) => d.type === card.doc_type) : undefined;
    const stateNum = card.status === 'missing' ? 1 : ((card.status === 'draft' || card.status === 'uploaded') ? 2 : 3);
    const statusText = (card.status === 'final' || card.status === 'sent') ? 'Final' : (card.status === 'draft' ? 'Draft' : 'Not Started');

    return {
      key: card.key,
      name: card.name,
      label: card.name,
      type: card.source_type,
      docType: card.doc_type,
      phaseId: card.phase,
      scope: card.scope,
      _shipmentId: card.shipment_id ?? undefined,
      required: card.required,
      statute: card.statute,
      consequence: card.risk_if_omitted,
      desc: card.description,
      details: meta?.details || card.description,
      status: card.status,
      statusInfo: card.source_type === 'generated'
        ? { status: statusText, class: card.status_class, doc: card.generated_doc || null }
        : undefined,
      vaultDoc: card.vault_doc || null,
      legacyGeneratedDoc: card.legacy_generated_doc || null,
      legacyVaultDoc: card.legacy_vault_doc || null,
      uiStatus: { text: card.status_label, class: card.status_class, state: stateNum }
    };
  }

  /** Rebuilds the cached unified docs list directly from Backend SSOT WorkspaceDocumentState. */
  rebuildUnifiedDocs() {
    if (this.workspaceState) {
      const allDocs: any[] = [];
      const masterArr: any[] = [];

      for (const pg of this.workspaceState.master_phases || []) {
        for (const card of pg.docs || []) {
          const def = this.projectCardToStudioDef(card);
          masterArr.push(def);
          allDocs.push(def);
        }
      }

      this.shipmentDocSets = (this.workspaceState.shipment_vaults || []).map(vault => {
        const docs: any[] = [];
        for (const pg of vault.phases || []) {
          for (const card of pg.docs || []) {
            const def = this.projectCardToStudioDef(card);
            docs.push(def);
            allDocs.push(def);
          }
        }
        return { shipment: vault.shipment, docs };
      });

      this.masterDocs = masterArr;
      this.unifiedDocs = allDocs;
      return;
    }

    const firmCountry = this.firmProfile?.firm_country || '';
    const incoterm = (this.product?.incoterm || '').toUpperCase();
    const isInsuranceRequired = incoterm.includes('CIF') || incoterm.includes('CIP');

    let allDocs: any[] = [];
    const masterDocsArr: any[] = [];

    // Helper to build an extended doc definition
    const buildExtendedDoc = (doc: any, phaseId: number, shipmentId?: number): any | null => {
      if (doc.indiaOnly && firmCountry !== 'IN') return null;
      if (doc.oceanOnly && !this.isOceanTransport(shipmentId)) return null;
      if (doc.lcOnly && !this.isLetterOfCredit()) return null;

      let extendedDoc: any = { ...doc, phaseId };
      if (shipmentId) extendedDoc._shipmentId = shipmentId;

      if (doc.statute) extendedDoc.statute = doc.statute;
      if (doc.consequence) extendedDoc.consequence = doc.consequence;

      if (doc.key === 'insurance_cert') {
        extendedDoc.required = isInsuranceRequired;
        if (isInsuranceRequired) {
          extendedDoc.details = 'Proof of transit insurance. REQUIRED for your incoterm (' + (this.product?.incoterm || '') + '). Contains coverage amount and terms. Upload your insurance certificate before presenting documents to the bank.';
        }
      }

      // If matrix is NOT active, run legacy compliance rules checks
      if (!this.complianceMatrix && this.complianceRules) {
        const reqDocs = this.complianceRules.required_documents || [];
        const bankDocs = this.complianceRules.mandatory_banking_forms || [];
        const docKey = doc.key.toLowerCase().replace(/_/g, '');
        const inReq = reqDocs.some((d: string) => d.toLowerCase().replace(/_/g, '').includes(docKey) || docKey.includes(d.toLowerCase().replace(/_/g, '')));
        const inBank = bankDocs.some((d: string) => d.toLowerCase().replace(/_/g, '').includes(docKey) || docKey.includes(d.toLowerCase().replace(/_/g, '')));
        if (inReq || inBank) {
          extendedDoc.required = true;
        }
        if (this.product?.hs_code) {
          const chapter = this.product.hs_code.substring(0, 2);
          if ((doc.key === 'phytosanitary' || doc.key === 'fumigation_cert') && parseInt(chapter) <= 5) return null;
          if (doc.key === 'veterinary_cert' && parseInt(chapter) >= 6 && parseInt(chapter) <= 14) return null;
        }
      }

      if (doc.type === 'generated') {
        const meta = this.DOCUMENT_TYPES.find((d: any) => d.type === doc.docType);
        if (meta) {
          extendedDoc = { ...extendedDoc, ...meta, ...doc, type: doc.type };
        }
        if (doc.key === 'shipping_bill_data_sheet' || doc.docType === 'ShippingBillDataSheet') {
          const c = (this.firmProfile?.firm_country || this.firmProfile?.country || 'IN').toUpperCase();
          if (c === 'IN') {
            extendedDoc.name = 'Shipping Bill Data Sheet (ICEGATE)';
            extendedDoc.label = 'Shipping Bill Data Sheet (ICEGATE)';
            extendedDoc.desc = 'ICEGATE 2.0 electronic customs filing schedule';
            extendedDoc.statute = 'Section 50, Customs Act, 1962';
          } else if (c === 'US') {
            extendedDoc.name = 'EEI / AES Filing Worksheet (ACE)';
            extendedDoc.label = 'EEI / AES Filing Worksheet (ACE)';
            extendedDoc.desc = 'Automated Commercial Environment (ACE) Electronic Export Information';
            extendedDoc.statute = '15 CFR Part 30 (Census & CBP ACE)';
          } else if (['DE', 'FR', 'IT', 'NL', 'ES', 'BE', 'PL', 'AT', 'SE', 'DK', 'FI', 'IE', 'PT', 'GR', 'RO', 'CZ', 'HU'].includes(c)) {
            extendedDoc.name = 'Export Declaration (EAD-MRN) Sheet';
            extendedDoc.label = 'Export Declaration (EAD-MRN) Sheet';
            extendedDoc.desc = 'EU Automated Export System (AES / ATLAS) Single Administrative Document';
            extendedDoc.statute = 'Article 226, Union Customs Code (Regulation (EU) No 952/2013)';
          } else if (c === 'GB') {
            extendedDoc.name = 'CDS Export Declaration Sheet (HMRC)';
            extendedDoc.label = 'CDS Export Declaration Sheet (HMRC)';
            extendedDoc.desc = 'HMRC Customs Declaration Service electronic export schedule';
            extendedDoc.statute = 'UK Taxation (Cross-border Trade) Act 2018';
          } else if (c === 'AE') {
            extendedDoc.name = 'Mirsal 2 Export Declaration Sheet';
            extendedDoc.label = 'Mirsal 2 Export Declaration Sheet';
            extendedDoc.desc = 'Dubai Trade electronic customs declaration & port clearance schedule';
            extendedDoc.statute = 'UAE Federal Law No. 14 / GCC Common Customs Law';
          } else if (c === 'CN') {
            extendedDoc.name = 'Customs Export Declaration Sheet (Single Window)';
            extendedDoc.label = 'Customs Export Declaration Sheet (Single Window)';
            extendedDoc.desc = 'China Single Window electronic export declaration schedule';
            extendedDoc.statute = "Customs Law of the People's Republic of China";
          } else if (c === 'AU') {
            extendedDoc.name = 'EDN Customs Filing Sheet (ABF ICS)';
            extendedDoc.label = 'EDN Customs Filing Sheet (ABF ICS)';
            extendedDoc.desc = 'Australian Integrated Cargo System (ICS) Export Declaration Network sheet';
            extendedDoc.statute = 'Section 114, Customs Act 1901';
          } else {
            extendedDoc.name = 'Customs Export Declaration Sheet (WCO SAD)';
            extendedDoc.label = 'Customs Export Declaration Sheet (WCO SAD)';
            extendedDoc.desc = 'Single Administrative Document (SAD) for national customs / ASYCUDA';
            extendedDoc.statute = 'WCO Revised Kyoto Convention Standard';
          }
        }
        extendedDoc.statusInfo = this.getDocStatus(doc.docType!, shipmentId);
        extendedDoc.uiStatus = this.buildUiStatus(doc, extendedDoc.statusInfo.doc);
      } else {
        extendedDoc.vaultDoc = this.getVaultDocStatus(doc.key, shipmentId);
        extendedDoc.uiStatus = this.buildUiStatus(doc, extendedDoc.vaultDoc);
      }
      return extendedDoc;
    };

    // Helper to get phase doc definitions strictly from backend ComplianceMatrix + Catalog SSOT (zero duplicated phase arrays)
    const getDocsForPhaseDef = (phaseId: number, _shipmentId?: number): any[] => {
      const cardMap = new Map<string, any>();

      // Step A: Baseline-visible descriptors from Backend SSOT DocumentCatalogService for this phase
      for (const desc of this.catalogService?.getCachedUnifiedCatalog() || []) {
        if (desc.phase !== phaseId || !desc.baseline_visible) continue;
        const slotKey = desc.slot_key || desc.canonical_type;
        const generatorDocType = desc.source_type !== 'upload' ? desc.canonical_type : undefined;
        cardMap.set(slotKey, {
          key: slotKey,
          name: desc.label,
          type: generatorDocType ? 'generated' : 'upload',
          docType: generatorDocType,
          required: !!desc.is_mandatory_default,
          indiaOnly: desc.jurisdiction_filter === 'IN',
          oceanOnly: desc.channel_filter === 'ocean',
          lcOnly: desc.channel_filter === 'lc',
          statute: desc.statute,
          desc: desc.description,
          details: desc.description
        });
      }

      // Step B: Deterministic Compliance Matrix requirements for this phase
      if (this.complianceMatrix && Array.isArray(this.complianceMatrix.checklist)) {
        for (const req of this.complianceMatrix.checklist) {
          if (req.phase !== phaseId) continue;
          const slotKey = req.slot_key;
          const generatorDocType = this.GENERATOR_SLOT_MAP[slotKey] || (req.source_type === 'generated' ? req.doc_type : undefined);
          const isGenerated = !!generatorDocType;
          const cardDef: any = {
            key: slotKey,
            name: req.name,
            type: isGenerated ? 'generated' : 'upload',
            docType: generatorDocType,
            required: req.is_mandatory,
            statute: req.statute,
            consequence: req.risk_if_omitted,
            desc: req.description,
            details: req.description
          };
          const existing = cardMap.get(slotKey);
          cardMap.set(slotKey, existing ? { ...existing, ...cardDef } : cardDef);
        }
      }

      return Array.from(cardMap.values());
    };

    const hasShipments = this.shipments && this.shipments.length > 0;

    // Build flat list (legacy compat) + master docs
    [1, 2, 3, 4, 5, 6, 7].forEach(phaseId => {
      const docsInPhase = getDocsForPhaseDef(phaseId);
      docsInPhase.forEach(doc => {
        const extDoc = buildExtendedDoc(doc, phaseId);
        if (extDoc) {
          allDocs.push(extDoc);
          // If no separate partial shipments exist, all phases 1-7 belong to the master deal
          if (!hasShipments) {
            masterDocsArr.push(extDoc);
          } else {
            // Multi-shipment deal: strictly Phases 1 & 2 belong to Master Deal Documents
            if (phaseId <= 2 && ((doc.docType && this.isMasterDocType(doc.docType)) || doc.type === 'upload')) {
              masterDocsArr.push(extDoc);
            }
          }
        }
      });
    });
    this.unifiedDocs = allDocs;
    this.masterDocs = masterDocsArr;

    // Build per-shipment doc sets (only when there are shipments)
    if (this.shipments && this.shipments.length > 0) {
      this.shipmentDocSets = this.shipments.map((shipment: any) => {
        const shipDocs: any[] = [];
        [1, 2, 3, 4, 5, 6, 7].forEach(phaseId => {
          const docsInPhase = getDocsForPhaseDef(phaseId, shipment.id);
          docsInPhase.forEach(doc => {
            // Skip master-level doc types
            if (doc.docType && this.isMasterDocType(doc.docType)) return;
            // Skip Phase 1 & 2 upload-only docs (LC is master-level)
            if (phaseId <= 2) return;

            const extDoc = buildExtendedDoc(doc, phaseId, shipment.id);
            if (extDoc) {
              shipDocs.push(extDoc);
            }
          });
        });
        return { shipment, docs: shipDocs };
      });
    } else {
      this.shipmentDocSets = [];
    }
  }

  setFilter(filter: 'all' | 'upload' | 'generated' | 'missing') {
    this.currentFilter = filter;
    this.cdr.detectChanges();
  }

  trackByDocDefKey(_index: number, docDef: any): string {
    return `${docDef?.key || docDef?.docType || _index}:${docDef?._shipmentId || 0}`;
  }

  currentPhaseId: number = 1;

  shouldShowPhase2Urc(phaseId: number): boolean {
    return phaseId === 2 &&
      (this.product?.payment_method === 'DP' || this.product?.payment_method === 'DA') &&
      (this.currentFilter === 'all');
  }

  isPhase7DirectHandover(phaseId: number): boolean {
    const depPct = this.product?.payment_deposit_percent ?? 100;
    return phaseId === 7 && this.product?.payment_method === 'TT Advance' && depPct >= 100 && (this.currentFilter === 'all');
  }

  isPhase7SplitTt(phaseId: number): boolean {
    const depPct = this.product?.payment_deposit_percent ?? 100;
    return phaseId === 7 && this.product?.payment_method === 'TT Advance' && depPct < 100 && (this.currentFilter === 'all');
  }

  isSplitTtDeal(): boolean {
    const pm = this.product?.payment_method;
    const depPct = this.product?.payment_deposit_percent ?? 100;
    return (pm === 'TT Advance' || pm === 'Split TT') && depPct < 100;
  }

  getPhaseStatusText(phaseId: number): string {
    if (this.workspaceState) {
      const pg = getCombinedPhasesForShipment(this.workspaceState, this.selectedShipmentTab).find(p => p.phase === phaseId);
      if (pg) return pg.status_text;
    }
    if (this.shouldShowPhase2Urc(phaseId)) {
      if (this.product?.bank_name) return 'Terms & Bank Confirmed';
      if ((this.product?.pipeline_stage || 1) > 2) return 'Completed';
      return 'Collecting Bank Required';
    }
    const current = this.product?.pipeline_stage || this.currentPhaseId;
    if (current === phaseId) return 'In Progress';
    if (current > phaseId) return 'Completed';
    return 'Pending';
  }

  getPhaseName(phaseId: number): string {
    switch (phaseId) {
      case 1: return 'Phase 1: Deal Initiation & Quotation';
      case 2: return 'Phase 2: Contract & Payment Terms';
      case 3: return 'Phase 3: Pre-Shipment Preparation & Inspection';
      case 4: return 'Phase 4: Export Customs & Clearance';
      case 5: return 'Phase 5: Shipment & Transport (Bill of Lading)';
      case 6: return 'Phase 6: Post-Shipment Trade Documents';
      case 7: return 'Phase 7: Payment Collection & Banking Presentation';
      default: return 'Phase ' + phaseId;
    }
  }

  getDocsForPhase(phaseId: number): any[] {
    return this.unifiedDocs.filter(d => d.phaseId === phaseId);
  }

  applyFilter(docs: any[]): any[] {
    if (!docs || !docs.length) return [];
    if (this.currentFilter === 'upload') {
      return docs.filter(d => d.type === 'upload');
    } else if (this.currentFilter === 'generated') {
      return docs.filter(d => d.type === 'generated');
    } else if (this.currentFilter === 'missing') {
      return docs.filter(d => d.required && !((d.type === 'generated' && d.statusInfo?.doc) || (d.type === 'upload' && d.vaultDoc)));
    }
    return docs;
  }

  getMasterDocsForPhase(phaseId: number): any[] {
    const docs = this.masterDocs.filter(d => d.phaseId === phaseId);
    return this.applyFilter(docs);
  }

  getShipmentDocsForPhase(shipmentDocs: any[], phaseId: number): any[] {
    const docs = shipmentDocs.filter(d => d.phaseId === phaseId);
    return this.applyFilter(docs);
  }

  getPhaseGuidance(phaseId: number): string {
    if (this.shouldShowPhase2Urc(phaseId)) {
      return 'Under ICC URC 522, no bank collection documents are required prior to shipment. Confirm sales terms and record the buyer\'s collecting bank below. Collection orders are submitted in Phase 7 after shipment.';
    }
    const pm = this.product?.payment_method;
    switch (phaseId) {
      case 1: return 'Focus on finalizing the Quotation and securing the Proforma Invoice and Sales Contract.';
      case 2: return 'Ensure the Sales Contract is signed and payment instruments (LC / Wire / Collecting Bank) are verified.';
      case 3: return 'Prepare packing lists, shipping instructions, and arrange pre-shipment inspections.';
      case 4: return 'File export customs declarations and obtain approved shipping bills from customs authorities.';
      case 5: return 'Review Bill of Lading drafts and verify original BL transport documents upon vessel loading.';
      case 6: return 'Generate the final Commercial Invoice, Certificate of Origin, and transit certificates.';
      case 7:
        if (pm === 'DP') return 'Remit transport documents to the buyer\'s collecting bank with a Sight Collection Order (ICC URC 522).';
        if (pm === 'DA') return 'Remit transport documents with a Usance Collection Order for release against buyer\'s acceptance of tenor (ICC URC 522).';
        if (pm === 'TT Advance') return '100% advance payment was settled in Phase 2. Commercial documents are dispatched directly to the buyer via international courier.';
        return 'Present shipping and compliance documents to the negotiating bank within the LC presentation period (ICC UCP 600).';
      default: return 'Complete the required documents for this phase.';
    }
  }

  openCollectingBankModal() {
    if (!this.product) return;
    this.collectingBankForm = {
      bank_name: this.product.bank_name || '',
      bank_swift: this.product.bank_swift || '',
      collecting_bank_branch: this.product.collecting_bank_branch || '',
      collecting_bank_address: this.product.collecting_bank_address || '',
      payment_tenor: this.product.payment_tenor || (this.product.payment_method === 'DA' ? '60 Days from B/L' : 'At Sight')
    };
    this.isCollectingBankModalOpen = true;
    this.cdr.detectChanges();
  }

  closeCollectingBankModal() {
    this.isCollectingBankModalOpen = false;
    this.cdr.detectChanges();
  }

  getGenFieldNormalizeMode(key: string): NormalizeInputMode {
    return getTradeFieldNormalizeMode(key);
  }

  saveCollectingBank() {
    if (!this.product || this.isSavingCollectingBank) return;
    this.collectingBankForm = {
      ...this.collectingBankForm,
      bank_name: normalizeEntityTitle(this.collectingBankForm.bank_name),
      bank_swift: normalizeCompactCode(this.collectingBankForm.bank_swift),
      collecting_bank_branch: normalizeSmartTitle(this.collectingBankForm.collecting_bank_branch),
      collecting_bank_address: normalizeSentence(this.collectingBankForm.collecting_bank_address),
      payment_tenor: cleanSingleLine(this.collectingBankForm.payment_tenor)
    };
    this.isSavingCollectingBank = true;
    const payload = {
      ...this.product,
      ...this.collectingBankForm
    };
    this.api.updateLeadProduct(this.product.id, payload).subscribe({
      next: () => {
        this.zone.run(() => {
          if (this.product) {
            this.product.bank_name = this.collectingBankForm.bank_name;
            this.product.bank_swift = this.collectingBankForm.bank_swift;
            this.product.collecting_bank_branch = this.collectingBankForm.collecting_bank_branch;
            this.product.collecting_bank_address = this.collectingBankForm.collecting_bank_address;
            this.product.payment_tenor = this.collectingBankForm.payment_tenor;
          }
          this.isSavingCollectingBank = false;
          this.isCollectingBankModalOpen = false;
          this.toast.success('Collecting bank & payment terms updated.');
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error('Failed to update collecting bank', err);
        this.isSavingCollectingBank = false;
        this.toast.error('Failed to save collecting bank details.');
        this.cdr.detectChanges();
      }
    });
  }

  scrollToPhase(phaseId: number) {
    const el = document.getElementById(`phase-swimlane-${phaseId}`);
    if (el) {
      el.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  }

  goToDealStage(stage: number) {
    this.router.navigate(
      buildDealRoute(this.leadPublicId || this.leadId, this.dealPublicId || this.dealId, this.router.url),
      { queryParams: { stage } }
    );
  }

  allPhaseDocsApproved(phaseId: number): boolean {
    const docsInPhase = this.unifiedDocs.filter(d => d.phaseId === phaseId);
    return docsInPhase.every(d => {
      if (d.type === 'generated') return !!d.statusInfo?.doc;
      if (d.type === 'upload') return !!d.vaultDoc?.is_verified;
      return true;
    });
  }

  setPhase(phaseId: number) {
    this.selectedPhase = phaseId;
    this.cdr.detectChanges();
  }

  getFilteredDocsForPhase(): any[] {
    let phaseDocs = this.unifiedDocs;

    if (this.currentFilter === 'upload') {
      phaseDocs = phaseDocs.filter(d => d.type === 'upload');
    } else if (this.currentFilter === 'generated') {
      phaseDocs = phaseDocs.filter(d => d.type === 'generated');
    } else if (this.currentFilter === 'missing') {
      phaseDocs = phaseDocs.filter(d => d.required && !((d.type === 'generated' && d.statusInfo?.doc) || (d.type === 'upload' && d.vaultDoc)));
    }

    return phaseDocs;
  }

  getPhaseIds(): number[] {
    return [1, 2, 3, 4, 5, 6, 7];
  }

  getMasterPhaseIds(): number[] {
    return this.shipmentDocSets && this.shipmentDocSets.length > 0 ? [1, 2] : [1, 2, 3, 4, 5, 6, 7];
  }

  getShipmentPhaseIds(): number[] {
    return [3, 4, 5, 6, 7];
  }

  calculatePhaseStatus(phaseId: number): 'green' | 'amber' | 'red' {
    if (this.workspaceState) {
      const pg = getCombinedPhasesForShipment(this.workspaceState, this.selectedShipmentTab).find(p => p.phase === phaseId);
      if (pg) {
        return pg.status_color === 'grey' ? 'red' : pg.status_color;
      }
    }
    if (this.shouldShowPhase2Urc(phaseId)) {
      if (this.product?.bank_name) return 'green';
      if ((this.product?.pipeline_stage || 1) > 2) return 'green';
      return 'amber';
    }
    if (this.isPhase7DirectHandover(phaseId)) {
      return 'green';
    }
    const docsInPhase = this.unifiedDocs.filter(d => d.phaseId === phaseId);
    if (docsInPhase.length === 0) return 'red';

    const requiredDocs = docsInPhase.filter(d => d.required);
    if (requiredDocs.length === 0) {
      return 'green';
    }

    let completedRequiredCount = 0;
    for (const doc of requiredDocs) {
      if (doc.type === 'generated' && doc.statusInfo?.doc) {
        completedRequiredCount++;
      } else if (doc.type === 'upload' && doc.vaultDoc) {
        completedRequiredCount++;
      }
    }

    if (completedRequiredCount === requiredDocs.length) {
      return 'green';
    } else if (completedRequiredCount > 0) {
      return 'amber';
    } else {
      const hasAnyDoc = docsInPhase.some(doc => (doc.type === 'generated' && doc.statusInfo?.doc) || (doc.type === 'upload' && doc.vaultDoc));
      return hasAnyDoc ? 'amber' : 'red';
    }
  }

  getDocStatus(type: string, shipmentId?: number): any {
    let docs = this.generatedDocs.filter(d => d.doc_type === type);
    // Scope to a specific shipment, or to master-level docs only
    if (shipmentId) {
      docs = docs.filter(d => d.shipment_id === shipmentId);
    } else if (this.isMasterDocType(type)) {
      docs = docs.filter(d => !d.shipment_id);
    } else {
      // For shipment-level doc types called without a shipmentId, return all (legacy compat)
      // This path is only used when there are no shipments at all (single-shipment deal)
      if (this.shipments?.length > 0) {
        docs = docs.filter(d => !d.shipment_id);
      }
    }
    if (!docs.length) return { status: 'Not Started', class: 'badge-inactive', doc: null };
    const latest = docs.reduce((prev, current) => (prev.version > current.version) ? prev : current);

    const status = (latest.status || '').toLowerCase();
    if (status === 'final' || status === 'finalized') return { status: 'Final', class: 'badge-success', doc: latest };
    return { status: 'Draft', class: 'badge-draft', doc: latest };
  }

  buildUiStatus(docDef: any, docRecord: any): any {
    if (!docRecord) {
      if (docDef.required) return { text: 'Required · Missing', class: 'badge-red-dashed', state: 1 };
      return { text: 'Optional', class: 'badge-grey-light', state: 1 };
    }

    if (docDef.type === 'generated') {
      const status = (docRecord.status || '').toLowerCase();
      if (status === 'draft') return { text: 'Generated — Draft', class: 'badge-amber', state: 2 };
      if (status === 'final' || status === 'finalized') {
        if (docRecord.sent_at) return { text: 'Sent', class: 'badge-blue', state: 3 };
        return { text: 'Generated — Final', class: 'badge-teal', state: 3 };
      }
    } else if (docDef.type === 'upload') {
      if (!docRecord.is_verified) return { text: 'Uploaded', class: 'badge-amber', state: 2 };
      return { text: 'Verified', class: 'badge-green', state: 3 };
    }

    return { text: 'Unknown', class: 'badge-grey-light', state: 1 };
  }

  loadReadinessScores() {
    // 1. Fetch Master (Order-scoped) batch readiness in a single roundtrip
    this.dealHealthService.getBatchReadiness(this.dealId).pipe(takeUntil(this.destroy$)).subscribe({
      next: (reports) => {
        for (const [docType, report] of Object.entries(reports)) {
          this.readinessScores[`MASTER:${docType}`] = report;
          if (!this.selectedShipmentTab || this.isMasterDocType(docType)) {
            this.readinessScores[docType] = report;
          }
        }
        this.cdr.detectChanges();
      },
      error: (err) => console.warn('Could not load master readiness scores', err)
    });

    // 2. Fetch Consignment batch readiness for all shipments
    if (this.shipments && this.shipments.length > 0) {
      for (const shipment of this.shipments) {
        this.dealHealthService.getBatchReadiness(this.dealId, shipment.id).pipe(takeUntil(this.destroy$)).subscribe({
          next: (reports) => {
            for (const [docType, report] of Object.entries(reports)) {
              this.readinessScores[`${shipment.id}:${docType}`] = report;
              if (this.selectedShipmentTab === shipment.id && !this.isMasterDocType(docType)) {
                this.readinessScores[docType] = report;
              }
            }
            this.cdr.detectChanges();
          },
          error: (err) => console.warn(`Could not load readiness for shipment ${shipment.id}`, err)
        });
      }
    }
  }

  onSelectShipmentTab(shipmentId: number) {
    this.selectedShipmentTab = shipmentId;
    this.workspaceStateSvc.setSelectedShipmentId(this.dealId, shipmentId);
    for (const key of Object.keys(this.readinessScores)) {
      if (key.startsWith(`${shipmentId}:`)) {
        const docType = key.split(':')[1];
        if (!this.isMasterDocType(docType)) {
          this.readinessScores[docType] = this.readinessScores[key];
        }
      }
    }
    this.cdr.detectChanges();
  }

  loadAllDeals() {
    this.api.getLeads().pipe(takeUntil(this.destroy$)).subscribe({
      next: (leads) => {
        const deals: any[] = [];
        leads.forEach(lead => {
          if (lead.products) {
            lead.products.forEach((p: any) => {
              if (p.id !== this.dealId) {
                deals.push({ ...p, lead_contact: lead.contact_name });
              }
            });
          }
        });
        this.allDeals = deals;
      },
      error: (err) => console.warn('Could not load all deals', err)
    });
  }

  getReadinessReport(docType: string, shipmentId?: number | null): any {
    if (this.isMasterDocType(docType)) {
      return this.readinessScores[`MASTER:${docType}`] || this.readinessScores[docType];
    }
    const targetShipId = shipmentId ?? this.selectedShipmentTab;
    if (targetShipId && this.readinessScores[`${targetShipId}:${docType}`]) {
      return this.readinessScores[`${targetShipId}:${docType}`];
    }
    return this.readinessScores[docType];
  }

  hasReadinessScore(docType: string, shipmentId?: number | null): boolean {
    return !!this.getReadinessReport(docType, shipmentId);
  }

  getScore(docType: string, shipmentId?: number | null): number {
    return this.getReadinessReport(docType, shipmentId)?.readiness_score ?? 0;
  }

  getScoreColor(docType: string, shipmentId?: number | null): string {
    const score = this.getScore(docType, shipmentId);
    if (score < 50) return '#ef4444'; // red
    if (score < 80) return '#f59e0b'; // amber
    return '#10b981'; // green
  }

  openCopyModal(docType: string) {
    this.copySourceDocType = docType;
    this.copyTargetDealId = null;
    this.isCopyModalOpen = true;
  }

  closeCopyModal() {
    this.isCopyModalOpen = false;
  }

  openComplianceModal() {
    this.cachedAvailableDocs = this.buildDocsForCompliance();
    this.isComplianceModalOpen = true;
    this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { gatekeeper: 'true' },
      queryParamsHandling: 'merge',
      replaceUrl: true
    });
  }

  closeComplianceModal() {
    this.isComplianceModalOpen = false;
    this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { gatekeeper: null },
      queryParamsHandling: 'merge',
      replaceUrl: true
    });
    this.loadData(); // Reload to update any generated docs
  }

  private buildDocsForCompliance(): any[] {
    const docs: any[] = [];

    // Helper to resolve canonical phase & display label from Backend SSOT catalog / workspace projection first
    const resolveDocMeta = (keyOrType: string): { phase: number | string; name?: string } => {
      if (this.workspaceState) {
        const allGroups = [
          ...(this.workspaceState.master_phases || []),
          ...((this.workspaceState.shipment_vaults || []).flatMap(v => v.phases || []))
        ];
        for (const pg of allGroups) {
          const card = pg.docs?.find(c => c.key === keyOrType || c.doc_type === keyOrType);
          if (card) return { phase: card.phase, name: card.name };
        }
      }
      const catalogDesc = this.catalogService?.getDescriptor(keyOrType);
      if (catalogDesc) {
        return { phase: catalogDesc.phase, name: catalogDesc.label };
      }
      return { phase: 'N/A' };
    };

    // Add all manually uploaded documents
    if (this.product && this.product.documents) {
      for (const doc of this.product.documents) {
        const docSlot = doc.doc_slot;
        const resolved = resolveDocMeta(docSlot || '');
        const prettyName = resolved.name || 'Uploaded Document';

        docs.push({
          id: doc.id,
          type: 'upload',
          name: prettyName,
          original_filename: doc.file_name || 'Uploaded Document',
          file_path: doc.file_path,
          stage: resolved.phase !== 'N/A' ? resolved.phase : (doc.stage || 'N/A'),
          doc_slot: docSlot
        });
      }
    }

    // Add all generated documents (excluding the compliance report itself), modal will filter them
    if (this.generatedDocs) {
      for (const doc of this.generatedDocs) {
        if (doc.doc_type !== 'LcComplianceReport') {
          const meta = this.DOCUMENT_TYPES.find(d => d.type === doc.doc_type);
          const resolved = resolveDocMeta(doc.doc_type);
          docs.push({
            id: doc.id,
            type: 'generated',
            name: resolved.name || (meta ? meta.label : 'Generated Document'),
            original_filename: doc.doc_number || doc.doc_type || 'Generated Document',
            file_path: doc.file_path,
            stage: resolved.phase,
            status: doc.status,
            version: doc.version,
            doc_type: doc.doc_type,
            doc_data: doc.doc_data,
            snapshot_data: doc.snapshot_data
          });
        }
      }
    }

    return docs;
  }

  confirmCopyShipment() {
    if (!this.copyTargetDealId) return;
    this.api.copyShipmentDetails(this.dealId, this.copyTargetDealId).subscribe({
      next: () => {
        this.toast.success('Shipment details copied successfully!');
        this.closeCopyModal();
      },
      error: (err) => {
        this.toast.error('Failed to copy shipment details');
        console.error(err);
      }
    });
  }

  getVaultDocStatus(slotKey: string, shipmentId?: number): any {
    const isMatchingSlot = (d: any): boolean => {
      if (d.doc_slot === slotKey || d.document_type === slotKey) return true;
      if (slotKey === 'health_cert' && (d.doc_slot === 'veterinary_health_cert' || d.document_type === 'veterinary_health_cert')) return true;
      if (slotKey === 'veterinary_health_cert' && (d.doc_slot === 'health_cert' || d.document_type === 'health_cert')) return true;
      if (slotKey === 'halal_cert' && (d.doc_slot === 'halal_certificate' || d.document_type === 'halal_certificate')) return true;
      if (slotKey === 'halal_certificate' && (d.doc_slot === 'halal_cert' || d.document_type === 'halal_cert')) return true;
      if (slotKey === 'coa' && (d.doc_slot === 'certificate_of_analysis' || d.document_type === 'certificate_of_analysis')) return true;
      if (slotKey === 'certificate_of_analysis' && (d.doc_slot === 'coa' || d.document_type === 'coa')) return true;
      if (slotKey === 'msds' && (d.doc_slot === 'msds_sds' || d.document_type === 'msds_sds')) return true;
      if (slotKey === 'msds_sds' && (d.doc_slot === 'msds' || d.document_type === 'msds')) return true;
      if (slotKey === 'gst_export_invoice' && (d.doc_slot === 'gst_tax_invoice' || d.document_type === 'gst_tax_invoice')) return true;
      if (slotKey === 'gst_tax_invoice' && (d.doc_slot === 'gst_export_invoice' || d.document_type === 'gst_export_invoice')) return true;
      if ((slotKey === 'coo' || slotKey === 'certificate_of_origin') && (d.doc_slot === 'coo' || d.doc_slot === 'certificate_of_origin' || d.document_type === 'coo' || d.document_type === 'certificate_of_origin')) return true;
      if ((slotKey === 'bl' || slotKey === 'bill_of_lading') && (d.doc_slot === 'bl' || d.doc_slot === 'bill_of_lading' || d.document_type === 'bl' || d.document_type === 'bill_of_lading')) return true;
      return false;
    };

    let docs = this.product?.documents?.filter(isMatchingSlot);
    if (!docs || !docs.length) return null;

    if (shipmentId) {
      docs = docs.filter(d => d.shipment_id === shipmentId);
    } else {
      docs = docs.filter(d => !d.shipment_id);
    }
    if (!docs.length) return null;

    const latest = [...docs].sort((a: any, b: any) => new Date(b.created_at).getTime() - new Date(a.created_at).getTime())[0];
    return latest;
  }

  get vaultDocsList(): any[] {
    return this.product?.documents || [];
  }



  uploadVaultDocument(event: any, slotKey: string, phaseId: number, shipmentId?: number, scope: string = phaseId <= 2 ? 'ORDER' : 'SHIPMENT') {
    const file = event.target.files[0];
    if (!file) return;

    this.workspaceStateSvc.uploadSlotDocument(this.dealId, slotKey, phaseId, file, scope, shipmentId).subscribe({
      next: () => {
        this.toast.success('Document uploaded successfully');
        this.loadData();
      },
      error: (err) => {
        this.toast.error(err?.error?.error || 'Failed to upload document');
        console.error(err);
      }
    });
  }

  assignLegacyDoc(docDef: any) {
    const targetShipmentId = docDef._shipmentId || this.selectedShipmentTab;
    if (!targetShipmentId) return;

    const legacyDoc = docDef.legacyGeneratedDoc || docDef.legacyVaultDoc;
    if (!legacyDoc?.id) return;

    const sourceType: 'upload' | 'generated' = docDef.legacyGeneratedDoc ? 'generated' : 'upload';
    this.workspaceStateSvc.assignDocumentShipment(this.dealId, legacyDoc.id, targetShipmentId, sourceType).subscribe({
      next: () => {
        this.toast.success(`Assigned "${docDef.label || docDef.name}" to active shipment.`);
        this.loadData();
      },
      error: (err) => {
        this.toast.error(err?.error?.error || 'Could not assign document to shipment.');
      }
    });
  }

  showExistingAiReport(docDef: any) {
    if (docDef.vaultDoc && docDef.vaultDoc.extracted_data) {
      const data = docDef.vaultDoc.extracted_data;
      if (data.comparison && data.comparison.length > 0) {
        this.lcComparisonData = data;
        this.extractedDocId = docDef.vaultDoc.id;
      }
    }
  }

  private submitProductDocApproval(docId: number, action: string, label: string, reason: string) {
    const idemKey = `product_doc:${docId}:${action}:${Date.now()}`;
    this.govService.submitApproval({
      entity_type: 'product_doc',
      entity_id: docId,
      action,
      lead_id: this.leadId || undefined,
      product_id: this.dealId || undefined,
      summary: `${label} (#${docId})`,
      reason
    }, idemKey).subscribe({
      next: () => {
        this.toast.success('Submitted to Approval Inbox for independent verification.');
        this.loadData();
      },
      error: (subErr: any) => {
        this.toast.error(subErr.error?.error || 'Could not submit approval request.');
      }
    });
  }

  verifyUploadedDoc(docId: number, docType: string, docName: string = '', isManual: boolean = false) {
    this.extractedDocId = docId;
    this.aiOverlayDocName = docName || this.DOCUMENT_TYPES.find(d => d.type === docType)?.label || 'Document';
    this.aiBackendComplete = false;
    this.pendingExtractedDataTemp = null;

    if (!isManual && ['bill_of_lading', 'bl_draft', 'lc', 'tt_receipt'].includes(docType)) {
      this.isExtracting[docId] = true;
      this.showAiOverlay = true;

      this.api.verifyDocumentAI(docId).subscribe({
        next: (res: any) => {
          this.isExtracting[docId] = false;
          if (res.is_verified) {
            this.toast.success('AI Verification & Extraction complete');
          } else {
            this.toast.warning(res.notes || 'Document uploaded, but AI could not verify compliance.');
          }
          if (res.extracted_data) {
            this.pendingExtractedDataTemp = res.extracted_data;
          }
          this.aiBackendComplete = true; // Signal overlay it can finish
          this.cdr.detectChanges(); // Force update so the @Input gets passed to the child
        },
        error: (err) => {
          this.isExtracting[docId] = false;
          this.showAiOverlay = false;
          if (err.status === 409 && err.error?.code === 'APPROVAL_REQUIRED') {
            this.submitProductDocApproval(docId, 'verify', `Verify ${this.aiOverlayDocName}`, 'Submitted for independent Four-Eyes verification');
            this.cdr.detectChanges();
            return;
          }
          const errMsg = err.error?.error || 'AI Verification failed';
          this.toast.error(errMsg);
          console.error(err);
          this.cdr.detectChanges();
        }
      });
    } else {
      this.isExtracting[docId] = true;
      this.api.verifyDocument(docId).subscribe({
        next: (res: any) => {
          this.isExtracting[docId] = false;
          this.toast.success('Document verified successfully');
          this.loadData();
        },
        error: (err) => {
          this.isExtracting[docId] = false;
          if (err.status === 409 && err.error?.code === 'APPROVAL_REQUIRED') {
            this.submitProductDocApproval(docId, 'verify', `Verify ${this.aiOverlayDocName}`, 'Submitted for independent Four-Eyes verification');
            return;
          }
          const errMsg = err.error?.error || 'Verification failed';
          this.toast.error(errMsg);
          console.error(err);
        }
      });
    }
  }

  onAiOverlayComplete() {
    this.showAiOverlay = false;
    if (this.pendingExtractedDataTemp) {
      const data = this.pendingExtractedDataTemp;
      // If it has a 'comparison' array, it's an LC extraction result
      if (data.comparison && Array.isArray(data.comparison)) {
        this.lcComparisonData = data;
        this.pendingExtractedData = null;
      } else {
        this.pendingExtractedData = data;
        this.lcComparisonData = null;
      }
    }
    this.cdr.detectChanges(); // Ensure the modal shows up
    this.loadData();
  }

  lcComparisonData: any = null;

  closeLcComparison() {
    this.lcComparisonData = null;
    this.extractedDocId = null;
  }

  get lcMismatchCount(): number {
    if (!this.lcComparisonData?.comparison) return 0;
    return (this.lcComparisonData.comparison as any[]).filter(r => !r.match).length;
  }


  applyExtractedData() {
    if (!this.pendingExtractedData || !this.product?.id) return;

    this.isApplyingExtraction = true;

    // Merge extracted fields into the existing product data to satisfy backend validation
    const updatePayload: any = {
      ...this.product,
      ...this.pendingExtractedData
    };

    // Parse weight if needed (convert string to float for backend)
    if (updatePayload.gross_weight) {
      updatePayload.gross_weight = parseFloat(String(updatePayload.gross_weight).replace(/,/g, ''));
      if (isNaN(updatePayload.gross_weight)) delete updatePayload.gross_weight;
    }

    this.api.updateLeadProduct(this.product.id, updatePayload).subscribe({
      next: () => {
        this.toast.success('Extracted data applied to Deal Workspace successfully');
        this.pendingExtractedData = null;
        this.extractedDocId = null;
        this.isApplyingExtraction = false;
        this.cdr.detectChanges();
        this.loadData();
      },
      error: (err) => {
        this.toast.error('Failed to apply extracted data');
        console.error(err);
        this.isApplyingExtraction = false;
        this.cdr.detectChanges();
      }
    });
  }

  cancelExtraction() {
    this.pendingExtractedData = null;
    this.extractedDocId = null;
  }

  overrideUploadedDoc(docId: number) {
    const justification = "Manual override by Firm Owner";

    this.toast.success('Applying Manual Override...');
    this.api.overrideDocumentAI(docId, justification).subscribe({
      next: () => {
        this.toast.success('Document manually overridden successfully');
        this.loadData();
      },
      error: (err: any) => {
        if (err.status === 409 && err.error?.code === 'APPROVAL_REQUIRED') {
          this.submitProductDocApproval(docId, 'override', 'Override uploaded document', justification);
          return;
        }
        this.toast.error(err.error?.error || 'Override failed');
      }
    });
  }

  docVersionLoading: boolean = false;
  isExtracting: { [key: number]: boolean } = {};
  showAiOverlay: boolean = false;
  aiOverlayDocName: string = '';
  aiBackendComplete: boolean = false;
  pendingExtractedData: any = null;
  pendingExtractedDataTemp: any = null;
  extractedDocId: number | null = null;
  isApplyingExtraction: boolean = false;
  // LC comparison is stored separately
  // lcComparisonData is declared in onAiOverlayComplete section above

  isVersionHistoryOpen: boolean = false;
  isVersionHistoryLoading: boolean = false;
  versionHistoryError: string | null = null;
  documentVersions: any[] = [];
  viewingVersionDocId: number | null = null;
  regeneratingDocData: any = null;

  initiateRegenerate(doc: any, shipmentId?: number) {
    try {
      this.regeneratingDocData = JSON.parse(doc.doc_data);
    } catch (e) {
      this.regeneratingDocData = null;
    }

    const isMaster = this.isMasterDocType(doc?.doc_type);
    let resolvedShipmentId: number | null = null;
    if (!isMaster) {
      resolvedShipmentId = doc?.shipment_id || shipmentId || this.regeneratingDocData?.shipment_id || (this.selectedShipmentTab && this.shipments?.find(s => s.id === this.selectedShipmentTab)?.id) || (this.shipments?.length ? this.shipments[0].id : null);
    }

    if (resolvedShipmentId) {
      this.selectedShipmentIdForGeneration = Number(resolvedShipmentId);
    } else {
      this.selectedShipmentIdForGeneration = null;
    }

    if (doc.status === 'draft' || !doc.status) {
      // Overwrite draft without confirmation
      if (resolvedShipmentId) {
        this.initiateGenerationForShipment(doc.doc_type, Number(resolvedShipmentId));
      } else {
        this.initiateGeneration(doc.doc_type);
      }
    } else {
      // Show confirmation for finalized
      this.confirmRegenerateDocId = doc.id;
      this.confirmRegenerateShipmentId = resolvedShipmentId ? Number(resolvedShipmentId) : null;
      this.cdr.detectChanges();
    }
  }

  confirmRegenerateShipmentId: number | null = null;

  cancelRegenerate() {
    this.confirmRegenerateDocId = null;
    this.confirmRegenerateShipmentId = null;
    this.regeneratingDocData = null;
    this.cdr.detectChanges();
  }

  confirmRegenerate(docType: string, shipmentId?: number) {
    this.confirmRegenerateDocId = null;
    const isMaster = this.isMasterDocType(docType);
    let shipId: number | null = null;
    if (!isMaster) {
      shipId = this.confirmRegenerateShipmentId || shipmentId || this.regeneratingDocData?.shipment_id || (this.selectedShipmentTab && this.shipments?.find(s => s.id === this.selectedShipmentTab)?.id) || (this.shipments?.length ? this.shipments[0].id : null);
    }
    this.confirmRegenerateShipmentId = null;
    if (shipId) {
      this.initiateGenerationForShipment(docType, Number(shipId));
    } else {
      this.selectedShipmentIdForGeneration = null;
      this.initiateGeneration(docType);
    }
  }

  openVersionHistory(docId: number, docType: string) {
    this.isVersionHistoryOpen = true;
    this.isVersionHistoryLoading = true;
    this.versionHistoryError = null;
    this.documentVersions = [];
    this.viewingVersionDocId = null;
    this.api.getGeneratedDocumentVersions(docId).subscribe({
      next: (versions) => {
        this.documentVersions = versions || [];
        this.isVersionHistoryLoading = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        this.isVersionHistoryLoading = false;
        this.versionHistoryError = 'Failed to load version history. Please try again.';
        this.toast.error('Failed to load version history');
        this.cdr.detectChanges();
      }
    });
  }

  closeVersionHistory() {
    this.isVersionHistoryOpen = false;
    this.isVersionHistoryLoading = false;
    this.versionHistoryError = null;
    this.viewingVersionDocId = null;
  }

  viewVersion(versionDoc: any) {
    this.viewingVersionDocId = versionDoc.id;
    this.api.getGeneratedDoc(versionDoc.id).subscribe({
      next: (doc) => {
        this.viewGeneratedDoc(doc);
      },
      error: () => this.toast.error('Failed to load document version')
    });
  }

  getDocSvg(docDef: any): SafeHtml {
    const defaultSvg = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"></path><polyline points="14 2 14 8 20 8"></polyline><line x1="16" y1="13" x2="8" y2="13"></line><line x1="16" y1="17" x2="8" y2="17"></line><polyline points="10 9 9 9 8 9"></polyline></svg>`;
    const stampSvg = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"></circle><path d="M12 8v4"></path><path d="M12 16h.01"></path><path d="M7 12h10"></path></svg>`;
    const bankSvg = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="12 2 2 7 22 7 12 2"></polygon><rect x="2" y="20" width="20" height="2"></rect><rect x="4" y="9" width="2" height="9"></rect><rect x="10" y="9" width="2" height="9"></rect><rect x="16" y="9" width="2" height="9"></rect></svg>`;
    const shippingSvg = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 17H2a3 3 0 0 0 3-3V9a7 7 0 0 1 14 0v5a3 3 0 0 0 3 3zm-8.27 4a2 2 0 0 1-3.46 0"></path></svg>`;
    const healthSvg = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 12h-4l-3 9L9 3l-3 9H2"></path></svg>`;

    let svg = defaultSvg;
    if (docDef.docType === 'CertificateOfOrigin' || docDef.key === 'phytosanitary' || docDef.key === 'fumigation_cert' || docDef.key === 'mill_test_cert' || docDef.key === 'halal_cert') svg = stampSvg;
    else if (docDef.docType === 'BillOfExchange' || docDef.docType === 'BankCoverLetter' || docDef.key === 'lc' || docDef.key === 'tt_receipt' || docDef.key === 'tt_balance_receipt') svg = bankSvg;
    else if (docDef.key === 'bill_of_lading' || docDef.key === 'bl_draft' || docDef.key === 'vessel_certificate' || docDef.key === 'shipping_instructions' || docDef.key === 'shipping_bill' || docDef.key === 'shipping_bill_data_sheet' || docDef.key === 'aes_direct_itn' || docDef.key === 'saber_coc' || docDef.key === 'uae_import_permit' || docDef.key === 'daff_biosecurity_permit') svg = shippingSvg;
    else if (docDef.key === 'health_cert' || docDef.key === 'veterinary_health_cert' || docDef.key === 'inspection_cert' || docDef.key === 'coa' || docDef.key === 'un383_test_summary' || docDef.key === 'dangerous_goods_dec' || docDef.key === 'iata_dangerous_goods_dec' || docDef.key === 'msds_sds' || docDef.key === 'msds' || docDef.docType === 'NonAsbestosDeclaration' || docDef.key === 'non_asbestos_declaration') svg = healthSvg;

    return this.sanitizer.bypassSecurityTrustHtml(svg);
  }

  getFixLink(location: string): any[] {
    if (location.includes('Firm Profile')) {
      return ['/firm/profile'];
    }
    if (location.includes('Deal')) {
      return buildDealRoute(this.leadPublicId || this.leadId, this.dealPublicId || this.dealId, this.router.url);
    }
    if (location.includes('Lead')) {
      return buildLeadRoute(this.leadPublicId || this.leadId, this.router.url);
    }
    return [];
  }

  getFixLocationName(location: string): string {
    if (location.includes('Firm Profile')) return 'Firm Profile';
    if (location.includes('Deal')) return 'Deal Details';
    if (location.includes('Lead')) return 'Lead Details';
    return location;
  }

  selectDoc(docType: string) {
    const statusInfo = this.getDocStatus(docType);
    if (statusInfo.doc) {
      this.viewGeneratedDoc(statusInfo.doc);
    } else {
      this.viewingGenDoc = null;
      this.parsedDocData = null;
      this.initiateGeneration(docType);
    }
  }

  isPostShipmentDoc(docType: string): boolean {
    return !this.isMasterDocType(docType);
  }

  initiateGenerationForShipment(docType: string, shipmentId: number) {
    this.selectedShipmentIdForGeneration = shipmentId;
    this.openReadinessModal(docType, shipmentId);
  }

  initiateGeneration(docType: string) {
    if (this.isPostShipmentDoc(docType) && this.shipments && this.shipments.length > 1) {
      if (this.selectedShipmentTab && this.shipments.find(s => s.id === this.selectedShipmentTab)) {
        this.selectedShipmentIdForGeneration = this.selectedShipmentTab;
        this.openReadinessModal(docType, this.selectedShipmentTab);
        return;
      }
      this.shipmentSelectorDocType = docType;
      this.isShipmentSelectorModalOpen = true;
    } else {
      if (this.isPostShipmentDoc(docType) && this.shipments && this.shipments.length === 1) {
        this.selectedShipmentIdForGeneration = this.shipments[0].id;
      } else if (this.isPostShipmentDoc(docType) && this.selectedShipmentTab) {
        this.selectedShipmentIdForGeneration = this.selectedShipmentTab;
      } else if (this.isPostShipmentDoc(docType) && this.shipments && this.shipments.length > 0) {
        this.selectedShipmentIdForGeneration = this.shipments[0].id;
      } else {
        this.selectedShipmentIdForGeneration = null;
      }
      this.openReadinessModal(docType, this.selectedShipmentIdForGeneration || undefined);
    }
  }

  onShipmentSelected(shipmentId: number) {
    this.selectedShipmentIdForGeneration = shipmentId;
    this.isShipmentSelectorModalOpen = false;
    this.openReadinessModal(this.shipmentSelectorDocType, shipmentId);
  }

  cancelShipmentSelection() {
    this.isShipmentSelectorModalOpen = false;
    this.shipmentSelectorDocType = '';
    this.selectedShipmentIdForGeneration = null;
  }

  getDocLabel(docType: string): string {
    const pm = this.product?.payment_method;
    if (docType === 'CertificateOfConformity' || docType === 'certificate_of_conformity' || docType === 'CoC' || docType === 'SDoC') {
      const dest = (this.product?.destination_country || this.lead?.buyer_country || '').toUpperCase();
      if (dest === 'SA') return "Manufacturer's Certificate of Conformity (SASO / SABER SDoC)";
      if (dest === 'NG') return "Manufacturer's Certificate of Conformity (SONCAP SDoC)";
      if (dest === 'KE') return "Manufacturer's Certificate of Conformity (KEBS PVoC SDoC)";
      if (dest === 'EG') return "Manufacturer's Certificate of Conformity (GOEIC SDoC)";
      if (dest === 'CN') return "Manufacturer's Certificate of Conformity (CCC SDoC)";
      if (dest === 'IN') return "Manufacturer's Certificate of Conformity (BIS SDoC)";
      return "Manufacturer's Certificate of Conformity (ISO/IEC 17050-1 SDoC)";
    }
    if (docType === 'NonAsbestosDeclaration' || docType === 'non_asbestos_declaration') {
      const dest = (this.product?.destination_country || this.lead?.buyer_country || '').toUpperCase();
      if (dest === 'AU') return 'Non-Asbestos Declaration (ABF Reg 4C)';
      if (dest === 'NZ') return 'Non-Asbestos Declaration (NZ Customs / EPA)';
      return 'Non-Asbestos & Toxic Substance Declaration';
    }
    if (docType === 'BankCoverLetter') {
      if (pm === 'DP' || pm === 'DA') return 'Bank Collection Order (URC 522)';
      return 'Bank Presentation Cover Letter';
    }
    if (docType === 'BillOfExchange') {
      if (pm === 'DP') return 'Sight Bill of Exchange';
      if (pm === 'DA') return 'Usance Bill of Exchange';
      return 'Bill of Exchange';
    }
    if (docType === 'ShippingBillDataSheet') {
      const c = (this.firmProfile?.firm_country || this.firmProfile?.country || 'IN').toUpperCase();
      if (c === 'IN') return 'Shipping Bill Data Sheet (ICEGATE)';
      if (c === 'US') return 'EEI / AES Filing Worksheet (ACE)';
      if (c === 'GB') return 'CDS Export Declaration Sheet (HMRC)';
      if (c === 'AE') return 'Mirsal 2 Export Declaration Sheet';
      if (c === 'CN') return 'Customs Export Declaration Sheet (Single Window)';
      if (c === 'AU') return 'EDN Customs Filing Sheet (ABF ICS)';
      if (['DE', 'FR', 'IT', 'NL', 'ES', 'BE', 'PL', 'AT', 'SE', 'DK', 'FI', 'IE', 'PT', 'GR', 'RO', 'CZ', 'HU'].includes(c)) return 'Export Declaration (EAD-MRN) Sheet';
      return 'Customs Export Declaration Sheet (WCO SAD)';
    }
    return this.DOCUMENT_TYPES.find(d => d.type === docType)?.label || docType;
  }

  openReadinessModal(docType: string, shipmentId?: number) {
    this.viewingGenDoc = null;
    this.parsedDocData = null;
    this.readinessDocType = docType;
    this.readinessDocLabel = this.getDocLabel(docType);
    if (this.isMasterDocType(docType)) {
      this.selectedShipmentIdForGeneration = null;
    } else if (shipmentId) {
      this.selectedShipmentIdForGeneration = shipmentId;
    } else if (this.selectedShipmentTab) {
      this.selectedShipmentIdForGeneration = this.selectedShipmentTab;
    } else if (this.shipments && this.shipments.length > 0) {
      this.selectedShipmentIdForGeneration = this.shipments[0].id;
    } else {
      this.selectedShipmentIdForGeneration = null;
    }
    this.isReadinessModalOpen = true;
  }

  onReadinessProceed() {
    this.isReadinessModalOpen = false;
    this.loadReadinessScores();
    this.continueGeneration(this.readinessDocType);
  }

  onReadinessFieldSaved() {
    if (!this.leadId || !this.dealId) return;
    forkJoin({
      lead: this.api.getLead(this.leadId),
      shipments: this.api.getDealShipments(this.leadId, this.dealId).pipe(catchError(() => of([]))),
      workspaceState: this.workspaceStateSvc.getWorkspaceDocumentState(this.dealId).pipe(catchError(() => of(this.workspaceState)))
    }).pipe(takeUntil(this.destroy$)).subscribe({
      next: ({ lead, shipments, workspaceState }) => {
        if (lead) {
          this.lead = lead;
          if (lead.products && Array.isArray(lead.products)) {
            this.product = lead.products.find((p: any) => p.id === this.dealId) || this.product;
          }
        }
        if (shipments) {
          this.shipments = shipments;
        }
        this.workspaceState = workspaceState;
        this.rebuildUnifiedDocs();
        this.loadReadinessScores();
        this.cdr.detectChanges();
      }
    });
  }

  onJumpToSection(location: string) {
    if (location.startsWith('/firm-profile')) {
      this.router.navigate(['/firm/profile']);
    } else if (location.startsWith('lead-details')) {
      this.router.navigate(buildLeadRoute(this.leadPublicId || this.leadId, this.router.url));
    } else {
      this.router.navigate(
        buildDealRoute(this.leadPublicId || this.leadId, this.dealPublicId || this.dealId, this.router.url)
      );
    }
  }

  getHistoricalTaxId(): string {
    if (this.lead?.tax_id) return this.lead.tax_id;
    if (this.regeneratingDocData?.buyer_tax_id) return this.regeneratingDocData.buyer_tax_id;

    // Search across ALL generated documents for this deal
    for (const doc of this.generatedDocs || []) {
      if (doc.doc_data) {
        try {
          const data = JSON.parse(doc.doc_data);
          if (data.buyer_tax_id) {
            return data.buyer_tax_id;
          }
        } catch (e) { }
      }
    }
    return "";
  }

  getDynamicTaxLabel(): string {
    const cCode = this.product?.destination_country || this.generationForm?.["buyer_country"] || this.lead?.buyer_country;
    const taxLabel = TRADE_COUNTRIES.find(c => c.code === cCode)?.tax || 'Tax ID / VAT';
    return `Buyer ${taxLabel}`;
  }

  isCurrentlyGenerating(docDef: any): boolean {
    if (this.generatingDocType !== docDef.docType) return false;
    if (this.isMasterDocType(docDef.docType)) {
      return !docDef._shipmentId;
    }
    // For shipment docs, generatingShipmentId must match docDef._shipmentId.
    if (!docDef._shipmentId && !this.generatingShipmentId) return true;
    return this.generatingShipmentId === docDef._shipmentId;
  }

  continueGeneration(docType: string) {
    this.generatingDocType = docType;
    if (this.isMasterDocType(docType)) {
      this.generatingShipmentId = null;
      this.selectedShipmentIdForGeneration = null;
    } else {
      this.generatingShipmentId = this.selectedShipmentIdForGeneration;
    }
    this.generationForm = {};
    this.confirmingFreightConflictDocType = null;

    switch (docType) {
      case 'Quotation': {
        this.requiredFields = [];
        const historicalTax = this.getHistoricalTaxId();

        if (!this.lead?.buyer_country && !this.product?.destination_country) {
          this.requiredFields.push({
            key: "buyer_country",
            label: "Buyer Country",
            type: "select",
            optionObjects: TRADE_COUNTRIES.map(c => ({ label: `${c.flag} ${c.name}`, value: c.code }))
          });
        }

        if (!historicalTax) {
          this.requiredFields.push({ key: "buyer_tax_id", label: "Buyer Tax ID", type: "text" });
        }
        let defaultValidity = "30";
        const rawVal = this.product?.validity_period || this.product?.rfq_duration;
        if (rawVal) {
          const match = String(rawVal).match(/\d+/);
          if (match) {
            defaultValidity = match[0];
          } else {
            defaultValidity = String(rawVal).replace(/\s*days?$/i, '').trim();
          }
        }
        this.requiredFields.push({ key: "validity", label: "Validity Period (Days)" });
        this.generationForm["validity"] = defaultValidity || "30";
        this.generationForm["buyer_tax_id"] = historicalTax;
        this.generationForm["buyer_country"] = this.product?.destination_country || this.lead?.buyer_country || "";
        if (this.regeneratingDocData) {
          if (this.regeneratingDocData.validity) {
            this.generationForm["validity"] = this.regeneratingDocData.validity.replace(/ Days$/i, '');
          }
        }
        break;
      }
      case 'ProformaInvoice': {
        this.requiredFields = [];
        const historicalTaxPI = this.getHistoricalTaxId();

        if (!this.lead?.buyer_country && !this.product?.destination_country) {
          this.requiredFields.push({
            key: "buyer_country",
            label: "Buyer Country",
            type: "select",
            optionObjects: TRADE_COUNTRIES.map(c => ({ label: `${c.flag} ${c.name}`, value: c.code }))
          });
        }

        if (!historicalTaxPI) {
          this.requiredFields.push({ key: "buyer_tax_id", label: "Buyer Tax ID", type: "text" });
        }
        let defaultValidityPI = "30";
        const rawValPI = this.product?.validity_period || this.product?.rfq_duration;
        if (rawValPI) {
          const match = String(rawValPI).match(/\d+/);
          if (match) {
            defaultValidityPI = match[0];
          } else {
            defaultValidityPI = String(rawValPI).replace(/\s*days?$/i, '').trim();
          }
        }
        this.requiredFields.push({ key: "validity", label: "Validity Period (Days)" });
        this.requiredFields.push({ key: "partial_shipments", label: "Partial Shipments", type: "select", options: ["Allowed", "Not Allowed"] });
        this.requiredFields.push({ key: "transshipment", label: "Transshipment", type: "select", options: ["Allowed", "Not Allowed"] });

        this.generationForm["validity"] = defaultValidityPI || "30";
        this.generationForm["partial_shipments"] = "Allowed";
        this.generationForm["transshipment"] = "Allowed";
        this.generationForm["buyer_tax_id"] = historicalTaxPI;
        this.generationForm["buyer_country"] = this.product?.destination_country || this.lead?.buyer_country || "";

        // Pre-populate estimated packaging details from shipment (priority) or product (single source of truth)
        const ship = this.shipments?.length ? this.shipments[0] : null;
        if (this.product) {
          const gw = ship?.gross_weight || this.product.gross_weight;
          const nw = ship?.net_weight || this.product.net_weight;
          const tp = ship?.total_packages || this.product.total_packages;
          const pt = ship?.package_type || this.product.package_type || this.product.packaging_type;
          const cb = ship?.cbm || this.product.cbm;
          const sm = ship?.shipping_marks || this.product.shipping_marks;

          if (gw) this.generationForm["gross_weight_kg"] = String(gw);
          if (nw) this.generationForm["net_weight_kg"] = String(nw);
          if (tp) this.generationForm["number_of_packages"] = String(tp);
          if (pt) this.generationForm["package_type"] = pt;
          if (cb) this.generationForm["cbm"] = String(cb);
          if (sm) this.generationForm["shipping_marks"] = sm;
        }

        if (this.regeneratingDocData) {
          if (this.regeneratingDocData.validity) {
            this.generationForm["validity"] = this.regeneratingDocData.validity.replace(/ Days$/i, '');
          }
        }
        break;
      }
      case 'SalesContract': {
        this.requiredFields = [];
        const historicalTaxSC = this.getHistoricalTaxId();

        if (!this.lead?.buyer_country && !this.product?.destination_country) {
          this.requiredFields.push({
            key: "buyer_country",
            label: "Buyer Country",
            type: "select",
            optionObjects: TRADE_COUNTRIES.map(c => ({ label: `${c.flag} ${c.name}`, value: c.code }))
          });
        }

        if (!historicalTaxSC) {
          this.requiredFields.push({ key: "buyer_tax_id", label: "Buyer Tax ID", type: "text" });
        }
        this.requiredFields.push({ key: "latest_shipment_date", label: "Estimated Shipment Date (Optional)", type: "date" });
        this.generationForm["buyer_tax_id"] = historicalTaxSC;
        this.generationForm["buyer_country"] = this.product?.destination_country || this.lead?.buyer_country || "";
        this.generationForm["latest_shipment_date"] = "";
        if (this.regeneratingDocData) {
          if (this.regeneratingDocData.latest_shipment_date) {
            this.generationForm["latest_shipment_date"] = this.regeneratingDocData.latest_shipment_date;
          }
        }
        break;
      }
      case 'PackingList':
        this.requiredFields = [];
        break;
      case 'ShippingInstructions': {
        const targetShip = this.shipments?.find((s: any) => s.id === this.generatingShipmentId) || (this.shipments?.length ? this.shipments[0] : null);
        let hasContainers = false;
        if (targetShip) {
          if (Array.isArray(targetShip.containers) && targetShip.containers.length > 0) {
            hasContainers = true;
          }
          if (targetShip.containers_data) {
            try {
              const parsed = typeof targetShip.containers_data === 'string' ? JSON.parse(targetShip.containers_data) : targetShip.containers_data;
              if (Array.isArray(parsed) && parsed.length > 0) hasContainers = true;
            } catch (_) { }
          }
        }
        if (!hasContainers && this.product?.containers_data) {
          try {
            const parsed = typeof this.product.containers_data === 'string' ? JSON.parse(this.product.containers_data) : this.product.containers_data;
            if (Array.isArray(parsed) && parsed.length > 0) hasContainers = true;
          } catch (_) { }
        }

        this.requiredFields = [
          { key: "forwarder_name", label: "FORWARDER NAME" },
          { key: "freight_terms", label: "FREIGHT TERMS", type: "select", options: ["Freight Prepaid", "Freight Collect"] },
          { key: "product_name", label: "DESCRIPTION OF GOODS" },
        ];

        // Only prompt for single container/seal if no container matrix exists in Shipment Details
        if (!hasContainers) {
          this.requiredFields.push(
            { key: "container_no", label: "CONTAINER NO (OPTIONAL)" },
            { key: "seal_no", label: "SEAL NO (OPTIONAL)" }
          );
        }

        // Determine default freight terms based on Incoterms 2020:
        // E & F terms (EXW, FCA, FAS, FOB) -> Freight Collect
        // C & D terms (CFR, CIF, CPT, CIP, DAP, DPU, DDP) -> Freight Prepaid
        const incoterm = (this.product?.incoterm || '').toUpperCase().trim();
        const isFreightCollect = incoterm.includes('FOB') || incoterm.includes('FCA') || incoterm.includes('EXW') || incoterm.includes('FAS');
        let defaultFreightTerms = isFreightCollect ? "Freight Collect" : "Freight Prepaid";

        const siDocData = this.regeneratingDocData;
        const prod = this.product;

        if (siDocData?.freight_terms) {
          const saved = String(siDocData.freight_terms).toUpperCase();
          if (saved.includes("COLLECT")) {
            defaultFreightTerms = "Freight Collect";
          } else if (saved.includes("PREPAID")) {
            defaultFreightTerms = "Freight Prepaid";
          }
        }

        this.generationForm["freight_terms"] = defaultFreightTerms;
        this.generationForm["forwarder_name"] = (siDocData?.forwarder_name && siDocData.forwarder_name !== 'TO: OUR FREIGHT FORWARDER')
          ? String(siDocData.forwarder_name)
          : "Global Freight Forwarding Ltd";

        if (siDocData) {
          if (!hasContainers) {
            const shipCont = targetShip?.containers_data?.[0]?.container_no || targetShip?.container_number;
            const shipSeal = targetShip?.containers_data?.[0]?.seal_no || targetShip?.seal_no;
            this.generationForm["container_no"] = shipCont || (prod?.container_number ? String(prod.container_number) : "") || ((siDocData.container_no && siDocData.container_no !== "TBA") ? String(siDocData.container_no) : "");
            this.generationForm["seal_no"] = shipSeal || (prod?.seal_no ? String(prod.seal_no) : "") || ((siDocData.seal_no && siDocData.seal_no !== "TBA") ? String(siDocData.seal_no) : "");
          }

          if (prod?.product_name) {
            this.generationForm["product_name"] = String(prod.product_name);
          } else if (siDocData.product_name) {
            this.generationForm["product_name"] = String(siDocData.product_name);
          } else if (siDocData.commodity) {
            this.generationForm["product_name"] = String(siDocData.commodity);
          }
        } else if (prod) {
          if (!hasContainers) {
            const shipCont = targetShip?.containers_data?.[0]?.container_no || targetShip?.container_number;
            const shipSeal = targetShip?.containers_data?.[0]?.seal_no || targetShip?.seal_no;
            if (shipCont || prod.container_number) this.generationForm["container_no"] = String(shipCont || prod.container_number);
            if (shipSeal || prod.seal_no) this.generationForm["seal_no"] = String(shipSeal || prod.seal_no);
          }
          if (prod.product_name) this.generationForm["product_name"] = String(prod.product_name);
        }
        break;
      }
      case 'SLI': {
        const prev = this.regeneratingDocData;
        const prod = this.product;

        this.requiredFields = [
          { key: "forwarder_name", label: "FORWARDER / CARRIER NAME" },
          { key: "cargo_insurance", label: "CARGO INSURANCE REQUIRED?", type: "select", options: ["No", "Yes"] }
        ];

        // Progressive disclosure accordion state
        this.showSliAdvanced = false;

        const estQty = prod?.estimated_qty ? Number(prod.estimated_qty) : 0;
        const targetPrice = prod?.target_price ? Number(prod.target_price) : 0;
        const dealVal = estQty * targetPrice;
        const defaultInsuredVal = dealVal > 0 ? (dealVal * 1.10).toFixed(2) : "0.00";

        // Hydrate from previous generation or sensible trade defaults
        this.generationForm["forwarder_name"] = (prev?.forwarder_name && prev.forwarder_name !== 'TO: OUR FREIGHT FORWARDER')
          ? String(prev.forwarder_name)
          : (this.generationForm["forwarder_name"] || "Global Freight Forwarding Ltd");
        this.generationForm["cargo_insurance"] = prev?.cargo_insurance || "No";
        this.generationForm["insured_value_usd"] = prev?.insured_value_usd || defaultInsuredVal;

        // Advanced Customs Fields (pre-filled with standard defaults)
        this.generationForm["routed_export"] = prev?.routed_export || "No";
        this.generationForm["related_parties"] = prev?.related_parties || "No";
        this.generationForm["consignee_type"] = prev?.consignee_type || "Direct Consumer";
        this.generationForm["origin_indicator"] = prev?.origin_indicator || "D - Domestic";
        this.generationForm["eccn"] = prev?.eccn || "EAR99";
        this.generationForm["license_type"] = prev?.license_type || "NLR";
        break;
      }
      case 'CommercialInvoice': {
        this.requiredFields = [];
        const historicalTaxCI = this.getHistoricalTaxId();

        if (!this.lead?.buyer_country && !this.product?.destination_country) {
          this.requiredFields.push({
            key: "buyer_country",
            label: "Buyer Country",
            type: "select",
            optionObjects: TRADE_COUNTRIES.map(c => ({ label: `${c.flag} ${c.name}`, value: c.code }))
          });
        }

        if (!historicalTaxCI) {
          this.requiredFields.push({ key: "buyer_tax_id", label: "Buyer Tax ID", type: "text" });
        }
        this.requiredFields.push(
          { key: "bl_number", label: "Bill of Lading Number" },
          { key: "bl_date", label: "Bill of Lading Date", type: "date" },
          { key: "vessel_name", label: "Vessel Name" },
          { key: "actual_ship_date", label: "Actual Ship Date", type: "date" }
        );
        this.generationForm["buyer_tax_id"] = historicalTaxCI;
        this.generationForm["buyer_country"] = this.product?.destination_country || this.lead?.buyer_country || "";
        this.generationForm["bl_number"] = "";
        this.generationForm["bl_date"] = "";
        this.generationForm["actual_ship_date"] = "";
        const targetShipCI = this.shipments?.find((s: any) => s.id === this.generatingShipmentId) || (this.shipments?.length ? this.shipments[0] : null);
        if (targetShipCI) {
          const shipBl = targetShipCI.bl_awb_number || targetShipCI.bl_number;
          if (shipBl) this.generationForm["bl_number"] = String(shipBl);
          if (targetShipCI.vessel_name) this.generationForm["vessel_name"] = String(targetShipCI.vessel_name);
        }
        if (this.product) {
          if (!this.generationForm["bl_number"] && this.product.bl_awb_number) this.generationForm["bl_number"] = String(this.product.bl_awb_number);
          if (!this.generationForm["vessel_name"] && this.product.vessel_name) this.generationForm["vessel_name"] = String(this.product.vessel_name);
        }
        if (this.regeneratingDocData) {
          if (!this.generationForm["bl_number"] && this.regeneratingDocData.bl_number) this.generationForm["bl_number"] = this.regeneratingDocData.bl_number;
          if (this.regeneratingDocData.bl_date) this.generationForm["bl_date"] = this.regeneratingDocData.bl_date;
          if (this.regeneratingDocData.actual_ship_date) this.generationForm["actual_ship_date"] = this.regeneratingDocData.actual_ship_date;
          if (!this.generationForm["vessel_name"] && this.regeneratingDocData.vessel_name) this.generationForm["vessel_name"] = this.regeneratingDocData.vessel_name;
        }

        // FTA Origin Declaration fields
        const buyerCtry = (this.product?.destination_country || this.lead?.buyer_country || '').toUpperCase();
        let defaultTreaty = 'CUSTOM';
        if (['US', 'CA', 'MX'].includes(buyerCtry)) defaultTreaty = 'USMCA';
        else if (['DE', 'FR', 'IT', 'NL', 'ES', 'BE', 'PL', 'AT', 'SE', 'DK', 'FI', 'IE', 'PT', 'GR', 'RO', 'CZ', 'HU'].includes(buyerCtry)) defaultTreaty = 'EU_REX';
        else if (buyerCtry === 'GB') defaultTreaty = 'UK_TCA';
        else if (buyerCtry === 'AE') defaultTreaty = 'INDIA_UAE_CEPA';
        else if (['JP', 'AU', 'NZ', 'KR', 'SG', 'MY', 'VN', 'TH', 'ID', 'PH'].includes(buyerCtry)) defaultTreaty = 'RCEP';

        this.generationForm["apply_fta_declaration"] = this.regeneratingDocData?.apply_fta_declaration === true || this.regeneratingDocData?.apply_fta_declaration === 'true';
        this.generationForm["fta_treaty"] = this.regeneratingDocData?.fta_treaty || defaultTreaty;
        this.generationForm["fta_auth_number"] = this.regeneratingDocData?.fta_auth_number || this.firmProfile?.eori_number || this.firmProfile?.iec_code || '';
        this.generationForm["fta_origin_criterion"] = this.regeneratingDocData?.fta_origin_criterion || 'Criterion B - Substantial Transformation / Value Addition';
        this.generationForm["fta_custom_text"] = this.regeneratingDocData?.fta_custom_text || '';
        this.generationForm["include_traceability_annex"] = this.regeneratingDocData?.include_traceability_annex === true || this.regeneratingDocData?.include_traceability_annex === 'true';
        this.showFtaOriginAccordion = !!this.generationForm["apply_fta_declaration"];
        break;
      }
      case 'CertificateOfOrigin': {
        this.requiredFields = [
          { key: "gross_weight", label: "Gross Weight" },
          { key: "invoice_reference", label: "Invoice Reference" }
        ];
        const targetShipCOO = this.shipments?.find((s: any) => s.id === this.generatingShipmentId) || (this.shipments?.length ? this.shipments[0] : null);
        const cooGw = targetShipCOO?.gross_weight || this.product?.gross_weight;
        const cooUnit = targetShipCOO?.weight_unit || this.product?.weight_unit || '';
        if (cooGw) {
          this.generationForm["gross_weight"] = cooUnit ? `${cooGw} ${cooUnit}` : String(cooGw);
        }
        if (this.regeneratingDocData?.invoice_reference) {
          this.generationForm["invoice_reference"] = this.regeneratingDocData.invoice_reference;
        }
        break;
      }
      case 'BillOfExchange':
        this.requiredFields = [
          { key: "tenor", label: "TENOR", type: "select", options: ["At Sight", "30 days from BL date", "60 days from BL date", "90 days from BL date", "30 days DA", "60 days DA", "Custom"] }
        ];
        this.generationForm["tenor"] = this.product?.payment_tenor || this.regeneratingDocData?.tenor || "At Sight";
        break;
      case 'NonDgDeclaration':
        // Automatically populated from deal & shipment data — no extra user prompts needed
        this.requiredFields = [];
        break;
      case 'DangerousGoodsDeclaration': {
        this.requiredFields = [
          { key: 'vessel_voyage', label: 'Vessel & Voyage No (if known)' },
          { key: 'container_number', label: 'Container No (if known)' },
          { key: 'seal_no', label: 'Seal No (if known)' },
        ];
        const targetShipDG = this.shipments?.find((s: any) => s.id === this.generatingShipmentId) || (this.shipments?.length ? this.shipments[0] : null);
        const dgVessel = targetShipDG?.vessel_name || this.product?.vessel_name || '';
        const dgVoy = targetShipDG?.voyage_number || this.product?.voyage_number || '';
        if (dgVessel && dgVoy) this.generationForm["vessel_voyage"] = `${dgVessel} / ${dgVoy}`;
        else if (dgVessel || dgVoy) this.generationForm["vessel_voyage"] = dgVessel || dgVoy;
        const dgCont = targetShipDG?.containers_data?.[0]?.container_no || this.product?.container_number;
        const dgSeal = targetShipDG?.containers_data?.[0]?.seal_no || this.product?.seal_no;
        if (dgCont) this.generationForm["container_number"] = String(dgCont);
        if (dgSeal) this.generationForm["seal_no"] = String(dgSeal);
        break;
      }
      case 'BankCoverLetter':
        this.requiredFields = [
          { key: 'bank_name', label: 'Bank Name' },
          { key: 'bank_address', label: 'Bank Address' },
          { key: 'lc_number', label: 'LC Number' }
        ];
        if (this.firmProfile) {
          if (this.firmProfile.bank_name) this.generationForm["bank_name"] = String(this.firmProfile.bank_name);
          if (this.firmProfile.bank_branch) this.generationForm["bank_address"] = String(this.firmProfile.bank_branch);
        }
        if (this.regeneratingDocData?.lc_number && this.regeneratingDocData.lc_number !== 'TBA') {
          this.generationForm["lc_number"] = String(this.regeneratingDocData.lc_number);
        }
        break;
      case 'ShippingBillDataSheet':
        // All data auto-filled from firm profile + product — no extra fields
        this.requiredFields = [];
        break;
      case 'RodtepClaimSheet':
        this.requiredFields = [
          { key: 'shipping_bill_number', label: 'Shipping Bill Number' },
          { key: 'shipping_bill_date', label: 'Shipping Bill Date', type: 'date' },
          { key: 'let_export_order_date', label: 'Let Export Order (LEO) Date', type: 'date' },
        ];
        break;
      case 'CertificateOfConformity':
      case 'certificate_of_conformity':
      case 'CoC':
      case 'SDoC':
        if (this.regeneratingDocData) {
          this.requiredFields = [
            { key: 'third_party_cert_no', label: 'Government Certificate / License No (MoIAT / SABER / SASO)', type: 'text' },
            { key: 'lab_report_no', label: 'External Lab Test Report No (Optional - e.g. SGS / Intertek)', type: 'text' },
            { key: 'lab_name', label: 'Inspection / Testing Laboratory Name (Optional)', type: 'text' },
            { key: 'lab_test_date', label: 'Audit / Test Date (Optional)', type: 'date' }
          ];
          this.generationForm['third_party_cert_no'] = this.regeneratingDocData.third_party_cert_no || this.product?.third_party_cert_no || '';
          this.generationForm['lab_report_no'] = (this.regeneratingDocData.lab_report_no && !this.regeneratingDocData.lab_report_no.includes('Internal QC Batch Release') && !this.regeneratingDocData.lab_report_no.includes('Pre-Shipment Quality Inspection')) ? this.regeneratingDocData.lab_report_no : '';
          this.generationForm['lab_name'] = (this.regeneratingDocData.lab_name && !this.regeneratingDocData.lab_name.includes('Manufacturer QA')) ? this.regeneratingDocData.lab_name : '';
          this.generationForm['lab_test_date'] = this.regeneratingDocData.lab_test_date || '';
        } else {
          this.requiredFields = [];
        }
        break;
      case 'NonAsbestosDeclaration':
      case 'non_asbestos_declaration':
        if (this.regeneratingDocData) {
          this.requiredFields = [
            { key: 'test_report_number', label: 'Laboratory Test Report No (Optional - e.g. NATA / ISO 17025)', type: 'text' },
            { key: 'test_lab_name', label: 'Accredited Testing Laboratory Name (Optional)', type: 'text' },
          ];
          this.generationForm['test_report_number'] = this.regeneratingDocData.test_report_number || '';
          this.generationForm['test_lab_name'] = this.regeneratingDocData.test_lab_name || '';
        } else {
          this.requiredFields = [];
        }
        break;
      default:
        this.requiredFields = [];
    }

    if (this.requiredFields.length === 0) {
      this.confirmGeneration();
    } else {
      this.cdr.detectChanges();
    }
  }

  cancelGeneration() {
    this.generatingDocType = null;
    this.generatingShipmentId = null;
    this.requiredFields = [];
    this.generationForm = {};
    this.confirmingFreightConflictDocType = null;
    this.validationErrors = [];
    this.regeneratingDocData = null;
    this.confirmingComplianceDocType = null;
    this.backendComplianceError = null;
    this.showSliAdvanced = false;
    this.showFtaOriginAccordion = false;
  }
  isGatedDoc(docType: string): boolean {
    if (this.catalogService) {
      const desc = this.catalogService.getDescriptor(docType);
      if (desc && desc.compliance_gated !== undefined) {
        return desc.compliance_gated;
      }
    }
    return ['CommercialInvoice', 'ShippingInstructions', 'SLI', 'BillOfExchange', 'BankCoverLetter'].includes(docType);
  }

  getMatchEntityTypes(): string {
    if (!this.complianceStatus?.entities) return 'Entity';
    const matches = Object.values(this.complianceStatus.entities).filter((e: any) => e.status === 'MATCH' && !e.overridden);
    if (matches.length === 0) return 'Entity';
    return (matches[0] as any).entity_type.toLowerCase().replace('_', ' ');
  }

  goToWorkspace() {
    this.router.navigate(
      buildDealRoute(this.leadPublicId || this.leadId, this.dealPublicId || this.dealId, this.router.url)
    ).then(() => {
      window.scrollTo(0, 0);
    });
  }

  getExpectedFreightTerm(): string {
    const incoterm = (this.product?.incoterm || '').toUpperCase().trim();
    const isFreightCollect = incoterm.includes('FOB') || incoterm.includes('FCA') || incoterm.includes('EXW') || incoterm.includes('FAS');
    return isFreightCollect ? 'Freight Collect' : 'Freight Prepaid';
  }

  getShipmentForDoc(shipmentId?: number | null): any {
    if (!this.shipments || this.shipments.length === 0) return null;
    if (shipmentId) {
      const found = this.shipments.find((s: any) => s.id === shipmentId);
      if (found) return found;
    }
    return this.shipments[0];
  }

  private parseShipmentTraceabilityMeta(s: any): any {
    const raw = s?.traceability_meta;
    if (!raw) return {};
    if (typeof raw === 'string') {
      try {
        return JSON.parse(raw) || {};
      } catch {
        return {};
      }
    }
    return raw;
  }

  hasActiveShipmentTraceability(shipmentId?: number | null): boolean {
    const s = this.getShipmentForDoc(shipmentId);
    if (!s) return false;
    const mode = String(s.traceability_mode || '').toUpperCase();
    const hasRef = !!String(s.traceability_ref || '').trim();
    const meta = this.parseShipmentTraceabilityMeta(s);
    const hasAnnex = !!meta?.annex_attached;
    if (hasAnnex) return true;
    const profile = getTraceabilityProfile(this.product?.hs_code);
    return profile.trackingTier === 'SERIAL' && mode === 'RANGE' && hasRef;
  }

  getActiveTraceabilitySummary(shipmentId?: number | null): string {
    const s = this.getShipmentForDoc(shipmentId);
    if (!s) return '';
    const ref = String(s.traceability_ref || '').trim();
    const meta = this.parseShipmentTraceabilityMeta(s);
    const docName = String(meta?.manifest_doc_name || '').trim();
    const count = Number(meta?.count) || 0;
    const unit = getTraceabilityProfile(this.product?.hs_code).singularUnit || 'items';
    if (docName && count > 0) return `${docName} (${count} ${unit})`;
    if (docName) return docName;
    if (ref && count > 0) return `${ref} (${count} ${unit})`;
    return ref;
  }

  hasFreightIncotermConflict(): boolean {
    if (this.generatingDocType !== 'ShippingInstructions') return false;
    const currentTerm = this.generationForm['freight_terms'];
    if (!currentTerm) return false;
    const expected = this.getExpectedFreightTerm();
    return currentTerm !== expected;
  }

  getFreightIncotermWarning(): string | null {
    if (!this.hasFreightIncotermConflict()) return null;
    const incoterm = (this.product?.incoterm || 'FOB').toUpperCase().trim();
    const currentTerm = this.generationForm['freight_terms'];
    if (currentTerm === 'Freight Prepaid') {
      return `Incoterm Conflict: This deal is contracted as ${incoterm}. FOB/FCA shipments normally require 'Freight Collect'. Selecting 'Freight Prepaid' means the Seller/Shipper agrees to be invoiced for ocean carriage charges at origin.`;
    } else if (currentTerm === 'Freight Collect') {
      return `Incoterm Conflict: This deal is contracted as ${incoterm}. CIF/CFR shipments require 'Freight Prepaid'. Selecting 'Freight Collect' will cause destination port agents to bill the foreign buyer for ocean freight.`;
    }
    return null;
  }

  getFreightConflictConfirmationMessage(): string {
    const incoterm = (this.product?.incoterm || 'FOB').toUpperCase().trim();
    const currentTerm = this.generationForm['freight_terms'];
    if (currentTerm === 'Freight Prepaid') {
      return `This deal is contracted under ${incoterm} (buyer pays freight). Generating with "Freight Prepaid" will state on the shipping instructions that the shipper will settle freight charges at loading port. Are you sure you want to proceed?`;
    }
    return `This deal is contracted under ${incoterm} (seller pays freight). Generating with "Freight Collect" will state on the shipping instructions that ocean freight must be collected from the consignee at discharge port. Are you sure you want to proceed?`;
  }

  revertFreightTerms(): void {
    this.generationForm['freight_terms'] = this.getExpectedFreightTerm();
    this.confirmingFreightConflictDocType = null;
    this.cdr.detectChanges();
  }

  onFormFieldChange(key: string): void {
    if (key === 'freight_terms') {
      this.confirmingFreightConflictDocType = null;
      this.cdr.detectChanges();
    } else if (key === 'cargo_insurance') {
      if (this.generationForm['cargo_insurance'] === 'Yes' && (!this.generationForm['insured_value_usd'] || this.generationForm['insured_value_usd'] === '0.00')) {
        const estQty = this.product?.estimated_qty ? Number(this.product.estimated_qty) : 0;
        const targetPrice = this.product?.target_price ? Number(this.product.target_price) : 0;
        const dealVal = estQty * targetPrice;
        if (dealVal > 0) {
          this.generationForm['insured_value_usd'] = (dealVal * 1.10).toFixed(2);
        }
      }
      this.cdr.detectChanges();
    }
  }

  confirmGeneration(overrideComplianceCheck = false, overrideFreightConflict = false) {
    if (!this.dealId || !this.generatingDocType) return;

    if (!overrideComplianceCheck && this.isGatedDoc(this.generatingDocType)) {
      if (this.complianceStatus?.overall_status === 'MATCH' && this.complianceStatus?.has_unresolved_match) {
        return; // Blocked entirely via UI
      }
      if (this.complianceStatus?.overall_status === 'POSSIBLE') {
        this.confirmingComplianceDocType = this.generatingDocType;
        return; // Stop generation until confirmed
      }
    }

    if (!overrideFreightConflict && this.hasFreightIncotermConflict()) {
      this.confirmingFreightConflictDocType = this.generatingDocType;
      return; // Stop generation until user confirms freight override
    }

    this.confirmingComplianceDocType = null;
    this.confirmingFreightConflictDocType = null;
    this.backendComplianceError = null;

    this.isGeneratingDoc = true;
    this.validationErrors = []; // Reset on new attempt

    // If the user hasn't toggled the packaging section, tell the backend to exclude the details 
    // even if they exist in the database.
    if (this.generatingDocType === 'ProformaInvoice') {
      this.generationForm['exclude_packaging_details'] = (!this.showPiPackaging).toString();
    }
    if (this.generatingDocType === 'PackingList') {
      this.generationForm['include_traceability_annex'] = this.includePackingListAnnex.toString();
    } else if (this.generatingDocType === 'CommercialInvoice') {
      this.generationForm['include_traceability_annex'] = (!!this.generationForm['include_traceability_annex']).toString();
    }

    // Map 'Custom' select values to their respective custom text inputs
    this.requiredFields.forEach(field => {
      if (field.type === 'select' && this.generationForm[field.key] === 'Custom') {
        if (this.generationForm[field.key + '_custom']) {
          this.generationForm[field.key] = this.generationForm[field.key + '_custom'];
        }
      }
    });

    // Format validity to include " Days" if it's just a number
    if (this.generationForm["validity"]) {
      let val = String(this.generationForm["validity"]).trim();
      if (/^\d+$/.test(val)) {
        this.generationForm["validity"] = val + " Days";
      }
    }

    // Deep clone the payload to safely stringify arrays
    const payload = JSON.parse(JSON.stringify(this.generationForm));
    for (const [k, v] of Object.entries(payload)) {
      if (typeof v === 'string') {
        const mode = getTradeFieldNormalizeMode(k);
        if (mode !== 'none') {
          payload[k] = normalizeByMode(v, mode);
        }
      }
    }
    if (!this.isMasterDocType(this.generatingDocType!) && this.selectedShipmentIdForGeneration) {
      payload['shipment_id'] = this.selectedShipmentIdForGeneration.toString();
    }

    const triggerGeneration = () => {
      this.api.generateDocument(this.dealId, this.generatingDocType!, payload).pipe(
        finalize(() => {
          this.zone.run(() => { this.isGeneratingDoc = false; this.cdr.detectChanges(); });
        })
      ).subscribe({
        next: (doc) => {
          this.zone.run(() => {
            if (this.lead && this.generationForm["buyer_tax_id"]) {
              this.lead.tax_id = this.generationForm["buyer_tax_id"];
            }
            this.cancelGeneration();
            this.viewingGenDoc = null;
            this.parsedDocData = null;
            this.loadGeneratedDocs();
            this.loadReadinessScores();
            const verLabel = doc?.version ? `v${doc.version} ` : '';
            this.toast.success(`Document ${verLabel}generated (Draft) — click "Preview & Download" to review.`);
          });
        },
        error: (err) => {
          this.zone.run(() => {
            if (err.status === 403 && err.error?.error === 'compliance_blocked') {
              this.backendComplianceError = this.generatingDocType;
              this.toast.error('Cannot generate — this deal is blocked due to sanctions compliance.');
            } else if (err.status === 422 && err.error?.errors) {
              this.validationErrors = err.error.errors;
              this.toast.warning('Please fill in all required fields. Check the top of the form for missing data.');
              setTimeout(() => {
                const panel = document.querySelector('.doc-detail-content');
                if (panel) panel.scrollTop = 0;
              }, 50);
            } else {
              this.toast.error('Document could not be generated — check your deal data and try again');
            }
            this.cdr.detectChanges();
          });
        }
      });
    };

    // IMMEDIATELY persist only the shipment/packaging fields the user actually touched, BEFORE generation
    // Sending a partial payload avoids wiping untouched fields or triggering payment-term permission errors.
    if (this.product && Object.keys(this.generationForm).length > 0) {
      const syncPayload: any = {};
      let needsSync = false;

      // Only update packaging fields if this is a Proforma Invoice AND the field exists in the form.
      if (this.generatingDocType === 'ProformaInvoice') {
        if (this.generationForm["gross_weight_kg"] !== undefined) {
          syncPayload.gross_weight = this.generationForm["gross_weight_kg"] ? parseFloat(this.generationForm["gross_weight_kg"]) : 0;
          needsSync = true;
        }
        if (this.generationForm["net_weight_kg"] !== undefined) {
          syncPayload.net_weight = this.generationForm["net_weight_kg"] ? parseFloat(this.generationForm["net_weight_kg"]) : 0;
          needsSync = true;
        }
        if (this.generationForm["number_of_packages"] !== undefined) {
          syncPayload.total_packages = this.generationForm["number_of_packages"] ? parseInt(this.generationForm["number_of_packages"], 10) : 0;
          needsSync = true;
        }
        if (this.generationForm["package_type"] !== undefined) {
          syncPayload.package_type = this.generationForm["package_type"] || "";
          needsSync = true;
        }
        if (this.generationForm["cbm"] !== undefined) {
          syncPayload.cbm = this.generationForm["cbm"] ? parseFloat(this.generationForm["cbm"]) : 0;
          needsSync = true;
        }
        if (this.generationForm["shipping_marks"] !== undefined) {
          syncPayload.shipping_marks = this.generationForm["shipping_marks"] || "";
          needsSync = true;
        }
      }

      if (this.generationForm["container_no"] !== undefined) { syncPayload.container_number = this.generationForm["container_no"] || ""; needsSync = true; }
      if (this.generationForm["seal_no"] !== undefined) { syncPayload.seal_no = this.generationForm["seal_no"] || ""; needsSync = true; }
      if (this.generationForm["dimensions_cm"] !== undefined) { syncPayload.dimensions_cm = this.generationForm["dimensions_cm"] || ""; needsSync = true; }
      if (this.generationForm["vessel_name"] !== undefined) { syncPayload.vessel_name = this.generationForm["vessel_name"] || ""; needsSync = true; }
      if (this.generationForm["bl_awb_number"] !== undefined) { syncPayload.bl_awb_number = this.generationForm["bl_awb_number"] || ""; needsSync = true; }
      if (this.generationForm["third_party_cert_no"] !== undefined) { syncPayload.third_party_cert_no = this.generationForm["third_party_cert_no"] || ""; needsSync = true; }

      if (needsSync) {
        this.api.updateLeadProduct(this.dealId, syncPayload).subscribe({
          next: () => {
            Object.assign(this.product!, syncPayload);
            // Also sync packaging data to the first shipment (single source of truth)
            if (this.generatingDocType === 'ProformaInvoice' && this.shipments?.length > 0) {
              const shipId = this.shipments[0].id;
              const shipSync: any = {};
              if (syncPayload.gross_weight !== undefined) shipSync.gross_weight = syncPayload.gross_weight;
              if (syncPayload.net_weight !== undefined) shipSync.net_weight = syncPayload.net_weight;
              if (syncPayload.total_packages !== undefined) shipSync.total_packages = syncPayload.total_packages;
              if (syncPayload.package_type !== undefined) shipSync.package_type = syncPayload.package_type;
              if (syncPayload.cbm !== undefined) shipSync.cbm = syncPayload.cbm;
              if (syncPayload.shipping_marks !== undefined) shipSync.shipping_marks = syncPayload.shipping_marks;
              if (Object.keys(shipSync).length > 0) {
                this.api.updateProductShipment(this.leadId, this.dealId, shipId, shipSync).subscribe({
                  next: () => triggerGeneration(),
                  error: () => triggerGeneration() // still generate even if shipment sync fails
                });
              } else {
                triggerGeneration();
              }
            } else {
              triggerGeneration();
            }
          },
          error: (err) => {
            this.zone.run(() => { this.isGeneratingDoc = false; this.cdr.detectChanges(); });
            this.toast.error(err?.error?.error || 'Failed to sync product data before generation');
          }
        });
        return; // wait for sync to finish
      }
    }

    triggerGeneration();
  }

  viewGeneratedDoc(doc: any) {
    this.viewingGenDoc = doc;
    try {
      let data: any = {};
      if (typeof doc.doc_data === 'string') {
        data = JSON.parse(doc.doc_data);
      } else if (doc.doc_data && typeof doc.doc_data === 'object') {
        data = doc.doc_data;
      }
      if (doc.snapshot_data && typeof doc.snapshot_data === 'object') {
        data = { ...doc.snapshot_data, ...data };
      }
      this.parsedDocData = data;
    } catch (e) {
      this.parsedDocData = doc.snapshot_data || {};
    }
  }

  onDocInlineUpdated(updatedDoc: any) {
    if (!updatedDoc?.id) return;
    if (this.viewingGenDoc?.id === updatedDoc.id) {
      this.viewingGenDoc = { ...this.viewingGenDoc, ...updatedDoc };
    }
    const idx = this.generatedDocs.findIndex(d => d.id === updatedDoc.id);
    if (idx >= 0) {
      this.generatedDocs[idx] = { ...this.generatedDocs[idx], ...updatedDoc };
      this.rebuildUnifiedDocs();
    }
  }

  finalizeDoc(id: number) {
    this.api.finalizeDocument(id).subscribe({
      next: () => {
        this.loadGeneratedDocs();
        const docName = this.DOCUMENT_TYPES.find(d => d.type === this.viewingGenDoc?.doc_type)?.label || 'Document';
        this.toast.success(`${docName} finalised — ready to send.`);
      },
      error: (err: any) => {
        this.zone.run(() => {
          if (err.status === 409 && err.error?.code === 'APPROVAL_REQUIRED') {
            const docName = this.DOCUMENT_TYPES.find(d => d.type === this.viewingGenDoc?.doc_type)?.label || 'Document';
            const idemKey = `generated_doc:${id}:finalize:${Date.now()}`;
            this.govService.submitApproval({
              entity_type: 'generated_doc',
              entity_id: id,
              action: 'finalize',
              lead_id: this.leadId || undefined,
              product_id: this.dealId || undefined,
              summary: `Finalize ${docName} (#${id})`,
              reason: 'Submitted for independent Four-Eyes approval'
            }, idemKey).subscribe({
              next: () => {
                this.toast.success(`${docName} submitted to Approval Inbox for independent review.`);
                this.loadGeneratedDocs();
              },
              error: (subErr: any) => {
                this.toast.error(subErr.error?.error || 'Could not submit document for approval.');
              }
            });
            return;
          }
          if ((err.status === 400 || err.status === 403 || err.status === 409) && err.error?.error) {
            this.toast.error(err.error.error);
          } else {
            this.toast.error('Failed to finalize document.');
          }
        });
      }
    });
  }

  viewUploadedDoc(doc: any) {
    if (doc && doc.file_path) {
      window.open(this.api.getDocumentUrl(doc.file_path), '_blank');
    }
  }

  async downloadPDF(docId: number, docNumber: string, docType?: string) {
    this.downloadingDocId = docId;
    this.pdfError = '';
    this.api.downloadPDF(docId).subscribe({
      next: (blob: Blob) => {
        this.zone.run(() => {
          const url = URL.createObjectURL(blob);
          const a = document.createElement('a');
          a.href = url;
          a.download = (docNumber || `document_${docId}`) + '.pdf';
          document.body.appendChild(a);
          a.click();
          document.body.removeChild(a);
          URL.revokeObjectURL(url);
          this.downloadingDocId = null;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.pdfError = 'PDF generation failed — please try again.';
        this.downloadingDocId = null;
        this.toast.error('PDF download failed');
      }
    });
  }


  openSendPanel(doc: any) {
    this.sendingDocId = doc.id;
    this.sendForm.to = this.lead?.email || '';
    this.sendForm.cc = '';

    const titleMatch = this.DOCUMENT_TYPES.find(d => d.type === doc.doc_type);
    const friendlyTitle = titleMatch ? titleMatch.label.split('(')[0].trim() : doc.doc_type;
    const pName = this.product?.product_name || 'Goods';
    const cName = this.lead?.contact_name || 'Buyer';
    const firmName = this.firmProfile?.company_name || 'Seller';

    this.sendForm.subject = `${friendlyTitle} — ${doc.doc_number} — ${pName}`;

    let msg = '';
    if (doc.doc_type === 'ProformaInvoice') {
      msg = `Dear ${cName},\n\nPlease find attached the Proforma Invoice ${doc.doc_number} for ${pName}. Please review the terms and advise if you are ready to proceed.\n\nRegards,\n${firmName}`;
    } else if (doc.doc_type === 'SalesContract') {
      msg = `Dear ${cName},\n\nPlease find attached the Sales Contract ${doc.doc_number} for your review and countersignature. Please return a signed copy at your earliest convenience.\n\nRegards,\n${firmName}`;
    } else if (doc.doc_type === 'CommercialInvoice') {
      msg = `Dear ${cName},\n\nPlease find attached the Commercial Invoice ${doc.doc_number} confirming shipment of ${pName}. Goods have been shipped as per the agreed terms.\n\nRegards,\n${firmName}`;
    } else {
      msg = `Dear ${cName},\n\nPlease find attached ${friendlyTitle} ${doc.doc_number} relating to ${pName}.\n\nRegards,\n${firmName}`;
    }

    this.sendForm.message = msg;
    this.cdr.detectChanges();
  }

  cancelSend() {
    this.sendingDocId = null;
    this.sendForm = { to: '', cc: '', subject: '', message: '' };
    this.emailErrorStatus = null;
    this.emailErrorMessage = '';
    this.cdr.detectChanges();
  }

  sendDocumentEmail() {
    if (!this.sendingDocId) return;
    this.isSendingDoc = true;
    this.emailErrorStatus = null;
    this.emailErrorMessage = '';

    this.api.sendGeneratedDocument(this.sendingDocId, this.sendForm).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isSendingDoc = false;
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: () => {
        this.toast.success(`Sent to ${this.sendForm.to}`);
        this.cancelSend();
        this.loadGeneratedDocs();
      },
      error: (err: any) => {
        this.zone.run(() => {
          if (err.status === 409 && err.error?.code === 'BANK_CHANGE_UNACKED') {
            this.emailErrorStatus = 409;
            this.emailErrorMessage = err.error?.error || 'Outbound document emails are paused while recent bank-detail changes remain unacknowledged.';
            this.toast.error('Email paused — acknowledge or revert bank change in Firm Profile.');
          } else if (err.status === 503) {
            this.emailErrorStatus = 503;
            this.emailErrorMessage = err.error?.message || 'Email sending is not configured on this server.';
          } else if (err.status === 502) {
            this.emailErrorStatus = 502;
            this.emailErrorMessage = err.error?.error || 'Failed to send email due to SMTP error.';
          } else {
            this.toast.error(err.error?.error || 'Email not sent — an unexpected error occurred.');
          }
          this.cdr.detectChanges();
        });
      }
    });
  }

  goBack() {
    this.router.navigate(
      buildDealRoute(this.leadPublicId || this.leadId, this.dealPublicId || this.dealId, this.router.url)
    );
  }
}
