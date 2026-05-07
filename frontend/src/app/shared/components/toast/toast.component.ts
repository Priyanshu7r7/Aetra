import { Component, OnInit, OnDestroy } from '@angular/core';
import { CommonModule } from '@angular/common';
import { Subscription } from 'rxjs';
import { ToastService, Toast } from '../../../core/services/toast.service';

@Component({
  selector: 'app-toast',
  standalone: true,
  imports: [CommonModule],
  template: `
    <div class="toast-container" aria-live="polite">
      <div
        *ngFor="let toast of toasts; trackBy: trackById"
        class="toast"
        [class]="'toast-' + toast.type"
        [class.toast-exit]="toast.exiting"
        (mouseenter)="pauseTimer(toast)"
        (mouseleave)="resumeTimer(toast)"
      >
        <div class="toast-status-line" [style.background-color]="getStatusColor(toast.type)"></div>
        <div class="toast-icon" [style.color]="getStatusColor(toast.type)">
          {{ getIcon(toast.type) }}
        </div>
        <div class="toast-content">
          <p class="toast-message">{{ toast.message }}</p>
        </div>
        <button class="toast-close" (click)="removeToast(toast.id)">×</button>
      </div>
    </div>
  `,
  styleUrls: ['./toast.component.css']
})
export class ToastComponent implements OnInit, OnDestroy {
  toasts: (Toast & { exiting?: boolean; timer?: any; startTime?: number; remaining?: number })[] = [];
  private sub?: Subscription;
  private readonly DEFAULT_DURATION = 3500;

  constructor(private toastService: ToastService) {}

  ngOnInit() {
    this.sub = this.toastService.toasts$.subscribe(toast => {
      const newToast = { ...toast, startTime: Date.now(), remaining: this.DEFAULT_DURATION };
      this.toasts.push(newToast);
      this.startDismissTimer(newToast);
    });
  }

  ngOnDestroy() {
    this.sub?.unsubscribe();
    this.toasts.forEach(t => clearTimeout(t.timer));
  }

  startDismissTimer(toast: any) {
    toast.timer = setTimeout(() => {
      this.removeToast(toast.id);
    }, toast.remaining);
  }

  pauseTimer(toast: any) {
    clearTimeout(toast.timer);
    const elapsed = Date.now() - (toast.startTime || 0);
    toast.remaining = Math.max(0, (toast.remaining || this.DEFAULT_DURATION) - elapsed);
  }

  resumeTimer(toast: any) {
    toast.startTime = Date.now();
    this.startDismissTimer(toast);
  }

  removeToast(id: number) {
    const toast = this.toasts.find(t => t.id === id);
    if (toast && !toast.exiting) {
      toast.exiting = true;
      // Allow fade-out animation before removal
      setTimeout(() => {
        this.toasts = this.toasts.filter(t => t.id !== id);
      }, 200);
    }
  }

  getStatusColor(type: string): string {
    switch (type) {
      case 'success': return '#00C896';
      case 'warning': return '#F6A623';
      case 'error': return '#F05454';
      default: return '#4FACFE';
    }
  }

  getIcon(type: string): string {
    switch (type) {
      case 'success': return '✓';
      case 'warning': return '⚠';
      case 'error': return '✕';
      default: return 'ℹ';
    }
  }

  trackById(_: number, t: Toast) {
    return t.id;
  }
}
