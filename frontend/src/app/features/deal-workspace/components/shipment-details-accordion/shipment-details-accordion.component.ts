import { Component, Input, Output, EventEmitter, OnInit } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { ApiService } from '../../../../core/services/api.service';

@Component({
  selector: 'app-shipment-details-accordion',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './shipment-details-accordion.component.html',
  styleUrls: ['./shipment-details-accordion.component.css']
})
export class ShipmentDetailsAccordionComponent implements OnInit {
  @Input() isExpanded = false;
  @Input() product!: LeadProduct;
  @Input() savingStatus: 'idle' | 'saving' | 'saved' | 'error' = 'idle';

  @Output() toggleExpand = new EventEmitter<void>();
  @Output() shipmentChange = new EventEmitter<Partial<LeadProduct>>();

  formModel: Partial<LeadProduct> = {};

  constructor(private apiService: ApiService) {}

  ngOnInit() {
    this.formModel = {
      vessel_name: this.product?.vessel_name || '',
      voyage_number: this.product?.voyage_number || '',
      container_number: this.product?.container_number || '',
      seal_no: this.product?.seal_no || '',
      bl_awb_number: this.product?.bl_awb_number || '',
      notify_party_name: this.product?.notify_party_name || '',
      notify_party_address: this.product?.notify_party_address || '',
      gross_weight: this.product?.gross_weight,
      net_weight: this.product?.net_weight,
      weight_unit: this.product?.weight_unit || 'MT',
      total_packages: this.product?.total_packages,
      package_type: this.product?.package_type || '',
      shipping_marks: this.product?.shipping_marks || '',
      cbm: this.product?.cbm,
      container_type: this.product?.container_type || '20GP',
      manual_fx_rate: this.product?.manual_fx_rate,
      fx_rate_note: this.product?.fx_rate_note || '',
      bank_name: this.product?.bank_name || '',
      dimensions_cm: this.product?.dimensions_cm || ''
    };

    // Default state: expanded if any field is filled
    const hasData = Object.values(this.formModel).some(v => {
      if (typeof v === 'string') return v.trim().length > 0 && v !== 'MT' && v !== '20GP';
      return v !== null && v !== undefined && v !== 0;
    });
    if (hasData) {
      this.isExpanded = true;
    }
  }

  onSave() {
    this.shipmentChange.emit(this.formModel);
  }
}
