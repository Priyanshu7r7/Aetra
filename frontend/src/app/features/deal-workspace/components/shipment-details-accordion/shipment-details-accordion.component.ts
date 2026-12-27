import { Component, Input, Output, EventEmitter, OnInit, OnChanges, SimpleChanges, ChangeDetectorRef, HostListener } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { timeout, finalize } from 'rxjs/operators';
import { LeadProduct } from '../../../../core/models/lead-product.interface';
import { ApiService } from '../../../../core/services/api.service';
import { ToastService } from '../../../../core/services/toast.service';
import { CustomSelectComponent } from '../../../../shared/components/custom-select/custom-select';
import { ShipmentTraceabilityComponent } from '../shipment-traceability/shipment-traceability.component';
import { NormalizeInputDirective } from '../../../../shared/directives/normalize-input.directive';
import {
  cleanSingleLine,
  normalizeCodeUpper,
  normalizeCompactCode,
  normalizeEntityTitle,
  normalizeSentence,
  normalizeSmartTitle
} from '../../../../core/utils/text-normalize.util';
import { CargoMathService } from '../../../../core/services/cargo-math.service';
import { ContainerAllocatorService } from '../../../../core/services/container-allocator.service';
import { CargoValidationService } from '../../../../core/services/cargo-validation.service';
import {
  MODE_EQUIPMENT_MAP,
  STANDARD_PACKAGING_OPTIONS
} from '../../../../core/constants/cargo-registries.constants';
import {
  AnomalyReport,
  ContainerPayloadReport,
  CargoValidationSummary
} from '../../../../core/models/cargo-spec.interface';

@Component({
  selector: 'app-shipment-details-accordion',
  standalone: true,
  imports: [CommonModule, FormsModule, CustomSelectComponent, ShipmentTraceabilityComponent, NormalizeInputDirective],
  templateUrl: './shipment-details-accordion.component.html',
  styleUrls: ['./shipment-details-accordion.component.css']
})
export class ShipmentDetailsAccordionComponent implements OnInit, OnChanges {
  @Input() isExpanded = false;
  @Input() product!: LeadProduct;
  @Input() savingStatus: 'idle' | 'saving' | 'saved' | 'error' = 'idle';
  @Input() hideBlInput = false;
  @Input() externalBlNumber = '';

  @Output() toggleExpand = new EventEmitter<void>();
  @Output() shipmentChange = new EventEmitter<Partial<LeadProduct>>(); // Deprecated use, now we emit when anything changes
  @Output() blAwbLoaded = new EventEmitter<string>();

  shipments: any[] = [];
  selectedShipmentIndex: number = -1;
  formModel: any = {};
  isCreatingNew: boolean = false;
  remainingQty: number = 0;
  isSwitchingTab: boolean = false;
  previousWeightUnit: string = 'KG';

  // Professional Delete Confirmation Modal State
  showDeleteConfirmModal: boolean = false;
  isDeleting: boolean = false;
  shipmentToDeleteNumber: number | string = 0;
  shipmentToDeleteQty: number = 0;

  TRANSPORT_MODES = ['Sea', 'Air', 'Road', 'Livestock Carrier (Sea)'];
  VGM_METHODS = ['Method 1 — Weighing', 'Method 2 — Calculation'];
  WEIGHT_UNITS = ['MT', 'KG', 'LBS'];
  quantityUnits: any[] = [
    { label: 'Bags', value: 'Bags' },
    { label: 'KG', value: 'KG' },
    { label: 'MT', value: 'MT' },
    { label: 'Cartons', value: 'Cartons' },
    { label: 'Pieces', value: 'Pieces' },
    { label: 'Units', value: 'Units' },
    { label: 'Boxes', value: 'Boxes' },
    { label: 'Drums', value: 'Drums' },
    { label: 'Pallets', value: 'Pallets' },
    { label: 'Bales', value: 'Bales' }
  ];
  packSizeUnits: any[] = [
    { label: 'KG', value: 'KG' },
    { label: 'MT', value: 'MT' },
    { label: 'Liters', value: 'Liters' },
    { label: 'Grams', value: 'Grams' },
    { label: 'LBS', value: 'LBS' }
  ];

  /**
   * Strict Mode-to-Equipment Contract:
   * Equipment choices are strictly filtered by the active transport mode.
   * Zero guessing or cross-field sniffing.
   */
  get availableContainerTypes(): readonly string[] {
    const mode = (this.formModel?.transport_mode || 'Sea').trim();
    return MODE_EQUIPMENT_MAP[mode] || MODE_EQUIPMENT_MAP['Sea'];
  }

  // Backward compatibility alias for template
  get CONTAINER_TYPES(): any[] {
    return [...this.availableContainerTypes];
  }
  
  pkgTypes: any[] = [
    { label: '-- None --', value: '' },
    ...STANDARD_PACKAGING_OPTIONS.map(opt => ({ label: opt.label, value: opt.value }))
  ];

  get isCommodityDeal(): boolean {
    const u = (this.product?.estimated_qty_unit || '').trim().toLowerCase();
    return ['kg', 'mt', 'ton', 'tons', 'mts', 'lbs', 'lb', 'g', 'gram', 'grams', 'liters', 'liter', 'l', 'barrels', 'barrel', 'bbl'].includes(u);
  }

  get currentWeightUnit(): string {
    return (this.formModel?.weight_unit || this.product?.weight_unit || 'KG').trim().toUpperCase();
  }

  getDefaultPackSizeUnit(): string {
    const u = (this.product?.estimated_qty_unit || '').trim().toLowerCase();
    if (['g', 'gram', 'grams'].includes(u)) return 'Grams';
    if (['lbs', 'lb'].includes(u)) return 'LBS';
    return 'KG';
  }

  getWeightMultiplier(unit: string): number {
    return this.cargoMath.getWeightMultiplier(unit);
  }

  isLivestockContainer(type?: string): boolean {
    const t = (type || '').toLowerCase();
    return t.includes('livestock') || t.includes('deck pen');
  }

  onContainerTypeChange(container: any): void {
    if (this.isLivestockContainer(container?.type)) {
      container.tare_weight = 0;
    } else if (container.tare_weight === 0) {
      container.tare_weight = '';
    }
  }

  onTransportModeChange(): void {
    const validEquipment = this.availableContainerTypes;
    if (this.formModel.containers_data && this.formModel.containers_data.length > 0) {
      this.formModel.containers_data.forEach((c: any) => {
        if (!validEquipment.includes(c.type)) {
          c.type = validEquipment.length > 0 ? validEquipment[0] : "20' Standard (20GP)";
          if (this.isLivestockContainer(c.type)) {
            c.tare_weight = 0;
          } else if (c.tare_weight === 0) {
            c.tare_weight = '';
          }
        }
      });
    }
    this.cdr.markForCheck();
  }

  onHeaderPackageTypeChange(): void {
    if (this.formModel.line_items && this.formModel.line_items.length === 1) {
      this.formModel.line_items[0].pkg_type = this.formModel.package_type;
    }
    this.syncDownToLineItem();
  }

  onHeaderCustomTareChange(): void {
    if (this.formModel.line_items && this.formModel.line_items.length === 1) {
      this.formModel.line_items[0].custom_tare_kg = this.formModel.custom_tare_kg;
    }
    this.autoSumTotals();
  }

  constructor(
    private apiService: ApiService,
    private toast: ToastService,
    private cdr: ChangeDetectorRef,
    public cargoMath: CargoMathService,
    public containerAllocator: ContainerAllocatorService,
    public cargoValidation: CargoValidationService
  ) {}

  @HostListener('document:keydown.escape')
  onEscape() {
    if (this.showDeleteConfirmModal && !this.isDeleting) {
      this.cancelDelete();
    }
  }

  ngOnInit() {
    if (this.product?.id) {
      this.loadShipments();
    }
  }

  ngOnChanges(changes: SimpleChanges) {
    if (changes['product'] && this.product?.id) {
      const prev = changes['product'].previousValue;
      const prevId = prev?.id;
      const routeChanged = prev && (
        prev.destination_port !== this.product.destination_port ||
        prev.loading_port !== this.product.loading_port ||
        prev.destination_country !== this.product.destination_country
      );
      if (!prevId || prevId !== this.product.id || this.shipments.length === 0 || (routeChanged && !this.isCreatingNew)) {
        this.loadShipments();
      } else {
        if (this.isCreatingNew && routeChanged) {
          this.formModel.port_of_discharge = this.product.destination_port || '';
          this.formModel.port_of_loading = this.product.loading_port || '';
        }
        this.calculateRemainingQty();
        this.cdr.markForCheck();
      }
    }
    if (changes['externalBlNumber'] && this.formModel && !changes['externalBlNumber'].firstChange) {
      this.formModel.bl_awb_number = this.externalBlNumber;
    }
  }

  loadShipments(targetIndex?: number) {
    const leadId = this.product?.lead_id || (this.product as any)?.leadId;
    if (!leadId || !this.product?.id) return;

    this.apiService.getProductShipments(leadId, this.product.id).subscribe({
      next: (res) => {
        this.shipments = Array.isArray(res) ? res : [];
        this.calculateRemainingQty();
        if (this.shipments.length > 0) {
          this.isExpanded = true;
          const idx = targetIndex !== undefined 
            ? Math.max(0, Math.min(targetIndex, this.shipments.length - 1))
            : (this.selectedShipmentIndex >= 0 ? Math.min(this.selectedShipmentIndex, this.shipments.length - 1) : 0);
          this.selectShipment(idx, true);
        } else {
          // If no shipments, start a new one automatically
          this.startNewShipment();
        }
        this.cdr.markForCheck();
      },
      error: (err) => {
        console.error('Error fetching shipments', err);
        this.cdr.markForCheck();
      }
    });
  }

  calculateRemainingQty() {
    let totalAllocated = 0;
    this.shipments.forEach(s => {
      totalAllocated += (Number(s.shipment_qty) || 0);
    });
    this.remainingQty = (Number(this.product.estimated_qty) || 0) - totalAllocated;
  }

  selectShipment(index: number, force: boolean = false) {
    if (!this.shipments || index < 0 || index >= this.shipments.length) return;
    if (!force && this.selectedShipmentIndex === index && !this.isCreatingNew && this.formModel?.id === this.shipments[index]?.id) {
      return;
    }

    const isInitial = !this.formModel || Object.keys(this.formModel).length === 0;
    if (!isInitial) {
      this.isSwitchingTab = true;
    }

    this.selectedShipmentIndex = index;
    this.isCreatingNew = false;
    const s = this.shipments[index];
    this.formModel = { ...s };
    this.blAwbLoaded.emit(this.formModel.bl_awb_number || '');
    this.previousWeightUnit = (this.formModel.weight_unit || this.product?.weight_unit || 'KG').trim().toUpperCase();
    this.formModel.also_notify_name = s.also_notify_name || '';
    this.formModel.also_notify_address = s.also_notify_address || '';
    this.formModel.traceability_mode = s.traceability_mode || 'NONE';
    this.formModel.traceability_ref = s.traceability_ref || '';
    this.formModel.traceability_meta = s.traceability_meta || null;
    const isHaz = s.is_hazardous || (!s.id && !!this.product?.is_hazardous);
    this.formModel.is_hazardous = isHaz;
    this.formModel.un_number = s.un_number || (isHaz ? this.product?.un_number : '') || '';
    this.formModel.imdg_class = s.imdg_class || (isHaz ? this.product?.imdg_class : '') || '';
    this.formModel.packing_group = s.packing_group || (isHaz ? this.product?.packing_group : '') || '';
    this.formModel.dg_proper_shipping_name = s.dg_proper_shipping_name || (isHaz ? this.product?.dg_proper_shipping_name : '') || '';
    this.formModel.dg_emergency_contact = s.dg_emergency_contact || (isHaz ? this.product?.dg_emergency_contact : '') || '';
    // Ensure JSON arrays are arrays
    this.formModel.containers_data = Array.isArray(s.containers_data) ? s.containers_data : [];

    // Ensure valid equipment strictly adhering to transport mode
    const validEquipment = this.availableContainerTypes;
    if (this.formModel.containers_data && this.formModel.containers_data.length > 0) {
      this.formModel.containers_data.forEach((c: any) => {
        if (c.type && !validEquipment.includes(c.type)) {
          c.type = validEquipment[0] || "20' Standard (20GP)";
          if (this.isLivestockContainer(c.type)) {
            c.tare_weight = 0;
          } else if (c.tare_weight === 0) {
            c.tare_weight = '';
          }
        }
      });
    }

    if (this.formModel.package_type) {
      if (this.formModel.package_type === '50kg PP Bags') {
        this.formModel.package_type = 'PP Bags';
      } else {
        const spec = this.cargoMath.getPackagingSpec(this.formModel.package_type);
        if (spec && spec.code !== 'CUSTOM_PKG') {
          this.formModel.package_type = spec.name;
        }
      }
    }
    this.formModel.line_items = (Array.isArray(s.line_items) ? s.line_items : []).map((li: any) => {
      const defaultUnit = this.getDefaultPackSizeUnit();
      const existingUnit = li.unit && ['KG', 'MT', 'Grams', 'LBS'].includes(li.unit) ? li.unit : defaultUnit;
      let unitsPerPkg = Number(li.units_per_pkg) || 0;
      if (this.isCommodityDeal && unitsPerPkg <= 1) {
        const pkgs = Number(li.pkgs) || 0;
        const net = Number(li.net_weight) || 0;
        if (pkgs > 0 && net > 0) {
          unitsPerPkg = Math.round(net / pkgs);
        } else {
          unitsPerPkg = 50;
        }
      }
      let pkgType = li.pkg_type || '';
      if (pkgType === '50kg PP Bags') {
        pkgType = 'PP Bags';
      }
      return {
        ...li,
        pkg_type: pkgType,
        units_per_pkg: unitsPerPkg || (this.isCommodityDeal ? 50 : 1),
        pack_size_unit: li.pack_size_unit || existingUnit,
        unit: li.unit || (this.isCommodityDeal ? existingUnit : (this.product?.estimated_qty_unit || 'Pieces'))
      };
    });

    if (!isInitial) {
      setTimeout(() => {
        this.isSwitchingTab = false;
        this.cdr.markForCheck();
      }, 220);
    } else {
      this.isSwitchingTab = false;
    }
    this.cdr.markForCheck();
  }

  startNewShipment() {
    if (this.isCreatingNew) return;
    this.isSwitchingTab = true;
    this.isCreatingNew = true;
    this.selectedShipmentIndex = -1;

    let rawPkg = this.product.package_type || this.product.packaging_type || '';
    if (rawPkg === '50kg PP Bags') rawPkg = 'PP Bags';
    const spec = this.cargoMath.getPackagingSpec(rawPkg);
    const resolvedPkg = (spec && spec.code !== 'CUSTOM_PKG') ? spec.name : (rawPkg || 'PP Bags');

    const defaultMode = (this.product.transport_mode || 'Sea').trim();
    const validEquipment = MODE_EQUIPMENT_MAP[defaultMode] || MODE_EQUIPMENT_MAP['Sea'];
    const initialContainer = validEquipment[0] || "20' Standard (20GP)";

    this.formModel = {
      transport_mode: defaultMode,
      vgm_method: 'Method 2 — Calculation',
      weight_unit: this.product.weight_unit || this.product.estimated_qty_unit || 'KG',
      container_type: initialContainer,
      port_of_loading: this.product.loading_port || '',
      port_of_discharge: this.product.destination_port || '',
      package_type: resolvedPkg,
      custom_tare_kg: (this.product as any)?.custom_tare_kg || (this.product?.category_data as any)?.custom_tare_kg || '',
      bank_name: this.product.bank_name || '',
      // Pre-populate packaging/weight fields with remaining unallocated balance
      gross_weight: this.remainingQty > 0 ? this.remainingQty : (this.product.gross_weight || ''),
      net_weight: this.remainingQty > 0 ? this.remainingQty : (this.product.net_weight || ''),
      total_packages: this.product.total_packages || '',
      shipping_marks: this.product.shipping_marks || '',
      cbm: this.product.cbm || '',
      dimensions_cm: this.product.dimensions_cm || '',
      notify_party_name: this.product.notify_party_name || '',
      notify_party_address: this.product.notify_party_address || '',
      also_notify_name: this.product.also_notify_name || '',
      also_notify_address: this.product.also_notify_address || '',
      is_hazardous: this.product.is_hazardous || false,
      un_number: this.product.un_number || '',
      imdg_class: this.product.imdg_class || '',
      packing_group: this.product.packing_group || '',
      dg_proper_shipping_name: this.product.dg_proper_shipping_name || '',
      dg_emergency_contact: this.product.dg_emergency_contact || '',
      vessel_name: this.product.vessel_name || '',
      voyage_number: this.product.voyage_number || '',
      bl_awb_number: this.product.bl_awb_number || '',
      traceability_mode: 'NONE',
      traceability_ref: '',
      traceability_meta: null,
      containers_data: [],
      line_items: []
    };
    this.previousWeightUnit = (this.formModel.weight_unit || 'KG').trim().toUpperCase();
    this.isExpanded = true;
    setTimeout(() => {
      this.isSwitchingTab = false;
    }, 220);
  }

  setHazardous(val: boolean) {
    this.formModel.is_hazardous = val;
    if (val && !this.formModel.un_number && this.product?.un_number) {
      this.formModel.un_number = this.product.un_number;
      this.formModel.imdg_class = this.formModel.imdg_class || this.product.imdg_class || '';
      this.formModel.packing_group = this.formModel.packing_group || this.product.packing_group || '';
      this.formModel.dg_proper_shipping_name = this.formModel.dg_proper_shipping_name || this.product.dg_proper_shipping_name || '';
      this.formModel.dg_emergency_contact = this.formModel.dg_emergency_contact || this.product.dg_emergency_contact || '';
    }
    this.cdr.markForCheck();
  }

  onSave() {
    this.savingStatus = 'saving';
    this.cdr.markForCheck();
    
    // DSA LEDGER VALIDATION ON FRONTEND (to prevent bad API calls)
    let currentTotal = 0;
    this.shipments.forEach((s, idx) => {
      if (idx !== this.selectedShipmentIndex) {
        currentTotal += (Number(s.shipment_qty) || 0);
      }
    });
    
    const newAllocated = Number(this.formModel.shipment_qty) || 0;
    const estQty = Number(this.product.estimated_qty) || 0;
    
    if ((currentTotal + newAllocated) > estQty) {
      this.toast.warning(`Allocation exceeded: You cannot allocate ${newAllocated} ${this.product.estimated_qty_unit}. Only ${(estQty - currentTotal).toFixed(2)} remaining!`);
      this.savingStatus = 'error';
      this.cdr.markForCheck();
      setTimeout(() => {
        this.savingStatus = 'idle';
        this.cdr.markForCheck();
      }, 3000);
      return;
    }

    // Sanitize header text & numerical fields to prevent Go/Postgres cast errors or stale casing
    if (this.formModel) {
      this.formModel.purchase_order_ref = normalizeCodeUpper(this.formModel.purchase_order_ref);
      this.formModel.vessel_name = normalizeEntityTitle(this.formModel.vessel_name);
      this.formModel.voyage_number = normalizeCodeUpper(this.formModel.voyage_number);
      this.formModel.bl_awb_number = normalizeCompactCode(this.formModel.bl_awb_number);
      this.formModel.shipping_marks = normalizeCodeUpper(this.formModel.shipping_marks);
      this.formModel.notify_party_name = normalizeEntityTitle(this.formModel.notify_party_name);
      this.formModel.notify_party_address = normalizeSentence(this.formModel.notify_party_address);
      this.formModel.also_notify_name = normalizeEntityTitle(this.formModel.also_notify_name);
      this.formModel.also_notify_address = normalizeSentence(this.formModel.also_notify_address);
      this.formModel.bank_name = normalizeEntityTitle(this.formModel.bank_name);
      this.formModel.un_number = normalizeCompactCode(this.formModel.un_number);
      this.formModel.dg_emergency_contact = cleanSingleLine(this.formModel.dg_emergency_contact);
      if (Array.isArray(this.formModel.containers_data)) {
        this.formModel.containers_data.forEach((c: any) => {
          if (c?.container_no) c.container_no = normalizeCompactCode(c.container_no);
          if (c?.seal_no) c.seal_no = normalizeCodeUpper(c.seal_no);
        });
      }
      if (Array.isArray(this.formModel.line_items)) {
        this.formModel.line_items.forEach((li: any) => {
          if (li?.shipping_marks) li.shipping_marks = normalizeCodeUpper(li.shipping_marks);
          if (li?.description) li.description = normalizeSmartTitle(li.description);
        });
      }
    }
    ['shipment_qty', 'gross_weight', 'net_weight', 'total_packages', 'cbm'].forEach(field => {
      if (this.formModel[field] === '' || this.formModel[field] === null || this.formModel[field] === undefined) {
        this.formModel[field] = 0;
      } else {
        this.formModel[field] = Number(this.formModel[field]) || 0;
      }
    });

    // Sanitize numerical fields to prevent Go backend JSON Unmarshal errors
    if (this.formModel.line_items) {
      this.formModel.line_items.forEach((item: any) => {
        ['quantity', 'gross_weight', 'net_weight', 'cbm', 'units_per_pkg', 'pkgs'].forEach(field => {
          if (item[field] === "") {
            item[field] = 0;
          } else if (item[field] !== null && item[field] !== undefined) {
            item[field] = Number(item[field]) || 0;
          }
        });
        if (this.isCommodityDeal) {
          item.unit = item.pack_size_unit || 'KG';
          if (!item.quantity || item.quantity <= 0) {
            item.quantity = item.pkgs || 0;
          }
        }
      });
    }

    const leadId = this.product?.lead_id || (this.product as any)?.leadId;
    if (!leadId || !this.product?.id) {
      this.savingStatus = 'error';
      this.cdr.markForCheck();
      this.toast.error('Unable to locate deal or product');
      setTimeout(() => {
        this.savingStatus = 'idle';
        this.cdr.markForCheck();
      }, 3000);
      return;
    }

    if (this.isCreatingNew) {
      this.apiService.createProductShipment(leadId, this.product.id, this.formModel).subscribe({
        next: (res) => {
          this.savingStatus = 'saved';
          this.cdr.markForCheck();
          this.isCreatingNew = false;
          this.selectedShipmentIndex = -1; // Forces selectShipment(0) to reload the exact state
          this.loadShipments();
          this.shipmentChange.emit({ ...this.formModel, _shipmentCount: this.shipments.length }); // tell parent to refresh
          this.toast.success('Partial shipment created successfully');
          setTimeout(() => {
            this.savingStatus = 'idle';
            this.cdr.markForCheck();
          }, 2500);
        },
        error: (err) => {
          console.error('Failed to create shipment:', err);
          this.savingStatus = 'error';
          this.cdr.markForCheck();
          this.toast.error(err.error?.error || 'Failed to create shipment');
          setTimeout(() => {
            this.savingStatus = 'idle';
            this.cdr.markForCheck();
          }, 3000);
        }
      });
    } else {
      const shipmentId = this.shipments[this.selectedShipmentIndex].id;
      this.apiService.updateProductShipment(leadId, this.product.id, shipmentId, this.formModel).subscribe({
        next: (res) => {
          this.savingStatus = 'saved';
          this.cdr.markForCheck();
          this.loadShipments();
          this.shipmentChange.emit({ ...this.formModel, _shipmentCount: this.shipments.length });
          this.toast.success('Shipment updated successfully');
          setTimeout(() => {
            this.savingStatus = 'idle';
            this.cdr.markForCheck();
          }, 2500);
        },
        error: (err) => {
          console.error('Failed to update shipment:', err);
          this.savingStatus = 'error';
          this.cdr.markForCheck();
          this.toast.error(err.error?.error || 'Failed to update shipment');
          setTimeout(() => {
            this.savingStatus = 'idle';
            this.cdr.markForCheck();
          }, 3000);
        }
      });
    }
  }

  deleteShipment() {
    if (this.isCreatingNew) {
      if (this.shipments.length > 0) {
        this.selectShipment(0, true);
      }
      return;
    }
    
    if (!this.shipments || this.selectedShipmentIndex < 0 || this.selectedShipmentIndex >= this.shipments.length) {
      return;
    }

    const currentShipment = this.shipments[this.selectedShipmentIndex];
    this.shipmentToDeleteNumber = currentShipment?.shipment_code || (this.selectedShipmentIndex + 1);
    this.shipmentToDeleteQty = Number(currentShipment?.shipment_qty) || 0;
    this.showDeleteConfirmModal = true;
  }

  cancelDelete() {
    this.showDeleteConfirmModal = false;
  }

  confirmDeleteShipment() {
    if (this.selectedShipmentIndex < 0 || this.selectedShipmentIndex >= this.shipments.length) {
      this.showDeleteConfirmModal = false;
      return;
    }

    const leadId = this.product?.lead_id || (this.product as any)?.leadId;
    const productId = this.product?.id;
    const shipment = this.shipments[this.selectedShipmentIndex];
    const shipmentId = shipment?.id;
    const deletedNum = shipment?.shipment_code || (this.selectedShipmentIndex + 1);

    if (!leadId || !productId || !shipmentId) {
      this.showDeleteConfirmModal = false;
      this.toast.error('Unable to locate shipment identifiers');
      return;
    }

    this.isDeleting = true;
    this.cdr.markForCheck();

    this.apiService.deleteProductShipment(leadId, productId, shipmentId)
      .pipe(
        timeout(10000),
        finalize(() => {
          this.isDeleting = false;
          this.showDeleteConfirmModal = false;
          this.cdr.markForCheck();
        })
      )
      .subscribe({
        next: () => {
          this.toast.success(`Partial Shipment #${deletedNum} deleted successfully`);
          const targetIdx = Math.max(0, this.selectedShipmentIndex - 1);
          this.loadShipments(targetIdx);
          this.shipmentChange.emit();
        },
        error: (err) => {
          console.error('Failed to delete shipment', err);
          const msg = err.name === 'TimeoutError'
            ? 'Deletion request timed out. Please verify your connection.'
            : (err.error?.error || 'Failed to delete partial shipment');
          this.toast.error(msg);
        }
      });
  }

  get dynamicContainerOptions(): any[] {
    const opts: any[] = [{ label: '-- None --', value: '' }];
    if (this.formModel.containers_data) {
      this.formModel.containers_data.forEach((c: any) => {
        const val = c.container_no || '';
        const isPen = this.isLivestockContainer(c.type);
        const prefix = isPen ? 'Pen: ' : '';
        const fallback = isPen ? 'Unnamed Pen' : 'Unnamed Container';
        const label = val ? `${prefix}${val}` : fallback;
        opts.push({ label: label, value: val });
      });
    }
    return opts;
  }

  addContainer() {
    if (!this.formModel.containers_data) {
      this.formModel.containers_data = [];
    }
    const available = this.availableContainerTypes;
    const initialType = available.length > 0 ? available[0] : "20' Standard (20GP)";
    const isPen = this.isLivestockContainer(initialType);
    this.formModel.containers_data.push({
      container_no: "",
      seal_no: "",
      tare_weight: isPen ? 0 : "",
      type: initialType
    });
  }

  removeContainer(index: number) {
    if (this.formModel.containers_data) {
      this.formModel.containers_data.splice(index, 1);
    }
  }

  addLineItem() {
    if (!this.formModel.line_items) {
      this.formModel.line_items = [];
    }

    let usedGross = 0;
    let usedNet = 0;
    let usedPkgs = 0;
    let usedCbm = 0;

    this.formModel.line_items.forEach((item: any) => {
      usedGross += Number(item.gross_weight) || 0;
      usedNet += Number(item.net_weight) || 0;
      usedPkgs += Number(item.pkgs) || 0;
      usedCbm += Number(item.cbm) || 0;
    });

    const remGross = Math.max(0, (Number(this.formModel.gross_weight) || 0) - usedGross);
    const remNet = Math.max(0, (Number(this.formModel.net_weight) || 0) - usedNet);
    const remPkgs = Math.max(0, (Number(this.formModel.total_packages) || 0) - usedPkgs);
    const remCbm = Math.max(0, (Number(this.formModel.cbm) || 0) - usedCbm);

    const defaultUnit = this.getDefaultPackSizeUnit();
    this.formModel.line_items.push({
      description: this.product.product_name || "", 
      hs_code: this.product.hs_code || "", 
      container_no: "", 
      pkgs: remPkgs > 0 ? remPkgs : "", 
      pack_size_unit: defaultUnit,
      unit: this.isCommodityDeal ? defaultUnit : (this.product.estimated_qty_unit || 'Pieces'),
      pkg_type: this.product.packaging_type || (this.isCommodityDeal ? 'PP Bags' : 'Cartons'), 
      custom_tare_kg: (this.product as any)?.custom_tare_kg || (this.product?.category_data as any)?.custom_tare_kg || "",
      units_per_pkg: this.isCommodityDeal ? 50 : 1, 
      gross_weight: remGross > 0 ? remGross : "", 
      net_weight: remNet > 0 ? remNet : "", 
      dimensions: "", 
      cbm: remCbm > 0 ? remCbm : "", 
      shipping_marks: this.product.shipping_marks || ""
    });
  }

  removeLineItem(index: number) {
    if (this.formModel.line_items) {
      this.formModel.line_items.splice(index, 1);
      this.autoSumTotals();
    }
  }

  onPackSizeChange(item: any) {
    if (this.isCommodityDeal) {
      const pkgs = Number(item.pkgs) || 0;
      const packVal = Number(item.units_per_pkg) || 0;
      const packUnit = item.pack_size_unit || 'KG';
      const pkgType = item.pkg_type || 'PP Bags';

      if (packVal > 0 && pkgs > 0) {
        const norm = this.cargoMath.normalizeCommodity(
          pkgs,
          packVal,
          packUnit,
          pkgType,
          this.currentWeightUnit
        );
        item.net_weight = norm.displayNet;

        // Check if existing gross weight is empty, less than net, or anomalous
        const anomaly = this.cargoMath.detectAnomaly(
          pkgs,
          norm.displayNet,
          Number(item.gross_weight) || 0,
          pkgType,
          this.currentWeightUnit
        );

        if (!item.gross_weight || Number(item.gross_weight) < norm.displayNet || anomaly.isAnomaly) {
          item.gross_weight = norm.displayGross;
        }
      }
      item.quantity = pkgs;
    } else {
      const itemsPerPack = Number(item.units_per_pkg) || 1;
      const pkgs = Number(item.pkgs) || 0;
      item.quantity = pkgs * itemsPerPack;
    }
    this.autoSumTotals();
  }

  onPackagesChange(item: any) {
    this.onPackSizeChange(item);
  }

  onNetWeightChange(item: any) {
    if (this.isCommodityDeal) {
      const packVal = Number(item.units_per_pkg) || 0;
      const netVal = Number(item.net_weight) || 0;
      const packMult = this.cargoMath.getWeightMultiplier(item.pack_size_unit);
      const targetMult = this.cargoMath.getWeightMultiplier(this.currentWeightUnit);
      const netBaseKg = netVal * targetMult;
      const singlePackKg = packVal * packMult;
      if (singlePackKg > 0 && netBaseKg > 0 && (!item.pkgs || Number(item.pkgs) === 0)) {
        item.pkgs = Math.round(netBaseKg / singlePackKg);
        item.quantity = item.pkgs;
      }
      const anomaly = this.cargoMath.detectAnomaly(
        item.pkgs || 0,
        netVal,
        Number(item.gross_weight) || 0,
        item.pkg_type || '',
        this.currentWeightUnit
      );
      if (!item.gross_weight || Number(item.gross_weight) < netVal || anomaly.isAnomaly) {
        item.gross_weight = this.cargoMath.calculateExpectedGross(
          item.pkgs || 0,
          netVal,
          item.pkg_type || '',
          this.currentWeightUnit
        );
      }
    }
    this.autoSumTotals();
  }

  onPackSizeUnitChange(item: any) {
    this.onPackSizeChange(item);
  }

  onWeightUnitChange() {
    const newUnit = (this.formModel.weight_unit || 'KG').trim().toUpperCase();
    const oldUnit = (this.previousWeightUnit || 'KG').trim().toUpperCase();

    if (this.formModel.line_items && this.formModel.line_items.length > 0) {
      this.formModel.line_items.forEach((item: any) => {
        this.onPackSizeChange(item);
      });
      this.autoSumTotals();
    } else if (oldUnit !== newUnit) {
      // Header-only weight conversion: dynamically recalculate gross and net weights
      const oldMult = this.cargoMath.getWeightMultiplier(oldUnit);
      const newMult = this.cargoMath.getWeightMultiplier(newUnit);
      if (newMult > 0) {
        if (this.formModel.gross_weight) {
          const grossBaseKg = Number(this.formModel.gross_weight) * oldMult;
          this.formModel.gross_weight = Number((grossBaseKg / newMult).toFixed(3));
        }
        if (this.formModel.net_weight) {
          const netBaseKg = Number(this.formModel.net_weight) * oldMult;
          this.formModel.net_weight = Number((netBaseKg / newMult).toFixed(3));
        }
      }
    }
    this.previousWeightUnit = newUnit;
  }

  /**
   * Diagnostic anomaly detection for a single line item.
   */
  getLineAnomaly(item: any): AnomalyReport {
    const customTare = item.custom_tare_kg || this.product?.custom_tare_kg || (this.product?.category_data as any)?.custom_tare_kg;
    return this.cargoMath.detectAnomaly(
      Number(item.pkgs) || Number(item.quantity) || 0,
      Number(item.net_weight) || 0,
      Number(item.gross_weight) || 0,
      item.pkg_type || '',
      this.currentWeightUnit,
      customTare ? Number(customTare) : undefined
    );
  }

  /**
   * 1-Click Action: corrects gross weight anomaly to mathematically expected tare.
   */
  fixGrossAnomaly(item: any) {
    const anomaly = this.getLineAnomaly(item);
    if (anomaly.expectedDisplayGross !== undefined) {
      item.gross_weight = anomaly.expectedDisplayGross;
      this.autoSumTotals();
      this.toast.success(`Gross weight adjusted to expected ${anomaly.expectedDisplayGross.toLocaleString()} ${this.currentWeightUnit}`);
      this.cdr.markForCheck();
    }
  }

  /**
   * Evaluates container payload overload for a line item.
   */
  getLineOverload(item: any): ContainerPayloadReport {
    return this.containerAllocator.evaluatePayload(
      Number(item.net_weight) || 0,
      Number(item.gross_weight) || 0,
      this.currentWeightUnit,
      item.container_type || this.formModel?.container_type
    );
  }

  /**
   * 1-Click Action: Symmetrical Greedy Auto-Split across k balanced containers.
   */
  autoSplitLine(itemIndex: number) {
    if (!this.formModel.line_items || itemIndex < 0 || itemIndex >= this.formModel.line_items.length) {
      return;
    }
    const item = this.formModel.line_items[itemIndex];
    const splitItems = this.containerAllocator.splitCommodityLineItem(
      item,
      this.currentWeightUnit,
      item.container_type || this.formModel?.container_type
    );

    if (splitItems.length > 1) {
      this.formModel.line_items.splice(itemIndex, 1, ...splitItems);
      // Ensure containers_data has enough container slots for all split items
      this.formModel.containers_data = this.containerAllocator.syncContainersData(
        this.formModel.containers_data,
        splitItems.length,
        this.formModel?.container_type || "20' Standard (20GP)"
      );
      this.autoSumTotals();
      this.toast.success(`Cargo split across ${splitItems.length} balanced containers (${splitItems[0].pkgs} packages each).`);
      this.cdr.markForCheck();
    }
  }

  /**
   * Composite shipment validation summary for real-time banner display.
   */
  get validationSummary(): CargoValidationSummary {
    return this.cargoValidation.validateShipment(this.formModel, this.isCommodityDeal);
  }

  autoSumTotals() {
    if (!this.formModel.line_items || this.formModel.line_items.length === 0) return;

    let totalGross = 0;
    let totalNet = 0;
    let totalPkgs = 0;
    let totalCbm = 0;

    let totalShipmentQty = 0;

    this.formModel.line_items.forEach((item: any) => {
      totalGross += Number(item.gross_weight) || 0;
      totalNet += Number(item.net_weight) || 0;
      totalPkgs += Number(item.pkgs) || 0;
      totalCbm += Number(item.cbm) || 0;
      
      if (!this.isCommodityDeal) {
        const unitsPerPkg = item.units_per_pkg ? Number(item.units_per_pkg) : 1;
        totalShipmentQty += (Number(item.pkgs) || 0) * unitsPerPkg;
      } else {
        const dealUnit = (this.product.estimated_qty_unit || 'KG').trim().toUpperCase();
        const activeUnit = this.currentWeightUnit;
        const netVal = Number(item.net_weight) || 0;
        if (dealUnit === activeUnit) {
          totalShipmentQty += netVal;
        } else {
          // Convert from activeUnit to dealUnit
          const baseKg = netVal * this.getWeightMultiplier(activeUnit);
          const dealMult = this.getWeightMultiplier(dealUnit);
          totalShipmentQty += (baseKg / dealMult);
        }
      }
    });

    if (totalGross > 0) this.formModel.gross_weight = Number(totalGross.toFixed(3));
    if (totalNet > 0) this.formModel.net_weight = Number(totalNet.toFixed(3));
    if (totalPkgs > 0) this.formModel.total_packages = totalPkgs;
    if (totalCbm > 0) this.formModel.cbm = Number(totalCbm.toFixed(3));
    if (totalShipmentQty > 0) this.formModel.shipment_qty = Number(totalShipmentQty.toFixed(3));
  }

  syncDownToLineItem() {
    if (this.formModel.line_items && this.formModel.line_items.length === 1) {
      this.formModel.line_items[0].gross_weight = this.formModel.gross_weight;
      this.formModel.line_items[0].net_weight = this.formModel.net_weight;
      this.formModel.line_items[0].pkgs = this.formModel.total_packages;
      this.formModel.line_items[0].cbm = this.formModel.cbm;
      this.formModel.line_items[0].pkg_type = this.formModel.package_type;
    }
  }

  trackByIndex(index: number, item: any): any {
    return index;
  }
}
