import { Component, Input, Output, EventEmitter, OnInit, OnChanges, SimpleChanges, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ApiService } from '../../../../core/services/api.service';
import { ToastService } from '../../../../core/services/toast.service';
import { catchError, of } from 'rxjs';
import { ShipLoaderComponent } from '../../../../shared/components/ship-loader/ship-loader.component';
import { TRADE_COUNTRIES } from '../../../../features/contacts/contacts.component';
import { NormalizeInputDirective } from '../../../../shared/directives/normalize-input.directive';
import { getTradeFieldNormalizeMode, NormalizeInputMode, normalizeByMode } from '../../../../core/utils/text-normalize.util';

@Component({
  selector: 'app-document-readiness-modal',
  standalone: true,
  imports: [CommonModule, FormsModule, ShipLoaderComponent, NormalizeInputDirective],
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
  @Input() shipmentId: number | null = null;
  
  @Output() close = new EventEmitter<void>();
  @Output() proceed = new EventEmitter<void>();
  @Output() jumpToSection = new EventEmitter<string>();
  @Output() fieldSaved = new EventEmitter<void>();

  loading = true;
  report: any = null;
  readonly COUNTRY_OPTIONS = TRADE_COUNTRIES.map(c => ({ label: `${c.flag} ${c.name}`, value: c.code }));

  readonly PAYMENT_METHODS = [
    { key: 'TT Advance',         label: 'TT Advance' },
    { key: 'Letter of Credit',   label: 'Letter of Credit' },
    { key: 'DP',                 label: 'DP' },
    { key: 'DA',                 label: 'DA' },
  ];

  constructor(
    private api: ApiService, 
    private toast: ToastService,
    private cdr: ChangeDetectorRef
  ) {}

  ngOnInit() {
    this.checkReadiness();
  }

  ngOnChanges(changes: SimpleChanges) {
    if ((changes['docType'] && !changes['docType'].isFirstChange()) ||
        (changes['shipmentId'] && !changes['shipmentId'].isFirstChange())) {
      this.checkReadiness();
    }
  }

  checkReadiness() {
    this.loading = true;
    this.report = null;
    this.cdr.detectChanges();
    
    this.api.getDocumentReadiness(this.productId, this.docType, this.shipmentId).pipe(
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

      // Initialize inline editing state for missing recommended fields
      recommended.forEach((field: any) => {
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

      const filled: any[] = this.report?.filled_fields ?? [];
      filled.forEach((field: any) => {
        field.isEditing = false;
        field.inlineValue = field.value || '';
        field.saving = false;
        field.saved = false;
      });
      this.report.filled_fields = filled;

      // Always unset loading
      this.loading = false;

      // Show modal UI even if perfectly ready (as requested by user)
      /*
      if (critical.length === 0 && recommended.length === 0) {
        this.proceed.emit();
      }
      */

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

  getFieldNormalizeMode(key: string): NormalizeInputMode {
    return getTradeFieldNormalizeMode(key);
  }

  openInlineEditor(field: any) {
    field.isEditing = true;
    if (!field.inlineValue && field.value) {
       field.inlineValue = field.value;
    }
    if ((field.field_key === 'destination_country' || field.field_key === 'origin_country') && field.inlineValue) {
      const valLower = String(field.inlineValue).trim().toLowerCase();
      const matched = TRADE_COUNTRIES.find(c => c.code.toLowerCase() === valLower || c.name.toLowerCase() === valLower);
      if (matched) {
        field.inlineValue = matched.code;
      }
    }
  }

  cancelInlineEditor(field: any) {
    field.isEditing = false;
    field.inlineValue = field.value || '';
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
      if (!isNumeric && typeof field.inlineValue === 'string') {
        const mode = this.getFieldNormalizeMode(field.field_key);
        if (mode !== 'none') {
          field.inlineValue = normalizeByMode(field.inlineValue, mode);
        }
      }
      payload[field.field_key] = isNumeric ? Number(field.inlineValue) : field.inlineValue;
      
      // Some field keys might need mapping, e.g. buyer_name -> contact_name, buyer_address -> buyer_address
      if (field.field_key === 'buyer_name') payload = { contact_name: field.inlineValue };
      if (field.field_key === 'seller_name') payload = { company_name: field.inlineValue };
      if (field.field_key === 'seller_address') payload = { company_address: field.inlineValue };
      if (field.field_key === 'currency') payload = { target_currency: field.inlineValue };
      if (field.field_key === 'quote_validity') payload = { validity_period: field.inlineValue };
      if (field.field_key === 'quantity') {
        if (this.shipmentId) {
          payload = { shipment_qty: Number(field.inlineValue) };
        } else {
          payload = { estimated_qty: Number(field.inlineValue) };
        }
      }
      if (field.field_key === 'port_of_loading') payload = { loading_port: field.inlineValue };
      if (field.field_key === 'port_of_destination') payload = { destination_port: field.inlineValue };
      if (field.field_key === 'port_of_discharge' && !this.shipmentId) {
        payload = { destination_port: field.inlineValue };
      }
      
      // Special handling for LC Compliance Record
      if (field.field_key === 'lc_compliance_record') {
        payload = { status: field.inlineValue };
      }
      if (field.field_key === 'is_hazardous') {
        const upper = String(field.inlineValue).trim().toUpperCase();
        payload = { is_hazardous: upper === 'YES' || upper === 'TRUE' || upper === '1' };
      }
    }

    field.saving = true;
    let updateObs;

    if (field.field_key === 'lc_compliance_record') {
      updateObs = this.api.updateLcCompliance(this.productId, payload);
    } else if (field.source === 'shipment' || (field.field_key === 'quantity' && this.shipmentId)) {
      if (this.shipmentId) {
        updateObs = this.api.updateProductShipment(this.leadId, this.productId, this.shipmentId, payload);
      } else {
        const updatedProduct = { ...this.product, ...payload };
        if (!updatedProduct.product_name || updatedProduct.product_name.trim() === '') {
          updatedProduct.product_name = 'Export Deal';
        }
        updateObs = this.api.updateLeadProduct(this.productId, updatedProduct);
      }
    } else if (field.source === 'deal' || field.source === 'system') {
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
      const updatedProduct = { ...this.product, ...payload };
      if (!updatedProduct.product_name || updatedProduct.product_name.trim() === '') {
        updatedProduct.product_name = 'Export Deal';
      }
      updateObs = this.api.updateLeadProduct(this.productId, updatedProduct);
    }

    updateObs.subscribe({
      next: () => {
        field.saving = false;
        field.saved = true;
        field.isEditing = false;
        
        if (field.is_combined_price) {
          field.value = `${field.inlineValue} ${field.currencyValue}`;
        } else {
          field.value = field.inlineValue;
        }
        
        if (field.field_key === 'lc_compliance_record' && this.product) {
           if (!this.product.lc_compliance_record) this.product.lc_compliance_record = {} as any;
           this.product.lc_compliance_record.status = payload['status'];
        } else if ((field.source === 'deal' || field.source === 'system') && this.product) {
           Object.assign(this.product, payload);
        } else if (field.source === 'shipment' && this.product) {
           if (payload['port_of_discharge']) this.product.destination_port = payload['port_of_discharge'];
           if (payload['port_of_loading']) this.product.loading_port = payload['port_of_loading'];
        } else if (field.source === 'lead' && this.lead) {
           Object.assign(this.lead, payload);
        } else if (field.source === 'firm_profile' && this.firmProfile) {
           Object.assign(this.firmProfile, payload);
        }

        this.fieldSaved.emit();
        this.toast.success(`${field.field_label} saved successfully.`);
        this.checkReadiness();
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
      this.report.readiness_score = 100;
      this.toast.success('All critical fields saved! Document is ready to generate.');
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
