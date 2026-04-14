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
import { PIPELINE_STAGES } from '../../core/constants/pipeline.constants';
import { TradeAcademyHubComponent } from '../../shared/components/trade-academy-hub/trade-academy-hub.component';

@Component({
  selector: 'app-deal-workspace',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, TradeAcademyHubComponent],
  templateUrl: './deal-workspace.component.html',
  styleUrls: ['./deal-workspace.css']
})
export class DealWorkspaceComponent implements OnInit {
  leadId!: number;
  dealId!: number;
  lead: Lead | null = null;
  product: LeadProduct | null = null;
  
  loading = true;
  errorMessage = '';

  viewingStageId = 1;
  isUpdatingProduct = false;
  isUploadingDoc = false;
  isDeletingDoc = false;
  
  showEducationHub = false;
  activeAcademyTab: 'process' | 'docs' | 'incoterms' = 'process';

  // Pipeline Stages (Buyer Tracked)
  pipelineStages = PIPELINE_STAGES;

  isRfqModalOpen = false;
  isSaving = false;
  rfqQuantity = '';
  rfqQuality = '';
  rfqDuration = '';

  activityPlatform = 'WhatsApp';
  activitySummary = '';
  activityRemarks = '';
  activityOccurredAt = this.getNowLocal();
  activityFollowUpDate = '';
  isAddingActivity = false;

  getNowLocal(): string {
    const d = new Date();
    d.setMinutes(d.getMinutes() - d.getTimezoneOffset());
    return d.toISOString().slice(0, 16);
  }

  // Real-time Deal Story Cache
  groupedStory: any[] = [];

  // Phase 5 Document Generation UI State Stubs
  activeWorkspaceTab = 'pipeline';
  generatedDocs: any[] = [];
  isGeneratingDoc = false;
  viewingGenDoc: any = null;
  parsedDocData: any = null;
  
  loadGeneratedDocs() {}
  generateDoc(type: string) {}
  finalizeDoc(id: number) {}
  viewGeneratedDoc(doc: any) {}
  deleteGenDoc(id: number) {}
  printDocument() {}
  getVerificationProgress() { return 0; }

  constructor(
    private route: ActivatedRoute,
    private router: Router,
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private confirmSvc: ConfirmService
  ) {}

  ngOnInit() {
    this.route.paramMap.subscribe(params => {
      this.leadId = Number(params.get('id'));
      this.dealId = Number(params.get('dealId'));
      if (this.leadId && this.dealId) {
        this.fetchWorkspaceDetails();
      }
    });
  }

  fetchWorkspaceDetails() {
    this.loading = true;
    this.errorMessage = '';
    this.api.getLead(this.leadId).subscribe({
      next: (lead) => {
        this.zone.run(() => {
          try {
            if (!lead) {
              this.errorMessage = 'Empty lead data returned from server.';
              return;
            }

            this.lead = lead;
            
            // Find specific deal/product
            if (this.lead.products && Array.isArray(this.lead.products)) {
              this.product = this.lead.products.find(p => p.id === this.dealId) || null;
              if (this.product) {
                this.viewingStageId = this.product.pipeline_stage || 1;
                this.refreshProductStory(this.product);
              } else {
                this.errorMessage = 'Deal Workspace could not be loaded. Contract might have been deleted.';
              }
            } else {
              this.errorMessage = 'No active contracts found for this lead.';
            }
          } catch (e) {
            console.error('Error processing workspace data:', e);
            this.errorMessage = 'Error processing workspace data. Please contact support.';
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
            this.errorMessage = 'Failed to load workspace details. Is the server running?';
          }
          this.loading = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  selectStage(stageId: number) {
    this.viewingStageId = stageId;
    this.cdr.detectChanges();
  }

  openRfqModal() {
    if(!this.product) return;
    this.rfqQuantity = this.product.rfq_quantity || '';
    this.rfqQuality = this.product.rfq_quality || '';
    this.rfqDuration = this.product.rfq_duration || '';
    this.isRfqModalOpen = true;
  }

  saveRfqDetails() {
    if (!this.product) return;
    this.isSaving = true;
    
    this.api.updateProductRFQ(this.product.id, {
      quantity: this.rfqQuantity,
      quality: this.rfqQuality,
      duration: this.rfqDuration
    }).subscribe({
      next: () => {
        this.isRfqModalOpen = false;
        this.isSaving = false;
        this.fetchWorkspaceDetails(); // refresh
      },
      error: (err) => {
        console.error(err);
        this.isSaving = false;
      }
    });
  }

  async updateProductStage(newStage: number) {
    if (!this.product || newStage < 1 || newStage > 9 || this.isUpdatingProduct) return;
    
    const currentStageId = this.product.pipeline_stage || 1;
    const isAdvancing = newStage > currentStageId;
    
    if (isAdvancing && !this.canAdvanceStage(newStage === 9 ? 8 : currentStageId)) {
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
      this.completeTransaction();
      return;
    }

    this.isUpdatingProduct = true;
    this.api.updateProductStage(this.product.id, newStage).subscribe({
      next: () => {
        this.zone.run(() => {
          if (this.product) {
            this.product.pipeline_stage = newStage;
            if (!this.product.stage_history) this.product.stage_history = [];
            this.product.stage_history.push({
              id: 0,
              product_id: this.product.id,
              stage_id: newStage,
              created_at: new Date().toISOString()
            });
            this.refreshProductStory(this.product);
            this.viewingStageId = newStage;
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

  async completeTransaction() {
    if(!this.product) return;
    const summary = `
      Product: ${this.product.product_name}
      Destination Port: ${this.product.destination_port || 'Not Specified'}
      Incoterm: ${this.product.incoterm || 'FOB'}
      Documents Verified: ${this.product.documents?.length || 0} / 8
      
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
      this.isUpdatingProduct = true;
      this.cdr.detectChanges();

      this.api.updateProductStage(this.product.id, 9).subscribe({
        next: () => {
          this.zone.run(() => {
            if (this.product) {
              this.product.pipeline_stage = 9;
              this.refreshProductStory(this.product);
            }
            this.isUpdatingProduct = false;
            this.cdr.detectChanges();
          });
        },
        error: (err) => {
          this.zone.run(() => {
            console.error('Failed to close deal:', err);
            this.isUpdatingProduct = false;
            this.cdr.detectChanges();
          });
        }
      });
    }
  }

  getDocForStage(stage: number): ProductDocument | undefined {
    return this.product?.documents?.find(d => d.stage === stage);
  }

  canAdvanceStage(stageId: number): boolean {
    if(!this.product) return false;
    if (stageId === 1) {
      const hasDoc = !!this.getDocForStage(1);
      const hasData = !!(this.product.rfq_quantity && this.product.rfq_quality && this.product.rfq_duration);
      return hasDoc || hasData;
    }
    return !!this.getDocForStage(stageId);
  }

  onDocSelected(event: any, stage: number) {
    if(!this.product) return;
    const file = event.target.files[0];
    if (!file) return;

    this.isUploadingDoc = true;
    const formData = new FormData();
    formData.append('document', file);
    formData.append('stage', stage.toString());

    this.api.uploadProductDocument(this.product.id, formData).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isUploadingDoc = false;
          if (event.target) event.target.value = '';
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: (doc) => {
        this.zone.run(() => {
          if (this.product) {
            if (!this.product.documents) this.product.documents = [];
            this.product.documents.push(doc);
            this.refreshProductStory(this.product);
          }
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

  async removeDocument(stage: number) {
    if(!this.product) return;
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
    this.api.deleteProductDocument(this.product.id, stage).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isDeletingDoc = false;
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: () => {
        this.zone.run(() => {
          if (this.product) {
             this.product.documents = (this.product.documents || []).filter(d => d.stage !== stage);
             this.refreshProductStory(this.product);
          }
        });
      },
      error: (err) => console.error('Error deleting document:', err)
    });
  }

  openDocument(doc: ProductDocument) {
    const url = `http://localhost:8080/${doc.file_path}`;
    window.open(url, '_blank');
  }

  refreshProductStory(product: LeadProduct) {
    if (!product) return;
    const groups: any[] = [];
    const currentStage = product.pipeline_stage || 1;

    const getTime = (ts: any) => ts ? new Date(ts).getTime() : 0;

    const history = [...(product.stage_history || [])].sort((a,b) => 
      getTime(a.created_at) - getTime(b.created_at)
    );

    this.pipelineStages.forEach(stageDef => {
      const stageId = stageDef.id;
      const stageEvents: any[] = [];

      const entryRecord = history.find(h => h.stage_id === stageId);
      if (entryRecord) {
        stageEvents.push({
          type: 'milestone',
          label: `Milestone Reached: ${stageDef.label}`,
          icon: '🚩',
          timestamp: entryRecord.created_at
        });
      }

      if (product.documents && Array.isArray(product.documents)) {
        product.documents.filter(d => d.stage === stageId).forEach(d => {
          stageEvents.push({
            type: 'macro',
            label: `System: ${stageDef.label} Document Uploaded`,
            icon: '📄',
            timestamp: d.created_at
          });
        });
      }

      if (product.activities && Array.isArray(product.activities)) {
        product.activities.filter(a => a.stage_id === stageId).forEach(a => {
          stageEvents.push({
            type: 'micro',
            platform: a.platform,
            summary: a.summary,
            remarks: a.remarks,
            timestamp: a.occurred_at || a.created_at
          });
        });
      }

      stageEvents.sort((a, b) => getTime(a.timestamp) - getTime(b.timestamp));

      let durationDays = 0;
      if (entryRecord) {
        const entryTime = getTime(entryRecord.created_at);
        const nextEntry = history.find(h => getTime(h.created_at) > entryTime);
        const endTime = nextEntry ? getTime(nextEntry.created_at) : new Date().getTime();
        
        if (entryTime > 0) {
          durationDays = Math.ceil((endTime - entryTime) / (1000 * 60 * 60 * 24));
        }
      }

      const existingGroup = this.groupedStory.find(g => g.stageId === stageId);
      const isCurrent = currentStage === stageId;
      const hasDocument = product.documents?.some(d => d.stage === stageId) || false;
      
      groups.push({
        stageId: stageId,
        label: stageDef.label,
        icon: stageDef.icon,
        events: stageEvents,
        isExpanded: existingGroup ? existingGroup.isExpanded : isCurrent,
        durationDays: durationDays,
        isCurrent: isCurrent,
        totalUpdates: stageEvents.length,
        hasDocument: hasDocument
      });
    });

    this.groupedStory = groups;
  }

  isClosed(): boolean {
    return this.product?.pipeline_stage === 9;
  }

  toggleStageCollapse(stageId: number) {
    const group = this.groupedStory.find(g => g.stageId === stageId);
    if (group) {
      group.isExpanded = !group.isExpanded;
      this.cdr.detectChanges();
    }
  }

  addActivity(stageId: number) {
    if (!this.product || !this.activitySummary?.trim() || this.isAddingActivity) return;

    this.isAddingActivity = true;
    const payload = {
      platform: this.activityPlatform,
      activity_type: 'Interaction',
      summary: this.activitySummary.trim(),
      remarks: this.activityRemarks.trim(),
      stage_id: stageId,
      occurred_at: this.activityOccurredAt,
      follow_up_date: this.activityFollowUpDate || null
    };

    this.api.addDealActivity(this.product.id, payload).pipe(
      finalize(() => this.isAddingActivity = false)
    ).subscribe({
      next: (newActivity) => {
        if (this.product) {
          if (!this.product.activities) this.product.activities = [];
          this.product.activities.unshift(newActivity);
          this.refreshProductStory(this.product);
        }
        this.activitySummary = '';
        this.activityRemarks = '';
        this.activityOccurredAt = this.getNowLocal();
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Failed to log activity:', err);
        window.alert('Failed to log activity. Ensure your backend activity endpoints are active.');
      }
    });
  }

  getPlatformIcon(platform: string): string {
    const p = platform.toLowerCase();
    if (p.includes('whatsapp')) return '💬';
    if (p.includes('linkedin')) return '🔗';
    if (p.includes('email')) return '📧';
    return '🌐';
  }

  getRelativeTime(dateStr: string | Date | undefined): string {
    if (!dateStr) return '';
    const date = new Date(dateStr);
    const now = new Date();
    const diffMs = now.getTime() - date.getTime();
    const diffMins = Math.floor(diffMs / 60000);
    const diffHours = Math.floor(diffMs / 3600000);

    if (diffMins < 1) return 'Just now';
    if (diffMins < 60) return `${diffMins}m ago`;
    if (diffHours < 24) return `${diffHours}h ago`;
    return date.toLocaleDateString('en-IN', { day: 'numeric', month: 'short' });
  }
}

// Injecting missing UI state variables to satisfy the template compiler
