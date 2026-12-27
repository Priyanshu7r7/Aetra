import { describe, it, expect } from 'vitest';
import {
  bucketDocsByTriage,
  buildStageChecklistProjection,
  buildWorkspaceSnapshotIndex,
  evaluatePhaseGate
} from './deal-workspace-gate.util';
import { DocumentDescriptor } from '../../../core/models/document-catalog.interface';
import { WorkspaceDocumentState } from '../../../core/models/document-workspace.models';
import { buildCatalogAliasMap } from '../../../core/utils/document-index.util';

const mockCatalog: DocumentDescriptor[] = [
  {
    canonical_type: 'ProformaInvoice',
    slot_key: 'proforma_invoice',
    name: 'Proforma Invoice',
    phase: 1,
    scope: 'ORDER',
    source_type: 'generated',
    required: true,
    sort_order: 1,
    aliases: ['pi']
  },
  {
    canonical_type: 'PackingList',
    slot_key: 'packing_list',
    name: 'Packing List',
    phase: 3,
    scope: 'SHIPMENT',
    source_type: 'generated',
    required: true,
    sort_order: 1,
    aliases: ['pl']
  },
  {
    canonical_type: 'ShippingInstructions',
    slot_key: 'shipping_instructions',
    name: 'Shipping Instructions',
    phase: 3,
    scope: 'SHIPMENT',
    source_type: 'generated',
    required: true,
    sort_order: 2,
    aliases: ['si']
  },
  {
    canonical_type: 'phytosanitary',
    slot_key: 'phytosanitary',
    name: 'Phytosanitary Certificate',
    phase: 3,
    scope: 'SHIPMENT',
    source_type: 'upload',
    required: true,
    sort_order: 3,
    aliases: ['phyto']
  },
  {
    canonical_type: 'halal_certificate',
    slot_key: 'halal_certificate',
    name: 'Halal Certificate',
    phase: 3,
    scope: 'SHIPMENT',
    source_type: 'upload',
    required: false,
    sort_order: 4,
    aliases: ['halal_cert']
  }
];

function makeState(): WorkspaceDocumentState {
  return {
    deal_id: 44,
    has_shipments: true,
    master_phases: [
      {
        phase: 1,
        name: 'Buyer Qualification',
        guidance: '',
        status_color: 'green',
        status_text: 'Ready',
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
            sort_order: 1,
            status: 'final',
            status_label: 'Final',
            status_class: 'badge-green',
            generated_doc: { id: 10, doc_type: 'ProformaInvoice', status: 'finalized' }
          }
        ]
      }
    ],
    shipment_vaults: [
      {
        shipment: { id: 101, shipment_code: 'SHP-001' },
        progress: { ready: 1, total: 3, percent: 33 },
        phases: [
          {
            phase: 3,
            name: 'Pre-Shipment',
            guidance: '',
            status_color: 'amber',
            status_text: 'In Progress',
            docs: [
              {
                key: 'packing_list',
                name: 'Packing List',
                description: '',
                phase: 3,
                scope: 'SHIPMENT',
                source_type: 'generated',
                doc_type: 'PackingList',
                required: true,
                sort_order: 1,
                status: 'final',
                status_label: 'Final',
                status_class: 'badge-green',
                generated_doc: { id: 20, doc_type: 'PackingList', status: 'finalized' }
              },
              {
                key: 'shipping_instructions',
                name: 'Shipping Instructions',
                description: '',
                phase: 3,
                scope: 'SHIPMENT',
                source_type: 'generated',
                doc_type: 'ShippingInstructions',
                required: true,
                sort_order: 2,
                status: 'draft',
                status_label: 'Draft',
                status_class: 'badge-amber',
                generated_doc: { id: 21, doc_type: 'ShippingInstructions', status: 'draft' }
              },
              {
                key: 'phytosanitary',
                name: 'Phytosanitary Certificate',
                description: '',
                phase: 3,
                scope: 'SHIPMENT',
                source_type: 'upload',
                required: true,
                sort_order: 3,
                status: 'uploaded',
                status_label: 'Uploaded',
                status_class: 'badge-amber',
                vault_doc: { id: 30, doc_slot: 'phytosanitary', is_verified: false }
              },
              {
                key: 'halal_certificate',
                name: 'Halal Certificate',
                description: '',
                phase: 3,
                scope: 'SHIPMENT',
                source_type: 'upload',
                required: false,
                sort_order: 4,
                status: 'missing',
                status_label: 'Optional',
                status_class: 'badge-grey'
              }
            ]
          }
        ]
      }
    ],
    global_progress: { ready: 2, total: 4, percent: 50 },
    phase_tab_dots: { 1: 'green', 3: 'amber' },
    unassigned_count: 0
  };
}

describe('deal-workspace-gate.util (DSA & SSOT Gate Rules)', () => {
  const aliasMap = buildCatalogAliasMap(mockCatalog);

  it('indexes slot keys and doc types in O(1) and buckets triage in a single O(N) pass', () => {
    const state = makeState();
    const index = buildWorkspaceSnapshotIndex(state, aliasMap, 101);

    expect(index.cardsBySlotKey.get('phyto')?.name).toBe('Phytosanitary Certificate');
    expect(index.cardsByDocType.get('packinglist')?.generated_doc?.id).toBe(20);

    const phase3Docs = index.phasesById.get(3)?.docs || [];
    const buckets = bucketDocsByTriage(phase3Docs);
    expect(buckets.counts).toEqual({ action: 2, all: 3, ready: 1, optional: 1 });
    expect(buckets.action.map(d => d.key)).toEqual(['shipping_instructions', 'phytosanitary']);
    expect(buckets.ready.map(d => d.key)).toEqual(['packing_list']);
  });

  it('blocks Phase 3 advance until uploaded doc is verified and Shipping Instructions are finalised', () => {
    const state = makeState();
    const index = buildWorkspaceSnapshotIndex(state, aliasMap, 101);
    const product: any = { id: 44, pipeline_stage: 3, payment_method: 'Letter of Credit' };

    const gateBlocked = evaluatePhaseGate(3, product, index, null, [], 'IN');
    expect(gateBlocked.canAdvance).toBe(false);
    expect(gateBlocked.blockerCount).toBe(2);
    expect(gateBlocked.blockers.map(b => b.key)).toEqual(['shipping_instructions', 'phytosanitary']);

    // Finalise SI and verify Phytosanitary -> Phase 3 unlocks!
    state.shipment_vaults[0].phases[0].docs[1].status = 'final';
    if (state.shipment_vaults[0].phases[0].docs[1].generated_doc) {
      state.shipment_vaults[0].phases[0].docs[1].generated_doc.status = 'finalized';
    }
    state.shipment_vaults[0].phases[0].docs[2].status = 'verified';
    state.shipment_vaults[0].phases[0].docs[2].vault_doc.is_verified = true;
    const readyIndex = buildWorkspaceSnapshotIndex(state, aliasMap, 101);
    const gateUnlocked = evaluatePhaseGate(3, product, readyIndex, null, [], 'IN');
    expect(gateUnlocked.canAdvance).toBe(true);
    expect(gateUnlocked.blockerCount).toBe(0);
  });

  it('enforces Phase 2 collecting bank & tenor rules for DP/DA', () => {
    const index = buildWorkspaceSnapshotIndex(makeState(), aliasMap, 101);
    const daProduct: any = { id: 44, pipeline_stage: 2, payment_method: 'DA' };

    const missingBank = evaluatePhaseGate(2, daProduct, index, null, [], 'US');
    expect(missingBank.canAdvance).toBe(false);
    expect(missingBank.blockers.some(b => b.key === 'da_tenor_and_bank')).toBe(true);

    daProduct.bank_name = 'Emirates NBD';
    daProduct.payment_tenor = '60 Days from B/L';
    const ready = evaluatePhaseGate(2, daProduct, index, null, ['da_contract_signed'], 'US');
    expect(ready.canAdvance).toBe(true);
  });

  it('builds a unified guided StageChecklistProjection with 1:1 gate blocker parity and zero duplicate steps', () => {
    const state = makeState();
    // Add missing mandatory document so both 'missing' and 'pending' states exist in Phase 3
    state.shipment_vaults[0].phases[0].docs.push({
      key: 'daff_biosecurity',
      name: 'DAFF Biosecurity Clearance',
      description: 'Required before vessel loading at Sydney.',
      phase: 3,
      scope: 'SHIPMENT',
      source_type: 'upload',
      required: true,
      sort_order: 5,
      status: 'missing',
      status_label: 'Missing',
      status_class: 'badge-red'
    });

    const index = buildWorkspaceSnapshotIndex(state, aliasMap, 101);
    const product: any = { id: 44, pipeline_stage: 3, payment_method: 'Letter of Credit' };

    const gate = evaluatePhaseGate(3, product, index, null, [], 'IN');
    const checklist = buildStageChecklistProjection(3, product, index, null, [], 'IN');

    // SSOT mathematical parity between gate blockers and remaining checklist items
    expect(checklist.counts.remainingMandatory).toBe(gate.blockerCount);
    expect(checklist.counts.remainingMandatory).toBe(3);

    // Next Action must prioritize missing upload/task first before pending verify items
    expect(checklist.nextAction?.key).toBe('daff_biosecurity');
    expect(checklist.nextAction?.stepNumber).toBe(1);

    // Shipping Instructions card stays finalize-only without duplicating doc card
    const siOccurrences = checklist.mandatorySteps.filter(
      s => s.key === 'si_sent' || s.key === 'shipping_instructions'
    );
    expect(siOccurrences.length).toBe(1);
    expect(siOccurrences[0].primaryCtaLabel).toBe('Finalise PDF');
    expect(siOccurrences[0].secondaryCtaLabel).toBe('Edit in Studio');

    // Optional tasks/certificates go cleanly to optionalSteps (inspection_done + halal_certificate)
    expect(checklist.optionalSteps.map(s => s.key)).toEqual(['inspection_done', 'halal_certificate']);
    expect(checklist.completedMandatory.map(s => s.key)).toEqual(['packing_list']);
  });

  it('auto-promotes Stage 1 baseline documents and started optional docs without blocking advancement', () => {
    const state = makeState();
    state.master_phases[0].docs.unshift({
      key: 'quotation',
      name: 'Export Price Quotation',
      description: '',
      phase: 1,
      scope: 'ORDER',
      source_type: 'generated',
      doc_type: 'Quotation',
      required: false,
      sort_order: 10,
      status: 'draft',
      status_label: 'Draft',
      status_class: 'badge-amber',
      generated_doc: { id: 9, doc_type: 'Quotation', status: 'draft', doc_number: 'QT-0079' }
    });

    const index = buildWorkspaceSnapshotIndex(state, aliasMap, 101);
    const product: any = { id: 44, pipeline_stage: 1, payment_method: 'Letter of Credit' };
    const gate = evaluatePhaseGate(1, product, index, null, [], 'IN');
    const checklist = buildStageChecklistProjection(1, product, index, null, [], 'IN');

    expect(checklist.optionalSteps[0].key).toBe('quotation');
    expect(checklist.optionalSteps[0].status).toBe('pending');
    expect(checklist.counts.remainingMandatory).toBe(gate.blockerCount);
    expect(checklist.counts.remainingMandatory).toBe(0);
  });

  it('keeps buyer-requested custom certificate slots and WTO advisories strictly non-blocking', () => {
    const state = makeState();
    state.advisories = [
      {
        id: 'G/SPS/N/AUS/599',
        document_symbol: 'G/SPS/N/AUS/599',
        title: 'Draft MRL limit notice',
        summary: 'Informational notice',
        area: 'SPS',
        country_iso: 'AU',
        country_name: 'Australia',
        source: 'WTO_EPING'
      }
    ];
    // Buyer explicitly attached Halal Certificate on demand — missing file MUST NOT block Stage 3
    const si = state.shipment_vaults[0].phases[0].docs.find(d => d.key === 'shipping_instructions');
    if (si) {
      si.status = 'final';
      if (si.generated_doc) si.generated_doc.status = 'finalized';
    }
    const phyto = state.shipment_vaults[0].phases[0].docs.find(d => d.key === 'phytosanitary');
    if (phyto) {
      phyto.status = 'verified';
      if (phyto.vault_doc) phyto.vault_doc.is_verified = true;
    }
    state.shipment_vaults[0].phases[0].docs.push({
      key: 'halal_certificate',
      name: 'Halal Certificate',
      description: 'Requested via Buyer/LC Amendment',
      phase: 3,
      scope: 'SHIPMENT',
      source_type: 'upload',
      required: false,
      sort_order: 99,
      status: 'missing',
      status_label: 'Optional',
      status_class: 'badge-slate'
    });

    const index = buildWorkspaceSnapshotIndex(state, aliasMap, 101);
    const product: any = { id: 44, pipeline_stage: 3, payment_method: 'Letter of Credit' };

    const gate = evaluatePhaseGate(3, product, index, null, [], 'IN');
    const checklist = buildStageChecklistProjection(3, product, index, null, [], 'IN');

    expect(gate.canAdvance).toBe(true);
    expect(gate.blockerCount).toBe(0);
    expect(checklist.counts.remainingMandatory).toBe(0);
    expect(checklist.optionalSteps.some(s => s.key === 'halal_certificate')).toBe(true);
  });
});
