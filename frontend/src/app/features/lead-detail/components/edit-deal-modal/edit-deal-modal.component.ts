import { Component, EventEmitter, Input, OnInit, Output } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ApiService } from '../../../../core/services/api.service';
import { PremiumCountrySelectComponent } from '../../../../shared/components/premium-country-select/premium-country-select.component';

@Component({
  selector: 'app-edit-deal-modal',
  standalone: true,
  imports: [CommonModule, FormsModule, PremiumCountrySelectComponent],
  templateUrl: './edit-deal-modal.component.html',
  styleUrls: ['./edit-deal-modal.component.css']
})
export class EditDealModalComponent implements OnInit {
  @Input() product: any;
  @Output() close = new EventEmitter<void>();
  @Output() saved = new EventEmitter<any>();

  formData: any = {};
  isSubmitting = false;
  submitError = '';

  readonly INCOTERM_OPTIONS = ['FAS', 'FOB', 'CFR', 'CIF', 'EXW', 'FCA', 'CPT', 'CIP', 'DAP', 'DPU', 'DDP'];
  readonly QTY_UNITS = ['MT', 'KG', 'Liters', 'Barrels', 'Tonnes', 'Units'];
  readonly CURRENCIES = ['USD', 'EUR', 'GBP', 'AED', 'INR', 'CNY', 'AUD', 'CAD', 'SGD', 'JPY', 'CHF', 'ZAR', 'BRL', 'NGN', 'KES', 'MYR', 'THB', 'IDR', 'PKR', 'BDT'];
  readonly PAYMENT_METHODS = ['TT Advance', 'Letter of Credit', 'DP', 'DA'];

  readonly CATEGORIES: Record<string, string[]> = {
    'Agri Products': ['Grains', 'Sugar', 'Oil Seeds', 'Spices', 'Fruits', 'Vegetables', 'Dairy'],
    'Chemicals': ['Industrial Chemicals', 'Fertilizers', 'Polymers', 'Dyes & Pigments'],
    'Metals & Minerals': ['Iron & Steel', 'Copper', 'Coal', 'Precious Metals', 'Ores'],
    'Textiles': ['Cotton', 'Fabrics', 'Garments', 'Yarn'],
    'Machinery': ['Industrial Machinery', 'Spare Parts', 'Electrical Equipment', 'Vehicles'],
    'Energy': ['Crude Oil', 'Natural Gas', 'Refined Petroleum'],
    'Other': [],
  };
  readonly CATEGORY_OPTIONS = Object.keys(this.CATEGORIES);

  constructor(private api: ApiService) {}

  ngOnInit(): void {
    // Deep copy to avoid mutating the original product directly before save
    this.formData = JSON.parse(JSON.stringify(this.product || {}));
    
    // Convert numbers to avoid input issues
    if (this.formData.target_price === 0) this.formData.target_price = '';
    if (this.formData.estimated_qty === 0) this.formData.estimated_qty = '';
  }

  get subCategoryOptions(): string[] {
    return this.CATEGORIES[this.formData.category] || [];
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

    // Convert string numbers back if necessary
    const payload = {
      ...this.formData,
      target_price: Number(this.formData.target_price) || 0,
      estimated_qty: Number(this.formData.estimated_qty) || 0,
    };

    this.api.updateLeadProduct(this.product.id, payload).subscribe({
      next: (updatedProduct: any) => {
        this.isSubmitting = false;
        this.saved.emit(updatedProduct);
      },
      error: (err: any) => {
        console.error('Failed to update product', err);
        this.submitError = 'Failed to update deal details. Please try again.';
        this.isSubmitting = false;
      }
    });
  }
}
