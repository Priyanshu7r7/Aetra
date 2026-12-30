import { Component, OnInit, OnDestroy, ChangeDetectorRef, NgZone, HostListener, ViewChild, ElementRef } from '@angular/core';
import { Subject, Subscription, forkJoin, of } from 'rxjs';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterModule } from '@angular/router';
import { ApiService } from '../../core/services/api.service';
import { Lead } from '../../core/models/lead.interface';
import { LeadProduct } from '../../core/models/lead-product.interface';
import { LeadNoteEntry } from '../../core/models/lead-note.interface';
import { catchError, debounceTime, finalize, switchMap, timeout } from 'rxjs/operators';
import { ConfirmService } from '../../shared/components/confirm-modal/confirm.service';
import { ToastService } from '../../core/services/toast.service';
import { AuthService } from '../../core/services/auth.service';
import { ShortcutService } from '../../core/services/shortcut.service';
import { ThemeService } from '../../core/services/theme.service';
import { DIAL_CODES, TRADE_COUNTRIES } from '../../core/constants/trade-countries';
import { EntityEditorModalComponent } from '../../shared/components/entity-editor-modal/entity-editor-modal.component';
import { buildDealRoute, buildLeadRoute } from '../../core/utils/route.util';
import { ContactDossierPanelComponent } from './components/contact-dossier-panel/contact-dossier-panel.component';
import { FilterComboboxComponent } from './components/filter-combobox/filter-combobox.component';
import { AddDealDraft, AddDealWizardComponent, blankDraft } from '../lead-detail/components/add-deal-wizard/add-deal-wizard.component';
import {
  CountryMeta,
  FilterFacetOption,
  SortKey,
  TriageCounts,
  TriageTab,
  buildCountryLookup,
  computeOwnerFacets,
  computePeriodFacets,
  computeRoleAndCountryFacets,
  computeTriageCounts,
  filterAndSortLeads,
  formatBlockersLine,
  formatLeadActivityShort,
  getEntityInitials,
  getLeadBlockers,
  getLeadScreeningMeta,
  getLeadTrustMeta,
  resolveCountryDisplay,
  summarizeLeadDeals
} from './utils/contacts-triage.util';

export { DIAL_CODES, TRADE_COUNTRIES };

@Component({
  selector: 'app-contacts',
  standalone: true,
  imports: [
    CommonModule,
    FormsModule,
    RouterModule,
    ContactDossierPanelComponent,
    FilterComboboxComponent,
    AddDealWizardComponent,
    EntityEditorModalComponent
  ],
  templateUrl: './contacts.component.html',
  styleUrl: './contacts.component.css'
})
export class ContactsComponent implements OnInit, OnDestroy {
  @ViewChild('searchInput') searchInput?: ElementRef<HTMLInputElement>;

  leads: Lead[] = [];
  readonly countryLookup: ReadonlyMap<string, CountryMeta> = buildCountryLookup(TRADE_COUNTRIES);

  // Command Center filters & split workspace state
  activeTriageTab: TriageTab = 'all';
  triageCounts: TriageCounts = { all: 0, verified: 0, actionNeeded: 0, activeShipments: 0 };
  searchTerm = '';
  roleFilter = '';
  countryFilter = '';
  ownerFilter = '';
  yearFilter = '';
  monthFilter = '';
  stageFilter = 0;
  riskFilter = '';
  dealFilter = '';
  availableCountryOptions: CountryMeta[] = [];
  roleFacetOptions: FilterFacetOption[] = [];
  countryFacetOptions: FilterFacetOption[] = [];
  ownerFacetOptions: FilterFacetOption[] = [];
  yearFacetOptions: FilterFacetOption[] = [];
  monthFacetOptions: FilterFacetOption[] = [];

  selectedLead: Lead | null = null;
  isDossierOpen = false;
  isDossierExpanded = false;
  isRescreeningDossier = false;
  isSavingRule = false;
  loadingDossierId: number | null = null;
  private dossierCache = new Map<number, { compliance: any; notes: LeadNoteEntry[] }>();
  private dossierSelect$ = new Subject<{ leadId: number; force?: boolean }>();
  private dossierSub?: Subscription;

  // Embedded Add Deal Wizard state (0-hop deal creation)
  firmProfile: any = null;
  showWizard = false;
  wizardLeadId: number | null = null;
  wizardLeadPublicId?: string;
  wizardDraft: AddDealDraft = blankDraft();
  wizardPinnedNotes: LeadNoteEntry[] = [];

  showModal = false;
  editingLead: Lead | null = null;
  modalFocusField?: 'tax_id' | 'buyer_address';
  isSaving = false;

  // Multi-select state
  selectedIds = new Set<number>();

  // Sorting state (Default: Latest created lead or newest deal first)
  sortKey: SortKey = 'recent';
  sortDir: 'asc' | 'desc' = 'desc';

  // Result cache to prevent CD loops
  internalFilteredLeads: Lead[] = [];
  isLoadingLeads = true;
  readonly skeletonRows = [1, 2, 3, 4, 5, 6];

  private shortcutSub?: Subscription;
  private leadsSub?: Subscription;
  private querySub?: Subscription;

  constructor(
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private confirmService: ConfirmService,
    private toast: ToastService,
    private shortcutService: ShortcutService,
    public authService: AuthService,
    private router: Router,
    private route: ActivatedRoute,
    public themeService: ThemeService
  ) { }

  ngOnInit() {
    this.isDossierOpen = typeof window === 'undefined' ? true : window.innerWidth >= 1280;

    this.dossierSub = this.dossierSelect$
      .pipe(
        debounceTime(120),
        switchMap(({ leadId, force }) => {
          if (!force && this.dossierCache.has(leadId)) {
            this.loadingDossierId = null;
            this.cdr.detectChanges();
            return of(null);
          }
          this.loadingDossierId = leadId;
          this.cdr.detectChanges();
          return forkJoin({
            compliance: this.api.getLeadComplianceStatus(leadId).pipe(catchError(() => of(null))),
            notes: this.api.getBuyerNotes(leadId).pipe(catchError(() => of([] as LeadNoteEntry[])))
          }).pipe(
            catchError(() => of({ compliance: null, notes: [] as LeadNoteEntry[] })),
            switchMap((res) => of({ leadId, res }))
          );
        })
      )
      .subscribe((payload) => {
        if (!payload) return;
        this.zone.run(() => {
          this.dossierCache.set(payload.leadId, {
            compliance: payload.res.compliance,
            notes: Array.isArray(payload.res.notes) ? payload.res.notes : []
          });
          if (this.loadingDossierId === payload.leadId) {
            this.loadingDossierId = null;
          }
          this.cdr.detectChanges();
        });
      });

    const cachedLeads = this.api.getCachedContactsLeads();
    if (cachedLeads) {
      this.isLoadingLeads = false;
      this.hydrateLeadsList(cachedLeads);
    } else {
      this.isLoadingLeads = true;
    }

    this.querySub = this.route.queryParamMap.subscribe((params) => {
      const stageRaw = Number(params.get('stage') || '0');
      this.stageFilter = stageRaw >= 1 && stageRaw <= 7 ? stageRaw : 0;
      this.riskFilter = (params.get('risk') || '').trim().toLowerCase() === 'flagged' ? 'flagged' : '';
      this.countryFilter = (params.get('country') || '').trim().toUpperCase();
      const filterParam = (params.get('filter') || '').trim().toLowerCase();
      this.dealFilter = filterParam === 'cost_missing' ? 'cost_missing' : '';
      this.applyFilters();
      this.cdr.detectChanges();
    });

    this.fetchLeads();
    this.api.getFirmProfile().subscribe({
      next: (fp) => {
        this.firmProfile = fp;
      },
      error: () => { }
    });

    this.shortcutSub = this.shortcutService.shortcuts$.subscribe(action => {
      if (action === 'NEW_CONTACT') {
        this.openNewLeadModal();
      }
      if (action === 'CLOSE') {
        this.closeModal();
        this.showWizard = false;
      }
    });
  }

  ngOnDestroy() {
    this.shortcutSub?.unsubscribe();
    this.dossierSub?.unsubscribe();
    this.leadsSub?.unsubscribe();
    this.querySub?.unsubscribe();
  }

  @HostListener('window:keydown', ['$event'])
  onWorkspaceKeydown(ev: KeyboardEvent): void {
    if (this.showModal || this.showWizard) return;
    const active = (ev.target as HTMLElement | null) || (typeof document !== 'undefined' ? (document.activeElement as HTMLElement | null) : null);
    const tag = (active?.tagName || '').toUpperCase();
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || active?.isContentEditable) {
      if (ev.key === 'Escape' && active === this.searchInput?.nativeElement) {
        this.searchInput.nativeElement.blur();
      }
      return;
    }
    if (ev.key === 'Escape' && this.isDossierOpen) {
      this.closeDossier();
      return;
    }
    if (!ev.ctrlKey && !ev.metaKey && !ev.altKey) {
      if (ev.key === '/') {
        ev.preventDefault();
        this.searchInput?.nativeElement?.focus();
        return;
      }
      if (ev.key === '1') {
        ev.preventDefault();
        this.setTriageTab('all');
        return;
      }
      if (ev.key === '2') {
        ev.preventDefault();
        this.setTriageTab('verified');
        return;
      }
      if (ev.key === '3') {
        ev.preventDefault();
        this.setTriageTab('action');
        return;
      }
      if (ev.key === '4') {
        ev.preventDefault();
        this.setTriageTab('shipments');
        return;
      }
      if ((ev.key === 'e' || ev.key === 'E') && this.selectedLead && this.isDossierOpen) {
        ev.preventDefault();
        this.openEditModal(this.selectedLead);
        return;
      }
      if ((ev.key === 'n' || ev.key === 'N') && this.selectedLead && this.isDossierOpen && !getLeadTrustMeta(this.selectedLead).isFlagged) {
        ev.preventDefault();
        this.openQuickNewDeal(this.selectedLead);
        return;
      }
      if (ev.key === 'Enter' && this.selectedLead && this.isDossierOpen && tag !== 'BUTTON' && tag !== 'A') {
        ev.preventDefault();
        this.openProfile(this.selectedLead);
        return;
      }
    }
    if ((ev.key === 'ArrowDown' || ev.key === 'ArrowUp') && this.internalFilteredLeads.length > 0) {
      ev.preventDefault();
      const idx = this.selectedLead
        ? this.internalFilteredLeads.findIndex((l) => l.id === this.selectedLead!.id)
        : -1;
      const nextIdx =
        ev.key === 'ArrowDown'
          ? Math.min(this.internalFilteredLeads.length - 1, idx + 1)
          : Math.max(0, idx <= 0 ? 0 : idx - 1);
      const nextLead = this.internalFilteredLeads[nextIdx];
      if (nextLead) {
        this.selectLead(nextLead, true);
        if (typeof document !== 'undefined') {
          setTimeout(() => {
            document.querySelector(`[data-lead-id="${nextLead.id}"]`)?.scrollIntoView({ block: 'nearest' });
          }, 0);
        }
      }
    }
  }

  get filteredLeads(): Lead[] {
    return this.internalFilteredLeads;
  }

  applyFilters() {
    this.triageCounts = computeTriageCounts(this.leads);
    this.internalFilteredLeads = filterAndSortLeads(
      this.leads,
      {
        tab: this.activeTriageTab,
        query: this.searchTerm,
        role: this.roleFilter,
        country: this.countryFilter,
        owner: this.ownerFilter,
        year: this.yearFilter,
        month: this.monthFilter,
        stage: this.stageFilter || undefined,
        risk: this.riskFilter || undefined,
        dealFilter: this.dealFilter || undefined,
        sortKey: this.sortKey,
        sortDir: this.sortDir
      },
      this.countryLookup
    );

    if (this.selectedLead) {
      const stillVisible = this.internalFilteredLeads.find((l) => l.id === this.selectedLead!.id);
      if (stillVisible) {
        this.selectedLead = stillVisible;
      } else if (this.internalFilteredLeads.length > 0) {
        this.selectLead(this.internalFilteredLeads[0], this.isDossierOpen);
      } else {
        this.selectedLead = this.leads.find((l) => l.id === this.selectedLead!.id) || null;
      }
    } else if (this.isDossierOpen && this.internalFilteredLeads.length > 0) {
      this.selectLead(this.internalFilteredLeads[0]);
    }
  }

  setTriageTab(tab: TriageTab): void {
    this.activeTriageTab = tab;
    this.applyFilters();
    this.cdr.detectChanges();
  }

  toggleSort(key: SortKey) {
    if (this.sortKey === key) {
      this.sortDir = this.sortDir === 'asc' ? 'desc' : 'asc';
    } else {
      this.sortKey = key;
      this.sortDir = key === 'recent' ? 'desc' : 'asc';
    }
    this.applyFilters();
    this.cdr.detectChanges();
  }

  onSearchChange() {
    this.applyFilters();
    this.cdr.detectChanges();
  }

  onYearFilterChange(val: string): void {
    this.yearFilter = val;
    this.monthFacetOptions = computePeriodFacets(this.leads, this.yearFilter).months;
    this.onSearchChange();
  }

  onMonthFilterChange(val: string): void {
    this.monthFilter = val;
    this.onSearchChange();
  }

  get activeFilterCount(): number {
    let n = 0;
    if (this.activeTriageTab !== 'all') n++;
    if (this.searchTerm.trim()) n++;
    if (this.roleFilter) n++;
    if (this.countryFilter) n++;
    if (this.ownerFilter) n++;
    if (this.yearFilter) n++;
    if (this.monthFilter) n++;
    if (this.stageFilter > 0) n++;
    if (this.riskFilter) n++;
    if (this.dealFilter) n++;
    return n;
  }

  get activeStageLabel(): string {
    const names: Record<number, string> = {
      1: 'Buyer Qualif.',
      2: 'Payment',
      3: 'Pre-Shipment',
      4: 'Export Clear.',
      5: 'Shipment',
      6: 'Post-Shipment',
      7: 'Payment Coll.'
    };
    return names[this.stageFilter] || `Stage ${this.stageFilter}`;
  }

  clearDrilldownParam(key: 'stage' | 'risk' | 'country' | 'filter'): void {
    if (key === 'stage') this.stageFilter = 0;
    if (key === 'risk') this.riskFilter = '';
    if (key === 'country') this.countryFilter = '';
    if (key === 'filter') this.dealFilter = '';
    this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { [key]: null },
      queryParamsHandling: 'merge',
      replaceUrl: true
    });
    this.applyFilters();
    this.cdr.detectChanges();
  }

  get activeOwnerLabel(): string {
    if (!this.ownerFilter) return '';
    return this.ownerFacetOptions.find((o) => o.value === this.ownerFilter)?.label || `User #${this.ownerFilter}`;
  }

  get currentUserId(): number {
    return Number(this.authService.getCurrentUser()?.id || 0);
  }

  shouldShowOwnerBadge(lead: Lead): boolean {
    if (!lead?.owner_name) return false;
    return this.ownerFacetOptions.length > 1 || (lead.user_id > 0 && this.currentUserId > 0 && lead.user_id !== this.currentUserId);
  }

  get activeCountryLabel(): string {
    if (!this.countryFilter) return '';
    const match = this.countryFacetOptions.find((c) => c.value === this.countryFilter);
    return match ? `${match.prefix || ''} ${match.label}`.trim() : this.countryFilter;
  }

  get activeMonthLabel(): string {
    if (!this.monthFilter) return '';
    return this.monthFacetOptions.find((m) => m.value === this.monthFilter)?.label || this.monthFilter;
  }

  clearSearchTerm(): void {
    if (!this.searchTerm) return;
    this.searchTerm = '';
    this.applyFilters();
    this.cdr.detectChanges();
    this.searchInput?.nativeElement?.focus();
  }

  resetAllFilters(): void {
    this.activeTriageTab = 'all';
    this.searchTerm = '';
    this.roleFilter = '';
    this.countryFilter = '';
    this.ownerFilter = '';
    this.yearFilter = '';
    this.monthFilter = '';
    this.stageFilter = 0;
    this.riskFilter = '';
    this.dealFilter = '';
    this.monthFacetOptions = computePeriodFacets(this.leads).months;
    this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { stage: null, risk: null, country: null, filter: null },
      queryParamsHandling: 'merge',
      replaceUrl: true
    });
    this.applyFilters();
    this.cdr.detectChanges();
  }

  private hydrateLeadsList(data: Lead[], selectLeadId?: number): void {
    this.leads = data || [];
    const facets = computeRoleAndCountryFacets(this.leads, this.countryLookup);
    this.roleFacetOptions = facets.roles;
    this.countryFacetOptions = facets.countries;
    this.ownerFacetOptions = computeOwnerFacets(this.leads);
    if (this.ownerFilter && !this.ownerFacetOptions.some((o) => o.value === this.ownerFilter)) {
      this.ownerFilter = '';
    }
    const periodFacets = computePeriodFacets(this.leads, this.yearFilter);
    this.yearFacetOptions = periodFacets.years;
    this.monthFacetOptions = periodFacets.months;
    const seenCountries = new Map<string, CountryMeta>();
    for (const l of this.leads) {
      const c = resolveCountryDisplay(l.buyer_country, this.countryLookup);
      if (c) seenCountries.set(c.code, c);
    }
    this.availableCountryOptions = Array.from(seenCountries.values()).sort((a, b) => a.name.localeCompare(b.name));
    if (selectLeadId) {
      const target = this.leads.find((l) => l.id === selectLeadId);
      if (target) this.selectedLead = target;
    }
    this.applyFilters();
  }

  fetchLeads(selectLeadId?: number) {
    this.leadsSub?.unsubscribe();
    if (this.leads.length === 0) {
      this.isLoadingLeads = true;
    }
    this.leadsSub = this.api.getContactsLeads().pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isLoadingLeads = false;
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: (data) => {
        this.zone.run(() => {
          this.isLoadingLeads = false;
          this.hydrateLeadsList(data || [], selectLeadId);
          this.cdr.detectChanges();
        });
      },
      error: (err) => console.error(err)
    });
  }

  selectLead(lead: Lead, openPanel: boolean = true): void {
    this.selectedLead = lead;
    if (openPanel) {
      this.isDossierOpen = true;
    }
    if (lead?.id) {
      this.dossierSelect$.next({ leadId: lead.id });
    }
    this.cdr.detectChanges();
  }

  closeDossier(): void {
    this.isDossierOpen = false;
    this.isDossierExpanded = false;
    this.cdr.detectChanges();
  }

  toggleDossierExpand(): void {
    this.isDossierExpanded = !this.isDossierExpanded;
    this.cdr.detectChanges();
  }

  get activeDossierCompliance(): any {
    return this.selectedLead ? (this.dossierCache.get(this.selectedLead.id)?.compliance || null) : null;
  }

  get activeDossierNotes(): LeadNoteEntry[] {
    return this.selectedLead ? (this.dossierCache.get(this.selectedLead.id)?.notes || []) : [];
  }

  getRowInitials(lead: Lead): string {
    return getEntityInitials(lead);
  }

  getRowCountry(lead: Lead): CountryMeta | null {
    return resolveCountryDisplay(lead.buyer_country, this.countryLookup);
  }

  getRowDeals(lead: Lead) {
    return summarizeLeadDeals(lead);
  }

  getRowTrust(lead: Lead) {
    return getLeadTrustMeta(lead);
  }

  getRowScreening(lead: Lead) {
    return getLeadScreeningMeta(lead);
  }

  getRowActivityDate(lead: Lead): string {
    return formatLeadActivityShort(lead);
  }

  getRowBlockers(lead: Lead) {
    return getLeadBlockers(lead);
  }

  getRowBlockersText(lead: Lead): string {
    return formatBlockersLine(getLeadBlockers(lead));
  }

  copyContactField(label: string, value: string | undefined | null, ev?: Event): void {
    ev?.stopPropagation();
    const clean = (value || '').trim();
    if (!clean) return;
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      navigator.clipboard.writeText(clean).then(
        () => this.toast.success(`${label} copied to clipboard.`),
        () => this.toast.warning('Clipboard unavailable — please copy manually.')
      );
    }
  }

  openProfile(lead: Lead): void {
    this.router.navigate(buildLeadRoute(lead.public_id || lead.id, this.router.url));
  }

  openDealFromDossier(ev: { lead: Lead; deal: LeadProduct }): void {
    this.router.navigate(
      buildDealRoute(ev.lead.public_id || ev.lead.id, ev.deal.public_id || ev.deal.id, this.router.url)
    );
  }

  openQuickNewDeal(lead: Lead, ev?: Event): void {
    ev?.stopPropagation();
    this.wizardLeadId = lead.id;
    this.wizardLeadPublicId = lead.public_id;
    this.wizardDraft = blankDraft();
    this.wizardDraft.destination_country = this.getRowCountry(lead)?.code || lead.buyer_country || '';
    this.wizardDraft.buyer_address = lead.buyer_address || '';
    const cached = this.dossierCache.get(lead.id);
    if (cached) {
      this.wizardPinnedNotes = (cached.notes || []).filter((n) => n.is_pinned);
    } else {
      this.wizardPinnedNotes = [];
      this.api.getBuyerNotes(lead.id).pipe(catchError(() => of([] as LeadNoteEntry[]))).subscribe((notes) => {
        if (this.wizardLeadId === lead.id) {
          this.wizardPinnedNotes = (notes || []).filter((n) => n.is_pinned);
          this.cdr.detectChanges();
        }
      });
    }
    this.showWizard = true;
    this.cdr.detectChanges();
  }

  onWizardDealCreated(): void {
    const activeLeadId = this.wizardLeadId || undefined;
    this.showWizard = false;
    this.wizardDraft = blankDraft();
    this.fetchLeads(activeLeadId);
  }

  rescreenDossierLead(lead: Lead): void {
    if (!lead?.id || this.isRescreeningDossier) return;
    this.isRescreeningDossier = true;
    this.api.screenLeadBuyer(lead.id).pipe(
      finalize(() => this.zone.run(() => { this.isRescreeningDossier = false; this.cdr.detectChanges(); }))
    ).subscribe({
      next: (res) => {
        this.zone.run(() => {
          if (res?.sanctions_status) lead.sanctions_status = res.sanctions_status;
          if (res?.lead_status) lead.status = res.lead_status;
          this.dossierCache.delete(lead.id);
          this.dossierSelect$.next({ leadId: lead.id, force: true });
          this.applyFilters();
          this.toast.success('Buyer screening refreshed.');
        });
      },
      error: (err) => {
        this.toast.error(err?.error?.error || 'Buyer screening failed.');
      }
    });
  }

  pinDossierRule(ev: { lead: Lead; body: string }): void {
    if (!ev.lead?.id || !ev.body?.trim() || this.isSavingRule) return;
    this.isSavingRule = true;
    this.api.createBuyerNote(ev.lead.id, {
      category: 'PREFERENCE',
      body: ev.body.trim(),
      is_pinned: true,
    }).pipe(
      finalize(() => this.zone.run(() => { this.isSavingRule = false; this.cdr.detectChanges(); }))
    ).subscribe({
      next: (created) => {
        this.zone.run(() => {
          const existing = this.dossierCache.get(ev.lead.id);
          if (existing) {
            this.dossierCache.set(ev.lead.id, {
              ...existing,
              notes: [created, ...(existing.notes || [])],
            });
          } else {
            this.dossierSelect$.next({ leadId: ev.lead.id, force: true });
          }
          this.toast.success('Buyer rule pinned.');
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        this.toast.error(err?.error?.error || 'Failed to save buyer rule.');
      }
    });
  }

  openNewLeadModal() {
    this.editingLead = null;
    this.modalFocusField = undefined;
    this.showModal = true;
    this.cdr.detectChanges();
  }

  closeModal() {
    this.showModal = false;
    this.editingLead = null;
    this.modalFocusField = undefined;
    this.cdr.detectChanges();
  }

  openEditModal(lead: Lead, focusField?: 'tax_id' | 'buyer_address') {
    this.editingLead = lead;
    this.modalFocusField = focusField;
    this.showModal = true;
    this.cdr.detectChanges();
  }

  onEntityModalSaved(ev: { mode: 'create' | 'edit'; lead?: Lead }) {
    const editedId = this.editingLead?.id;
    const selectId = ev.mode === 'edit' ? (ev.lead?.id || editedId) : ev.lead?.id;
    if (ev.mode === 'edit' && selectId) {
      this.dossierCache.delete(selectId);
      if (this.selectedLead?.id === selectId && this.isDossierOpen) {
        this.dossierSelect$.next({ leadId: selectId, force: true });
      }
    }
    this.closeModal();
    this.fetchLeads(selectId);
  }

  async onEntityDuplicateLead(ev: { message: string; existingLeadId: number }) {
    const confirmed = await this.confirmService.confirm({
      title: 'Lead Already Exists',
      message: ev.message + ' Would you like to view this existing lead now?',
      confirmLabel: 'View Existing Lead',
      isDestructive: false
    });
    if (confirmed) {
      this.zone.run(() => {
        this.router.navigate(buildLeadRoute(ev.existingLeadId, this.router.url));
        this.closeModal();
      });
    } else {
      this.zone.run(() => this.closeModal());
    }
  }

  toggleSelection(id: number) {
    if (this.selectedIds.has(id)) {
      this.selectedIds.delete(id);
    } else {
      this.selectedIds.add(id);
    }
    this.cdr.detectChanges();
  }

  get isAllFilteredSelected(): boolean {
    return (
      this.filteredLeads.length > 0 &&
      this.filteredLeads.every((l) => this.selectedIds.has(l.id))
    );
  }

  toggleSelectAll() {
    if (this.isAllFilteredSelected) {
      this.filteredLeads.forEach((l) => this.selectedIds.delete(l.id));
    } else {
      this.filteredLeads.forEach((l) => this.selectedIds.add(l.id));
    }
    this.cdr.detectChanges();
  }

  clearSelection() {
    this.selectedIds.clear();
    this.cdr.detectChanges();
  }

  isExportingCSV = false;

  exportToCSV() {
    this.isExportingCSV = true;
    this.cdr.detectChanges();
    this.api.exportDealsCSV().subscribe({
      next: (blob) => {
        const url = window.URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        const filename = `Revoxim_Deals_${new Date().toISOString().split('T')[0]}.csv`;
        a.download = filename;
        document.body.appendChild(a);
        a.click();
        window.URL.revokeObjectURL(url);
        a.remove();
        this.isExportingCSV = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('CSV Export failed', err);
        this.toast.error('Failed to export deals CSV.');
        this.isExportingCSV = false;
        this.cdr.detectChanges();
      }
    });
  }

  async deleteSelected() {
    if (this.selectedIds.size === 0 || this.isSaving) return;
    const isEmployee = (this.authService.getUserRole() || '').toLowerCase() === 'employee';
    const confirmed = await this.confirmService.confirm({
      title: 'Move to Archive Bin?',
      message: `Move ${this.selectedIds.size} lead(s) to the Archive Bin? Managers and the Firm Owner will be notified and can restore them anytime.`,
      confirmLabel: 'Move to Archive',
      isDestructive: true
    });
    if (!confirmed) return;

    const reasonInput = window.prompt(
      isEmployee
        ? 'Reason for archiving (required — e.g. spam, fake buyer, duplicate):'
        : 'Reason for archiving (optional — e.g. spam, fake buyer, duplicate):',
      ''
    );
    if (reasonInput === null) return;
    const reason = reasonInput.trim();
    if (isEmployee && !reason) {
      this.toast.error('Please enter a short reason before archiving leads.');
      return;
    }

    this.isSaving = true;
    const ids = Array.from(this.selectedIds);
    this.api.bulkDeleteLeads(ids, reason).pipe(
      timeout(15000),
      finalize(() => {
        this.zone.run(() => {
          this.isSaving = false;
          this.clearSelection();
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: () => {
        this.toast.success('Lead(s) moved to Archive Bin.');
        this.fetchLeads();
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error(err);
        this.zone.run(() => {
          this.toast.error(err?.error?.error || 'Archive operation failed or timed out. Please try again.');
        });
      }
    });
  }

  getRoleBadgeClass(role: string): string {
    const r = role ? role.toLowerCase() : '';
    if (r.includes('exporter')) return 'badge-exporter';
    if (r.includes('importer')) return 'badge-importer';
    if (r.includes('broker')) return 'badge-broker';
    if (r.includes('mandate')) return 'badge-mandate';
    return 'badge-other';
  }

  getPlatformBadgeClass(platform: string): string {
    const p = platform.toLowerCase();
    if (p.includes('linkedin')) return 'badge-linkedin';
    if (p.includes('whatsapp')) return 'badge-whatsapp';
    if (p.includes('go4')) return 'badge-go4worldbusiness';
    return 'badge-other';
  }

  getStatusBadgeClass(status: string): string {
    const s = status ? status.toLowerCase() : 'potential';
    switch (s) {
      case 'scam': return 'badge-danger';
      case 'suspicious': return 'badge-warning';
      case 'verified': return 'badge-success';
      default: return 'badge-potential';
    }
  }

  getHealthColor(score: number): string {
    if (score >= 80) return '#22c55e';
    if (score >= 50) return '#f59e0b';
    return '#ef4444';
  }
}
