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
