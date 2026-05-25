import { Component, OnInit, OnDestroy, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterModule, Router } from '@angular/router';
import { ApiService } from '../../../../core/services/api.service';
import { ToastService } from '../../../../core/services/toast.service';
import { Lead } from '../../../../core/models/lead.interface';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { finalize, takeUntil, filter } from 'rxjs/operators';
import { Subject } from 'rxjs';
import { A4DocumentPreviewComponent } from '../../../../shared/components/a4-document-preview/a4-document-preview.component';

@Component({
  selector: 'app-document-generator',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, A4DocumentPreviewComponent],
  templateUrl: './document-generator.component.html',
  styleUrls: ['./document-generator.component.css']
})
export class DocumentGeneratorComponent implements OnInit, OnDestroy {
  private destroy$ = new Subject<void>();
  leadId!: number;
  dealId!: number;
  lead: Lead | null = null;
  product: LeadProduct | null = null;
  firmProfile: any = null;

  loading = true;
  errorMessage = '';
  private loadingTimeout: any = null;
  generatedDocs: any[] = [];

  generatingDocType: string | null = null;
  isGeneratingDoc = false;
  generationForm: any = {};
  requiredFields: any[] = [];

  viewingGenDoc: any = null;
  parsedDocData: any = null;
  downloadingDocId: number | null = null;
  pdfError: string = '';

  // SMTP tracking
  isSmtpConfigured = false;
  sendingDocId: number | null = null;
  sendForm = { to: '', cc: '', subject: '', message: '' };
  isSendingDoc = false;

  // Unified Document Studio State
  currentFilter: 'all' | 'upload' | 'generated' = 'all';
  unifiedDocs: any[] = []; // cached — rebuilt only when data/filter changes

  readonly PHASE_DOC_CARDS: { [key: number]: { key: string; name: string; type: 'generated' | 'upload'; docType?: string; required: boolean; indiaOnly?: boolean; details?: string }[] } = {
    1: [
      { key: 'quotation', name: 'Quotation', type: 'generated', docType: 'Quotation', required: false },
      { key: 'proforma_invoice', name: 'Proforma Invoice', type: 'generated', docType: 'ProformaInvoice', required: true },
      { key: 'sales_contract', name: 'Sales Contract', type: 'generated', docType: 'SalesContract', required: true },
    ],
    2: [
      { key: 'lc', name: 'Letter of Credit', type: 'upload', required: true, details: 'A financial guarantee from the buyer\'s bank. Contains payment conditions and required document lists. Vital for secure international transactions.' },
      { key: 'lc_compliance_report', name: 'LC Compliance Report', type: 'generated', docType: 'LcComplianceReport', required: false },
    ],
    3: [
      { key: 'inspection_cert', name: 'Inspection Certificate', type: 'upload', required: false, details: 'A report from an independent surveyor. Contains verification of goods quality and quantity before shipment. Used to assure the buyer that the cargo matches the contract.' },
      { key: 'phytosanitary', name: 'Phytosanitary Certificate', type: 'upload', required: false, details: 'An official government certificate. Contains proof that agricultural products are free of pests. Strictly required by importing countries for bio-security.' },
      { key: 'packing_list', name: 'Packing List', type: 'generated', docType: 'PackingList', required: true },
      { key: 'shipping_instructions', name: 'Shipping Instructions', type: 'generated', docType: 'ShippingInstructions', required: true },
    ],
    4: [
      { key: 'shipping_bill', name: 'Shipping Bill', type: 'upload', required: true, details: 'A customs document. Contains export declaration details. Used by customs to clear goods for export and by the seller to claim export incentives.' },
      { key: 'eway_bill', name: 'e-Way Bill', type: 'upload', required: false, details: 'A domestic transit document. Contains movement details of goods. Required for transporting goods within the country to the port.' },
    ],
    5: [
      { key: 'bl_draft', name: 'BL Draft', type: 'upload', required: true, details: 'A preliminary version of the Bill of Lading. Contains cargo and party details for review. Important to verify before the final original BL is issued to avoid costly amendment fees.' },
      { key: 'bill_of_lading', name: 'Final Bill of Lading', type: 'upload', required: true, details: 'The most important transport document. Contains the contract of carriage and title to the goods. Used by the buyer to take physical possession of the cargo at the destination.' },
    ],
    6: [
      { key: 'commercial_invoice', name: 'Commercial Invoice', type: 'generated', docType: 'CommercialInvoice', required: true },
      { key: 'coo', name: 'Certificate of Origin', type: 'generated', docType: 'CertificateOfOrigin', required: true },
      { key: 'non_dg_declaration', name: 'Non-DG Declaration', type: 'generated', docType: 'NonDgDeclaration', required: false },
      { key: 'insurance_cert', name: 'Insurance Certificate', type: 'upload', required: false, details: 'Proof of transit insurance. Contains coverage amount and terms. Required under CIF/CIP incoterms to protect against cargo loss or damage.' },
    ],
    7: [
      { key: 'bank_cover_letter', name: 'Bank Cover Letter', type: 'generated', docType: 'BankCoverLetter', required: true },
      { key: 'bill_of_exchange', name: 'Bill of Exchange', type: 'generated', docType: 'BillOfExchange', required: false },
      { key: 'ebrc', name: 'eBRC', type: 'upload', required: false, details: 'Electronic Bank Realization Certificate. Contains proof that foreign exchange payment was received. Crucial for closing the export cycle with the government and claiming benefits.' },
    ],
  };

  readonly DOCUMENT_TYPES = [
    { type: 'Quotation', label: 'Quotation', icon: '📝', desc: 'Initial offer to buyer', details: 'Used to provide an estimated cost to the buyer. Contains itemized prices, quantities, and terms. Important for establishing initial trade interest and negotiating the deal.' },
    { type: 'ProformaInvoice', label: 'Proforma Invoice (PI)', icon: '📄', desc: 'Binding sales offer', subtitle: 'Sent before shipment. Used by the buyer to arrange payment or open a Letter of Credit. Not used for customs clearance at the destination.', details: 'Serves as a preliminary bill of sale sent to buyers in advance of a shipment. Contains exact pricing, quantities, and shipping terms. Extremely important as it is often used by buyers to secure import licenses or open a Letter of Credit.' },
    { type: 'SalesContract', label: 'Sales Contract (SPA)', icon: '🤝', desc: 'Legally binding agreement', details: 'A formal agreement between the buyer and seller. Contains all negotiated terms, delivery schedules, and payment conditions. Essential for legal protection and dispute resolution in international trade.' },
    { type: 'CommercialInvoice', label: 'Commercial Invoice', icon: '💰', desc: 'Final export invoice', subtitle: 'Sent after shipment. Contains the actual Bill of Lading number and ship date. Used for customs clearance at the destination. Must match the Proforma Invoice in price, quantity, and terms.', details: 'The final accounting document for the transaction. Contains the definitive value of the shipped goods. Used globally by customs authorities to assess duties and taxes.' },
    { type: 'LcComplianceReport', label: 'LC Compliance Report', icon: '📋', desc: 'Letter of Credit checks', details: 'An internal automated audit report. Contains a discrepancy check between your drafted documents and the Letter of Credit requirements. Important for ensuring guaranteed payment from the bank.' },
    { type: 'NonDgDeclaration', label: 'Non-DG Declaration', icon: '🚫', desc: 'Non-Dangerous Goods statement', details: 'A declaration stating the cargo is safe for transport. Contains shipping details and hazard classifications. Required by airlines and shipping lines to ensure compliance with global safety regulations.' },
    { type: 'PackingList', label: 'Packing List', icon: '📦', desc: 'Detailed cargo breakdown', details: 'A detailed inventory of the shipment. Contains weights, dimensions, and box quantities. Crucial for freight forwarders booking cargo space and customs officials during physical inspections.' },
    { type: 'ShippingInstructions', label: 'Shipping Instructions', icon: '🚢', desc: 'Carrier instructions', warning: 'Send this document to your freight forwarder after generating. Your freight forwarder uses these instructions to request the Bill of Lading from the shipping line on your behalf. Do not send Shipping Instructions directly to the shipping line.', details: 'Detailed instructions provided to the freight forwarder. Contains shipper, consignee, and cargo specifics. Used directly to draft the final Bill of Lading, making accuracy paramount.' },
    { type: 'CertificateOfOrigin', label: 'Certificate of Origin', icon: '🌍', desc: 'Customs declaration', warning: 'This is a draft Certificate of Origin. Before it is legally valid you must have it certified by the Chamber of Commerce or authorised trade body in your country. Take the printed draft to your local Chamber of Commerce for stamping. Processing typically takes 1 to 3 business days. Some countries also require the CoO to be attested by the destination country\'s embassy — confirm this requirement with your buyer before shipment.', details: 'A document verifying where the goods were manufactured. Contains exporter details and product origins. Extremely important as buyers need this to claim preferential tariff rates under free trade agreements.' },
    { type: 'BillOfExchange', label: 'Bill of Exchange', icon: '🏦', desc: 'Draft for payment', details: 'A financial instrument demanding payment. Contains the amount due and payment terms. Used primarily in documentary collections to legally compel the buyer to pay before receiving the Bill of Lading.' },
    { type: 'BankCoverLetter', label: 'Bank Cover Letter', icon: '🏛️', desc: 'LC submission letter', details: 'A formal letter addressed to the negotiating bank. Contains a list of all documents being submitted. Important for establishing a clear paper trail when presenting documents under a Letter of Credit.' }
  ];

  constructor(
    private route: ActivatedRoute,
    private router: Router,
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private toast: ToastService
  ) { }

  ngOnInit() {
    this.api.getSystemConfig().pipe(takeUntil(this.destroy$)).subscribe({
      next: (config) => { this.isSmtpConfigured = config.smtp_configured; },
      error: () => { this.isSmtpConfigured = false; }
    });

    // Load data when route params are available
    this.route.paramMap.pipe(takeUntil(this.destroy$)).subscribe(params => {
      this.leadId = Number(params.get('id'));
      this.dealId = Number(params.get('dealId'));
      if (this.leadId && this.dealId) {
        this.loadData();
      } else {
        this.loading = false;
        this.errorMessage = 'Invalid route — missing lead or deal ID.';
        this.cdr.detectChanges();
      }
    });

    // If a docType query param is present, auto-select it once loading is done.
    // We do this reactively instead of using setInterval to avoid browser freezes.
    this.route.queryParams.pipe(
      takeUntil(this.destroy$),
      filter(params => !!params['type'])
    ).subscribe(params => {
      // Poll loading state without setInterval — use a safe one-time check after data loads
      const waitForLoad = () => {
        if (!this.loading) {
          this.selectDoc(params['type']);
        } else {
          // Schedule a single re-check 200ms later; bounded by destroy$
          setTimeout(() => {
            if (!this.destroy$.closed) {
              waitForLoad();
            }
          }, 200);
        }
      };
      waitForLoad();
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

    this.api.getLead(this.leadId).pipe(takeUntil(this.destroy$)).subscribe({
      next: (lead) => {
        this.zone.run(() => {
          this.lead = lead;
          if (lead.products && Array.isArray(lead.products)) {
            this.product = lead.products.find((p: any) => p.id === this.dealId) || null;
          } else {
            this.product = null;
          }
          if (!this.product) {
            this.loading = false;
            this.errorMessage = 'Deal not found — it may have been deleted.';
            this.cdr.detectChanges();
            return;
          }
          this.loadGeneratedDocs();
          this.loadFirmProfile();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          console.error('Failed to load lead', err);
          this.loading = false;
          this.errorMessage = err.status === 404
            ? 'Lead not found.'
            : 'Failed to load deal data — is the server running?';
          this.cdr.detectChanges();
        });
      }
    });
  }

  loadFirmProfile() {
    this.api.getFirmProfile().pipe(takeUntil(this.destroy$)).subscribe({
      next: (profile) => {
        this.zone.run(() => {
          this.firmProfile = profile;
          this.rebuildUnifiedDocs();
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.warn('Could not load firm profile', err);
        // Non-fatal — studio still functions without firm profile
      }
    });
  }

  loadGeneratedDocs() {
    if (!this.dealId) {
      this.loading = false;
      this.rebuildUnifiedDocs();
      this.cdr.detectChanges();
      return;
    }
    this.api.getGeneratedDocs(this.dealId).pipe(takeUntil(this.destroy$)).subscribe({
      next: (docs) => {
        this.zone.run(() => {
          this.generatedDocs = docs || [];
          this.loading = false;
          if (this.loadingTimeout) {
            clearTimeout(this.loadingTimeout);
            this.loadingTimeout = null;
          }
          this.rebuildUnifiedDocs();
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          console.error('Failed to load generated docs', err);
          this.loading = false;
          this.errorMessage = 'Could not load documents — please refresh.';
          this.rebuildUnifiedDocs();
          this.cdr.detectChanges();
        });
      }
    });
  }

  /** Rebuilds the cached unified docs list. Call whenever firmProfile, product, generatedDocs, or currentFilter changes. */
  rebuildUnifiedDocs() {
    let allDocs: any[] = [];
    Object.keys(this.PHASE_DOC_CARDS).forEach(key => {
      const phaseId = parseInt(key, 10);
      const docsInPhase = this.PHASE_DOC_CARDS[phaseId] || [];
      docsInPhase.forEach(doc => {
        // Exclude India-only docs if firm is not IN (disabled globally per request)
        // if (doc.indiaOnly && this.firmProfile?.firm_country !== 'IN') return;

        let extendedDoc: any = { ...doc, phaseId };

        // Merge generated document metadata
        if (doc.type === 'generated') {
          const meta = this.DOCUMENT_TYPES.find(d => d.type === doc.docType);
          if (meta) {
            extendedDoc = { ...extendedDoc, ...meta, type: doc.type };
          }
          extendedDoc.statusInfo = this.getDocStatus(doc.docType!);
        } else {
          extendedDoc.vaultDoc = this.getVaultDocStatus(doc.key);
        }

        allDocs.push(extendedDoc);
      });
    });

    if (this.currentFilter === 'upload') {
      this.unifiedDocs = allDocs.filter(d => d.type === 'upload');
    } else if (this.currentFilter === 'generated') {
      this.unifiedDocs = allDocs.filter(d => d.type === 'generated');
    } else {
      this.unifiedDocs = allDocs;
    }
  }

  setFilter(filter: 'all' | 'upload' | 'generated') {
    this.currentFilter = filter;
    this.rebuildUnifiedDocs();
  }

  getDocStatus(type: string): any {
    const docs = this.generatedDocs.filter(d => d.doc_type === type);
    if (!docs.length) return { status: 'Not Started', class: 'badge-inactive', doc: null };
    const latest = docs.reduce((prev, current) => (prev.doc_version > current.doc_version) ? prev : current);

    if (latest.status === 'final') return { status: 'Final', class: 'badge-success', doc: latest };
    return { status: 'Draft', class: 'badge-draft', doc: latest };
  }

  getVaultDocStatus(slotKey: string): any {
    const docs = this.product?.documents?.filter(d => d.doc_slot === slotKey);
    if (!docs || !docs.length) return null;
    const latest = [...docs].sort((a: any, b: any) => new Date(b.created_at).getTime() - new Date(a.created_at).getTime())[0];
    return latest;
  }



  uploadVaultDocument(event: any, slotKey: string, phaseId: number) {
    const file = event.target.files[0];
    if (!file) return;

    const formData = new FormData();
    formData.append('document', file);
    formData.append('stage', phaseId.toString());
    formData.append('doc_slot', slotKey);

    this.api.uploadProductDocument(this.dealId, formData).subscribe({
      next: () => {
        this.toast.success('Document uploaded successfully');
        this.loadData(); // Refresh to get the latest product.documents
      },
      error: (err) => {
        this.toast.error('Failed to upload document');
        console.error(err);
      }
    });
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

  initiateGeneration(docType: string) {
    this.generatingDocType = docType;
    this.generationForm = {};

    switch (docType) {
      case 'PackingList':
        this.requiredFields = [
          { key: "container_no", label: "Container No" },
          { key: "seal_no", label: "Seal No" },
          { key: "gross_weight_kg", label: "Gross Weight KG" },
          { key: "net_weight_kg", label: "Net Weight KG" },
          { key: "number_of_packages", label: "Number of Packages" }
        ];
        break;
      case 'ShippingInstructions':
        this.requiredFields = [
          { key: "forwarder_name", label: "FORWARDER NAME" },
          { key: "freight_terms", label: "FREIGHT TERMS", type: "select", options: ["Freight Prepaid", "Freight Collect"] },
          { key: "container_no", label: "CONTAINER NO (OPTIONAL)" },
          { key: "seal_no", label: "SEAL NO (OPTIONAL)" }
        ];
        this.generationForm["freight_terms"] = "Freight Prepaid";
        break;
      case 'CommercialInvoice':
        this.requiredFields = [
          { key: "bl_number", label: "BL Number" },
          { key: "bl_date", label: "BL Date" },
          { key: "vessel_name", label: "Vessel Name" },
          { key: "actual_ship_date", label: "Actual Ship Date" }
        ];
        break;
      case 'CertificateOfOrigin':
        this.requiredFields = [
          { key: "gross_weight", label: "Gross Weight" },
          { key: "invoice_reference", label: "Invoice Reference" }
        ];
        break;
      case 'BillOfExchange':
        this.requiredFields = [
          { key: "tenor", label: "TENOR", type: "select", options: ["At Sight", "30 days from BL date", "60 days from BL date", "90 days from BL date", "30 days DA", "60 days DA", "Custom"] }
        ];
        this.generationForm["tenor"] = "At Sight";
        break;
      case 'NonDgDeclaration':
        this.requiredFields = [
          { key: "vessel_flight_no", label: "Vessel/Flight No" },
          { key: "port_of_loading", label: "Port of Loading" },
          { key: "port_of_discharge", label: "Port of Discharge" }
        ];
        break;
      case 'BankCoverLetter':
        this.requiredFields = [
          { key: "bank_name", label: "Bank Name" },
          { key: "bank_address", label: "Bank Address" },
          { key: "lc_number", label: "LC Number" }
        ];
        break;
      default:
        this.requiredFields = [];
    }

    if (this.requiredFields.length === 0) {
      this.confirmGeneration();
    }
  }

  cancelGeneration() {
    this.generatingDocType = null;
    this.requiredFields = [];
    this.generationForm = {};
  }

  confirmGeneration() {
    if (!this.dealId || !this.generatingDocType) return;
    this.isGeneratingDoc = true;

    this.api.generateDocument(this.dealId, this.generatingDocType, this.generationForm).pipe(
      finalize(() => {
        this.zone.run(() => { this.isGeneratingDoc = false; this.cdr.detectChanges(); });
      })
    ).subscribe({
      next: (doc) => {
        this.zone.run(() => {
          this.cancelGeneration();
          this.loadGeneratedDocs();
          const docName = this.DOCUMENT_TYPES.find(d => d.type === doc.doc_type)?.label || doc.doc_type;
          this.toast.success(`${docName} generated — review and finalise when ready.`);
        });
      },
      error: (err) => {
        this.toast.error('Document could not be generated — check your deal data and try again');
      }
    });
  }

  viewGeneratedDoc(doc: any) {
    this.viewingGenDoc = doc;
    try {
      this.parsedDocData = JSON.parse(doc.doc_data);
    } catch (e) {
      this.parsedDocData = {};
    }
  }

  finalizeDoc(id: number) {
    this.api.finalizeDocument(id).subscribe({
      next: () => {
        this.loadGeneratedDocs();
        const docName = this.DOCUMENT_TYPES.find(d => d.type === this.viewingGenDoc?.doc_type)?.label || 'Document';
        this.toast.success(`${docName} finalised — ready to send.`);
      }
    });
  }

  viewUploadedDoc(doc: any) {
    if (doc && doc.file_path) {
      window.open(`http://localhost:8080/${doc.file_path}`, '_blank');
    }
  }

  downloadPDF(docId: number, docNumber: string) {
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
    this.cdr.detectChanges();
  }

  sendDocumentEmail() {
    if (!this.sendingDocId) return;
    this.isSendingDoc = true;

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
        this.toast.error('Email not sent — SMTP may not be configured.');
      }
    });
  }

  goBack() {
    this.router.navigate(['/firm/lead', this.leadId, 'deal', this.dealId]);
  }
}
