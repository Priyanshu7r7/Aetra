import {
  Component,
  EventEmitter,
  Input,
  OnChanges,
  Output,
  SimpleChanges,
  ChangeDetectorRef,
} from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { PremiumCountrySelectComponent } from '../../../../shared/components/premium-country-select/premium-country-select.component';
import { CustomSelectComponent } from '../../../../shared/components/custom-select/custom-select';
import { HelpTooltipComponent } from '../../../../shared/components/help-tooltip/help-tooltip.component';
import { UniversalFormComponent } from '../../../../shared/components/universal-form/universal-form.component';
import { ApiService } from '../../../../core/services/api.service';
import { finalize } from 'rxjs/operators';

/** Draft state shared between wizard and parent (for persistence on close/reopen). */
export interface AddDealDraft {
  // Step 1
  product_name: string;
  category: string;
  sub_category: string;
  specifications: string;
  hs_code: string;
  // Step 2
  origin_country: string;
  destination_country: string;
  buyer_address: string;
  loading_port: string;
  destination_port: string;
  incoterm: string;
  incoterm_auto: boolean;
  packaging_type: string;
  // Step 3
  estimated_qty: number | '';
  estimated_qty_unit: string;
  target_price: number | '';
  target_currency: string;
  estimated_unit_cost: number | '';
  unit_cost_currency: string;
  validity_period: string;
  payment_method: string;
}

export function blankDraft(): AddDealDraft {
  return {
    product_name: '', category: '', sub_category: '', specifications: '', hs_code: '',
    origin_country: '', destination_country: '', buyer_address: '', loading_port: '',
    destination_port: '', incoterm: '', incoterm_auto: false, packaging_type: '',
    estimated_qty: '', estimated_qty_unit: 'MT',
    target_price: '', target_currency: 'USD',
    estimated_unit_cost: '', unit_cost_currency: 'USD',
    validity_period: '', payment_method: '',
  };
}

const INCOTERM_SUGGESTIONS: Record<string, string> = {
  'Energy':           'CIF',
  'Agri Products':    'FOB',
  'Metals & Minerals':'CFR',
  'Chemicals':        'CIF',
  'Textiles':         'FOB',
};

@Component({
  selector: 'app-add-deal-wizard',
  standalone: true,
  imports: [CommonModule, FormsModule, PremiumCountrySelectComponent, CustomSelectComponent, HelpTooltipComponent, UniversalFormComponent],
  templateUrl: './add-deal-wizard.component.html',
  styleUrls: ['./add-deal-wizard.css'],
})
export class AddDealWizardComponent implements OnChanges {
  @Input() leadId!: number;
  @Input() firmProfile: any = null;
  /** Shared draft — lives in parent so it survives *ngIf destroy/create cycles. */
  @Input() draft!: AddDealDraft;
  @Output() close = new EventEmitter<void>();
  @Output() created = new EventEmitter<any>();

  currentStep: 1 | 2 | 3 | 4 = 1;
  step1Error = '';
  step2Error = '';
  step3Error = '';
  submitError = '';
  isSubmitting = false;

  productSchema: any = null;
  categoryData: any = {};
  isLoadingSchema = false;

  readonly INCOTERM_OPTIONS = ['FAS','FOB','CFR','CIF','EXW','FCA','CPT','CIP','DAP','DPU','DDP'];
  readonly QTY_UNITS = ['MT', 'KG', 'Liters', 'Barrels', 'Tonnes', 'Units'];
  readonly CURRENCIES = ['USD','EUR','GBP','AED','INR','CNY','AUD','CAD','SGD','JPY','CHF','ZAR','BRL','NGN','KES','MYR','THB','IDR','PKR','BDT'];
  readonly PAYMENT_METHODS = [
    { key: 'TT Advance',         label: 'TT Advance',         desc: 'Buyer wires payment before or on shipment' },
    { key: 'Letter of Credit',   label: 'Letter of Credit',   desc: "Buyer's bank guarantees payment" },
    { key: 'DP',                 label: 'DP',                 desc: 'Paid when buyer accepts documents at bank' },
    { key: 'DA',                 label: 'DA',                 desc: 'Buyer pays on agreed future date' },
  ];
  readonly CATEGORIES: Record<string, string[]> = {
    'Agri Products':    ['Grains', 'Sugar', 'Oil Seeds', 'Spices', 'Fruits', 'Vegetables', 'Dairy'],
    'Chemicals':        ['Industrial Chemicals', 'Fertilizers', 'Polymers', 'Dyes & Pigments'],
    'Metals & Minerals':['Iron & Steel', 'Copper', 'Coal', 'Precious Metals', 'Ores'],
    'Textiles':         ['Cotton', 'Fabrics', 'Garments', 'Yarn'],
    'Machinery':        ['Industrial Machinery', 'Spare Parts', 'Electrical Equipment', 'Vehicles'],
    'Energy':           ['Crude Oil', 'Natural Gas', 'Refined Petroleum'],
    'Other':            [],
  };
  readonly CATEGORY_OPTIONS = Object.keys(this.CATEGORIES);

  get subCategoryOptions(): string[] {
    return this.CATEGORIES[this.draft.category] || [];
  }

  constructor(
    private api: ApiService,
    private router: Router,
    private cdr: ChangeDetectorRef,
  ) {}

  /** When firm profile arrives, pre-fill defaults that haven't been set by the user. */
  ngOnChanges(changes: SimpleChanges): void {
    if (changes['firmProfile'] && this.firmProfile) {
      if (!this.draft.origin_country && this.firmProfile.firm_country) {
        this.draft.origin_country = this.firmProfile.firm_country;
      }
      if (!this.draft.loading_port && this.firmProfile.default_loading_port) {
        this.draft.loading_port = this.firmProfile.default_loading_port;
      }
      if (!this.draft.target_currency && this.firmProfile.default_currency) {
        this.draft.target_currency = this.firmProfile.default_currency;
      }
    }
  }

  // ── Step 1 handlers ─────────────────────────────────────────────────────────

  onCategoryChange(): void {
    this.draft.sub_category = '';
    const suggestion = INCOTERM_SUGGESTIONS[this.draft.category];
    if (suggestion) {
      this.draft.incoterm = suggestion;
      this.draft.incoterm_auto = true;
    } else {
      this.draft.incoterm_auto = false;
    }
  }

  onHsCodeChange(hsCode: string): void {
    this.draft.hs_code = hsCode;
    this.loadSchema();
  }

  onDestinationCountryChange(country: string): void {
    this.draft.destination_country = country;
    this.loadSchema();
  }

  loadSchema(): void {
    const hsCode = this.draft.hs_code;
    const destination = this.draft.destination_country;
    
    if (hsCode && hsCode.length >= 4) {
      this.isLoadingSchema = true;
      this.api.getProductSchema(hsCode, destination).subscribe({
        next: (res) => {
          this.productSchema = res.ui_schema;
          this.isLoadingSchema = false;
          this.cdr.detectChanges();
        },
        error: (err) => {
          console.error('Failed to load schema', err);
          this.productSchema = null;
          this.isLoadingSchema = false;
          this.cdr.detectChanges();
        }
      });
    } else {
      this.productSchema = null;
    }
  }

  onCategoryDataChange(data: any): void {
    this.categoryData = data;
  }

  onOverlayClick(event: MouseEvent): void {
    if (event.target === event.currentTarget) {
      this.close.emit();
    }
  }

  // ── Navigation ───────────────────────────────────────────────────────────────

  goToStep(step: 1 | 2 | 3 | 4): void {
    this.currentStep = step;
    this.step1Error = '';
    this.step2Error = '';
    this.step3Error = '';
    this.submitError = '';
  }

  next(): void {
    if (this.currentStep === 1) {
      if (!this.draft.product_name.trim()) {
        this.step1Error = 'Product name is required — for example: ICUMSA 45 Sugar, EN590 Diesel, Cotton Yarn';
        return;
      }
      if (this.draft.hs_code && !/^\d{6}$/.test(this.draft.hs_code)) {
        this.step1Error = 'HS codes are exactly 6 digits — for example 170199 for sugar or 270900 for crude oil.';
        return;
      }
      this.step1Error = '';
    }
    
    if (this.currentStep === 2) {
      if (this.draft.loading_port && this.draft.loading_port.trim().length > 0 && this.draft.loading_port.trim().length < 3) {
        this.step2Error = 'Enter the full port name — for example: Nhava Sheva, Jebel Ali, or Mombasa.';
        return;
      }
      if (this.draft.destination_port && this.draft.destination_port.trim().length > 0 && this.draft.destination_port.trim().length < 3) {
        this.step2Error = 'Enter the full port name — for example: Nhava Sheva, Jebel Ali, or Mombasa.';
        return;
      }
      this.step2Error = '';
    }

    if (this.currentStep === 3) {
      if (this.draft.estimated_qty && (isNaN(Number(this.draft.estimated_qty)) || Number(this.draft.estimated_qty) < 0)) {
        this.step3Error = 'Quantity must be a positive number — for example: 5000. Select the unit separately.';
        return;
      }
      if (this.draft.target_price && (isNaN(Number(this.draft.target_price)) || Number(this.draft.target_price) < 0)) {
        this.step3Error = 'Target price must be a positive number — for example: 420 or 1250.50';
        return;
      }
      if (!this.draft.payment_method) {
        this.step3Error = 'Select where this interaction happened — WhatsApp, Email, Call, or another platform.'; // Note: Requirement says "payment_method — Select where this interaction happened" is likely a typo in my prompt analysis, looking again: "When payment_method is not selected" wait... the requirement says "When payment_method is not selected" under Part 3? No, "When activity platform is not selected".
        // Let's re-read: "When payment_method is not selected" isn't in Part 3 list.
        // Part 3 specifies: "When activity platform is not selected: 'Select where this interaction happened...'"
        // For Step 3 payment_method, the requirement didn't specify a NEW message, but common sense says keep the old one or similar.
        this.step3Error = 'Please select a payment method to continue.';
        return;
      }
      this.step3Error = '';
    }
    this.currentStep = (this.currentStep + 1) as 1 | 2 | 3 | 4;
  }

  prev(): void {
    this.currentStep = (this.currentStep - 1) as 1 | 2 | 3 | 4;
  }

  // ── Step 3 helpers ───────────────────────────────────────────────────────────

  setValidity(val: string): void {
    this.draft.validity_period = val;
  }

  selectPayment(key: string): void {
    this.draft.payment_method = key;
    this.step3Error = '';
  }

  // ── Step label is_loading_port_auto ─────────────────────────────────────────

  get isLoadingPortPrefilled(): boolean {
    return !!(this.firmProfile?.default_loading_port &&
              this.draft.loading_port === this.firmProfile.default_loading_port);
  }

  // ── Submit ───────────────────────────────────────────────────────────────────

  submit(): void {
    if (this.isSubmitting) return;
    this.isSubmitting = true;
    this.submitError = '';

    const payload = {
      product_name:        this.draft.product_name.trim(),
      category:            this.draft.category,
      sub_category:        this.draft.sub_category,
      specifications:      this.draft.specifications,
      hs_code:             this.draft.hs_code,
      origin_country:      this.draft.origin_country,
      destination_country: this.draft.destination_country,
      loading_port:        this.draft.loading_port,
      destination_port:    this.draft.destination_port,
      incoterm:            this.draft.incoterm,
      packaging_type:      this.draft.packaging_type,
      category_data:       this.categoryData,
      estimated_qty:       this.draft.estimated_qty === '' ? 0 : this.draft.estimated_qty,
      estimated_qty_unit:  this.draft.estimated_qty_unit,
      target_price:        this.draft.target_price === '' ? 0 : this.draft.target_price,
      target_currency:     this.draft.target_currency,
      estimated_unit_cost: this.draft.estimated_unit_cost === '' ? 0 : this.draft.estimated_unit_cost,
      unit_cost_currency:  this.draft.unit_cost_currency,
      validity_period:     this.draft.validity_period,
      payment_method:      this.draft.payment_method,
    };

    this.api.addLeadProduct(this.leadId, payload).pipe(
      finalize(() => {
        this.isSubmitting = false;
        this.cdr.detectChanges();
      })
    ).subscribe({
      next: (product: any) => {
        // Save buyer_address back to the lead if provided
        if (this.draft.buyer_address && this.draft.buyer_address.trim()) {
          this.api.updateLead(this.leadId, { buyer_address: this.draft.buyer_address.trim() } as any).subscribe();
        }
        this.created.emit(product);
        this.router.navigate(['/leads', this.leadId, 'deal', product.id]);
      },
      error: (err: any) => {
        const msg = err?.error?.message || err?.error?.error || 'Failed to create deal. Please try again.';
        this.submitError = msg;
        this.cdr.detectChanges();
      },
    });
  }

  dismiss(): void {
    this.close.emit();
  }
}
