import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterModule, Router } from '@angular/router';
import { ApiService } from '../../../../core/services/api.service';
import { ToastService } from '../../../../core/services/toast.service';
import { ProductDocument } from '../../../../core/models/product-document.interface';
import { Lead } from '../../../../core/models/lead.interface';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { finalize } from 'rxjs/operators';

export interface VaultSlot {
  key: string;
  name: string;
  phase: number;
  required: boolean | ((ctx: DocumentVaultPageComponent) => boolean);
  visible: boolean | ((ctx: DocumentVaultPageComponent) => boolean);
  help: string;
}

export interface Phase {
  id: number;
  name: string;
  slots: VaultSlot[];
}

@Component({
  selector: 'app-document-vault-page',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  templateUrl: './document-vault-page.component.html',
  styleUrls: ['./document-vault-page.component.css']
})
export class DocumentVaultPageComponent implements OnInit {
  leadId!: number;
  dealId!: number;
  lead: Lead | null = null;
  product: LeadProduct | null = null;
  firmProfile: any = null;

  loading = true;
  vaultDocs: { [key: string]: ProductDocument } = {};
  isUploading: { [key: string]: boolean } = {};
  isVerifying: { [key: string]: boolean } = {};
  isDownloadingBulk = false;

  // LC Checker
  isLcCheckerOpen = false;
  lcCurrencies = ['USD', 'EUR', 'GBP', 'AED', 'INR', 'CNY', 'AUD', 'CAD', 'SGD', 'JPY', 'CHF', 'ZAR', 'BRL', 'NGN', 'KES', 'MYR', 'THB', 'IDR', 'PKR', 'BDT'];
  lcCheckForm = {
    lcNumber: '',
    expiryDate: '',
    amount: null as number | null,
    currency: 'USD',
    portOfLoading: '',
    portOfDischarge: '',
    consigneeName: '',
    goodsDescription: '',
    latestShipmentDate: ''
  };
  lcCheckResults: any[] = [];
  lcCheckStatus: 'green' | 'amber' | 'red' | null = null;
  lcCriticalCount = 0;
  lcWarningCount = 0;

  phases: Phase[] = [
    {
      id: 1, name: "Buyer Qualification", slots: [
        { key: "quotation", name: "Quotation", phase: 1, required: false, visible: true, help: "Your initial price offer to the buyer before the Proforma Invoice." },
        { key: "proforma_invoice", name: "Proforma Invoice", phase: 1, required: true, visible: true, help: "The formal invoice the buyer needs to arrange payment or open an LC." },
        { key: "sales_contract", name: "Sales Contract", phase: 1, required: true, visible: true, help: "The legally binding signed agreement between you and your buyer." }
      ]
    },
    {
      id: 2, name: "Payment Arrangement", slots: [
        { key: "lc", name: "Letter of Credit", phase: 2, required: (c) => c.product?.payment_method === 'Letter of Credit', visible: true, help: "The bank-issued payment guarantee from the buyer's bank. Upload this as soon as you receive it." },
        { key: "lc_compliance_report", name: "LC Compliance Checklist", phase: 2, required: false, visible: true, help: "Generated when you check your documents against the LC terms." }
      ]
    },
    {
      id: 3, name: "Pre-Shipment", slots: [
        { key: "inspection_cert", name: "Pre-Shipment Inspection Certificate", phase: 3, required: false, visible: true, help: "Issued by SGS, Intertek, or Bureau Veritas after inspecting goods at your port." },
        { key: "phytosanitary", name: "Phytosanitary Certificate", phase: 3, required: false, visible: true, help: "Required for all plants, food crops, and agricultural products." },
        { key: "health_cert", name: "Health Certificate", phase: 3, required: false, visible: true, help: "Required for food and consumable products. Issued by food safety authority." },
        { key: "fumigation_cert", name: "Fumigation Certificate", phase: 3, required: false, visible: true, help: "Required for grains, wood, wood packaging materials." },
        { key: "coa", name: "Certificate of Analysis", phase: 3, required: false, visible: true, help: "Lab test results confirming product quality meets agreed specifications." },
        { key: "packing_list", name: "Packing List", phase: 3, required: true, visible: true, help: "Lists every package with weight and dimensions. Freight forwarder needs this." },
        { key: "shipping_instructions", name: "Shipping Instructions", phase: 3, required: true, visible: true, help: "Your formal instructions to the freight forwarder on how to handle the cargo." }
      ]
    },
    {
      id: 4, name: "Export Clearance", slots: [
        { key: "shipping_bill", name: "Shipping Bill / Export Declaration", phase: 4, required: true, visible: true, help: "Filed with customs by your CHA. Upload the approved confirmation here." },
        { key: "eway_bill", name: "e-Way Bill", phase: 4, required: false, visible: (c) => c.firmProfile?.firm_country === 'IN', help: "Required for domestic movement of goods within India." }
      ]
    },
    {
      id: 5, name: "Shipment", slots: [
        { key: "bl_draft", name: "Bill of Lading Draft", phase: 5, required: true, visible: true, help: "Review carefully before approving. Any error causes LC rejection." },
        { key: "bill_of_lading", name: "Final Bill of Lading", phase: 5, required: true, visible: true, help: "Title document for the goods. Issued by shipping line after vessel departs." }
      ]
    },
    {
      id: 6, name: "Post-Shipment Documents", slots: [
        { key: "commercial_invoice", name: "Commercial Invoice (Final)", phase: 6, required: true, visible: true, help: "Final invoice with actual BL number. Required for customs clearance." },
        { key: "gst_invoice", name: "GST Tax Invoice", phase: 6, required: false, visible: (c) => c.firmProfile?.firm_country === 'IN', help: "Required for Indian exporters for GST compliance." },
        { key: "coo", name: "Certificate of Origin", phase: 6, required: true, visible: true, help: "Proves production origin. Required by most destination countries." },
        { key: "non_dg_declaration", name: "Non-DG Declaration", phase: 6, required: false, visible: true, help: "Confirms cargo is not hazardous. Required by most carriers." },
        { key: "insurance_cert", name: "Insurance Certificate", phase: 6, required: (c) => ['CIF', 'CIP'].includes(c.product?.incoterm || ''), visible: true, help: "Required for CIF or CIP incoterms." }
      ]
    },
    {
      id: 7, name: "Payment Collection", slots: [
        { key: "bank_cover_letter", name: "Bank Cover Letter", phase: 7, required: (c) => c.product?.payment_method === 'Letter of Credit', visible: true, help: "Submitted with all LC documents to your bank for payment." },
        { key: "bill_of_exchange", name: "Bill of Exchange", phase: 7, required: false, visible: true, help: "Required for DP/DA terms and some LC presentations." },
        { key: "ebrc", name: "eBRC", phase: 7, required: false, visible: (c) => c.firmProfile?.firm_country === 'IN', help: "Bank Realisation Certificate. India DGFT requirement." }
      ]
    }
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
    this.route.params.subscribe(params => {
      this.leadId = +params['id'];
      this.dealId = +params['dealId'];
      this.loadData();
    });
  }

  loadData() {
    this.loading = true;
    this.api.getLead(this.leadId).subscribe({
      next: (lead) => {
        this.lead = lead;
        this.product = lead.products.find((p: any) => p.id === this.dealId) || null;
        this.loadVault();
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

  loadVault() {
    if (!this.dealId) return;
    this.api.getVaultDocuments(this.dealId).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.loading = false;
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: (res) => {
        this.vaultDocs = res || {};
      },
      error: (err) => console.error('Failed to load vault', err)
    });
  }

  isSlotRequired(slot: VaultSlot): boolean {
    if (typeof slot.required === 'function') return slot.required(this);
    return slot.required;
  }

  isSlotVisible(slot: VaultSlot): boolean {
    if (typeof slot.visible === 'function') return slot.visible(this);
    return slot.visible;
  }

  getDocMode(slot: VaultSlot): 'Missing' | 'Uploaded' | 'Verified' {
    const doc = this.vaultDocs[slot.key];
    if (!doc) return 'Missing';
    if (doc.is_verified) return 'Verified';
    return 'Uploaded';
  }

  getDaysToExpiry(doc: ProductDocument): number | null {
    if (!doc || !doc.expires_at) return null;
    const now = new Date();
    const exp = new Date(doc.expires_at);
    const diffTime = exp.getTime() - now.getTime();
    return Math.ceil(diffTime / (1000 * 60 * 60 * 24));
  }

  onUpload(event: any, slot: VaultSlot) {
    const file = event.target.files[0];
    if (!file) return;

    this.isUploading[slot.key] = true;
    const formData = new FormData();
    formData.append('document', file);
    formData.append('stage', slot.phase.toString());
    formData.append('doc_slot', slot.key);

    this.api.uploadProductDocument(this.dealId, formData).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isUploading[slot.key] = false;
          if (event.target) event.target.value = '';
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: (doc) => {
        this.zone.run(() => {
          this.vaultDocs[slot.key] = doc;
          this.toast.success(`${slot.name} uploaded — verify it when confirmed.`);
        });
      },
      error: (err) => {
        console.error('Upload failed', err);
        const errorMsg = err.error?.error || 'Upload failed — ensure file is under 10MB';
        this.toast.error(errorMsg);
      }
    });
  }

  markVerified(slotKey: string, docId: number) {
    this.isVerifying[slotKey] = true;
    this.api.verifyDocument(docId).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isVerifying[slotKey] = false;
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: (updatedDoc) => {
        this.zone.run(() => {
          this.vaultDocs[slotKey] = updatedDoc;
          this.toast.success('Document verified and recorded.');
        });
      },
      error: (err) => this.toast.error('Verification failed')
    });
  }

  openDoc(doc: ProductDocument) {
    window.open(`http://localhost:8080/${doc.file_path}`, '_blank');
  }

  bulkDownload() {
    this.isDownloadingBulk = true;
    this.api.bulkDownloadDocuments(this.dealId).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isDownloadingBulk = false;
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: (blob: Blob) => {
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = `Deal_${this.dealId}_Vault_${new Date().toISOString().slice(0, 10)}.zip`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(url);
      },
      error: (err) => this.toast.error('Bulk download failed')
    });
  }

  get progressSummary() {
    let requiredTotal = 0;
    let requiredVerified = 0;

    this.phases.forEach(p => {
      p.slots.forEach(s => {
        if (this.isSlotVisible(s)) {
          if (this.isSlotRequired(s)) {
            requiredTotal++;
            if (this.getDocMode(s) === 'Verified') requiredVerified++;
          }
        }
      });
    });

    const percent = requiredTotal > 0 ? Math.round((requiredVerified / requiredTotal) * 100) : 100;
    return { verified: requiredVerified, total: requiredTotal, percent };
  }

  hasVisibleSlots(phase: Phase): boolean {
    return phase.slots.some(s => this.isSlotVisible(s));
  }

  toggleLcChecker() {
    this.isLcCheckerOpen = !this.isLcCheckerOpen;
    if (this.isLcCheckerOpen && this.product?.target_currency) {
      if (this.lcCurrencies.includes(this.product.target_currency)) {
        this.lcCheckForm.currency = this.product.target_currency;
      }
    }
  }

  runLcCheck() {
    this.lcCheckResults = [];
    this.lcCriticalCount = 0;
    this.lcWarningCount = 0;

    const dealPol = this.product?.loading_port || '';
    const lcPol = this.lcCheckForm.portOfLoading || '';
    if (dealPol.trim().toLowerCase() === lcPol.trim().toLowerCase() && dealPol) {
      this.lcCheckResults.push({ name: 'Port of Loading', yourValue: dealPol, lcValue: lcPol, status: 'green', msg: 'Matches' });
    } else {
      this.lcCriticalCount++;
      this.lcCheckResults.push({ name: 'Port of Loading', yourValue: dealPol, lcValue: lcPol, status: 'red', msg: 'Mismatch' });
    }

    const dealPod = this.product?.destination_port || '';
    const lcPod = this.lcCheckForm.portOfDischarge || '';
    if (dealPod.trim().toLowerCase() === lcPod.trim().toLowerCase() && dealPod) {
      this.lcCheckResults.push({ name: 'Port of Discharge', yourValue: dealPod, lcValue: lcPod, status: 'green', msg: 'Matches' });
    } else {
      this.lcCriticalCount++;
      this.lcCheckResults.push({ name: 'Port of Discharge', yourValue: dealPod, lcValue: lcPod, status: 'red', msg: 'Mismatch' });
    }

    if (this.lcCriticalCount > 0) this.lcCheckStatus = 'red';
    else if (this.lcWarningCount > 0) this.lcCheckStatus = 'amber';
    else this.lcCheckStatus = 'green';

    this.saveLcComplianceReport();
  }

  saveLcComplianceReport() {
    const reportObj = { generatedAt: new Date().toISOString(), lcData: this.lcCheckForm, results: this.lcCheckResults };
    const blob = new Blob([JSON.stringify(reportObj, null, 2)], { type: 'application/json' });
    const file = new File([blob], `LC_Report_${this.lcCheckForm.lcNumber || 'Unknown'}.json`, { type: 'application/json' });

    const formData = new FormData();
    formData.append('document', file);
    formData.append('stage', '2');
    formData.append('doc_slot', 'lc_compliance_report');

    this.api.uploadProductDocument(this.dealId, formData).subscribe({
      next: (doc) => {
        this.vaultDocs['lc_compliance_report'] = doc;
        this.toast.success('Report saved to Vault');
      }
    });
  }

  goBack() {
    this.router.navigate(['/firm/lead', this.leadId, 'deal', this.dealId]);
  }

  getHealthColor(score: number): string {
    if (score >= 80) return '#10b981';
    if (score >= 50) return '#f59e0b';
    return '#ef4444';
  }
}
