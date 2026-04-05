import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { Lead } from '../models/lead.interface';

@Injectable({
  providedIn: 'root'
})
export class ApiService {
  private apiUrl = 'http://localhost:8080/api';

  constructor(private http: HttpClient) {}

  getLeads(): Observable<Lead[]> {
    return this.http.get<Lead[]>(`${this.apiUrl}/leads`);
  }

  getLead(id: number): Observable<Lead> {
    return this.http.get<Lead>(`${this.apiUrl}/leads/${id}`);
  }

  createLead(data: Partial<Lead>): Observable<Lead> {
    return this.http.post<Lead>(`${this.apiUrl}/leads`, data);
  }

  addPlatformHistory(leadId: number, platform: string): Observable<any> {
    return this.http.put(`${this.apiUrl}/leads/${leadId}/platform`, { platform });
  }



  updateLeadStatus(id: number, status: string, reason: string, remarks: string, role: string): Observable<Lead> {
    return this.http.put<Lead>(`${this.apiUrl}/leads/${id}/status`, { status, scam_reason: reason, remarks, lead_role: role });
  }

  addLeadProduct(leadId: number, productDetails: any): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/${leadId}/products`, productDetails);
  }

  updateLeadProduct(productId: number, productDetails: any): Observable<any> {
    return this.http.put(`${this.apiUrl}/leads/products/${productId}`, productDetails);
  }

  removeLeadProduct(productId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/products/${productId}`);
  }

  getDeletedLeads(): Observable<Lead[]> {
    return this.http.get<Lead[]>(`${this.apiUrl}/leads/deleted`);
  }

  bulkDeleteLeads(ids: number[]): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/bulk-delete`, { ids });
  }

  restoreLead(id: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/${id}/restore`, {});
  }

  permanentDeleteLead(id: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/${id}/permanent`);
  }

  emptyRecycleBin(): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/deleted`);
  }

  restoreAllLeads(): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/restore-all`, {});
  }

  updateLead(id: number, lead: Partial<Lead>): Observable<Lead> {
    return this.http.put<Lead>(`${this.apiUrl}/leads/${id}`, lead);
  }

  updateProductStage(productId: number, stage: number): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/products/${productId}/stage`, { stage });
  }

  updateProductRFQ(productId: number, data: { quantity: string, quality: string, duration: string }): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/products/${productId}/rfq`, data);
  }

  uploadProductDocument(productId: number, formData: FormData): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${productId}/documents`, formData);
  }

  deleteProductDocument(productId: number, stage: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/products/${productId}/documents/${stage}`);
  }

  // Deal Activity endpoints (per product)
  addDealActivity(productId: number, data: any): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${productId}/activities`, data);
  }

  getDealActivities(productId: number): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/leads/products/${productId}/activities`);
  }

  deleteDealActivity(activityId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/activities/${activityId}`);
  }
}

