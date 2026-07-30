import { RenderMode, ServerRoute } from '@angular/ssr';

export const serverRoutes: ServerRoute[] = [
  {
    path: 'auth',
    renderMode: RenderMode.Client,
  },
  {
    path: 'firm/lead/:id',
    renderMode: RenderMode.Client,
  },
  {
    path: 'firm/lead/:id/deal/:dealId',
    renderMode: RenderMode.Client,
  },
  {
    path: 'firm/lead/:id/deal/:dealId/documents',
    renderMode: RenderMode.Client,
  },
  {
    path: 'firm/lead/:id/deal/:dealId/vault',
    renderMode: RenderMode.Client,
  },
  {
    path: 'admin',
    renderMode: RenderMode.Client,
  },
  {
    path: 'firm',
    renderMode: RenderMode.Client,
  },
  {
    path: 'firm/profile',
    renderMode: RenderMode.Client,
  },
  {
    path: 'firm/team',
    renderMode: RenderMode.Client,
  },
  {
    path: 'manager',
    renderMode: RenderMode.Client,
  },
  {
    path: 'employee',
    renderMode: RenderMode.Client,
  },
  {
    path: 'individual',
    renderMode: RenderMode.Client,
  },
  {
    path: 'individual/lead/:id',
    renderMode: RenderMode.Client,
  },
  {
    path: 'individual/lead/:id/deal/:dealId',
    renderMode: RenderMode.Client,
  },
  {
    path: 'academy/document/:id',
    renderMode: RenderMode.Client,
  },
  {
    path: 'share/:token',
    renderMode: RenderMode.Client,
  },
  {
    path: 'pack/:token',
    renderMode: RenderMode.Client,
  },
  {
    path: '**',
    renderMode: RenderMode.Prerender,
  },
];
