import { describe, it, expect } from 'vitest';
import {
  buildCatalogAliasMap,
  computeCombinedProgress,
  computePhaseDots,
  getCardsForPhase,
  resolveCanonicalSlotKey
} from './document-index.util';
import { DocumentDescriptor } from '../models/document-catalog.interface';
import { WorkspaceDocumentState } from '../models/document-workspace.models';

describe('document-index.util (SSOT O(1) Selectors)', () => {
  it('should resolve canonical slot keys from aliases in O(1)', () => {
    const catalog: DocumentDescriptor[] = [
      {
        canonical_type: 'coa',
        slot_key: 'coa',
        aliases: ['coa', 'certificate_of_analysis'],
        label: 'Certificate of Analysis',
        icon: 'flask',
        phase: 3,
        description: '',
        statute: '',
        scope: 'SHIPMENT',
        number_prefix: '',
        compliance_gated: false,
        critical_fields: [],
        recommended_fields: []
      }
    ];
    const map = buildCatalogAliasMap(catalog);
    expect(resolveCanonicalSlotKey('certificate_of_analysis', map)).toBe('coa');
    expect(resolveCanonicalSlotKey('COA', map)).toBe('coa');
  });

  it('should combine Master (1..2) + active Shipment (3..7) without cross-shipment leakage', () => {
    const state: WorkspaceDocumentState = {
      deal_id: 1,
      has_shipments: true,
      global_progress: { ready: 1, total: 2, percent: 50 },
      phase_tab_dots: {},
      unassigned_count: 0,
      master_phases: [
        {
          phase: 1,
          name: 'Phase 1',
          guidance: '',
          status_color: 'green',
          status_text: 'Completed',
          docs: [
            {
              key: 'proforma_invoice',
              name: 'Proforma Invoice',
              description: '',
              phase: 1,
              scope: 'ORDER',
              source_type: 'generated',
              doc_type: 'ProformaInvoice',
              required: true,
              sort_order: 20,
              status: 'final',
              status_label: 'Generated — Final',
              status_class: 'badge-teal'
            }
          ]
        }
      ],
      shipment_vaults: [
        {
          shipment: { id: 10 },
          progress: { ready: 1, total: 1, percent: 100 },
          phases: [
            {
              phase: 6,
              name: 'Phase 6',
              guidance: '',
              status_color: 'green',
              status_text: 'Completed',
              docs: [
                {
                  key: 'commercial_invoice',
                  name: 'Commercial Invoice',
                  description: '',
                  phase: 6,
                  scope: 'SHIPMENT',
                  source_type: 'generated',
                  doc_type: 'CommercialInvoice',
                  required: true,
                  sort_order: 10,
                  shipment_id: 10,
                  status: 'final',
                  status_label: 'Generated — Final',
                  status_class: 'badge-teal'
                }
              ]
            }
          ]
        },
        {
          shipment: { id: 20 },
          progress: { ready: 0, total: 1, percent: 0 },
          phases: [
            {
              phase: 6,
              name: 'Phase 6',
              guidance: '',
              status_color: 'red',
              status_text: 'Pending',
              docs: [
                {
                  key: 'commercial_invoice',
                  name: 'Commercial Invoice',
                  description: '',
                  phase: 6,
                  scope: 'SHIPMENT',
                  source_type: 'generated',
                  doc_type: 'CommercialInvoice',
                  required: true,
                  sort_order: 10,
                  shipment_id: 20,
                  status: 'missing',
                  status_label: 'Required · Missing',
                  status_class: 'badge-red-dashed'
                }
              ]
            }
          ]
        }
      ]
    };

    const s1Phase6 = getCardsForPhase(state, 6, 10);
    const s2Phase6 = getCardsForPhase(state, 6, 20);
    expect(s1Phase6[0].status).toBe('final');
    expect(s2Phase6[0].status).toBe('missing');

    expect(computeCombinedProgress(state, 10).percent).toBe(100);
    expect(computeCombinedProgress(state, 20).percent).toBe(50);

    const dotsS2 = computePhaseDots(state, 6, 20);
    expect(dotsS2[1]).toBe('green');
    expect(dotsS2[6]).toBe('red');
  });

  it('should safely handle null docs arrays on empty phases without crashing Step-by-Step Guide', () => {
    const state = {
      deal_id: 36,
      has_shipments: true,
      global_progress: { ready: 0, total: 0, percent: 0 },
      phase_tab_dots: {},
      unassigned_count: 0,
      master_phases: [{ phase: 1, name: 'Phase 1', guidance: '', status_color: 'grey', status_text: '', docs: null }],
      shipment_vaults: [{ shipment: { id: 15 }, phases: [{ phase: 3, name: 'Phase 3', guidance: '', status_color: 'grey', status_text: '', docs: null }], progress: { ready: 0, total: 0, percent: 0 } }]
    } as unknown as WorkspaceDocumentState;

    expect(getCardsForPhase(state, 0, 15)).toEqual([]);
    expect(getCardsForPhase(state, 1, 15)).toEqual([]);
    expect(computeCombinedProgress(state, 15)).toEqual({ ready: 0, total: 0, percent: 0 });
  });
});
