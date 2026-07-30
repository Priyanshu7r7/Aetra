export interface FirmProfile {
  id?: number;
  user_id?: number;
  company_name: string;
  company_address: string;
  iec_code: string;
  gstin: string;
  ad_code: string;
  bank_name: string;
  bank_branch: string;
  bank_account_no: string;
  bank_swift: string;
  bank_iban: string;
  default_loading_port: string;
  default_payment_term: string;
  default_incoterm: string;
  rodtep_rate: string;
  firm_country: string;
  default_currency: string;
  vat_number: string;
  eori_number: string;
  ein_number: string;
  abn_number: string;
  tax_id_3?: string;
  generic_tax_id?: string;
  generic_trade_license?: string;
  stuck_days_limit?: number;
  idle_days_limit?: number;
  
  company_logo_path?: string;
  company_stamp_path?: string;
  signature_path?: string;
}
