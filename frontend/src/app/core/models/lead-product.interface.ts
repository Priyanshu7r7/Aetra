import { ProductDocument } from './product-document.interface';
import { DealActivity } from './deal-activity.interface';
import { StageHistory } from './stage-history.interface';

export interface LeadProduct {
  id: number;
  lead_id: number;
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
  documents?: ProductDocument[];
  activities?: DealActivity[];
  stage_history?: StageHistory[];
  created_at?: string;
}
