import { ProductDocument } from './product-document.interface';
import { DealActivity } from './deal-activity.interface';
import { StageHistory } from './stage-history.interface';

export interface HealthCriterionItem {
  key: string;
  pillar: string;
  name: string;
  label: string;
  description: string;
  type: 'positive' | 'warning' | 'negative';
  impact: string;
  points_earned: number;
  points_possible: number;
  action_if_not_met: string;
  met: boolean;
  severity: 'ok' | 'warning' | 'blocker';
  action_label?: string;
  action_tab?: string;
  target_stage?: number;
}

export interface HealthPillarSummary {
  key: string;
  label: string;
  earned: number;
  possible: number;
  status: 'healthy' | 'attention' | 'at_risk' | 'blocked';
}

export interface HealthCapInfo {
  capped: boolean;
  max_score: number;
  reason: string;
  target_tab: string;
}

export interface DealHealthAnalysis {
  score: number;
  raw_score?: number;
  risk_band?: 'HEALTHY' | 'ATTENTION' | 'AT_RISK' | 'BLOCKED';
  stage_evaluated?: number;
  cap_applied?: HealthCapInfo | null;
  pillars?: HealthPillarSummary[];
  breakdown: HealthCriterionItem[];
}

export interface LeadProduct {
  id: number;
  public_id?: string;
  lead_id: number;
  owner_user_id?: number;
  owner_name?: string;
  owner_role?: string;
  owner_manager_name?: string;
  lead_public_id?: string;
  buyer_name?: string;
  deal_number?: number;
  product_name: string;
  category?: string;
  sub_category?: string;
  pipeline_stage?: number;
  pipeline_mode?: string;
  payment_method?: string;
  bank_name?: string;
  bank_swift?: string;
  collecting_bank_branch?: string;
  collecting_bank_address?: string;
  payment_tenor?: string;
  payment_reference?: string;
  payment_verified_at?: string | null;
  payment_deposit_percent?: number;
  balance_payment_reference?: string;
  balance_payment_verified_at?: string | null;
  balance_payment_confirmed?: boolean;
  telex_release_authorized?: boolean;
  destination_port?: string;
  specifications?: string;
  incoterm?: string;
  rfq_quantity?: string;
  rfq_quality?: string;
  rfq_duration?: string;
  estimated_qty?: number;
  estimated_qty_unit?: string;
  estimated_unit_cost?: number;
  unit_cost_currency?: string;
  target_price?: number;
  target_currency?: string;
  destination_country?: string;
  origin_country?: string;
  hs_code?: string;
  category_data?: any;
  packaging_type?: string;
  packaging_description?: string;
  custom_tare_kg?: number | '';
  loading_port?: string;
  validity_period?: string;
  deal_notes?: string;
  documents?: ProductDocument[];
  activities?: DealActivity[];
  stage_history?: StageHistory[];
  health_score?: number;
  overall_compliance_status?: string;
  // Shipment Details
  transport_mode?: string; // @deprecated — use Shipment
  purchase_order_ref?: string; // @deprecated — use Shipment
  vgm_method?: string; // @deprecated — use Shipment
  vessel_name?: string; // @deprecated — use Shipment
  voyage_number?: string; // @deprecated — use Shipment
  container_number?: string; // @deprecated — use Shipment
  seal_no?: string; // @deprecated — use Shipment
  bl_awb_number?: string; // @deprecated — use Shipment
  notify_party_name?: string; // @deprecated — use Shipment
  notify_party_address?: string; // @deprecated — use Shipment
  also_notify_name?: string;
  also_notify_address?: string;
  is_hazardous?: boolean;
  un_number?: string;
  imdg_class?: string;
  packing_group?: string;
  dg_proper_shipping_name?: string;
  dg_emergency_contact?: string;
  gross_weight?: number;
  net_weight?: number;
  weight_unit?: string;
  total_packages?: number;
  package_type?: string;
  shipping_marks?: string; // @deprecated — use Shipment
  cbm?: number;
  dimensions_cm?: string; // @deprecated — use Shipment
  container_type?: string;
  manual_fx_rate?: number;
  fx_rate_note?: string;

  containers_data?: any;
  line_items_data?: any;
  third_party_cert_no?: string;

  // India compliance & exemption flags
  payment_received_at?: string | null;
  export_declaration_filed?: boolean;
  export_declaration_filed_at?: string | null;
  is_sample?: boolean;
  has_wood_packaging?: boolean | null;
  custom_doc_slots?: string[];
  dismissed_advisories?: string[];
  costs?: {
    id?: number;
    cost_of_goods?: number;
    freight_cost?: number;
    insurance_cost?: number;
    inspection_fees?: number;
    customs_fees?: number;
    bank_charges?: number;
    other_costs?: number;
    currency?: string;
  } | null;
  share_token?: string;
  data_pack_token?: string;
  created_at?: string;
  updated_at?: string;
}

export interface LeadMinimalItem {
  id: number;
  public_id: string;
  organization_name: string;
  contact_name: string;
  buyer_country: string;
  status: string;
}

export interface LeadDealsPageResult {
  items: LeadProduct[];
  page: number;
  limit: number;
  filtered_total: number;
  total_pages: number;
  all_count: number;
  running_count: number;
  closed_count: number;
  archived_count?: number;
  total_pipeline_value: number;
}

export interface ResolvedDealRef {
  lead_id: number;
  lead_public_id: string;
  deal_id: number;
  deal_public_id: string;
  deal_number: number;
}
