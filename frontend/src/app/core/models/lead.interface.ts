import { PlatformHistory } from './platform-history.interface';
import { SCO } from './sco.interface';
import { LeadProduct } from './lead-product.interface';

export interface Lead {
  id: number;
  firm_id: number;
  organization_name: string;
  user_id: number;
  contact_name: string;
  mobile_no: string;
  buyer_address?: string;
  email: string;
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
}
