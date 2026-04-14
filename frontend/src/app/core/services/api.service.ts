import { Injectable } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable } from 'rxjs';
import { Lead } from '../models/lead.interface';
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

  removeLeadProduct(productId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/products/${productId}`, this.getHeaders());
  }

  getDeletedLeads(): Observable<Lead[]> {
    return this.http.get<Lead[]>(`${this.apiUrl}/leads/deleted`, this.getHeaders());
  }

  bulkDeleteLeads(ids: number[]): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/bulk-delete`, { ids }, this.getHeaders());
  }

  restoreLead(id: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/${id}/restore`, {}, this.getHeaders());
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

  updateProductRFQ(productId: number, data: { quantity: string, quality: string, duration: string }): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/products/${productId}/rfq`, data, this.getHeaders());
  }

  uploadProductDocument(productId: number, formData: FormData): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${productId}/documents`, formData, this.getHeaders());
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

  // ── Document Generation ───────────────────────────────────
  generateDocument(productId: number, docType: string, extraData?: any): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${productId}/generate/${docType}`, extraData || {}, this.getHeaders());
  }

  getGeneratedDocs(productId: number): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/leads/products/${productId}/generated`, this.getHeaders());
  }

  getGeneratedDoc(docId: number): Observable<any> {
    return this.http.get(`${this.apiUrl}/leads/products/generated/${docId}`, this.getHeaders());
  }

  deleteGeneratedDoc(docId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/products/generated/${docId}`, this.getHeaders());
  }

  finalizeDocument(docId: number): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/products/generated/${docId}/finalize`, {}, this.getHeaders());
  }

  // ── Product Recovery ──────────────────────────────────────
  getDeletedLeadProducts(leadId: number): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/leads/${leadId}/products/deleted`, this.getHeaders());
  }

  restoreLeadProduct(productId: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${productId}/restore`, {}, this.getHeaders());
  }

  // ── Analytics ─────────────────────────────────────────────
  getDashboardAnalytics(): Observable<any> {
    return this.http.get(`${this.apiUrl}/analytics/dashboard`, this.getHeaders());
  }
}

