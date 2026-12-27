import { Component, OnDestroy, OnInit, NgZone, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterModule } from '@angular/router';
import { Subscription } from 'rxjs';
import { finalize } from 'rxjs/operators';
import { ApiService } from '../../core/services/api.service';
import { AuthService } from '../../core/services/auth.service';
import { GlobalRemindersService } from '../../core/services/global-reminders.service';
import { computeCommitmentUrgency } from '../../core/utils/commitment-urgency.util';
import { buildDealRoute } from '../../core/utils/route.util';
import { formatDealCode } from '../../core/utils/deal-format.util';

@Component({
  selector: 'app-action-alerts',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  templateUrl: './action-alerts.html',
  styleUrls: ['./action-alerts.css']
})
export class ActionAlerts implements OnInit, OnDestroy {
  analytics: any = {};
  isLoading = true;
  ownerFilter = '';
  private changesSub?: Subscription;

  constructor(
    private api: ApiService,
    private router: Router,
    private zone: NgZone,
    private cdr: ChangeDetectorRef,
    private authService: AuthService,
    public reminders: GlobalRemindersService
  ) {}

  ngOnInit(): void {
    this.fetchAnalytics();
    this.reminders.refresh();
    this.changesSub = this.reminders.changes$.subscribe(() => this.fetchAnalytics());
  }

  ngOnDestroy(): void {
    this.changesSub?.unsubscribe();
  }

  fetchAnalytics() {
    this.isLoading = true;
    this.api.getDashboardAnalytics().pipe(
      finalize(() => {
        this.isLoading = false;
        this.cdr.detectChanges();
      })
    ).subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.analytics = data;
          if (this.ownerFilter && !this.ownerOptions.some((o) => o.id === this.ownerFilter)) {
            this.ownerFilter = '';
          }
          this.cdr.detectChanges();
        });
      },
      error: (err: any) => console.error(err)
    });
  }

  get ownerOptions(): { id: string; name: string }[] {
    const map = new Map<string, string>();
    const collect = (items: any[]) => {
      for (const a of items) {
        if (a?.owner_user_id) {
          const label = String(a.owner_name || '').trim() || `User #${a.owner_user_id}`;
          map.set(String(a.owner_user_id), label);
        }
      }
    };
    collect(this.analytics?.pending_actions || []);
    collect(this.reminders.liveAlerts().filter((a) => a.urgency.tier === 'CALM'));
    const nameCounts = new Map<string, number>();
    for (const name of map.values()) {
      const k = name.toLowerCase();
      nameCounts.set(k, (nameCounts.get(k) || 0) + 1);
    }
    return Array.from(map.entries())
      .map(([id, name]) => ({
        id,
        name: (nameCounts.get(name.toLowerCase()) || 0) > 1 ? `${name} (#${id})` : name,
      }))
      .sort((x, y) => x.name.localeCompare(y.name));
  }

  get pendingActions(): any[] {
    const list: any[] = this.analytics?.pending_actions || [];
    if (!this.ownerFilter) return list;
    return list.filter((a) => String(a?.owner_user_id || '') === this.ownerFilter);
  }

  get calmScheduledReminders() {
    const list = this.reminders.liveAlerts().filter((a) => a.urgency.tier === 'CALM');
    if (!this.ownerFilter) return list;
    return list.filter((a: any) => String(a?.owner_user_id || '') === this.ownerFilter);
  }

  isCommitmentAlert(alert: any): boolean {
    return Boolean(alert?.commitment_id) || String(alert?.action_type || '').startsWith('commitment_');
  }

  getUrgency(alert: any) {
    if (!alert?.due_at) return null;
    return computeCommitmentUrgency(alert.due_at, 'OPEN', this.reminders.nowMs());
  }

  badgeLabel(alert: any): string {
    const urg = this.getUrgency(alert);
    if (urg) return urg.badgeText;
    switch (alert?.action_type) {
      case 'stage_stuck':
        return 'Stage Stuck';
      case 'follow_up_due':
        return 'Follow Up';
      default:
        return 'No Activity';
    }
  }

  cardSeverityClass(alert: any): string {
    const urg = this.getUrgency(alert);
    if (urg) {
      if (urg.tier === 'OVERDUE' || urg.tier === 'CRITICAL') return 'danger';
      if (urg.tier === 'DUE_SOON') return 'warning';
      return 'calm';
    }
    return alert?.action_type === 'stage_stuck' ? 'danger' : 'warning';
  }

  navigateToDeal(alertOrProductId: any) {
    const alert = typeof alertOrProductId === 'object'
      ? alertOrProductId
      : this.pendingActions.find(a => a.product_id === alertOrProductId);
    if (!alert?.lead_id || !alert?.product_id) return;

    const userRole = this.authService.getUserRole();
    const queryParams = this.isCommitmentAlert(alert) ? { tab: 'activity' } : undefined;
    const leadRef = alert.lead_public_id || alert.lead_id;
    const dealRef = alert.product_public_id || alert.product_id;
    this.router.navigate(buildDealRoute(leadRef, dealRef, userRole), { queryParams });
  }

  dealCode(item: any): string {
    return formatDealCode(item, item?.product_id);
  }
}
