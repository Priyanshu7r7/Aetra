import { Component, Input, Output, EventEmitter, OnInit, OnChanges, SimpleChanges, ChangeDetectorRef, ViewChild } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { DomSanitizer, SafeHtml } from '@angular/platform-browser';
import { SpaClauseService, SpaClauseOverride } from '../../../core/services/spa-clause.service';
import { ApiService } from '../../../core/services/api.service';
import { ToastService } from '../../../core/services/toast.service';
import { SpaClauseBlockComponent } from '../spa-clause-block/spa-clause-block.component';

import { ViewEncapsulation } from '@angular/core';
import { SpaContractPreview } from '../previews/spa-contract-preview/spa-contract-preview';
import { BillOfExchangePreview } from '../previews/bill-of-exchange-preview/bill-of-exchange-preview';
import { ShippingInstructionsPreview } from '../previews/shipping-instructions-preview/shipping-instructions-preview';
import { ShippingBillDataSheetPreview } from '../previews/shipping-bill-data-sheet-preview/shipping-bill-data-sheet-preview';
import { BankCoverLetterPreview } from '../previews/bank-cover-letter-preview/bank-cover-letter-preview';
import { CommercialInvoicePreview } from '../previews/commercial-invoice-preview/commercial-invoice-preview';
import { QuotationPreview } from '../previews/quotation-preview/quotation-preview';
import { ProformaInvoicePreview } from '../previews/proforma-invoice-preview/proforma-invoice-preview';
import { PackingListPreview } from '../previews/packing-list-preview/packing-list-preview';
import { RodtepClaimSheetPreview } from '../previews/rodtep-claim-sheet-preview/rodtep-claim-sheet-preview';
import { LcComplianceReportPreview } from '../previews/lc-compliance-report-preview/lc-compliance-report-preview';
import { CertificateOfOriginPreview } from '../previews/certificate-of-origin-preview/certificate-of-origin-preview';
import { NondgDeclarationPreview } from '../previews/nondg-declaration-preview/nondg-declaration-preview';
import { DangerousGoodsDeclarationPreview } from '../previews/dangerous-goods-declaration-preview/dangerous-goods-declaration-preview';
import { SliPreview } from '../previews/sli-preview/sli-preview';
import { SolasVgmPreview } from '../previews/solas-vgm-preview/solas-vgm-preview';
import { BeneficiaryCertificatePreview } from '../previews/beneficiary-certificate-preview/beneficiary-certificate-preview';
import { Ispm15Preview } from '../previews/ispm15-preview/ispm15-preview';
import { WeightCertificatePreview } from '../previews/weight-certificate-preview/weight-certificate-preview';
import { CocPreview } from '../previews/coc-preview/coc-preview';
import { NonAsbestosPreview } from '../previews/non-asbestos-preview/non-asbestos-preview';
import { WarehouseReleasePreview } from '../previews/warehouse-release-preview/warehouse-release-preview';
import { ShippingAdvicePreview } from '../previews/shipping-advice-preview/shipping-advice-preview';
import { RexStatementPreview } from '../previews/rex-statement-preview/rex-statement-preview';
@Component({
  selector: 'app-a4-document-preview',
  standalone: true,
  imports: [CommonModule, FormsModule, SpaContractPreview, BillOfExchangePreview, ShippingInstructionsPreview, ShippingBillDataSheetPreview, BankCoverLetterPreview, CommercialInvoicePreview, QuotationPreview, ProformaInvoicePreview, PackingListPreview, RodtepClaimSheetPreview, LcComplianceReportPreview, CertificateOfOriginPreview, NondgDeclarationPreview, DangerousGoodsDeclarationPreview, SliPreview, SolasVgmPreview, BeneficiaryCertificatePreview, Ispm15Preview, WeightCertificatePreview, CocPreview, NonAsbestosPreview, WarehouseReleasePreview, ShippingAdvicePreview, RexStatementPreview],
  templateUrl: './a4-document-preview.component.html',
  styleUrls: ['./a4-document-preview.component.css'],
  encapsulation: ViewEncapsulation.None
})
export class A4DocumentPreviewComponent implements OnInit, OnChanges {
  @Input() doc: any;
  @Input() leadId?: number;
  @Input() parsedData: any;
  @Input() bankChangedUnacked = false;
  @Input() hasPendingBankChange = false;
  @Output() close = new EventEmitter<void>();
  @Output() download = new EventEmitter<{ id: number, doc_number: string }>();
  @Output() docUpdated = new EventEmitter<any>();

  userMustFill: string[] = [];
  spaOverrides: { [key: string]: SpaClauseOverride } = {};
  additionalClauses: any[] = [];
  nextCustomClauseIndex = 1;
  isGlobalEditMode = false;
  isFieldEditMode = false;
  fieldSaveState: '' | 'saving' | 'saved' | 'error' = '';
  private savedTimer: any = null;
  @Input() isInline: boolean = false;
  @ViewChild(SpaContractPreview) spaPreview?: SpaContractPreview;

  openFirmClauseLibrary() {
    this.spaPreview?.openClauseLibrary();
  }

  addNewSpaClause() {
    this.spaPreview?.addNewCustomClause();
  }

  constructor(
    private spaClauseService: SpaClauseService,
    private cdr: ChangeDetectorRef,
    private api: ApiService,
    private toast: ToastService
  ) { }

  ngOnInit() {
    this.syncInputs(true);
  }

  ngOnChanges(changes: SimpleChanges) {
    if (changes['parsedData'] || changes['doc']) {
      this.syncInputs(Boolean(changes['doc']));
    }
  }

  private syncInputs(reloadOverrides: boolean) {
    this.userMustFill = (this.parsedData && this.parsedData.user_must_fill) ? this.parsedData.user_must_fill : [];
    if (reloadOverrides && (this.doc?.doc_type === 'SPA' || this.doc?.doc_type === 'SalesContract')) {
      this.loadOverrides();
    }
  }

  get activeLeadId(): number {
    return this.leadId || this.doc?.lead_id;
  }

  loadOverrides() {
    const activeLeadId = this.activeLeadId;
    if (!activeLeadId || !this.doc?.product_id) return;

    this.spaClauseService.getOverrides(activeLeadId, this.doc.product_id).subscribe({
      next: (data: any) => {
        const overrides = data || {};
        this.spaOverrides = {};
        this.additionalClauses = [];
        let highestCustomIndex = 0;

        Object.values(overrides).forEach((o: any) => {
          if (o.clause_key.startsWith('custom_')) {
            this.additionalClauses.push(o);
            const index = parseInt(o.clause_key.replace('custom_', ''));
            if (index > highestCustomIndex) {
              highestCustomIndex = index;
            }
          } else {
            this.spaOverrides[o.clause_key] = o;
          }
        });

        // Sort additional clauses by key so they render in consistent order
        this.additionalClauses.sort((a, b) => {
          const idA = parseInt(a.clause_key.replace('custom_', ''));
          const idB = parseInt(b.clause_key.replace('custom_', ''));
          return idA - idB;
        });

        this.nextCustomClauseIndex = highestCustomIndex + 1;
        this.cdr.detectChanges();
      },
      error: (err) => console.error('Failed to load SPA clause overrides', err)
    });
  }

  isDraft(): boolean {
    return this.doc && this.doc.status === 'draft';
  }

  get canEditFieldsInline(): boolean {
    return !this.isInline && this.isDraft();
  }

  get isInlineFieldEditableDoc(): boolean {
    const t = (this.doc?.doc_type || '').trim().toLowerCase();
    return [
      'warehouserelease', 'warehouse_release',
      'shippingadvice', 'shipping_advice', 'notice_of_shipment',
      'rexstatement', 'rex_statement',
      'nonasbestosdeclaration', 'non_asbestos_declaration',
      'asbestosfreedeclaration', 'asbestos_free_declaration', 'nad'
    ].includes(t);
  }

  toggleFieldEditMode() {
    if (this.isFieldEditMode && document.activeElement instanceof HTMLElement) {
      document.activeElement.blur();
    }
    this.isFieldEditMode = !this.isFieldEditMode;
  }

  onFieldCommit(ev: { key: string; value: any }) {
    if (!this.doc?.id || !this.canEditFieldsInline) return;
    const payload: Record<string, any> = { [ev.key]: ev.value };

    if (!this.parsedData || typeof this.parsedData !== 'object') {
      this.parsedData = {};
    }
    this.parsedData[ev.key] = ev.value;
    this.fieldSaveState = 'saving';
    if (this.savedTimer) {
      clearTimeout(this.savedTimer);
    }

    this.api.updateGeneratedDocData(this.doc.id, payload).subscribe({
      next: (updatedDoc: any) => {
        if (updatedDoc?.doc_data) {
          this.doc = { ...this.doc, ...updatedDoc };
          try {
            const serverParsed = typeof updatedDoc.doc_data === 'string'
              ? JSON.parse(updatedDoc.doc_data)
              : updatedDoc.doc_data;
            this.parsedData = { ...this.parsedData, ...serverParsed };
          } catch {
            // Keep optimistic parsedData
          }
          this.docUpdated.emit(updatedDoc);
        }
        this.fieldSaveState = 'saved';
        this.cdr.detectChanges();
        this.savedTimer = setTimeout(() => {
          this.fieldSaveState = '';
          this.cdr.detectChanges();
        }, 2200);
      },
      error: (err: any) => {
        this.fieldSaveState = 'error';
        this.toast.error(err?.error?.error || 'Failed to save inline field change');
        this.cdr.detectChanges();
      }
    });
  }

  get isCustomPreviewDoc(): boolean {
    const t = (this.doc?.doc_type || '').trim().toLowerCase();
    if (!t) return false;
    const customTypes = [
      'SalesContract', 'SPA', 'SPAContract',
      'LcComplianceReport', 'Quotation', 'ProformaInvoice',
      'PackingList', 'CertificateOfOrigin', 'CommercialInvoice',
      'ShippingBillDataSheet', 'shipping_bill_data_sheet',
      'RodtepClaimSheet', 'rodtep_claim_sheet',
      'SolasVgmDeclaration', 'solas_vgm_declaration', 'SolasVGM', 'VgmDeclaration',
      'BeneficiaryCertificate', 'beneficiary_certificate', 'BeneficiaryStatement', 'beneficiary_statement',
      'WoodPackagingDeclaration', 'wood_packaging_declaration', 'ISPM15Declaration', 'ispm15_declaration', 'PackingDeclaration', 'packing_declaration',
      'WeightCertificate', 'weight_certificate', 'WeightMeasurementCertificate', 'weight_measurement_certificate', 'WeightList', 'weight_list',
      'CertificateOfConformity', 'certificate_of_conformity', 'CoC', 'SDoC', 'SupplierDeclarationOfConformity',
      'NonAsbestosDeclaration', 'non_asbestos_declaration', 'AsbestosFreeDeclaration', 'asbestos_free_declaration', 'nad',
      'WarehouseRelease', 'warehouse_release',
      'ShippingAdvice', 'shipping_advice', 'notice_of_shipment',
      'RexStatement', 'rex_statement'
    ];
    return customTypes.some(ct => ct.toLowerCase() === t);
  }

  isLC(): boolean {
    const pm = (this.getValue('payment_method', '') + ' ' + this.getValue('payment_terms', '')).toUpperCase();
    return pm.includes('LC') || pm.includes('LETTER OF CREDIT') || pm.includes('L/C');
  }

  isFieldWaiting(key: string): boolean {
    if (!this.parsedData) return true;
    const val = this.parsedData[key];

    // Check if empty or only whitespace
    if (val === undefined || val === null || (typeof val === 'string' && val.trim() === '')) {
      return true;
    }

    // Check if in user_must_fill list
    if (this.userMustFill.includes(key)) {
      // If it's a default placeholder like "TBA" or "To be confirmed", consider it waiting
      const strVal = String(val).toUpperCase();
      return strVal === 'TBA' || strVal === 'TO BE CONFIRMED' || strVal === '0' || strVal === '0.00';
    }

    return false;
  }

  get lcChecklistChunks(): any[][] {
    const list = this.parsedData?.lc_checklist || [];
    if (list.length === 0) return [[]];

    const chunks = [];
    const chunkSize = 15;
    for (let i = 0; i < list.length; i += chunkSize) {
      chunks.push(list.slice(i, i + chunkSize));
    }
    return chunks;
  }

  get totalLcPages(): number {
    return 6 + this.lcChecklistChunks.length;
  }

  getValue(key: string, fallback: string = '—'): string {
    if (!this.parsedData) return fallback;
    let val = this.parsedData[key];
    if (val === undefined || val === null || (typeof val === 'string' && val.trim() === '')) {
      return fallback;
    }
    if (key === 'total_value' && typeof val === 'string') {
      const currency = this.parsedData['currency'] || 'USD';
      val = val.replace(new RegExp(`\\s*${currency}\\s*$`, 'i'), '').trim();
    }
    return val;
  }

  isExtraField(key: string): boolean {
    const extraFields = [
      'container_no', 'seal_no', 'bl_number', 'vessel_name',
      'voyage_no', 'freight_terms', 'port_loading', 'port_discharge',
      'gross_weight', 'net_weight', 'total_packages'
    ];
    return extraFields.includes(key);
  }

  onPrint() {
    window.print();
  }

  isGeneratingPdf = false;
  downloadStatusText = '';

  async onDownload() {
    if (!this.doc || this.isGeneratingPdf) return;
    this.isGeneratingPdf = true;
    this.downloadStatusText = 'Preparing…';
    this.cdr.detectChanges();

    // Short delay so user sees the initial state
    await new Promise(r => setTimeout(r, 300));
    this.downloadStatusText = 'Generating PDF…';
    this.cdr.detectChanges();

    this.api.downloadPDF(this.doc.id).subscribe({
      next: (blob: any) => {
        if (blob.type === 'application/json') {
          blob.text().then((text: string) => {
            this.downloadStatusText = 'Server is preparing your PDF…';
            this.cdr.detectChanges();

            // Poll for the PDF every 500ms
            const pollFn = () => {
              this.api.downloadPDF(this.doc.id).subscribe({
                next: (retryBlob: any) => {
                  if (retryBlob.type === 'application/json') {
                    // Still processing, poll again
                    setTimeout(pollFn, 500);
                  } else {
                    this.triggerBlobDownload(retryBlob);
                  }
                },
                error: () => this.onDownloadError()
              });
            };
            setTimeout(pollFn, 500);
          });
          return;
        }
        this.triggerBlobDownload(blob);
      },
      error: () => this.onDownloadError()
    });
  }

  private triggerBlobDownload(blob: Blob) {
    this.downloadStatusText = 'Downloading…';
    this.cdr.detectChanges();

    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${this.doc.doc_number || this.doc.doc_type}.pdf`;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);

    this.downloadStatusText = 'Done ✓';
    this.cdr.detectChanges();
    setTimeout(() => {
      this.isGeneratingPdf = false;
      this.downloadStatusText = '';
      this.cdr.detectChanges();
    }, 1500);
  }

  private onDownloadError() {
    this.downloadStatusText = 'Failed — try again';
    this.cdr.detectChanges();
    setTimeout(() => {
      this.isGeneratingPdf = false;
      this.downloadStatusText = '';
      this.cdr.detectChanges();
    }, 2500);
  }

  onClose() {
    this.close.emit();
  }

  toggleEditMode() {
    this.isGlobalEditMode = !this.isGlobalEditMode;
  }

  addNewCustomClause() {
    const activeLeadId = this.leadId || this.doc?.lead_id;
    if (!activeLeadId || !this.doc?.product_id) return;

    const newOverride = {
      deal_id: activeLeadId,
      product_id: this.doc.product_id,
      clause_key: `custom_${this.nextCustomClauseIndex}`,
      clause_title: 'New Additional Clause',
      content_html: '<p>Enter clause content here...</p>'
    };

    this.spaClauseService.upsertOverride(activeLeadId, this.doc.product_id, `custom_${this.nextCustomClauseIndex}`, newOverride).subscribe({
      next: () => {
        this.loadOverrides();
      },
      error: (err) => console.error('Failed to insert new custom clause', err)
    });
  }

  getImageUrl(path: string | undefined): string | null {
    if (!path) return null;
    return `http://localhost:8080/${path}`;
  }
}
