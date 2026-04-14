import { Component, EventEmitter, Input, OnInit, Output, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ApiService } from '../../../../core/services/api.service';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { finalize } from 'rxjs/operators';

@Component({
  selector: 'app-product-trash-modal',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './product-trash-modal.component.html',
  styleUrls: ['./product-trash-modal.component.css']
})
export class ProductTrashModalComponent implements OnInit {
  @Input() leadId!: number;
  @Output() close = new EventEmitter<void>();
  @Output() restored = new EventEmitter<void>();

  deletedProducts: LeadProduct[] = [];
  loading = true;
  error = '';
  restoringId: number | null = null;

  constructor(
    private api: ApiService,
    private cdr: ChangeDetectorRef
  ) {}

  ngOnInit(): void {
    this.fetchDeletedProducts();
  }

  fetchDeletedProducts(): void {
    this.loading = true;
    this.error = '';
    this.api.getDeletedLeadProducts(this.leadId).subscribe({
      next: (products) => {
        this.deletedProducts = products;
        this.loading = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Archive sync failed:', err);
        this.error = 'Unable to synchronize archive records. Please verify platform connectivity.';
        this.loading = false;
        this.cdr.detectChanges();
      }
    });
  }

  restoreProduct(productId: number): void {
    if (this.restoringId) return;
    this.restoringId = productId;
    
    this.api.restoreLeadProduct(productId).pipe(
      finalize(() => this.restoringId = null)
    ).subscribe({
      next: () => {
        this.deletedProducts = this.deletedProducts.filter(p => p.id !== productId);
        this.restored.emit();
        if (this.deletedProducts.length === 0) {
          // Optional: Auto-close if empty? Probably better to let user see empty state
        }
      },
      error: (err) => {
        console.error(err);
        alert('Failed to restore asset.');
      }
    });
  }

  closeModal(): void {
    this.close.emit();
  }
}
