import { Component, EventEmitter, Input, OnChanges, Output, SimpleChanges, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { AccessControlService, AssignableOwner, ReassignDealResponse } from '../../../../core/services/access-control.service';

@Component({
  selector: 'app-reassign-owner-modal',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="ro-overlay" *ngIf="open" (click)="close()">
      <div class="ro-modal" (click)="$event.stopPropagation()">
        <div class="ro-head">
          <div>
            <h3>Reassign Deal Owner</h3>
            <p>{{ dealLabel || 'Select the team member responsible for this deal.' }}</p>
          </div>
          <button type="button" class="ro-close" (click)="close()" aria-label="Close">×</button>
        </div>

        <div class="ro-body">
          <div *ngIf="errorMsg" class="ro-alert">{{ errorMsg }}</div>
          <div *ngIf="loading" class="ro-loading">Loading eligible team members…</div>

          <ng-container *ngIf="!loading">
            <label class="ro-label">New Owner</label>
            <select class="ro-input" [(ngModel)]="selectedOwnerId">
              <option [ngValue]="0" disabled>Select owner…</option>
              <option *ngFor="let o of owners" [ngValue]="o.id">
                {{ o.name }} ({{ formatRole(o.role) }}){{ o.id === currentOwnerId ? ' — Current' : '' }}
              </option>
            </select>

            <label class="ro-label">Handoff Note (optional)</label>
            <textarea class="ro-input ro-area" [(ngModel)]="reason" maxlength="300"
                      placeholder="e.g., Moving to regional team for shipment execution"></textarea>
            <p class="ro-hint">Ownership changes are recorded permanently in the deal ledger and notify the new owner.</p>
          </ng-container>
        </div>

        <div class="ro-foot">
          <button type="button" class="ro-btn secondary" (click)="close()">Cancel</button>
          <button type="button" class="ro-btn primary"
                  [disabled]="loading || saving || !selectedOwnerId || selectedOwnerId === currentOwnerId"
                  (click)="submit()">
            {{ saving ? 'Reassigning…' : 'Confirm Reassign' }}
          </button>
        </div>
      </div>
    </div>
  `,
  styles: [`
    .ro-overlay { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.72); backdrop-filter: blur(8px); z-index: 2200; display: flex; align-items: center; justify-content: center; padding: 1rem; }
    .ro-modal { width: 100%; max-width: 460px; background: #0f172a; border: 1px solid rgba(148, 163, 184, 0.2); border-radius: 16px; color: #f8fafc; box-shadow: 0 24px 60px rgba(0, 0, 0, 0.55); overflow: hidden; }
    .ro-head { display: flex; justify-content: space-between; gap: 1rem; padding: 1.25rem 1.4rem; border-bottom: 1px solid rgba(148, 163, 184, 0.14); }
    .ro-head h3 { margin: 0; font-size: 1.05rem; font-weight: 700; }
    .ro-head p { margin: 0.25rem 0 0; font-size: 0.82rem; color: #94a3b8; }
    .ro-close { background: transparent; border: none; color: #94a3b8; font-size: 1.4rem; cursor: pointer; line-height: 1; }
    .ro-body { padding: 1.25rem 1.4rem; display: flex; flex-direction: column; gap: 0.65rem; }
    .ro-label { font-size: 0.76rem; font-weight: 600; color: #cbd5e1; text-transform: uppercase; letter-spacing: 0.04em; margin-top: 0.25rem; }
    .ro-input { width: 100%; background: rgba(15, 23, 42, 0.9); border: 1px solid rgba(148, 163, 184, 0.28); color: #f8fafc; border-radius: 10px; padding: 0.65rem 0.75rem; font-size: 0.9rem; box-sizing: border-box; }
    .ro-area { min-height: 76px; resize: vertical; font-family: inherit; }
    .ro-hint { margin: 0.2rem 0 0; font-size: 0.76rem; color: #64748b; }
    .ro-alert { background: rgba(239, 68, 68, 0.14); border: 1px solid rgba(239, 68, 68, 0.35); color: #fecaca; padding: 0.6rem 0.8rem; border-radius: 10px; font-size: 0.84rem; }
    .ro-loading { font-size: 0.86rem; color: #94a3b8; padding: 0.8rem 0; }
    .ro-foot { display: flex; justify-content: flex-end; gap: 0.6rem; padding: 1rem 1.4rem; border-top: 1px solid rgba(148, 163, 184, 0.14); }
    .ro-btn { border-radius: 10px; padding: 0.55rem 1rem; font-size: 0.85rem; font-weight: 600; cursor: pointer; border: 1px solid transparent; }
    .ro-btn.secondary { background: transparent; border-color: rgba(148, 163, 184, 0.28); color: #cbd5e1; }
    .ro-btn.primary { background: #6366f1; color: #fff; }
    .ro-btn:disabled { opacity: 0.5; cursor: not-allowed; }
  `]
})
export class ReassignOwnerModalComponent implements OnChanges {
  @Input() open = false;
  @Input() dealId: number | string = 0;
  @Input() dealLabel = '';
  @Output() closed = new EventEmitter<void>();
  @Output() reassigned = new EventEmitter<ReassignDealResponse>();

  owners: AssignableOwner[] = [];
  currentOwnerId = 0;
  selectedOwnerId = 0;
  reason = '';
  loading = false;
  saving = false;
  errorMsg = '';

  constructor(private accessControl: AccessControlService, private cdr: ChangeDetectorRef) {}

  ngOnChanges(changes: SimpleChanges): void {
    if ((changes['open'] || changes['dealId']) && this.open && this.dealId) {
      this.loadOwners();
    }
  }

  private loadOwners(): void {
    this.loading = true;
    this.errorMsg = '';
    this.reason = '';
    this.accessControl.getAssignableOwners(this.dealId).subscribe({
      next: (res) => {
        this.owners = Array.isArray(res?.owners) ? res.owners : [];
        this.currentOwnerId = res?.current_owner_user_id || 0;
        this.selectedOwnerId = this.currentOwnerId;
        this.loading = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        this.errorMsg = err?.error?.error || 'Failed to load eligible owners.';
        this.loading = false;
        this.cdr.detectChanges();
      }
    });
  }

  formatRole(role: string): string {
    return (role || '').replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());
  }

  submit(): void {
    if (!this.selectedOwnerId || this.selectedOwnerId === this.currentOwnerId) return;
    this.saving = true;
    this.errorMsg = '';
    this.accessControl.reassignDealOwner(this.dealId, this.selectedOwnerId, this.reason).subscribe({
      next: (res) => {
        this.saving = false;
        this.reassigned.emit(res);
        this.close();
      },
      error: (err) => {
        this.errorMsg = err?.error?.error || 'Failed to reassign deal owner.';
        this.saving = false;
        this.cdr.detectChanges();
      }
    });
  }

  close(): void {
    this.closed.emit();
  }
}
