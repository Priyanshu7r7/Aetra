import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule, Location } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterModule, Router } from '@angular/router';
import { buildDealRoute } from '../../../../core/utils/route.util';
import { ApiService } from '../../../../core/services/api.service';
import { DocumentWorkspaceStateService } from '../../../../core/services/document-workspace-state.service';
import { WorkspaceDocumentState, WorkspacePhaseGroup } from '../../../../core/models/document-workspace.models';
import { getCombinedPhasesForShipment, resolveActiveShipmentVault } from '../../../../core/utils/document-index.util';
import { ToastService } from '../../../../core/services/toast.service';
import { ProductDocument } from '../../../../core/models/product-document.interface';
import { Lead } from '../../../../core/models/lead.interface';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { finalize } from 'rxjs/operators';
import { forkJoin, of } from 'rxjs';
import { catchError } from 'rxjs/operators';
import { ShipLoaderComponent } from '../../../../shared/components/ship-loader/ship-loader.component';
import { ComplianceVerificationModalComponent } from '../compliance-verification-modal/compliance-verification-modal.component';

export interface VaultSlot {
  key: string;
  name: string;
  phase: number;
  scope: string;
  required: boolean;
  help: string;
  shipmentId?: number | null;
}

export interface Phase {
  id: number;
  name: string;
  slots: VaultSlot[];
}

@Component({
  selector: 'app-document-vault-page',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, ShipLoaderComponent, ComplianceVerificationModalComponent],
  templateUrl: './document-vault-page.component.html',
  styleUrls: ['./document-vault-page.component.css']
})
export class DocumentVaultPageComponent implements OnInit {
  leadId!: number;
  dealId!: number;
  lead: Lead | null = null;
  product: LeadProduct | null = null;
  firmProfile: any = null;

  loading = true;
  workspaceState: WorkspaceDocumentState | null = null;
  selectedShipmentId: number | null = null;
  vaultDocs: { [key: string]: ProductDocument } = {};
  isUploading: { [key: string]: boolean } = {};
  isVerifying: { [key: string]: boolean } = {};
  isDownloadingBulk = false;

  isComplianceModalOpen = false;
  vaultDocsList: any[] = [];
  phases: Phase[] = [];

  leadPublicId = '';
  dealPublicId = '';

  constructor(
    private route: ActivatedRoute,
    private router: Router,
    private location: Location,
    private api: ApiService,
    private workspaceStateSvc: DocumentWorkspaceStateService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private toast: ToastService
  ) { }

  ngOnInit() {
    this.route.params.subscribe(params => {
      const leadRef = params['id'] || '';
      const dealRef = params['dealId'] || '';
      if (!dealRef) return;
      this.loading = true;
      this.api.resolveDealRef(dealRef).subscribe({
        next: res => {
          this.leadId = res.lead_id;
          this.dealId = res.deal_id;
          this.leadPublicId = res.lead_public_id || '';
          this.dealPublicId = res.deal_public_id || '';
          if (
            this.leadPublicId &&
            this.dealPublicId &&
            (leadRef !== this.leadPublicId || dealRef !== this.dealPublicId)
          ) {
            const url = this.router.serializeUrl(
              this.router.createUrlTree(
                [...buildDealRoute(this.leadPublicId, this.dealPublicId, this.router.url), 'vault']
              )
            );
            this.location.replaceState(url);
          }
          this.loadData();
        },
        error: () => {
          this.loading = false;
          this.toast.error('Deal vault could not be loaded.');
          this.cdr.detectChanges();
        }
      });
    });
  }

  loadData() {
    this.loading = true;
    forkJoin({
      lead: this.api.getLead(this.leadId),
      firmProfile: this.api.getFirmProfile().pipe(catchError(() => of(null))),
      workspaceState: this.workspaceStateSvc.getWorkspaceDocumentState(this.dealId).pipe(catchError(() => of(null)))
    }).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.loading = false;
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: ({ lead, firmProfile, workspaceState }) => {
        this.zone.run(() => {
          this.lead = lead;
          this.product = lead.products?.find((p: any) => p.id === this.dealId) || null;
          this.firmProfile = firmProfile;
          this.workspaceState = workspaceState;
          if (workspaceState?.has_shipments && workspaceState.shipment_vaults?.length > 0) {
            const remembered = this.workspaceStateSvc.getSelectedShipmentId(this.dealId);
            const activeVault = resolveActiveShipmentVault(workspaceState, this.selectedShipmentId || remembered);
            this.selectedShipmentId = activeVault?.shipment?.id ?? workspaceState.shipment_vaults[0].shipment.id;
            if (this.selectedShipmentId) {
              this.workspaceStateSvc.setSelectedShipmentId(this.dealId, this.selectedShipmentId);
            }
          } else {
            this.selectedShipmentId = null;
          }
          this.projectVaultPhases();
        });
      },
      error: (err) => console.error('Failed to load vault data', err)
    });
  }

  onSelectShipment(shipmentId: number) {
    this.selectedShipmentId = shipmentId;
    this.workspaceStateSvc.setSelectedShipmentId(this.dealId, shipmentId);
    this.projectVaultPhases();
    this.cdr.detectChanges();
  }

  private projectVaultPhases() {
    const groups: WorkspacePhaseGroup[] = getCombinedPhasesForShipment(this.workspaceState, this.selectedShipmentId);
    const docsMap: { [key: string]: ProductDocument } = {};
    const list: ProductDocument[] = [];

    this.phases = groups
      .map(pg => {
        const uploadCards = (pg.docs || []).filter(d => d.source_type === 'upload');
        const slots: VaultSlot[] = uploadCards.map(d => {
          if (d.vault_doc) {
            docsMap[d.key] = d.vault_doc;
            list.push(d.vault_doc);
          }
          return {
            key: d.key,
            name: d.name,
            phase: d.phase,
            scope: d.scope,
            required: d.required,
            help: d.description,
            shipmentId: d.shipment_id ?? null
          };
        });
        return {
          id: pg.phase,
          name: pg.name,
          slots
        };
      })
      .filter(p => p.slots.length > 0);

    this.vaultDocs = docsMap;
    this.vaultDocsList = list;
  }

  isSlotRequired(slot: VaultSlot): boolean {
    return !!slot.required;
  }

  isSlotVisible(_slot: VaultSlot): boolean {
    return true;
  }

  getDocMode(slot: VaultSlot): 'Missing' | 'Uploaded' | 'Verified' {
    const doc = this.vaultDocs[slot.key];
    if (!doc) return 'Missing';
    if (doc.is_verified) return 'Verified';
    return 'Uploaded';
  }

  getDaysToExpiry(doc: ProductDocument): number | null {
    if (!doc || !doc.expires_at) return null;
    const now = new Date();
    const exp = new Date(doc.expires_at);
    const diffTime = exp.getTime() - now.getTime();
    return Math.ceil(diffTime / (1000 * 60 * 60 * 24));
  }

  onUpload(event: any, slot: VaultSlot) {
    const file = event.target.files[0];
    if (!file) return;

    this.isUploading[slot.key] = true;
    const targetShipment = slot.scope === 'SHIPMENT' ? (slot.shipmentId ?? this.selectedShipmentId) : null;
    this.workspaceStateSvc.uploadSlotDocument(this.dealId, slot.key, slot.phase, file, slot.scope, targetShipment).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isUploading[slot.key] = false;
          if (event.target) event.target.value = '';
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: () => {
        this.toast.success(`${slot.name} uploaded — verify it when confirmed.`);
        this.loadData();
      },
      error: (err) => {
        console.error('Upload failed', err);
        const errorMsg = err.error?.error || 'Upload failed — ensure file is under 10MB';
        this.toast.error(errorMsg);
      }
    });
  }

  markVerified(slotKey: string, docId: number) {
    this.isVerifying[slotKey] = true;
    this.api.verifyDocument(docId).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isVerifying[slotKey] = false;
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: () => {
        this.toast.success('Document verified and recorded.');
        this.loadData();
      },
      error: () => this.toast.error('Verification failed')
    });
  }

  openDoc(doc: ProductDocument) {
    window.open(this.api.getDocumentUrl(doc.file_path), '_blank');
  }

  bulkDownload() {
    this.isDownloadingBulk = true;
    this.api.bulkDownloadDocuments(this.dealId).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isDownloadingBulk = false;
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: (blob: Blob) => {
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = `Deal_${this.dealId}_Vault_${new Date().toISOString().slice(0, 10)}.zip`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(url);
      },
      error: () => this.toast.error('Bulk download failed')
    });
  }

  get progressSummary() {
    let requiredTotal = 0;
    let requiredVerified = 0;

    this.phases.forEach(p => {
      p.slots.forEach(s => {
        if (this.isSlotRequired(s)) {
          requiredTotal++;
          if (this.getDocMode(s) === 'Verified') requiredVerified++;
        }
      });
    });

    const percent = requiredTotal > 0 ? Math.round((requiredVerified / requiredTotal) * 100) : 100;
    return { verified: requiredVerified, total: requiredTotal, percent };
  }

  hasVisibleSlots(phase: Phase): boolean {
    return phase.slots.length > 0;
  }

  openComplianceModal() {
    this.isComplianceModalOpen = true;
  }

  closeComplianceModal() {
    this.isComplianceModalOpen = false;
  }

  onComplianceSaved() {
    this.loadData();
  }

  goBack() {
    this.router.navigate(
      buildDealRoute(this.leadPublicId || this.leadId, this.dealPublicId || this.dealId, this.router.url)
    );
  }

  getHealthColor(score: number): string {
    if (score >= 80) return '#10b981';
    if (score >= 50) return '#f59e0b';
    return '#ef4444';
  }
}
