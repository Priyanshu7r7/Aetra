import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { HttpClient } from '@angular/common/http';
import { AuthService } from '../../core/services/auth.service';
import { ApiService } from '../../core/services/api.service';
import { BillingService } from '../../core/services/billing.service';
import { Router } from '@angular/router';

import { FormsModule } from '@angular/forms';
import { AdminBillingPanelComponent } from './billing-panel/admin-billing-panel.component';

@Component({
  selector: 'app-admin-dashboard',
  standalone: true,
  imports: [CommonModule, FormsModule, AdminBillingPanelComponent],
  templateUrl: './admin-dashboard.component.html',
  styleUrls: ['./admin-dashboard.component.css']
})
export class AdminDashboardComponent implements OnInit {
  platformTenants: any[] = [];
  filteredTenants: any[] = [];
  loading = true;
  searchTerm = '';
  userName = '';
  userInitial = '';
  activeTab = 'dashboard'; // 'dashboard', 'buyers', 'billing'
  openUpgradeLeadsCount = 0;

  // Buyers State
  buyers: any[] = [];
  loadingBuyers = false;

  // Compliance State
  pendingUpdates: any[] = [];
  loadingUpdates = false;

  // Modal state
  showDeleteModal = false;
  ownerToDelete: any = null;
  deleting = false;

  // Edit Modal State
  showEditModal = false;
  tenantToEdit: any = null;
  editName = '';
  editEmail = '';
  savingEdit = false;

  constructor(
    private authService: AuthService,
    private apiService: ApiService,
    private billingService: BillingService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private router: Router
  ) {}

  ngOnInit() {
    const user = this.authService.getCurrentUser();
    if (user) {
      this.userName = user.name || 'Admin';
      this.userInitial = this.userName.charAt(0).toUpperCase();
    }
    this.fetchTenants();
    this.fetchPendingUpdates();
    this.fetchBuyers();
    this.billingService.listUpgradeRequests('OPEN').subscribe({
      next: (rows) => this.zone.run(() => {
        this.openUpgradeLeadsCount = (rows || []).length;
        this.cdr.detectChanges();
      }),
      error: () => {}
    });
  }

  logout() {
    this.authService.logout();
    this.router.navigate(['/auth']);
  }

  fetchTenants() {
    this.loading = true;
    this.apiService.getPlatformTenants().subscribe({
      next: (data) => {
        this.zone.run(() => {
          try {
            this.platformTenants = data || [];
            this.applyFilter();
          } catch (err) {
            console.error('Error processing platform tenants:', err);
          } finally {
            this.loading = false;
            this.cdr.detectChanges();
          }
        });
      },
      error: (err) => {
        console.error('Failed to fetch platform tenants:', err);
        this.zone.run(() => {
          this.loading = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  applyFilter() {
    const term = this.searchTerm?.trim().toLowerCase();
    
    if (!term) {
      this.filteredTenants = [...this.platformTenants];
    } else {
      this.filteredTenants = this.platformTenants.filter(owner => {
        const name = (owner.name || '').toLowerCase();
        const email = (owner.email || '').toLowerCase();
        return name.includes(term) || email.includes(term);
      });
    }
    this.cdr.detectChanges();
  }

  onSearch(event: any) {
    this.searchTerm = event.target.value;
    this.applyFilter();
  }

  // Top Navigation
  setActiveTab(tab: string, event: Event) {
    event.preventDefault();
    this.activeTab = tab;
  }

  // Compliance Methods
  fetchPendingUpdates() {
    this.loadingUpdates = true;
    this.apiService.getPendingComplianceUpdates().subscribe({
      next: (data) => {
        this.zone.run(() => {
          this.pendingUpdates = data || [];
          this.loadingUpdates = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error('Failed to fetch pending updates', err);
        this.zone.run(() => {
          this.loadingUpdates = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  approveUpdate(id: number) {
    this.apiService.approveComplianceUpdate(id).subscribe({
      next: () => {
        this.zone.run(() => {
          this.pendingUpdates = this.pendingUpdates.filter(u => u.ID !== id && u.id !== id);
          this.cdr.detectChanges();
          alert('Rule Approved and deployed to live Database!');
        });
      },
      error: (err) => {
        console.error('Failed to approve update', err);
        alert('Failed to approve update');
      }
    });
  }

  triggerScraper() {
    alert('Scraper triggered in the background. It will use Zero-Growth hashing to minimize API calls.');
    this.apiService.triggerScraper().subscribe();
  }

  parseJSON(jsonStr: string): any {
    try {
      return JSON.parse(jsonStr);
    } catch {
      return {};
    }
  }

  formatDate(dateStr: string): string {
    if (!dateStr) return '';
    return new Date(dateStr).toLocaleString();
  }

  fetchBuyers() {
    this.loadingBuyers = true;
    this.apiService.getBuyers().subscribe({
      next: (data) => {
        this.buyers = data || [];
        this.loadingBuyers = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Failed to fetch buyers:', err);
        this.loadingBuyers = false;
        this.cdr.detectChanges();
      }
    });
  }

  exportBuyersExcel() {
    // Generate file download link from API
    const token = this.authService.getToken();
    const url = `${this.apiService.apiUrl}/admin/buyers/export`;
    
    // Perform fetch with Auth header
    fetch(url, {
      method: 'GET',
      headers: {
        'Authorization': `Bearer ${token}`
      }
    })
    .then(response => response.blob())
    .then(blob => {
      const windowUrl = window.URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = windowUrl;
      a.download = 'buyers.xlsx';
      document.body.appendChild(a);
      a.click();
      a.remove();
      window.URL.revokeObjectURL(windowUrl);
    })
    .catch(err => console.error('Export failed', err));
  }

  // Delete Modal Methods
  confirmDelete(owner: any) {
    this.ownerToDelete = owner;
    this.showDeleteModal = true;
  }

  closeModal() {
    this.showDeleteModal = false;
    this.ownerToDelete = null;
  }

  // Edit Modal Methods
  openEditModal(owner: any) {
    this.tenantToEdit = owner;
    this.editName = owner.name || '';
    this.editEmail = owner.email || '';
    this.showEditModal = true;
  }

  closeEditModal() {
    this.showEditModal = false;
    this.tenantToEdit = null;
    this.editName = '';
    this.editEmail = '';
  }

  saveEdit() {
    if (!this.tenantToEdit) return;
    this.savingEdit = true;
    
    const updateData = {
      name: this.editName,
      email: this.editEmail
    };
    
    this.apiService.updateUser(this.tenantToEdit.id || this.tenantToEdit.ID, updateData).subscribe({
      next: (updatedUser) => {
        this.zone.run(() => {
          this.tenantToEdit.name = updatedUser.name || this.editName;
          this.tenantToEdit.email = updatedUser.email || this.editEmail;
          this.applyFilter();
          this.savingEdit = false;
          this.closeEditModal();
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error('Failed to update account:', err);
        this.zone.run(() => {
          this.savingEdit = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  stopPropagation(event: Event) {
    event.stopPropagation();
  }

  deleteFirmOwner() {
    if (!this.ownerToDelete) return;
    
    this.deleting = true;
    // Use .id (mapped from backend JSON) instead of .ID
    const id = this.ownerToDelete.id || this.ownerToDelete.ID;
    
    this.apiService.deleteUser(id).subscribe({
      next: () => {
        this.zone.run(() => {
          this.platformTenants = this.platformTenants.filter(o => (o.id || o.ID) !== id);
          this.applyFilter();
          this.deleting = false;
          this.closeModal();
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error('Delete failed', err);
        this.deleting = false;
        this.cdr.detectChanges();
      }
    });
  }

  toggleStatus(owner: any) {
    // Logic for suspending/activating could go here
    // For now, let's just log it
    console.log('Toggle status for', owner.name);
  }

  getInitial(name: string): string {
    return name ? name.charAt(0).toUpperCase() : '?';
  }

  getTimeSince(dateStr: string): string {
    const date = new Date(dateStr);
    const now = new Date();
    const diffMs = now.getTime() - date.getTime();
    const days = Math.floor(diffMs / (1000 * 60 * 60 * 24));
    if (days === 0) return 'Today';
    if (days === 1) return 'Yesterday';
    return `${days} days ago`;
  }
}
