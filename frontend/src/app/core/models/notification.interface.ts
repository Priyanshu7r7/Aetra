export interface Notification {
  id: number;
  user_id: number;
  firm_id: number;
  type: string;
  title: string;
  message: string;
  lead_id?: number;
  deal_product_id?: number;
  severity: 'info' | 'warning' | 'critical';
  is_read: boolean;
  created_at: string;
  updated_at: string;
}

export interface UnreadCountResponse {
  count: number;
}
