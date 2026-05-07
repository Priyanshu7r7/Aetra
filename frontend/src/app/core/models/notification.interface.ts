export interface Notification {
  id: number;
  user_id: number;
  firm_id: number;
  type: string;
  title: string;
  message: string;
  deal_product_id?: number;
  severity: 'info' | 'warning' | 'critical';
  is_read: boolean;
  created_at: string;
  updated_at: string;
}

export interface UnreadCountResponse {
  count: number;
}
