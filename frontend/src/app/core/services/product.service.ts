import { Injectable } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable } from 'rxjs';
import { LeadProduct } from '../models/lead-product.interface';
import { DealCosts } from '../models/deal-costs.interface';
import { DealCommitment, DealLedgerEvent, DealNoteEntry, LedgerCursorPage } from '../models/deal-ledger.interface';
import { AuthService } from './auth.service';

@Injectable({
  providedIn: 'root'
})
export class ProductService {
  public apiUrl = 'http://localhost:8080/api';

  constructor(private http: HttpClient, private authService: AuthService) { }

  private getHeaders(): { headers: HttpHeaders } {
    return { headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }) };
  }

  addLeadProduct(leadId: number, productDetails: any): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/${leadId}/products`, productDetails, this.getHeaders());
  }

  updateLeadProduct(productId: number, productDetails: any): Observable<any> {
    return this.http.put(`${this.apiUrl}/leads/products/${productId}`, productDetails, this.getHeaders());
  }

  getProductShipments(leadId: number, productId: number): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/leads/${leadId}/products/${productId}/shipments`, this.getHeaders());
  }

  createProductShipment(leadId: number, productId: number, shipment: any): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/${leadId}/products/${productId}/shipments`, shipment, this.getHeaders());
  }

  updateProductShipment(leadId: number, productId: number, shipmentId: number, data: any): Observable<any> {
    return this.http.put(`${this.apiUrl}/leads/${leadId}/products/${productId}/shipments/${shipmentId}`, data, this.getHeaders());
  }

  deleteProductShipment(leadId: number, productId: number, shipmentId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/${leadId}/products/${productId}/shipments/${shipmentId}`, this.getHeaders());
  }

  copyShipmentDetails(sourceProductId: number, targetProductId: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${sourceProductId}/copy-shipment-to/${targetProductId}`, {}, this.getHeaders());
  }

  duplicateDeal(productId: number, targetLeadId: number): Observable<LeadProduct> {
    return this.http.post<LeadProduct>(`${this.apiUrl}/leads/products/${productId}/duplicate`, { lead_id: targetLeadId }, this.getHeaders());
  }

  removeLeadProduct(productId: number, reason?: string): Observable<any> {
    const query = reason && reason.trim() ? `?reason=${encodeURIComponent(reason.trim())}` : '';
    return this.http.delete(`${this.apiUrl}/leads/products/${productId}${query}`, this.getHeaders());
  }

  permanentDeleteLeadProduct(productId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/products/${productId}/permanent`, this.getHeaders());
  }

  restoreProduct(id: number): Observable<any> {
    return this.http.put(`${this.apiUrl}/leads/products/${id}/restore`, {}, this.getHeaders());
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

  getProductComplianceRules(productId: number): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/leads/products/${productId}/compliance-rules`, this.getHeaders());
  }

  updateProductNotes(productId: number, notes: string): Observable<any> {
    return this.http.patch(`${this.apiUrl}/leads/products/${productId}/notes`, { notes }, this.getHeaders());
  }

  getDealCosts(productId: number): Observable<DealCosts> {
    return this.http.get<DealCosts>(`${this.apiUrl}/leads/products/${productId}/costs`, this.getHeaders());
  }

  updateDealCosts(productId: number, costs: DealCosts): Observable<DealCosts> {
    return this.http.put<DealCosts>(`${this.apiUrl}/leads/products/${productId}/costs`, costs, this.getHeaders());
  }

  getDealLedger(productId: number): Observable<LedgerCursorPage> {
    return this.http.get<LedgerCursorPage>(`${this.apiUrl}/leads/products/${productId}/ledger`, this.getHeaders());
  }

  addDealActivity(productId: number, data: any): Observable<DealLedgerEvent> {
    return this.http.post<DealLedgerEvent>(`${this.apiUrl}/leads/products/${productId}/activities`, data, this.getHeaders());
  }

  amendDealActivity(activityId: number, data: { summary: string; remarks?: string; reason: string }): Observable<DealLedgerEvent> {
    return this.http.post<DealLedgerEvent>(`${this.apiUrl}/leads/activities/${activityId}/amend`, data, this.getHeaders());
  }

  uploadActivityEvidence(activityId: number, file: File): Observable<DealLedgerEvent> {
    const fd = new FormData();
    fd.append('file', file);
    return this.http.post<DealLedgerEvent>(`${this.apiUrl}/leads/activities/${activityId}/evidence`, fd, this.getHeaders());
  }

  downloadActivityEvidence(activityId: number): Observable<Blob> {
    return this.http.get(`${this.apiUrl}/leads/activities/${activityId}/evidence`, {
      headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }),
      responseType: 'blob'
    });
  }

  getDealActivities(productId: number): Observable<any[]> {
    return this.http.get<any[]>(`${this.apiUrl}/leads/products/${productId}/activities`, this.getHeaders());
  }

  deleteDealActivity(activityId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/activities/${activityId}`, this.getHeaders());
  }

  createDealNote(productId: number, data: { category: string; body: string; is_pinned?: boolean; visibility?: string }): Observable<DealNoteEntry> {
    return this.http.post<DealNoteEntry>(`${this.apiUrl}/leads/products/${productId}/notes`, data, this.getHeaders());
  }

  updateDealNote(productId: number, noteId: number, data: { category?: string; body?: string; is_pinned?: boolean; version: number }): Observable<DealNoteEntry> {
    return this.http.patch<DealNoteEntry>(`${this.apiUrl}/leads/products/${productId}/notes/${noteId}`, data, this.getHeaders());
  }

  deleteDealNote(productId: number, noteId: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/leads/products/${productId}/notes/${noteId}`, this.getHeaders());
  }

  createDealCommitment(productId: number, data: { title: string; due_at: string; assigned_to_user_id?: number }): Observable<DealCommitment> {
    return this.http.post<DealCommitment>(`${this.apiUrl}/leads/products/${productId}/commitments`, data, this.getHeaders());
  }

  updateDealCommitmentStatus(productId: number, commitmentId: number, status: 'OPEN' | 'DONE' | 'CANCELLED'): Observable<DealCommitment> {
    return this.http.patch<DealCommitment>(`${this.apiUrl}/leads/products/${productId}/commitments/${commitmentId}`, { status }, this.getHeaders());
  }

  getDealComplianceStatus(dealId: number): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/compliance/deal/${dealId}/status`, this.getHeaders());
  }

  getComplianceCertificatePdf(dealId: number): Observable<Blob> {
    return this.http.get(`${this.apiUrl}/compliance/deal/${dealId}/certificate`, {
      headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }),
      responseType: 'blob'
    });
  }

  runManualScreening(dealId: number, entityType?: string): Observable<any> {
    const body = entityType ? { entity_type: entityType } : {};
    return this.http.post<any>(`${this.apiUrl}/compliance/deal/${dealId}/screen/manual`, body, this.getHeaders());
  }

  createComplianceOverride(payload: any): Observable<any> {
    return this.http.post<any>(`${this.apiUrl}/compliance/override`, payload, this.getHeaders());
  }

  getLcCompliance(productId: number): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/leads/products/${productId}/lc-compliance`, this.getHeaders());
  }

  updateLcCompliance(productId: number, data: any): Observable<any> {
    return this.http.put(`${this.apiUrl}/leads/products/${productId}/lc-compliance`, data, this.getHeaders());
  }

  markPaymentReceived(productId: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/compliance/products/${productId}/mark-payment`, {}, this.getHeaders());
  }

  updateExportDeclarationStatus(productId: number, status: string): Observable<any> {
    return this.http.put(`${this.apiUrl}/compliance/products/${productId}/export-declaration-status`, { status }, this.getHeaders());
  }

  getExportDeclarations(): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/compliance/export-declarations`, this.getHeaders());
  }
}
