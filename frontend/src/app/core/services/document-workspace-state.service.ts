import { Injectable } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable } from 'rxjs';
import { AuthService } from './auth.service';
import { DocumentService } from './document.service';
import { DocumentScope } from '../models/document-catalog.interface';
import { WorkspaceDocumentState } from '../models/document-workspace.models';

@Injectable({
  providedIn: 'root'
})
export class DocumentWorkspaceStateService {
  private readonly apiUrl = 'http://localhost:8080/api';
  private readonly selectedShipmentByDeal = new Map<number, number>();

  constructor(
    private http: HttpClient,
    private authService: AuthService,
    private documentService: DocumentService
  ) {}

  private getHeaders(): { headers: HttpHeaders } {
    return {
      headers: new HttpHeaders({
        Authorization: `Bearer ${this.authService.getToken()}`
      })
    };
  }

  /**
   * Fetches the Backend SSOT projection containing unified Master Phases (1..2)
   * and strictly isolated Shipment Vaults (3..7).
   */
  getWorkspaceDocumentState(dealId: number): Observable<WorkspaceDocumentState> {
    return this.http.get<WorkspaceDocumentState>(
      `${this.apiUrl}/leads/products/${dealId}/workspace-documents`,
      this.getHeaders()
    );
  }

  /**
   * Attaches or detaches a buyer-requested optional document slot on a deal.
   */
  manageCustomDocSlot(
    dealId: number,
    slotKey: string,
    action: 'add' | 'remove' = 'add'
  ): Observable<WorkspaceDocumentState> {
    return this.http.post<WorkspaceDocumentState>(
      `${this.apiUrl}/leads/products/${dealId}/workspace-documents/custom-slots`,
      { slot_key: slotKey, action },
      this.getHeaders()
    );
  }

  /**
   * Persists dismissal or restoration of a WTO ePing live regulatory advisory on a deal.
   */
  dismissAdvisory(
    dealId: number,
    advisoryId: string,
    dismiss = true
  ): Observable<WorkspaceDocumentState> {
    return this.http.post<WorkspaceDocumentState>(
      `${this.apiUrl}/leads/products/${dealId}/workspace-documents/advisories/dismiss`,
      { advisory_id: advisoryId, dismiss },
      this.getHeaders()
    );
  }

  /**
   * Assigns an unassigned legacy (shipment_id = NULL) upload or generated doc to a target shipment.
   */
  assignDocumentShipment(
    dealId: number,
    docId: number,
    shipmentId: number,
    sourceType: 'upload' | 'generated'
  ): Observable<any> {
    return this.http.post(
      `${this.apiUrl}/leads/products/${dealId}/documents/${docId}/assign-shipment`,
      { shipment_id: shipmentId, source_type: sourceType },
      this.getHeaders()
    );
  }

  /**
   * Unified scope-safe upload entrypoint shared across Deal Workspace, Document Studio, and Vault Page.
   * Always sends shipment_id for SHIPMENT-scoped slots (Phases 3..7) and omits it for ORDER scope (1..2).
   */
  uploadSlotDocument(
    dealId: number,
    slotKey: string,
    phaseId: number,
    file: File,
    scope: DocumentScope | string,
    shipmentId?: number | null
  ): Observable<any> {
    const formData = new FormData();
    formData.append('document', file);
    formData.append('stage', phaseId.toString());
    formData.append('doc_slot', slotKey);
    if (scope === 'SHIPMENT' && shipmentId) {
      formData.append('shipment_id', shipmentId.toString());
    }
    return this.documentService.uploadProductDocument(dealId, formData);
  }

  getSelectedShipmentId(dealId: number): number | null {
    return this.selectedShipmentByDeal.get(dealId) ?? null;
  }

  setSelectedShipmentId(dealId: number, shipmentId: number | null): void {
    if (shipmentId) {
      this.selectedShipmentByDeal.set(dealId, shipmentId);
    } else {
      this.selectedShipmentByDeal.delete(dealId);
    }
  }
}
