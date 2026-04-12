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
  company_stamp_path?: string;
  signature_path?: string;
}
