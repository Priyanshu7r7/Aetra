import { Component, OnInit, OnDestroy, ChangeDetectorRef, NgZone } from '@angular/core';
import { Subscription } from 'rxjs';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterModule } from '@angular/router';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { ApiService } from '../../core/services/api.service';
import { Lead } from '../../core/models/lead.interface';
import { finalize, timeout } from 'rxjs/operators';
import { ConfirmService } from '../../shared/components/confirm-modal/confirm.service';
import { AuthService } from '../../core/services/auth.service';
import { ShortcutService } from '../../core/services/shortcut.service';
import { EmptyStateComponent } from '../../shared/components/empty-state/empty-state.component';
import { NotificationBellComponent } from '../../shared/components/notification-bell/notification-bell.component';
import { ComplianceDotComponent } from '../../shared/components/compliance-dot/compliance-dot.component';
import { ThemeService } from '../../core/services/theme.service';
import * as echarts from 'echarts';

@Component({
  selector: 'app-dashboard',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, NotificationBellComponent, ComplianceDotComponent],
  templateUrl: './dashboard.component.html',
  styleUrl: './dashboard.component.css'
})
export class DashboardComponent implements OnInit, OnDestroy {
  leads: Lead[] = [];

  newOrganizationName = '';
  newContactName = '';
  newEmail = '';
  newMobileNo = '';
  newCountryCode = '+91';
  newCurrentPlatform = '';
  newLeadRole = 'Exporter';
  searchTerm = '';
  showModal = false;
  activeCard = '';
  isEditMode = false;
  isSaving = false;
  editingLeadId: number | null = null;

  // Multi-select state
  selectedIds = new Set<number>();

  // Recycle Bin state
  showRecycleBin = false;
  deletedLeads: Lead[] = [];
  isFetchingDeleted = false;

  // Action Centre state
  showActionCentre = false;
  showComplianceModal = false;
  resolvingDealId: number | null = null;

  // Sorting state
  sortKey: keyof Lead | 'entity' = 'entity';
  sortDir: 'asc' | 'desc' = 'asc';

  // Result cache to prevent CD loops
  internalFilteredLeads: Lead[] = [];

  // Analytics state
  analytics: any = { total_leads: 0, total_deals: 0, active_deals: 0, completed_deals: 0, verified_leads: 0, scam_leads: 0, total_docs: 0 };

  // India Compliance Centre state (only loaded + rendered when firm_country === 'IN')
  firmProfile: any = null;
  indiaCompliance: any = { pending_ebrc: [], iec_code: '', rodtep_rate: '' };
  indiaLoading = false;
  rodtepFobValue = '';
  rodtepResult: { fob: number; rate: number; claimable: number } | null = null;
  rodtepError = '';

  // Welcome Bar State
  showWelcomeBar = false;

  private themeSub?: Subscription;

  constructor(
    private api: ApiService,
    private http: HttpClient,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private confirmService: ConfirmService,
    private shortcutService: ShortcutService,
    public authService: AuthService,
    private router: Router,
    public themeService: ThemeService
  ) { }

  ngOnInit() {
    this.checkWelcomeBarState();
    this.fetchLeads();
    this.fetchDeletedLeads();
    this.fetchAnalytics();
    this.fetchFirmProfileAndCompliance();

    this.shortcutService.shortcuts$.subscribe(action => {
      if (action === 'NEW_CONTACT') {
        this.openNewLeadModal();
      }
      if (action === 'CLOSE') {
        this.closeModal();
        this.closeRecycleBin();
      }
    });

    this.themeSub = this.themeService.themeChanged$.subscribe(() => {
      if (this.analytics?.pipeline_distribution) {
        this.initChart();
        this.initTrendChart();
      }
    });
  }

  checkWelcomeBarState() {
    // Show only if not dismissed previously
    this.showWelcomeBar = localStorage.getItem('revoxim_welcome_v1') !== '1';
  }

  dismissWelcomeBar() {
    this.showWelcomeBar = false;
    localStorage.setItem('revoxim_welcome_v1', '1');
  }


  get filteredLeads(): Lead[] {
    return this.internalFilteredLeads;
  }

  applyFilters() {
    const term = this.searchTerm.toLowerCase().trim();
    let result = [...this.leads];

    if (term) {
      result = result.filter(l =>
        l.organization_name?.toLowerCase().includes(term) ||
        l.contact_name?.toLowerCase().includes(term) ||
        l.email?.toLowerCase().includes(term) ||
        l.products?.some(p => p.product_name?.toLowerCase().includes(term))
      );
    }

    // Apply Sorting
    result.sort((a, b) => {
      let valA: any, valB: any;

      if (this.sortKey === 'entity') {
        valA = a.organization_name?.toLowerCase() || a.contact_name?.toLowerCase();
        valB = b.organization_name?.toLowerCase() || b.contact_name?.toLowerCase();
      } else {
        valA = (a as any)[this.sortKey];
        valB = (b as any)[this.sortKey];
      }

      if (valA < valB) return this.sortDir === 'asc' ? -1 : 1;
      if (valA > valB) return this.sortDir === 'asc' ? 1 : -1;
      return 0;
    });

    this.internalFilteredLeads = result;
  }

  toggleSort(key: any) {
    if (this.sortKey === key) {
      this.sortDir = this.sortDir === 'asc' ? 'desc' : 'asc';
    } else {
      this.sortKey = key;
      this.sortDir = 'asc';
    }
    this.applyFilters();
    this.cdr.detectChanges();
  }

  onSearchChange() {
    this.applyFilters();
    this.cdr.detectChanges();
  }

  fetchLeads() {
    this.api.getLeads().subscribe({
      next: (data) => {
        this.zone.run(() => {
          this.leads = data;

          // Auto-hide welcome bar if they have leads
          if (this.leads.length > 0 && this.showWelcomeBar) {
            this.dismissWelcomeBar();
          }

          this.applyFilters();
          this.cdr.detectChanges();
        });
      },
      error: (err) => console.error(err)
    });
  }

  openNewLeadModal() {
    this.showModal = true;
  }

  closeModal() {
    this.showModal = false;
    this.isEditMode = false;
    this.editingLeadId = null;
    this.newOrganizationName = '';
    this.newContactName = '';
    this.newEmail = '';
    this.newMobileNo = '';
    this.newCurrentPlatform = '';
    this.newLeadRole = 'Exporter';
  }

  isMac(): boolean {
    if (typeof navigator === 'undefined') return false;
    return navigator.platform.toUpperCase().indexOf('MAC') >= 0;
  }

  private formatTitleCase(str: string): string {
    if (!str) return '';
    return str
      .trim()
      .split(/\s+/) // handle multiple spaces
      .map(word => {
        if (!word) return '';
        return word.charAt(0).toUpperCase() + word.slice(1).toLowerCase();
      })
      .join(' ');
  }

  onContactNameChange() {
    this.newContactName = this.formatTitleCase(this.newContactName);
  }

  onOrganizationNameChange() {
    this.newOrganizationName = this.formatTitleCase(this.newOrganizationName);
  }

  onProductChange() {
    // We don't title case here in real-time to avoid mess with commas, 
    // but we will do it in saveLead.
  }

  onPlatformChange() {
    this.newCurrentPlatform = this.formatTitleCase(this.newCurrentPlatform);
  }

  openEditModal(lead: Lead) {
    this.isEditMode = true;
    this.editingLeadId = lead.id;
    this.newOrganizationName = lead.organization_name || '';
    this.newContactName = lead.contact_name;
    this.newEmail = lead.email || '';
    this.newCurrentPlatform = lead.current_platform;
    this.newLeadRole = lead.lead_role;

    // Parse mobile number
    if (lead.mobile_no && lead.mobile_no.includes(' ')) {
      const parts = lead.mobile_no.split(' ');
      this.newCountryCode = parts[0];
      this.newMobileNo = parts.slice(1).join(' ');
    } else {
      this.newMobileNo = lead.mobile_no || '';
    }


    this.showModal = true;
    this.cdr.detectChanges();
  }

  saveLead() {
    if (!this.newOrganizationName || !this.newContactName) return;

    const products: any[] = [];

    this.isSaving = true;

    if (this.isEditMode && this.editingLeadId) {
      this.api.updateLead(this.editingLeadId, {
        organization_name: this.formatTitleCase(this.newOrganizationName),
        contact_name: this.formatTitleCase(this.newContactName),
        email: this.newEmail.trim().toLowerCase(),
        mobile_no: this.newCountryCode + ' ' + this.newMobileNo,
        current_platform: this.formatTitleCase(this.newCurrentPlatform),
        lead_role: this.newLeadRole
      }).pipe(
        timeout(15000),
        finalize(() => {
          this.zone.run(() => {
            this.isSaving = false;
            this.cdr.detectChanges();
          });
        })
      ).subscribe({
        next: () => {
          this.fetchLeads();
          this.closeModal();
          this.cdr.detectChanges();
        },
        error: (err) => {
          console.error('Update failed:', err);
          alert('Update failed. Please check if the Mobile Number is correctly formatted (+CountryCode Number).');
        }
      });
    } else {
      // Create logic
      this.api.createLead({
        organization_name: this.formatTitleCase(this.newOrganizationName),
        contact_name: this.formatTitleCase(this.newContactName),
        email: this.newEmail.trim().toLowerCase(),
        product: '',
        products: products as any,
        mobile_no: this.newCountryCode + ' ' + this.newMobileNo,
        current_platform: this.formatTitleCase(this.newCurrentPlatform),
        lead_role: this.newLeadRole,
        user_id: this.authService.getCurrentUser()?.id || 1
      }).pipe(
        timeout(15000),
        finalize(() => {
          this.zone.run(() => {
            this.isSaving = false;
            this.cdr.detectChanges();
          });
        })
      ).subscribe({
        next: () => {
          try {
            this.fetchLeads();
            this.closeModal();
            this.cdr.detectChanges();
          } catch (e) {
            console.error('Error in next block:', e);
          }
        },
        error: async (err) => {
          console.error('Create failed:', err);
          if (err.status === 409 && err.error && err.error.existing_lead_id) {
            const confirmed = await this.confirmService.confirm({
              title: 'Lead Already Exists',
              message: err.error.error + ' Would you like to view this existing lead now?',
              confirmLabel: 'View Existing Lead',
              isDestructive: false
            });
            if (confirmed) {
              this.zone.run(() => {
                this.router.navigate(['lead', err.error.existing_lead_id]);
                this.closeModal();
              });
            } else {
              this.zone.run(() => {
                this.closeModal();
              });
            }
          } else {
            alert('Failed to create lead. Please ensure the backend is restarted.');
          }
        }
      });
    }
  }

  // Selection Logic
  toggleSelection(id: number) {
    if (this.selectedIds.has(id)) {
      this.selectedIds.delete(id);
    } else {
      this.selectedIds.add(id);
    }
    this.cdr.detectChanges();
  }

  toggleSelectAll() {
    if (this.selectedIds.size === this.leads.length) {
      this.selectedIds.clear();
    } else {
      this.leads.forEach(l => this.selectedIds.add(l.id));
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
        alert('Failed to export CSV.');
        this.isExportingCSV = false;
        this.cdr.detectChanges();
      }
    });
  }

  async deleteSelected() {
    if (this.selectedIds.size === 0 || this.isSaving) return;

    const confirmed = await this.confirmService.confirm({
      title: 'Move to Recycle Bin?',
      message: `Are you sure you want to move ${this.selectedIds.size} leads to the Recycle Bin? They can be restored later.`,
      confirmLabel: 'Move to Bin',
      isDestructive: true
    });

    if (confirmed) {
      this.isSaving = true;
      const ids = Array.from(this.selectedIds);
      this.api.bulkDeleteLeads(ids).pipe(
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
          this.fetchLeads();
          this.fetchDeletedLeads();
          this.cdr.detectChanges();
        },
        error: (err) => {
          console.error(err);
          this.zone.run(() => {
            alert('Operation failed or timed out. Please try again.');
          });
        }
      });
    }
  }

  // Recycle Bin Logic
  openRecycleBin() {
    this.showRecycleBin = true;
    this.fetchDeletedLeads();
  }

  closeRecycleBin() {
    this.showRecycleBin = false;
  }

  fetchDeletedLeads() {
    this.isFetchingDeleted = true;
    this.api.getDeletedLeads().pipe(
      timeout(15000),
      finalize(() => {
        this.isFetchingDeleted = false;
        this.cdr.detectChanges();
      })
    ).subscribe({
      next: (leads) => {
        this.zone.run(() => {
          this.deletedLeads = leads;
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error('Failed to fetch deleted leads:', err);
        // Clear the deletedLeads array on error to show empty state/message
        this.deletedLeads = [];
        this.cdr.detectChanges();
      }
    });
  }

  restoreLead(id: number) {
    this.api.restoreLead(id).subscribe({
      next: () => {
        this.fetchDeletedLeads();
        this.fetchLeads();
      },
      error: (err) => console.error(err)
    });
  }

  async permanentDeleteLead(id: number) {
    const confirmed = await this.confirmService.confirm({
      title: 'Permanently Delete?',
      message: 'This action is irreversible. You will lose all data related to this lead.',
      confirmLabel: 'Delete Forever',
      isDestructive: true
    });

    if (confirmed) {
      this.api.permanentDeleteLead(id).subscribe({
        next: () => {
          this.fetchDeletedLeads();
        },
        error: (err) => console.error(err)
      });
    }
  }

  async emptyRecycleBin() {
    if (this.deletedLeads.length === 0 || this.isSaving) return;

    const confirmed = await this.confirmService.confirm({
      title: 'Empty Recycle Bin?',
      message: `Permanently delete all ${this.deletedLeads.length} items? This cannot be undone and 100% of data will be lost.`,
      confirmLabel: 'Empty All Now',
      isDestructive: true
    });

    if (confirmed) {
      this.isSaving = true;
      this.api.emptyRecycleBin().pipe(
        finalize(() => {
          this.isSaving = false;
          this.cdr.detectChanges();
        })
      ).subscribe({
        next: () => {
          this.fetchDeletedLeads();
        },
        error: (err) => {
          console.error('Empty Recycle Bin failed:', err);
          alert('Failed to empty recycle bin. Please ensure the backend is restarted.');
        }
      });
    }
  }

  async restoreAllLeads() {
    if (this.deletedLeads.length === 0 || this.isSaving) return;

    const confirmed = await this.confirmService.confirm({
      title: 'Restore All Leads?',
      message: `Do you want to restore all ${this.deletedLeads.length} leads back to the main dashboard?`,
      confirmLabel: 'Restore All Now',
      isDestructive: false
    });

    if (confirmed) {
      this.isSaving = true;
      this.api.restoreAllLeads().pipe(
        timeout(15000),
        finalize(() => {
          this.isSaving = false;
          this.cdr.detectChanges();
        })
      ).subscribe({
        next: () => {
          this.fetchDeletedLeads();
          this.fetchLeads();
        },
        error: (err) => {
          console.error('Restore All failed:', err);
          alert('Failed to restore leads. Please ensure the backend is restarted.');
        }
      });
    }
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
    if (score >= 80) return '#22c55e'; // Green
    if (score >= 50) return '#f59e0b'; // Amber
    return '#ef4444'; // Red
  }

  // ── Analytics (Phase 6) & Charts ──────────────────────────────
  private healthChartInstance: echarts.ECharts | null = null;
  private chartInstance: echarts.ECharts | null = null;
  private trendChartInstance: echarts.ECharts | null = null;
  private resizeHandler: (() => void) | null = null;

  fetchAnalytics() {
    this.api.getDashboardAnalytics().subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.analytics = data;
          this.cdr.detectChanges();
          setTimeout(() => {
            this.initChart();
            this.initTrendChart();
          }, 100);
        });
      },
      error: () => { } // Fail silently — analytics are non-critical
    });
  }

  /** Returns count of stuck deals (action_type === 'stage_stuck') from pending_actions */
  getStuckCount(): number {
    return (this.analytics.pending_actions || [])
      .filter((a: any) => a.action_type === 'stage_stuck').length;
  }

  /** Returns count of idle deals (action_type === 'no_activity') from pending_actions */
  getIdleCount(): number {
    return (this.analytics.pending_actions || [])
      .filter((a: any) => a.action_type === 'no_activity').length;
  }

  getDealsWithCostsCount(): number {
    if (this.analytics?.portfolio_pl?.deals_with_costs_count !== undefined) {
      return this.analytics.portfolio_pl.deals_with_costs_count;
    }
    let count = 0;
    if (this.leads) {
      for (const lead of this.leads) {
        if (lead.products) {
          for (const p of lead.products) {
            const pAny = p as any;
            if (pAny.deal_costs && pAny.deal_costs.cost_of_goods > 0) {
              count++;
            }
          }
        }
      }
    }
    return count;
  }

  getChartTextColor() {
    return this.themeService.isDark() ? 'rgba(255,255,255,0.35)' : 'rgba(0,0,0,0.40)';
  }



  initChart() {
    const el = document.getElementById('pipelineEChart');
    if (!el) return;

    if (this.chartInstance) { this.chartInstance.dispose(); }

    const dist: Array<{ stage_name: string; count: number }> = this.analytics.pipeline_distribution || [];
    const counts = dist.map(d => d.count);

    this.chartInstance = echarts.init(el, null, { renderer: 'canvas' });

    const isDark = this.themeService.isDark();
    const axisLabelColor = this.getChartTextColor();

    const option: echarts.EChartsOption = {
      grid: { left: '130px', right: '20px', top: '8px', bottom: '8px', containLabel: false },
      xAxis: { type: 'value', show: false },
      yAxis: {
        type: 'category',
        data: ['Buyer Qualif.', 'Payment', 'Pre-Shipment', 'Export Clear.', 'Shipment', 'Post-Shipment', 'Payment Coll.'],
        axisLine: { show: false },
        axisTick: { show: false },
        axisLabel: { color: axisLabelColor, fontSize: 11 }
      },
      series: [{
        type: 'bar',
        data: counts,
        itemStyle: { color: '#00C896', borderRadius: [0, 4, 4, 0] },
        label: { show: true, position: 'right', color: axisLabelColor, fontSize: 11, formatter: '{c}' },
        barMaxWidth: 24
      }],
      backgroundColor: 'transparent'
    };

    this.chartInstance.setOption(option);
    this.attachResizeHandler();
  }

  initTrendChart() {
    const el = document.getElementById('closureTrendChart');
    if (!el) return;

    if (this.trendChartInstance) { this.trendChartInstance.dispose(); }

    const closures: Array<{ month_label: string; count: number }> = this.analytics.monthly_closures || [];
    const months = closures.map(c => c.month_label);
    const counts = closures.map(c => c.count);

    this.trendChartInstance = echarts.init(el, null, { renderer: 'canvas' });

    const isDark = this.themeService.isDark();
    const axisLabelColor = this.getChartTextColor();
    const splitLineColor = isDark ? 'rgba(255,255,255,0.07)' : 'rgba(0,0,0,0.06)';
    const ySplitLineColor = isDark ? 'rgba(255,255,255,0.04)' : 'rgba(0,0,0,0.06)';

    const option: echarts.EChartsOption = {
      grid: { left: '8px', right: '8px', top: '8px', bottom: '24px', containLabel: true },
      xAxis: {
        type: 'category',
        data: months,
        axisLine: { lineStyle: { color: splitLineColor } },
        axisLabel: { color: axisLabelColor, fontSize: 10 },
        axisTick: { show: false }
      },
      yAxis: {
        type: 'value',
        minInterval: 1,
        axisLabel: { color: axisLabelColor, fontSize: 10 },
        splitLine: { lineStyle: { color: ySplitLineColor } }
      },
      series: [{
        type: 'line',
        data: counts,
        smooth: true,
        symbol: 'circle', symbolSize: 6,
        lineStyle: { color: '#00C896', width: 2 },
        itemStyle: { color: '#00C896' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: isDark ? 'rgba(0,200,150,0.25)' : 'rgba(0,200,150,0.15)' },
            { offset: 1, color: isDark ? 'rgba(0,200,150,0.02)' : 'rgba(0,200,150,0.00)' }
          ])
        }
      }],
      backgroundColor: 'transparent'
    };

    this.trendChartInstance.setOption(option);
    this.attachResizeHandler();
  }

  private attachResizeHandler() {
    if (this.resizeHandler) return;
    this.resizeHandler = () => {
      this.healthChartInstance?.resize();
      this.chartInstance?.resize();
      this.trendChartInstance?.resize();
    };
    window.addEventListener('resize', this.resizeHandler);
  }

  ngOnDestroy() {
    this.themeSub?.unsubscribe();
    if (this.resizeHandler) {
      window.removeEventListener('resize', this.resizeHandler);
      this.resizeHandler = null;
    }
    this.healthChartInstance?.dispose();
    this.healthChartInstance = null;
    this.chartInstance?.dispose();
    this.chartInstance = null;
    this.trendChartInstance?.dispose();
    this.trendChartInstance = null;
  }


  navigateToDeal(productId: number) {
    if (!productId) return;
    const lead = this.leads.find(l => l.products?.some(p => p.id === productId));
    if (lead) {
      // Determine base route from role
      const userRole = this.authService.getUserRole();
      const basePath = userRole === 'individual' ? '/individual/lead' : '/firm/lead';
      this.router.navigate([basePath, lead.id, 'deal', productId]);
      this.closeActionCentre();
    }
  }

  // ── Action Centre ─────────────────────────────────────────────
  openActionCentre() {
    this.showActionCentre = true;
  }

  closeActionCentre() {
    this.showActionCentre = false;
  }


  // ── Global Compliance Centre ────────────────────────────────────

  fetchFirmProfileAndCompliance() {
    this.api.getFirmProfile().subscribe({
      next: (profile: any) => {
        this.zone.run(() => {
          this.firmProfile = profile;
          this.fetchGlobalCompliance();
          this.cdr.detectChanges();
        });
      },
      error: () => { }
    });
  }

  fetchGlobalCompliance() {
    this.indiaLoading = true;
    this.api.getExportDeclarations().subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.indiaCompliance = data; // Keep variable name for now, template binding will still work
          this.indiaLoading = false;
          this.cdr.detectChanges();
        });
      },
      error: () => { this.indiaLoading = false; }
    });
  }

  openComplianceModal() {
    this.showComplianceModal = true;
  }

  closeComplianceModal() {
    this.showComplianceModal = false;
  }

  resolveCompliance(productId: number) {
    this.resolvingDealId = productId;
    this.api.updateExportDeclarationStatus(productId, 'SUBMITTED_TO_BANK').subscribe({
      next: () => {
        this.zone.run(() => {
          this.indiaCompliance.pending_declarations = this.indiaCompliance.pending_declarations.filter(
            (r: any) => r.product_id !== productId
          );
          
          this.resolvingDealId = null;
          
          if (this.indiaCompliance.pending_declarations.length === 0) {
            this.closeComplianceModal();
          }
          
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.resolvingDealId = null;
        alert('Failed to update declaration status.');
      }
    });
  }

  calculateRodtep() {
    this.rodtepError = '';
    this.rodtepResult = null;
    const fob = parseFloat(this.rodtepFobValue.replace(/,/g, ''));
    if (isNaN(fob) || fob <= 0) {
      this.rodtepError = 'Please enter a valid FOB value.';
      return;
    }
    const rateStr = this.indiaCompliance?.rodtep_rate || '';
    if (!rateStr || rateStr.trim() === '' || rateStr.trim() === '0') {
      this.rodtepError = 'not_set';
      return;
    }
    const rate = parseFloat(rateStr);
    if (isNaN(rate)) {
      this.rodtepError = 'not_set';
      return;
    }
    this.rodtepResult = {
      fob: fob,
      rate: rate,
      claimable: fob * (rate / 100)
    };
  }

  // Indian number system: 1,50,000 format
  formatIndianNumber(n: number): string {
    if (n === null || n === undefined || isNaN(n)) return '0';
    const s = Math.round(n).toString();
    // Last 3 digits, then groups of 2
    if (s.length <= 3) return s;
    const last3 = s.slice(-3);
    const rest = s.slice(0, -3);
    const restFormatted = rest.replace(/\B(?=(\d{2})+(?!\d))/g, ',');
    return restFormatted + ',' + last3;
  }

  formatIndiaDate(dateStr: string | null | undefined): string {
    if (!dateStr) return '';
    const d = new Date(dateStr);
    const day = String(d.getDate()).padStart(2, '0');
    const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
    return `${day} ${months[d.getMonth()]} ${d.getFullYear()}`;
  }

  daysSince(dateStr: string | null | undefined): number {
    if (!dateStr) return 0;
    const ms = Date.now() - new Date(dateStr).getTime();
    return Math.floor(ms / (1000 * 60 * 60 * 24));
  }

  isValidIEC(code: string | null | undefined): boolean {
    if (!code) return false;
    // IEC: 5 uppercase letters + 4 digits + 1 uppercase letter = 10 chars
    return /^[A-Z]{5}[0-9]{4}[A-Z]{1}$/.test(code);
  }

  scrollToTable() {
    const el = document.getElementById('main-pipeline-table');
    if (el) {
      el.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  }

  get pendingActions(): any[] {
    return this.analytics?.pending_actions || [];
  }
}
