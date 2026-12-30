import { PlatformHistory } from './platform-history.interface';
import { SCO } from './sco.interface';
import { LeadProduct } from './lead-product.interface';

export interface Lead {
  id: number;
  public_id?: string;
  firm_id: number;
  organization_name: string;
  user_id: number;
  owner_user_id?: number;
  owner_name?: string;
  owner_role?: string;
  owner_manager_name?: string;
  contact_name: string;
  mobile_no: string;
  phone_no?: string;
  buyer_address?: string;
  buyer_country?: string;
  email: string;
  tax_id?: string;
  registration_number?: string;
  current_platform: string;
  products: LeadProduct[];
  product?: string; // Legacy support for DB column
  lead_role: string;
  status: string;
  scam_reason?: string;
  remarks?: string;
  lead_notes?: string;
  sanctions_status?: string;
  sanctions_score?: number;
  sanctions_screened_at?: string;
  platform_history: PlatformHistory[];
  scos: SCO[];
  created_at?: string;
  updated_at?: string;
}
