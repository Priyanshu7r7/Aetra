import { Injectable } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable } from 'rxjs';
import { Lead } from '../models/lead.interface';
import { LeadProduct } from '../models/lead-product.interface';
import { ComplianceResult } from '../models/compliance-rule.interface';
import { DealCosts } from '../models/deal-costs.interface';
import { DealPhaseConfirmation } from '../models/deal-phase-confirmation.interface';
import { AuthService } from './auth.service';

@Injectable({
  providedIn: 'root'
})
export class ApiService {
  private apiUrl = 'http://localhost:8080/api';

  constructor(private http: HttpClient, private authService: AuthService) {}

  private getHeaders(): { headers: HttpHeaders } {
    return { headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }) };
  }

  getBaseUrl(): string {
    return this.apiUrl.replace('/api', '');
  }

  getPlatformTenants(): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/users/platform-tenants`, this.getHeaders());
  }

  deleteUser(id: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/users/${id}`, this.getHeaders());
  }

  updateUser(id: number, data: {name: string, email: string}): Observable<any> {
    return this.http.put(`${this.apiUrl}/users/${id}`, data, this.getHeaders());
  }

  getLeads(): Observable<Lead[]> {
    return this.http.get<Lead[]>(`${this.apiUrl}/leads`, this.getHeaders());
  }

  getLead(id: number): Observable<Lead> {
    return this.http.get<Lead>(`${this.apiUrl}/leads/${id}`, this.getHeaders());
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
    return this.http.post(`${this.apiUrl}/leads/${leadId}/products`, productDetails, this.getHeaders());
  }

  updateLeadProduct(productId: number, productDetails: any): Observable<any> {
    return this.http.put(`${this.apiUrl}/leads/products/${productId}`, productDetails, this.getHeaders());
  }

  copyShipmentDetails(sourceProductId: number, targetProductId: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${sourceProductId}/copy-shipment-to/${targetProductId}`, {}, this.getHeaders());
  }

  duplicateDeal(productId: number, targetLeadId: number): Observable<LeadProduct> {
    return this.http.post<LeadProduct>(`${this.apiUrl}/leads/products/${productId}/duplicate`, { lead_id: targetLeadId }, this.getHeaders());
  }

  removeLeadProduct(productId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/products/${productId}`, this.getHeaders());
  }

  permanentDeleteLeadProduct(productId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/products/${productId}/permanent`, this.getHeaders());
  }

  getDeletedLeads(): Observable<Lead[]> {
    return this.http.get<Lead[]>(`${this.apiUrl}/leads/deleted`, this.getHeaders());
  }

  bulkDeleteLeads(ids: number[]): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/bulk-delete`, { ids }, this.getHeaders());
  }

  restoreLead(id: number): Observable<any> {
    return this.http.put(`${this.apiUrl}/leads/${id}/restore`, {}, this.getHeaders());
  }

  restoreProduct(id: number): Observable<any> {
    return this.http.put(`${this.apiUrl}/leads/products/${id}/restore`, {}, this.getHeaders());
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

  updateProductStage(productId: number, stage: number): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/products/${productId}/stage`, { stage }, this.getHeaders());
  }

  updatePaymentMethod(productId: number, method: string): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/products/${productId}/payment-method`, { payment_method: method }, this.getHeaders());
  }

  updateProductRFQ(productId: number, data: { quantity: string, quality: string, duration: string }): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/products/${productId}/rfq`, data, this.getHeaders());
  }

  uploadProductDocument(productId: number, formData: FormData): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${productId}/documents`, formData, this.getHeaders());
  }

  getVaultDocuments(productId: number): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/leads/products/${productId}/documents/vault`, this.getHeaders());
  }

  getProductComplianceRules(productId: number): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/leads/products/${productId}/compliance-rules`, this.getHeaders());
  }

  verifyDocument(docId: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/documents/${docId}/verify`, {}, this.getHeaders());
  }

  verifyDocumentAI(docId: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/documents/${docId}/verify-ai`, {}, this.getHeaders());
  }

  bulkDownloadDocuments(productId: number): Observable<Blob> {
    return this.http.get(`${this.apiUrl}/leads/products/${productId}/documents/bulk`, {
      headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }),
      responseType: 'blob'
    });
  }

  deleteProductDocument(productId: number, stage: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/products/${productId}/documents/${stage}`, this.getHeaders());
  }

  // Deal Activity endpoints (per product)
  addDealActivity(productId: number, data: any): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${productId}/activities`, data, this.getHeaders());
  }

  getDealActivities(productId: number): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/leads/products/${productId}/activities`, this.getHeaders());
  }

  deleteDealActivity(activityId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/activities/${activityId}`, this.getHeaders());
  }

  // ── Firm Profile ──────────────────────────────────────────
  getFirmProfile(): Observable<any> {
    return this.http.get(`${this.apiUrl}/firm/profile`, this.getHeaders());
  }

  saveFirmProfile(data: any): Observable<any> {
    return this.http.put(`${this.apiUrl}/firm/profile`, data, this.getHeaders());
  }

  uploadFirmStamp(formData: FormData): Observable<any> {
    return this.http.post(`${this.apiUrl}/firm/profile/stamp`, formData, this.getHeaders());
  }

  uploadFirmSignature(formData: FormData): Observable<any> {
    return this.http.post(`${this.apiUrl}/firm/profile/signature`, formData, this.getHeaders());
  }

  uploadFirmLogo(formData: FormData): Observable<any> {
    return this.http.post(`${this.apiUrl}/firm/profile/logo`, formData, this.getHeaders());
  }

  // ── Document Generation ───────────────────────────────────
  generateDocument(productId: number, docType: string, extraData?: any): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${productId}/generate/${docType}`, extraData || {}, this.getHeaders());
  }

  getDocumentReadiness(productId: number, docType: string): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/leads/products/${productId}/readiness/${docType}`, this.getHeaders());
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
    return this.http.post(`${this.apiUrl}/leads/products/${productId}/restore`, {}, this.getHeaders());
  }

  restoreAllLeadProducts(leadId: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/${leadId}/products/restore-all`, {}, this.getHeaders());
  }

  deleteAllLeadProducts(leadId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/${leadId}/products/deleted`, this.getHeaders());
  }

  // ── Analytics ─────────────────────────────────────────────
  getDashboardAnalytics(): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/analytics/dashboard`, this.getHeaders());
  }

  exportDealsCSV(): Observable<Blob> {
    return this.http.get(`${this.apiUrl}/analytics/export`, {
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

  generateShareToken(productId: number): Observable<{token: string}> {
    return this.http.post<{token: string}>(`${this.apiUrl}/leads/products/${productId}/share-token`, {}, this.getHeaders());
  }

  generateDataPackToken(productId: number): Observable<{token: string}> {
    return this.http.post<{token: string}>(`${this.apiUrl}/leads/products/${productId}/data-pack-token`, {}, this.getHeaders());
  }

  getSharedDeal(token: string): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/share/${token}`);
  }

  getDataPack(token: string): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/public/datapack/${token}`);
  }

	getDealComplianceStatus(dealId: number): Observable<any> {
		return this.http.get<any>(`${this.apiUrl}/compliance/deal/${dealId}/status`, this.getHeaders());
	}

	getComplianceCertificatePdf(dealId: number): Observable<Blob> {
		const headers = this.getHeaders().headers;
		return this.http.get(`${this.apiUrl}/compliance/deal/${dealId}/certificate`, {
			headers,
			responseType: 'blob'
		});
	}

  runManualScreening(dealId: number): Observable<any> {
    return this.http.post<any>(`${this.apiUrl}/compliance/deal/${dealId}/screen/manual`, {}, this.getHeaders());
  }

  createComplianceOverride(payload: any): Observable<any> {
    return this.http.post<any>(`${this.apiUrl}/compliance/override`, payload, this.getHeaders());
  }

  updateLeadNotes(leadId: number, notes: string): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/${leadId}/notes`, { notes }, this.getHeaders());
  }

  updateProductNotes(productId: number, notes: string): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/products/${productId}/notes`, { notes }, this.getHeaders());
  }

  getComplianceRule(originCountry: string, destinationCountry: string): Observable<ComplianceResult> {
    return this.http.get<ComplianceResult>(`${this.apiUrl}/compliance/rules?origin_country=${originCountry}&destination_country=${destinationCountry}`, this.getHeaders());
  }

  getProductSchema(hsCode: string, destination?: string): Observable<any> {
    let url = `${this.apiUrl}/products/schema?hs_code=${hsCode}`;
    if (destination) {
      url += `&destination=${destination}`;
    }
    return this.http.get<any>(url, this.getHeaders());
  }

  getLcCompliance(productId: number): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/leads/products/${productId}/lc-compliance`, this.getHeaders());
  }

  updateLcCompliance(productId: number, data: any): Observable<any> {
    return this.http.put(`${this.apiUrl}/leads/products/${productId}/lc-compliance`, data, this.getHeaders());
  }

  getProductHealth(id: number): Observable<any> {
    return this.http.get(`${this.apiUrl}/leads/products/${id}/health`, this.getHeaders());
  }

  getDealCosts(productId: number): Observable<DealCosts> {
    return this.http.get<DealCosts>(`${this.apiUrl}/leads/products/${productId}/costs`, this.getHeaders());
  }

  updateDealCosts(productId: number, costs: DealCosts): Observable<DealCosts> {
    return this.http.put<DealCosts>(`${this.apiUrl}/leads/products/${productId}/costs`, costs, this.getHeaders());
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
    return this.http.post(`${this.apiUrl}/compliance/products/${productId}/mark-payment`, {}, this.getHeaders());
  }

  updateExportDeclarationStatus(productId: number, status: string): Observable<any> {
    return this.http.put(`${this.apiUrl}/compliance/products/${productId}/export-declaration-status`, { status }, this.getHeaders());
  }

  getExportDeclarations(): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/compliance/export-declarations`, this.getHeaders());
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
}
