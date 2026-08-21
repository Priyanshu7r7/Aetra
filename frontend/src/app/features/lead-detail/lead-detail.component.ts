import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule, Location } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterModule, Router } from '@angular/router';
import { ApiService } from '../../core/services/api.service';
import { ConfirmService } from '../../shared/components/confirm-modal/confirm.service';
import { ToastService } from '../../core/services/toast.service';
import { Lead } from '../../core/models/lead.interface';
import { LeadProduct } from '../../core/models/lead-product.interface';
import { ProductDocument } from '../../core/models/product-document.interface';
import { finalize, debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { Subject } from 'rxjs';
import { PIPELINE_STAGES } from '../../core/constants/pipeline.constants';
import { ProductTrashModalComponent } from './components/product-trash-modal/product-trash-modal.component';
import { AddDealWizardComponent, AddDealDraft, blankDraft } from './components/add-deal-wizard/add-deal-wizard.component';
import { EditDealModalComponent } from './components/edit-deal-modal/edit-deal-modal.component';
import { EmptyStateComponent } from '../../shared/components/empty-state/empty-state.component';
import { ComplianceDotComponent } from '../../shared/components/compliance-dot/compliance-dot.component';

@Component({
  selector: 'app-lead-detail',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, ProductTrashModalComponent, AddDealWizardComponent, EditDealModalComponent, EmptyStateComponent, ComplianceDotComponent],
  templateUrl: './lead-detail.component.html',
  styleUrls: ['./lead-detail.component.css']
})
export class LeadDetailComponent implements OnInit {
  leadId!: number;
  lead: Lead | null = null;
  loading = true;
  errorMessage = '';
  
  allLeads: Lead[] = [];
  isDuplicatingDealId: number | null = null;
  duplicationTarget: 'same' | 'different' = 'same';
  duplicationTargetLeadId: number | null = null;
  
  
  viewingStageIdMap: { [productId: number]: number } = {};
  
  activeAcademyTab: 'process' | 'docs' | 'incoterms' = 'process';
  showProductForm = false;        // kept for backward compat, unused

  showWizard = false;
  wizardDraft: AddDealDraft = blankDraft();

  editingProduct: any = null;

  showProductTrashModal = false;
  isRfqModalOpen = false;
  rfqTargetProduct: any = null;
  rfqForm = {
    quantity: '',
    quality: '',
    duration: ''
  };

  firmProfile: any = null;

  currentFilter: 'all' | 'running' | 'closed' = 'all';

  get filteredProducts() {
    if (!this.lead || !this.lead.products) return [];
    if (this.currentFilter === 'running') {
      return this.lead.products.filter(p => (p.pipeline_stage || 1) < 9);
    }
    if (this.currentFilter === 'closed') {
      return this.lead.products.filter(p => (p.pipeline_stage || 1) === 9);
    }
    return this.lead.products;
  }

  setFilter(filter: 'all' | 'running' | 'closed') {
    this.currentFilter = filter;
  }

  // RFQ Modal Logic
  openRfqModal(product: any) {
    this.rfqProductId = product.id;
    this.rfqQuantity = product.rfq_quantity || '';
    this.rfqQuality = product.rfq_quality || '';
    this.rfqDuration = product.rfq_duration || '';
    this.isRfqModalOpen = true;
    this.cdr.detectChanges();
  }

  saveRfqDetails() {
    if (!this.rfqProductId) return;
    this.isSaving = true;
    
    this.api.updateProductRFQ(this.rfqProductId, {
      quantity: this.rfqQuantity,
      quality: this.rfqQuality,
      duration: this.rfqDuration
    }).subscribe({
      next: () => {
        this.isRfqModalOpen = false;
        this.isSaving = false;
        this.fetchLeadDetails(); // refresh
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error(err);
        this.isSaving = false;
        this.cdr.detectChanges();
      }
    });
  }
  

  newProductName = '';
  newProductCategory = '';
  newProductSubCategory = '';
  newProductDestinationPort = '';
  newProductSpecs = '';
  newProductIncoterm = 'FOB';
  incotermDropdownOpen = false;
  incotermOptions = ['FAS', 'FOB', 'CFR', 'CIF', 'EXW', 'FCA', 'CPT', 'CIP', 'DAP', 'DPU', 'DDP'];
  
  editingProductId: number | null = null;
  editProductName = '';
  editProductCategory = '';
  editProductSubCategory = '';
  editProductDestinationPort = '';
  editProductSpecs = '';
  editProductIncoterm = '';

  // Smart Categorization Data
  eximCategories: { [key: string]: string[] } = {
    'Agri Products': ['Grains', 'Sugar', 'Oil Seeds', 'Spices', 'Fruits', 'Vegetables', 'Dairy'],
    'Chemicals': ['Industrial Chemicals', 'Fertilizers', 'Polymers', 'Dyes & Pigments'],
    'Metals & Minerals': ['Iron & Steel', 'Copper', 'Coal', 'Precious Metals', 'Ores'],
    'Textiles': ['Cotton', 'Fabrics', 'Garments', 'Yarn'],
    'Machinery': ['Industrial Machinery', 'Spare Parts', 'Electrical Equipment', 'Vehicles'],
    'Energy': ['Crude Oil', 'Natural Gas', 'Refined Petroleum'],
    'Other': []
  };

  categoryOptions = Object.keys(this.eximCategories);
  subCategoryOptions: string[] = [];
  editSubCategoryOptions: string[] = [];

  showOtherCategory = false;
  showOtherSubCategory = false;
  showEditOtherCategory = false;
  showEditOtherSubCategory = false;
  editIncotermDropdownOpen = false;
  isUpdatingProduct = false;
  isUploadingDoc = false;
  isDeletingDoc = false;
  statusUpdateMode = false;
  selectedStatus = 'potential';
  statusReason = '';
  statusRemarks = '';
  selectedRole = 'Exporter';
  isSaving = false;
  isAddingProduct = false;

  // Notes state
  leadNotes = '';
  leadNotesSavingStatus: 'idle' | 'saving' | 'saved' = 'idle';
  private notesSubject = new Subject<string>();

  onNotesChange(val: string) {
    this.leadNotes = val;
    if (this.leadNotes.length <= 2000) {
      this.leadNotesSavingStatus = 'saving';
      this.notesSubject.next(val);
    }
  }

  saveLeadNotes(notes: string) {
    if (!this.lead) return;
    this.api.updateLeadNotes(this.lead.id, notes).subscribe({
      next: () => {
        this.leadNotesSavingStatus = 'saved';
        setTimeout(() => {
          if (this.leadNotesSavingStatus === 'saved') {
            this.leadNotesSavingStatus = 'idle';
          }
        }, 2000);
      },
      error: (err) => {
        console.error('Failed to save notes:', err);
        this.leadNotesSavingStatus = 'idle';
      }
    });
  }

  get protocolProgress(): number {
    if (!this.lead) return 0;
    const s = this.lead.status ? this.lead.status.toLowerCase() : 'potential';
    switch (s) {
      case 'potential': return 33; // Audit Phase
      case 'verified': return 100; // Secured Phase
      case 'scam': return 100;      // Terminated Phase
      default: return 33;
    }
  }


  rfqProductId: number | null = null;
  rfqQuantity = '';
  rfqQuality = '';
  rfqDuration = '';

  newEstimatedQty: number | '' = '';
  newEstimatedQtyUnit = 'MT';
  newTargetPrice: number | '' = '';
  newTargetCurrency = 'USD';
  newEstimatedUnitCost: number | '' = '';
  newUnitCostCurrency = 'USD';
  newOriginCountry = '';
  newDestinationCountry = '';
  newPackagingType = '';
  newLoadingPort = '';
  newValidityPeriod = '';
  newProductStage = 1;
  newProductMode = 'physical';
  newProductPaymentMethod = '';

  pipelineStages = PIPELINE_STAGES;
  pipelineStagesMap: { [key: number]: string } = {
    1: 'RFQ', 2: 'LOI & BCL', 3: 'ICPO', 4: 'Signed SPA', 
    5: 'Active L/C', 6: 'SGS REPORT', 7: 'Bill of Lading', 8: 'PAID', 9: 'Completed'
  };

  constructor(
    private route: ActivatedRoute,
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private confirmSvc: ConfirmService,
    private location: Location,
    private router: Router,
    private toast: ToastService
  ) {}

  goBack() {
    this.router.navigate(['/dashboard']);
  }

  ngOnInit() {
    this.route.paramMap.subscribe(params => {
      this.leadId = Number(params.get('id'));
      if (this.leadId) {
        this.fetchLeadDetails();
      }

      this.notesSubject.pipe(
        debounceTime(1500),
        distinctUntilChanged()
      ).subscribe(notes => {
        this.saveLeadNotes(notes);
      });
    });
    // Load firm profile once for wizard pre-fills (origin country, loading port, currency)
    this.api.getFirmProfile().subscribe({
      next: (fp) => { this.firmProfile = fp; this.cdr.detectChanges(); },
      error: () => { /* non-fatal — wizard still works without pre-fills */ }
    });

    this.api.getLeads().subscribe({
      next: (leads) => { this.allLeads = leads; },
      error: (err) => console.error('Failed to load all leads for duplication', err)
    });
  }

  fetchLeadDetails() {
    this.loading = true;
    this.errorMessage = '';
    this.api.getLead(this.leadId).subscribe({
      next: (lead) => {
        this.zone.run(() => {
          try {
            if (!lead) {
              this.errorMessage = 'Empty lead data returned from server.';
              this.loading = false;
              return;
            }

            this.lead = lead;
            this.leadNotes = lead.lead_notes || '';
            
            // Defensive Sort
            if (this.lead.platform_history && Array.isArray(this.lead.platform_history)) {
              this.lead.platform_history.sort((a,b) => {
                const dateA = a.date_added ? new Date(a.date_added).getTime() : 0;
                const dateB = b.date_added ? new Date(b.date_added).getTime() : 0;
                return dateB - dateA;
              });
            }
            
            if (this.lead.products && Array.isArray(this.lead.products)) {
              this.lead.products.sort((a,b) => (b.id || 0) - (a.id || 0));
            }

            this.selectedStatus = lead.status || 'potential';
            this.statusReason = lead.scam_reason || '';
            this.statusRemarks = lead.remarks || '';
            this.selectedRole = lead.lead_role || 'Exporter';
            
            this.loading = false;
            this.cdr.detectChanges();
          } catch (e) {
            console.error('Error processing lead data:', e);
            this.errorMessage = 'Error processing lead data. Please contact support.';
            this.loading = false;
            this.cdr.detectChanges();
          }
        });
      },
      error: (err) => {
        this.zone.run(() => {
          console.error('API Error:', err);
          this.errorMessage = err.status === 404 ? 'Lead not found.' : 'Failed to load details.';
          this.loading = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  openProductTrash() {
    this.showProductTrashModal = true;
    this.cdr.detectChanges();
  }

  onProductRestored() {
    this.fetchLeadDetails(); // refresh active grid
  }

  toggleStatusUpdateMode() {
    this.statusUpdateMode = !this.statusUpdateMode;
    if (this.statusUpdateMode) {
      this.selectedStatus = this.lead?.status || 'potential';
    }
  }

  updateStatus() {
    this.api.updateLeadStatus(this.leadId, this.selectedStatus, this.statusReason, this.statusRemarks, this.selectedRole).subscribe({
      next: (updatedLead) => {
        this.zone.run(() => {
          this.lead = updatedLead;
          this.statusUpdateMode = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => console.error(err)
    });
  }

  markAsVerified() {
    this.selectedStatus = 'verified';
    this.updateStatus();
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

  getRoleBadgeClass(role: string): string {
    const r = role ? role.toLowerCase() : '';
    if (r.includes('exporter')) return 'badge-exporter';
    if (r.includes('importer')) return 'badge-importer';
    if (r.includes('broker')) return 'badge-broker';
    if (r.includes('mandate')) return 'badge-mandate';
    return 'badge-other';
  }



  private formatTitleCase(str: string | undefined): string {
    if (!str) return '';
    return str
      .trim()
      .split(/\s+/)
      .map(word => {
        if (!word) return '';
        return word.charAt(0).toUpperCase() + word.slice(1).toLowerCase();
      })
      .join(' ');
  }

  onProductNameChange() { this.newProductName = this.formatTitleCase(this.newProductName); }
  
  onCategoryChange() {
    this.showOtherCategory = this.newProductCategory === 'Other';
    this.subCategoryOptions = this.eximCategories[this.newProductCategory] || [];
    this.newProductSubCategory = '';
    this.showOtherSubCategory = false;
  }

  onSubCategoryChange() {
    this.showOtherSubCategory = this.newProductSubCategory === 'Other';
  }

  onDestinationPortChange() { this.newProductDestinationPort = this.formatTitleCase(this.newProductDestinationPort); }
  onEditNameChange() { this.editProductName = this.formatTitleCase(this.editProductName); }
  
  onEditCategoryChange() {
    this.showEditOtherCategory = this.editProductCategory === 'Other';
    this.editSubCategoryOptions = this.eximCategories[this.editProductCategory] || [];
    this.editProductSubCategory = '';
    this.showEditOtherSubCategory = false;
  }

  onEditSubCategoryChange() {
    this.showEditOtherSubCategory = this.editProductSubCategory === 'Other';
  }

  onEditDestinationPortChange() { this.editProductDestinationPort = this.formatTitleCase(this.editProductDestinationPort); }


  // ── Wizard callbacks ─────────────────────────────────────────────────────
  // Add Deal Wizard
  openAddDealWizard(): void {
    this.wizardDraft = blankDraft();
    this.showWizard = true;
  }

  closeWizard(): void {
    this.showWizard = false;
  }

  // Edit Deal Modal
  openEditModal(product: any): void {
    this.editingProduct = product;
  }

  onProductUpdated(updatedProduct: any): void {
    this.editingProduct = null;
    this.fetchLeadDetails();
    this.toast.success('Deal details updated successfully.');
  }

  /** Called when wizard creates a deal; refresh list (router navigation happens inside wizard). */
  onDealCreated(product: LeadProduct) {
    this.zone.run(() => {
      if (this.lead) {
        this.lead.products.push(product);
      }
      this.showWizard = false;
      this.wizardDraft = blankDraft();  // reset for next time
      this.cdr.detectChanges();
    });
  }

  addProduct() {
    if (!this.newProductName || this.isAddingProduct) return;
    
    this.isAddingProduct = true;
    const payload = {
      product_name: this.formatTitleCase(this.newProductName),
      category: this.formatTitleCase(this.newProductCategory),
      sub_category: this.formatTitleCase(this.newProductSubCategory),
      destination_port: this.formatTitleCase(this.newProductDestinationPort),
      specifications: this.newProductSpecs,
      incoterm: this.newProductIncoterm,
      estimated_qty: this.newEstimatedQty === '' ? 0 : this.newEstimatedQty,
      estimated_qty_unit: this.newEstimatedQtyUnit,
      target_price: this.newTargetPrice === '' ? 0 : this.newTargetPrice,
      target_currency: this.newTargetCurrency,
      estimated_unit_cost: this.newEstimatedUnitCost === '' ? 0 : this.newEstimatedUnitCost,
      unit_cost_currency: this.newUnitCostCurrency,
      origin_country: this.formatTitleCase(this.newOriginCountry),
      destination_country: this.formatTitleCase(this.newDestinationCountry),
      packaging_type: this.newPackagingType,
      loading_port: this.formatTitleCase(this.newLoadingPort),
      validity_period: this.newValidityPeriod
    };

    this.isSaving = true;
    this.api.addLeadProduct(this.leadId, payload).pipe(
      finalize(() => {
        this.isSaving = false;
        this.isAddingProduct = false;
      })
    ).subscribe({
      next: (product) => {
        this.zone.run(() => {
          if (this.lead) {
            this.lead.products.push(product);
            this.newProductName = '';
            this.newProductCategory = '';
            this.newProductSubCategory = '';
            this.showOtherCategory = false;
            this.showOtherSubCategory = false;
            this.newProductDestinationPort = '';
            this.newProductSpecs = '';
            this.newProductIncoterm = 'FOB';
            this.newEstimatedQty = '';
            this.newTargetPrice = '';
            this.newEstimatedUnitCost = '';
            this.newOriginCountry = '';
            this.newDestinationCountry = '';
            this.newPackagingType = '';
            this.newLoadingPort = '';
            this.newValidityPeriod = '';
            this.cdr.detectChanges();
          }
        });
      },
      error: (err) => {
        console.error(err);
        this.cdr.detectChanges();
      }
    });
  }

  trackByProductId(index: number, product: LeadProduct) {
    return product.id;
  }

  async removeProduct(id: number) {
    const confirmed = await this.confirmSvc.confirm({
      title: 'Remove Product?',
      message: 'This will move the product to the Archive Bin. You can restore it later if needed.',
      type: 'danger',
      confirmLabel: 'Archive Product',
      cancelLabel: 'Keep Product'
    });

    if (!confirmed) return;

    this.api.removeLeadProduct(id).subscribe({
      next: () => {
        this.zone.run(() => {
          if (this.lead) {
            this.lead.products = this.lead.products.filter(p => p.id !== id);
            this.toast.success('Deal archived successfully');
            this.cdr.detectChanges();
          }
        });
      },
      error: (err) => {
        console.error(err);
        this.toast.error('Failed to archive deal');
      }
    });
  }

  openDuplicatePanel(product: any) {
    this.isDuplicatingDealId = product.id;
    this.duplicationTarget = 'same';
    this.duplicationTargetLeadId = null;
    this.cdr.detectChanges();
  }

  confirmDuplicate(product: any) {
    const targetLeadId = this.duplicationTarget === 'same' ? this.lead?.id : this.duplicationTargetLeadId;
    if (!targetLeadId) return;

    this.api.duplicateDeal(product.id, targetLeadId).subscribe({
      next: (clonedProduct) => {
        this.zone.run(() => {
          this.isDuplicatingDealId = null;
          this.cdr.detectChanges();
          
          // Toast fallback directly rendering native or custom
          const toast = document.createElement('div');
          toast.innerText = 'Deal duplicated — review and update the details for this new deal.';
          toast.style.cssText = 'position:fixed; bottom:20px; right:20px; background:#4ade80; color:#064e3b; padding:15px; border-radius:8px; font-weight:bold; box-shadow:0 4px 6px rgba(0,0,0,0.1); z-index:9999;';
          document.body.appendChild(toast);
          setTimeout(() => toast.remove(), 4000);

          // Route to the new workspace
          this.router.navigate(['/workspace', clonedProduct.id]);
        });
      },
      error: (err) => {
        console.error('Duplication failed', err);
        alert('Failed to duplicate deal.');
      }
    });
  }

  openDocument(doc: ProductDocument) {
    const url = `http://localhost:8080/${doc.file_path}`;
    window.open(url, '_blank');
  }

  getPlatformBadgeClass(platform: string): string {
    const p = platform.toLowerCase();
    if(p.includes('linkedin')) return 'badge-linkedin';
    if(p.includes('whatsapp')) return 'badge-whatsapp';
    if(p.includes('go4')) return 'badge-go4worldbusiness';
    return 'badge-other';
  }

  toggleIncotermDropdown() { this.incotermDropdownOpen = !this.incotermDropdownOpen; }
  selectIncoterm(option: string) {
    this.newProductIncoterm = option;
    this.incotermDropdownOpen = false;
  }

  hideIncotermDropdownWithDelay() {
    setTimeout(() => { this.incotermDropdownOpen = false; }, 200);
  }

  startEdit(product: any) {
    this.editingProductId = product.id;
    this.editProductName = product.product_name;
    const isPredefined = this.eximCategories[product.category];
    if (isPredefined) {
      this.editProductCategory = product.category;
      this.showEditOtherCategory = false;
      this.editSubCategoryOptions = this.eximCategories[product.category] || [];
    } else if (product.category) {
      this.editProductCategory = product.category;
      this.showEditOtherCategory = true;
      this.editSubCategoryOptions = [];
    }
    this.editProductSubCategory = product.sub_category || '';
    this.showEditOtherSubCategory = false;
    this.editProductDestinationPort = product.destination_port || '';
    this.editProductSpecs = product.specifications || '';
    this.editProductIncoterm = product.incoterm || 'FOB';
  }

  cancelEdit() { this.editingProductId = null; }

  saveEdit(product: any) {
    if (!this.editProductName) return;
    const payload = {
      product_name: this.formatTitleCase(this.editProductName),
      category: this.formatTitleCase(this.editProductCategory),
      sub_category: this.formatTitleCase(this.editProductSubCategory),
      destination_port: this.formatTitleCase(this.editProductDestinationPort),
      specifications: this.editProductSpecs,
      incoterm: this.editProductIncoterm
    };

    const originalProduct = { ...product };
    const index = this.lead!.products.findIndex(p => p.id === product.id);
    if (index !== -1) {
      this.lead!.products[index] = { ...product, ...payload };
    }
    
    this.editingProductId = null;
    this.isSaving = true;

    this.api.updateLeadProduct(product.id, payload).pipe(
      finalize(() => this.isSaving = false)
    ).subscribe({
      next: (updatedProduct) => {
        this.zone.run(() => {
          const idx = this.lead!.products.findIndex(p => p.id === product.id);
          if (idx !== -1) {
            this.lead!.products[idx] = updatedProduct;
            this.cdr.detectChanges();
          }
        });
      },
      error: (err) => {
        console.error('Update failed:', err);
        this.zone.run(() => {
          const idx = this.lead!.products.findIndex(p => p.id === product.id);
          if (idx !== -1) {
            this.lead!.products[idx] = originalProduct;
            this.cdr.detectChanges();
          }
        });
      }
    });
  }

  selectEditIncoterm(option: string) {
    this.editProductIncoterm = option;
    this.editIncotermDropdownOpen = false;
  }

  hideEditIncotermDropdownWithDelay() {
    setTimeout(() => { this.editIncotermDropdownOpen = false; }, 200);
  }
}
