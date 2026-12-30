import { Injectable, inject } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable } from 'rxjs';
import { AuthService } from './auth.service';

export interface ShipmentEvent {
  id: number;
  container_id?: number;
  event_code: string;
  event_label: string;
  location: string;
  is_exception: boolean;
  occurred_at: string;
}

export interface ShipmentContainer {
  id: number;
  container_no: string;
  equipment_type: string;
  equipment_length: number;
  weight_lbs: number;
  current_milestone: string;
}

export interface Shipment {
  id: number;
  product_id?: number;
  shipment_seq?: number;
  shipment_code?: string;
  shipment_qty?: number | string;
  public_id: string;
  bl_number: string;
  carrier_scac: string;
  vessel_name: string;
  vessel_imo?: string;
  vessel_mmsi?: string;
  transport_mode: string;
  current_milestone: string;
  product_name?: string;
  product_public_id?: string;
  lead_id?: number;
  lead_public_id?: string;
  port_of_loading?: string;
  port_of_discharge?: string;
  estimated_arrival?: string;
  last_free_day: string;
  customs_status: string;
  current_lat: number;
  current_lng: number;
  containers: ShipmentContainer[];
  events: ShipmentEvent[];
}

@Injectable({
  providedIn: 'root'
})
export class ShipmentService {
  private http = inject(HttpClient);
  private authService = inject(AuthService);
  private apiUrl = 'http://localhost:8080/api/shipments';

  private getHeaders() {
    return { headers: new HttpHeaders({ 'Authorization': `Bearer ${this.authService.getToken()}` }) };
  }

  trackShipment(blNumber: string, productId?: number): Observable<Shipment> {
    return this.http.post<Shipment>(`${this.apiUrl}/track`, { bl_number: blNumber, product_id: productId }, this.getHeaders());
  }

  getDealShipment(productId: number): Observable<Shipment> {
    return this.http.get<Shipment>(`${this.apiUrl}/deal/${productId}`, this.getHeaders());
  }

  updateMmsi(publicId: string, mmsi: string): Observable<any> {
    return this.http.put(`${this.apiUrl}/${publicId}/mmsi`, { mmsi }, this.getHeaders());
  }

  updateTransportMode(publicId: string, mode: string): Observable<any> {
    return this.http.put(`${this.apiUrl}/${publicId}/mode`, { mode }, this.getHeaders());
  }

  getShipmentById(publicId: string): Observable<Shipment> {
    return this.http.get<Shipment>(`${this.apiUrl}/${publicId}`, this.getHeaders());
  }

  getGlobalShipments(): Observable<Shipment[]> {
    return this.http.get<Shipment[]>(`${this.apiUrl}/global`, this.getHeaders());
  }

  getTrackHistory(publicId: string): Observable<{ source: string; r2_url?: string; track: number[][] }> {
    return this.http.get<{ source: string; r2_url?: string; track: number[][] }>(`${this.apiUrl}/${publicId}/track`, this.getHeaders());
  }
}
