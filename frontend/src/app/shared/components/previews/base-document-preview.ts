import { Component, Input, Output, EventEmitter, OnInit, OnChanges, SimpleChanges, Directive } from '@angular/core';

export const TRADE_ALIAS_MAP: Record<string, string[]> = {
  seller_name: ['firm_company_name', 'shipper_name', 'exporter_name'],
  seller_address: ['firm_company_address', 'shipper_address', 'exporter_address'],
  seller_phone: ['firm_phone', 'shipper_phone', 'seller_contact'],
  seller_email: ['firm_email', 'shipper_email'],
  seller_bank_name: ['firm_bank_name', 'bank_name'],
  seller_bank_branch: ['firm_bank_branch', 'bank_branch'],
  seller_bank_account_no: ['firm_bank_account_no', 'bank_account_no'],
  seller_bank_swift: ['firm_bank_swift', 'bank_swift'],
  seller_bank_iban: ['firm_bank_iban', 'bank_iban'],
  seller_logo: ['firm_logo_path'],
  seller_stamp: ['firm_stamp_path'],
  seller_signature: ['firm_signature_path'],
  seller_tax_id: ['firm_tax_id_1', 'firm_iec_code', 'iec_code'],

  buyer_name: ['consignee_name', 'customer_name', 'importer_name'],
  buyer_address: ['consignee_address', 'importer_address'],
  buyer_phone: ['consignee_phone', 'mobile_no'],
  buyer_email: ['consignee_email'],
  buyer_tax_id: ['consignee_tax_id'],
  buyer_country: ['destination_country', 'country_of_destination'],

  port_of_loading: ['port_loading', 'pol'],
  port_of_discharge: ['port_discharge', 'pod', 'port_of_destination', 'destination_port'],
  final_destination: ['place_of_delivery'],
  vessel_name: ['vessel_flight_no', 'carrier_name'],
  voyage_number: ['voyage_no', 'flight_no'],
  bl_number: ['bl_awb_number', 'bill_of_lading_no', 'sea_waybill_no'],

  container_no: ['container_number'],
  seal_no: ['seal_number'],
  total_packages: ['number_of_packages', 'package_count'],
  package_type: ['packaging_unit', 'packaging_type'],
  gross_weight: ['gross_weight_kg', 'gw'],
  net_weight: ['net_weight_kg', 'nw'],
  shipping_marks: ['marks_and_numbers'],

  third_party_cert_no: ['third_party_cert_number', 'cert_number', 'compliance_cert_no'],
  third_party_cert_number: ['third_party_cert_no'],

  incoterm: ['incoterms', 'delivery_terms'],
  payment_terms: ['payment_method'],
  currency: ['target_currency'],
  total_value: ['total_amount', 'invoice_value'],
  contract_reference: ['sales_contract_no'],
  invoice_reference: ['export_invoice_no']
};

@Directive()
export class BaseDocumentPreviewComponent implements OnInit, OnChanges {
  @Input() doc: any;
  @Input() parsedData: any;
  @Input() inlineEditable: boolean = false;
  @Input() isFieldEditMode: boolean = false;
  @Output() fieldCommit = new EventEmitter<{ key: string; value: any }>();

  userMustFill: string[] = [];

  ngOnInit() {
    this.normalizeData();
    if (this.parsedData && this.parsedData.user_must_fill) {
      this.userMustFill = this.parsedData.user_must_fill;
    }
  }

  ngOnChanges(changes: SimpleChanges) {
    if (changes['parsedData'] && this.parsedData) {
      this.normalizeData();
    }
  }

  /**
   * O(K) single-pass normalization lens executed on document load.
   * Maps legacy database keys to canonical enterprise keys and vice-versa,
   * guaranteeing sub-millisecond O(1) resolution on every Angular change-detection tick.
   */
  private normalizeData() {
    if (!this.parsedData || typeof this.parsedData !== 'object') return;

    for (const [canonical, aliases] of Object.entries(TRADE_ALIAS_MAP)) {
      const canonVal = this.parsedData[canonical];
      const hasCanon = canonVal !== undefined && canonVal !== null && canonVal !== '' && canonVal !== '—';

      if (hasCanon) {
        for (const alias of aliases) {
          const aVal = this.parsedData[alias];
          if (aVal === undefined || aVal === null || aVal === '' || aVal === '—') {
            this.parsedData[alias] = canonVal;
          }
        }
      } else {
        // Find first valid alias
        for (const alias of aliases) {
          const aVal = this.parsedData[alias];
          if (aVal !== undefined && aVal !== null && aVal !== '' && aVal !== '—') {
            this.parsedData[canonical] = aVal;
            // Mirror to remaining aliases
            for (const otherAlias of aliases) {
              if (otherAlias !== alias && (!this.parsedData[otherAlias] || this.parsedData[otherAlias] === '—')) {
                this.parsedData[otherAlias] = aVal;
              }
            }
            break;
          }
        }
      }
    }
  }

  isDraft(): boolean {
    return this.doc && this.doc.status === 'draft';
  }

  getValue(key: string, fallback: string = '—'): string {
    if (!this.parsedData) return fallback;
    let val = this.parsedData[key];
    if (val === undefined || val === null || (typeof val === 'string' && (val.trim() === '' || val.trim() === '—'))) {
      // Dynamic fallback check in alias map
      const aliases = TRADE_ALIAS_MAP[key];
      if (aliases) {
        for (const alias of aliases) {
          const aVal = this.parsedData[alias];
          if (aVal !== undefined && aVal !== null && (typeof aVal !== 'string' || (aVal.trim() !== '' && aVal.trim() !== '—'))) {
            val = aVal;
            break;
          }
        }
      }
    }
    if (val === undefined || val === null || (typeof val === 'string' && (val.trim() === '' || val.trim() === '—'))) {
      return fallback;
    }
    if ((key === 'total_value' || key === 'unit_price') && typeof val === 'string') {
      const currency = (this.parsedData['currency'] || 'USD').replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
      val = val.replace(new RegExp(`(^\\s*${currency}\\s+|\\s+${currency}\\s*$)`, 'ig'), '').trim();
    }
    return val;
  }

  isFieldWaiting(key: string): boolean {
    if (!this.parsedData) return true;
    const val = this.getValue(key, '');
    
    // Check if empty or only whitespace or dash
    if (!val || val === '—') {
      return true;
    }

    // Check if in user_must_fill list
    if (this.userMustFill.includes(key)) {
      const strVal = String(val).toUpperCase();
      return strVal === 'TBA' || strVal === 'TO BE CONFIRMED' || strVal === '0' || strVal === '0.00';
    }

    return false;
  }

  getImageUrl(path: string | undefined): string | null {
    if (!path) return null;
    return `http://localhost:8080/${path}`;
  }

  isLC(): boolean {
    const pm = (this.getValue('payment_method', '') + ' ' + this.getValue('payment_terms', '')).toUpperCase();
    return pm.includes('LC') || pm.includes('LETTER OF CREDIT') || pm.includes('L/C');
  }

  isLcl(): boolean {
    const type = this.getValue('container_type', '');
    return type.toLowerCase().includes('lcl');
  }

  isExtraField(key: string): boolean {
    const extraFields = [
      'container_no', 'seal_no', 'bl_number', 'vessel_name', 
      'voyage_no', 'freight_terms', 'port_loading', 'port_discharge',
      'gross_weight', 'net_weight', 'total_packages',
      'package_type', 'dimensions_cm', 'cbm', 'number_of_packages'
    ];
    return extraFields.includes(key);
  }

  commitField(key: string, value: any): void {
    if (this.parsedData && typeof this.parsedData === 'object') {
      this.parsedData[key] = value;
    }
    this.fieldCommit.emit({ key, value });
  }

  getCommercialInvoiceRef(): string {
    const direct = this.getValue('commercial_invoice_ref', '');
    if (direct && direct !== this.doc?.doc_number) return direct;
    const ref = this.getValue('invoice_reference', '');
    if (ref && ref !== this.doc?.doc_number) return ref;
    const inv = this.getValue('invoice_number', '');
    if (inv && inv !== this.doc?.doc_number) return inv;
    return '—';
  }
}
