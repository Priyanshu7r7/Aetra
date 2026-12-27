import { Injectable } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable } from 'rxjs';
import { AuthService } from './auth.service';
import { DealHealthAnalysis } from '../models/lead-product.interface';

@Injectable({
  providedIn: 'root'
})
export class DealHealthService {
  public apiUrl = 'http://localhost:8080/api';

  constructor(private http: HttpClient, private authService: AuthService) {}

  private getHeaders(): { headers: HttpHeaders } {
    return { headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }) };
  }

  getProductHealth(id: number): Observable<DealHealthAnalysis> {
    return this.http.get<DealHealthAnalysis>(`${this.apiUrl}/leads/products/${id}/health`, this.getHeaders());
  }

  getBatchReadiness(productId: number, shipmentId?: number | null): Observable<{ [docType: string]: any }> {
    let url = `${this.apiUrl}/leads/products/${productId}/readiness`;
    if (shipmentId) {
      url += `?shipmentId=${shipmentId}`;
    }
    return this.http.get<{ [docType: string]: any }>(url, this.getHeaders());
  }

  getDocumentReadiness(productId: number, docType: string, shipmentId?: number | null): Observable<any> {
    let url = `${this.apiUrl}/leads/products/${productId}/readiness/${docType}`;
    if (shipmentId) {
      url += `?shipmentId=${shipmentId}`;
    }
    return this.http.get<any>(url, this.getHeaders());
  }
}
