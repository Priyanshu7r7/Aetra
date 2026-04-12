import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { AuthService } from '../../core/services/auth.service';
import { Router } from '@angular/router';

@Component({
  selector: 'app-admin-dashboard',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './admin-dashboard.component.html',
  styleUrls: ['./admin-dashboard.component.css']
})
export class AdminDashboardComponent implements OnInit {
  firmOwners: any[] = [];
  filteredOwners: any[] = [];
  loading = true;
  searchTerm = '';
  userName = '';
  userInitial = '';

  // Modal state
  showDeleteModal = false;
  ownerToDelete: any = null;
  deleting = false;

  constructor(
    private http: HttpClient,
    private authService: AuthService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private router: Router
  ) {}

  ngOnInit() {
    const user = this.authService.getCurrentUser();
    if (user) {
      this.userName = user.name || 'Admin';
      this.userInitial = this.userName.charAt(0).toUpperCase();
    }
    this.fetchFirmOwners();
  }

  logout() {
    this.authService.logout();
    this.router.navigate(['/auth']);
  }

  fetchFirmOwners() {
    this.loading = true;
    const headers = new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` });
    this.http.get<any[]>('http://localhost:8080/api/users/firm-owners', { headers }).subscribe({
      next: (data) => {
        this.zone.run(() => {
          try {
            this.firmOwners = data || [];
            this.applyFilter();
          } catch (err) {
            console.error('Error processing firm owners:', err);
          } finally {
            this.loading = false;
            this.cdr.detectChanges();
          }
        });
      },
      error: (err) => {
        console.error('Failed to fetch firm owners:', err);
        this.zone.run(() => {
          this.loading = false;
          this.cdr.detectChanges();
        });
      }
    });
  }

  applyFilter() {
    const term = this.searchTerm?.trim().toLowerCase();
    
    if (!term) {
      this.filteredOwners = [...this.firmOwners];
    } else {
      this.filteredOwners = this.firmOwners.filter(owner => {
        const name = (owner.name || '').toLowerCase();
        const email = (owner.email || '').toLowerCase();
        return name.includes(term) || email.includes(term);
      });
    }
    this.cdr.detectChanges();
  }

  onSearch(event: any) {
    this.searchTerm = event.target.value;
    this.applyFilter();
  }

  confirmDelete(owner: any) {
    this.ownerToDelete = owner;
    this.showDeleteModal = true;
  }

  closeModal() {
    this.showDeleteModal = false;
    this.ownerToDelete = null;
  }

  deleteFirmOwner() {
    if (!this.ownerToDelete) return;
    
    this.deleting = true;
    const headers = new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` });
    // Use .id (mapped from backend JSON) instead of .ID
    const id = this.ownerToDelete.id || this.ownerToDelete.ID;
    
    this.http.delete(`http://localhost:8080/api/users/${id}`, { headers }).subscribe({
      next: () => {
        this.zone.run(() => {
          this.firmOwners = this.firmOwners.filter(o => (o.id || o.ID) !== id);
          this.applyFilter();
          this.deleting = false;
          this.closeModal();
          this.cdr.detectChanges();
        });
      },
      error: (err) => {
        console.error('Delete failed', err);
        this.deleting = false;
        this.cdr.detectChanges();
      }
    });
  }

  toggleStatus(owner: any) {
    // Logic for suspending/activating could go here
    // For now, let's just log it
    console.log('Toggle status for', owner.name);
  }

  getInitial(name: string): string {
    return name ? name.charAt(0).toUpperCase() : '?';
  }

  getTimeSince(dateStr: string): string {
    const date = new Date(dateStr);
    const now = new Date();
    const diffMs = now.getTime() - date.getTime();
    const days = Math.floor(diffMs / (1000 * 60 * 60 * 24));
    if (days === 0) return 'Today';
    if (days === 1) return 'Yesterday';
    return `${days} days ago`;
  }
}
