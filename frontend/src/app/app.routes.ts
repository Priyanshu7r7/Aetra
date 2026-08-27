import { Routes } from '@angular/router';
import { authGuard } from './core/guards/auth.guard';
import { guestGuard } from './core/guards/guest.guard';
import { roleGuard } from './core/guards/role.guard';

export const routes: Routes = [
  { path: 'auth', canActivate: [guestGuard], loadComponent: () => import('./features/auth/auth.component').then(m => m.AuthComponent) },

  // Landing Page
  { path: '', loadComponent: () => import('./features/landing/landing.component').then(m => m.LandingComponent) },

  // Public Deal Share
  { path: 'share/:token', loadComponent: () => import('./features/deal-share/deal-share.component').then(m => m.DealShareComponent) },
  { path: 'pack/:token', loadComponent: () => import('./features/data-pack/data-pack.component').then(m => m.DataPackComponent) },

  // Smart redirect based on role (Bypasses landing)
  { path: 'redirect', canActivate: [authGuard], loadComponent: () => import('./features/role-redirect/role-redirect.component').then(m => m.RoleRedirectComponent) },

  // Super Admin
  { path: 'admin', canActivate: [authGuard, roleGuard], data: { roles: ['super_admin'] }, loadComponent: () => import('./features/admin-dashboard/admin-dashboard.component').then(m => m.AdminDashboardComponent) },

  // Firm Owner Navigation Layout
  { 
    path: 'firm', 
    canActivate: [authGuard, roleGuard], 
    data: { roles: ['firm_owner'] }, 
    loadComponent: () => import('./shared/components/main-layout/main-layout.component').then(m => m.MainLayoutComponent),
    children: [
      { path: '', loadComponent: () => import('./features/dashboard/dashboard.component').then(m => m.DashboardComponent) },
      { path: 'contacts', loadComponent: () => import('./features/contacts/contacts.component').then(m => m.ContactsComponent) },
      { path: 'profile', loadComponent: () => import('./features/firm-profile/firm-profile.component').then(m => m.FirmProfileComponent) },
      { path: 'alerts', loadComponent: () => import('./features/action-alerts/action-alerts').then(m => m.ActionAlerts) },
      { path: 'team', loadComponent: () => import('./features/team-management/team-management.component').then(m => m.TeamManagementComponent) },
      { path: 'archive', loadComponent: () => import('./features/archive-bin/archive-bin').then(m => m.ArchiveBinComponent) },
      { path: 'shipments', loadComponent: () => import('./features/shipments/pages/shipment-dashboard/shipment-dashboard').then(m => m.ShipmentDashboardComponent) },
      { path: 'lead/:id', data: { roles: ['firm_owner', 'individual'] }, loadComponent: () => import('./features/lead-detail/lead-detail.component').then(m => m.LeadDetailComponent) },
      { path: 'lead/:id/deal/:dealId', data: { roles: ['firm_owner', 'individual'] }, loadComponent: () => import('./features/deal-workspace/deal-workspace.component').then(m => m.DealWorkspaceComponent) },
      { path: 'lead/:id/deal/:dealId/documents', data: { roles: ['firm_owner', 'individual'] }, loadComponent: () => import('./features/deal-workspace/components/document-generator/document-generator.component').then(m => m.DocumentGeneratorComponent) },
      { path: 'lead/:id/deal/:dealId/vault', data: { roles: ['firm_owner', 'individual'] }, loadComponent: () => import('./features/deal-workspace/components/document-vault-page/document-vault-page.component').then(m => m.DocumentVaultPageComponent) }
    ]
  },

  // Individual
  { path: 'individual', canActivate: [authGuard, roleGuard], data: { roles: ['individual'] }, loadComponent: () => import('./features/individual-dashboard/individual-dashboard.component').then(m => m.IndividualDashboardComponent) },
  { path: 'individual/lead/:id', canActivate: [authGuard, roleGuard], data: { roles: ['individual'] }, loadComponent: () => import('./features/lead-detail/lead-detail.component').then(m => m.LeadDetailComponent) },
  { path: 'individual/lead/:id/deal/:dealId', canActivate: [authGuard, roleGuard], data: { roles: ['individual'] }, loadComponent: () => import('./features/deal-workspace/deal-workspace.component').then(m => m.DealWorkspaceComponent) },

  // Manager
  { path: 'manager', canActivate: [authGuard, roleGuard], data: { roles: ['manager'] }, loadComponent: () => import('./features/manager-dashboard/manager-dashboard.component').then(m => m.ManagerDashboardComponent) },

  // Employee
  { path: 'employee', canActivate: [authGuard, roleGuard], data: { roles: ['employee'] }, loadComponent: () => import('./features/employee-dashboard/employee-dashboard.component').then(m => m.EmployeeDashboardComponent) },

  // Academy Document Preview
  { path: 'academy/document/:id', canActivate: [authGuard], loadComponent: () => import('./features/document-preview/document-preview.component').then(m => m.DocumentPreviewComponent) },
];
