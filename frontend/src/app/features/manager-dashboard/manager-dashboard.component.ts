import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { AuthService } from '../../core/services/auth.service';
import { NotificationBellComponent } from '../../shared/components/notification-bell/notification-bell.component';
import { ComplianceDotComponent } from '../../shared/components/compliance-dot/compliance-dot.component';

@Component({
  selector: 'app-manager-dashboard',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, NotificationBellComponent, ComplianceDotComponent],
  templateUrl: './manager-dashboard.component.html',
  styleUrls: ['./manager-dashboard.component.css']
})
export class ManagerDashboardComponent implements OnInit {
  team: any[] = [];
  leads: any[] = [];
  showCreateModal = false;
  newUser = { name: '', email: '', password: '' };
  isSaving = false;
  errorMessage = '';

  private apiUrl = 'http://localhost:8080/api';

  constructor(
    private http: HttpClient, 
    private authService: AuthService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone
  ) {}

  ngOnInit() {
    this.fetchTeam();
    this.fetchLeads();
  }

  private getHeaders(): HttpHeaders {
    return new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` });
  }

  fetchTeam() {
    this.http.get<any[]>(`${this.apiUrl}/users/my-team`, { headers: this.getHeaders() }).subscribe({
      next: (data) => {
        this.zone.run(() => {
          this.team = data;
          this.cdr.detectChanges();
        });
      },
      error: () => {}
    });
  }

  fetchLeads() {
    this.http.get<any[]>(`${this.apiUrl}/leads`, { headers: this.getHeaders() }).subscribe({
      next: (data) => {
        this.zone.run(() => {
          this.leads = data;
          this.cdr.detectChanges();
        });
      },
      error: () => {}
    });
  }

  openCreateModal() {
    this.showCreateModal = true;
    this.errorMessage = '';
    this.newUser = { name: '', email: '', password: '' };
  }

  closeCreateModal() {
    this.showCreateModal = false;
  }

  createEmployee() {
    if (!this.newUser.name || !this.newUser.email || !this.newUser.password) return;
    this.isSaving = true;
    this.errorMessage = '';

    this.http.post(`${this.apiUrl}/users`, this.newUser, { headers: this.getHeaders() }).subscribe({
      next: () => {
        this.fetchTeam();
        this.closeCreateModal();
        this.isSaving = false;
      },
      error: (err) => {
        this.errorMessage = err.error?.error || 'Failed to create employee.';
        this.isSaving = false;
      }
    });
  }

  getInitial(name: string): string {
    return name ? name.charAt(0).toUpperCase() : '?';
  }
}
