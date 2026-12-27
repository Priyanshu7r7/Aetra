export interface ProductDocument {
  id: number;
  product_id: number;
  stage: number;
  file_name: string;
  file_path: string;
  doc_slot?: string;
  doc_type?: string;
  doc_number?: string;
  status?: string;
  notes?: string;
  is_verified?: boolean;
  verified_at?: string;
  expires_at?: string;
  created_at: string;
  updated_at: string;
  extracted_data?: any;
  shipment_id?: number | null;
}
