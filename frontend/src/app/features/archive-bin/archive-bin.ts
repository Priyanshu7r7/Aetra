import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule, DatePipe } from '@angular/common';
import { RouterModule } from '@angular/router';
import { ApiService } from '../../core/services/api.service';

interface ArchiveItem {
  id: number;
  type: string;
  name: string;
  parent_id?: number;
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

  constructor(private apiService: ApiService, private cdr: ChangeDetectorRef, private zone: NgZone) {}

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
          this.error = 'Failed to load archive bin';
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
          // Remove from list immediately
          this.items = this.items.filter(i => i.id !== item.id || i.type !== item.type);
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          console.error('Failed to restore item:', err);
          alert('Failed to restore item. Please try again.');
          this.cdr.detectChanges();
        });
      }
    });
  }
}
