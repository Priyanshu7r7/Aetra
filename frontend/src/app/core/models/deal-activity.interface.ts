export interface DealActivity {
  id: number;
  product_id: number;
  stage_id: number;
  platform: string;
  activity_type: string;
  summary: string;
  remarks?: string;
  buyer_response?: string;
  next_action?: string;
  follow_up_date?: string;
  occurred_at?: string;
  created_at: string;
}
