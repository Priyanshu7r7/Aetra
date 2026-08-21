export interface SanctionsScreeningLog {
  id: number;
  public_id: string;
  deal_id?: number;
  lead_id?: number;
  entity_name: string;
  entity_type: string; // BUYER, BANK, VESSEL, NOTIFY_PARTY
  result: string; // CLEAR, POSSIBLE, MATCH
  score?: number;
  matched_caption?: string;
  matched_id?: string;
  matched_datasets?: string[];
  matched_aliases?: string[];
  matched_countries?: string[];
  matched_programs?: string[];
  triggered_alias?: string;
  screened_at: string;
  screened_by_user?: number;
  trigger_event: string;
  is_latest: boolean;
  red_flag_patterns?: any[];
  osint_result?: any;
  ofac50_status?: string;
  ofac50_owner_name?: string;
  ofac50_ownership_percent?: number;
  ofac50_matched_id?: string;
}
