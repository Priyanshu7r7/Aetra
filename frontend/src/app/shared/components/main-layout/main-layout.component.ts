import { Component, OnInit } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterModule, Router } from '@angular/router';
import { AuthService } from '../../../core/services/auth.service';

@Component({
  selector: 'app-main-layout',
  standalone: true,
  imports: [CommonModule, RouterModule],
  templateUrl: './main-layout.component.html',
  styleUrls: ['./main-layout.component.css']
})
export class MainLayoutComponent implements OnInit {
  userName = '';
  userInitial = '';
  userRole = '';
  sidebarOpen = true;

  constructor(private authService: AuthService, private router: Router) {}

  ngOnInit() {
    // Check screen size for initial state
    if (typeof window !== 'undefined' && window.innerWidth < 1024) {
      this.sidebarOpen = false;
    }

    const user = this.authService.getCurrentUser();
    if (user) {
      this.userName = user.name || 'User';
      this.userRole = (user.role || '').replace('_', ' ').replace(/\b\w/g, (l: string) => l.toUpperCase());
      this.userInitial = this.userName.charAt(0).toUpperCase();
    }
  }

  toggleSidebar() {
    this.sidebarOpen = !this.sidebarOpen;
  }

  logout() {
    this.authService.logout();
    this.router.navigate(['/auth']);
  }
}
