import { ProductDocument } from './product-document.interface';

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
  created_at?: string;
}
