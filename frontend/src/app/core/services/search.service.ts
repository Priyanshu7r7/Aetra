import { Injectable } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable } from 'rxjs';
import { Lead } from '../models/lead.interface';
import { LeadProduct } from '../models/lead-product.interface';
import { ProductDocument } from '../models/product-document.interface';
import { AuthService } from './auth.service';

export interface SearchResults {
  leads: Lead[];
  deals: LeadProduct[];
  documents: any[]; // Doc interface might be generic or simplified here
}

@Injectable({
  providedIn: 'root'
})
export class SearchService {
  private apiUrl = 'http://localhost:8080/api/search';

  constructor(private http: HttpClient, private authService: AuthService) { }

  private getHeaders(): { headers: HttpHeaders } {
    return { headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }) };
  }

  search(query: string): Observable<SearchResults> {
    return this.http.get<SearchResults>(`${this.apiUrl}?q=${encodeURIComponent(query)}`, this.getHeaders());
  }
}
