import { Component, EventEmitter, Input, OnInit, Output, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ApiService } from '../../../../core/services/api.service';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { finalize } from 'rxjs/operators';
import { ConfirmService } from '../../../../shared/components/confirm-modal/confirm.service';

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
    private cdr: ChangeDetectorRef,
    private confirm: ConfirmService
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
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error(err);
      }
    });
  }

  async permanentDeleteProduct(productId: number): Promise<void> {
    const confirmed = await this.confirm.confirm({
      title: 'Permanently Erase Asset?',
      message: 'This action cannot be undone. The product and all its associated data will be permanently deleted.',
      confirmLabel: 'Erase',
      cancelLabel: 'Cancel',
      isDestructive: true,
      type: 'danger'
    });

    if (!confirmed) return;
    if (this.restoringId) return;
    this.restoringId = productId;

    this.api.permanentDeleteLeadProduct(productId).pipe(
      finalize(() => {
        this.restoringId = null;
        this.cdr.detectChanges();
      })
    ).subscribe({
      next: () => {
        this.deletedProducts = this.deletedProducts.filter(p => p.id !== productId);
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error(err);
      }
    });
  }

  async restoreAll(): Promise<void> {
    if (this.deletedProducts.length === 0 || this.restoringId) return;

    const confirmed = await this.confirm.confirm({
      title: 'Restore All Assets?',
      message: 'This will return all archived products to the main workspace.',
      confirmLabel: 'Restore All',
      cancelLabel: 'Cancel',
      type: 'info'
    });

    if (!confirmed) return;
    
    this.loading = true;
    this.api.restoreAllLeadProducts(this.leadId).pipe(
      finalize(() => {
        this.loading = false;
        this.cdr.detectChanges();
      })
    ).subscribe({
      next: () => {
        this.deletedProducts = [];
        this.restored.emit();
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error(err);
      }
    });
  }

  async deleteAll(): Promise<void> {
    if (this.deletedProducts.length === 0 || this.restoringId) return;

    const confirmed = await this.confirm.confirm({
      title: 'Empty Archive Permanently?',
      message: 'This will permanently erase ALL archived products for this lead. This action is irreversible.',
      confirmLabel: 'Erase All',
      cancelLabel: 'Cancel',
      isDestructive: true,
      type: 'danger'
    });

    if (!confirmed) return;
    
    this.loading = true;
    this.api.deleteAllLeadProducts(this.leadId).pipe(
      finalize(() => {
        this.loading = false;
        this.cdr.detectChanges();
      })
    ).subscribe({
      next: () => {
        this.deletedProducts = [];
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error(err);
      }
    });
  }

  closeModal(): void {
    this.close.emit();
  }
}
