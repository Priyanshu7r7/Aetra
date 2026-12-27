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
import { NormalizeInputDirective } from '../../../../shared/directives/normalize-input.directive';
import { ApiService } from '../../../../core/services/api.service';
import { LeadNoteEntry, LEAD_NOTE_CATEGORY_META } from '../../../../core/models/lead-note.interface';
import { STANDARD_PACKAGING_OPTIONS } from '../../../../core/constants/cargo-registries.constants';
import { finalize } from 'rxjs/operators';
import { buildDealRoute } from '../../../../core/utils/route.util';
import {
  cleanSingleLine,
  normalizeCompactCode,
  normalizePortNameOrCode,
  normalizeSentence,
  normalizeSmartTitle
} from '../../../../core/utils/text-normalize.util';
import {
  applyFirmDefaultsToCategoryData,
  computeDefaultSyncSelection,
  inferCountryFromPortCode
} from '../../../../core/utils/category-schema.util';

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
  dispatch_country: string;
  destination_country: string;
  buyer_address: string;
  loading_port: string;
  destination_port: string;
  incoterm: string;
  incoterm_auto: boolean;
  packaging_type: string;
  packaging_description?: string;
  custom_tare_kg?: number | '';
  is_hazardous: boolean;
  un_number: string;
  imdg_class: string;
  packing_group: string;
  dg_proper_shipping_name: string;
  dg_emergency_contact: string;
  // Step 3
  trade_mode: 'weight' | 'unit';
  estimated_qty: number | '';
  estimated_qty_unit: string;
  target_price: number | '';
  target_currency: string;
  estimated_unit_cost: number | '';
  unit_cost_currency: string;
  validity_period: string;
  payment_method: string;
  gross_weight: number | '';
  net_weight: number | '';
  weight_unit: string;
}

export function blankDraft(): AddDealDraft {
  return {
    product_name: '', category: '', sub_category: '', specifications: '', hs_code: '',
    origin_country: '', dispatch_country: '', destination_country: '', buyer_address: '', loading_port: '',
    destination_port: '', incoterm: '', incoterm_auto: false, packaging_type: '',
    packaging_description: '', custom_tare_kg: '',
    is_hazardous: false, un_number: '', imdg_class: '', packing_group: '',
    dg_proper_shipping_name: '', dg_emergency_contact: '',
    trade_mode: 'weight', estimated_qty: '', estimated_qty_unit: 'MT',
    target_price: '', target_currency: 'USD',
    estimated_unit_cost: '', unit_cost_currency: 'USD',
    validity_period: '', payment_method: '',
    gross_weight: '', net_weight: '', weight_unit: 'MT',
  };
}

const INCOTERM_SUGGESTIONS: Record<string, string> = {
  'Energy': 'CIF',
  'Agri Products': 'FOB',
  'Metals & Minerals': 'CFR',
  'Chemicals': 'CIF',
  'Textiles': 'FOB',
};

@Component({
  selector: 'app-add-deal-wizard',
  standalone: true,
  imports: [CommonModule, FormsModule, PremiumCountrySelectComponent, CustomSelectComponent, HelpTooltipComponent, UniversalFormComponent, NormalizeInputDirective],
  templateUrl: './add-deal-wizard.component.html',
  styleUrls: ['./add-deal-wizard.css'],
})
export class AddDealWizardComponent implements OnChanges {
  @Input() leadId!: number;
  @Input() leadPublicId?: string;
  @Input() firmProfile: any = null;
  /** Shared draft — lives in parent so it survives *ngIf destroy/create cycles. */
  @Input() draft!: AddDealDraft;
  @Input() pinnedNotes: LeadNoteEntry[] = [];
  @Output() close = new EventEmitter<void>();
  @Output() created = new EventEmitter<any>();

  currentStep: 1 | 2 | 3 | 4 = 1;

  noteCategoryLabel(cat: string): string {
    return LEAD_NOTE_CATEGORY_META[(cat as keyof typeof LEAD_NOTE_CATEGORY_META) || 'GENERAL']?.label || 'Note';
  }
  step1Error = '';
  step2Error = '';
  step3Error = '';
  submitError = '';
  isSubmitting = false;

  productSchema: any = null;
  categoryData: any = {};
  firmDefaults: Record<string, string> = {};
  resolvedFirmCountry = '';
  autoFilledSchemaKeys: string[] = [];
  syncFirmSectorKeys: string[] = [];
  userSyncToggles: Record<string, boolean> = {};
  hasSyncKeysEmission = false;
  showDispatchOverride = false;
  dispatchManual = false;
  isLoadingSchema = false;

  readonly INCOTERM_OPTIONS = ['FAS', 'FOB', 'CFR', 'CIF', 'EXW', 'FCA', 'CPT', 'CIP', 'DAP', 'DPU', 'DDP'];
  readonly PACKAGING_OPTIONS = STANDARD_PACKAGING_OPTIONS.map(opt => ({ label: opt.label, value: opt.value }));
  readonly QTY_UNITS_WEIGHT = ['MT', 'KG', 'Liters', 'Barrels', 'Tonnes'];
  readonly QTY_UNITS_ABSTRACT = ['Units', 'Pieces', 'Sets', 'Pallets', 'Boxes'];
  readonly WEIGHT_UNITS = ['MT', 'KG', 'LBS', 'TONNES', 'GRAMS'];
  readonly CURRENCIES = ['USD', 'EUR', 'GBP', 'AED', 'INR', 'CNY', 'AUD', 'CAD', 'SGD', 'JPY', 'CHF', 'ZAR', 'BRL', 'NGN', 'KES', 'MYR', 'THB', 'IDR', 'PKR', 'BDT'];
  readonly PAYMENT_METHODS = [
    { key: 'TT Advance', label: 'TT Advance', desc: 'Buyer wires payment before or on shipment' },
    { key: 'Letter of Credit', label: 'Letter of Credit', desc: "Buyer's bank guarantees payment" },
    { key: 'DP', label: 'DP', desc: 'Paid when buyer accepts documents at bank' },
    { key: 'DA', label: 'DA', desc: 'Buyer pays on agreed future date' },
  ];
  readonly CATEGORIES: Record<string, string[]> = {
    'Agri Products': ['Grains', 'Sugar', 'Oil Seeds', 'Spices', 'Fruits', 'Vegetables', 'Dairy'],
    'Animal & Animal Products': ['Meat', 'Seafood', 'Live Animals', 'Other Animal Products'],
    'Chemicals': ['Industrial Chemicals', 'Fertilizers', 'Polymers', 'Dyes & Pigments', 'Pharmaceuticals'],
    'Electronics': ['Consumer Electronics', 'Components', 'Telecommunications', 'Computers & IT', 'Semiconductors'],
    'Energy': ['Crude Oil', 'Natural Gas', 'Refined Petroleum'],
    'Machinery': ['Industrial Machinery', 'Spare Parts', 'Heavy Machinery'],
    'Metals & Minerals': ['Iron & Steel', 'Copper', 'Coal', 'Precious Metals', 'Ores'],
    'Plastics & Rubbers': ['Plastics', 'Rubber Products', 'Polymers'],
    'Stone & Glass': ['Stone', 'Ceramics', 'Glass & Glassware'],
    'Textiles': ['Cotton', 'Fabrics', 'Garments', 'Yarn', 'Footwear'],
    'Vehicles & Transport': ['Automobiles', 'Auto Parts', 'Aircraft', 'Vessels'],
    'Wood & Paper': ['Wood & Timber', 'Paper & Cardboard', 'Pulp'],
    'Miscellaneous': ['Furniture', 'Toys', 'Medical Equipment', 'Arms', 'Art'],
    'Other': [],
  };
  readonly CATEGORY_OPTIONS = Object.keys(this.CATEGORIES);

  get subCategoryOptions(): string[] {
    return this.CATEGORIES[this.draft.category] || [];
  }

  constructor(
    private api: ApiService,
    private router: Router,
    private cdr: ChangeDetectorRef,
  ) { }

  /** When firm profile arrives, pre-fill defaults that haven't been set by the user. */
  isWeightUnit(unit: string): boolean {
    if (!unit) return true; // Default to showing just one if not set
    const u = unit.toUpperCase();
    return ['MT', 'KG', 'LBS', 'TONNES', 'GRAMS'].includes(u);
  }

  get currentQtyUnits(): string[] {
    return this.draft.trade_mode === 'weight' ? this.QTY_UNITS_WEIGHT : this.QTY_UNITS_ABSTRACT;
  }

  setTradeMode(mode: 'weight' | 'unit'): void {
    this.draft.trade_mode = mode;
    // Auto-switch to a valid default unit for the new mode
    this.draft.estimated_qty_unit = mode === 'weight' ? 'MT' : 'Units';
  }

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['firmProfile'] && this.firmProfile) {
      if (!this.draft.origin_country && this.firmProfile.firm_country) {
        this.draft.origin_country = this.firmProfile.firm_country;
      }
      if (!this.draft.dispatch_country && !this.dispatchManual) {
        this.draft.dispatch_country = this.draft.origin_country || this.firmProfile.firm_country || '';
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
    // Strip dots, spaces, dashes — store pure digits only (global standard)
    this.draft.hs_code = hsCode.replace(/[^0-9]/g, '');
    this.loadSchema();
  }

  onOriginCountryChange(country: string): void {
    this.draft.origin_country = country;
    if (!this.dispatchManual) {
      this.draft.dispatch_country = country;
    }
    this.loadSchema();
  }

  onDispatchCountryChange(country: string): void {
    this.draft.dispatch_country = country;
    this.dispatchManual = Boolean(country && country !== this.draft.origin_country);
    this.loadSchema();
  }

  clearDispatchCountry(): void {
    this.dispatchManual = false;
    this.draft.dispatch_country = this.draft.origin_country || '';
    this.loadSchema();
  }

  onDestinationCountryChange(country: string): void {
    this.draft.destination_country = country;
    this.loadSchema();
  }

  get effectiveFirmCountry(): string {
    return (this.resolvedFirmCountry || this.firmProfile?.firm_country || '').trim().toUpperCase();
  }

  get portCountryWarning(): { portCountry: string; effectiveDispatch: string } | null {
    const portCountry = inferCountryFromPortCode(this.draft.loading_port);
    if (!portCountry) return null;
    const effectiveDispatch = (
      this.draft.dispatch_country ||
      this.draft.origin_country ||
      this.effectiveFirmCountry ||
      ''
    ).trim().toUpperCase();
    if (!effectiveDispatch || portCountry === effectiveDispatch) return null;
    return { portCountry, effectiveDispatch };
  }

  applyPortDispatchCountry(portCountry: string): void {
    this.dispatchManual = true;
    this.draft.dispatch_country = portCountry;
    this.showDispatchOverride = true;
    this.loadSchema();
  }

  loadSchema(): void {
    const hsCode = this.draft.hs_code;
    const destination = this.draft.destination_country;
    const origin = this.draft.origin_country;
    const dispatch = this.draft.dispatch_country;

    if (hsCode && hsCode.length >= 2) {
      this.isLoadingSchema = true;
      this.api.getProductSchema(hsCode, destination, origin, dispatch).subscribe({
        next: (res) => {
          this.productSchema = res.ui_schema;
          this.firmDefaults = res?.firm_defaults || {};
          if (res?.firm_country) {
            this.resolvedFirmCountry = res.firm_country;
          }
          const { mergedData, autoFilledKeys } = applyFirmDefaultsToCategoryData(
            this.productSchema,
            this.categoryData,
            this.firmDefaults
          );
          this.categoryData = mergedData;
          this.autoFilledSchemaKeys = autoFilledKeys;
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

  onSyncKeysChange(keys: string[]): void {
    this.hasSyncKeysEmission = true;
    this.syncFirmSectorKeys = keys;
  }

  onOverlayClick(event: MouseEvent): void {
    // Enterprise behavior: To prevent accidental data loss, clicking the overlay
    // no longer closes the modal. The user must explicitly click Close (X) or Cancel.
    event.stopPropagation();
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
      if (this.draft.hs_code && !/^\d{2,10}$/.test(this.draft.hs_code)) {
        this.step1Error = 'HS code must be 2-10 digits — e.g. 8471.50 for computers, 170199 for sugar, or 27090010 for crude oil.';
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

    const catData = { ...(this.categoryData || {}) };
    if (this.draft.custom_tare_kg !== '' && this.draft.custom_tare_kg != null) {
      catData['custom_tare_kg'] = Number(this.draft.custom_tare_kg);
    }
    if (this.draft.packaging_description) {
      catData['packaging_description'] = normalizeSentence(this.draft.packaging_description);
    }

    const payload = {
      product_name: normalizeSmartTitle(this.draft.product_name),
      category: this.draft.category,
      sub_category: this.draft.sub_category,
      specifications: normalizeSentence(this.draft.specifications),
      hs_code: cleanSingleLine(this.draft.hs_code),
      origin_country: this.draft.origin_country,
      dispatch_country: this.draft.dispatch_country || '',
      destination_country: this.draft.destination_country,
      loading_port: normalizePortNameOrCode(this.draft.loading_port),
      destination_port: normalizePortNameOrCode(this.draft.destination_port),
      incoterm: this.draft.incoterm,
      packaging_type: this.draft.packaging_type,
      is_hazardous: Boolean(this.draft.is_hazardous),
      un_number: normalizeCompactCode(this.draft.un_number),
      imdg_class: this.draft.imdg_class || '',
      packing_group: this.draft.packing_group || '',
      dg_proper_shipping_name: normalizeSmartTitle(this.draft.dg_proper_shipping_name),
      dg_emergency_contact: cleanSingleLine(this.draft.dg_emergency_contact),
      category_data: catData,
      sync_firm_sector_keys: computeDefaultSyncSelection(
        this.productSchema,
        catData,
        this.firmDefaults,
        this.userSyncToggles,
        this.effectiveFirmCountry
      ),
      estimated_qty: this.draft.estimated_qty === '' ? 0 : this.draft.estimated_qty,
      estimated_qty_unit: this.draft.estimated_qty_unit,
      target_price: this.draft.target_price === '' ? 0 : this.draft.target_price,
      target_currency: this.draft.target_currency,
      estimated_unit_cost: this.draft.estimated_unit_cost === '' ? 0 : this.draft.estimated_unit_cost,
      unit_cost_currency: this.draft.unit_cost_currency,
      validity_period: this.draft.validity_period,
      payment_method: this.draft.payment_method,
      gross_weight: this.draft.trade_mode === 'unit' || this.draft.gross_weight === '' || this.draft.gross_weight == null ? 0 : Number(this.draft.gross_weight),
      net_weight: this.draft.trade_mode === 'unit' || this.draft.net_weight === '' || this.draft.net_weight == null ? 0 : Number(this.draft.net_weight),
      weight_unit: this.draft.trade_mode === 'weight' ? this.draft.estimated_qty_unit : this.draft.weight_unit,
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
          this.api.updateLead(this.leadId, { buyer_address: normalizeSentence(this.draft.buyer_address) } as any).subscribe();
        }
        this.created.emit(product);
        this.router.navigate(
          buildDealRoute(this.leadPublicId || this.leadId, product.public_id || product.id, this.router.url)
        );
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
