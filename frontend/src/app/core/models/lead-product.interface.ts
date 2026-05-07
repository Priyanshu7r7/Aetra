import { ProductDocument } from './product-document.interface';
import { DealActivity } from './deal-activity.interface';
import { StageHistory } from './stage-history.interface';

export interface LeadProduct {
  id: number;
  lead_id: number;
  deal_number?: number;
  product_name: string;
  category?: string;
  sub_category?: string;
  pipeline_stage?: number;
  pipeline_mode?: string;
  payment_method?: string;
  destination_port?: string;
  specifications?: string;
  incoterm?: string;
  rfq_quantity?: string;
  rfq_quality?: string;
  rfq_duration?: string;
  estimated_qty?: number;
  estimated_qty_unit?: string;
  target_price?: number;
  target_currency?: string;
  destination_country?: string;
  origin_country?: string;
  packaging_type?: string;
  loading_port?: string;
  validity_period?: string;
  deal_notes?: string;
  documents?: ProductDocument[];
  activities?: DealActivity[];
  stage_history?: StageHistory[];
  health_score?: number;
  // India compliance
  payment_received_at?: string | null;
  ebrc_filed?: boolean;
  ebrc_filed_at?: string | null;
  created_at?: string;
}
