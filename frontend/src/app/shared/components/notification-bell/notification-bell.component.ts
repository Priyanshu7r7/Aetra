import { Component, OnInit, OnDestroy, HostListener, ElementRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { NotificationService } from '../../../core/services/notification.service';
import { Notification } from '../../../core/models/notification.interface';
import { Subscription } from 'rxjs';
import { Router } from '@angular/router';
import { ToastService } from '../../../core/services/toast.service';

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
    private router: Router,
    private elementRef: ElementRef,
    private toast: ToastService
  ) {}

  ngOnInit() {
    this.countSub = this.notifService.unreadCount$.subscribe(count => {
      this.unreadCount = count;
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

    if (n.lead_id && n.deal_product_id) {
      this.router.navigate(['/firm', 'lead', n.lead_id, 'deal', n.deal_product_id]);
    } else if (n.deal_product_id) {
      this.toast.error('This legacy notification cannot be opened as it is missing Deal routing data.');
    }
    this.showDropdown = false;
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
