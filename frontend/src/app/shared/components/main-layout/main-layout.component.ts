import { Component, OnInit, OnDestroy, HostListener } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterModule, Router, ActivatedRoute } from '@angular/router';
import { buildDealRoute } from '../../../core/utils/route.util';
import { formatDealCode } from '../../../core/utils/deal-format.util';
import { AuthService } from '../../../core/services/auth.service';
import { SearchService, SearchResults } from '../../../core/services/search.service';
import { ShortcutService } from '../../../core/services/shortcut.service';
import { Subject, of } from 'rxjs';
import { debounceTime, distinctUntilChanged, switchMap, catchError, takeUntil } from 'rxjs/operators';
import { FormsModule } from '@angular/forms';
import { TradeAcademyHubComponent } from '../trade-academy-hub/trade-academy-hub.component';
import { ThemeService } from '../../../core/services/theme.service';
import { ChangePasswordModalComponent } from '../change-password-modal/change-password-modal.component';
import { NotificationBellComponent } from '../notification-bell/notification-bell.component';
import { GlobalRemindersService } from '../../../core/services/global-reminders.service';
import { GovernanceService, OOOCandidate } from '../../../core/services/governance.service';
import { BillingService } from '../../../core/services/billing.service';
import { ToastService } from '../../../core/services/toast.service';

@Component({
  selector: 'app-main-layout',
  standalone: true,
  imports: [
    CommonModule,
    RouterModule,
    FormsModule,
    TradeAcademyHubComponent,
    ChangePasswordModalComponent,
    NotificationBellComponent,
  ],
  templateUrl: './main-layout.component.html',
  styleUrls: ['./main-layout.component.css']
})
export class MainLayoutComponent implements OnInit, OnDestroy {
  private destroy$ = new Subject<void>();
  userRole = '';
  rawRole = '';
  sidebarOpen = true;
  userName = '';
  userEmail = '';
  companyName = '';
  userInitial = '';
  showEducationHub = false;
  showProfileDropdown = false;
  showRemindersDropdown = false;
  showPasswordModal = false;

  // Governance Approval Inbox badge & OOO Backup Delegate card
  pendingApprovalsCount = 0;
  showOOOModal = false;
  oooLoading = false;
  oooSaving = false;
  oooError = '';
  oooDelegateUserId: number | null = null;
  oooUntilLocal = '';
  oooCandidates: OOOCandidate[] = [];
  oooFeatureLocked = false;

  // Search State
  searchQuery = '';
  searchResults: SearchResults | null = null;
  isSearching = false;
  showSearchResults = false;
  private searchSubject = new Subject<string>();

  constructor(
    private authService: AuthService, 
    private router: Router,
    private route: ActivatedRoute,
    private searchService: SearchService,
    private shortcutService: ShortcutService,
    public themeService: ThemeService,
    public reminders: GlobalRemindersService,
    private govService: GovernanceService,
    private billingService: BillingService,
    private toast: ToastService
  ) {}

  ngOnInit() {
    // Check screen size for initial state
    if (typeof window !== 'undefined' && window.innerWidth < 1024) {
      this.sidebarOpen = false;
    }

    // Subscribe to query params for Academy Hub state
    this.route.queryParams.subscribe(params => {
      this.showEducationHub = params['academy'] === 'open';
    });

    const user = this.authService.getCurrentUser();
    if (user) {
      this.userName = user.name || 'User';
      this.userEmail = user.email || '';
      this.companyName = user.company_name || '';
      this.rawRole = (user.role || '').toLowerCase();
      this.userRole = (user.role || '').replace('_', ' ').replace(/\b\w/g, (l: string) => l.toUpperCase());
      this.userInitial = this.userName.charAt(0).toUpperCase();
      this.reminders.refresh();
      this.govService.pendingCount$.pipe(takeUntil(this.destroy$)).subscribe(c => {
        this.pendingApprovalsCount = c;
      });
      this.refreshPendingApprovalsCount();
    }

    // Initialize Search Listener
    this.searchSubject.pipe(
      debounceTime(300),
      distinctUntilChanged(),
      switchMap(query => {
        if (!query || query.length < 2) {
          return of({ leads: [], deals: [], documents: [] });
        }
        this.isSearching = true;
        return this.searchService.search(query).pipe(
          catchError(() => of({ leads: [], deals: [], documents: [] }))
        );
      })
    ).subscribe(results => {
      this.searchResults = results;
      this.isSearching = false;
      this.showSearchResults = !!(results.leads.length || results.deals.length || results.documents.length);
    });

    // Listen for Shortcuts
    this.shortcutService.shortcuts$.subscribe(action => {
      if (action === 'FOCUS_SEARCH') {
        if (!this.router.url.includes('/workspace/')) {
          const searchInput = document.getElementById('globalSearchInput');
          if (searchInput) searchInput.focus();
        }
      }
      if (action === 'CLOSE') {
        this.closeSearch();
      }
    });
  }

  onSearchChange(query: string) {
    this.searchSubject.next(query);
  }

  closeSearch() {
    this.showSearchResults = false;
    this.searchQuery = '';
  }

  getModifierKey(): string {
    if (typeof window === 'undefined') return 'Ctrl';
    return navigator.platform.toUpperCase().indexOf('MAC') >= 0 ? '⌘' : 'Ctrl';
  }

  navigateTo(path: any[]) {
    this.router.navigate(path);
    this.closeSearch();
  }


  toggleSidebar() {
    this.sidebarOpen = !this.sidebarOpen;
  }

  logout() {
    this.reminders.clear();
    this.authService.logout();
    this.router.navigate(['/auth']);
  }

  openAcademy() {
    this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { academy: 'open' },
      queryParamsHandling: 'merge'
    });
  }

  closeAcademy() {
    this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { academy: null },
      queryParamsHandling: 'merge'
    });
  }

  toggleProfileDropdown(event?: Event) {
    if (event) {
      event.stopPropagation();
    }
    this.showRemindersDropdown = false;
    this.showProfileDropdown = !this.showProfileDropdown;
  }

  toggleRemindersDropdown(event?: Event) {
    if (event) {
      event.stopPropagation();
    }
    this.showProfileDropdown = false;
    this.showRemindersDropdown = !this.showRemindersDropdown;
    if (this.showRemindersDropdown) {
      this.reminders.refresh();
    }
  }

  get canManageTeam(): boolean {
    return this.rawRole === 'firm_owner' || this.rawRole === 'manager';
  }

  get canEditFirmProfile(): boolean {
    return this.rawRole === 'firm_owner' || this.rawRole === 'individual';
  }

  get canViewArchive(): boolean {
    return this.rawRole === 'firm_owner' || this.rawRole === 'individual' || this.rawRole === 'manager';
  }

  openReminderDeal(leadRef: number | string, dealRef: number | string) {
    this.showRemindersDropdown = false;
    this.router.navigate(buildDealRoute(leadRef, dealRef, this.router.url), {
      queryParams: { tab: 'activity' }
    });
  }

  dealCode(item: any, fallbackId?: number): string {
    return formatDealCode(item, fallbackId);
  }

  closeProfileDropdown() {
    this.showProfileDropdown = false;
  }

  openChangePasswordModal() {
    this.closeProfileDropdown();
    this.showPasswordModal = true;
  }

  closeChangePasswordModal() {
    this.showPasswordModal = false;
  }

  ngOnDestroy() {
    this.destroy$.next();
    this.destroy$.complete();
  }

  refreshPendingApprovalsCount() {
    this.govService.refreshPendingCount();
  }

  private toLocalDateTimeInput(iso: string): string {
    const d = new Date(iso);
    if (isNaN(d.getTime())) return '';
    const pad = (n: number) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
  }

  openOOOModal() {
    this.closeProfileDropdown();
    this.showOOOModal = true;
    this.oooLoading = true;
    this.oooError = '';
    this.oooFeatureLocked = false;
    this.billingService.getEntitlements().subscribe({
      next: (ent) => {
        this.oooFeatureLocked = !ent?.features?.includes('ooo_delegation');
      },
      error: () => {
        this.oooFeatureLocked = false;
      }
    });
    this.govService.getMyOOO().subscribe({
      next: (res) => {
        this.oooDelegateUserId = res.delegate_user_id || null;
        this.oooUntilLocal = res.ooo_until ? this.toLocalDateTimeInput(res.ooo_until) : '';
        this.oooLoading = false;
      },
      error: () => { this.oooLoading = false; }
    });
    this.govService.getOOOCandidates().subscribe({
      next: (users) => {
        this.oooCandidates = Array.isArray(users) ? users : [];
      },
      error: () => { this.oooCandidates = []; }
    });
  }

  closeOOOModal() {
    this.showOOOModal = false;
  }

  saveOOOSettings() {
    if (this.oooSaving) return;
    this.oooError = '';
    let isoUntil: string | null = null;
    if (this.oooDelegateUserId) {
      if (!this.oooUntilLocal) {
        this.oooError = 'Select a future "Away Until" date/time when assigning a backup delegate.';
        return;
      }
      const parsed = new Date(this.oooUntilLocal);
      if (isNaN(parsed.getTime()) || parsed.getTime() <= Date.now()) {
        this.oooError = '"Away Until" must be in the future.';
        return;
      }
      isoUntil = parsed.toISOString();
    }
    this.oooSaving = true;
    this.govService.updateMyOOO({
      delegate_user_id: this.oooDelegateUserId || null,
      ooo_until: isoUntil,
    }).subscribe({
      next: () => {
        this.oooSaving = false;
        this.showOOOModal = false;
        this.toast.success(this.oooDelegateUserId ? 'OOO backup delegate saved.' : 'OOO delegation cleared.');
      },
      error: (err) => {
        this.oooSaving = false;
        this.oooError = err?.error?.error || 'Could not save OOO delegate settings.';
      }
    });
  }

  clearOOOSettings() {
    this.oooDelegateUserId = null;
    this.oooUntilLocal = '';
    this.saveOOOSettings();
  }

  @HostListener('document:click')
  onDocumentClick() {
    this.closeProfileDropdown();
    this.showRemindersDropdown = false;
  }
}
