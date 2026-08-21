import { Component, OnInit, inject, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ShipmentService, Shipment } from '../../../../core/services/shipment';
import { ShipmentTimelineComponent } from '../../components/shipment-timeline/shipment-timeline';

@Component({
  selector: 'app-shipment-dashboard',
  standalone: true,
  imports: [CommonModule, FormsModule, ShipmentTimelineComponent],
  templateUrl: './shipment-dashboard.html',
  styleUrls: ['./shipment-dashboard.css']
})
export class ShipmentDashboardComponent implements OnInit {
  private shipmentService = inject(ShipmentService);
  private cdr = inject(ChangeDetectorRef);

  searchBl = '';
  activeShipment: Shipment | null = null;
  recentShipments: Shipment[] = [];
  loading = false;
  initialLoading = true; // Track loading state for recent shipments
  error = '';

  ngOnInit(): void {
    this.loadRecentShipments();
  }

  loadRecentShipments(): void {
    this.initialLoading = true;
    this.shipmentService.getGlobalShipments().subscribe({
      next: (data) => {
        this.recentShipments = data || []; // Gorm might return null for empty slice
        this.initialLoading = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Failed to load recent shipments', err);
        this.initialLoading = false;
        this.cdr.detectChanges();
      }
    });
  }

  trackShipment(): void {
    if (!this.searchBl.trim()) return;
    
    this.loading = true;
    this.error = '';
    
    this.shipmentService.trackShipment(this.searchBl).subscribe({
      next: (shipment) => {
        this.activeShipment = shipment;
        this.loading = false;
        // Add to recents if not there
        if (!this.recentShipments.find(s => s.bl_number === shipment.bl_number)) {
          this.recentShipments.unshift(shipment);
        }
        this.cdr.detectChanges();
      },
      error: (err) => {
        this.error = 'Failed to find shipment or API error.';
        this.loading = false;
        this.cdr.detectChanges();
      }
    });
  }

  selectShipment(bl: string): void {
    this.searchBl = bl;
    this.trackShipment();
  }
}
