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
  { path: 'share-auth', loadComponent: () => import('./features/buyer-auth/buyer-auth').then(m => m.BuyerAuthComponent) },
  { path: 'pack/:token', loadComponent: () => import('./features/data-pack/data-pack.component').then(m => m.DataPackComponent) },

  // Smart redirect based on role (Bypasses landing)
  { path: 'redirect', canActivate: [authGuard], loadComponent: () => import('./features/role-redirect/role-redirect.component').then(m => m.RoleRedirectComponent) },

  // Super Admin
  { path: 'admin', canActivate: [authGuard, roleGuard], data: { roles: ['super_admin'] }, loadComponent: () => import('./features/admin-dashboard/admin-dashboard.component').then(m => m.AdminDashboardComponent) },

  // Shared Modern Navigation Layout (firm_owner, individual, manager, employee)
  {
    path: 'firm',
    canActivate: [authGuard, roleGuard],
    data: { roles: ['firm_owner', 'individual', 'manager', 'employee'] },
    loadComponent: () => import('./shared/components/main-layout/main-layout.component').then(m => m.MainLayoutComponent),
    children: [
      { path: '', loadComponent: () => import('./features/dashboard/dashboard.component').then(m => m.DashboardComponent) },
      { path: 'contacts', loadComponent: () => import('./features/contacts/contacts.component').then(m => m.ContactsComponent) },
      { path: 'profile', canActivate: [roleGuard], data: { roles: ['firm_owner', 'individual'] }, loadComponent: () => import('./features/firm-profile/firm-profile.component').then(m => m.FirmProfileComponent) },
      { path: 'action-centre', loadComponent: () => import('./features/action-centre/action-centre.component').then(m => m.ActionCentreComponent) },
      { path: 'alerts', redirectTo: 'action-centre', pathMatch: 'full' },
      { path: 'approvals', loadComponent: () => import('./features/approval-inbox/approval-inbox.component').then(m => m.ApprovalInboxComponent) },
      { path: 'team', canActivate: [roleGuard], data: { roles: ['firm_owner', 'manager'] }, loadComponent: () => import('./features/team-management/team-management.component').then(m => m.TeamManagementComponent) },
      { path: 'archive', canActivate: [roleGuard], data: { roles: ['firm_owner', 'individual', 'manager'] }, loadComponent: () => import('./features/archive-bin/archive-bin').then(m => m.ArchiveBinComponent) },
      { path: 'shipments', loadComponent: () => import('./features/shipments/pages/shipment-dashboard/shipment-dashboard').then(m => m.ShipmentDashboardComponent) },
      { path: 'lead/:id', data: { roles: ['firm_owner', 'individual', 'manager', 'employee'] }, loadComponent: () => import('./features/lead-detail/lead-detail.component').then(m => m.LeadDetailComponent) },
      { path: 'lead/:id/deal/:dealId', data: { roles: ['firm_owner', 'individual', 'manager', 'employee'] }, loadComponent: () => import('./features/deal-workspace/deal-workspace.component').then(m => m.DealWorkspaceComponent) },
      { path: 'lead/:id/deal/:dealId/documents', data: { roles: ['firm_owner', 'individual', 'manager', 'employee'] }, loadComponent: () => import('./features/deal-workspace/components/document-generator/document-generator.component').then(m => m.DocumentGeneratorComponent) },
      { path: 'lead/:id/deal/:dealId/vault', data: { roles: ['firm_owner', 'individual', 'manager', 'employee'] }, loadComponent: () => import('./features/deal-workspace/components/document-vault-page/document-vault-page.component').then(m => m.DocumentVaultPageComponent) }
    ]
  },

  // Legacy role URLs redirect to the unified modern workspace
  { path: 'individual', redirectTo: '/firm', pathMatch: 'full' },
  { path: 'individual/lead/:id', redirectTo: '/firm/lead/:id', pathMatch: 'full' },
  { path: 'individual/lead/:id/deal/:dealId', redirectTo: '/firm/lead/:id/deal/:dealId', pathMatch: 'full' },
  { path: 'manager', redirectTo: '/firm', pathMatch: 'full' },
  { path: 'employee', redirectTo: '/firm', pathMatch: 'full' },

  // Academy Document Preview
  { path: 'academy/document/:id', canActivate: [authGuard], loadComponent: () => import('./features/document-preview/document-preview.component').then(m => m.DocumentPreviewComponent) },
];
