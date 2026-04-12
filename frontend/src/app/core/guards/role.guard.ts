import { inject, PLATFORM_ID } from '@angular/core';
import { Router, CanActivateFn, ActivatedRouteSnapshot } from '@angular/router';
import { AuthService } from '../services/auth.service';
import { isPlatformBrowser } from '@angular/common';

export const roleGuard: CanActivateFn = (route: ActivatedRouteSnapshot) => {
  const authService = inject(AuthService);
  const router = inject(Router);
  const platformId = inject(PLATFORM_ID);

  // Skip on server (SSR) — let the browser decide
  if (!isPlatformBrowser(platformId)) {
    return true;
  }

  const allowedRoles = route.data['roles'] as string[];
  const userRole = authService.getUserRole();

  if (allowedRoles && allowedRoles.includes(userRole)) {
    return true;
  }

  // Redirect to auth if role doesn't match
  router.navigate(['/auth']);
  return false;
};
