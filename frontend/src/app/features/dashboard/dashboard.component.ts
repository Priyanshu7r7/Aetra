import { Component, OnInit, OnDestroy, ChangeDetectorRef, NgZone } from '@angular/core';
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
import * as echarts from 'echarts';

@Component({
  selector: 'app-dashboard',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, EmptyStateComponent, NotificationBellComponent],
  templateUrl: './dashboard.component.html',
  styleUrl: './dashboard.component.css'
})
export class DashboardComponent implements OnInit, OnDestroy {
  leads: Lead[] = [];
  
  newContactName = '';
  newProduct = '';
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

  constructor(
    private api: ApiService,
    private http: HttpClient,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private confirmService: ConfirmService,
    private shortcutService: ShortcutService,
    public authService: AuthService,
    private router: Router
  ) {}

  ngOnInit() {
    this.checkWelcomeBarState();
    this.fetchLeads();
    this.fetchDeletedLeads();
    this.fetchAnalytics();
    this.fetchFirmProfileAndIndia();

    this.shortcutService.shortcuts$.subscribe(action => {
      if (action === 'NEW_CONTACT') {
        this.openNewLeadModal();
      }
      if (action === 'CLOSE') {
        this.closeModal();
        this.closeRecycleBin();
      }
    });
  }

  checkWelcomeBarState() {
    // Show only if not dismissed previously
    this.showWelcomeBar = localStorage.getItem('aetra_welcome_v1') !== '1';
  }

  dismissWelcomeBar() {
    this.showWelcomeBar = false;
    localStorage.setItem('aetra_welcome_v1', '1');
  }


  get filteredLeads(): Lead[] {
    return this.internalFilteredLeads;
  }

  applyFilters() {
    const term = this.searchTerm.toLowerCase().trim();
    let result = [...this.leads];
    
    if (term) {
      result = result.filter(l => 
        l.contact_name?.toLowerCase().includes(term) ||
        l.email?.toLowerCase().includes(term) ||
        l.products?.some(p => p.product_name?.toLowerCase().includes(term))
      );
    }
    
    // Apply Sorting
    result.sort((a, b) => {
      let valA: any, valB: any;
      
      if (this.sortKey === 'entity') {
        valA = a.contact_name?.toLowerCase();
        valB = b.contact_name?.toLowerCase();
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
    this.newContactName = '';
    this.newProduct = '';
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

    // Set product (using the main field since we don't allow editing products en-masse here yet)
    this.newProduct = (lead.products && lead.products.length > 0) ? lead.products.map(p => p.product_name).join(', ') : (lead.product || '');
    
    this.showModal = true;
    this.cdr.detectChanges();
  }

  saveLead() {
    if (!this.newContactName) return;
    
    let productNames = this.newProduct
      .split(',')
      .map(p => this.formatTitleCase(p.trim()))
      .filter(p => p !== '');

    if (productNames.length === 0) {
      productNames = ["General Inquiry"];
    }

    const products = productNames.map(name => ({ product_name: name }));

    this.isSaving = true;

    if (this.isEditMode && this.editingLeadId) {
      this.api.updateLead(this.editingLeadId, {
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
        contact_name: this.formatTitleCase(this.newContactName),
        email: this.newEmail.trim().toLowerCase(),
        product: productNames[0] || '', 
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
          this.fetchLeads();
          this.closeModal();
          this.cdr.detectChanges();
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
        const filename = `Aetra_Deals_${new Date().toISOString().split('T')[0]}.csv`;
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
    if(p.includes('linkedin')) return 'badge-linkedin';
    if(p.includes('whatsapp')) return 'badge-whatsapp';
    if(p.includes('go4')) return 'badge-go4worldbusiness';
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
            this.initHealthChart();
            this.initChart();
            this.initTrendChart();
          }, 100);
        });
      },
      error: () => {} // Fail silently — analytics are non-critical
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

  initHealthChart() {
    const el = document.getElementById('healthEChart');
    if (!el) return;

    if (this.healthChartInstance) { this.healthChartInstance.dispose(); }

    const activeTotal = this.analytics.active_deals || 0;
    const stuck = this.getStuckCount();
    const idle = this.getIdleCount();
    const healthy = Math.max(0, activeTotal - stuck - idle);

    this.healthChartInstance = echarts.init(el, null, { renderer: 'canvas' });

    const option: echarts.EChartsOption = {
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'item',
        backgroundColor: 'rgba(10,10,18,0.95)',
        borderColor: 'rgba(255,255,255,0.08)',
        borderWidth: 1,
        textStyle: { color: '#fff', fontSize: 12 },
        formatter: '{b}: <span style="font-weight:700">{c} Deals</span> ({d}%)'
      },
      legend: {
        bottom: '0%',
        left: 'center',
        icon: 'circle',
        itemWidth: 8,
        textStyle: { color: 'rgba(255,255,255,0.6)', fontSize: 10 }
      },
      series: [
        {
          name: 'Deal Health',
          type: 'pie',
          radius: ['45%', '70%'],
          center: ['50%', '42%'],
          avoidLabelOverlap: false,
          itemStyle: {
            borderColor: 'rgba(15,23,42,1)',
            borderWidth: 2
          },
          label: { show: false },
          labelLine: { show: false },
          data: [
            { value: healthy, name: 'On Track', itemStyle: { color: '#10b981' } },
            { value: idle, name: 'Idle >5d', itemStyle: { color: 'rgba(255,255,255,0.2)' } },
            { value: stuck, name: 'Stuck >7d', itemStyle: { color: '#f59e0b' } }
          ]
        }
      ]
    };

    this.healthChartInstance.setOption(option);
    this.attachResizeHandler();
  }

  initChart() {
    const el = document.getElementById('pipelineEChart');
    if (!el) return;

    if (this.chartInstance) { this.chartInstance.dispose(); }

    const dist: Array<{ stage_name: string; count: number }> = this.analytics.pipeline_distribution || [];
    const stages = dist.map(d => d.stage_name);
    const counts = dist.map(d => d.count);

    // Warm colors for later stages, cool for earlier
    const barColors = [
      '#94a3b8', '#6366f1', '#818cf8', '#a78bfa',
      '#f59e0b', '#f97316', '#ef4444'
    ];

    const coloredData = counts.map((val, i) => ({
      value: val,
      itemStyle: {
        color: val > 0 
          ? new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: barColors[i] },
              { offset: 1, color: barColors[i] + '40' }
            ])
          : 'rgba(255,255,255,0.05)',
        borderRadius: [4, 4, 0, 0]
      }
    }));

    this.chartInstance = echarts.init(el, null, { renderer: 'canvas' });

    const option: echarts.EChartsOption = {
      backgroundColor: 'transparent',
      grid: { top: 20, right: 10, bottom: 40, left: 0, containLabel: true },
      xAxis: {
        type: 'category',
        data: stages,
        axisLine: { show: false },
        axisTick: { show: false },
        axisLabel: {
          color: 'rgba(255,255,255,0.4)',
          fontSize: 9,
          interval: 0,
          rotate: 45,
          formatter: (value: string) => {
            // Shorten names if necessary to fit nicely
            const map: any = {
              'Product Specification': 'Spec',
              'Contract Negotiation': 'Negotiation',
              'Pre-Shipment Prep': 'Pre-Ship',
              'Logistics Booking': 'Logistics',
              'Customs & Export': 'Customs',
              'Post-Shipment Docs': 'Docs',
              'Final Settlement': 'Settlement'
            };
            return map[value] || value;
          }
        }
      },
      yAxis: {
        type: 'value',
        minInterval: 1,
        axisLine: { show: false },
        axisTick: { show: false },
        splitLine: { lineStyle: { color: 'rgba(255,255,255,0.04)', type: 'dashed' } },
        axisLabel: { color: 'rgba(255,255,255,0.2)', fontSize: 9 }
      },
      series: [{
        type: 'bar',
        data: coloredData,
        barMaxWidth: 16,
        label: {
          show: true,
          position: 'top',
          color: 'rgba(255,255,255,0.7)',
          fontSize: 10,
          formatter: (p: any) => p.value > 0 ? `${p.value}` : ''
        },
        emphasis: { itemStyle: { shadowBlur: 10, shadowColor: 'rgba(255,255,255,0.1)' } }
      }],
      tooltip: {
        trigger: 'item',
        backgroundColor: 'rgba(10,10,18,0.95)',
        borderColor: 'rgba(255,255,255,0.08)',
        borderWidth: 1,
        textStyle: { color: '#fff', fontSize: 12 },
        formatter: (params: any) => {
          return `<span style="font-weight:700">${params.name}</span><br/>` +
            `<span style="color:rgba(255,255,255,0.55)">${params.value} deals active</span>`;
        }
      }
    };

    this.chartInstance.setOption(option);
    this.attachResizeHandler();
  }

  initTrendChart() {
    const el = document.getElementById('closureTrendChart');
    if (!el) return;

    if (this.trendChartInstance) { this.trendChartInstance.dispose(); }

    const closures: Array<{ month_label: string; count: number }> = this.analytics.monthly_closures || [];
    const months = closures.map(c => {
      const parts = c.month_label.split(' ');
      return parts.length === 2 ? `${parts[0]} '${parts[1].slice(2)}` : c.month_label;
    });
    const counts = closures.map(c => c.count);

    this.trendChartInstance = echarts.init(el, null, { renderer: 'canvas' });

    const option: echarts.EChartsOption = {
      backgroundColor: 'transparent',
      grid: { top: 20, right: 10, bottom: 20, left: 0, containLabel: true },
      xAxis: {
        type: 'category',
        boundaryGap: false,
        data: months,
        axisLine: { show: false },
        axisTick: { show: false },
        axisLabel: { color: 'rgba(255,255,255,0.3)', fontSize: 9, interval: 1 }
      },
      yAxis: {
        type: 'value',
        minInterval: 1,
        axisLine: { show: false },
        axisTick: { show: false },
        splitLine: { lineStyle: { color: 'rgba(255,255,255,0.04)', type: 'dashed' } },
        axisLabel: { color: 'rgba(255,255,255,0.2)', fontSize: 9 }
      },
      series: [{
        type: 'line',
        data: counts,
        smooth: 0.4,
        symbol: 'circle',
        symbolSize: 6,
        showSymbol: false,
        lineStyle: { color: '#38bdf8', width: 2 },
        itemStyle: { color: '#38bdf8', borderColor: '#111', borderWidth: 1.5 },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(56, 189, 248, 0.3)' },
            { offset: 1, color: 'rgba(56, 189, 248, 0.01)' }
          ])
        },
        emphasis: { focus: 'series' }
      }],
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'line', lineStyle: { color: 'rgba(255,255,255,0.1)' } },
        backgroundColor: 'rgba(10,10,18,0.95)',
        borderColor: 'rgba(255,255,255,0.08)',
        borderWidth: 1,
        textStyle: { color: '#fff', fontSize: 12 },
        formatter: (params: any) => {
          const p = Array.isArray(params) ? params[0] : params;
          return `<span style="font-weight:700">${p.name}</span><br/>` +
            `<span style="color:rgba(255,255,255,0.55)">${p.value} deal${p.value !== 1 ? 's' : ''} closed</span>`;
        }
      }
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
      window.location.href = `/#/leads/${lead.id}`;
    }
  }


  // ── India Compliance Centre ────────────────────────────────────
  // The entire block below is only rendered in the template when
  // firmProfile?.firm_country === 'IN'. This function also
  // only calls getIndiaCompliance when the firm is IN, so no
  // network traffic is generated for non-Indian firms.

  fetchFirmProfileAndIndia() {
    this.api.getFirmProfile().subscribe({
      next: (profile: any) => {
        this.zone.run(() => {
          this.firmProfile = profile;
          if (profile?.firm_country === 'IN') {
            this.fetchIndiaCompliance();
          }
          this.cdr.detectChanges();
        });
      },
      error: () => {}
    });
  }

  fetchIndiaCompliance() {
    this.indiaLoading = true;
    this.api.getIndiaCompliance().subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.indiaCompliance = data;
          this.indiaLoading = false;
          this.cdr.detectChanges();
        });
      },
      error: () => { this.indiaLoading = false; }
    });
  }

  markEbrcFiled(productId: number) {
    this.api.markEbrcFiled(productId).subscribe({
      next: () => {
        this.zone.run(() => {
          // Remove row immediately
          this.indiaCompliance.pending_ebrc = this.indiaCompliance.pending_ebrc.filter(
            (r: any) => r.product_id !== productId
          );
          this.cdr.detectChanges();
        });
      },
      error: (err) => console.error('eBRC filing failed', err)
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
    const months = ['Jan','Feb','Mar','Apr','May','Jun','Jul','Aug','Sep','Oct','Nov','Dec'];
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
}
