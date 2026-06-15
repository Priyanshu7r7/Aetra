import { Component, Input, Output, EventEmitter, OnInit, OnChanges, SimpleChanges, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ApiService } from '../../../../core/services/api.service';
import { ToastService } from '../../../../core/services/toast.service';
import { catchError, of } from 'rxjs';
import { ShipLoaderComponent } from '../../../../shared/components/ship-loader/ship-loader.component';

@Component({
  selector: 'app-document-readiness-modal',
  standalone: true,
  imports: [CommonModule, FormsModule, ShipLoaderComponent],
  templateUrl: './document-readiness-modal.component.html',
  styleUrls: ['./document-readiness-modal.component.scss']
})
export class DocumentReadinessModalComponent implements OnInit, OnChanges {
  @Input() docType!: string;
  @Input() docLabel!: string;
  @Input() productId!: number;
  @Input() product: any;
  @Input() leadId!: number;
  @Input() lead: any;
  @Input() firmProfile: any;
  
  @Output() close = new EventEmitter<void>();
  @Output() proceed = new EventEmitter<void>();
  @Output() jumpToSection = new EventEmitter<string>();

  loading = true;
  report: any = null;

  constructor(
    private api: ApiService, 
    private toast: ToastService,
    private cdr: ChangeDetectorRef
  ) {}

  ngOnInit() {
    this.checkReadiness();
  }

  ngOnChanges(changes: SimpleChanges) {
    if (changes['docType'] && !changes['docType'].isFirstChange()) {
      this.checkReadiness();
    }
  }

  checkReadiness() {
    this.loading = true;
    this.report = null;
    this.cdr.detectChanges();
    
    this.api.getDocumentReadiness(this.productId, this.docType).pipe(
      catchError(err => {
        console.error('[DocumentReadiness] API error:', err);
        this.loading = false;
        this.toast.error('Failed to check document readiness.');
        this.close.emit();
        this.cdr.detectChanges();
        return of(null);
      })
    ).subscribe(res => {
      if (!res) return; // error was already handled in catchError

      this.report = res;

      const critical: any[] = this.report?.missing_critical ?? [];
      const recommended: any[] = this.report?.missing_recommended ?? [];

      // Initialize inline editing state for missing critical fields
      critical.forEach((field: any) => {
        field.isEditing = false;
        field.inlineValue = '';
        field.saving = false;
        field.saved = false;
      });

      // Combine target_price and currency if both are present
      const tpIndex = critical.findIndex(f => f.field_key === 'target_price');
      const currIndex = critical.findIndex(f => f.field_key === 'currency');

      if (tpIndex !== -1 && currIndex !== -1) {
        critical[tpIndex].is_combined_price = true;
        critical[tpIndex].field_label = 'Target Price & Currency';
        critical[tpIndex].currencyValue = '';
        // Remove currency from the array so it's not rendered twice
        critical.splice(currIndex, 1);
      }

      this.report.missing_critical = critical;

      // Always unset loading
      this.loading = false;

      // Skip modal UI if perfectly ready — proceed directly
      if (critical.length === 0 && recommended.length === 0) {
        this.proceed.emit();
      }

      this.cdr.detectChanges();
    });
  }

  getScoreColorClass(): string {
    if (!this.report) return 'ring-gray';
    if (this.report.readiness_score < 50) return 'ring-red';
    if (this.report.readiness_score < 80) return 'ring-amber';
    return 'ring-green';
  }

  getFieldType(key: string): string {
    const numberFields = ['target_price', 'quantity', 'gross_weight', 'net_weight', 'total_packages', 'cbm'];
    if (numberFields.includes(key)) return 'number';
    return 'text';
  }

  openInlineEditor(field: any) {
    field.isEditing = true;
  }

  cancelInlineEditor(field: any) {
    field.isEditing = false;
    field.inlineValue = '';
    if (field.is_combined_price) field.currencyValue = '';
  }

  saveField(field: any) {
    let payload: any = {};

    if (field.is_combined_price) {
      if ((!field.inlineValue && field.inlineValue !== 0) || !field.currencyValue) return;
      payload['target_price'] = Number(field.inlineValue);
      payload['target_currency'] = field.currencyValue;
    } else {
      if (!field.inlineValue && field.inlineValue !== 0) return;

      // Cast numeric fields to numbers to avoid Go's "cannot unmarshal string into float64" error
      const isNumeric = this.getFieldType(field.field_key) === 'number';
      payload[field.field_key] = isNumeric ? Number(field.inlineValue) : field.inlineValue;
      
      // Some field keys might need mapping, e.g. buyer_name -> contact_name, buyer_address -> buyer_address
      if (field.field_key === 'buyer_name') payload = { contact_name: field.inlineValue };
      if (field.field_key === 'seller_name') payload = { company_name: field.inlineValue };
      if (field.field_key === 'seller_address') payload = { company_address: field.inlineValue };
      if (field.field_key === 'currency') payload = { target_currency: field.inlineValue };
    }

    field.saving = true;
    let updateObs;

    if (field.source === 'deal') {
      const updatedProduct = { ...this.product, ...payload };
      if (!updatedProduct.product_name || updatedProduct.product_name.trim() === '') {
        updatedProduct.product_name = 'Export Deal'; // Safety fallback for corrupted data or missing @Input
      }
      updateObs = this.api.updateLeadProduct(this.productId, updatedProduct);
    } else if (field.source === 'lead') {
      const updatedLead = { ...this.lead, ...payload };
      updateObs = this.api.updateLead(this.leadId, updatedLead);
    } else if (field.source === 'firm_profile') {
      const updatedFirm = { ...this.firmProfile, ...payload };
      updateObs = this.api.saveFirmProfile(updatedFirm);
    } else {
      field.saving = false;
      return;
    }

    updateObs.subscribe({
      next: () => {
        field.saving = false;
        field.saved = true;
        field.isEditing = false;
        
        if (field.source === 'deal' && this.product) {
           Object.assign(this.product, payload);
        } else if (field.source === 'lead' && this.lead) {
           Object.assign(this.lead, payload);
        } else if (field.source === 'firm_profile' && this.firmProfile) {
           Object.assign(this.firmProfile, payload);
        }

        this.checkAllCriticalFilled();
        this.cdr.detectChanges();
      },
      error: (err) => {
        field.saving = false;
        console.error('Save field error:', err);
        const errMsg = err.error && err.error.error ? err.error.error : err.message;
        this.toast.error('Failed to save field: ' + errMsg);
        this.cdr.detectChanges();
      }
    });
  }

  checkAllCriticalFilled() {
    const allSaved = this.report.missing_critical.every((f: any) => f.saved);
    if (allSaved) {
      // Unlock generate button immediately without closing
      this.report.missing_critical = [];
      // If there are no recommended, we could just proceed, but we'll let the user click the unlocked button.
    }
  }

  handleFillMissing(field?: any) {
    if (field && field.navigate_to) {
      this.jumpToSection.emit(field.navigate_to);
    } else {
      // General jump
      this.jumpToSection.emit('deal-overview');
    }
    this.close.emit();
  }

  handleProceed() {
    this.proceed.emit();
  }
}
