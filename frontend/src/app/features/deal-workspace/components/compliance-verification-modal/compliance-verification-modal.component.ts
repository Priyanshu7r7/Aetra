import { Component, Input, Output, EventEmitter, OnInit, ChangeDetectorRef, OnDestroy } from '@angular/core';
import { DomSanitizer, SafeResourceUrl } from '@angular/platform-browser';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { HttpClient } from '@angular/common/http';
import { ApiService } from '../../../../core/services/api.service';
import { ToastService } from '../../../../core/services/toast.service';

export interface LcComplianceRecord {
  id?: number;
  product_id?: number;
  status: string;
  overall_decision: string;
  bank_action: string;
  discrepancies_notes: string;
  commercial_invoice_data: any;
  transport_doc_data: any;
  insurance_data: any;
  origin_data: any;
}

@Component({
  selector: 'app-compliance-verification-modal',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './compliance-verification-modal.component.html',
  styleUrls: ['./compliance-verification-modal.component.css']
})
export class ComplianceVerificationModalComponent implements OnInit, OnDestroy {
  @Input() productId!: number;
  @Input() vaultDocuments: any[] = [];
  @Output() close = new EventEmitter<void>();
  @Output() saved = new EventEmitter<void>();

  activeTab: 'commercial' | 'transport' | 'insurance' | 'origin' | 'conclusion' = 'commercial';
  selectedDocUrl: SafeResourceUrl | null = null;
  private currentObjectUrl: string | null = null;
  selectedDocName: string = '';
  selectedDoc: any = null;

  record: LcComplianceRecord = {
    status: 'pending',
    overall_decision: '',
    bank_action: '',
    discrepancies_notes: '',
    commercial_invoice_data: {},
    transport_doc_data: {},
    insurance_data: {},
    origin_data: {}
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
    if (this.vaultDocuments.length > 0) {
      this.selectDocument(this.vaultDocuments[0]);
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
    this.selectedDocName = doc.original_filename;
    
    this.revokeCurrentUrl();
    this.selectedDocUrl = null;
    
    if (doc.type === 'generated') {
      this.apiService.downloadPDF(doc.id).subscribe({
        next: (blob: Blob) => {
          this.currentObjectUrl = URL.createObjectURL(blob);
          this.selectedDocUrl = this.sanitizer.bypassSecurityTrustResourceUrl(this.currentObjectUrl);
          this.cdr.detectChanges();
        },
        error: (err) => {
          console.error('Failed to load generated PDF', err);
        }
      });
    } else {
      const url = encodeURI(`${this.apiService.getBaseUrl()}/${doc.file_path}`);
      this.selectedDocUrl = this.sanitizer.bypassSecurityTrustResourceUrl(url);
    }
  }

  setField(section: 'commercial' | 'transport' | 'insurance' | 'origin', key: string, status: string, note: string = '') {
    let dataObj = this.record.commercial_invoice_data;
    if (section === 'transport') dataObj = this.record.transport_doc_data;
    if (section === 'insurance') dataObj = this.record.insurance_data;
    if (section === 'origin') dataObj = this.record.origin_data;

    if (!dataObj[key]) dataObj[key] = {};
    dataObj[key].status = status;
    if (note !== undefined) {
       dataObj[key].note = note;
    }
  }

  getField(section: 'commercial' | 'transport' | 'insurance' | 'origin', key: string): any {
    let dataObj = this.record.commercial_invoice_data;
    if (section === 'transport') dataObj = this.record.transport_doc_data;
    if (section === 'insurance') dataObj = this.record.insurance_data;
    if (section === 'origin') dataObj = this.record.origin_data;
    
    return dataObj[key] || { status: '', note: '' };
  }
}
