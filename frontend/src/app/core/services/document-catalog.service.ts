import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { map, shareReplay, tap } from 'rxjs/operators';
import { DocumentCatalogResponse, DocumentDescriptor } from '../models/document-catalog.interface';

@Injectable({
  providedIn: 'root'
})
export class DocumentCatalogService {
  private apiUrl = 'http://localhost:8080/api';
  private catalogCache$: Observable<DocumentDescriptor[]> | null = null;
  private unifiedCache$: Observable<DocumentDescriptor[]> | null = null;
  private catalogList: DocumentDescriptor[] = [];
  private unifiedList: DocumentDescriptor[] = [];
  private aliasMap: Map<string, DocumentDescriptor> = new Map();

  constructor(private http: HttpClient) {}

  getCatalog(): Observable<DocumentDescriptor[]> {
    if (!this.catalogCache$) {
      this.catalogCache$ = this.http.get<DocumentCatalogResponse>(`${this.apiUrl}/documents/catalog`).pipe(
        map(res => res.documents || []),
        tap(docs => {
          this.catalogList = docs;
          this.indexCatalog(docs);
        }),
        shareReplay(1)
      );
    }
    return this.catalogCache$;
  }

  getUnifiedCatalog(): Observable<DocumentDescriptor[]> {
    if (!this.unifiedCache$) {
      this.unifiedCache$ = this.http.get<DocumentCatalogResponse>(`${this.apiUrl}/documents/catalog?include_uploads=true`).pipe(
        map(res => res.documents || []),
        tap(docs => {
          this.unifiedList = docs;
          this.indexCatalog(docs);
        }),
        shareReplay(1)
      );
    }
    return this.unifiedCache$;
  }

  getCachedUnifiedCatalog(): DocumentDescriptor[] {
    return this.unifiedList.length > 0 ? this.unifiedList : this.catalogList;
  }

  private indexCatalog(docs: DocumentDescriptor[]): void {
    for (const doc of docs) {
      if (doc.canonical_type) this.aliasMap.set(doc.canonical_type.toLowerCase(), doc);
      if (doc.slot_key) this.aliasMap.set(doc.slot_key.toLowerCase(), doc);
      if (doc.aliases) {
        for (const alias of doc.aliases) {
          this.aliasMap.set(alias.toLowerCase(), doc);
        }
      }
    }
  }

  getDescriptor(key: string): DocumentDescriptor | undefined {
    if (!key) return undefined;
    return this.aliasMap.get(key.toLowerCase());
  }

  isShipmentScoped(key: string): boolean {
    const desc = this.getDescriptor(key);
    return desc ? desc.scope === 'SHIPMENT' : false;
  }

  getOrderScopedDocs(): Observable<DocumentDescriptor[]> {
    return this.getCatalog().pipe(
      map(docs => docs.filter(d => d.scope === 'ORDER'))
    );
  }

  getShipmentScopedDocs(): Observable<DocumentDescriptor[]> {
    return this.getCatalog().pipe(
      map(docs => docs.filter(d => d.scope === 'SHIPMENT'))
    );
  }
}
