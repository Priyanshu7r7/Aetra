import { Component, Input, Output, EventEmitter, HostListener } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { AuthService } from '../../../core/services/auth.service';

@Component({
  selector: 'app-change-password-modal',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div *ngIf="isOpen" class="modal-backdrop" (click)="onBackdropClick($event)">
      <div class="modal-card glass-panel" (click)="$event.stopPropagation()">
        
        <!-- Modal Header -->
        <div class="modal-header">
          <div class="header-icon-wrap">
            <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <rect x="3" y="11" width="18" height="11" rx="2" ry="2"></rect>
              <path d="M7 11V7a5 5 0 0 1 10 0v4"></path>
            </svg>
          </div>
          <div class="header-text">
            <h3>Change Account Password</h3>
            <p>Update your personal login credentials</p>
          </div>
          <button type="button" class="close-btn" (click)="onClose()" [disabled]="isLoading">✕</button>
        </div>

        <!-- Alert Banners -->
        <div *ngIf="errorMessage" class="alert-banner alert-error">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="12" cy="12" r="10"></circle>
            <line x1="12" y1="8" x2="12" y2="12"></line>
            <line x1="12" y1="16" x2="12.01" y2="16"></line>
          </svg>
          <span>{{ errorMessage }}</span>
        </div>

        <div *ngIf="successMessage" class="alert-banner alert-success">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"></path>
            <polyline points="22 4 12 14.01 9 11.01"></polyline>
          </svg>
          <span>{{ successMessage }}</span>
        </div>

        <!-- Form Body -->
        <form (ngSubmit)="onSubmit()" class="form-body" *ngIf="!successMessage">
          
          <!-- Current Password -->
          <div class="form-group">
            <label class="form-label">
              <span>Current Password</span>
              <span class="required">*</span>
            </label>
            <div class="input-wrapper">
              <input 
                [type]="showOld ? 'text' : 'password'" 
                class="form-input" 
                placeholder="Enter current password" 
                [(ngModel)]="oldPassword" 
                name="oldPassword"
                required
                autocomplete="current-password"
                [disabled]="isLoading"
              />
              <button type="button" class="eye-btn" (click)="showOld = !showOld" tabindex="-1">
                <span *ngIf="!showOld">👁️</span>
                <span *ngIf="showOld">🙈</span>
              </button>
            </div>
          </div>

          <!-- New Password -->
          <div class="form-group">
            <label class="form-label">
              <span>New Password</span>
              <span class="required">*</span>
            </label>
            <div class="input-wrapper">
              <input 
                [type]="showNew ? 'text' : 'password'" 
                class="form-input" 
                placeholder="Minimum 6 characters" 
                [(ngModel)]="newPassword" 
                name="newPassword"
                required
                minlength="6"
                autocomplete="new-password"
                [disabled]="isLoading"
              />
              <button type="button" class="eye-btn" (click)="showNew = !showNew" tabindex="-1">
                <span *ngIf="!showNew">👁️</span>
                <span *ngIf="showNew">🙈</span>
              </button>
            </div>

            <!-- Strength Indicator -->
            <div class="strength-track" *ngIf="newPassword">
              <div class="strength-bar" [ngClass]="strengthClass" [style.width]="strengthPercent + '%'"></div>
            </div>
            <div class="strength-caption" *ngIf="newPassword">
              <span [ngClass]="strengthClass">{{ strengthLabel }}</span>
              <span class="hint" *ngIf="newPassword.length < 6"> (must be at least 6 characters)</span>
            </div>
          </div>

          <!-- Confirm New Password -->
          <div class="form-group">
            <label class="form-label">
              <span>Confirm New Password</span>
              <span class="required">*</span>
            </label>
            <div class="input-wrapper">
              <input 
                [type]="showConfirm ? 'text' : 'password'" 
                class="form-input" 
                placeholder="Re-enter new password" 
                [(ngModel)]="confirmPassword" 
                name="confirmPassword"
                required
                autocomplete="new-password"
                [disabled]="isLoading"
              />
              <button type="button" class="eye-btn" (click)="showConfirm = !showConfirm" tabindex="-1">
                <span *ngIf="!showConfirm">👁️</span>
                <span *ngIf="showConfirm">🙈</span>
              </button>
            </div>
            <p class="mismatch-hint" *ngIf="confirmPassword && newPassword !== confirmPassword">
              ⚠️ Passwords do not match
            </p>
          </div>

          <!-- Actions -->
          <div class="modal-footer">
            <button type="button" class="btn btn-cancel" (click)="onClose()" [disabled]="isLoading">
              Cancel
            </button>
            <button 
              type="submit" 
              class="btn btn-submit" 
              [disabled]="isLoading || !oldPassword || !newPassword || newPassword.length < 6 || newPassword !== confirmPassword">
              <span *ngIf="!isLoading">Update Password</span>
              <span *ngIf="isLoading" class="spinner-label">
                <span class="spinner"></span> Updating...
              </span>
            </button>
          </div>

        </form>

        <!-- Success Placeholder during redirect -->
        <div class="success-body" *ngIf="successMessage">
          <div class="success-icon-pulsing">
            <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="#10b981" stroke-width="2.5">
              <path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"></path>
              <polyline points="22 4 12 14.01 9 11.01"></polyline>
            </svg>
          </div>
          <h4>Password Changed Successfully</h4>
          <p>For your security, your session has been reset. Redirecting to login...</p>
        </div>

      </div>
    </div>
  `,
  styles: [`
    .modal-backdrop {
      position: fixed;
      top: 0;
      left: 0;
      width: 100vw;
      height: 100vh;
      background: rgba(4, 5, 10, 0.75);
      backdrop-filter: blur(14px);
      -webkit-backdrop-filter: blur(14px);
      z-index: 10000;
      display: flex;
      align-items: center;
      justify-content: center;
      padding: 1rem;
      animation: fadeIn 0.2s cubic-bezier(0.16, 1, 0.3, 1);
    }

    .modal-card {
      width: 100%;
      max-width: 480px;
      background: #0f1017;
      border: 1px solid rgba(255, 255, 255, 0.1);
      border-radius: 20px;
      box-shadow: 0 25px 60px rgba(0, 0, 0, 0.7), 0 0 35px rgba(99, 102, 241, 0.15);
      padding: 2rem;
      color: #fff;
      position: relative;
      animation: scaleUp 0.25s cubic-bezier(0.16, 1, 0.3, 1);
    }

    .modal-header {
      display: flex;
      align-items: center;
      gap: 1rem;
      margin-bottom: 1.5rem;
      position: relative;
    }

    .header-icon-wrap {
      width: 44px;
      height: 44px;
      border-radius: 12px;
      background: linear-gradient(135deg, rgba(99, 102, 241, 0.2) 0%, rgba(139, 92, 246, 0.2) 100%);
      border: 1px solid rgba(99, 102, 241, 0.3);
      display: flex;
      align-items: center;
      justify-content: center;
      color: #818cf8;
      flex-shrink: 0;
    }

    .header-text h3 {
      font-size: 1.25rem;
      font-weight: 700;
      color: #fff;
      margin: 0;
      letter-spacing: -0.01em;
    }

    .header-text p {
      font-size: 0.8125rem;
      color: rgba(255, 255, 255, 0.5);
      margin: 0.2rem 0 0;
    }

    .close-btn {
      margin-left: auto;
      background: rgba(255, 255, 255, 0.05);
      border: 1px solid rgba(255, 255, 255, 0.1);
      color: rgba(255, 255, 255, 0.6);
      width: 32px;
      height: 32px;
      border-radius: 8px;
      cursor: pointer;
      display: flex;
      align-items: center;
      justify-content: center;
      font-size: 0.9rem;
      transition: all 0.2s;
    }

    .close-btn:hover {
      background: rgba(255, 255, 255, 0.1);
      color: #fff;
    }

    .alert-banner {
      display: flex;
      align-items: center;
      gap: 0.75rem;
      padding: 0.75rem 1rem;
      border-radius: 10px;
      font-size: 0.84rem;
      margin-bottom: 1.25rem;
      animation: fadeIn 0.2s ease-in-out;
    }

    .alert-error {
      background: rgba(239, 68, 68, 0.12);
      border: 1px solid rgba(239, 68, 68, 0.3);
      color: #fca5a5;
    }

    .alert-success {
      background: rgba(16, 185, 129, 0.12);
      border: 1px solid rgba(16, 185, 129, 0.3);
      color: #6ee7b7;
    }

    .form-group {
      margin-bottom: 1.25rem;
    }

    .form-label {
      display: flex;
      justify-content: space-between;
      font-size: 0.8125rem;
      font-weight: 600;
      color: rgba(255, 255, 255, 0.8);
      margin-bottom: 0.5rem;
    }

    .required {
      color: #f87171;
    }

    .input-wrapper {
      position: relative;
      display: flex;
      align-items: center;
    }

    .form-input {
      width: 100%;
      background: rgba(255, 255, 255, 0.04);
      border: 1px solid rgba(255, 255, 255, 0.12);
      border-radius: 12px;
      padding: 0.75rem 2.75rem 0.75rem 1rem;
      color: #fff;
      font-size: 0.9rem;
      transition: all 0.2s;
      outline: none;
    }

    .form-input:focus {
      background: rgba(255, 255, 255, 0.07);
      border-color: #6366f1;
      box-shadow: 0 0 16px rgba(99, 102, 241, 0.25);
    }

    .eye-btn {
      position: absolute;
      right: 0.75rem;
      background: none;
      border: none;
      cursor: pointer;
      font-size: 1rem;
      opacity: 0.6;
      transition: opacity 0.2s;
    }

    .eye-btn:hover {
      opacity: 1;
    }

    .strength-track {
      height: 4px;
      background: rgba(255, 255, 255, 0.08);
      border-radius: 2px;
      margin-top: 0.5rem;
      overflow: hidden;
    }

    .strength-bar {
      height: 100%;
      transition: width 0.3s ease, background-color 0.3s ease;
    }

    .strength-bar.weak { background: #ef4444; }
    .strength-bar.medium { background: #f59e0b; }
    .strength-bar.strong { background: #10b981; }

    .strength-caption {
      font-size: 0.75rem;
      margin-top: 0.35rem;
      display: flex;
      align-items: center;
      gap: 0.3rem;
    }

    .strength-caption .weak { color: #f87171; font-weight: 600; }
    .strength-caption .medium { color: #fbbf24; font-weight: 600; }
    .strength-caption .strong { color: #34d399; font-weight: 600; }
    .strength-caption .hint { color: rgba(255, 255, 255, 0.4); }

    .mismatch-hint {
      color: #f87171;
      font-size: 0.75rem;
      margin-top: 0.35rem;
      margin-bottom: 0;
    }

    .modal-footer {
      display: flex;
      justify-content: flex-end;
      gap: 0.75rem;
      margin-top: 1.75rem;
      padding-top: 1.25rem;
      border-top: 1px solid rgba(255, 255, 255, 0.06);
    }

    .btn {
      padding: 0.75rem 1.4rem;
      border-radius: 11px;
      font-size: 0.875rem;
      font-weight: 600;
      cursor: pointer;
      transition: all 0.2s;
      border: none;
    }

    .btn-cancel {
      background: rgba(255, 255, 255, 0.06);
      color: rgba(255, 255, 255, 0.75);
      border: 1px solid rgba(255, 255, 255, 0.1);
    }

    .btn-cancel:hover:not(:disabled) {
      background: rgba(255, 255, 255, 0.1);
      color: #fff;
    }

    .btn-submit {
      background: linear-gradient(135deg, #6366f1 0%, #4f46e5 100%);
      color: #fff;
      box-shadow: 0 4px 15px rgba(99, 102, 241, 0.35);
    }

    .btn-submit:hover:not(:disabled) {
      box-shadow: 0 6px 20px rgba(99, 102, 241, 0.5);
      transform: translateY(-1px);
    }

    .btn:disabled {
      opacity: 0.5;
      cursor: not-allowed;
      transform: none;
    }

    .spinner-label {
      display: flex;
      align-items: center;
      gap: 0.5rem;
    }

    .spinner {
      width: 14px;
      height: 14px;
      border: 2px solid rgba(255, 255, 255, 0.3);
      border-top-color: #fff;
      border-radius: 50%;
      animation: spin 0.8s linear infinite;
    }

    .success-body {
      text-align: center;
      padding: 2rem 1rem 1rem;
    }

    .success-icon-pulsing {
      width: 64px;
      height: 64px;
      border-radius: 50%;
      background: rgba(16, 185, 129, 0.12);
      border: 1px solid rgba(16, 185, 129, 0.3);
      display: flex;
      align-items: center;
      justify-content: center;
      margin: 0 auto 1.25rem;
      animation: pulse 1.5s infinite;
    }

    .success-body h4 {
      font-size: 1.2rem;
      color: #fff;
      margin: 0 0 0.5rem;
    }

    .success-body p {
      font-size: 0.875rem;
      color: rgba(255, 255, 255, 0.6);
      margin: 0;
      line-height: 1.5;
    }

    @keyframes fadeIn {
      from { opacity: 0; }
      to { opacity: 1; }
    }

    @keyframes scaleUp {
      from { opacity: 0; transform: scale(0.95); }
      to { opacity: 1; transform: scale(1); }
    }

    @keyframes spin {
      to { transform: rotate(360deg); }
    }

    @keyframes pulse {
      0%, 100% { transform: scale(1); opacity: 1; }
      50% { transform: scale(1.08); opacity: 0.85; }
    }
  `]
})
export class ChangePasswordModalComponent {
  @Input() isOpen = false;
  @Output() close = new EventEmitter<void>();

  oldPassword = '';
  newPassword = '';
  confirmPassword = '';

  showOld = false;
  showNew = false;
  showConfirm = false;

  isLoading = false;
  errorMessage = '';
  successMessage = '';

  constructor(private authService: AuthService) {}

  @HostListener('document:keydown.escape')
  onEscape() {
    if (this.isOpen && !this.isLoading) {
      this.onClose();
    }
  }

  get strengthPercent(): number {
    if (!this.newPassword) return 0;
    let score = 0;
    if (this.newPassword.length >= 6) score += 35;
    if (this.newPassword.length >= 10) score += 25;
    if (/[A-Z]/.test(this.newPassword) && /[a-z]/.test(this.newPassword)) score += 20;
    if (/[0-9]/.test(this.newPassword) || /[^A-Za-z0-9]/.test(this.newPassword)) score += 20;
    return Math.min(score, 100);
  }

  get strengthClass(): string {
    const p = this.strengthPercent;
    if (p < 40) return 'weak';
    if (p < 75) return 'medium';
    return 'strong';
  }

  get strengthLabel(): string {
    const p = this.strengthPercent;
    if (p < 40) return 'Weak';
    if (p < 75) return 'Medium';
    return 'Strong';
  }

  onBackdropClick(event: MouseEvent) {
    if (!this.isLoading) {
      this.onClose();
    }
  }

  onClose() {
    this.resetForm();
    this.close.emit();
  }

  resetForm() {
    this.oldPassword = '';
    this.newPassword = '';
    this.confirmPassword = '';
    this.showOld = false;
    this.showNew = false;
    this.showConfirm = false;
    this.errorMessage = '';
    this.successMessage = '';
    this.isLoading = false;
  }

  onSubmit() {
    this.errorMessage = '';
    this.successMessage = '';

    if (!this.oldPassword) {
      this.errorMessage = 'Please enter your current password.';
      return;
    }

    if (!this.newPassword || this.newPassword.length < 6) {
      this.errorMessage = 'New password must be at least 6 characters.';
      return;
    }

    if (this.newPassword !== this.confirmPassword) {
      this.errorMessage = 'New passwords do not match.';
      return;
    }

    if (this.oldPassword === this.newPassword) {
      this.errorMessage = 'New password cannot be the same as the current password.';
      return;
    }

    this.isLoading = true;

    this.authService.changePassword({
      old_password: this.oldPassword,
      new_password: this.newPassword
    }).subscribe({
      next: (res) => {
        this.isLoading = false;
        this.successMessage = res?.message || 'Password changed successfully.';
        
        // As per backend security policy, tokens are invalidated. Cleanly redirect after 1.8s
        setTimeout(() => {
          this.authService.logout();
        }, 1800);
      },
      error: (err) => {
        this.isLoading = false;
        const backendError = err?.error?.error;
        if (backendError === 'incorrect old password') {
          this.errorMessage = 'The current password you entered is incorrect.';
        } else if (backendError) {
          this.errorMessage = backendError;
        } else {
          this.errorMessage = 'Failed to update password. Please verify your connection and try again.';
        }
      }
    });
  }
}
