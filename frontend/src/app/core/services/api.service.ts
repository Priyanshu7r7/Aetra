import { Injectable } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable, throwError } from 'rxjs';
import { catchError, shareReplay, tap } from 'rxjs/operators';
import { Lead } from '../models/lead.interface';
import { LeadNoteCategory, LeadNoteEntry } from '../models/lead-note.interface';
import { LeadProduct, LeadDealsPageResult, LeadMinimalItem, ResolvedDealRef } from '../models/lead-product.interface';
import { ComplianceResult, ComplianceMatrix } from '../models/compliance-rule.interface';
import { DealCosts } from '../models/deal-costs.interface';
import { DealPhaseConfirmation } from '../models/deal-phase-confirmation.interface';
import { AuthService } from './auth.service';

import { DocumentService } from './document.service';
import { DealHealthService } from './deal-health.service';
import { ProductService } from './product.service';
import { DealShareService } from './deal-share.service';

@Injectable({
  providedIn: 'root'
})
export class ApiService {
  public apiUrl = 'http://localhost:8080/api';
  private cachedAuthToken = '';
  private dealRefCache = new Map<string, Observable<ResolvedDealRef>>();
  private firmProfileCache$: Observable<any> | null = null;
  private contactsLeadsSnapshot: Lead[] | null = null;

  constructor(
    private http: HttpClient,
    private authService: AuthService,
    private documentService: DocumentService,
    private dealHealthService: DealHealthService,
    private productService: ProductService,
    private dealShareService: DealShareService
  ) { }

  private getHeaders(): { headers: HttpHeaders } {
    return { headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }) };
  }

  getBaseUrl(): string {
    return this.apiUrl.replace('/api', '');
  }

  getDocumentUrl(filePath: string): string {
    if (!filePath) return '';
    if (filePath.startsWith('http://') || filePath.startsWith('https://')) {
      return encodeURI(filePath);
    }
    const cleanPath = filePath.startsWith('/') ? filePath.substring(1) : filePath;
    return encodeURI(`${this.getBaseUrl()}/${cleanPath}`);
  }

  downloadUploadedFile(filePath: string): Observable<Blob> {
    const url = this.getDocumentUrl(filePath);
    return this.http.get(`${url}?cb=${new Date().getTime()}`, { responseType: 'blob' });
  }

  getPlatformTenants(): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/users/platform-tenants`, this.getHeaders());
  }

  getBuyers(): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/admin/buyers`, this.getHeaders());
  }

  deleteUser(id: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/users/${id}`, this.getHeaders());
  }

  updateUser(id: number, data: { name: string, email: string }): Observable<any> {
    return this.http.put(`${this.apiUrl}/users/${id}`, data, this.getHeaders());
  }

  getLeads(): Observable<Lead[]> {
    return this.http.get<Lead[]>(`${this.apiUrl}/leads`, this.getHeaders());
  }

  getCachedContactsLeads(): Lead[] | null {
    this.syncSessionCaches();
    return this.contactsLeadsSnapshot;
  }

  getContactsLeads(): Observable<Lead[]> {
    this.syncSessionCaches();
    return this.http.get<Lead[]>(`${this.apiUrl}/leads?view=contacts`, this.getHeaders()).pipe(
      tap(leads => {
        this.contactsLeadsSnapshot = leads || [];
      })
    );
  }

  getMinimalLeads(): Observable<LeadMinimalItem[]> {
    return this.http.get<LeadMinimalItem[]>(`${this.apiUrl}/leads?fields=minimal`, this.getHeaders());
  }

  getLead(id: number | string): Observable<Lead> {
    return this.http.get<Lead>(`${this.apiUrl}/leads/${id}`, this.getHeaders());
  }

  getLeadSummary(id: number | string): Observable<Lead> {
    return this.http.get<Lead>(`${this.apiUrl}/leads/${id}?view=summary`, this.getHeaders());
  }

  private syncSessionCaches(): void {
    const token = this.authService.getToken() || '';
    if (token !== this.cachedAuthToken) {
      this.cachedAuthToken = token;
      this.dealRefCache.clear();
      this.firmProfileCache$ = null;
      this.contactsLeadsSnapshot = null;
    }
  }

  invalidateFirmProfileCache(): void {
    this.firmProfileCache$ = null;
  }

  resolveDealRef(dealRef: number | string): Observable<ResolvedDealRef> {
    this.syncSessionCaches();
    const key = String(dealRef).trim();
    const cached = this.dealRefCache.get(key);
    if (cached) return cached;

    const req$ = this.http.get<ResolvedDealRef>(`${this.apiUrl}/leads/deals/${key}/resolve`, this.getHeaders()).pipe(
      shareReplay(1),
      catchError(err => {
        this.dealRefCache.delete(key);
        return throwError(() => err);
      })
    );
    this.dealRefCache.set(key, req$);
    return req$;
  }

  getLeadDealsPage(
    leadId: number | string,
    params: { status?: 'all' | 'running' | 'closed'; q?: string; page?: number; limit?: number }
  ): Observable<LeadDealsPageResult> {
    const query = new URLSearchParams();
    if (params.status) query.set('status', params.status);
    if (params.q && params.q.trim()) query.set('q', params.q.trim());
    query.set('page', String(params.page ?? 1));
    query.set('limit', String(params.limit ?? 8));
    return this.http.get<LeadDealsPageResult>(`${this.apiUrl}/leads/${leadId}/deals?${query.toString()}`, this.getHeaders());
  }

  createLead(data: Partial<Lead>): Observable<Lead> {
    return this.http.post<Lead>(`${this.apiUrl}/leads`, data, this.getHeaders());
  }

  addPlatformHistory(leadId: number, platform: string): Observable<any> {
    return this.http.put(`${this.apiUrl}/leads/${leadId}/platform`, { platform }, this.getHeaders());
  }

  updateLeadStatus(id: number, status: string, reason: string, remarks: string, role: string): Observable<Lead> {
    return this.http.put<Lead>(`${this.apiUrl}/leads/${id}/status`, { status, scam_reason: reason, remarks, lead_role: role }, this.getHeaders());
  }

  addLeadProduct(leadId: number, productDetails: any): Observable<any> {
    return this.productService.addLeadProduct(leadId, productDetails);
  }

  updateLeadProduct(productId: number, productDetails: any): Observable<any> {
    return this.productService.updateLeadProduct(productId, productDetails);
  }

  getProductShipments(leadId: number, productId: number): Observable<any[]> {
    return this.productService.getProductShipments(leadId, productId);
  }

  createProductShipment(leadId: number, productId: number, shipment: any): Observable<any> {
    return this.productService.createProductShipment(leadId, productId, shipment);
  }

  updateProductShipment(leadId: number, productId: number, shipmentId: number, data: any): Observable<any> {
    return this.productService.updateProductShipment(leadId, productId, shipmentId, data);
  }

  deleteProductShipment(leadId: number, productId: number, shipmentId: number): Observable<any> {
    return this.productService.deleteProductShipment(leadId, productId, shipmentId);
  }

  copyShipmentDetails(sourceProductId: number, targetProductId: number): Observable<any> {
    return this.productService.copyShipmentDetails(sourceProductId, targetProductId);
  }

  duplicateDeal(productId: number, targetLeadId: number): Observable<LeadProduct> {
    return this.productService.duplicateDeal(productId, targetLeadId);
  }

  removeLeadProduct(productId: number, reason?: string): Observable<any> {
    return this.productService.removeLeadProduct(productId, reason);
  }

  permanentDeleteLeadProduct(productId: number): Observable<any> {
    return this.productService.permanentDeleteLeadProduct(productId);
  }

  getDeletedLeads(): Observable<Lead[]> {
    return this.http.get<Lead[]>(`${this.apiUrl}/leads/deleted`, this.getHeaders());
  }

  bulkDeleteLeads(ids: number[], reason?: string): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/bulk-delete`, { ids, reason: reason || '' }, this.getHeaders());
  }

  restoreLead(id: number): Observable<any> {
    return this.http.put(`${this.apiUrl}/leads/${id}/restore`, {}, this.getHeaders());
  }

  restoreProduct(id: number): Observable<any> {
    return this.productService.restoreProduct(id);
  }

  getArchivedItems(): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/archive`, this.getHeaders());
  }

  permanentDeleteLead(id: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/${id}/permanent`, this.getHeaders());
  }

  emptyRecycleBin(): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/deleted`, this.getHeaders());
  }

  restoreAllLeads(): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/restore-all`, {}, this.getHeaders());
  }

  updateLead(id: number, lead: Partial<Lead>): Observable<Lead> {
    return this.http.put<Lead>(`${this.apiUrl}/leads/${id}`, lead, this.getHeaders());
  }

  getDealShipments(leadId: number, productId: number): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/leads/${leadId}/products/${productId}/shipments`, this.getHeaders());
  }

  updateProductStage(productId: number, stage: number): Observable<any> {
    return this.productService.updateProductStage(productId, stage);
  }

  updatePaymentMethod(productId: number, method: string): Observable<any> {
    return this.productService.updatePaymentMethod(productId, method);
  }

  updateProductRFQ(productId: number, data: { quantity: string, quality: string, duration: string }): Observable<any> {
    return this.productService.updateProductRFQ(productId, data);
  }

  uploadProductDocument(productId: number, formData: FormData): Observable<any> {
    return this.documentService.uploadProductDocument(productId, formData);
  }

  getVaultDocuments(productId: number): Observable<any> {
    return this.documentService.getVaultDocuments(productId);
  }

  getProductComplianceRules(productId: number): Observable<any> {
    return this.productService.getProductComplianceRules(productId);
  }

  verifyDocument(docId: number): Observable<any> {
    return this.documentService.verifyDocument(docId);
  }

  verifyDocumentAI(docId: number): Observable<any> {
    return this.documentService.verifyDocumentAI(docId);
  }

  overrideDocumentAI(docId: number, justification: string): Observable<any> {
    return this.documentService.overrideDocumentAI(docId, justification);
  }

  bulkDownloadDocuments(productId: number): Observable<Blob> {
    return this.documentService.bulkDownloadDocuments(productId);
  }

  deleteProductDocument(productId: number, stage: number): Observable<any> {
    return this.documentService.deleteProductDocument(productId, stage);
  }

  // Deal Activity endpoints (per product)
  addDealActivity(productId: number, data: any): Observable<any> {
    return this.productService.addDealActivity(productId, data);
  }

  getDealActivities(productId: number): Observable<any[]> {
    return this.productService.getDealActivities(productId);
  }

  deleteDealActivity(activityId: number): Observable<any> {
    return this.productService.deleteDealActivity(activityId);
  }

  // ── Firm Profile ──────────────────────────────────────────
  getFirmProfile(forceRefresh = false): Observable<any> {
    this.syncSessionCaches();
    if (forceRefresh || !this.firmProfileCache$) {
      this.firmProfileCache$ = this.http.get(`${this.apiUrl}/firm/profile`, this.getHeaders()).pipe(
        shareReplay(1),
        catchError(err => {
          this.firmProfileCache$ = null;
          return throwError(() => err);
        })
      );
    }
    return this.firmProfileCache$;
  }

  saveFirmProfile(data: any): Observable<any> {
    return this.http.put(`${this.apiUrl}/firm/profile`, data, this.getHeaders()).pipe(
      tap(() => this.invalidateFirmProfileCache())
    );
  }

  uploadFirmStamp(formData: FormData): Observable<any> {
    return this.http.post(`${this.apiUrl}/firm/profile/stamp`, formData, this.getHeaders()).pipe(
      tap(() => this.invalidateFirmProfileCache())
    );
  }

  uploadFirmSignature(formData: FormData): Observable<any> {
    return this.http.post(`${this.apiUrl}/firm/profile/signature`, formData, this.getHeaders()).pipe(
      tap(() => this.invalidateFirmProfileCache())
    );
  }

  uploadFirmLogo(formData: FormData): Observable<any> {
    return this.http.post(`${this.apiUrl}/firm/profile/logo`, formData, this.getHeaders()).pipe(
      tap(() => this.invalidateFirmProfileCache())
    );
  }

  // ── Document Generation ───────────────────────────────────
  generateDocument(productId: number, docType: string, extraData?: any): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${productId}/generate/${docType}`, extraData || {}, this.getHeaders());
  }

  getDocumentReadiness(productId: number, docType: string, shipmentId?: number | null): Observable<any> {
    return this.dealHealthService.getDocumentReadiness(productId, docType, shipmentId);
  }

  getGeneratedDocs(productId: number): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/leads/products/${productId}/generated`, this.getHeaders());
  }

  getGeneratedDoc(docId: number): Observable<any> {
    return this.http.get(`${this.apiUrl}/leads/products/generated/${docId}`, this.getHeaders());
  }

  getGeneratedDocumentVersions(docId: number): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/leads/products/generated/${docId}/versions`, this.getHeaders());
  }

  deleteGeneratedDoc(docId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/products/generated/${docId}`, this.getHeaders());
  }

  updateGeneratedDocData(docId: number, fields: Record<string, any>): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/products/generated/${docId}/data`, { fields }, this.getHeaders());
  }

  finalizeDocument(docId: number): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/products/generated/${docId}/finalize`, {}, this.getHeaders());
  }

  sendGeneratedDocument(docId: number, payload: any): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/generated/${docId}/send`, payload, this.getHeaders());
  }

  downloadPDF(docId: number): Observable<Blob> {
    return this.http.get(`${this.apiUrl}/leads/products/generated/${docId}/pdf`, {
      headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }),
      responseType: 'blob'
    });
  }

  // ── Product Recovery ──────────────────────────────────────
  getDeletedLeadProducts(leadId: number): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/leads/${leadId}/products/deleted`, this.getHeaders());
  }

  restoreLeadProduct(productId: number): Observable<any> {
    return this.productService.restoreProduct(productId);
  }

  restoreAllLeadProducts(leadId: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/${leadId}/products/restore-all`, {}, this.getHeaders());
  }

  deleteAllLeadProducts(leadId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/${leadId}/products/deleted`, this.getHeaders());
  }

  // ── Analytics ─────────────────────────────────────────────
  getDashboardAnalytics(ownerId?: string, period?: string, month?: string): Observable<any> {
    const params: string[] = [];
    if (ownerId) params.push(`owner_id=${encodeURIComponent(ownerId)}`);
    if (period && period !== 'all') params.push(`period=${encodeURIComponent(period)}`);
    if (period === 'month' && month) params.push(`month=${encodeURIComponent(month)}`);
    const qs = params.length ? `?${params.join('&')}` : '';
    return this.http.get<any>(`${this.apiUrl}/analytics/dashboard${qs}`, this.getHeaders());
  }

  getRecentTeamActivity(opts?: {
    category?: string;
    actorUserId?: string;
    beforeTs?: string;
    beforeId?: number;
    limit?: number;
  }): Observable<any> {
    const params: string[] = [];
    if (opts?.category && opts.category !== 'all') params.push(`category=${encodeURIComponent(opts.category)}`);
    if (opts?.actorUserId) params.push(`actor_user_id=${encodeURIComponent(opts.actorUserId)}`);
    if (opts?.beforeTs && opts?.beforeId) {
      params.push(`before_ts=${encodeURIComponent(opts.beforeTs)}`);
      params.push(`before_id=${opts.beforeId}`);
    }
    if (opts?.limit) params.push(`limit=${opts.limit}`);
    const qs = params.length ? `?${params.join('&')}` : '';
    return this.http.get<any>(`${this.apiUrl}/analytics/activity${qs}`, this.getHeaders());
  }

  getAnalyticsDeals(opts: {
    scope: 'closed' | 'open';
    period?: string;
    month?: string;
    ownerId?: string;
    q?: string;
    sort?: string;
    page?: number;
    limit?: number;
  }): Observable<any> {
    const params: string[] = [`scope=${encodeURIComponent(opts.scope)}`];
    if (opts.period && opts.period !== 'all') params.push(`period=${encodeURIComponent(opts.period)}`);
    if (opts.period === 'month' && opts.month) params.push(`month=${encodeURIComponent(opts.month)}`);
    if (opts.ownerId) params.push(`owner_id=${encodeURIComponent(opts.ownerId)}`);
    if (opts.q?.trim()) params.push(`q=${encodeURIComponent(opts.q.trim())}`);
    if (opts.sort) params.push(`sort=${encodeURIComponent(opts.sort)}`);
    if (opts.page) params.push(`page=${opts.page}`);
    if (opts.limit) params.push(`limit=${opts.limit}`);
    return this.http.get<any>(`${this.apiUrl}/analytics/deals?${params.join('&')}`, this.getHeaders());
  }

  exportDealsCSV(ownerId?: string, period?: string, month?: string): Observable<Blob> {
    const params: string[] = [];
    if (ownerId) params.push(`owner_id=${encodeURIComponent(ownerId)}`);
    if (period && period !== 'all') params.push(`period=${encodeURIComponent(period)}`);
    if (period === 'month' && month) params.push(`month=${encodeURIComponent(month)}`);
    const qs = params.length ? `?${params.join('&')}` : '';
    return this.http.get(`${this.apiUrl}/analytics/export${qs}`, {
      headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }),
      responseType: 'blob'
    });
  }

  exportDealDiary(productId: number): Observable<Blob> {
    return this.http.get(`${this.apiUrl}/leads/products/${productId}/diary`, {
      headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }),
      responseType: 'blob'
    });
  }

  generateShareToken(productId: number): Observable<{ token: string }> {
    return this.dealShareService.generateShareToken(productId);
  }

  generateDataPackToken(productId: number): Observable<{ token: string }> {
    return this.dealShareService.generateDataPackToken(productId);
  }

  getSharedDeal(token: string): Observable<any> {
    return this.dealShareService.getSharedDeal(token);
  }

  acknowledgeSharedDeal(token: string): Observable<any> {
    return this.dealShareService.acknowledgeSharedDeal(token);
  }

  getDataPack(token: string): Observable<any> {
    return this.dealShareService.getDataPack(token);
  }

  getDealComplianceStatus(dealId: number): Observable<any> {
    return this.productService.getDealComplianceStatus(dealId);
  }

  getComplianceCertificatePdf(dealId: number): Observable<Blob> {
    return this.productService.getComplianceCertificatePdf(dealId);
  }

  runManualScreening(dealId: number, entityType?: string): Observable<any> {
    return this.productService.runManualScreening(dealId, entityType);
  }

  createComplianceOverride(payload: any): Observable<any> {
    return this.productService.createComplianceOverride(payload);
  }

  updateLeadNotes(leadId: number, notes: string): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/${leadId}/notes`, { notes }, this.getHeaders());
  }

  getBuyerNotes(leadId: number): Observable<LeadNoteEntry[]> {
    return this.http.get<LeadNoteEntry[]>(`${this.apiUrl}/leads/${leadId}/notes`, this.getHeaders());
  }

  createBuyerNote(
    leadId: number,
    payload: { category: LeadNoteCategory; body: string; is_pinned: boolean }
  ): Observable<LeadNoteEntry> {
    return this.http.post<LeadNoteEntry>(`${this.apiUrl}/leads/${leadId}/notes`, payload, this.getHeaders());
  }

  updateBuyerNote(
    noteId: number,
    payload: { category?: LeadNoteCategory; body?: string; is_pinned?: boolean; version: number }
  ): Observable<LeadNoteEntry> {
    return this.http.patch<LeadNoteEntry>(`${this.apiUrl}/leads/buyer-notes/${noteId}`, payload, this.getHeaders());
  }

  deleteBuyerNote(noteId: number): Observable<void> {
    return this.http.delete<void>(`${this.apiUrl}/leads/buyer-notes/${noteId}`, this.getHeaders());
  }

  updateProductNotes(productId: number, notes: string): Observable<any> {
    return this.productService.updateProductNotes(productId, notes);
  }

  getComplianceRule(originCountry: string, destinationCountry: string): Observable<ComplianceResult> {
    return this.http.get<ComplianceResult>(`${this.apiUrl}/compliance/rules?origin_country=${originCountry}&destination_country=${destinationCountry}`, this.getHeaders());
  }

  getDealComplianceMatrix(dealId: number): Observable<ComplianceMatrix> {
    return this.http.get<ComplianceMatrix>(`${this.apiUrl}/leads/products/${dealId}/compliance-matrix`, this.getHeaders());
  }

  getProductSchema(hsCode: string, destination?: string, origin?: string, dispatch?: string): Observable<any> {
    let url = `${this.apiUrl}/products/schema?hs_code=${hsCode}`;
    if (destination) {
      url += `&destination=${encodeURIComponent(destination)}`;
    }
    if (origin) {
      url += `&origin=${encodeURIComponent(origin)}`;
    }
    if (dispatch) {
      url += `&dispatch=${encodeURIComponent(dispatch)}`;
    }
    return this.http.get<any>(url, this.getHeaders());
  }

  getProductSectorLicenses(country?: string): Observable<any> {
    const q = country ? `?country=${encodeURIComponent(country)}` : '';
    return this.http.get<any>(`${this.apiUrl}/products/sector-licenses${q}`, this.getHeaders());
  }

  getLcCompliance(productId: number): Observable<any> {
    return this.productService.getLcCompliance(productId);
  }

  updateLcCompliance(productId: number, data: any): Observable<any> {
    return this.productService.updateLcCompliance(productId, data);
  }

  getProductHealth(id: number): Observable<any> {
    return this.dealHealthService.getProductHealth(id);
  }

  getDealCosts(productId: number): Observable<DealCosts> {
    return this.productService.getDealCosts(productId);
  }

  updateDealCosts(productId: number, costs: DealCosts): Observable<DealCosts> {
    return this.productService.updateDealCosts(productId, costs);
  }

  getDealConfirmations(productId: number): Observable<DealPhaseConfirmation[]> {
    return this.http.get<DealPhaseConfirmation[]>(`${this.apiUrl}/leads/products/${productId}/confirmations`, this.getHeaders());
  }

  saveDealConfirmation(productId: number, phaseNumber: number, key: string): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${productId}/confirmations`, { phase_number: phaseNumber, confirmation_key: key }, this.getHeaders());
  }

  deleteDealConfirmation(productId: number, key: string): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/products/${productId}/confirmations/${key}`, this.getHeaders());
  }

  // ── India Compliance (IN firms only — backend enforces 403 for others) ───
  markPaymentReceived(productId: number): Observable<any> {
    return this.productService.markPaymentReceived(productId);
  }

  updateExportDeclarationStatus(productId: number, status: string): Observable<any> {
    return this.productService.updateExportDeclarationStatus(productId, status);
  }

  getExportDeclarations(): Observable<any> {
    return this.productService.getExportDeclarations();
  }

  // ── System Configuration ───
  getSystemConfig(): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/system/config`, this.getHeaders());
  }

  // ── Global Compliance Admin ───
  getPendingComplianceUpdates(): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/admin/compliance/pending`, this.getHeaders());
  }

  approveComplianceUpdate(id: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/admin/compliance/approve/${id}`, {}, this.getHeaders());
  }

  triggerScraper(): Observable<any> {
    return this.http.post(`${this.apiUrl}/admin/scraper/run`, {}, this.getHeaders());
  }

  generateBaselines(): Observable<any> {
    return this.http.post(`${this.apiUrl}/admin/baselines/generate`, {}, this.getHeaders());
  }

  // ── Live Exchange Rates ───
  getLiveExchangeRate(baseCurrency: string): Observable<any> {
    return this.http.get<any>(`https://open.er-api.com/v6/latest/${baseCurrency}`);
  }

  acknowledgeRedFlag(dealId: number, patternCode: string, note: string): Observable<any> {
    return this.http.post<any>(
      `${this.apiUrl}/compliance/deal/${dealId}/red-flag/acknowledge`,
      { pattern_code: patternCode, note },
      this.getHeaders()
    );
  }

  getLeadComplianceStatus(leadId: number): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/compliance/lead/${leadId}/status`, this.getHeaders());
  }

  screenLeadBuyer(leadId: number): Observable<any> {
    return this.http.post<any>(`${this.apiUrl}/compliance/lead/${leadId}/screen`, {}, this.getHeaders());
  }

  refreshLeadOSINT(leadId: number): Observable<any> {
    return this.http.post<any>(`${this.apiUrl}/compliance/lead/${leadId}/osint/refresh`, {}, this.getHeaders());
  }

  getLeadKYB(leadId: number): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/compliance/lead/${leadId}/kyb`, this.getHeaders());
  }

  getLeadComplianceHistory(leadId: number): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/compliance/lead/${leadId}/history`, this.getHeaders());
  }

  uploadKybDocument(leadId: number, docType: string, file: File, notes = '', expiresAt = ''): Observable<any> {
    const formData = new FormData();
    formData.append('document', file);
    formData.append('doc_type', docType);
    if (notes) formData.append('notes', notes);
    if (expiresAt) formData.append('expires_at', expiresAt);
    return this.http.post<any>(`${this.apiUrl}/compliance/lead/${leadId}/kyb/documents`, formData, this.getHeaders());
  }

  verifyKybDocument(docId: number, verified = true, notes = ''): Observable<any> {
    return this.http.post<any>(
      `${this.apiUrl}/compliance/lead/kyb/documents/${docId}/verify`,
      { verified, notes },
      this.getHeaders()
    );
  }

  deleteKybDocument(docId: number): Observable<any> {
    return this.http.delete<any>(`${this.apiUrl}/compliance/lead/kyb/documents/${docId}`, this.getHeaders());
  }

  downloadKybDocumentBlob(docId: number): Observable<Blob> {
    return this.http.get(`${this.apiUrl}/compliance/lead/kyb/documents/${docId}/download`, {
      ...this.getHeaders(),
      responseType: 'blob',
    });
  }
}
