import { Component, OnInit, OnDestroy, HostListener, ElementRef, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { NotificationService } from '../../../core/services/notification.service';
import { ApiService } from '../../../core/services/api.service';
import { Notification } from '../../../core/models/notification.interface';
import { Subscription } from 'rxjs';
import { Router } from '@angular/router';
import { AuthService } from '../../../core/services/auth.service';
import { ToastService } from '../../../core/services/toast.service';
import { buildDealRoute, buildLeadRoute } from '../../../core/utils/route.util';

@Component({
  selector: 'app-notification-bell',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './notification-bell.component.html',
  styleUrl: './notification-bell.component.css'
})
export class NotificationBellComponent implements OnInit, OnDestroy {
  unreadCount = 0;
  notifications: Notification[] = [];
  showDropdown = false;
  loading = false;
  private countSub?: Subscription;

  constructor(
    public notifService: NotificationService,
    private api: ApiService,
    private authService: AuthService,
    private router: Router,
    private elementRef: ElementRef,
    private toast: ToastService,
    private cdr: ChangeDetectorRef
  ) {}

  ngOnInit() {
    this.countSub = this.notifService.unreadCount$.subscribe(count => {
      queueMicrotask(() => {
        this.unreadCount = count;
        this.cdr.markForCheck();
      });
    });
    // Eager load notifications so they are ready before the user clicks
    this.loadNotifications();
  }

  ngOnDestroy() {
    this.countSub?.unsubscribe();
  }

  toggleDropdown() {
    this.showDropdown = !this.showDropdown;
    if (this.showDropdown) {
      this.loadNotifications();
    }
  }

  loadNotifications() {
    this.loading = true;
    this.notifService.getNotifications().subscribe({
      next: (data) => {
        this.notifications = data.slice(0, 10);
        this.loading = false;
      },
      error: () => {
        this.loading = false;
      }
    });
  }

  markAllRead(event: Event) {
    event.stopPropagation();
    this.notifService.markAllRead().subscribe(() => {
      this.notifications.forEach(n => n.is_read = true);
      this.unreadCount = 0;
    });
  }

  handleNotificationClick(n: Notification) {
    if (!n.is_read) {
      this.notifService.markRead(n.id).subscribe();
      n.is_read = true;
    }

    const roleOrUrl = this.authService.getUserRole() === 'individual' ? 'individual' : this.router.url;
    const targetTab = this.resolveNotificationTab(n.type);
    const queryParams: Record<string, string> = {};
    if (targetTab) queryParams['tab'] = targetTab;
    const alertSymbol = this.extractAlertSymbol(n);
    if (alertSymbol) queryParams['alert'] = alertSymbol;
    const navExtras = Object.keys(queryParams).length > 0 ? { queryParams } : undefined;
    this.showDropdown = false;

    const nType = (n.type || '').toLowerCase();
    if (
      nType === 'approval_requested' ||
      nType === 'approval_decided' ||
      nType === 'approval_voided_stale' ||
      nType === 'approval_escalated' ||
      nType === 'break_glass_override'
    ) {
      this.router.navigate(['/firm/approvals']);
      return;
    }
    if (
      nType === 'bank_details_changed' ||
      nType === 'bank_change_approved' ||
      nType === 'bank_details_reverted'
    ) {
      this.router.navigate(['/firm/profile']);
      return;
    }

    if (n.lead_id && n.deal_product_id) {
      this.router.navigate(buildDealRoute(n.lead_id, n.deal_product_id, roleOrUrl), navExtras);
      return;
    }

    if (n.deal_product_id) {
      this.api.resolveDealRef(n.deal_product_id).subscribe({
        next: (ref) => {
          const leadRef = ref.lead_public_id || ref.lead_id;
          const dealRef = ref.deal_public_id || ref.deal_id || n.deal_product_id;
          this.router.navigate(buildDealRoute(leadRef, dealRef, roleOrUrl), navExtras);
        },
        error: () => {
          this.toast.error('Deal linked to this notification could not be opened.');
        }
      });
      return;
    }

    if (n.lead_id) {
      this.router.navigate(buildLeadRoute(n.lead_id, roleOrUrl));
    }
  }

  private extractAlertSymbol(n: Notification): string | null {
    if ((n.type || '').toLowerCase() !== 'wto_zero_day') return null;
    const match = (n.title || '').match(/\(([A-Z]\/[A-Z0-9\/-]+)\)/i);
    if (match?.[1]) return match[1].toUpperCase();
    return 'wto';
  }

  private resolveNotificationTab(type: string): 'workflow' | 'cargo' | 'compliance' | 'financials' | 'activity' | null {
    switch ((type || '').toLowerCase()) {
      case 'overdue_commitment':
      case 'due_soon_commitment':
      case 'deal_idle':
        return 'activity';
      case 'wto_zero_day':
      case 'ofac_rescan_alert':
      case 'sanctions_alert':
        return 'compliance';
      case 'doc_expiry':
        return 'workflow';
      default:
        return null;
    }
  }

  @HostListener('document:click', ['$event'])
  onClickOutside(event: Event) {
    if (!this.elementRef.nativeElement.contains(event.target)) {
      this.showDropdown = false;
    }
  }

  formatTime(dateStr: string): string {
    const date = new Date(dateStr);
    const now = new Date();
    const seconds = Math.floor((now.getTime() - date.getTime()) / 1000);

    if (seconds < 60) return 'just now';
    const minutes = Math.floor(seconds / 60);
    if (minutes < 60) return `${minutes}m ago`;
    const hours = Math.floor(minutes / 60);
    if (hours < 24) return `${hours}h ago`;
    const days = Math.floor(hours / 24);
    return `${days}d ago`;
  }
}
