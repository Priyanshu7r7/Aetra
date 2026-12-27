import { Injectable, OnDestroy, computed, signal } from '@angular/core';
import { Subject, Subscription, of, timer } from 'rxjs';
import { catchError, switchMap } from 'rxjs/operators';
import { CommitmentAlertItem } from '../models/deal-ledger.interface';
import { AuthService } from './auth.service';
import { DealLedgerService } from './deal-ledger.service';
import { ToastService } from './toast.service';
import { computeCommitmentUrgency } from '../utils/commitment-urgency.util';

@Injectable({
  providedIn: 'root',
})
export class GlobalRemindersService implements OnDestroy {
  readonly alerts = signal<CommitmentAlertItem[]>([]);
  readonly nowMs = signal<number>(Date.now());
  readonly busyId = signal<number | null>(null);

  private readonly changesSubject = new Subject<void>();
  readonly changes$ = this.changesSubject.asObservable();

  private pollSub?: Subscription;
  private tickSub?: Subscription;
  private readonly announcedKeys = new Set<string>();

  /** Live-reclassified alerts updated every 15s using local clock without extra HTTP polls. */
  readonly liveAlerts = computed(() => {
    const now = this.nowMs();
    return this.alerts().map((a) => ({
      ...a,
      urgency: computeCommitmentUrgency(a.due_at, a.status, now),
    }));
  });

  readonly overdueAlerts = computed(() =>
    this.liveAlerts().filter((a) => a.urgency.tier === 'OVERDUE')
  );

  readonly criticalAlerts = computed(() =>
    this.liveAlerts().filter((a) => a.urgency.tier === 'CRITICAL')
  );

  readonly dueSoonAlerts = computed(() =>
    this.liveAlerts().filter((a) => a.urgency.tier === 'DUE_SOON')
  );

  /** Alarming reminders = OVERDUE or <= 60m CRITICAL. */
  readonly alarmingAlerts = computed(() =>
    this.liveAlerts().filter((a) => a.urgency.tier === 'OVERDUE' || a.urgency.tier === 'CRITICAL')
  );

  /** Actionable reminders surfaced in global header = alarming + due within 24h. */
  readonly attentionAlerts = computed(() =>
    this.liveAlerts().filter((a) => a.urgency.tier !== 'CALM' && a.urgency.tier !== 'DONE')
  );

  readonly alarmingCount = computed(() => this.alarmingAlerts().length);
  readonly attentionCount = computed(() => this.attentionAlerts().length);

  constructor(
    private ledgerSvc: DealLedgerService,
    private authService: AuthService,
    private toast: ToastService
  ) {
    this.start();
  }

  ngOnDestroy(): void {
    this.pollSub?.unsubscribe();
    this.tickSub?.unsubscribe();
  }

  private start(): void {
    this.pollSub = timer(0, 60000)
      .pipe(
        switchMap(() => {
          if (!this.authService.getToken() || this.authService.getUserRole() === 'buyer') {
            return of([] as CommitmentAlertItem[]);
          }
          return this.ledgerSvc.getGlobalCommitmentAlerts().pipe(catchError(() => of(null)));
        })
      )
      .subscribe((res) => {
        if (res === null) return;
        this.alerts.set(res || []);
        this.nowMs.set(Date.now());
        this.announceEscalations();
      });

    this.tickSub = timer(15000, 15000).subscribe(() => {
      this.nowMs.set(Date.now());
      this.announceEscalations();
    });
  }

  refresh(): void {
    if (!this.authService.getToken() || this.authService.getUserRole() === 'buyer') {
      this.alerts.set([]);
      return;
    }
    this.ledgerSvc.getGlobalCommitmentAlerts().subscribe({
      next: (res) => {
        this.alerts.set(res || []);
        this.nowMs.set(Date.now());
        this.announceEscalations();
      },
      error: () => {},
    });
  }

  clear(): void {
    this.alerts.set([]);
    this.announcedKeys.clear();
  }

  markDone(commitmentId: number): void {
    if (this.busyId() === commitmentId) return;
    this.busyId.set(commitmentId);
    this.ledgerSvc.updateCommitmentStatus(commitmentId, 'DONE').subscribe({
      next: () => {
        this.busyId.set(null);
        this.alerts.set(this.alerts().filter((a) => a.id !== commitmentId));
        this.toast.success('Reminder marked done');
        this.changesSubject.next();
        this.refresh();
      },
      error: () => {
        this.busyId.set(null);
        this.toast.error('Failed to complete reminder');
      },
    });
  }

  snooze(commitmentId: number, minutes: number = 60): void {
    if (this.busyId() === commitmentId) return;
    this.busyId.set(commitmentId);
    this.ledgerSvc.snoozeCommitment(commitmentId, { snooze_minutes: minutes }).subscribe({
      next: () => {
        this.busyId.set(null);
        this.toast.success(`Snoozed reminder by ${minutes >= 60 ? `${minutes / 60}h` : `${minutes}m`}`);
        this.changesSubject.next();
        this.refresh();
      },
      error: () => {
        this.busyId.set(null);
        this.toast.error('Failed to snooze reminder');
      },
    });
  }

  private announceEscalations(): void {
    if (!this.authService.getToken()) return;
    const alarming = this.alarmingAlerts();
    for (const item of alarming) {
      const key = `${item.id}:${item.urgency.tier}`;
      if (this.announcedKeys.has(key)) continue;
      this.announcedKeys.add(key);

      if (item.urgency.tier === 'OVERDUE') {
        this.toast.error(`OVERDUE: "${item.title}" on ${item.product_name}`);
      } else if (item.urgency.tier === 'CRITICAL') {
        this.toast.warning(`Due Soon (${item.urgency.detailText}): "${item.title}" on ${item.product_name}`);
      }

      if (typeof window !== 'undefined' && 'Notification' in window && Notification.permission === 'granted') {
        try {
          new Notification(`Revoxim Reminder • ${item.product_name}`, {
            body: `${item.urgency.detailText}: ${item.title}`,
          });
        } catch {
          // Ignore browser notification restrictions cleanly
        }
      }
    }
  }
}
