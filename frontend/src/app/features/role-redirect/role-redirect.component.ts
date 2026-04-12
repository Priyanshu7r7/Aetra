import { Component, OnInit, Inject, PLATFORM_ID } from '@angular/core';
import { Router } from '@angular/router';
import { AuthService } from '../../core/services/auth.service';
import { isPlatformBrowser } from '@angular/common';

@Component({
  selector: 'app-role-redirect',
  standalone: true,
  template: '<div style="display:flex;align-items:center;justify-content:center;height:80vh;color:var(--text-tertiary);">Redirecting...</div>'
})
export class RoleRedirectComponent implements OnInit {
  constructor(
    private authService: AuthService,
    private router: Router,
    @Inject(PLATFORM_ID) private platformId: Object
  ) {}

  ngOnInit() {
    if (!isPlatformBrowser(this.platformId)) return;

    const role = this.authService.getUserRole();
    switch (role) {
      case 'super_admin':
        this.router.navigate(['/admin']);
        break;
      case 'firm_owner':
        this.router.navigate(['/firm']);
        break;
      case 'manager':
        this.router.navigate(['/manager']);
        break;
      case 'employee':
        this.router.navigate(['/employee']);
        break;
      case 'individual':
        this.router.navigate(['/individual']);
        break;
      default:
        this.router.navigate(['/auth']);
    }
  }
}
