import { Component, EventEmitter, HostListener, Input, OnChanges, OnDestroy, OnInit, Output, SimpleChanges, ViewChild } from '@angular/core';
import { CommonModule } from '@angular/common';
import { Subscription } from 'rxjs';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { DealLedgerService } from '../../../../core/services/deal-ledger.service';
import { GlobalRemindersService } from '../../../../core/services/global-reminders.service';
import { ToastService } from '../../../../core/services/toast.service';
import { DealLedgerStore } from '../../state/deal-ledger.store';
import { LedgerComposerComponent } from '../ledger-composer/ledger-composer.component';
import { LedgerTimelineComponent } from '../ledger-timeline/ledger-timeline.component';
import { TeamNotesPanelComponent } from '../team-notes-panel/team-notes-panel.component';

@Component({
  selector: 'app-activity-notes-workspace',
  standalone: true,
  imports: [
    CommonModule,
    LedgerComposerComponent,
    LedgerTimelineComponent,
    TeamNotesPanelComponent,
  ],
  providers: [DealLedgerStore],
  template: `
    <div class="simple-workspace" *ngIf="product">
      <div class="workspace-topbar">
        <div class="topbar-left">
          <h2 class="ws-title">Calls &amp; Updates</h2>
          <span
            class="verified-pill"
            *ngIf="store.chainStatus() as cs"
            [class.warn]="!cs.valid"
            [title]="cs.valid ? 'Tamper-protected log • ' + cs.total_events + ' entries verified' : 'Record check warning'"
          >
            {{ cs.valid ? '✓ Verified History' : '⚠ Check History' }}
          </span>
          <span class="stale-pill" *ngIf="store.isActivityStale()">
            Last update {{ store.daysSinceLastRecorded() }}d ago
          </span>
        </div>

        <div class="export-menu-wrap" (click)="$event.stopPropagation()">
          <button
            type="button"
            class="download-pdf-btn"
            [disabled]="exportingMode !== null"
            (click)="exportMenuOpen = !exportMenuOpen"
          >
            {{ exportingMode ? 'Creating PDF...' : 'Download PDF ▾' }}
          </button>

          <div class="export-dropdown" *ngIf="exportMenuOpen">
            <button type="button" class="menu-opt" (click)="exportPack('external')">
              <span class="opt-title">Shareable Buyer / Bank Copy</span>
              <span class="opt-sub">Hides your private team notes &amp; margins</span>
            </button>
            <button type="button" class="menu-opt" (click)="exportPack('internal')">
              <span class="opt-title">Full Team &amp; Audit Report</span>
              <span class="opt-sub">Includes private notes, reminders &amp; proofs</span>
            </button>
          </div>
        </div>
      </div>

      <div class="two-zone-grid">
        <div class="zone-ledger">
          <app-ledger-composer
            #composerRef
            [productId]="product.id"
            [pipelineStage]="product.pipeline_stage || 1"
            (eventCreated)="refreshAll(true)"
          ></app-ledger-composer>

          <app-ledger-timeline
            [productId]="product.id"
            (loadMore)="loadOlder()"
            (ledgerMutated)="refreshAll(true)"
          ></app-ledger-timeline>
        </div>

        <div class="zone-sidebar">
          <app-team-notes-panel
            [productId]="product.id"
            (updated)="refreshAll(true)"
          ></app-team-notes-panel>
        </div>
      </div>
    </div>
  `,
  styles: [`
    .simple-workspace {
      display: flex;
      flex-direction: column;
      gap: 16px;
      margin-top: 8px;
      margin-bottom: 36px;
    }
    .workspace-topbar {
      display: flex;
      justify-content: space-between;
      align-items: center;
      flex-wrap: wrap;
      gap: 12px;
      padding-bottom: 12px;
      border-bottom: 1px solid rgba(255, 255, 255, 0.08);
    }
    .topbar-left {
      display: flex;
      align-items: center;
      flex-wrap: wrap;
      gap: 10px;
    }
    .ws-title {
      margin: 0;
      font-size: 17px;
      font-weight: 600;
      color: var(--text-primary, #f8fafc);
    }
    .verified-pill {
      font-size: 11px;
      font-weight: 600;
      padding: 3px 10px;
      border-radius: 999px;
      background: rgba(0, 200, 150, 0.1);
      border: 1px solid rgba(0, 200, 150, 0.28);
      color: #34d399;
      cursor: help;
    }
    .verified-pill.warn {
      background: rgba(239, 68, 68, 0.14);
      border-color: rgba(239, 68, 68, 0.35);
      color: #fca5a5;
    }
    .stale-pill {
      font-size: 11px;
      font-weight: 600;
      padding: 3px 10px;
      border-radius: 999px;
      background: rgba(246, 166, 35, 0.12);
      border: 1px solid rgba(246, 166, 35, 0.3);
      color: #fbbf24;
    }
    .export-menu-wrap {
      position: relative;
    }
    .download-pdf-btn {
      background: rgba(255, 255, 255, 0.06);
      border: 1px solid rgba(255, 255, 255, 0.14);
      color: #f8fafc;
      border-radius: 8px;
      padding: 7px 14px;
      font-size: 12.5px;
      font-weight: 600;
      cursor: pointer;
    }
    .download-pdf-btn:hover:not(:disabled) {
      border-color: rgba(0, 200, 150, 0.45);
      color: #34d399;
    }
    .export-dropdown {
      position: absolute;
      right: 0;
      top: calc(100% + 6px);
      width: 260px;
      background: #131926;
      border: 1px solid rgba(255, 255, 255, 0.14);
      border-radius: 10px;
      padding: 6px;
      box-shadow: 0 12px 30px rgba(0, 0, 0, 0.45);
      z-index: 40;
      display: flex;
      flex-direction: column;
      gap: 4px;
    }
    .menu-opt {
      text-align: left;
      background: transparent;
      border: none;
      border-radius: 8px;
      padding: 9px 10px;
      cursor: pointer;
      display: flex;
      flex-direction: column;
      gap: 2px;
    }
    .menu-opt:hover {
      background: rgba(255, 255, 255, 0.06);
    }
    .opt-title {
      font-size: 12.5px;
      font-weight: 600;
      color: #f8fafc;
    }
    .opt-sub {
      font-size: 11px;
      color: rgba(255, 255, 255, 0.5);
    }
    .two-zone-grid {
      display: grid;
      grid-template-columns: minmax(0, 1.6fr) minmax(300px, 1fr);
      gap: 18px;
      align-items: start;
    }
    .zone-ledger {
      display: flex;
      flex-direction: column;
      gap: 14px;
      min-width: 0;
    }
    .zone-sidebar {
      position: sticky;
      top: 16px;
      min-width: 0;
    }
    @media (max-width: 1020px) {
      .two-zone-grid {
        grid-template-columns: 1fr;
      }
      .zone-sidebar {
        position: static;
      }
    }
    :host-context(html.theme-light) .workspace-topbar {
      border-bottom-color: rgba(0, 0, 0, 0.1);
    }
    :host-context(html.theme-light) .verified-pill {
      background: rgba(5, 150, 105, 0.1);
      border-color: rgba(5, 150, 105, 0.3);
      color: #059669;
    }
    :host-context(html.theme-light) .download-pdf-btn {
      background: #ffffff;
      border-color: #cbd5e1;
      color: #1e293b;
    }
    :host-context(html.theme-light) .export-dropdown {
      background: #ffffff;
      border-color: #cbd5e1;
      box-shadow: 0 12px 28px rgba(15, 23, 42, 0.15);
    }
    :host-context(html.theme-light) .menu-opt:hover {
      background: #f1f5f9;
    }
    :host-context(html.theme-light) .opt-title {
      color: #0f172a;
    }
    :host-context(html.theme-light) .opt-sub {
      color: #64748b;
    }
  `],
})
export class ActivityNotesWorkspaceComponent implements OnInit, OnChanges, OnDestroy {
  @Input() product: LeadProduct | null = null;
  @Input() dealNotes = '';
  @Input() dealNotesSavingStatus: 'idle' | 'saving' | 'saved' | 'error' = 'idle';

  @Output() activityAdded = new EventEmitter<void>();
  @Output() notesChange = new EventEmitter<string>();

  @ViewChild('composerRef') composerRef?: LedgerComposerComponent;
  exportingMode: 'external' | 'internal' | null = null;
  exportMenuOpen = false;
  private loadedProductId: number | null = null;
  private remSub?: Subscription;

  constructor(
    public store: DealLedgerStore,
    private ledgerSvc: DealLedgerService,
    private reminders: GlobalRemindersService,
    private toast: ToastService
  ) { }

  ngOnInit(): void {
    this.remSub = this.reminders.changes$.subscribe(() => {
      if (this.product?.id) {
        this.refreshAll(false);
      }
    });
  }

  ngOnDestroy(): void {
    this.remSub?.unsubscribe();
  }

  @HostListener('document:click')
  closeDropdown(): void {
    this.exportMenuOpen = false;
  }

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['product'] && this.product?.id && this.product.id !== this.loadedProductId) {
      this.loadedProductId = this.product.id;
      this.refreshAll(false);
    }
  }

  refreshAll(emitChange: boolean): void {
    if (!this.product?.id) return;
    this.store.loading.set(true);
    this.ledgerSvc.getLedger(this.product.id, 0, 30).subscribe({
      next: (page) => {
        this.store.setInitialPage(page);
        this.store.loading.set(false);
        if (emitChange) {
          this.reminders.refresh();
          this.activityAdded.emit();
        }
      },
      error: () => {
        this.store.loading.set(false);
      },
    });
  }

  loadOlder(): void {
    const cursor = this.store.nextCursor();
    if (!this.product?.id || !cursor || this.store.loading()) return;
    this.store.loading.set(true);
    this.ledgerSvc.getLedger(this.product.id, cursor, 30).subscribe({
      next: (page) => {
        this.store.appendCursorPage(page);
        this.store.loading.set(false);
      },
      error: () => this.store.loading.set(false),
    });
  }

  quickLog(summary: string, prefix = ''): void {
    this.composerRef?.quickStart(prefix || 'WhatsApp', summary);
  }

  exportPack(mode: 'external' | 'internal'): void {
    this.exportMenuOpen = false;
    if (!this.product?.id || this.exportingMode) return;
    this.exportingMode = mode;
    this.ledgerSvc.exportAuditPack(this.product.id, mode).subscribe({
      next: (blob) => {
        const cleanName = (this.product?.product_name || 'Deal').replace(/\s+/g, '_');
        const dateStr = new Date().toISOString().split('T')[0];
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `Revoxim_${mode === 'external' ? 'BuyerSummary' : 'FullAuditReport'}_${cleanName}_${dateStr}.pdf`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(a.href);
        this.exportingMode = null;
        this.toast.success('PDF downloaded');
      },
      error: () => {
        this.exportingMode = null;
        this.toast.error('Could not generate PDF');
      },
    });
  }
}
