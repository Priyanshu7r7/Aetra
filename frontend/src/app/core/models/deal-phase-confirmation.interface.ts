export interface DealPhaseConfirmation {
  id: number;
  created_at: string;
  updated_at: string;
  product_id: number;
  phase_number: number;
  confirmation_key: string;
  confirmed_at: string;
  confirmed_by_user_id: number;
}
