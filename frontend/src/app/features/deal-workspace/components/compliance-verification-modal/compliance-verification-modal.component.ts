import { Component, Input, Output, EventEmitter, OnInit, ChangeDetectorRef, OnDestroy } from '@angular/core';
import { DomSanitizer, SafeResourceUrl } from '@angular/platform-browser';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ApiService } from '../../../../core/services/api.service';
import { ToastService } from '../../../../core/services/toast.service';
import { A4DocumentPreviewComponent } from '../../../../shared/components/a4-document-preview/a4-document-preview.component';
import { NormalizeInputDirective } from '../../../../shared/directives/normalize-input.directive';
import { cleanSingleLine, normalizeCodeUpper, normalizeEntityTitle, normalizeSmartTitle } from '../../../../core/utils/text-normalize.util';

export interface LcComplianceRecord {
  id?: number;
  product_id?: number;
  status: string;
  overall_decision: string;
  bank_action: string;
  discrepancies_notes: string;
  
  lc_number: string;
  issuing_bank: string;
  lc_expiry_date: string;
  lc_expiry_place: string;
  presentation_date: string;
  latest_shipment_date: string;
  partial_shipment_permitted: string;
  transhipment_permitted: string;

  commercial_invoice_data: any;
  ci_notes: string;
  transport_doc_data: any;
  td_notes: string;
  insurance_data: any;
  ins_notes: string;
  origin_data: any;
  co_notes: string;
  packing_list_data: any;
  pl_notes: string;
  draft_data: any;
  draft_notes: string;
}

@Component({
  selector: 'app-compliance-verification-modal',
  standalone: true,
  imports: [CommonModule, FormsModule, A4DocumentPreviewComponent, NormalizeInputDirective],
  templateUrl: './compliance-verification-modal.component.html',
  styleUrls: ['./compliance-verification-modal.component.css']
})
export class ComplianceVerificationModalComponent implements OnInit, OnDestroy {
  @Input() productId!: number;
  @Input() documentList: any[] = [];
  @Input() vaultDocuments: any[] = [];
  @Output() close = new EventEmitter<void>();
  @Output() saved = new EventEmitter<void>();
  @Output() complianceSaved = new EventEmitter<LcComplianceRecord>();

  activeTab: 'commercial' | 'transport' | 'insurance' | 'origin' | 'packing_list' | 'draft' | 'lc_details' | 'conclusion' = 'lc_details';
  selectedDocUrl: SafeResourceUrl | null = null;
  selectedDocBlob: Blob | null = null;
  currentObjectUrl: string | null = null;
  selectedDocName: string = '';
  selectedDoc: any = null;
  isDocLoading: boolean = false;
  docLoadError: string | null = null;

  get filteredVaultDocuments(): any[] {
    if (!this.vaultDocuments) return [];
    
    const latestDocsMap = new Map<string, any>();
    const latestUploadedDocsMap = new Map<string, any>();

    this.vaultDocuments.forEach(doc => {
      if (doc.type === 'generated' || doc.doc_type) {
        if (doc.status === 'superseded' || doc.status === 'void') return;

        const docType = doc.doc_type;
        const currentVersion = doc.version || 1;

        if (!latestDocsMap.has(docType)) {
          latestDocsMap.set(docType, doc);
        } else {
          const existing = latestDocsMap.get(docType);
          const existingVersion = existing.version || 1;
          
          if (doc.status === 'finalized' && existing.status !== 'finalized') {
             latestDocsMap.set(docType, doc);
          } else if (currentVersion > existingVersion && (existing.status !== 'finalized' || doc.status === 'finalized')) {
             latestDocsMap.set(docType, doc);
          }
        }
      } else {
        const key = doc.doc_slot || doc.name || 'Unknown Upload';
        if (!latestUploadedDocsMap.has(key)) {
          latestUploadedDocsMap.set(key, doc);
        } else {
          const existing = latestUploadedDocsMap.get(key);
          if (doc.id > existing.id) {
             latestUploadedDocsMap.set(key, doc);
          }
        }
      }
    });

    return [...Array.from(latestDocsMap.values()), ...Array.from(latestUploadedDocsMap.values())];
  }

  record: LcComplianceRecord = {
    status: 'pending',
    overall_decision: 'COMPLIANT',
    bank_action: 'proceed_with_presentation',
    discrepancies_notes: '',
    
    lc_number: '',
    issuing_bank: '',
    lc_expiry_date: '',
    lc_expiry_place: '',
    presentation_date: '',
    latest_shipment_date: '',
    partial_shipment_permitted: 'allowed',
    transhipment_permitted: 'not_allowed',

    commercial_invoice_data: {
      issued_by_beneficiary: { status: 'na', note: '' },
      made_to_applicant: { status: 'na', note: '' },
      currency_matches: { status: 'na', note: '' },
      description_matches: { status: 'na', note: '' },
      value_not_exceed: { status: 'na', note: '' },
      no_overshipment: { status: 'na', note: '' }
    },
    ci_notes: '',
    transport_doc_data: {
      clean_on_board: { status: 'na', note: '' },
      ports_correct: { status: 'na', note: '' },
      signed_properly: { status: 'na', note: '' },
      shipped_on_board: { status: 'na', note: '' },
      consignee_correct: { status: 'na', note: '' },
      presented_within_21_days: { status: 'na', note: '' },
      all_originals_presented: { status: 'na', note: '' }
    },
    td_notes: '',
    insurance_data: {
      issued_by_insurance_co: { status: 'na', note: '' },
      date_not_later_than_shipment: { status: 'na', note: '' },
      coverage_110: { status: 'na', note: '' }
    },
    ins_notes: '',
    origin_data: {
      issued_by_correct_entity: { status: 'na', note: '' },
      consignor_matches: { status: 'na', note: '' },
      origin_matches: { status: 'na', note: '' },
      description_not_conflict: { status: 'na', note: '' },
      fta_eur1_rex: { status: 'na', note: '' },
      fta_form_a: { status: 'na', note: '' },
      fta_asean_form_d: { status: 'na', note: '' }
    },
    co_notes: '',
    packing_list_data: {
      issued_by_beneficiary: { status: 'na', note: '' },
      marks_numbers_match: { status: 'na', note: '' },
      weight_consistent: { status: 'na', note: '' },
      packages_match: { status: 'na', note: '' }
    },
    pl_notes: '',
    draft_data: {
      drawn_on_correct_bank: { status: 'na', note: '' },
      tenor_correct: { status: 'na', note: '' },
      amount_matches_invoice: { status: 'na', note: '' },
      signed_by_beneficiary: { status: 'na', note: '' }
    },
    draft_notes: ''
  };

  isLoading: boolean = false;
  isSaving: boolean = false;

  constructor(
    private apiService: ApiService, 
    private cdr: ChangeDetectorRef, 
    private sanitizer: DomSanitizer,
    private toast: ToastService
  ) {}

  ngOnInit() {
    this.fetchRecord();
    const docs = this.filteredVaultDocuments;
    if (docs && docs.length > 0) {
      this.selectDocument(docs[0]);
    }
  }

  ngOnDestroy() {
    this.revokeCurrentUrl();
  }

  fetchRecord() {
    this.isLoading = true;
    this.apiService.getLcCompliance(this.productId).subscribe({
      next: (data) => {
        this.record = data;
        // Ensure objects exist
        if (!this.record.commercial_invoice_data) this.record.commercial_invoice_data = {};
        if (!this.record.transport_doc_data) this.record.transport_doc_data = {};
        if (!this.record.insurance_data) this.record.insurance_data = {};
        if (!this.record.origin_data) this.record.origin_data = {};
        if (!this.record.packing_list_data) this.record.packing_list_data = {};
        if (!this.record.draft_data) this.record.draft_data = {};
        this.isLoading = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Failed to fetch compliance record', err);
        this.isLoading = false;
        this.cdr.detectChanges();
      }
    });
  }

  saveRecord(submitFinal: boolean = false) {
    this.isSaving = true;
    this.record.lc_number = cleanSingleLine(normalizeCodeUpper(this.record.lc_number));
    this.record.issuing_bank = normalizeEntityTitle(this.record.issuing_bank);
    this.record.lc_expiry_place = normalizeSmartTitle(this.record.lc_expiry_place);
    if (submitFinal) {
      this.record.status = 'completed';
    }

    this.apiService.updateLcCompliance(this.productId, this.record).subscribe({
      next: () => {
        this.isSaving = false;
        this.saved.emit();
        if (submitFinal) {
          this.toast.success('Verification signed and locked successfully');
          this.close.emit();
        } else {
          this.toast.success('Draft saved successfully');
        }
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Failed to save compliance record', err);
        this.isSaving = false;
        if (submitFinal) {
          this.record.status = 'pending'; // revert status if failed
          this.toast.error('Failed to lock verification');
        } else {
          this.toast.error('Failed to save draft');
        }
        this.cdr.detectChanges();
      }
    });
  }

  private revokeCurrentUrl() {
    if (this.currentObjectUrl) {
      URL.revokeObjectURL(this.currentObjectUrl);
      this.currentObjectUrl = null;
    }
  }

  selectDocument(doc: any) {
    if (!doc) return;
    this.selectedDoc = doc;
    this.selectedDocName = doc.original_filename || doc.name || 'Document';
    
    this.revokeCurrentUrl();
    this.selectedDocUrl = null;
    this.selectedDocBlob = null;
    this.isDocLoading = true;
    this.docLoadError = null;
    this.cdr.detectChanges();

    console.log('[Gatekeeper] selectDocument called:', doc);

    if (doc.type === 'generated') {
      console.log('[Gatekeeper] Using Angular Preview for generated document, id:', doc.id);
      this.isDocLoading = false;
      this.cdr.detectChanges();
    } else {
      console.log('[Gatekeeper] Downloading uploaded file, path:', doc.file_path);
      this.apiService.downloadUploadedFile(doc.file_path).subscribe({
        next: (blob: Blob) => {
          console.log('[Gatekeeper] Uploaded file blob received, size:', blob.size, 'type:', blob.type);
          this.selectedDocBlob = blob;
          const pdfBlob = new Blob([blob], { type: 'application/pdf' });
          this.currentObjectUrl = URL.createObjectURL(pdfBlob);
          console.log('[Gatekeeper] ObjectURL created:', this.currentObjectUrl);
          this.selectedDocUrl = this.sanitizer.bypassSecurityTrustResourceUrl(this.currentObjectUrl);
          this.isDocLoading = false;
          this.cdr.detectChanges();
        },
        error: (err) => {
          console.error('[Gatekeeper] Failed to load uploaded document', err);
          this.isDocLoading = false;
          this.docLoadError = `Could not fetch document (HTTP ${err.status || 'unknown'}). File may be missing.`;
          this.cdr.detectChanges();
        }
      });
    }
  }

  getParsedData(doc: any): any {
    if (!doc) return {};
    const data = doc.doc_data || doc.snapshot_data;
    if (!data) return {};
    try {
      return JSON.parse(data);
    } catch (e) {
      return {};
    }
  }

  setField(section: 'commercial' | 'transport' | 'insurance' | 'origin' | 'packing_list' | 'draft', key: string, status: string, note: string = '') {
    let dataObj = this.record.commercial_invoice_data;
    if (section === 'transport') dataObj = this.record.transport_doc_data;
    if (section === 'insurance') dataObj = this.record.insurance_data;
    if (section === 'origin') dataObj = this.record.origin_data;
    if (section === 'packing_list') dataObj = this.record.packing_list_data;
    if (section === 'draft') dataObj = this.record.draft_data;

    if (!dataObj[key]) dataObj[key] = {};
    dataObj[key].status = status;
    if (note !== undefined) {
       dataObj[key].note = note;
    }
  }

  getField(section: 'commercial' | 'transport' | 'insurance' | 'origin' | 'packing_list' | 'draft', key: string): any {
    let dataObj = this.record.commercial_invoice_data;
    if (section === 'transport') dataObj = this.record.transport_doc_data;
    if (section === 'insurance') dataObj = this.record.insurance_data;
    if (section === 'origin') dataObj = this.record.origin_data;
    if (section === 'packing_list') dataObj = this.record.packing_list_data;
    if (section === 'draft') dataObj = this.record.draft_data;
    
    return dataObj[key] || { status: '', note: '' };
  }
}
