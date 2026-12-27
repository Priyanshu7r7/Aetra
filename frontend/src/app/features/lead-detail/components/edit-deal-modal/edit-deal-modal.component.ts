import { Component, EventEmitter, Input, OnInit, Output, ChangeDetectorRef, HostListener } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ApiService } from '../../../../core/services/api.service';
import { PremiumCountrySelectComponent } from '../../../../shared/components/premium-country-select/premium-country-select.component';
import { CustomSelectComponent } from '../../../../shared/components/custom-select/custom-select';
import { UniversalFormComponent } from '../../../../shared/components/universal-form/universal-form.component';
import { NormalizeInputDirective } from '../../../../shared/directives/normalize-input.directive';
import { STANDARD_PACKAGING_OPTIONS } from '../../../../core/constants/cargo-registries.constants';
import { formatDealCode } from '../../../../core/utils/deal-format.util';
import {
  cleanSingleLine,
  normalizePortNameOrCode,
  normalizeSentence,
  normalizeSmartTitle
} from '../../../../core/utils/text-normalize.util';
import {
  applyFirmDefaultsToCategoryData,
  computeDefaultSyncSelection,
  inferCountryFromPortCode
} from '../../../../core/utils/category-schema.util';

@Component({
  selector: 'app-edit-deal-modal',
  standalone: true,
  imports: [CommonModule, FormsModule, PremiumCountrySelectComponent, CustomSelectComponent, UniversalFormComponent, NormalizeInputDirective],
  templateUrl: './edit-deal-modal.component.html',
  styleUrls: ['./edit-deal-modal.component.css']
})
export class EditDealModalComponent implements OnInit {
  @Input() product: any;
  @Input() firmProfile: any = null;
  @Output() close = new EventEmitter<void>();
  @Output() saved = new EventEmitter<any>();

  onOverlayClick(event: MouseEvent) {
    if (event.target === event.currentTarget) {
      this.close.emit();
    }
  }

  formData: any = {};
  isSubmitting = false;
  submitError = '';

  productSchema: any = null;
  categoryData: any = {};
  firmDefaults: Record<string, string> = {};
  resolvedFirmCountry = '';
  autoFilledSchemaKeys: string[] = [];
  syncFirmSectorKeys: string[] = [];
  userSyncToggles: Record<string, boolean> = {};
  hasSyncKeysEmission = false;
  showDispatchField = false;
  isLoadingSchema = false;
  schemaCollapsed = false;
  activeNavTab: 'all' | 'schema' | 'logistics' | 'pricing' = 'all';
  private schemaRequestSeq = 0;

  @HostListener('document:keydown.escape')
  onEscapeKey(): void {
    if (!this.isSubmitting) {
      this.close.emit();
    }
  }

  readonly INCOTERM_OPTIONS = ['FAS', 'FOB', 'CFR', 'CIF', 'EXW', 'FCA', 'CPT', 'CIP', 'DAP', 'DPU', 'DDP'];
  readonly QTY_UNITS_WEIGHT = ['MT', 'KG', 'Liters', 'Barrels', 'Tonnes'];
  readonly QTY_UNITS_ABSTRACT = ['Units', 'Pieces', 'Sets', 'Pallets', 'Boxes'];
  readonly WEIGHT_UNITS = ['MT', 'KG', 'LBS', 'TONNES', 'GRAMS'];
  readonly CURRENCIES = ['USD', 'EUR', 'GBP', 'AED', 'INR', 'CNY', 'AUD', 'CAD', 'SGD', 'JPY', 'CHF', 'ZAR', 'BRL', 'NGN', 'KES', 'MYR', 'THB', 'IDR', 'PKR', 'BDT'];
  readonly PAYMENT_METHODS = ['TT Advance', 'Letter of Credit', 'DP', 'DA', 'Open Account'];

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
  readonly PACKAGING_OPTIONS = STANDARD_PACKAGING_OPTIONS.map(opt => ({ label: opt.label, value: opt.value }));

  constructor(
    private api: ApiService,
    private cdr: ChangeDetectorRef
  ) { }

  ngOnInit(): void {
    // Deep copy to avoid mutating the original product directly before save
    this.formData = JSON.parse(JSON.stringify(this.product || {}));

    // Convert numbers to avoid input issues
    if (this.formData.estimated_qty === 0) this.formData.estimated_qty = '';
    if (this.formData.estimated_unit_cost === 0) this.formData.estimated_unit_cost = '';
    if (this.formData.target_price === 0) this.formData.target_price = '';

    // Determine initial trade mode
    if (!this.formData.trade_mode) {
      this.formData.trade_mode = this.isWeightUnit(this.formData.estimated_qty_unit) ? 'weight' : 'unit';
    }

    // Default origin country to firm profile if missing
    if (!this.formData.origin_country && this.firmProfile?.firm_country) {
      this.formData.origin_country = this.firmProfile.firm_country;
    }

    // Set a default weight unit if it's not set
    if (!this.formData.weight_unit) {
      this.formData.weight_unit = 'MT';
    }

    // Default selects to empty string if undefined so placeholders show
    if (!this.formData.target_currency) this.formData.target_currency = 'USD';
    if (!this.formData.unit_cost_currency) {
      this.formData.unit_cost_currency = this.formData.target_currency || 'USD';
    }
    if (!this.formData.estimated_qty_unit) this.formData.estimated_qty_unit = 'MT';

    // Safely parse category_data if it's serialized as string
    if (typeof this.formData.category_data === 'string') {
      try {
        this.formData.category_data = JSON.parse(this.formData.category_data);
      } catch (e) {
        this.formData.category_data = {};
      }
    }

    // Load category data and schema if hs code exists
    this.categoryData = { ...(this.formData.category_data || {}) };
    this.formData.custom_tare_kg = this.formData.custom_tare_kg || this.categoryData.custom_tare_kg || '';
    this.formData.packaging_description = this.formData.packaging_description || this.categoryData.packaging_description || '';
    if (this.formData.packaging_type === '50kg PP Bags') {
      this.formData.packaging_type = 'PP Bags';
    }

    if (this.formData.hs_code) {
      this.loadSchema();
    }
  }

  isWeightUnit(unit: string): boolean {
    if (!unit) return true;
    const u = unit.toUpperCase();
    return ['MT', 'KG', 'LBS', 'TONNES', 'GRAMS'].includes(u);
  }

  get currentQtyUnits(): string[] {
    return this.formData.trade_mode === 'weight' ? this.QTY_UNITS_WEIGHT : this.QTY_UNITS_ABSTRACT;
  }

  setTradeMode(mode: 'weight' | 'unit'): void {
    this.formData.trade_mode = mode;
    this.formData.estimated_qty_unit = mode === 'weight' ? 'MT' : 'Units';
  }

  hasProperties(schema: any): boolean {
    return !!(schema && schema.properties && Object.keys(schema.properties).length > 0);
  }

  get dealCodeLabel(): string {
    return formatDealCode(this.product);
  }

  get isReexportActive(): boolean {
    const o = (this.formData?.origin_country || '').trim().toUpperCase();
    const d = (this.formData?.dispatch_country || '').trim().toUpperCase();
    return Boolean(d && o && d !== o);
  }

  get corridorSummary(): string {
    const o = (this.formData?.origin_country || '').trim().toUpperCase();
    const disp = (this.formData?.dispatch_country || '').trim().toUpperCase();
    const dest = (this.formData?.destination_country || '').trim().toUpperCase();
    const inc = (this.formData?.incoterm || '').trim();
    let route = '';
    if (o && disp && disp !== o && dest) {
      route = `${o} → ${disp} → ${dest}`;
    } else if (o && dest) {
      route = `${o} → ${dest}`;
    } else {
      route = dest || o || '';
    }
    return [route, inc].filter(Boolean).join(' · ');
  }

  enableReexportMode(): void {
    this.showDispatchField = true;
  }

  disableReexportMode(): void {
    this.showDispatchField = false;
    this.clearDispatchCountry();
  }

  get schemaFieldKeys(): string[] {
    return this.productSchema?.properties ? Object.keys(this.productSchema.properties) : [];
  }

  get schemaTotalCount(): number {
    return this.schemaFieldKeys.length;
  }

  get schemaFilledCount(): number {
    if (!this.categoryData) return 0;
    return this.schemaFieldKeys.reduce((count, key) => {
      const val = this.categoryData[key];
      if (val === true) return count + 1;
      if (val !== null && val !== undefined && val !== false && String(val).trim() !== '') {
        return count + 1;
      }
      return count;
    }, 0);
  }

  get liveSellingTotal(): number {
    const p = Number(this.formData?.target_price) || 0;
    const q = Number(this.formData?.estimated_qty) || 0;
    return p > 0 && q > 0 ? p * q : 0;
  }

  get liveCostTotal(): number {
    const c = Number(this.formData?.estimated_unit_cost) || 0;
    const q = Number(this.formData?.estimated_qty) || 0;
    return c > 0 && q > 0 ? c * q : 0;
  }

  get liveGrossProfit(): number {
    return this.liveSellingTotal - this.liveCostTotal;
  }

  get liveMarginPct(): number | null {
    if (this.liveSellingTotal <= 0) return null;
    return (this.liveGrossProfit / this.liveSellingTotal) * 100;
  }

  get liveMarginBarPct(): number {
    if (this.liveMarginPct === null) return 0;
    return Math.max(0, Math.min(100, this.liveMarginPct));
  }

  jumpToSection(tab: 'all' | 'schema' | 'logistics' | 'pricing'): void {
    this.activeNavTab = tab;
    if (tab === 'schema') {
      this.schemaCollapsed = false;
    }
    const targetId =
      tab === 'all' ? 'edm-sec-product' :
      tab === 'schema' ? 'edm-sec-schema' :
      tab === 'logistics' ? 'edm-sec-logistics' : 'edm-sec-pricing';
    setTimeout(() => {
      document.getElementById(targetId)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }, 10);
  }

  get effectiveFirmCountry(): string {
    return (this.resolvedFirmCountry || this.firmProfile?.firm_country || '').trim().toUpperCase();
  }

  get portCountryWarning(): { portCountry: string; effectiveDispatch: string } | null {
    const portCountry = inferCountryFromPortCode(this.formData.loading_port);
    if (!portCountry) return null;
    const effectiveDispatch = (
      this.formData.dispatch_country ||
      this.formData.origin_country ||
      this.effectiveFirmCountry ||
      ''
    ).trim().toUpperCase();
    if (!effectiveDispatch || portCountry === effectiveDispatch) return null;
    return { portCountry, effectiveDispatch };
  }

  applyPortDispatchCountry(portCountry: string): void {
    this.formData.dispatch_country = portCountry;
    this.showDispatchField = true;
    this.loadSchema();
  }

  clearDispatchCountry(): void {
    this.formData.dispatch_country = '';
    this.loadSchema();
  }

  loadSchema(): void {
    const rawHs = (this.formData.hs_code || '').toString().trim();
    const hsCode = rawHs.replace(/[^0-9]/g, '');
    const destination = this.formData.destination_country;
    const origin = this.formData.origin_country;
    const dispatch = this.formData.dispatch_country;
    const reqId = ++this.schemaRequestSeq;

    if (hsCode && hsCode.length >= 2) {
      this.isLoadingSchema = true;
      this.cdr.detectChanges();
      this.api.getProductSchema(hsCode, destination, origin, dispatch).subscribe({
        next: (res) => {
          if (reqId !== this.schemaRequestSeq) return;
          this.productSchema = res?.ui_schema || null;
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
          this.formData.category_data = mergedData;
          this.isLoadingSchema = false;
          this.cdr.detectChanges();
        },
        error: (err) => {
          if (reqId !== this.schemaRequestSeq) return;
          console.error('Failed to load schema', err);
          this.productSchema = null;
          this.isLoadingSchema = false;
          this.cdr.detectChanges();
        }
      });
    } else {
      this.productSchema = null;
      this.isLoadingSchema = false;
      this.cdr.detectChanges();
    }
  }

  onHsCodeChange(hsCode: string): void {
    this.formData.hs_code = hsCode;
    this.loadSchema();
  }

  onOriginChange(country: string): void {
    this.formData.origin_country = country;
    this.loadSchema();
  }

  onDispatchChange(country: string): void {
    this.formData.dispatch_country = country;
    this.loadSchema();
  }

  onDestinationChange(country: string): void {
    this.formData.destination_country = country;
    this.loadSchema();
  }

  onSyncKeysChange(keys: string[]): void {
    this.hasSyncKeysEmission = true;
    this.syncFirmSectorKeys = keys;
  }

  onCategoryDataChange(data: any): void {
    this.categoryData = data;
    this.formData.category_data = data;
  }

  get subCategoryOptions(): string[] {
    return this.formData.category ? (this.CATEGORIES[this.formData.category] || []) : [];
  }

  onCategoryChange(): void {
    this.formData.sub_category = '';
  }

  saveChanges(): void {
    if (!this.formData.product_name) {
      this.submitError = 'Product name is required';
      return;
    }

    this.isSubmitting = true;
    this.submitError = '';

    try {
      this.formData.product_name = normalizeSmartTitle(this.formData.product_name);
      this.formData.specifications = normalizeSentence(this.formData.specifications);
      this.formData.loading_port = normalizePortNameOrCode(this.formData.loading_port);
      this.formData.destination_port = normalizePortNameOrCode(this.formData.destination_port);
      this.formData.hs_code = cleanSingleLine(this.formData.hs_code);
      this.formData.packaging_description = normalizeSentence(this.formData.packaging_description);
      this.categoryData = {
        ...(this.categoryData || {}),
        custom_tare_kg: this.formData.custom_tare_kg,
        packaging_description: this.formData.packaging_description
      };
      // Convert string numbers back if necessary
      const payload = {
        ...this.formData,
        target_price: Number(this.formData.target_price) || 0,
        target_currency: this.formData.target_currency || 'USD',
        estimated_unit_cost: Number(this.formData.estimated_unit_cost) || 0,
        unit_cost_currency: this.formData.unit_cost_currency || this.formData.target_currency || 'USD',
        estimated_qty: Number(this.formData.estimated_qty) || 0,
        gross_weight: this.formData.trade_mode === 'unit' || this.formData.gross_weight === '' || this.formData.gross_weight == null ? 0 : Number(this.formData.gross_weight),
        net_weight: this.formData.trade_mode === 'unit' || this.formData.net_weight === '' || this.formData.net_weight == null ? 0 : Number(this.formData.net_weight),
        weight_unit: this.formData.trade_mode === 'weight' ? this.formData.estimated_qty_unit : this.formData.weight_unit,
        dispatch_country: this.formData.dispatch_country || '',
        category_data: this.categoryData,
        sync_firm_sector_keys: computeDefaultSyncSelection(
          this.productSchema,
          this.categoryData,
          this.firmDefaults,
          this.userSyncToggles,
          this.effectiveFirmCountry
        )
      };

      this.api.updateLeadProduct(this.product.id, payload).subscribe({
        next: (updatedProduct: any) => {
          this.isSubmitting = false;
          this.saved.emit(updatedProduct);
        },
        error: (err: any) => {
          console.error('Failed to update product', err);
          this.submitError = 'Failed to update deal details: ' + (err.message || 'Unknown error');
          this.isSubmitting = false;
          this.cdr.detectChanges();
        }
      });
    } catch (e: any) {
      console.error('Synchronous error in saveChanges:', e);
      this.submitError = 'Error preparing payload: ' + e.message;
      this.isSubmitting = false;
      this.cdr.detectChanges();
    }
  }
}
