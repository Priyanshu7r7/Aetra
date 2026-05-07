export interface DealCosts {
  id: number;
  product_id: number;
  cost_of_goods: number;
  freight_cost: number;
  insurance_cost: number;
  inspection_fees: number;
  customs_fees: number;
  bank_charges: number;
  other_costs: number;
  other_costs_description: string;
  currency: string;
  created_at?: string;
  updated_at?: string;
}
