export interface GeneratedDocument {
  id: number;
  product_id: number;
  doc_type: string;
  doc_number: string;
  doc_version: number;
  status: string;
  file_path?: string;
  doc_data: string;
  generated_at: string;
  created_at: string;
}
