export interface ComplianceRule {
  origin_country: string;
  destination_country: string;
  required_vault_slots?: string[];
  advisory_notes?: string[];
  special_note: string;
}

export interface ComplianceResult {
  rule: ComplianceRule | null;
  message: string;
}

export interface DocumentRequirement {
  slot_key: string;
  name: string;
  phase: number;
  source_type: 'generated' | 'upload';
  doc_type?: string;
  is_mandatory: boolean;
  statute: string;
  description: string;
  risk_if_omitted: string;
}

export interface ComplianceMatrix {
  deal_id?: number;
  hs_code: string;
  origin_country: string;
  destination_country: string;
  payment_method: string;
  incoterm: string;
  checklist: DocumentRequirement[];
}
