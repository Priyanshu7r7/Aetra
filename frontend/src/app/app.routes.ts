import { Routes } from '@angular/router';

export const routes: Routes = [
  { path: '', loadComponent: () => import('./features/dashboard/dashboard.component').then(m => m.DashboardComponent) },
  { path: 'lead/:id', loadComponent: () => import('./features/lead-detail/lead-detail.component').then(m => m.LeadDetailComponent) },
];
