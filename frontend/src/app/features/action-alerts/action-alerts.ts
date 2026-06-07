import { Component, OnInit, NgZone, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { Router, RouterModule } from '@angular/router';
import { ApiService } from '../../core/services/api.service';
import { finalize } from 'rxjs/operators';
import { AuthService } from '../../core/services/auth.service';

@Component({
  selector: 'app-action-alerts',
  standalone: true,
  imports: [CommonModule, RouterModule],
  templateUrl: './action-alerts.html',
  styleUrls: ['./action-alerts.css']
})
export class ActionAlerts implements OnInit {
  analytics: any = {};
  isLoading = true;

  constructor(
    private api: ApiService,
    private router: Router,
    private zone: NgZone,
    private cdr: ChangeDetectorRef,
    private authService: AuthService
  ) {}

  ngOnInit(): void {
    this.fetchAnalytics();
  }

  fetchAnalytics() {
    this.isLoading = true;
    this.api.getDashboardAnalytics().pipe(
      finalize(() => {
        this.isLoading = false;
        this.cdr.detectChanges();
      })
    ).subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.analytics = data;
          this.cdr.detectChanges();
        });
      },
      error: (err: any) => console.error(err)
    });
  }

  get pendingActions(): any[] {
    if (!this.analytics || !this.analytics.pending_actions) {
      return [];
    }
    return this.analytics.pending_actions;
  }

  navigateToDeal(productId: string) {
    if (!productId) return;
    const alert = this.pendingActions.find(a => a.product_id === productId);
    if (!alert) return;
    
    // Determine base route from role
    const userRole = this.authService.getUserRole();
    const basePath = userRole === 'individual' ? '/individual/lead' : '/firm/lead';
    
    if (alert.lead_id) {
       this.router.navigate([basePath, alert.lead_id, 'deal', alert.product_id]);
    } else {
       console.error("Missing lead_id on alert:", alert);
    }
  }
}
