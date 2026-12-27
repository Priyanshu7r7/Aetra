import { Injectable } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable } from 'rxjs';
import { AuthService } from './auth.service';

@Injectable({
  providedIn: 'root'
})
export class DocumentService {
  public apiUrl = 'http://localhost:8080/api';

  constructor(private http: HttpClient, private authService: AuthService) {}

  private getHeaders(): { headers: HttpHeaders } {
    return { headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }) };
  }

  uploadProductDocument(productId: number, formData: FormData): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/products/${productId}/documents`, formData, this.getHeaders());
  }

  getVaultDocuments(productId: number): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/leads/products/${productId}/documents/vault`, this.getHeaders());
  }

  verifyDocument(docId: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/documents/${docId}/verify`, {}, this.getHeaders());
  }

  verifyDocumentAI(docId: number): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/documents/${docId}/verify-ai`, {}, this.getHeaders());
  }

  overrideDocumentAI(docId: number, justification: string): Observable<any> {
    return this.http.post(`${this.apiUrl}/leads/documents/${docId}/override`, { justification }, this.getHeaders());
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
}
