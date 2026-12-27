import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterModule } from '@angular/router';
import { HttpClient } from '@angular/common/http';
import { ApiService } from '../../core/services/api.service';
import { Lead } from '../../core/models/lead.interface';
import { CountrySelectComponent } from '../../shared/components/country-select/country-select.component';
import { finalize, timeout } from 'rxjs/operators';
import { ConfirmService } from '../../shared/components/confirm-modal/confirm.service';
import { AuthService } from '../../core/services/auth.service';
import { NotificationBellComponent } from '../../shared/components/notification-bell/notification-bell.component';
import { ComplianceDotComponent } from '../../shared/components/compliance-dot/compliance-dot.component';

@Component({
  selector: 'app-individual-dashboard',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, CountrySelectComponent, NotificationBellComponent, ComplianceDotComponent],
  templateUrl: './individual-dashboard.component.html',
  styleUrls: ['../dashboard/dashboard.css'] // Reusing common dashboard styles
})
export class IndividualDashboardComponent implements OnInit {
  leads: Lead[] = [];
  userName = '';

  showModal = false;
  newContactName = '';
  newProduct = '';
  newEmail = '';
  newMobileNo = '';
  newPhoneNo = '';
  newCountryCode = '+91';
  newCurrentPlatform = '';
  newLeadRole = 'Exporter';
  isSaving = false;
  isEditMode = false;
  editingLeadId: number | null = null;

  selectedIds = new Set<number>();
  showRecycleBin = false;
  deletedLeads: Lead[] = [];
  isFetchingDeleted = false;

  constructor(
    private api: ApiService,
    private http: HttpClient,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private confirmService: ConfirmService,
    private authService: AuthService,
    private router: Router
  ) { }

  ngOnInit() {
    this.userName = this.authService.getCurrentUser()?.name || 'Individual';
    this.fetchLeads();
    this.fetchDeletedLeads();
  }

  fetchLeads() {
    this.api.getLeads().subscribe({
      next: (data) => {
        this.zone.run(() => {
          this.leads = data;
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
    this.newPhoneNo = '';
    this.newCurrentPlatform = '';
    this.newLeadRole = 'Exporter';
  }

  private formatTitleCase(str: string): string {
    if (!str) return '';
    return str.trim().split(/\s+/).map(word => word.charAt(0).toUpperCase() + word.slice(1).toLowerCase()).join(' ');
  }

  saveLead() {
    if (!this.newContactName) return;
    const productNames = this.newProduct.split(',').map(p => this.formatTitleCase(p.trim())).filter(p => p !== '');
    const products = productNames.map(name => ({ product_name: name }));

    this.isSaving = true;

    if (this.isEditMode && this.editingLeadId) {
      this.api.updateLead(this.editingLeadId, {
        contact_name: this.formatTitleCase(this.newContactName),
        email: this.newEmail.trim().toLowerCase(),
        mobile_no: this.newCountryCode + ' ' + this.newMobileNo,
        phone_no: this.newPhoneNo ? (this.newCountryCode + ' ' + this.newPhoneNo) : '',
        current_platform: this.formatTitleCase(this.newCurrentPlatform),
        lead_role: this.newLeadRole
      }).pipe(finalize(() => { this.isSaving = false; this.cdr.detectChanges(); })).subscribe({
        next: () => { this.fetchLeads(); this.closeModal(); },
        error: (err) => console.error(err)
      });
    } else {
      this.api.createLead({
        contact_name: this.formatTitleCase(this.newContactName),
        email: this.newEmail.trim().toLowerCase(),
        product: productNames[0] || '',
        products: products as any,
        mobile_no: this.newCountryCode + ' ' + this.newMobileNo,
        phone_no: this.newPhoneNo ? (this.newCountryCode + ' ' + this.newPhoneNo) : '',
        current_platform: this.formatTitleCase(this.newCurrentPlatform),
        lead_role: this.newLeadRole,
        user_id: this.authService.getCurrentUser()?.id || 0
      }).pipe(finalize(() => { this.isSaving = false; this.cdr.detectChanges(); })).subscribe({
        next: () => { this.fetchLeads(); this.closeModal(); },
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
              this.zone.run(() => {
                this.closeModal();
              });
            }
          } else {
            alert('Failed to create lead. Please ensure the backend is restarted.');
          }
        }
      });
    }
  }

  openEditModal(lead: Lead) {
    this.isEditMode = true;
    this.editingLeadId = lead.id;
    this.newContactName = lead.contact_name;
    this.newEmail = lead.email || '';
    this.newCurrentPlatform = lead.current_platform;
    this.newLeadRole = lead.lead_role;
    if (lead.mobile_no && lead.mobile_no.includes(' ')) {
      const parts = lead.mobile_no.split(' ');
      this.newCountryCode = parts[0];
      this.newMobileNo = parts.slice(1).join(' ');
    } else { this.newMobileNo = lead.mobile_no || ''; }

    if (lead.phone_no && lead.phone_no.includes(' ')) {
      const parts = lead.phone_no.split(' ');
      this.newPhoneNo = parts.slice(1).join(' ');
    } else { this.newPhoneNo = lead.phone_no || ''; }

    this.newProduct = (lead.products && lead.products.length > 0) ? lead.products.map(p => p.product_name).join(', ') : (lead.product || '');
    this.showModal = true;
    this.cdr.detectChanges();
  }

  toggleSelection(id: number) {
    if (this.selectedIds.has(id)) this.selectedIds.delete(id);
    else this.selectedIds.add(id);
    this.cdr.detectChanges();
  }

  toggleSelectAll() {
    if (this.selectedIds.size === this.leads.length) this.selectedIds.clear();
    else this.leads.forEach(l => this.selectedIds.add(l.id));
    this.cdr.detectChanges();
  }

  clearSelection() { this.selectedIds.clear(); this.cdr.detectChanges(); }

  async deleteSelected() {
    if (this.selectedIds.size === 0 || this.isSaving) return;
    const confirmed = await this.confirmService.confirm({
      title: 'Move to Recycle Bin?',
      message: `Are you sure you want to move ${this.selectedIds.size} leads to the Recycle Bin?`,
      confirmLabel: 'Move to Bin',
      isDestructive: true
    });

    if (confirmed) {
      this.isSaving = true;
      const ids = Array.from(this.selectedIds);
      this.api.bulkDeleteLeads(ids).pipe(timeout(15000), finalize(() => { this.isSaving = false; this.clearSelection(); this.cdr.detectChanges(); })).subscribe({
        next: () => { this.fetchLeads(); this.fetchDeletedLeads(); },
        error: (err) => console.error(err)
      });
    }
  }

  openRecycleBin() { this.showRecycleBin = true; this.fetchDeletedLeads(); }
  closeRecycleBin() { this.showRecycleBin = false; }

  fetchDeletedLeads() {
    this.isFetchingDeleted = true;
    this.api.getDeletedLeads().pipe(finalize(() => { this.isFetchingDeleted = false; this.cdr.detectChanges(); })).subscribe({
      next: (leads) => { this.deletedLeads = leads; this.cdr.detectChanges(); },
      error: (err) => { console.error(err); this.deletedLeads = []; }
    });
  }

  restoreLead(id: number) { this.api.restoreLead(id).subscribe({ next: () => { this.fetchDeletedLeads(); this.fetchLeads(); }, error: (err) => console.error(err) }); }
  async permanentDeleteLead(id: number) {
    const confirmed = await this.confirmService.confirm({ title: 'Permanently Delete?', message: 'Irreversible action.', confirmLabel: 'Delete Forever', isDestructive: true });
    if (confirmed) this.api.permanentDeleteLead(id).subscribe({ next: () => this.fetchDeletedLeads(), error: (err) => console.error(err) });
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
}
