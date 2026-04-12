import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { AuthService } from '../../core/services/auth.service';

@Component({
  selector: 'app-team-management',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './team-management.component.html',
  styleUrl: './team-management.component.css'
})
export class TeamManagementComponent implements OnInit {
  team: any[] = [];
  showTeamModal = false;
  newTeamMember = { name: '', email: '', password: '' };
  isCreatingMember = false;
  teamError = '';

  constructor(
    private http: HttpClient,
    private authService: AuthService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone
  ) {}

  ngOnInit() {
    this.fetchTeam();
  }

  private getAuthHeaders(): HttpHeaders {
    return new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` });
  }

  fetchTeam() {
    this.http.get<any[]>('http://localhost:8080/api/users/my-team', { headers: this.getAuthHeaders() }).subscribe({
      next: (data) => {
        this.zone.run(() => {
          this.team = data;
          this.cdr.detectChanges();
        });
      },
      error: () => {}
    });
  }

  openTeamModal() {
    this.showTeamModal = true;
    this.teamError = '';
    this.newTeamMember = { name: '', email: '', password: '' };
  }

  closeTeamModal() {
    this.showTeamModal = false;
  }

  createManager() {
    if (!this.newTeamMember.name || !this.newTeamMember.email || !this.newTeamMember.password) return;
    this.isCreatingMember = true;
    this.teamError = '';

    this.http.post('http://localhost:8080/api/users', this.newTeamMember, { headers: this.getAuthHeaders() }).subscribe({
      next: () => {
        this.fetchTeam();
        this.closeTeamModal();
        this.isCreatingMember = false;
      },
      error: (err) => {
        this.teamError = err.error?.error || 'Failed to create manager.';
        this.isCreatingMember = false;
      }
    });
  }

  getTeamInitial(name: string): string {
    return name ? name.charAt(0).toUpperCase() : '?';
  }
}
