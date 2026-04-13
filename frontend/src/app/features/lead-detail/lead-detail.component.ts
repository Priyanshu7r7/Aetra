import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule, Location } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterModule, Router } from '@angular/router';
import { ApiService } from '../../core/services/api.service';
import { ConfirmService } from '../../shared/components/confirm-modal/confirm.service';
import { Lead } from '../../core/models/lead.interface';
import { LeadProduct } from '../../core/models/lead-product.interface';
import { ProductDocument } from '../../core/models/product-document.interface';
import { finalize } from 'rxjs/operators';
import { PIPELINE_STAGES } from '../../core/constants/pipeline.constants';
import { TradeAcademyHubComponent } from '../../shared/components/trade-academy-hub/trade-academy-hub.component';

@Component({
  selector: 'app-lead-detail',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, TradeAcademyHubComponent],
  templateUrl: './lead-detail.component.html',
  styleUrls: ['./lead-detail.component.css']
})
export class LeadDetailComponent implements OnInit {
  leadId!: number;
  lead: Lead | null = null;
  loading = true;
  errorMessage = '';
  
  viewingStageIdMap: { [productId: number]: number } = {};
  
  showEducationHub = false;
  activeAcademyTab: 'process' | 'docs' | 'incoterms' = 'process';
  showProductForm = false;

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

  // RFQ Modal Logic (Restored Original)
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
  
  newPlatform = '';
  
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

  // RFQ Modal State (Restored Original)
  isRfqModalOpen = false;
  rfqProductId: number | null = null;
  rfqQuantity = '';
  rfqQuality = '';
  rfqDuration = '';

  // Enhanced trade fields
  newEstimatedQty = '';
  newEstimatedQtyUnit = 'MT';
  newTargetPrice = '';
  newTargetCurrency = 'USD';
  newOriginCountry = '';
  newDestinationCountry = '';
  newPackagingType = '';
  newLoadingPort = '';
  newValidityPeriod = '';

  // Pipeline Stages (Buyer Tracked)
  pipelineStages = PIPELINE_STAGES;

  // Map for quick access to stage labels in the table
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
    private location: Location
  ) {}

  goBack() {
    this.location.back();
  }

  ngOnInit() {
    this.route.paramMap.subscribe(params => {
      this.leadId = Number(params.get('id'));
      if (this.leadId) {
        this.fetchLeadDetails();
      }
    });
  }


  fetchLeadDetails() {
    this.loading = true;
    this.errorMessage = '';
    this.api.getLead(this.leadId).subscribe({
      next: (lead) => {
        this.zone.run(() => {
          try {
            console.log('Fetched lead detail:', lead);
            if (!lead) {
              this.errorMessage = 'Empty lead data returned from server.';
              this.loading = false;
              return;
            }

            this.lead = lead;
            
            // Defensive Sort
            if (this.lead.platform_history && Array.isArray(this.lead.platform_history)) {
              this.lead.platform_history.sort((a,b) => {
                const dateA = a.date_added ? new Date(a.date_added).getTime() : 0;
                const dateB = b.date_added ? new Date(b.date_added).getTime() : 0;
                return dateB - dateA;
              });
            }
            
            if (this.lead.products && Array.isArray(this.lead.products)) {
              // Assign products directly instead of grouping
              // Sort by descending ID just for default visibility
              this.lead.products.sort((a,b) => (b.id || 0) - (a.id || 0));
            }

            this.selectedStatus = lead.status || 'potential';
            this.statusReason = lead.scam_reason || '';
            this.statusRemarks = lead.remarks || '';
            this.selectedRole = lead.lead_role || 'Exporter';
            
          } catch (e) {
            console.error('Error processing lead data:', e);
            this.errorMessage = 'Error processing lead data. Please contact support.';
          } finally {
            this.loading = false;
            this.cdr.detectChanges();
          }
        });
      },
      error: (err) => {
        this.zone.run(() => {
          console.error('API Error:', err);
          if (err.status === 404) {
            this.errorMessage = 'Lead not found in the database.';
          } else {
            this.errorMessage = 'Failed to load lead details. Is the server running?';
          }
          this.loading = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  toggleStatusUpdateMode() {
    this.statusUpdateMode = !this.statusUpdateMode;
    if (this.statusUpdateMode) {
      // Sync local shadow state with actual lead status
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

  addPlatform() {
    if (!this.newPlatform || this.isSaving) return;
    this.isSaving = true;
    const formattedPlatform = this.formatTitleCase(this.newPlatform);
    this.api.addPlatformHistory(this.leadId, formattedPlatform).pipe(
      finalize(() => this.isSaving = false)
    ).subscribe({
      next: () => {
        this.newPlatform = '';
        this.fetchLeadDetails(); // refresh
      },
      error: (err) => console.error(err)
    });
  }

  private formatTitleCase(str: string | undefined): string {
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

  onProductNameChange() { this.newProductName = this.formatTitleCase(this.newProductName); }
  
  onCategoryChange() {
    this.showOtherCategory = this.newProductCategory === 'Other';
    this.subCategoryOptions = this.eximCategories[this.newProductCategory] || [];
    this.newProductSubCategory = '';
    this.showOtherSubCategory = false;
    if (this.showOtherCategory) this.newProductCategory = '';
  }

  onSubCategoryChange() {
    this.showOtherSubCategory = this.newProductSubCategory === 'Other';
    if (this.showOtherSubCategory) this.newProductSubCategory = '';
  }

  onDestinationPortChange() { this.newProductDestinationPort = this.formatTitleCase(this.newProductDestinationPort); }
  
  onEditNameChange() { this.editProductName = this.formatTitleCase(this.editProductName); }
  
  onEditCategoryChange() {
    this.showEditOtherCategory = this.editProductCategory === 'Other';
    this.editSubCategoryOptions = this.eximCategories[this.editProductCategory] || [];
    this.editProductSubCategory = '';
    this.showEditOtherSubCategory = false;
    if (this.showEditOtherCategory) this.editProductCategory = '';
  }

  onEditSubCategoryChange() {
    this.showEditOtherSubCategory = this.editProductSubCategory === 'Other';
    if (this.showEditOtherSubCategory) this.editProductSubCategory = '';
  }

  onEditDestinationPortChange() { this.editProductDestinationPort = this.formatTitleCase(this.editProductDestinationPort); }
  onPlatformChange() { this.newPlatform = this.formatTitleCase(this.newPlatform); }

  removePlatform(id: number) {
    // optional: add remove platform logic if needed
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
      estimated_qty: this.newEstimatedQty,
      estimated_qty_unit: this.newEstimatedQtyUnit,
      target_price: this.newTargetPrice,
      target_currency: this.newTargetCurrency,
      origin_country: this.formatTitleCase(this.newOriginCountry),
      destination_country: this.formatTitleCase(this.newDestinationCountry),
      packaging_type: this.newPackagingType,
      loading_port: this.formatTitleCase(this.newLoadingPort),
      validity_period: this.newValidityPeriod
    };

    this.isSaving = true;
    this.api.addLeadProduct(this.leadId, payload).pipe(
      finalize(() => this.isSaving = false)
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
            this.newEstimatedQtyUnit = 'MT';
            this.newTargetPrice = '';
            this.newTargetCurrency = 'USD';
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

  async removeProduct(id: number) {
    const confirmed = await this.confirmSvc.confirm({
      title: 'Remove Product?',
      message: 'This will permanently remove this product and all associated documents from the pipeline. This cannot be undone.',
      type: 'danger',
      confirmLabel: 'Permanently Remove',
      cancelLabel: 'Keep Product'
    });

    if (!confirmed) return;

    this.api.removeLeadProduct(id).subscribe({
      next: () => {
        this.zone.run(() => {
          if (this.lead) {
            this.lead.products = this.lead.products.filter(p => p.id !== id);
            this.cdr.detectChanges();
          }
        });
      },
      error: (err) => console.error(err)
    });
  }

  openDocument(doc: ProductDocument) {
    // Files are served at http://localhost:8080/uploads/...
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

  toggleIncotermDropdown() {
    this.incotermDropdownOpen = !this.incotermDropdownOpen;
  }

  selectIncoterm(option: string) {
    this.newProductIncoterm = option;
    this.incotermDropdownOpen = false;
  }

  hideIncotermDropdownWithDelay() {
    // delay to allow click on option to register before closing
    setTimeout(() => {
      this.incotermDropdownOpen = false;
    }, 200);
  }

  // Editing logic
  startEdit(product: any) {
    this.editingProductId = product.id;
    this.editProductName = product.product_name;
    
    // Check if category is in predefined list
    const isPredefined = this.eximCategories[product.category];
    if (isPredefined) {
      this.editProductCategory = product.category;
      this.showEditOtherCategory = false;
      this.editSubCategoryOptions = this.eximCategories[product.category] || [];
    } else if (product.category) {
      this.editProductCategory = product.category;
      this.showEditOtherCategory = true;
      this.editSubCategoryOptions = [];
    } else {
      this.editProductCategory = '';
      this.showEditOtherCategory = false;
      this.editSubCategoryOptions = [];
    }

    this.editProductSubCategory = product.sub_category || '';
    this.showEditOtherSubCategory = false;
    // Check if subcategory is in selected options
    if (this.editSubCategoryOptions.length > 0 && this.editProductSubCategory && !this.editSubCategoryOptions.includes(this.editProductSubCategory)) {
        this.showEditOtherSubCategory = true;
    }

    this.editProductDestinationPort = product.destination_port || '';
    this.editProductSpecs = product.specifications || '';
    this.editProductIncoterm = product.incoterm || 'FOB';
  }

  cancelEdit() {
    this.editingProductId = null;
  }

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

    // Optimistically update UI so the user doesn't wait
    const originalProduct = { ...product };
    const index = this.lead!.products.findIndex(p => p.id === product.id);
    if (index !== -1) {
      this.lead!.products[index] = { ...product, ...payload };
    }
    
    // Instantly close the edit form
    this.editingProductId = null;
    this.isSaving = true;

    // Send the update to the server in the background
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
        console.error('Update failed, reverting changes:', err);
        this.zone.run(() => {
          const idx = this.lead!.products.findIndex(p => p.id === product.id);
          if (idx !== -1) {
            this.lead!.products[idx] = originalProduct;
            this.cdr.detectChanges();
          }
          alert("Failed to save your changes. Please try again.");
        });
      }
    });
  }

  selectEditIncoterm(option: string) {
    this.editProductIncoterm = option;
    this.editIncotermDropdownOpen = false;
  }

  hideEditIncotermDropdownWithDelay() {
    setTimeout(() => {
      this.editIncotermDropdownOpen = false;
    }, 200);
  }


}
