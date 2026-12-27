import { Injectable } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable } from 'rxjs';
import { AuthService } from './auth.service';

@Injectable({
  providedIn: 'root'
})
export class DealShareService {
  public apiUrl = 'http://localhost:8080/api';

  constructor(private http: HttpClient, private authService: AuthService) {}

  private getHeaders(): { headers: HttpHeaders } {
    return { headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }) };
  }

  generateShareToken(productId: number): Observable<{token: string}> {
    return this.http.post<{token: string}>(`${this.apiUrl}/leads/products/${productId}/share-token`, {}, this.getHeaders());
  }

  generateDataPackToken(productId: number): Observable<{token: string}> {
    return this.http.post<{token: string}>(`${this.apiUrl}/leads/products/${productId}/data-pack-token`, {}, this.getHeaders());
  }

  getSharedDeal(token: string): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/share/${token}`, this.getHeaders());
  }

  acknowledgeSharedDeal(token: string): Observable<any> {
    return this.http.post<any>(`${this.apiUrl}/share/${token}/acknowledge`, {}, this.getHeaders());
  }

  getDataPack(token: string): Observable<any> {
    return this.http.get<any>(`${this.apiUrl}/public/datapack/${token}`);
  }
}
