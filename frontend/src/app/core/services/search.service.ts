import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { Lead } from '../models/lead.interface';
import { LeadProduct } from '../models/lead-product.interface';
import { ProductDocument } from '../models/product-document.interface';

export interface SearchResults {
  leads: Lead[];
  deals: LeadProduct[];
  documents: any[]; // Doc interface might be generic or simplified here
}

@Injectable({
  providedIn: 'root'
})
export class SearchService {
  private apiUrl = 'api/search'; // Relative to base URL in HttpClient proxy

  constructor(private http: HttpClient) { }

  search(query: string): Observable<SearchResults> {
    return this.http.get<SearchResults>(`${this.apiUrl}?q=${encodeURIComponent(query)}`);
  }
}
