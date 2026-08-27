import { Component, OnInit, OnDestroy, ChangeDetectorRef, NgZone } from '@angular/core';
import { Subscription } from 'rxjs';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterModule } from '@angular/router';
import { ApiService } from '../../core/services/api.service';
import { Lead } from '../../core/models/lead.interface';
import { finalize, timeout } from 'rxjs/operators';
import { ConfirmService } from '../../shared/components/confirm-modal/confirm.service';
import { AuthService } from '../../core/services/auth.service';
import { ShortcutService } from '../../core/services/shortcut.service';
import { ThemeService } from '../../core/services/theme.service';
import { ComplianceDotComponent } from '../../shared/components/compliance-dot/compliance-dot.component';

@Component({
  selector: 'app-contacts',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, ComplianceDotComponent],
  templateUrl: './contacts.component.html',
  styleUrl: './contacts.component.css'
})
export class ContactsComponent implements OnInit, OnDestroy {
  leads: Lead[] = [];

  newOrganizationName = '';
  newContactName = '';
  newEmail = '';
  newMobileNo = '';
  newCountryCode = '+91';
  newCurrentPlatform = '';
  newLeadRole = 'Exporter';
  searchTerm = '';
  showModal = false;
  isEditMode = false;
  isSaving = false;
  editingLeadId: number | null = null;

  // Multi-select state
  selectedIds = new Set<number>();

  // Sorting state
  sortKey: keyof Lead | 'entity' = 'entity';
  sortDir: 'asc' | 'desc' = 'asc';

  // Result cache to prevent CD loops
  internalFilteredLeads: Lead[] = [];

  private shortcutSub?: Subscription;

  constructor(
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private confirmService: ConfirmService,
    private shortcutService: ShortcutService,
    public authService: AuthService,
    private router: Router,
    public themeService: ThemeService
  ) { }

  ngOnInit() {
    this.fetchLeads();

    this.shortcutSub = this.shortcutService.shortcuts$.subscribe(action => {
      if (action === 'NEW_CONTACT') {
        this.openNewLeadModal();
      }
      if (action === 'CLOSE') {
        this.closeModal();
      }
    });
  }

  ngOnDestroy() {
    this.shortcutSub?.unsubscribe();
  }

  get filteredLeads(): Lead[] {
    return this.internalFilteredLeads;
  }

  applyFilters() {
    const term = this.searchTerm.toLowerCase().trim();
    let result = [...this.leads];

    if (term) {
      result = result.filter(l =>
        l.organization_name?.toLowerCase().includes(term) ||
        l.contact_name?.toLowerCase().includes(term) ||
        l.email?.toLowerCase().includes(term) ||
        l.products?.some(p => p.product_name?.toLowerCase().includes(term))
      );
    }

    // Apply Sorting
    result.sort((a, b) => {
      let valA: any, valB: any;

      if (this.sortKey === 'entity') {
        valA = a.organization_name?.toLowerCase() || a.contact_name?.toLowerCase();
        valB = b.organization_name?.toLowerCase() || b.contact_name?.toLowerCase();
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
    this.newOrganizationName = '';
    this.newContactName = '';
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

  onOrganizationNameChange() {
    this.newOrganizationName = this.formatTitleCase(this.newOrganizationName);
  }

  onPlatformChange() {
    this.newCurrentPlatform = this.formatTitleCase(this.newCurrentPlatform);
  }

  openEditModal(lead: Lead) {
    this.isEditMode = true;
    this.editingLeadId = lead.id;
    this.newOrganizationName = lead.organization_name || '';
    this.newContactName = lead.contact_name;
    this.newEmail = lead.email || '';
    this.newCurrentPlatform = lead.current_platform;
    this.newLeadRole = lead.lead_role;

    if (lead.mobile_no && lead.mobile_no.includes(' ')) {
      const parts = lead.mobile_no.split(' ');
      this.newCountryCode = parts[0];
      this.newMobileNo = parts.slice(1).join(' ');
    } else {
      this.newMobileNo = lead.mobile_no || '';
    }

    this.showModal = true;
    this.cdr.detectChanges();
  }

  saveLead() {
    if (!this.newOrganizationName || !this.newContactName) return;
    const products: any[] = [];
    this.isSaving = true;

    if (this.isEditMode && this.editingLeadId) {
      this.api.updateLead(this.editingLeadId, {
        organization_name: this.formatTitleCase(this.newOrganizationName),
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
          alert('Update failed. Please check if the Mobile Number is correctly formatted.');
        }
      });
    } else {
      this.api.createLead({
        organization_name: this.formatTitleCase(this.newOrganizationName),
        contact_name: this.formatTitleCase(this.newContactName),
        email: this.newEmail.trim().toLowerCase(),
        product: '',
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
        error: async (err) => {
          console.error('Create failed:', err);
          if (err.status === 409 && err.error && err.error.existing_lead_id) {
            const confirmed = await this.confirmService.confirm({
              title: 'Lead Already Exists',
              message: err.error.error + ' Would you like to view this existing lead now?',
              confirmLabel: 'View Existing Lead',
              isDestructive: false
            });
            if (confirmed) {
              this.zone.run(() => {
                this.router.navigate(['lead', err.error.existing_lead_id]);
                this.closeModal();
              });
            } else {
              this.zone.run(() => this.closeModal());
            }
          } else {
            alert('Failed to create lead.');
          }
        }
      });
    }
  }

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

  isExportingCSV = false;

  exportToCSV() {
    this.isExportingCSV = true;
    this.cdr.detectChanges();
    this.api.exportDealsCSV().subscribe({
      next: (blob) => {
        const url = window.URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        const filename = `Revoxim_Deals_${new Date().toISOString().split('T')[0]}.csv`;
        a.download = filename;
        document.body.appendChild(a);
        a.click();
        window.URL.revokeObjectURL(url);
        a.remove();
        this.isExportingCSV = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('CSV Export failed', err);
        alert('Failed to export CSV.');
        this.isExportingCSV = false;
        this.cdr.detectChanges();
      }
    });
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
    if (p.includes('linkedin')) return 'badge-linkedin';
    if (p.includes('whatsapp')) return 'badge-whatsapp';
    if (p.includes('go4')) return 'badge-go4worldbusiness';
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

  getHealthColor(score: number): string {
    if (score >= 80) return '#22c55e'; 
    if (score >= 50) return '#f59e0b'; 
    return '#ef4444'; 
  }
}
