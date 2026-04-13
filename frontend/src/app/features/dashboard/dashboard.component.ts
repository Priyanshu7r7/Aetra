import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { ApiService } from '../../core/services/api.service';
import { Lead } from '../../core/models/lead.interface';
import { finalize, timeout } from 'rxjs/operators';
import { ConfirmService } from '../../shared/components/confirm-modal/confirm.service';
import { AuthService } from '../../core/services/auth.service';

@Component({
  selector: 'app-dashboard',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  templateUrl: './dashboard.component.html',
  styleUrl: './dashboard.component.css'
})
export class DashboardComponent implements OnInit {
  leads: Lead[] = [];
  
  newContactName = '';
  newProduct = '';
  newEmail = '';
  newMobileNo = '';
  newCountryCode = '+91';
  newCurrentPlatform = '';
  newLeadRole = 'Exporter';
  searchTerm = '';
  showModal = false;
  activeCard = '';
  isEditMode = false;
  isSaving = false;
  editingLeadId: number | null = null;
  
  // Multi-select state
  selectedIds = new Set<number>();
  
  // Recycle Bin state
  showRecycleBin = false;
  deletedLeads: Lead[] = [];
  isFetchingDeleted = false;
  
  // Sorting state
  sortKey: keyof Lead | 'entity' = 'entity';
  sortDir: 'asc' | 'desc' = 'asc';

  // Result cache to prevent CD loops
  internalFilteredLeads: Lead[] = [];

  // Analytics state
  analytics: any = { total_leads: 0, total_deals: 0, active_deals: 0, completed_deals: 0, verified_leads: 0, scam_leads: 0, total_docs: 0 };

  constructor(
    private api: ApiService,
    private http: HttpClient,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private confirmService: ConfirmService,
    private authService: AuthService
  ) {}

  ngOnInit() {
    this.fetchLeads();
    this.fetchDeletedLeads();
    this.fetchAnalytics();
  }

  get filteredLeads(): Lead[] {
    return this.internalFilteredLeads;
  }

  applyFilters() {
    const term = this.searchTerm.toLowerCase().trim();
    let result = [...this.leads];
    
    if (term) {
      result = result.filter(l => 
        l.contact_name?.toLowerCase().includes(term) ||
        l.email?.toLowerCase().includes(term) ||
        l.products?.some(p => p.product_name?.toLowerCase().includes(term))
      );
    }
    
    // Apply Sorting
    result.sort((a, b) => {
      let valA: any, valB: any;
      
      if (this.sortKey === 'entity') {
        valA = a.contact_name?.toLowerCase();
        valB = b.contact_name?.toLowerCase();
      } else {
        valA = (a as any)[this.sortKey];
        valB = (b as any)[this.sortKey];
      }
      
      if (valA < valB) return this.sortDir === 'asc' ? -1 : 1;
      if (valA > valB) return this.sortDir === 'asc' ? 1 : -1;
      return 0;
    });

    this.internalFilteredLeads = result;
  }

  toggleSort(key: any) {
    if (this.sortKey === key) {
      this.sortDir = this.sortDir === 'asc' ? 'desc' : 'asc';
    } else {
      this.sortKey = key;
      this.sortDir = 'asc';
    }
    this.applyFilters();
    this.cdr.detectChanges();
  }

  onSearchChange() {
    this.applyFilters();
    this.cdr.detectChanges();
  }

  fetchLeads() {
    this.api.getLeads().subscribe({
      next: (data) => {
        this.zone.run(() => {
          this.leads = data;
          this.applyFilters();
          this.cdr.detectChanges();
        });
      },
      error: (err) => console.error(err)
    });
  }

  openNewLeadModal() {
    this.showModal = true;
  }

  closeModal() {
    this.showModal = false;
    this.isEditMode = false;
    this.editingLeadId = null;
    this.newContactName = '';
    this.newProduct = '';
    this.newEmail = '';
    this.newMobileNo = '';
    this.newCurrentPlatform = '';
    this.newLeadRole = 'Exporter';
  }

  private formatTitleCase(str: string): string {
    if (!str) return '';
    return str
      .trim()
      .split(/\s+/) // handle multiple spaces
      .map(word => {
        if (!word) return '';
        return word.charAt(0).toUpperCase() + word.slice(1).toLowerCase();
      })
      .join(' ');
  }

  onContactNameChange() {
    this.newContactName = this.formatTitleCase(this.newContactName);
  }

  onProductChange() {
    // We don't title case here in real-time to avoid mess with commas, 
    // but we will do it in saveLead.
  }

  onPlatformChange() {
    this.newCurrentPlatform = this.formatTitleCase(this.newCurrentPlatform);
  }

  openEditModal(lead: Lead) {
    this.isEditMode = true;
    this.editingLeadId = lead.id;
    this.newContactName = lead.contact_name;
    this.newEmail = lead.email || '';
    this.newCurrentPlatform = lead.current_platform;
    this.newLeadRole = lead.lead_role;
    
    // Parse mobile number
    if (lead.mobile_no && lead.mobile_no.includes(' ')) {
      const parts = lead.mobile_no.split(' ');
      this.newCountryCode = parts[0];
      this.newMobileNo = parts.slice(1).join(' ');
    } else {
      this.newMobileNo = lead.mobile_no || '';
    }

    // Set product (using the main field since we don't allow editing products en-masse here yet)
    this.newProduct = (lead.products && lead.products.length > 0) ? lead.products.map(p => p.product_name).join(', ') : (lead.product || '');
    
    this.showModal = true;
    this.cdr.detectChanges();
  }

  saveLead() {
    if (!this.newContactName) return;
    
    const productNames = this.newProduct
      .split(',')
      .map(p => this.formatTitleCase(p.trim()))
      .filter(p => p !== '');

    const products = productNames.map(name => ({ product_name: name }));

    this.isSaving = true;

    if (this.isEditMode && this.editingLeadId) {
      this.api.updateLead(this.editingLeadId, {
        contact_name: this.formatTitleCase(this.newContactName),
        email: this.newEmail.trim().toLowerCase(),
        mobile_no: this.newCountryCode + ' ' + this.newMobileNo,
        current_platform: this.formatTitleCase(this.newCurrentPlatform),
        lead_role: this.newLeadRole
      }).pipe(
        timeout(15000),
        finalize(() => {
          this.zone.run(() => {
            this.isSaving = false;
            this.cdr.detectChanges();
          });
        })
      ).subscribe({
        next: () => {
          this.fetchLeads();
          this.closeModal();
          this.cdr.detectChanges();
        },
        error: (err) => {
          console.error('Update failed:', err);
          alert('Update failed. Please check if the Mobile Number is correctly formatted (+CountryCode Number).');
        }
      });
    } else {
      // Create logic
      this.api.createLead({
        contact_name: this.formatTitleCase(this.newContactName),
        email: this.newEmail.trim().toLowerCase(),
        product: productNames[0] || '', 
        products: products as any, 
        mobile_no: this.newCountryCode + ' ' + this.newMobileNo,
        current_platform: this.formatTitleCase(this.newCurrentPlatform),
        lead_role: this.newLeadRole,
        user_id: this.authService.getCurrentUser()?.id || 1 
      }).pipe(
        timeout(15000),
        finalize(() => {
          this.zone.run(() => {
            this.isSaving = false;
            this.cdr.detectChanges();
          });
        })
      ).subscribe({
        next: () => {
          this.fetchLeads();
          this.closeModal();
          this.cdr.detectChanges();
        },
        error: (err) => {
          console.error('Create failed:', err);
          alert('Failed to create lead. Please ensure the backend is restarted.');
        }
      });
    }
  }

  // Selection Logic
  toggleSelection(id: number) {
    if (this.selectedIds.has(id)) {
      this.selectedIds.delete(id);
    } else {
      this.selectedIds.add(id);
    }
    this.cdr.detectChanges();
  }

  toggleSelectAll() {
    if (this.selectedIds.size === this.leads.length) {
      this.selectedIds.clear();
    } else {
      this.leads.forEach(l => this.selectedIds.add(l.id));
    }
    this.cdr.detectChanges();
  }

  clearSelection() {
    this.selectedIds.clear();
    this.cdr.detectChanges();
  }

  async deleteSelected() {
    if (this.selectedIds.size === 0 || this.isSaving) return;
    
    const confirmed = await this.confirmService.confirm({
      title: 'Move to Recycle Bin?',
      message: `Are you sure you want to move ${this.selectedIds.size} leads to the Recycle Bin? They can be restored later.`,
      confirmLabel: 'Move to Bin',
      isDestructive: true
    });

    if (confirmed) {
      this.isSaving = true;
      const ids = Array.from(this.selectedIds);
      this.api.bulkDeleteLeads(ids).pipe(
        timeout(15000),
        finalize(() => {
          this.zone.run(() => {
            this.isSaving = false;
            this.clearSelection();
            this.cdr.detectChanges();
          });
        })
      ).subscribe({
        next: () => {
          this.fetchLeads();
          this.fetchDeletedLeads();
          this.cdr.detectChanges();
        },
        error: (err) => {
          console.error(err);
          this.zone.run(() => {
            alert('Operation failed or timed out. Please try again.');
          });
        }
      });
    }
  }

  // Recycle Bin Logic
  openRecycleBin() {
    this.showRecycleBin = true;
    this.fetchDeletedLeads();
  }

  closeRecycleBin() {
    this.showRecycleBin = false;
  }

  fetchDeletedLeads() {
    this.isFetchingDeleted = true;
    this.api.getDeletedLeads().pipe(
      timeout(15000),
      finalize(() => {
        this.isFetchingDeleted = false;
        this.cdr.detectChanges();
      })
    ).subscribe({
      next: (leads) => {
        this.zone.run(() => {
          this.deletedLeads = leads;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error('Failed to fetch deleted leads:', err);
        // Clear the deletedLeads array on error to show empty state/message
        this.deletedLeads = [];
        this.cdr.detectChanges();
      }
    });
  }

  restoreLead(id: number) {
    this.api.restoreLead(id).subscribe({
      next: () => {
        this.fetchDeletedLeads();
        this.fetchLeads();
      },
      error: (err) => console.error(err)
    });
  }

  async permanentDeleteLead(id: number) {
    const confirmed = await this.confirmService.confirm({
      title: 'Permanently Delete?',
      message: 'This action is irreversible. You will lose all data related to this lead.',
      confirmLabel: 'Delete Forever',
      isDestructive: true
    });

    if (confirmed) {
      this.api.permanentDeleteLead(id).subscribe({
        next: () => {
          this.fetchDeletedLeads();
        },
        error: (err) => console.error(err)
      });
    }
  }

  async emptyRecycleBin() {
    if (this.deletedLeads.length === 0 || this.isSaving) return;

    const confirmed = await this.confirmService.confirm({
      title: 'Empty Recycle Bin?',
      message: `Permanently delete all ${this.deletedLeads.length} items? This cannot be undone and 100% of data will be lost.`,
      confirmLabel: 'Empty All Now',
      isDestructive: true
    });

    if (confirmed) {
      this.isSaving = true;
      this.api.emptyRecycleBin().pipe(
        finalize(() => {
          this.isSaving = false;
          this.cdr.detectChanges();
        })
      ).subscribe({
        next: () => {
          this.fetchDeletedLeads();
        },
        error: (err) => {
          console.error('Empty Recycle Bin failed:', err);
          alert('Failed to empty recycle bin. Please ensure the backend is restarted.');
        }
      });
    }
  }

  async restoreAllLeads() {
    if (this.deletedLeads.length === 0 || this.isSaving) return;

    const confirmed = await this.confirmService.confirm({
      title: 'Restore All Leads?',
      message: `Do you want to restore all ${this.deletedLeads.length} leads back to the main dashboard?`,
      confirmLabel: 'Restore All Now',
      isDestructive: false
    });

    if (confirmed) {
      this.isSaving = true;
      this.api.restoreAllLeads().pipe(
        timeout(15000),
        finalize(() => {
          this.isSaving = false;
          this.cdr.detectChanges();
        })
      ).subscribe({
        next: () => {
          this.fetchDeletedLeads();
          this.fetchLeads();
        },
        error: (err) => {
          console.error('Restore All failed:', err);
          alert('Failed to restore leads. Please ensure the backend is restarted.');
        }
      });
    }
  }

  getRoleBadgeClass(role: string): string {
    const r = role ? role.toLowerCase() : '';
    if (r.includes('exporter')) return 'badge-exporter';
    if (r.includes('importer')) return 'badge-importer';
    if (r.includes('broker')) return 'badge-broker';
    if (r.includes('mandate')) return 'badge-mandate';
    return 'badge-other';
  }

  getPlatformBadgeClass(platform: string): string {
    const p = platform.toLowerCase();
    if(p.includes('linkedin')) return 'badge-linkedin';
    if(p.includes('whatsapp')) return 'badge-whatsapp';
    if(p.includes('go4')) return 'badge-go4worldbusiness';
    return 'badge-other';
  }

  getStatusBadgeClass(status: string): string {
    const s = status ? status.toLowerCase() : 'potential';
    switch (s) {
      case 'scam': return 'badge-danger';
      case 'suspicious': return 'badge-warning';
      case 'verified': return 'badge-success';
      default: return 'badge-potential';
    }
  }

  // ── Analytics (Phase 6) ──────────────────────────────────────
  fetchAnalytics() {
    this.api.getDashboardAnalytics().subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.analytics = data;
          this.cdr.detectChanges();
        });
      },
      error: () => {} // Fail silently — analytics are non-critical
    });
  }
}
