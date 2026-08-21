import { Component, Input, OnChanges, SimpleChanges, ViewChild, ElementRef, AfterViewInit, inject, OnInit, OnDestroy, ChangeDetectorRef } from '@angular/core';
import { CommonModule, DatePipe } from '@angular/common';
import { Shipment, ShipmentService } from '../../../../core/services/shipment';
import * as L from 'leaflet';

@Component({
  selector: 'app-shipment-timeline',
  standalone: true,
  imports: [CommonModule, DatePipe],
  templateUrl: './shipment-timeline.html',
  styleUrls: ['./shipment-timeline.css']
})
export class ShipmentTimelineComponent implements OnChanges, AfterViewInit, OnInit, OnDestroy {
  @Input() shipment: Shipment | null = null;
  @ViewChild('map') mapContainer!: ElementRef;

  private shipmentService = inject(ShipmentService);
  private cdr = inject(ChangeDetectorRef);
  private map: L.Map | null = null;
  private marker: L.Marker | null = null;
  private routeLine: L.Polyline | null = null;
  private pollingInterval: any;
  private mapReady = false;

  private allMilestones = [
    'EMPTY_OUT', 'GATE_IN_POL', 'VESSEL_DEPARTED', 'OCEAN_TRANSIT',
    'VESSEL_ARRIVED', 'DISCHARGED', 'LAST_FREE_DAY', 'CUSTOMS_CLEARED',
    'GATE_OUT_POD', 'EMPTY_IN'
  ];

  demurrageWarning = false;
  daysToDemurrage = 0;
  activeContainerIndex = 0;

  ngOnInit(): void {
    // will start polling once we have both shipment + map ready
  }

  ngAfterViewInit(): void {
    // Use a small delay to ensure the map container is laid out in the DOM
    setTimeout(() => {
      this.initMap();
      this.mapReady = true;
      // Now that the map is ready, draw the marker if we already have coordinates
      this.renderMarker();
      // Start polling if eligible
      this.startPollingIfEligible();
    }, 300);
  }

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['shipment'] && this.shipment) {
      this.checkDemurrage();
      // Only render marker if map has been initialized
      if (this.mapReady) {
        this.clearMapState();
        this.renderMarker();
        this.startPollingIfEligible();
      }
    }
  }

  ngOnDestroy(): void {
    if (this.pollingInterval) {
      clearInterval(this.pollingInterval);
    }
    if (this.map) {
      this.map.remove();
      this.map = null;
    }
  }

  get activeContainer() {
    if (!this.shipment?.containers?.length) return null;
    return this.shipment.containers[this.activeContainerIndex];
  }

  get filteredEvents() {
    if (!this.shipment?.events) return [];
    if (this.activeContainer) {
      return this.shipment.events.filter(e => !e.container_id || e.container_id === this.activeContainer?.id);
    }
    return this.shipment.events;
  }

  selectContainer(index: number): void {
    this.activeContainerIndex = index;
  }

  setTransportMode(mode: string): void {
    if (!this.shipment) return;
    if (this.shipment.transport_mode === mode) return;

    this.shipmentService.updateTransportMode(this.shipment.public_id, mode).subscribe({
      next: () => {
        if (this.shipment) {
          this.shipment.transport_mode = mode;
          this.shipment.vessel_mmsi = '';
          this.shipment.current_lat = 0;
          this.shipment.current_lng = 0;
          
          this.clearMapState();
          
          // Force Angular to detect the mutation on the @Input object
          this.cdr.detectChanges();
        }
      },
      error: (err) => {
        console.error('Failed to change mode', err);
      }
    });
  }

  saveMmsi(mmsi: string): void {
    if (!this.shipment || !mmsi.trim()) return;
    this.shipmentService.updateMmsi(this.shipment.public_id, mmsi.trim()).subscribe({
      next: () => {
        if (this.shipment) {
          this.shipment.vessel_mmsi = mmsi.trim();
        }
        alert(this.shipment?.transport_mode === 'AIR' ? 'Flight Number saved! Real-time tracking will begin shortly.' : 'MMSI saved! Real-time tracking will begin shortly.');
        this.startPollingIfEligible();
      },
      error: (err) => {
        console.error('Failed to save ID', err);
        alert('Failed to save tracking ID.');
      }
    });
  }

  isCompleted(milestone: string): boolean {
    if (!this.shipment) return false;
    
    // For AIR, if we are tracking, show the map. In a real app we'd map IATA events.
    if (this.shipment.transport_mode === 'AIR') {
      return true; // Always show map for AIR MVP
    }
    
    const currentIndex = this.allMilestones.indexOf(this.shipment.current_milestone);
    const checkIndex = this.allMilestones.indexOf(milestone);
    return checkIndex <= currentIndex;
  }

  isCurrent(milestone: string): boolean {
    return this.shipment?.current_milestone === milestone;
  }

  checkDemurrage(): void {
    if (this.shipment?.last_free_day) {
      const lfd = new Date(this.shipment.last_free_day);
      const today = new Date();
      const diffTime = lfd.getTime() - today.getTime();
      this.daysToDemurrage = Math.ceil(diffTime / (1000 * 60 * 60 * 24));
      this.demurrageWarning = this.daysToDemurrage <= 3 && this.daysToDemurrage >= 0;
    }
  }

  // ──────────────────────────────────────────────────────────────────────────
  //  MAP
  // ──────────────────────────────────────────────────────────────────────────

  private clearMapState(): void {
    if (this.marker) {
      this.marker.remove();
      this.marker = null;
    }
    if (this.routeLine) {
      this.routeLine.remove();
      this.routeLine = null;
    }
  }

  private initMap(): void {
    if (!this.mapContainer?.nativeElement || this.map) return;

    this.map = L.map(this.mapContainer.nativeElement, {
      center: [20, 0],
      zoom: 2,
      zoomControl: true,
      attributionControl: true
    });

    L.tileLayer('https://{s}.basemaps.cartocdn.com/rastertiles/voyager/{z}/{x}/{y}{r}.png', {
      attribution: '&copy; <a href="https://carto.com/">Carto</a>',
      maxZoom: 19
    }).addTo(this.map);

    // Force size recalculation after tile layer is added
    setTimeout(() => this.map?.invalidateSize(), 100);
  }

  private renderMarker(): void {
    if (!this.map) return;

    const lat = this.shipment?.current_lat;
    const lng = this.shipment?.current_lng;

    // Guard: skip 0,0 (default/invalid coordinates)
    if (!lat || !lng || (lat === 0 && lng === 0)) return;

    const latLng: L.LatLngExpression = [lat, lng];
    const isAir = this.shipment?.transport_mode === 'AIR';

    let iconHtml = '';
    if (isAir) {
        iconHtml = `
          <div style="
            background-color: #f59e0b;
            width: 40px;
            height: 40px;
            border-radius: 50%;
            border: 3px solid white;
            box-shadow: 0 0 0 0 rgba(245, 158, 11, 0.7);
            animation: plane-pulse 2s infinite;
            display: flex;
            align-items: center;
            justify-content: center;
          ">
            <span style="font-size: 20px;">✈️</span>
          </div>
        `;
      } else {
        iconHtml = `
          <div style="
            background-color: #2563eb;
            width: 48px;
            height: 48px;
            border-radius: 50%;
            border: 4px solid white;
            box-shadow: 0 0 0 0 rgba(37, 99, 235, 0.7);
            animation: ship-pulse 2s infinite;
            display: flex;
            align-items: center;
            justify-content: center;
          ">
            <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="white" width="22" height="22">
              <path d="M20 21c-1.39 0-2.78-.47-4-1.32-2.44 1.71-5.56 1.71-8 0C6.78 20.53 5.39 21 4 21H2v2h2c1.38 0 2.74-.35 4-.99 2.52 1.29 5.48 1.29 8 0 1.26.65 2.62.99 4 .99h2v-2h-2zM3.95 19H4c1.6 0 3.02-.88 4-2 .98 1.12 2.4 2 4 2s3.02-.88 4-2c.98 1.12 2.4 2 4 2h.05l1.89-6.68c.08-.26.06-.54-.06-.78s-.34-.42-.6-.5L20 10.62V6c0-1.1-.9-2-2-2h-3V1H9v3H6c-1.1 0-2 .9-2 2v4.62l-1.29.42c-.26.08-.47.26-.6.5s-.15.52-.06.78L3.95 19zM6 6h12v3.97L12 8 6 9.97V6z"/>
            </svg>
          </div>
        `;
      }

      const customIcon = L.divIcon({
        className: '',
        html: iconHtml,
        iconSize: isAir ? [40, 40] : [48, 48],
        iconAnchor: isAir ? [20, 20] : [24, 24],
        popupAnchor: isAir ? [0, -20] : [0, -24]
      });

      this.marker = L.marker(latLng, { icon: customIcon })
        .addTo(this.map)
        .bindPopup(`
          <strong>${isAir ? 'Flight ' + this.shipment?.vessel_mmsi : this.shipment?.vessel_name || 'Vessel'}</strong><br>
          ${isAir ? 'AWB:' : 'BL:'} ${this.shipment?.bl_number}<br>
          <small>Lat: ${lat.toFixed(4)}, Lng: ${lng.toFixed(4)}</small>
        `);

    // Draw historical AIS track
    if (this.shipment) {
      this.shipmentService.getTrackHistory(this.shipment.public_id).subscribe(async (res) => {
        if (this.routeLine) {
          this.routeLine.remove();
        }
        
        let points = res.track;
        
        if (res.source === 'r2' && res.r2_url) {
          try {
            const response = await fetch(res.r2_url);
            if (response.ok) {
              points = await response.json();
            }
          } catch (e) {
            console.error('Failed to fetch track from R2', e);
          }
        }
        
        if (points && points.length > 1) {
          // Convert to Leaflet LatLng format
          const latLngs: L.LatLngExpression[] = points.map((p: number[]) => [p[0], p[1]]);
          
          this.routeLine = L.polyline(latLngs, {
            color: '#94a3b8',  // subtle cool grey
            weight: 2,
            opacity: 0.7,
            dashArray: '6, 4'
          }).addTo(this.map!);
        }
      });
    }

    // Force Leaflet to update its size before flying, otherwise the center will be off
    this.map.invalidateSize();
    
    // Smoothly fly to the midpoint of the route, at a wider zoom level (3)
    setTimeout(() => {
      this.map?.flyTo([lat, lng], 3, { animate: true, duration: 1.2 });
    }, 100);
  }

  // ──────────────────────────────────────────────────────────────────────────
  //  POLLING
  // ──────────────────────────────────────────────────────────────────────────

  private startPollingIfEligible(): void {
    if (this.pollingInterval) {
      clearInterval(this.pollingInterval);
      this.pollingInterval = null;
    }

    // Only poll when we have an MMSI/Flight and are in ocean transit (or if it's air tracking)
    const isEligibleOcean = this.shipment?.current_milestone === 'OCEAN_TRANSIT' && this.shipment?.vessel_mmsi;
    const isEligibleAir = this.shipment?.transport_mode === 'AIR' && this.shipment?.vessel_mmsi;

    if (!isEligibleOcean && !isEligibleAir) {
      return;
    }

    const publicId = this.shipment!.public_id;

    this.pollingInterval = setInterval(() => {
      this.shipmentService.getShipmentById(publicId).subscribe({
        next: (updated) => {
          if (!this.shipment) return;
          const latChanged = updated.current_lat !== this.shipment.current_lat;
          const lngChanged = updated.current_lng !== this.shipment.current_lng;

          if (latChanged || lngChanged) {
            this.shipment.current_lat = updated.current_lat;
            this.shipment.current_lng = updated.current_lng;
            this.renderMarker();
          }
        },
        error: () => {} // silently ignore polling errors
      });
    }, 5000);
  }
}
