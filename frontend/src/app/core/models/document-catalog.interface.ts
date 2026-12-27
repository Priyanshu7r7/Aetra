export type DocumentScope = 'ORDER' | 'SHIPMENT';

export interface DocumentDescriptor {
  canonical_type: string;
  slot_key: string;
  source_type?: 'generated' | 'upload';
  aliases: string[];
  label: string;
  icon: string;
  phase: number;
  sort_order?: number;
  description: string;
  statute: string;
  scope: DocumentScope;
  number_prefix: string;
  compliance_gated: boolean;
  is_mandatory_default?: boolean;
  baseline_visible?: boolean;
  jurisdiction_filter?: string;
  channel_filter?: string;
  critical_fields: string[];
  recommended_fields: string[];
}

export interface DocumentCatalogResponse {
  documents: DocumentDescriptor[];
  total: number;
}
