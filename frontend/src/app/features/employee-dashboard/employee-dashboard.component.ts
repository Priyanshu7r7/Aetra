import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterModule } from '@angular/router';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { AuthService } from '../../core/services/auth.service';
import { NotificationBellComponent } from '../../shared/components/notification-bell/notification-bell.component';
import { ComplianceDotComponent } from '../../shared/components/compliance-dot/compliance-dot.component';

@Component({
  selector: 'app-employee-dashboard',
  standalone: true,
  imports: [CommonModule, RouterModule, NotificationBellComponent, ComplianceDotComponent],
  templateUrl: './employee-dashboard.component.html',
  styleUrls: ['./employee-dashboard.component.css']
})
export class EmployeeDashboardComponent implements OnInit {
  leads: any[] = [];
  loading = true;
  userName = '';

  private apiUrl = 'http://localhost:8080/api';

  constructor(
    private http: HttpClient, 
    private authService: AuthService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone
  ) {}

  ngOnInit() {
    this.userName = this.authService.getCurrentUser()?.name || 'Employee';
    this.fetchLeads();
  }

  private getHeaders(): HttpHeaders {
    return new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` });
  }

  fetchLeads() {
    this.loading = true;
    this.http.get<any[]>(`${this.apiUrl}/leads`, { headers: this.getHeaders() }).subscribe({
      next: (data) => {
        this.zone.run(() => {
          this.leads = data;
          this.loading = false;
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.zone.run(() => {
          this.loading = false;
          this.cdr.detectChanges();
        });
      }
    });
  }
}
