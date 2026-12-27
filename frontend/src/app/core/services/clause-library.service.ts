import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { ApiService } from './api.service';

export interface ClauseLibraryItem {
  id?: number;
  firm_id?: number;
  clause_title: string;
  content_html: string;
  category: string;
  created_by?: number;
  created_at?: string;
}

@Injectable({
  providedIn: 'root'
})
export class ClauseLibraryService {
  private get apiUrl(): string {
    return `${this.api.apiUrl}/clause-library`;
  }

  constructor(private http: HttpClient, private api: ApiService) {}

  getClauses(): Observable<ClauseLibraryItem[]> {
    return this.http.get<ClauseLibraryItem[]>(this.apiUrl);
  }

  createClause(clause: Partial<ClauseLibraryItem>): Observable<ClauseLibraryItem> {
    return this.http.post<ClauseLibraryItem>(this.apiUrl, clause);
  }

  updateClause(id: number, clause: Partial<ClauseLibraryItem>): Observable<ClauseLibraryItem> {
    return this.http.put<ClauseLibraryItem>(`${this.apiUrl}/${id}`, clause);
  }

  deleteClause(id: number): Observable<any> {
    return this.http.delete(`${this.apiUrl}/${id}`);
  }
}
