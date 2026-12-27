import {
  ChangeDetectorRef,
  Component,
  EventEmitter,
  HostListener,
  Input,
  NgZone,
  OnInit,
  Optional,
  Output,
} from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { forkJoin, of } from 'rxjs';
import { catchError, finalize } from 'rxjs/operators';
import { ApiService } from '../../../../core/services/api.service';
import { AuthService } from '../../../../core/services/auth.service';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { ConfirmService } from '../../../../shared/components/confirm-modal/confirm.service';
import { formatDealCode } from '../../../../core/utils/deal-format.util';
import { PIPELINE_STAGES } from '../../../../core/constants/pipeline.constants';

@Component({
  selector: 'app-product-trash-modal',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './product-trash-modal.component.html',
  styleUrls: ['./product-trash-modal.component.css'],
})
export class ProductTrashModalComponent implements OnInit {
  @Input() leadId!: number;
  @Output() close = new EventEmitter<void>();
  @Output() restored = new EventEmitter<void>();

  deletedProducts: LeadProduct[] = [];
  loading = true;
  error = '';
  restoringId: number | null = null;
  bulkBusy = false;

  searchQuery = '';
  activeDealId: number | null = null;
  selectedIds = new Set<number>();

  constructor(
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    private confirm: ConfirmService,
    private zone: NgZone,
    @Optional() private authService?: AuthService
  ) {}

  get canPermanentDelete(): boolean {
    if (!this.authService) return true;
    const role = (this.authService.getUserRole() || '').toLowerCase();
    return role === 'firm_owner' || role === 'individual' || role === 'super_admin';
  }

  ngOnInit(): void {
    this.fetchDeletedProducts();
  }

  get filteredProducts(): LeadProduct[] {
    const q = this.searchQuery.trim().toLowerCase();
    if (!q) return this.deletedProducts;
    return this.deletedProducts.filter((p) => {
      const code = this.formatDealCode(p).toLowerCase();
      return (
        code.includes(q) ||
        (p.product_name || '').toLowerCase().includes(q) ||
        (p.category || '').toLowerCase().includes(q) ||
        (p.sub_category || '').toLowerCase().includes(q) ||
        (p.hs_code || '').toLowerCase().includes(q) ||
        (p.destination_port || '').toLowerCase().includes(q) ||
        (p.destination_country || '').toLowerCase().includes(q) ||
        (p.origin_country || '').toLowerCase().includes(q)
      );
    });
  }

  get activeDeal(): LeadProduct | null {
    const list = this.filteredProducts;
    if (list.length === 0) return null;
    if (this.activeDealId !== null) {
      const match = list.find((p) => p.id === this.activeDealId);
      if (match) return match;
    }
    return list[0];
  }

  onSearchChange(): void {
    const list = this.filteredProducts;
    if (list.length > 0 && !list.some((p) => p.id === this.activeDealId)) {
      this.activeDealId = list[0].id;
    }
  }

  selectDeal(p: LeadProduct): void {
    this.activeDealId = p.id;
  }

  toggleCheck(id: number, ev?: Event): void {
    ev?.stopPropagation();
    if (this.selectedIds.has(id)) {
      this.selectedIds.delete(id);
    } else {
      this.selectedIds.add(id);
    }
  }

  isSelected(id: number): boolean {
    return this.selectedIds.has(id);
  }

  formatDealCode(p: LeadProduct): string {
    return formatDealCode(p);
  }

  formatShortDate(raw?: string | null): string {
    if (!raw) return 'Archived';
    const ms = Date.parse(raw);
    if (!Number.isFinite(ms)) return 'Archived';
    const d = new Date(ms);
    const now = new Date();
    if (
      d.getFullYear() === now.getFullYear() &&
      d.getMonth() === now.getMonth() &&
      d.getDate() === now.getDate()
    ) {
      return 'Today';
    }
    return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
  }

  formatFullDate(raw?: string | null): string {
    if (!raw) return '—';
    const ms = Date.parse(raw);
    if (!Number.isFinite(ms)) return '—';
    return new Date(ms).toLocaleDateString('en-GB', {
      day: 'numeric',
      month: 'short',
      year: 'numeric',
    });
  }

  formatQuantity(p: LeadProduct): string {
    const qty = Number(p.estimated_qty);
    if (!Number.isFinite(qty) || qty <= 0) return 'Not set';
    const formatted = qty.toLocaleString('en-US');
    return p.estimated_qty_unit ? `${formatted} ${p.estimated_qty_unit}` : formatted;
  }

  formatRouteText(p: LeadProduct): string {
    const origin = (p.origin_country || '').trim() || 'Origin';
    const dest =
      (p.destination_port || '').trim() ||
      (p.destination_country || '').trim() ||
      'Destination';
    return `${origin} → ${dest}`;
  }

  getStageLabel(stageNum?: number): string {
    const s = Number(stageNum) || 1;
    const found = PIPELINE_STAGES.find((st) => st.id === s);
    return found ? `Stage ${s}/7 · ${found.label}` : `Stage ${s}/7`;
  }

  @HostListener('window:keydown', ['$event'])
  onKeydown(ev: KeyboardEvent): void {
    const target = ev.target as HTMLElement | null;
    const inInput = (target?.tagName || '').toUpperCase() === 'INPUT';

    if (ev.key === 'Escape') {
      ev.preventDefault();
      ev.stopPropagation();
      this.closeModal();
      return;
    }

    const list = this.filteredProducts;
    if (list.length === 0) return;

    if (ev.key === 'ArrowDown' || ev.key === 'ArrowUp') {
      ev.preventDefault();
      const curIdx = this.activeDeal ? list.findIndex((p) => p.id === this.activeDeal!.id) : -1;
      const nextIdx =
        ev.key === 'ArrowDown'
          ? Math.min(list.length - 1, curIdx + 1)
          : Math.max(0, curIdx <= 0 ? 0 : curIdx - 1);
      this.activeDealId = list[nextIdx].id;
      return;
    }

    if (ev.key === ' ' && !inInput && this.activeDeal) {
      ev.preventDefault();
      this.toggleCheck(this.activeDeal.id);
      return;
    }

    if (ev.key === 'Enter' && !inInput && this.activeDeal && (target?.tagName || '').toUpperCase() !== 'BUTTON') {
      ev.preventDefault();
      this.restoreProduct(this.activeDeal.id);
    }
  }

  fetchDeletedProducts(): void {
    this.loading = true;
    this.error = '';
    this.api.getDeletedLeadProducts(this.leadId).subscribe({
      next: (products) => {
        this.zone.run(() => {
          this.deletedProducts = products || [];
          this.selectedIds.clear();
          this.activeDealId = this.deletedProducts[0]?.id ?? null;
          this.loading = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error('Archive sync failed:', err);
        this.zone.run(() => {
          this.error = 'Unable to load archived deals. Please verify connectivity.';
          this.loading = false;
          this.cdr.detectChanges();
        });
      },
    });
  }

  restoreProduct(productId: number): void {
    if (this.restoringId || this.bulkBusy) return;
    this.restoringId = productId;

    this.api
      .restoreLeadProduct(productId)
      .pipe(
        finalize(() => {
          this.zone.run(() => {
            this.restoringId = null;
            this.cdr.detectChanges();
          });
        })
      )
      .subscribe({
        next: () => {
          this.zone.run(() => {
            this.removeDeletedLocally([productId]);
            this.restored.emit();
            this.cdr.detectChanges();
          });
        },
        error: (err) => console.error(err),
      });
  }

  async permanentDeleteProduct(productId: number): Promise<void> {
    if (this.restoringId || this.bulkBusy) return;
    const confirmed = await this.confirm.confirm({
      title: 'Erase Deal Permanently?',
      message: 'This action cannot be undone. This deal and all associated records will be permanently deleted.',
      confirmLabel: 'Erase Permanently',
      cancelLabel: 'Cancel',
      isDestructive: true,
      type: 'danger',
    });

    if (!confirmed) return;
    this.restoringId = productId;

    this.api
      .permanentDeleteLeadProduct(productId)
      .pipe(
        finalize(() => {
          this.zone.run(() => {
            this.restoringId = null;
            this.cdr.detectChanges();
          });
        })
      )
      .subscribe({
        next: () => {
          this.zone.run(() => {
            this.removeDeletedLocally([productId]);
            this.restored.emit();
            this.cdr.detectChanges();
          });
        },
        error: (err) => console.error(err),
      });
  }

  restoreSelected(): void {
    const ids = Array.from(this.selectedIds);
    if (ids.length === 0 || this.bulkBusy || this.restoringId) return;
    this.bulkBusy = true;

    forkJoin(
      ids.map((id) =>
        this.api.restoreLeadProduct(id).pipe(catchError(() => of(null)))
      )
    )
      .pipe(
        finalize(() => {
          this.zone.run(() => {
            this.bulkBusy = false;
            this.cdr.detectChanges();
          });
        })
      )
      .subscribe(() => {
        this.zone.run(() => {
          this.removeDeletedLocally(ids);
          this.restored.emit();
          this.cdr.detectChanges();
        });
      });
  }

  async deleteSelected(): Promise<void> {
    const ids = Array.from(this.selectedIds);
    if (ids.length === 0 || this.bulkBusy || this.restoringId) return;
    const confirmed = await this.confirm.confirm({
      title: `Erase ${ids.length} Selected Deal${ids.length === 1 ? '' : 's'}?`,
      message: 'This action cannot be undone. Selected deals will be permanently deleted.',
      confirmLabel: 'Erase Selected',
      cancelLabel: 'Cancel',
      isDestructive: true,
      type: 'danger',
    });
    if (!confirmed) return;

    this.bulkBusy = true;
    forkJoin(
      ids.map((id) =>
        this.api.permanentDeleteLeadProduct(id).pipe(catchError(() => of(null)))
      )
    )
      .pipe(
        finalize(() => {
          this.zone.run(() => {
            this.bulkBusy = false;
            this.cdr.detectChanges();
          });
        })
      )
      .subscribe(() => {
        this.zone.run(() => {
          this.removeDeletedLocally(ids);
          this.restored.emit();
          this.cdr.detectChanges();
        });
      });
  }

  async restoreAll(): Promise<void> {
    if (this.deletedProducts.length === 0 || this.restoringId || this.bulkBusy) return;

    const confirmed = await this.confirm.confirm({
      title: 'Restore All Archived Deals?',
      message: 'All archived deals will return to the counterparty workspace with documents, sanctions checks, and notes intact.',
      confirmLabel: 'Restore All',
      cancelLabel: 'Cancel',
      type: 'info',
    });

    if (!confirmed) return;

    this.loading = true;
    this.api
      .restoreAllLeadProducts(this.leadId)
      .pipe(
        finalize(() => {
          this.zone.run(() => {
            this.loading = false;
            this.cdr.detectChanges();
          });
        })
      )
      .subscribe({
        next: () => {
          this.zone.run(() => {
            this.deletedProducts = [];
            this.selectedIds.clear();
            this.activeDealId = null;
            this.restored.emit();
            this.cdr.detectChanges();
          });
        },
        error: (err) => console.error(err),
      });
  }

  async deleteAll(): Promise<void> {
    if (this.deletedProducts.length === 0 || this.restoringId || this.bulkBusy) return;

    const confirmed = await this.confirm.confirm({
      title: 'Empty Archive Permanently?',
      message: 'This will permanently erase ALL archived deals for this contact. This action is irreversible.',
      confirmLabel: 'Empty Bin',
      cancelLabel: 'Cancel',
      isDestructive: true,
      type: 'danger',
    });

    if (!confirmed) return;

    this.loading = true;
    this.api
      .deleteAllLeadProducts(this.leadId)
      .pipe(
        finalize(() => {
          this.zone.run(() => {
            this.loading = false;
            this.cdr.detectChanges();
          });
        })
      )
      .subscribe({
        next: () => {
          this.zone.run(() => {
            this.deletedProducts = [];
            this.selectedIds.clear();
            this.activeDealId = null;
            this.restored.emit();
            this.cdr.detectChanges();
          });
        },
        error: (err) => console.error(err),
      });
  }

  private removeDeletedLocally(ids: number[]): void {
    const idSet = new Set(ids);
    this.deletedProducts = this.deletedProducts.filter((p) => !idSet.has(p.id));
    for (const id of ids) {
      this.selectedIds.delete(id);
    }
    this.activeDealId = this.filteredProducts[0]?.id ?? null;
  }

  closeModal(): void {
    if (this.bulkBusy) return;
    this.close.emit();
  }
}
