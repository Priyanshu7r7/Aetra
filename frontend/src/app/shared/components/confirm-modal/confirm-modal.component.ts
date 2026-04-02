import { Component, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ConfirmService } from './confirm.service';

@Component({
  selector: 'app-confirm-modal',
  standalone: true,
  imports: [CommonModule],
  template: `
    <div *ngIf="confirmService.isOpen()" class="modal-overlay" style="z-index: 10001; backdrop-filter: blur(12px); background: rgba(0,0,0,0.6);" (click)="confirmService.handleAction(false)">
      <div class="glass-panel modal-content confirm-dialog" 
           [class.border-danger]="confirmService.options()?.type === 'danger' || confirmService.options()?.isDestructive"
           [class.border-warning]="confirmService.options()?.type === 'warning'"
           [class.border-info]="confirmService.options()?.type === 'info'"
           [class.border-success]="confirmService.options()?.type === 'success'"
           style="max-width: 440px; padding: 2.5rem; text-align: center; border-radius: 24px;" (click)="$event.stopPropagation()">
        
        <div class="confirm-icon-wrapper" 
             [class.bg-danger]="confirmService.options()?.type === 'danger' || confirmService.options()?.isDestructive"
             [class.bg-warning]="confirmService.options()?.type === 'warning'"
             [class.bg-info]="confirmService.options()?.type === 'info'"
             [class.bg-success]="confirmService.options()?.type === 'success'">
          <span class="icon-pulse">{{ getIcon() }}</span>
        </div>
        
        <h2 style="font-size: 1.625rem; margin-bottom: 0.75rem; color: #ffffff; font-weight: 800; letter-spacing: -0.02em;">
          {{ confirmService.options()?.title }}
        </h2>
        <p style="color: rgba(255, 255, 255, 0.7); font-size: 0.9375rem; line-height: 1.6; margin-bottom: 2.5rem; white-space: pre-line;">
          {{ confirmService.options()?.message }}
        </p>

        <div class="action-row-animate" style="display: flex; gap: 0.875rem; animation-delay: 0.1s;">
          <button class="btn btn-secondary" style="flex: 1; padding: 1rem; border-radius: 14px; font-weight: 700; font-size: 0.875rem; background: rgba(255,255,255,0.1); border: 1px solid rgba(255,255,255,0.1); color: #fff;" (click)="confirmService.handleAction(false)">
            {{ confirmService.options()?.cancelLabel }}
          </button>
          <button 
            class="btn" 
            [ngClass]="{
              'btn-danger': confirmService.options()?.type === 'danger' || confirmService.options()?.isDestructive,
              'btn-success': confirmService.options()?.type === 'success',
              'btn-primary': confirmService.options()?.type !== 'danger' && !confirmService.options()?.isDestructive && confirmService.options()?.type !== 'success'
            }"
            style="flex: 1.2; padding: 1rem; border-radius: 14px; font-weight: 800; font-size: 0.875rem; letter-spacing: 0.02em;" 
            (click)="confirmService.handleAction(true)">
            {{ confirmService.options()?.confirmLabel }}
          </button>
        </div>
      </div>
    </div>
  `,
  styles: [`
    .modal-overlay {
      position: fixed;
      top: 0;
      left: 0;
      width: 100vw;
      height: 100vh;
      display: flex;
      align-items: center;
      justify-content: center;
      padding: 1.5rem;
    }

    .confirm-dialog {
      animation: zoomIn 0.35s cubic-bezier(0.16, 1, 0.3, 1);
      border: 1px solid rgba(255, 255, 255, 0.1);
      background: linear-gradient(135deg, rgba(255,255,255,0.05) 0%, rgba(255,255,255,0.01) 100%);
      box-shadow: 0 40px 100px -20px rgba(0, 0, 0, 0.8);
      position: relative;
      width: 100%;
    }

    .border-danger { border: 1px solid rgba(239, 68, 68, 0.3) !important; box-shadow: 0 0 40px rgba(239, 68, 68, 0.1) !important; }
    .border-warning { border: 1px solid rgba(245, 158, 11, 0.3) !important; box-shadow: 0 0 40px rgba(245, 158, 11, 0.1) !important; }
    .border-info { border: 1px solid rgba(99, 102, 241, 0.3) !important; box-shadow: 0 0 40px rgba(99, 102, 241, 0.1) !important; }
    .border-success { border: 1px solid rgba(34, 197, 94, 0.3) !important; box-shadow: 0 0 40px rgba(34, 197, 94, 0.1) !important; }

    .confirm-icon-wrapper {
      width: 80px;
      height: 80px;
      margin: 0 auto 1.5rem;
      border-radius: 20px;
      display: flex;
      align-items: center;
      justify-content: center;
      font-size: 2.25rem;
      background: rgba(255,255,255,0.05);
      border: 1px solid rgba(255,255,255,0.1);
    }

    .bg-danger { background: rgba(239, 68, 68, 0.1); border-color: rgba(239, 68, 68, 0.2); }
    .bg-warning { background: rgba(245, 158, 11, 0.1); border-color: rgba(245, 158, 11, 0.2); }
    .bg-info { background: rgba(99, 102, 241, 0.1); border-color: rgba(99, 102, 241, 0.2); }
    .bg-success { background: rgba(34, 197, 94, 0.1); border-color: rgba(34, 197, 94, 0.2); }

    .btn-success {
      background: #22c55e !important;
      color: white !important;
      box-shadow: 0 4px 15px rgba(34, 197, 94, 0.4);
    }

    .icon-pulse {
      animation: pulse 2s infinite ease-in-out;
    }

    @keyframes pulse {
      0% { transform: scale(1); filter: brightness(1); }
      50% { transform: scale(1.1); filter: brightness(1.2); }
      100% { transform: scale(1); filter: brightness(1); }
    }

    @keyframes zoomIn {
      from { transform: scale(0.95) translateY(10px); opacity: 0; }
      to { transform: scale(1) translateY(0); opacity: 1; }
    }

    .btn {
      transition: all 0.3s cubic-bezier(0.16, 1, 0.3, 1) !important;
      position: relative;
      overflow: hidden;
    }

    .btn:hover {
      transform: translateY(-2px) scale(1.02);
      filter: brightness(1.1);
    }

    .btn:active {
      transform: translateY(0) scale(0.98);
    }

    /* Professional Shimmer Effect */
    .btn::after {
      content: "";
      position: absolute;
      top: -50%;
      left: -50%;
      width: 200%;
      height: 200%;
      background: linear-gradient(
        45deg,
        transparent,
        rgba(255, 255, 255, 0.1),
        transparent
      );
      transform: rotate(45deg);
      transition: 0.5s;
      opacity: 0;
    }

    .btn:hover::after {
      left: 100%;
      opacity: 1;
    }

    .action-row-animate {
      animation: slideUp 0.5s cubic-bezier(0.16, 1, 0.3, 1) forwards;
      opacity: 0;
    }

    @keyframes slideUp {
      from { transform: translateY(10px); opacity: 0; }
      to { transform: translateY(0); opacity: 1; }
    }
  `]
})
export class ConfirmModalComponent {
  confirmService = inject(ConfirmService);

  getIcon(): string {
    const opts = this.confirmService.options();
    if (opts?.icon) return opts.icon;
    switch (opts?.type) {
      case 'danger': return '🛑';
      case 'warning': return '⚠️';
      case 'success': return '✅';
      case 'info': return '🛡️';
      default: return 'ℹ️';
    }
  }
}
