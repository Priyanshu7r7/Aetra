import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule, DatePipe } from '@angular/common';
import { RouterModule } from '@angular/router';
import { ApiService } from '../../core/services/api.service';
import { AuthService } from '../../core/services/auth.service';

interface ArchiveItem {
  id: number;
  type: string;
  name: string;
  parent_id?: number;
  deleted_by_name?: string;
  delete_reason?: string;
  deleted_at: string;
}

@Component({
  selector: 'app-archive-bin',
  standalone: true,
  imports: [CommonModule, RouterModule, DatePipe],
  templateUrl: './archive-bin.html',
  styleUrls: ['./archive-bin.css']
})
export class ArchiveBinComponent implements OnInit {
  items: ArchiveItem[] = [];
  isLoading = true;
  error: string | null = null;

  constructor(
    private apiService: ApiService,
    private authService: AuthService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone
  ) {}

  get canPermanentDelete(): boolean {
    const role = (this.authService.getUserRole() || '').toLowerCase();
    return role === 'firm_owner' || role === 'individual' || role === 'super_admin';
  }

  ngOnInit(): void {
    this.loadArchivedItems();
  }

  loadArchivedItems(): void {
    this.isLoading = true;
    this.error = null;
    this.apiService.getArchivedItems().subscribe({
      next: (data) => {
        this.zone.run(() => {
          this.items = data || [];
          this.isLoading = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.error = err?.error?.error || 'Failed to load archive bin';
          this.isLoading = false;
          this.cdr.detectChanges();
          console.error(err);
        });
      }
    });
  }

  restoreItem(item: ArchiveItem): void {
    const obs$ = item.type === 'Lead' 
      ? this.apiService.restoreLead(item.id)
      : this.apiService.restoreProduct(item.id);

    obs$.subscribe({
      next: () => {
        this.zone.run(() => {
          this.items = this.items.filter(i => i.id !== item.id || i.type !== item.type);
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          console.error('Failed to restore item:', err);
          alert(err?.error?.error || 'Failed to restore item. Please try again.');
          this.cdr.detectChanges();
        });
      }
    });
  }

  deleteItem(item: ArchiveItem): void {
    if (!this.canPermanentDelete) return;
    if (!confirm(`Are you sure you want to permanently delete this ${item.type.toLowerCase()}? This action cannot be undone.`)) {
      return;
    }

    const obs$ = item.type === 'Lead'
      ? this.apiService.permanentDeleteLead(item.id)
      : this.apiService.permanentDeleteLeadProduct(item.id);

    obs$.subscribe({
      next: () => {
        this.zone.run(() => {
          this.items = this.items.filter(i => i.id !== item.id || i.type !== item.type);
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          console.error('Failed to permanently delete item:', err);
          alert(err?.error?.error || 'Failed to delete item permanently. Please try again.');
          this.cdr.detectChanges();
        });
      }
    });
  }
}
