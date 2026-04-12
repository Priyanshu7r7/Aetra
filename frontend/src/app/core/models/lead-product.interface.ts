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
  destination_port?: string;
  specifications?: string;
  incoterm?: string;
  rfq_quantity?: string;
  rfq_quality?: string;
  rfq_duration?: string;
  estimated_qty?: string;
  estimated_qty_unit?: string;
  target_price?: string;
  target_currency?: string;
  destination_country?: string;
  origin_country?: string;
  packaging_type?: string;
  loading_port?: string;
  validity_period?: string;
  documents?: ProductDocument[];
  activities?: DealActivity[];
  stage_history?: StageHistory[];
  created_at?: string;
}
