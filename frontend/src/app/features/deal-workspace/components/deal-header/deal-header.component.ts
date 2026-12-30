import { Component, EventEmitter, Input, Output, HostListener, ElementRef, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { Router, RouterModule } from '@angular/router';
import { ComplianceDotComponent } from '../../../../shared/components/compliance-dot/compliance-dot.component';
import { WorkspaceTab } from '../../state/deal-workspace-gate.util';
import { buildLeadRoute } from '../../../../core/utils/route.util';
import { formatDealCode } from '../../../../core/utils/deal-format.util';
import { ToastService } from '../../../../core/services/toast.service';
import { formatOwnerRole } from '../../../dashboard/dashboard.util';

@Component({
  selector: 'app-deal-header',
  standalone: true,
  imports: [CommonModule, RouterModule, ComplianceDotComponent],
  templateUrl: './deal-header.component.html',
  styleUrls: ['./deal-header.component.css']
})
export class DealHeaderComponent {
  @Input() leadId!: number;
  @Input() product: any;
  @Input() lead: any;
  @Input() pipelineStages: any[] = [];
  @Input() complianceStatus: any;
  @Input() activeTab: WorkspaceTab = 'workflow';
  @Input() shipmentCount = 0;
  @Input() blockerCount = 0;
  @Input() activityCount = 0;
  @Input() urgentReminderCount = 0;
  @Input() hasOverdueReminder = false;
  @Input() netMarginPct: number | null = null;
  @Input() totalDealValue = 0;
  @Input() canReassign = false;

  @Output() activeTabChange = new EventEmitter<WorkspaceTab>();
  @Output() shareDeal = new EventEmitter<void>();
  @Output() shareDataPack = new EventEmitter<void>();
  @Output() openNotes = new EventEmitter<void>();
  @Output() openHelp = new EventEmitter<void>();
  @Output() openHealthPanel = new EventEmitter<void>();
  @Output() openProductIntelligence = new EventEmitter<void>();
  @Output() openStudio = new EventEmitter<void>();
  @Output() openEditDeal = new EventEmitter<void>();
  @Output() openReassign = new EventEmitter<void>();

  isShareMenuOpen = false;
  private router = inject(Router);
  private toast = inject(ToastService);

  constructor(private hostEl: ElementRef) {}

  get backToLeadRoute(): (string | number)[] {
    return buildLeadRoute(this.lead?.public_id || this.leadId, this.router.url);
  }

  get dealCodeLabel(): string {
    return formatDealCode(this.product);
  }

  get assignedOwnerLabel(): string {
    const dealOwnerName = String(this.product?.owner_name || '').trim();
    if (dealOwnerName) {
      const roleLabel = formatOwnerRole(this.product?.owner_role);
      const base = roleLabel ? `${dealOwnerName} (${roleLabel})` : dealOwnerName;
      const mgr = String(this.product?.owner_manager_name || '').trim();
      return mgr ? `${base} · Manager: ${mgr}` : base;
    }
    // Only inherit lead owner metadata when the deal has no distinct owner_user_id override.
    const dealOwnerId = Number(this.product?.owner_user_id) || 0;
    const leadOwnerId = Number(this.lead?.user_id) || 0;
    if (dealOwnerId === 0 || dealOwnerId === leadOwnerId) {
      const leadName = String(this.lead?.owner_name || '').trim();
      if (leadName) {
        const roleLabel = formatOwnerRole(this.lead?.owner_role);
        const base = roleLabel ? `${leadName} (${roleLabel})` : leadName;
        const mgr = String(this.lead?.owner_manager_name || '').trim();
        return mgr ? `${base} · Manager: ${mgr}` : base;
      }
    }
    return 'Unassigned';
  }

  copyDealCode(): void {
    const code = this.dealCodeLabel;
    if (!code) return;
    if (navigator?.clipboard?.writeText) {
      navigator.clipboard.writeText(code).then(
        () => this.toast.success(`Copied ${code}`),
        () => this.toast.success(`Reference: ${code}`)
      );
    } else {
      this.toast.success(`Reference: ${code}`);
    }
  }

  @HostListener('document:click', ['$event'])
  onDocClick(event: Event): void {
    if (this.isShareMenuOpen && !this.hostEl.nativeElement.contains(event.target)) {
      this.isShareMenuOpen = false;
    }
  }

  get currentStageLabel(): string {
    if (!this.product || !this.pipelineStages?.length) return '';
    const stageId = this.product.pipeline_stage || 1;
    const stage = this.pipelineStages.find(s => s.id === stageId);
    return stage ? stage.label : '';
  }

  getHealthClass(score: number): string {
    if (score >= 70) return 'health-good';
    if (score >= 40) return 'health-warning';
    return 'health-critical';
  }

  selectTab(tab: WorkspaceTab): void {
    this.activeTabChange.emit(tab);
  }

  toggleShareMenu(event: Event): void {
    event.stopPropagation();
    this.isShareMenuOpen = !this.isShareMenuOpen;
  }

  onShareBuyer(): void {
    this.isShareMenuOpen = false;
    this.shareDeal.emit();
  }

  onShareDataPack(): void {
    this.isShareMenuOpen = false;
    this.shareDataPack.emit();
  }
}
