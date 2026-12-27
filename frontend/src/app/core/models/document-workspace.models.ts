import { DocumentScope } from './document-catalog.interface';

export type WorkspaceDocStatus = 'missing' | 'draft' | 'final' | 'sent' | 'uploaded' | 'verified';
export type PhaseStatusColor = 'green' | 'amber' | 'red' | 'grey';
export type WorkspaceDocFilter = 'all' | 'generated' | 'upload' | 'missing';

export interface WorkspaceDocCard {
  key: string;
  name: string;
  description: string;
  statute?: string;
  risk_if_omitted?: string;
  phase: number;
  scope: DocumentScope;
  source_type: 'generated' | 'upload';
  doc_type?: string;
  required: boolean;
  sort_order: number;
  shipment_id?: number | null;
  status: WorkspaceDocStatus;
  status_label: string;
  status_class: string;
  generated_doc?: any;
  vault_doc?: any;
  legacy_generated_doc?: any;
  legacy_vault_doc?: any;
}

export interface WorkspacePhaseGroup {
  phase: number;
  name: string;
  guidance: string;
  status_color: PhaseStatusColor;
  status_text: string;
  docs: WorkspaceDocCard[];
}

export interface WorkspaceProgress {
  ready: number;
  total: number;
  percent: number;
}

export interface WorkspaceShipmentVault {
  shipment: any;
  phases: WorkspacePhaseGroup[];
  progress: WorkspaceProgress;
}

export interface ComplianceAdvisory {
  id: string;
  document_symbol: string;
  title: string;
  summary?: string;
  area: string;
  country_iso: string;
  country_name?: string;
  hs_code_text?: string;
  notice_url?: string;
  published_date?: string;
  source: string;
}

export interface OptionalCatalogOption {
  key: string;
  name: string;
  description: string;
  statute?: string;
  phase: number;
  scope: DocumentScope;
  source_type: 'generated' | 'upload';
  doc_type?: string;
}

export interface WorkspaceDocumentState {
  deal_id: number;
  has_shipments: boolean;
  master_phases: WorkspacePhaseGroup[];
  shipment_vaults: WorkspaceShipmentVault[];
  global_progress: WorkspaceProgress;
  phase_tab_dots: { [phase: number]: PhaseStatusColor };
  unassigned_count: number;
  advisories?: ComplianceAdvisory[];
  advisories_pending?: boolean;
  dismissed_advisory_ids?: string[];
  custom_doc_slots?: string[];
  available_optional_catalog?: OptionalCatalogOption[];
}
