import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterModule, Router } from '@angular/router';
import { ApiService } from '../../../../core/services/api.service';
import { ToastService } from '../../../../core/services/toast.service';
import { Lead } from '../../../../core/models/lead.interface';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { finalize } from 'rxjs/operators';
import { A4DocumentPreviewComponent } from '../../../../shared/components/a4-document-preview/a4-document-preview.component';

@Component({
  selector: 'app-document-generator',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, A4DocumentPreviewComponent],
  templateUrl: './document-generator.component.html',
  styleUrls: ['./document-generator.component.css']
})
export class DocumentGeneratorComponent implements OnInit {
  leadId!: number;
  dealId!: number;
  lead: Lead | null = null;
  product: LeadProduct | null = null;
  firmProfile: any = null;

  loading = true;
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

  constructor(
    private route: ActivatedRoute,
    private router: Router,
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private toast: ToastService
  ) {}

  ngOnInit() {
    this.api.getSystemConfig().subscribe({
      next: (config) => { this.isSmtpConfigured = config.smtp_configured; },
      error: () => { this.isSmtpConfigured = false; }
    });

    this.route.params.subscribe(params => {
      this.leadId = +params['id'];
      this.dealId = +params['dealId'];
      this.loadData();
    });

    this.route.queryParams.subscribe(params => {
      if (params['type']) {
        // Wait for docs to load before selecting
        const checkInterval = setInterval(() => {
          if (!this.loading && this.generatedDocs.length >= 0) {
            this.selectDoc(params['type']);
            clearInterval(checkInterval);
          }
        }, 100);
      }
    });
  }

  loadData() {
    this.loading = true;
    this.api.getLead(this.leadId).subscribe({
      next: (lead) => {
        this.lead = lead;
        this.product = lead.products.find((p: any) => p.id === this.dealId) || null;
        this.loadGeneratedDocs();
        this.loadFirmProfile();
      },
      error: (err) => {
        console.error('Failed to load lead', err);
        this.loading = false;
      }
    });
  }

  loadFirmProfile() {
    this.api.getFirmProfile().subscribe({
      next: (profile) => {
        this.firmProfile = profile;
      }
    });
  }

  loadGeneratedDocs() {
    if (!this.dealId) return;
    this.api.getGeneratedDocs(this.dealId).subscribe({
      next: (docs) => {
        this.zone.run(() => {
          this.generatedDocs = docs || [];
          this.loading = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error('Failed to load docs', err);
        this.loading = false;
      }
    });
  }

  getDocStatus(type: string): any {
    const docs = this.generatedDocs.filter(d => d.doc_type === type);
    if (!docs.length) return { status: 'Not Started', class: 'badge-inactive', doc: null };
    const latest = docs.reduce((prev, current) => (prev.doc_version > current.doc_version) ? prev : current);
    
    if (latest.status === 'final') return { status: 'Final', class: 'badge-success', doc: latest };
    return { status: 'Draft', class: 'badge-draft', doc: latest };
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
