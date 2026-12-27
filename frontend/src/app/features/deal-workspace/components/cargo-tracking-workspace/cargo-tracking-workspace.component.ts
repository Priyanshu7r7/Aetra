import { Component, EventEmitter, Input, Output, OnChanges, SimpleChanges } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Shipment } from '../../../../core/services/shipment';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { ShipmentTimelineComponent } from '../../../shipments/components/shipment-timeline/shipment-timeline';
import { ShipmentDetailsAccordionComponent } from '../shipment-details-accordion/shipment-details-accordion.component';

@Component({
  selector: 'app-cargo-tracking-workspace',
  standalone: true,
  imports: [CommonModule, FormsModule, ShipmentTimelineComponent, ShipmentDetailsAccordionComponent],
  templateUrl: './cargo-tracking-workspace.component.html',
  styleUrls: ['./cargo-tracking-workspace.component.css']
})
export class CargoTrackingWorkspaceComponent implements OnChanges {
  @Input() product!: LeadProduct;
  @Input() activeShipment: Shipment | null = null;
  @Input() originName = '';
  @Input() destName = '';
  @Input() blNumber = '';
  @Input() isLinkingShipment = false;
  @Input() currentStage = 1;

  @Output() blNumberChange = new EventEmitter<string>();
  @Output() linkShipment = new EventEmitter<void>();
  @Output() shipmentChange = new EventEmitter<Partial<LeadProduct>>();

  localBl = '';

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['blNumber'] || changes['product']) {
      this.localBl = this.blNumber || this.product?.bl_awb_number || '';
    }
  }

  onBlInput(val: string): void {
    this.localBl = val;
    this.blNumberChange.emit(val);
  }
}
