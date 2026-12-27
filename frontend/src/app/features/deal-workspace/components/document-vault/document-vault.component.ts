import { Component, Input, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ApiService } from '../../../../core/services/api.service';
import { ToastService } from '../../../../core/services/toast.service';
import { ProductDocument } from '../../../../core/models/product-document.interface';
import { EmptyStateComponent } from '../../../../shared/components/empty-state/empty-state.component';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { finalize } from 'rxjs/operators';

export interface VaultSlot {
  key: string;
  name: string;
  phase: number;
  required: boolean | ((ctx: DocumentVaultComponent) => boolean);
  visible: boolean | ((ctx: DocumentVaultComponent) => boolean);
  help: string;
}

export interface Phase {
  id: number;
  name: string;
  slots: VaultSlot[];
}

@Component({
  selector: 'app-document-vault',
  standalone: true,
  imports: [CommonModule, FormsModule, EmptyStateComponent],
  templateUrl: './document-vault.component.html',
  styleUrls: ['./document-vault.css']
})
export class DocumentVaultComponent implements OnInit {
  @Input() productId!: number;
  @Input() firmCountry: string = '';
  @Input() paymentMethod: string = '';
  @Input() incoterm: string = '';

  @Input() product!: LeadProduct;

  vaultDocs: { [key: string]: ProductDocument } = {};
  isLoading = true;
  isUploading: { [key: string]: boolean } = {};
  isVerifying: { [key: string]: boolean } = {};
  isDownloadingBulk = false;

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
        { key: "lc", name: "Letter of Credit (MT700)", phase: 2, required: (c) => c.paymentMethod === 'Letter of Credit', visible: (c) => !c.paymentMethod || c.paymentMethod === 'Letter of Credit', help: "The bank-issued payment guarantee (SWIFT MT700) from the buyer's bank. Upload this as soon as you receive it." },
        { key: "tt_receipt", name: "Wire Transfer Receipt / MT103", phase: 2, required: (c) => c.paymentMethod === 'TT Advance', visible: (c) => c.paymentMethod === 'TT Advance', help: "Buyer's bank wire confirmation or SWIFT MT103. Upload to verify payment and UTR with AI." }
      ]
    },
    {
      id: 3, name: "Pre-Shipment", slots: [
        { key: "inspection_cert", name: "Pre-Shipment Inspection Certificate", phase: 3, required: false, visible: true, help: "Issued by SGS, Intertek, or Bureau Veritas after inspecting goods at your port." },
        { key: "phytosanitary", name: "Phytosanitary Certificate", phase: 3, required: false, visible: true, help: "Required for all plants, food crops, and agricultural products." },
        { key: "health_cert", name: "Health Certificate", phase: 3, required: false, visible: true, help: "Required for food and consumable products. Issued by food safety authority." },
        { key: "halal_cert", name: "Halal Certificate", phase: 3, required: false, visible: true, help: "Required for meat, food, and consumable products destined for Muslim markets (GCC/ASEAN)." },
        { key: "fumigation_cert", name: "Fumigation Certificate", phase: 3, required: false, visible: true, help: "Required for grains, wood, wood packaging materials." },
        { key: "coa", name: "Certificate of Analysis", phase: 3, required: false, visible: true, help: "Lab test results confirming product quality meets agreed specifications." },
        { key: "packing_list", name: "Packing List", phase: 3, required: true, visible: true, help: "Lists every package with weight and dimensions. Freight forwarder needs this." },
        { key: "shipping_instructions", name: "Shipping Instructions", phase: 3, required: true, visible: true, help: "Your formal instructions to the freight forwarder on how to handle the cargo." }
      ]
    },
    {
      id: 4, name: "Export Clearance", slots: [
        { key: "shipping_bill", name: "Shipping Bill / Export Declaration", phase: 4, required: true, visible: true, help: "Your Shipping Bill or Export Declaration is filed with customs by your licensed Customs House Agent or customs broker. Provide them with your deal data and they will file on your behalf. Upload the approved Shipping Bill confirmation here after your CHA confirms customs has cleared the export." },
        { key: "eway_bill", name: "e-Way Bill", phase: 4, required: false, visible: (c) => c.firmCountry === 'IN', help: "Required for domestic movement of goods to port within India. GST portal." }
      ]
    },
    {
      id: 5, name: "Shipment", slots: [
        { key: "bl_draft", name: "Bill of Lading Draft", phase: 5, required: true, visible: true, help: "Review this very carefully before approving. Any error causes LC rejection." },
        { key: "bill_of_lading", name: "Final Bill of Lading", phase: 5, required: true, visible: true, help: "Title document for the goods. Issued by shipping line after vessel departs." },
        { key: "vessel_certificate", name: "Vessel Eligibility / Carrier Certificate", phase: 5, required: false, visible: (c) => !['air', 'road', 'rail', 'truck'].includes((c.product?.transport_mode || 'sea').toLowerCase()), help: "Certificate issued and stamped by the ocean carrier certifying vessel seaworthiness, age, and port eligibility (demanded by Middle Eastern customs and LC clauses)." }
      ]
    },
    {
      id: 6, name: "Post-Shipment Documents", slots: [
        { key: "commercial_invoice", name: "Commercial Invoice (Final)", phase: 6, required: true, visible: true, help: "Final invoice with the actual BL number and ship date. Required for customs clearance." },
        { key: "gst_invoice", name: "GST Tax Invoice", phase: 6, required: false, visible: (c) => c.firmCountry === 'IN', help: "Required for Indian exporters for GST compliance and e-Invoice IRN." },
        { key: "coo", name: "Certificate of Origin", phase: 6, required: true, visible: true, help: "Proves where goods were produced. Required by most destination countries." },
        { key: "non_dg_declaration", name: "Non-DG Declaration", phase: 6, required: false, visible: (c) => !c.product?.is_hazardous, help: "Confirms cargo is not hazardous. Most shipping lines require this." },
        { key: "iata_dangerous_goods_dec", name: "IATA Dangerous Goods Declaration (Air DGR)", phase: 6, required: (c) => !!c.product?.is_hazardous && (c.product?.transport_mode || '').toLowerCase().includes('air'), visible: (c) => !!c.product?.is_hazardous && (c.product?.transport_mode || '').toLowerCase().includes('air'), help: "For air cargo, IATA regulations require the Dangerous Goods Declaration to be prepared and signed by an IATA-certified dangerous goods packaging specialist or authorized air cargo agent. Upload the certified red-bordered PDF here." },
        { key: "msds", name: "MSDS / Safety Data Sheet", phase: 6, required: false, visible: true, help: "Required for chemicals and hazardous materials only." },
        { key: "insurance_cert", name: "Insurance Certificate", phase: 6, required: (c) => ['CIF', 'CIP'].includes(c.incoterm), visible: true, help: "Required when you are responsible for cargo insurance under CIF or CIP incoterms." }
      ]
    },
    {
      id: 7, name: "Payment Collection", slots: [
        { key: "lc_compliance_report", name: "LC Compliance Checklist", phase: 7, required: false, visible: (c) => c.paymentMethod === 'Letter of Credit', help: "Generated when you check your documents against the LC terms." },
        { key: "bank_cover_letter", name: "Bank Cover Letter / Collection Order", phase: 7, required: (c) => ['Letter of Credit', 'DP', 'DA'].includes(c.paymentMethod), visible: (c) => c.paymentMethod !== 'TT Advance', help: "Cover letter submitted with documents to your bank for payment (LC) or collection (DP/DA under URC 522)." },
        { key: "bill_of_exchange", name: "Bill of Exchange", phase: 7, required: (c) => ['DP', 'DA'].includes(c.paymentMethod), visible: true, help: "Required for DP and DA payment terms under ICC URC 522 and some LC presentations." },
        { key: "ebrc", name: "eBRC — Bank Realisation Certificate", phase: 7, required: false, visible: (c) => c.firmCountry === 'IN', help: "Must be filed within 9 months of payment receipt. India DGFT requirement." },
        { key: "rodtep_claim", name: "RoDTEP Claim Document", phase: 7, required: false, visible: (c) => c.firmCountry === 'IN', help: "Government incentive claim for Indian exporters." },
        { key: "other", name: "Other Document", phase: 7, required: false, visible: true, help: "Any additional document required specifically for this deal." }
      ]
    }
  ];

  constructor(
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private toast: ToastService
  ) {}

  ngOnInit() {
    this.loadVault();
  }

  loadVault() {
    this.isLoading = true;
    this.api.getVaultDocuments(this.productId).pipe(
      finalize(() => {
        this.isLoading = false;
        this.cdr.detectChanges();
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
    const diffDays = Math.ceil(diffTime / (1000 * 60 * 60 * 24));
    return diffDays;
  }

  onUpload(event: any, slot: VaultSlot) {
    const file = event.target.files[0];
    if (!file) return;

    this.isUploading[slot.key] = true;
    const formData = new FormData();
    formData.append('document', file);
    formData.append('stage', slot.phase.toString());
    formData.append('doc_slot', slot.key);

    this.api.uploadProductDocument(this.productId, formData).pipe(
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
        const errorMsg = err.error?.error || 'Upload failed — file must be PDF, PNG, or JPG under 10MB';
        this.toast.error(errorMsg);
      }
    });
  }

  markVerified(slotKey: string, docId: number) {
    if (!confirm('Mark this document as verified?')) return;
    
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
      error: (err) => {
        console.error('Failed to verify', err);
        this.toast.error('Changes not saved — your connection may be interrupted');
      }
    });
  }

  openDoc(doc: ProductDocument) {
    window.open(this.api.getDocumentUrl(doc.file_path), '_blank');
  }

  bulkDownload() {
    this.isDownloadingBulk = true;
    this.api.bulkDownloadDocuments(this.productId).pipe(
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
        a.download = `Revoxim_Deal_${this.productId}_Documents_${new Date().toISOString().slice(0, 10)}.zip`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(url);
      },
      error: (err) => {
        console.error('Bulk download failed', err);
        alert('Failed to download documents. Deal might have no documents.');
      }
    });
  }

  get progressSummary() {
    let requiredTotal = 0;
    let requiredVerified = 0;

    this.phases.forEach(p => {
      p.slots.forEach(s => {
        if (this.isSlotVisible(s)) {
          const required = this.isSlotRequired(s);
          if (required) {
            requiredTotal++;
            if (this.getDocMode(s) === 'Verified') {
              requiredVerified++;
            }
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

    // Comp 1: Port of Loading
    const dealPol = this.product?.loading_port || '';
    const lcPol = this.lcCheckForm.portOfLoading || '';
    if (dealPol.trim().toLowerCase() === lcPol.trim().toLowerCase() && dealPol) {
      this.lcCheckResults.push({ name: 'Port of Loading', yourValue: dealPol, lcValue: lcPol, status: 'green', msg: 'Matches deal record' });
    } else {
      this.lcWarningCount++; // "Update your Shipping Instructions..." might be a flag. Wait, prompt says red flag.
      this.lcCriticalCount++; // Let's count it as critical.
      this.lcCheckResults.push({ name: 'Port of Loading', yourValue: dealPol, lcValue: lcPol, status: 'red', msg: `LC says '${lcPol}' but your deal says '${dealPol}'. Update your Shipping Instructions to use the exact port name stated in the LC.` });
    }

    // Comp 2: Port of Discharge
    const dealPod = this.product?.destination_port || '';
    const lcPod = this.lcCheckForm.portOfDischarge || '';
    if (dealPod.trim().toLowerCase() === lcPod.trim().toLowerCase() && dealPod) {
      this.lcCheckResults.push({ name: 'Port of Discharge', yourValue: dealPod, lcValue: lcPod, status: 'green', msg: 'Matches deal record' });
    } else {
      this.lcCriticalCount++;
      this.lcCheckResults.push({ name: 'Port of Discharge', yourValue: dealPod, lcValue: lcPod, status: 'red', msg: `LC says '${lcPod}' but your deal says '${dealPod}'. Update your Shipping Instructions to use the exact port name stated in the LC.` });
    }

    // Comp 3: Currency
    const dealCurr = this.product?.target_currency || '';
    const lcCurr = this.lcCheckForm.currency || '';
    if (dealCurr === lcCurr) {
      this.lcCheckResults.push({ name: 'Currency', yourValue: dealCurr, lcValue: lcCurr, status: 'green', msg: 'Matches deal record' });
    } else {
      this.lcCriticalCount++;
      this.lcCheckResults.push({ name: 'Currency', yourValue: dealCurr, lcValue: lcCurr, status: 'red', msg: `LC currency is ${lcCurr} but your Proforma Invoice was issued in ${dealCurr}. Contact your buyer to amend the LC or issue an amended PI.` });
    }

    // Comp 4: Amount vs Deal Value
    const targetPrice = this.product?.target_price || 0;
    const estQty = this.product?.estimated_qty || 0;
    const calcVal = targetPrice * estQty;
    const lcVal = this.lcCheckForm.amount || 0;
    if (calcVal > 0) {
      const diffPct = Math.abs((lcVal - calcVal) / calcVal);
      if (diffPct > 0.05) {
        this.lcWarningCount++;
        this.lcCheckResults.push({ name: 'Amount', yourValue: calcVal.toFixed(2), lcValue: lcVal.toFixed(2), status: 'amber', msg: `LC amount ${lcVal} differs from your calculated deal value ${calcVal.toFixed(2)}. Verify this with your buyer before shipment.` });
      } else {
        this.lcCheckResults.push({ name: 'Amount', yourValue: calcVal.toFixed(2), lcValue: lcVal.toFixed(2), status: 'green', msg: 'Within 5% tolerance' });
      }
    } else {
      this.lcCheckResults.push({ name: 'Amount', yourValue: '0.00', lcValue: lcVal.toFixed(2), status: 'amber', msg: `Cannot calculate deal value. Check unit prices.` });
    }

    // Comp 5: LC Expiry
    if (this.lcCheckForm.expiryDate) {
      const expDate = new Date(this.lcCheckForm.expiryDate);
      const diffDays = Math.ceil((expDate.getTime() - new Date().getTime()) / (1000 * 3600 * 24));
      if (diffDays < 21) {
        this.lcWarningCount++;
        this.lcCheckResults.push({ name: 'Expiry Date', yourValue: '>= 21 days needed', lcValue: `${diffDays} days left`, status: 'amber', msg: `The LC expires in ${diffDays} days on ${this.lcCheckForm.expiryDate}. You must complete shipment and present all documents to your bank before this date.` });
      } else {
        this.lcCheckResults.push({ name: 'Expiry Date', yourValue: '>= 21 days needed', lcValue: `${diffDays} days left`, status: 'green', msg: 'Sufficient time for shipment' });
      }
    }

    // Comp 6: Latest Shipment Date
    if (this.lcCheckForm.latestShipmentDate) {
      const shipDate = new Date(this.lcCheckForm.latestShipmentDate);
      const diffDays = Math.ceil((shipDate.getTime() - new Date().getTime()) / (1000 * 3600 * 24));
      if (diffDays < 14) {
        this.lcWarningCount++;
        this.lcCheckResults.push({ name: 'Latest Shipment', yourValue: '>= 14 days needed', lcValue: `${diffDays} days left`, status: 'amber', msg: `You must load and ship within ${diffDays} days. Arrange loading immediately and confirm with your freight forwarder.` });
      } else {
        this.lcCheckResults.push({ name: 'Latest Shipment', yourValue: '>= 14 days needed', lcValue: `${diffDays} days left`, status: 'green', msg: 'Sufficient time for loading' });
      }
    }

    // Comp 7: Goods Description
    const prodName = this.product?.product_name || '';
    const lcGoods = this.lcCheckForm.goodsDescription || '';
    if (lcGoods.toLowerCase().includes(prodName.toLowerCase()) && prodName) {
      this.lcCheckResults.push({ name: 'Goods Description', yourValue: prodName, lcValue: lcGoods.slice(0, 30) + '...', status: 'green', msg: 'Includes product name' });
    } else {
      this.lcWarningCount++;
      this.lcCheckResults.push({ name: 'Goods Description', yourValue: prodName, lcValue: lcGoods.slice(0, 30) + (lcGoods.length > 30 ? '...' : ''), status: 'amber', msg: `The LC goods description may not match your product name. Banks scrutinise this field very strictly. Ensure your Commercial Invoice description matches the LC exactly.` });
    }

    if (this.lcCriticalCount > 0) {
      this.lcCheckStatus = 'red';
    } else if (this.lcWarningCount > 0) {
      this.lcCheckStatus = 'amber';
    } else {
      this.lcCheckStatus = 'green';
    }

    this.saveLcComplianceReport();
  }

  saveLcComplianceReport() {
    const reportObj = {
      generatedAt: new Date().toISOString(),
      lcData: this.lcCheckForm,
      results: this.lcCheckResults,
      summary: {
        criticals: this.lcCriticalCount,
        warnings: this.lcWarningCount,
        status: this.lcCheckStatus
      }
    };
    const jsonStr = JSON.stringify(reportObj, null, 2);
    const blob = new Blob([jsonStr], { type: 'application/json' });
    const file = new File([blob], `LC_Compliance_Report_${this.lcCheckForm.lcNumber || 'Unknown'}.json`, { type: 'application/json' });

    this.isUploading['lc_compliance_report'] = true;
    const formData = new FormData();
    formData.append('document', file);
    formData.append('stage', '2');
    formData.append('doc_slot', 'lc_compliance_report');

    this.api.uploadProductDocument(this.productId, formData).subscribe({
      next: (doc) => {
        this.zone.run(() => {
          this.vaultDocs['lc_compliance_report'] = doc;
          this.isUploading['lc_compliance_report'] = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error('Failed to save LC report', err);
        this.zone.run(() => {
          this.isUploading['lc_compliance_report'] = false;
        });
      }
    });
  }
}
