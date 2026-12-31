import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { HttpClient } from '@angular/common/http';
import { AuthService } from '../../core/services/auth.service';
import { ApiService } from '../../core/services/api.service';
import { AccessControlService, AssignableOwner, DealVisibilityMode, TeamSummaryMember } from '../../core/services/access-control.service';
import { BillingEntitlements, BillingService } from '../../core/services/billing.service';
import {
  DESK_PRESET_CARDS,
  DeskPreset,
  GovernancePolicy,
  GovernanceService,
} from '../../core/services/governance.service';

@Component({
  selector: 'app-team-management',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './team-management.component.html',
  styleUrl: './team-management.component.css'
})
export class TeamManagementComponent implements OnInit {
  team: TeamSummaryMember[] = [];
  showTeamModal = false;
  newTeamMember: { name: string; email: string; password: string; manager_id: number | null } = { name: '', email: '', password: '', manager_id: null };
  updatingManagerId = 0;
  isCreatingMember = false;
  teamError = '';
  loadError = '';

  // Reassign & Deactivate modal
  showDeactivateModal = false;
  deactivatingMember: TeamSummaryMember | null = null;
  assignableTargets: AssignableOwner[] = [];
  deactivateTargetUserId = 0;
  deactivateLoading = false;
  deactivateSaving = false;
  deactivateError = '';

  // Deal Visibility & Cost Privacy Policy (firm_owner edits; manager reads)
  policyLoading = false;
  policySaving = false;
  policyMessage = '';
  policyError = '';
  canManagePolicy = false;
  visibilityMode: DealVisibilityMode = 'team_private';
  hideCostsFromEmployees = false;

  // Billing usage meter & upgrade requests
  entitlements: BillingEntitlements | null = null;
  upgradeRequesting = false;
  upgradeMessage = '';
  upgradeError = '';

  // Governance policy & 5-card Desk Picker
  readonly deskCards = DESK_PRESET_CARDS;
  govPolicy: GovernancePolicy | null = null;
  govMode: 'standard' | 'strict_four_eyes' = 'standard';
  govSlaHours = 24;
  govRequireBankHold = false;
  govSaving = false;
  govMessage = '';
  govError = '';

  showDeskModal = false;
  deskMember: TeamSummaryMember | null = null;
  selectedDesk: DeskPreset = 'general';
  showAdvancedPerms = false;
  advancedPermsJson = '{}';
  deskSaving = false;
  deskError = '';

  constructor(
    private http: HttpClient,
    private api: ApiService,
    private authService: AuthService,
    private accessControl: AccessControlService,
    private billingService: BillingService,
    private govService: GovernanceService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone
  ) {}

  get isManager(): boolean {
    return (this.authService.getUserRole() || '').toLowerCase() === 'manager';
  }

  get memberLabel(): string {
    return this.isManager ? 'Employee' : 'Team Member';
  }

  get managerOptions(): TeamSummaryMember[] {
    return this.team.filter(m => (m.role || '').toLowerCase() === 'manager');
  }

  get currentUserId(): number {
    return Number(this.authService.getCurrentUser()?.id || 0);
  }

  private isDescendant(ancestorId: number, candidateId: number): boolean {
    if (!ancestorId || !candidateId || ancestorId === candidateId) return false;
    const visited = new Set<number>();
    let cur: number | null | undefined = candidateId;
    while (cur && cur > 0) {
      if (visited.has(cur)) return false;
      visited.add(cur);
      const node = this.team.find(m => m.id === cur);
      if (!node || !node.manager_id) return false;
      if (node.manager_id === ancestorId) return true;
      cur = node.manager_id;
    }
    return false;
  }

  managerOptionsFor(member: TeamSummaryMember): TeamSummaryMember[] {
    return this.managerOptions.filter(m => m.id !== member.id && !this.isDescendant(member.id, m.id));
  }

  onManagerChange(member: TeamSummaryMember, rawVal: string | number | null): void {
    const parsed = rawVal === '' || rawVal === null || rawVal === undefined ? null : Number(rawVal);
    if (parsed !== null && Number.isNaN(parsed)) return;
    if ((member.manager_id ?? null) === parsed) return;
    this.updatingManagerId = member.id;
    this.policyMessage = '';
    this.policyError = '';
    this.accessControl.updateUserManager(member.id, parsed).subscribe({
      next: (res) => {
        this.zone.run(() => {
          this.updatingManagerId = 0;
          this.policyMessage = res.manager_name
            ? `${res.user_name} now reports to ${res.manager_name}.`
            : `${res.user_name} now reports directly to Firm Owner.`;
          this.fetchTeam();
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.updatingManagerId = 0;
          this.policyError = err?.error?.error || 'Could not update reporting manager.';
          // Reset row reference so the <select> snaps back cleanly to the saved manager_id.
          this.team = this.team.map(m => m.id === member.id ? { ...m } : m);
          this.fetchTeam();
          this.cdr.detectChanges();
        });
      }
    });
  }

  ngOnInit() {
    this.fetchTeam();
    this.fetchAccessPolicy();
    this.fetchEntitlements();
    this.fetchGovernancePolicy();
  }

  fetchGovernancePolicy() {
    this.govService.getGovernancePolicy().subscribe({
      next: (p) => {
        this.zone.run(() => {
          this.govPolicy = p;
          this.govMode = p.governance_mode === 'strict_four_eyes' ? 'strict_four_eyes' : 'standard';
          this.govSlaHours = p.approval_sla_hours || 24;
          this.govRequireBankHold = !!p.require_bank_change_approval;
          this.cdr.detectChanges();
        });
      },
      error: () => {}
    });
  }

  saveGovernancePolicy() {
    if (!this.canManagePolicy || this.govSaving) return;
    this.govSaving = true;
    this.govMessage = '';
    this.govError = '';
    this.govService.updateGovernancePolicy({
      governance_mode: this.govMode,
      approval_sla_hours: Number(this.govSlaHours) || 24,
      require_bank_change_approval: this.govRequireBankHold,
    }).subscribe({
      next: (p) => {
        this.zone.run(() => {
          this.govPolicy = p;
          this.govMode = p.governance_mode;
          this.govSlaHours = p.approval_sla_hours;
          this.govRequireBankHold = !!p.require_bank_change_approval;
          this.govSaving = false;
          this.govMessage = 'Governance policy updated.';
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          if (this.govPolicy) {
            this.govMode = this.govPolicy.governance_mode === 'strict_four_eyes' ? 'strict_four_eyes' : 'standard';
            this.govSlaHours = this.govPolicy.approval_sla_hours || 24;
            this.govRequireBankHold = !!this.govPolicy.require_bank_change_approval;
          }
          this.govError = err?.error?.error || 'Could not update governance policy.';
          this.govSaving = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  openDeskModal(member: TeamSummaryMember) {
    this.deskMember = member;
    const rawDesk = (member.desk || 'general').toLowerCase() as DeskPreset;
    this.selectedDesk = this.deskCards.some(c => c.key === rawDesk) ? rawDesk : 'general';
    this.showAdvancedPerms = false;
    this.advancedPermsJson = '{}';
    this.deskError = '';
    this.showDeskModal = true;
  }

  closeDeskModal() {
    this.showDeskModal = false;
    this.deskMember = null;
  }

  saveMemberDesk() {
    if (!this.deskMember || this.deskSaving) return;
    let parsedPerms: Record<string, boolean> | undefined;
    if (this.showAdvancedPerms && this.hasFeature('advanced_permissions')) {
      try {
        const obj = JSON.parse(this.advancedPermsJson || '{}');
        if (!obj || typeof obj !== 'object' || Array.isArray(obj)) {
          this.deskError = 'Advanced permissions must be a JSON object of {"capability": true/false}.';
          return;
        }
        parsedPerms = obj;
      } catch {
        this.deskError = 'Advanced permissions JSON is invalid.';
        return;
      }
    }
    this.deskSaving = true;
    this.deskError = '';
    this.govService.updateUserDesk(this.deskMember.id, this.selectedDesk, parsedPerms).subscribe({
      next: () => {
        this.zone.run(() => {
          this.deskSaving = false;
          this.policyMessage = `Assigned "${this.selectedDesk}" desk to ${this.deskMember?.name}.`;
          this.closeDeskModal();
          this.fetchTeam();
          this.fetchGovernancePolicy();
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.deskError = err?.error?.error || 'Failed to update desk.';
          this.deskSaving = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  fetchEntitlements() {
    this.billingService.getEntitlements().subscribe({
      next: (ent) => {
        this.zone.run(() => {
          this.entitlements = ent;
          this.cdr.detectChanges();
        });
      },
      error: () => {}
    });
  }

  hasFeature(key: string): boolean {
    return !!this.entitlements?.features?.includes(key);
  }

  requestPlanUpgrade(planCode = 'team_10', note = '') {
    if (this.upgradeRequesting) return;
    this.upgradeRequesting = true;
    this.upgradeMessage = '';
    this.upgradeError = '';
    this.billingService.requestUpgrade(planCode, note).subscribe({
      next: (res) => {
        this.zone.run(() => {
          this.upgradeMessage = res?.message || 'Upgrade request submitted.';
          this.upgradeRequesting = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.upgradeError = err?.error?.error || 'Could not submit upgrade request.';
          this.upgradeRequesting = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  fetchAccessPolicy() {
    this.policyLoading = true;
    this.policyError = '';
    this.accessControl.getAccessPolicy().subscribe({
      next: (p) => {
        this.zone.run(() => {
          this.visibilityMode = p?.deal_visibility_mode === 'open' ? 'open' : 'team_private';
          this.hideCostsFromEmployees = !!p?.hide_costs_from_employees;
          this.canManagePolicy = !!p?.can_manage_policy;
          this.policyLoading = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.policyError = err?.error?.error || 'Could not load visibility policy.';
          this.policyLoading = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  setVisibilityMode(mode: DealVisibilityMode) {
    if (!this.canManagePolicy) return;
    this.visibilityMode = mode;
    this.policyMessage = '';
    this.policyError = '';
  }

  saveAccessPolicy() {
    if (!this.canManagePolicy) return;
    this.policySaving = true;
    this.policyMessage = '';
    this.policyError = '';
    this.accessControl.updateAccessPolicy({
      deal_visibility_mode: this.visibilityMode,
      hide_costs_from_employees: this.hideCostsFromEmployees
    }).subscribe({
      next: (p) => {
        this.zone.run(() => {
          this.visibilityMode = p.deal_visibility_mode;
          this.hideCostsFromEmployees = p.hide_costs_from_employees;
          this.policySaving = false;
          this.policyMessage = 'Visibility policy saved and applied immediately across your team.';
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.policyError = err?.error?.error || 'Failed to save visibility policy.';
          this.policySaving = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  fetchTeam() {
    this.loadError = '';
    this.accessControl.getTeamSummary().subscribe({
      next: (data) => {
        this.zone.run(() => {
          this.team = Array.isArray(data) ? data : [];
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.loadError = err?.error?.error || 'Failed to load team members.';
          this.cdr.detectChanges();
        });
      }
    });
  }

  openDeactivateModal(member: TeamSummaryMember) {
    this.deactivatingMember = member;
    this.showDeactivateModal = true;
    this.deactivateLoading = true;
    this.deactivateError = '';
    this.deactivateTargetUserId = 0;
    this.accessControl.getAssignableUsers().subscribe({
      next: (users) => {
        this.zone.run(() => {
          this.assignableTargets = (Array.isArray(users) ? users : []).filter(u => u.id !== member.id);
          this.deactivateTargetUserId = this.assignableTargets[0]?.id || 0;
          this.deactivateLoading = false;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.deactivateError = err?.error?.error || 'Failed to load replacement owners.';
          this.deactivateLoading = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  closeDeactivateModal() {
    this.showDeactivateModal = false;
    this.deactivatingMember = null;
  }

  confirmDeactivate() {
    if (!this.deactivatingMember || !this.deactivateTargetUserId) return;
    this.deactivateSaving = true;
    this.deactivateError = '';
    this.accessControl.reassignAndDeactivateUser(this.deactivatingMember.id, this.deactivateTargetUserId).subscribe({
      next: (res) => {
        this.zone.run(() => {
          this.deactivateSaving = false;
          this.policyMessage = `Member deactivated. Transferred ${res.leads_moved} lead(s) and ${res.deals_moved} deal(s).`;
          this.closeDeactivateModal();
          this.fetchTeam();
          this.fetchEntitlements();
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.deactivateError = err?.error?.error || 'Failed to deactivate team member.';
          this.deactivateSaving = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  openTeamModal() {
    this.showTeamModal = true;
    this.teamError = '';
    this.newTeamMember = { name: '', email: '', password: '', manager_id: this.isManager ? null : (this.currentUserId || null) };
  }

  closeTeamModal() {
    this.showTeamModal = false;
  }

  createMember() {
    if (!this.newTeamMember.name || !this.newTeamMember.email || !this.newTeamMember.password) return;
    this.isCreatingMember = true;
    this.teamError = '';

    const payload: any = {
      name: this.newTeamMember.name,
      email: this.newTeamMember.email,
      password: this.newTeamMember.password
    };
    if (!this.isManager && this.newTeamMember.manager_id && this.newTeamMember.manager_id > 0) {
      payload.manager_id = Number(this.newTeamMember.manager_id);
    }

    this.http.post<any>(`${this.api.apiUrl}/users`, payload).subscribe({
      next: (created) => {
        this.zone.run(() => {
          this.isCreatingMember = false;
          const mgrName = !this.isManager && payload.manager_id && payload.manager_id !== this.currentUserId
            ? (this.managerOptions.find(m => m.id === payload.manager_id)?.name || '')
            : '';
          this.policyMessage = mgrName
            ? `${created?.name || payload.name} added and reports to ${mgrName}.`
            : `${created?.name || payload.name} added to your team.`;
          this.closeTeamModal();
          this.fetchTeam();
          this.fetchEntitlements();
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          const msg = err?.error?.error || `Failed to create ${this.memberLabel.toLowerCase()}.`;
          this.teamError = err?.error?.code === 'SEAT_LIMIT_REACHED'
            ? `${msg} Click "Request Upgrade" on the usage bar to add more seats.`
            : msg;
          this.isCreatingMember = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  getTeamInitial(name: string): string {
    return name ? name.charAt(0).toUpperCase() : '?';
  }

  getDeskLabel(desk?: string): string {
    const key = (desk || 'general').toLowerCase();
    return this.deskCards.find(c => c.key === key)?.title || 'General';
  }
}
