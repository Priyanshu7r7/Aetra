export type LedgerEventClass =
  | 'COMPLIANCE_AUDIT'
  | 'SYSTEM_DIFF'
  | 'MILESTONE'
  | 'TRADE_COMMS'
  | 'RETRACTION';

export type LedgerVisibility =
  | 'COMPLIANCE_LOCKED'
  | 'TRADE_RECORD'
  | 'TEAM_INTERNAL'
  | 'AUDIT_ELIGIBLE';

export type NoteCategory =
  | 'COMMERCIAL'
  | 'BANKING_LC'
  | 'CUSTOMS_COMPLIANCE'
  | 'LOGISTICS'
  | 'RISK'
  | 'GENERAL';

export interface FieldDiff {
  field: string;
  label: string;
  old: string;
  new: string;
}

export interface DealLedgerEvent {
  id: number;
  product_id: number;
  seq_no: number;
  stage_id: number;
  event_class: LedgerEventClass;
  visibility: LedgerVisibility;
  status: 'ACTIVE' | 'AMENDED' | 'RETRACTED';
  source_engine: string;
  platform: string;
  activity_type: string;
  actor_user_id: number;
  actor_name: string;
  actor_role: string;
  direction: 'OUTBOUND' | 'INBOUND' | 'INTERNAL';
  outcome: string;
  counterparty_contact?: string;
  summary: string;
  remarks?: string;
  buyer_response?: string;
  next_action?: string;
  follow_up_date?: string | null;
  linked_entity_type?: string;
  linked_entity_id?: number;
  diff_json?: string;
  evidence_file_name?: string;
  evidence_sha256?: string;
  occurred_at?: string;
  recorded_at: string;
  is_backdated: boolean;
  amended_from_id?: number | null;
  retracted_at?: string | null;
  retraction_reason?: string;
  prev_hash: string;
  event_hash: string;
  created_at: string;
}

export interface DealNoteEntry {
  id: number;
  product_id: number;
  firm_id: number;
  author_user_id: number;
  author_name: string;
  author_role: string;
  category: NoteCategory;
  body: string;
  is_pinned: boolean;
  visibility: LedgerVisibility;
  version: number;
  created_at: string;
  updated_at: string;
}

export type CommitmentUrgencyTier = 'OVERDUE' | 'CRITICAL' | 'DUE_SOON' | 'CALM';

export interface DealCommitment {
  id: number;
  product_id: number;
  firm_id: number;
  activity_id?: number | null;
  title: string;
  due_at: string;
  status: 'OPEN' | 'DONE' | 'CANCELLED';
  assigned_to_user_id: number;
  assigned_to_name: string;
  created_by_name: string;
  completed_at?: string | null;
  completed_by_name?: string;
  version: number;
  created_at: string;
}

export interface CommitmentAlertItem {
  id: number;
  product_id: number;
  product_public_id?: string;
  deal_number?: number;
  product_name: string;
  lead_id: number;
  lead_public_id?: string;
  lead_name: string;
  title: string;
  due_at: string;
  status: 'OPEN' | 'DONE' | 'CANCELLED';
  urgency_tier: CommitmentUrgencyTier;
  remaining_seconds: number;
  assigned_to_user_id?: number;
  assigned_to_name: string;
  assigned_to_role?: string;
  assigned_to_manager_name?: string;
  owner_user_id?: number;
  owner_name?: string;
  owner_role?: string;
  owner_manager_name?: string;
}

export interface LedgerChainReport {
  valid: boolean;
  total_events: number;
  legacy_count: number;
  head_seq: number;
  head_hash: string;
  broken_at_seq?: number;
  reason?: string;
}

export interface LedgerCursorPage {
  events: DealLedgerEvent[];
  next_cursor: number;
  has_more: boolean;
  chain_status: LedgerChainReport;
  commitments: DealCommitment[];
  notes: DealNoteEntry[];
}
