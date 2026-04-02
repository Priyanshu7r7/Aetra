import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterModule, Router } from '@angular/router';
import { ApiService } from '../../core/services/api.service';
import { ConfirmService } from '../../shared/components/confirm-modal/confirm.service';
import { Lead } from '../../core/models/lead.interface';
import { LeadProduct } from '../../core/models/lead-product.interface';
import { ProductDocument } from '../../core/models/product-document.interface';
import { finalize } from 'rxjs/operators';

@Component({
  selector: 'app-lead-detail',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  templateUrl: './lead-detail.component.html',
  styleUrls: ['./lead-detail.css']
})
export class LeadDetailComponent implements OnInit {
  leadId!: number;
  lead: Lead | null = null;
  loading = true;
  errorMessage = '';
  
  viewingStageIdMap: { [productId: number]: number } = {};
  
  newPlatform = '';
  
  scoPrice = 500;
  scoTimeline = 30;
  scoFile: File | null = null;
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
  showEducationHub = false;
  activeAcademyTab = 'process'; // process, docs, incoterms

  // Pipeline Stages (Buyer Tracked)
  pipelineStages = [
    { 
      id: 1, label: 'RFQ', icon: '📩', sub: 'Inquiry',
      description: 'The buyer sends an **RFQ (Request for Quotation)**. You reply with a **Soft Corporate Offer (SCO)**. This document contains your rough price, quantity, and payment terms.',
      tip: 'An SCO is a preliminary offer. It helps you see if the buyer is serious before you reveal your production secrets.'
    },
    { 
      id: 2, label: 'LOI & BCL', icon: '📜', sub: 'Funds', crucial: true,
      description: 'The buyer sends a **Letter of Intent (LOI)**. You MUST demand a **Bank Comfort Letter (BCL)** from their bank. This proves they actually have the money to pay for your goods.',
      tip: 'CRITICAL: Never skip the BCL. Many fake buyers waste time without funds. The BCL is your first line of defense.'
    },
    { 
      id: 3, label: 'ICPO', icon: '📝', sub: 'Order',
      description: 'Once funds are verified, you send a **Full Corporate Offer (FCO)**. The buyer accepts by sending an **Irrevocable Corporate Purchase Order (ICPO)**—the official order.',
      tip: 'The ICPO is a binding commitment. Make sure the unit prices and total values are exactly as agreed.'
    },
    { 
      id: 4, label: 'Signed SPA', icon: '🤝', sub: 'Contract',
      description: 'Both parties sign the **Sales & Purchase Agreement (SPA)**—the main contract. You then issue a **Proforma Invoice (PI)** so the buyer can apply for their Letter of Credit.',
      tip: 'Review every clause in the SPA carefully. It is your main legal safety net if something goes wrong.'
    },
    { 
      id: 5, label: 'Active L/C', icon: '🔒', sub: 'Payment Locked', crucial: true,
      description: 'The buyer’s bank opens a **Letter of Credit (L/C)**. Once your bank confirms the **Instrument (SBLC or DLC)** is active, the money is LOCKED and waiting for you.',
      tip: 'STOP! Do not manufacturer or load anything until your bank says the L/C is 100% active and verifiable.'
    },
    { 
      id: 6, label: 'SGS REPORT', icon: '🏗️', sub: 'Inspection',
      description: 'An SGS inspection is an independent inspection service that can be initiated by either the buyer or the seller, depending on the contract terms. However, in most international trade, the buyer requests it to ensure quality, and the seller arranges for the inspector to visit their facility.',
      tip: 'An SGS report prevents the buyer from claiming the goods were bad later on. It is mandatory for safe export.'
    },
    { 
      id: 7, label: 'Bill of Lading', icon: '🚢', sub: 'Proof',
      description: 'Load the goods. The ship captain gives you the **Bill of Lading (B/L)**. You also prepare the **Commercial Invoice**, **Packing List**, and **Certificate of Origin**.',
      tip: 'The B/L is your proof of title. Whoever holds the original B/L owns the cargo. Only release it when the terms are met.'
    },
    { 
      id: 8, label: 'PAID', icon: '💰', sub: 'Settled',
      description: 'You submit all documents to the bank. They release the funds via **Swift MT103**. Payment is settled and you receive the **Payment Advice** from your bank.',
      tip: 'Congratulations! You have successfully completed a secure export deal using international bank standards.'
    }
  ];



  statusUpdateMode = false;
  selectedStatus = 'potential';
  statusReason = '';
  statusRemarks = '';
  selectedRole = 'Exporter';
  isSaving = false;
  isAddingProduct = false;

  isRfqModalOpen = false;
  rfqProductId: number | null = null;
  rfqQuantity = '';
  rfqQuality = '';
  rfqDuration = '';

  constructor(
    private route: ActivatedRoute,
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private confirmSvc: ConfirmService
  ) {}

  ngOnInit() {
    this.route.paramMap.subscribe(params => {
      this.leadId = Number(params.get('id'));
      if (this.leadId) {
        this.fetchLeadDetails();
      }
    });
  }

  getViewedStage(productId: number): number {
    return this.viewingStageIdMap[productId] || 1;
  }

  selectStage(productId: number, stageId: number) {
    this.viewingStageIdMap[productId] = stageId;
    this.cdr.detectChanges();
  }

  openRfqModal(product: LeadProduct) {
    this.rfqProductId = product.id;
    this.rfqQuantity = product.rfq_quantity || '';
    this.rfqQuality = product.rfq_quality || '';
    this.rfqDuration = product.rfq_duration || '';
    this.isRfqModalOpen = true;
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
      },
      error: (err) => {
        console.error(err);
        this.isSaving = false;
      }
    });
  }

  fetchLeadDetails() {
    this.loading = true;
    this.errorMessage = '';
    this.api.getLead(this.leadId).subscribe({
      next: (lead) => {
        this.zone.run(() => {
          console.log('Fetched lead detail:', lead);
          this.lead = lead;
          this.lead.platform_history?.sort((a,b) => new Date(b.date_added).getTime() - new Date(a.date_added).getTime());
          
          if (this.lead && this.lead.products) {
            this.lead.products.forEach(p => {
              if (this.viewingStageIdMap[p.id] === undefined) {
                this.viewingStageIdMap[p.id] = p.pipeline_stage || 1;
              }
            });
          }

          this.selectedStatus = lead.status || 'potential';
          this.statusReason = lead.scam_reason || '';
          this.statusRemarks = lead.remarks || '';
          this.selectedRole = lead.lead_role || 'Exporter';
          
          this.loading = false;
          this.cdr.detectChanges();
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
      incoterm: this.newProductIncoterm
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

  async updateProductStage(product: any, newStage: number) {
    if (newStage < 1 || newStage > 9 || this.isUpdatingProduct) return;
    
    // Check if current stage is incomplete
    const currentStageId = product.pipeline_stage || 1;
    const isAdvancing = newStage > currentStageId;
    
    if (isAdvancing && !this.canAdvanceStage(product, currentStageId)) {
      const stageName = this.pipelineStages.find(s => s.id === currentStageId)?.label || 'Current Stage';
      const confirmed = await this.confirmSvc.confirm({
        title: 'Industry Safety Warning',
        message: `You are moving to the next milestone without completing the "${stageName}" requirements. This is a high-risk action in international trade. Advance anyway?`,
        type: 'warning',
        confirmLabel: 'Advance Anyway',
        cancelLabel: 'Go Back'
      });
      if (!confirmed) return;
    }

    // Stage 5 Specific Restriction (Crucial Milestone)
    if (newStage === 5 && currentStageId < 5) {
      const confirmed = await this.confirmSvc.confirm({
        title: '🚨 Final Payment Selection',
        message: 'Once you move to "Active L/C", the buyer\'s bank locks the funds and the deal enters production. Are you 100% sure the Letter of Credit is verified?',
        type: 'danger',
        confirmLabel: 'Yes, Funds Locked',
        cancelLabel: 'Double Check'
      });
      if (!confirmed) return;
    }
    if (newStage === 9) {
      this.completeTransaction(product);
      return;
    }

    this.isUpdatingProduct = true;
    this.api.updateProductStage(product.id, newStage).subscribe({
      next: () => {
        this.zone.run(() => {
          if (this.lead && this.lead.products) {
            // "Reference Swap" logic: Update the actual array item and trigger Change Detection
            this.lead.products = this.lead.products.map(p => {
              if (p.id === product.id) {
                return { ...p, pipeline_stage: newStage };
              }
              return p;
            });
          }
          this.isUpdatingProduct = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          console.error('Update failed:', err);
          this.isUpdatingProduct = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  async completeTransaction(product: LeadProduct) {
    const summary = `
      Product: ${product.product_name}
      Destination Port: ${product.destination_port || 'Not Specified'}
      Incoterm: ${product.incoterm || 'FOB'}
      Documents Verified: ${product.documents?.length || 0} / 8
      
      Congratulations on successfully closing this international trade agreement through the Aetra Enterprise Pipeline.
    `;

    const confirmed = await this.confirmSvc.confirm({
      title: '🤝 Transaction Closed Successfully',
      message: summary,
      type: 'success',
      confirmLabel: 'Close Deal 🔗',
      cancelLabel: 'Keep Viewing'
    });

    if (confirmed) {
      // OPTIMISTIC UPDATE: Hide hub instantly in UI
      this.isUpdatingProduct = true;
      this.cdr.detectChanges();

      this.api.updateProductStage(product.id, 9).subscribe({
        next: () => {
          this.zone.run(() => {
            if (this.lead && this.lead.products) {
              // Forced Deep Reference Update to trigger all *ngIf blocks instantly
              this.lead.products = [...this.lead.products.map(p => 
                p.id === product.id ? { ...p, pipeline_stage: 9 } : p
              )];
            }
            this.isUpdatingProduct = false;
            this.cdr.detectChanges();
          });
        },
        error: (err) => {
          this.zone.run(() => {
            console.error('Failed to close deal:', err);
            this.isUpdatingProduct = false;
            this.cdr.markForCheck();
            this.cdr.detectChanges();
          });
        }
      });
    }
  }

  getDocForStage(product: LeadProduct, stage: number): ProductDocument | undefined {
    return product.documents?.find(d => d.stage === stage);
  }

  canAdvanceStage(product: LeadProduct, stageId: number): boolean {
    if (stageId === 1) {
      // Stage 1 (RFQ) is complete if it has a document OR the structured data
      const hasDoc = !!this.getDocForStage(product, 1);
      const hasData = !!(product.rfq_quantity && product.rfq_quality && product.rfq_duration);
      return hasDoc || hasData;
    }
    // Stages 2-8 still require a document (verified standard)
    return !!this.getDocForStage(product, stageId);
  }

  onDocSelected(event: any, product: LeadProduct, stage: number) {
    const file = event.target.files[0];
    if (!file) return;

    this.isUploadingDoc = true;
    const formData = new FormData();
    formData.append('document', file);
    formData.append('stage', stage.toString());

    this.api.uploadProductDocument(product.id, formData).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isUploadingDoc = false;
          // IMPORTANT: Reset input value to allow re-uploading same file
          if (event.target) event.target.value = '';
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: (doc) => {
        this.zone.run(() => {
          console.log('Document uploaded successfully:', doc);
          // Instead of manual patching, we use Full Refetch to ensure state sync
          this.fetchLeadDetails(); 
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          console.error('Upload failed:', err);
          this.isUploadingDoc = false;
          this.cdr.detectChanges();
          alert("Failed to upload document. Please ensure it is a valid PDF.");
        });
      }
    });
  }

  async removeDocument(product: LeadProduct, stage: number) {
    const stageName = this.pipelineStages.find(s => s.id === stage)?.label || 'Document';
    const confirmed = await this.confirmSvc.confirm({
      title: 'Delete Document?',
      message: `Are you sure you want to permanently remove the ${stageName} document? Other parties may still have a copy.`,
      type: 'danger',
      confirmLabel: 'Delete Permanently',
      cancelLabel: 'Cancel'
    });

    if (!confirmed || this.isDeletingDoc) return;
    
    this.isDeletingDoc = true;
    this.api.deleteProductDocument(product.id, stage).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isDeletingDoc = false;
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: () => {
        this.zone.run(() => {
          if (this.lead && this.lead.products) {
            this.lead.products = this.lead.products.map(p => {
              if (p.id === product.id) {
                const newDocs = (p.documents || []).filter(d => d.stage !== stage);
                return { ...p, documents: newDocs };
              }
              return p;
            });
          }
        });
      },
      error: (err) => console.error('Error deleting document:', err)
    });
  }


  openDocument(doc: ProductDocument) {
    // Files are served at http://localhost:8080/uploads/...
    const url = `http://localhost:8080/${doc.file_path}`;
    window.open(url, '_blank');
  }

  onFileChange(event: any) {
    if (event.target.files.length > 0) {
      this.scoFile = event.target.files[0];
    }
  }

  uploadSCO() {
    if (!this.scoFile || !this.scoPrice || !this.scoTimeline) return;

    const formData = new FormData();
    formData.append('scoFile', this.scoFile);
    formData.append('price', this.scoPrice.toString());
    formData.append('timelineDays', this.scoTimeline.toString());

    this.api.uploadSCO(this.leadId, formData).subscribe({
      next: () => {
        this.scoFile = null;
        this.scoPrice = 0;
        this.scoTimeline = 30;
        this.fetchLeadDetails();
      },
      error: (err) => console.error(err)
    });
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
