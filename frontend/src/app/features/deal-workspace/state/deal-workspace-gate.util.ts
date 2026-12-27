import { ComplianceMatrix } from '../../../core/models/compliance-rule.interface';
import { DocumentDescriptor } from '../../../core/models/document-catalog.interface';
import { LeadProduct } from '../../../core/models/lead-product.interface';
import {
  WorkspaceDocCard,
  WorkspaceDocumentState,
  WorkspacePhaseGroup
} from '../../../core/models/document-workspace.models';
import { getCombinedPhasesForShipment, resolveCanonicalSlotKey } from '../../../core/utils/document-index.util';

export type WorkspaceTab = 'workflow' | 'cargo' | 'compliance' | 'financials' | 'activity';
export type WorkflowTriageFilter = 'action' | 'all' | 'ready' | 'optional';
export type DocViewMode = 'list' | 'grid';

export interface WorkspaceSnapshotIndex {
  phasesById: Map<number, WorkspacePhaseGroup>;
  cardsBySlotKey: Map<string, WorkspaceDocCard>;
  cardsByDocType: Map<string, WorkspaceDocCard>;
  allUploadCards: WorkspaceDocCard[];
}

export interface ExecutionDocBucket {
  action: WorkspaceDocCard[];
  allMandatory: WorkspaceDocCard[];
  ready: WorkspaceDocCard[];
  optional: WorkspaceDocCard[];
  counts: {
    action: number;
    all: number;
    ready: number;
    optional: number;
  };
}

export interface NonDocMilestone {
  key: string;
  label: string;
  note?: string;
  noteColor?: 'amber' | 'neutral';
  isMet: boolean;
  isPending?: boolean;
  isRequired: boolean;
  isHidden?: boolean;
  isManual: boolean;
  manualKey?: string;
  actionType?: string;
  docExists?: boolean;
}

export interface PhaseBlockerItem {
  key: string;
  label: string;
  kind: 'task' | 'document';
  status: 'met' | 'pending' | 'missing';
  actionLabel: string;
  slotKey?: string;
  docType?: string;
}

export interface PhaseGateResult {
  canAdvance: boolean;
  blockerCount: number;
  blockers: PhaseBlockerItem[];
  readyCount: number;
  totalRequired: number;
}

export type ChecklistStepStatus = 'missing' | 'pending' | 'complete';

export interface UnifiedChecklistStep {
  key: string;
  kind: 'task' | 'doc';
  stepNumber?: number;
  status: ChecklistStepStatus;
  required: boolean;
  title: string;
  plainSubtitle: string;
  fileName?: string;
  whyNeeded?: string;
  statute?: string;
  primaryCtaLabel: string;
  secondaryCtaLabel?: string;
  canUndo?: boolean;
  dragDropSlotKey?: string;
  docCard?: WorkspaceDocCard;
  milestone?: NonDocMilestone;
  complianceSlotKey?: string;
  complianceDocType?: string;
  complianceSourceType?: 'upload' | 'generated';
}

export interface StageChecklistProjection {
  phaseId: number;
  nextAction: UnifiedChecklistStep | null;
  actionableMandatory: UnifiedChecklistStep[];
  completedMandatory: UnifiedChecklistStep[];
  mandatorySteps: UnifiedChecklistStep[];
  promotedOptionalSteps: UnifiedChecklistStep[];
  optionalSteps: UnifiedChecklistStep[];
  counts: {
    totalMandatory: number;
    remainingMandatory: number;
    completedMandatory: number;
    optional: number;
  };
}

const FINAL_GEN_STATUSES = new Set(['final', 'finalized', 'sent']);

/**
 * Checks whether a single WorkspaceDocCard satisfies completion criteria.
 * Uploaded slots require explicit verification (`status === 'verified'`).
 * Generated documents require finalization or sent status.
 */
export function isWorkspaceDocComplete(card: WorkspaceDocCard | null | undefined): boolean {
  if (!card) return false;
  if (card.source_type === 'upload') {
    return card.status === 'verified' || !!card.vault_doc?.is_verified;
  }
  const genStatus = (card.generated_doc?.status || card.status || '').toLowerCase();
  return FINAL_GEN_STATUSES.has(genStatus);
}

/**
 * Checks whether a WorkspaceDocCard is in an intermediate uploaded/draft state.
 */
export function isWorkspaceDocPending(card: WorkspaceDocCard | null | undefined): boolean {
  if (!card || isWorkspaceDocComplete(card)) return false;
  if (card.source_type === 'upload') {
    return card.status === 'uploaded' || !!card.vault_doc;
  }
  return card.status === 'draft' || !!card.generated_doc;
}

/**
 * Builds O(1) lookup maps over the active shipment + master phases in a single O(P + N) pass.
 */
export function buildWorkspaceSnapshotIndex(
  state: WorkspaceDocumentState | null,
  aliasMap: Map<string, DocumentDescriptor>,
  activeShipmentId?: number | null
): WorkspaceSnapshotIndex {
  const phasesById = new Map<number, WorkspacePhaseGroup>();
  const cardsBySlotKey = new Map<string, WorkspaceDocCard>();
  const cardsByDocType = new Map<string, WorkspaceDocCard>();
  const allUploadCards: WorkspaceDocCard[] = [];

  if (!state) {
    return { phasesById, cardsBySlotKey, cardsByDocType, allUploadCards };
  }

  const combined = getCombinedPhasesForShipment(state, activeShipmentId);
  for (const pg of combined) {
    phasesById.set(pg.phase, pg);
    for (const card of pg.docs || []) {
      const canonSlot = resolveCanonicalSlotKey(card.key, aliasMap) || card.key.toLowerCase();
      if (canonSlot) cardsBySlotKey.set(canonSlot, card);
      if (card.key) cardsBySlotKey.set(card.key.toLowerCase(), card);
      const desc = aliasMap.get(canonSlot) || aliasMap.get((card.key || '').toLowerCase());
      if (desc?.aliases) {
        for (const alias of desc.aliases) {
          const cleanAlias = alias.trim().toLowerCase();
          if (cleanAlias && !cardsBySlotKey.has(cleanAlias)) {
            cardsBySlotKey.set(cleanAlias, card);
          }
        }
      }
      if (card.doc_type) cardsByDocType.set(card.doc_type.toLowerCase(), card);
      if (card.source_type === 'upload') {
        allUploadCards.push(card);
      }
    }
  }

  return { phasesById, cardsBySlotKey, cardsByDocType, allUploadCards };
}

/**
 * Single-pass O(N) triage classification for a list of WorkspaceDocCards.
 * Eliminates multiple .filter() passes inside Angular templates.
 */
export function bucketDocsByTriage(cards: WorkspaceDocCard[]): ExecutionDocBucket {
  const action: WorkspaceDocCard[] = [];
  const allMandatory: WorkspaceDocCard[] = [];
  const ready: WorkspaceDocCard[] = [];
  const optional: WorkspaceDocCard[] = [];

  for (const card of cards || []) {
    const complete = isWorkspaceDocComplete(card);
    const pending = isWorkspaceDocPending(card);

    if (card.required) {
      allMandatory.push(card);
    } else {
      optional.push(card);
    }

    if (complete) {
      ready.push(card);
    } else if (card.required || pending) {
      action.push(card);
    }
  }

  return {
    action,
    allMandatory,
    ready,
    optional,
    counts: {
      action: action.length,
      all: allMandatory.length,
      ready: ready.length,
      optional: optional.length
    }
  };
}

/**
 * Applies optional/environment visibility guards (India-only, Ocean-only, LC-only) cleanly.
 */
export function filterVisiblePhaseCards(
  cards: WorkspaceDocCard[],
  product: LeadProduct | null,
  activeTransportMode?: string | null,
  firmCountry?: string | null
): WorkspaceDocCard[] {
  if (!cards?.length) return [];
  const mode = (activeTransportMode || product?.transport_mode || 'sea').toLowerCase();
  const isOcean = !['air', 'road', 'rail', 'truck'].includes(mode);
  const pmUpper = ((product?.payment_method || '') + ' ' + ((product as any)?.payment_terms || '')).toUpperCase();
  const isLc = pmUpper.includes('LC') || pmUpper.includes('LETTER OF CREDIT') || pmUpper.includes('L/C');

  return cards.filter(c => {
    const anyCard = c as any;
    if (anyCard.indiaOnly && firmCountry !== 'IN') return false;
    if (anyCard.oceanOnly && !isOcean) return false;
    if (anyCard.lcOnly && !isLc) return false;
    return true;
  });
}

/**
 * Computes ONLY non-document operational milestones for the selected phase.
 * Eliminates 1:1 duplication with document cards while keeping every operational confirmation intact.
 */
export function deriveNonDocMilestones(
  phaseId: number,
  product: LeadProduct | null,
  index: WorkspaceSnapshotIndex,
  manualConfirmations: string[],
  firmCountry?: string | null
): NonDocMilestone[] {
  if (!product) return [];
  const isChecked = (key: string) => manualConfirmations.includes(key);

  switch (phaseId) {
    case 1: {
      const piCard = index.cardsByDocType.get('proformainvoice');
      const piExists = !!piCard?.generated_doc;
      const piFinal = isWorkspaceDocComplete(piCard);
      return [
        {
          key: 'buyer_confirmed_pi',
          label: 'PI finalised and accepted by buyer',
          note: 'Buyer must confirm they accept PI terms before advancing to Payment Arrangement.',
          isMet: piFinal,
          isPending: piExists && !piFinal,
          isRequired: true,
          isHidden: !piExists,
          isManual: false,
          actionType: 'finalize_pi'
        }
      ];
    }
    case 2: {
      const pm = product.payment_method;
      const isTt = pm === 'TT Advance';
      const isDp = pm === 'DP';
      const isDa = pm === 'DA';
      const hasCollectingBank = !!product.bank_name || isChecked('collecting_bank_confirmed');
      const hasTenor = !!product.payment_tenor || isChecked('tenor_confirmed');
      const salesContractExists = !!index.cardsByDocType.get('salescontract')?.generated_doc;

      const list: NonDocMilestone[] = [
        {
          key: 'payment_selected',
          label: 'Payment method selected',
          isMet: !!pm,
          isRequired: true,
          isManual: false,
          actionType: 'select_payment'
        },
        {
          key: 'tt_direct_confirm',
          label: 'Advance wire receipt verified or funds confirmed',
          note: 'Upload MT103 wire slip below or confirm funds directly once credited.',
          isMet: isWorkspaceDocComplete(index.cardsBySlotKey.get('tt_receipt')) || !!product.payment_received_at || isChecked('tt_confirmed'),
          isPending: isWorkspaceDocPending(index.cardsBySlotKey.get('tt_receipt')),
          isRequired: true,
          isHidden: !isTt,
          isManual: false,
          actionType: 'confirm_tt_direct'
        },
        {
          key: 'dp_contract_signed',
          label: 'Sales Contract / PI confirmed with DP at sight terms',
          note: 'Confirm Documents Against Payment at sight terms are agreed.',
          isMet: salesContractExists || isChecked('dp_contract_signed'),
          isRequired: true,
          isManual: true,
          isHidden: !isDp,
          manualKey: 'dp_contract_signed'
        },
        {
          key: 'dp_collecting_bank',
          label: 'Buyer nominated collecting bank confirmed (URC 522)',
          note: 'Destination bank in buyer country where documents will be remitted.',
          isMet: hasCollectingBank,
          isRequired: true,
          isManual: false,
          isHidden: !isDp,
          actionType: 'edit_collecting_bank'
        },
        {
          key: 'da_contract_signed',
          label: 'Sales Contract / PI confirmed with agreed credit tenor',
          note: 'Confirm Documents Against Acceptance terms and credit days.',
          isMet: salesContractExists || isChecked('da_contract_signed'),
          isRequired: true,
          isManual: true,
          isHidden: !isDa,
          manualKey: 'da_contract_signed'
        },
        {
          key: 'da_tenor_and_bank',
          label: 'Credit tenor (days) & buyer collecting bank confirmed',
          note: 'Agreed usance period (e.g. 60 days from B/L) and destination collecting bank.',
          isMet: hasCollectingBank && hasTenor,
          isRequired: true,
          isManual: false,
          isHidden: !isDa,
          actionType: 'edit_collecting_bank'
        }
      ];
      return list;
    }
    case 3: {
      return [
        {
          key: 'inspection_done',
          label: 'Quality inspection arranged (if required by buyer)',
          note: 'Tick Mark Complete if inspection is booked or not required for this shipment.',
          isMet: isChecked('inspection_done'),
          isRequired: false,
          isManual: true,
          manualKey: 'inspection_done'
        }
      ];
    }
    case 4:
      return [
        {
          key: 'cha_briefed',
          label: 'Cargo & HS code data provided to Customs Agent (CHA)',
          isMet: isChecked('cha_briefed'),
          isRequired: false,
          isManual: true,
          manualKey: 'cha_briefed'
        }
      ];
    case 5: {
      const hasBL = isWorkspaceDocComplete(index.cardsBySlotKey.get('bill_of_lading')) ||
        isWorkspaceDocPending(index.cardsBySlotKey.get('bill_of_lading'));
      return [
        {
          key: 'bl_reviewed',
          label: 'B/L draft reviewed line-by-line against PI & LC',
          note: 'Check consignee, ports, goods description, quantity, and ship date match PI/LC.',
          noteColor: 'amber',
          isMet: isChecked('bl_reviewed'),
          isRequired: false,
          isManual: true,
          manualKey: 'bl_reviewed'
        },
        {
          key: 'bl_confirmed',
          label: 'Final B/L details confirmed matching PI and LC',
          isMet: isChecked('bl_confirmed'),
          isRequired: false,
          isManual: true,
          isHidden: !hasBL,
          manualKey: 'bl_confirmed'
        }
      ];
    }
    case 6:
      return [
        {
          key: 'coo_certified',
          label: 'Certificate of Origin stamped by Chamber of Commerce',
          note: 'Take printed CoO to Chamber of Commerce for official stamping before bank presentation.',
          noteColor: 'amber',
          isMet: isChecked('coo_certified'),
          isRequired: false,
          isManual: true,
          manualKey: 'coo_certified'
        },
        {
          key: 'docs_ready',
          label: 'Full post-shipment presentation set verified & collated',
          isMet: isChecked('docs_ready'),
          isRequired: false,
          isManual: true,
          manualKey: 'docs_ready'
        }
      ];
    case 7: {
      const isIndia = firmCountry === 'IN';
      const hasPaymentReceived = !!product.payment_received_at;
      const isSplitTt = product.payment_method === 'TT Advance' && (product.payment_deposit_percent ?? 100) < 100;
      const items: NonDocMilestone[] = [
        {
          key: 'docs_presented',
          label: 'Original documents presented to bank or buyer',
          isMet: isChecked('docs_presented'),
          isRequired: false,
          isManual: true,
          manualKey: 'docs_presented'
        },
        {
          key: 'payment_received',
          label: 'Final payment credited in bank account',
          isMet: isIndia ? hasPaymentReceived : (isChecked('payment_received') || hasPaymentReceived),
          isRequired: isIndia,
          isManual: !isIndia,
          actionType: isIndia ? 'mark_payment_received' : undefined,
          manualKey: isIndia ? undefined : 'payment_received'
        },
        {
          key: 'ebrc_filed',
          label: 'Export Declaration / e-BRC realization filed',
          isMet: !!product.export_declaration_filed,
          isRequired: true,
          isManual: false,
          actionType: 'mark_export_declaration_filed'
        }
      ];
      if (isSplitTt) {
        items.splice(1, 0, {
          key: 'split_tt_telex',
          label: 'Split TT Title Release / Telex Release authorized',
          isMet: !!product.telex_release_authorized,
          isPending: !!product.balance_payment_confirmed && !product.telex_release_authorized,
          isRequired: false,
          isManual: false,
          actionType: 'authorize_telex'
        });
      }
      return items;
    }
    default:
      return [];
  }
}

/**
 * Single SSOT gate evaluator shared identically by the Stepper Advance button,
 * Right-Rail Blocker card, and Command Palette.
 */
export function evaluatePhaseGate(
  phaseId: number,
  product: LeadProduct | null,
  index: WorkspaceSnapshotIndex,
  complianceMatrix: ComplianceMatrix | null,
  manualConfirmations: string[],
  firmCountry?: string | null,
  activeTransportMode?: string | null
): PhaseGateResult {
  if (!product || phaseId < 1 || phaseId > 7) {
    return { canAdvance: false, blockerCount: 0, blockers: [], readyCount: 0, totalRequired: 0 };
  }

  const blockers: PhaseBlockerItem[] = [];
  let readyCount = 0;
  let totalRequired = 0;
  const seenKeys = new Set<string>();

  // 1. Evaluate non-document required tasks
  const milestones = deriveNonDocMilestones(phaseId, product, index, manualConfirmations, firmCountry);
  for (const m of milestones) {
    if (m.isHidden || !m.isRequired) continue;
    // Skip tt_direct_confirm in blocker count as its upload slot tt_receipt covers document side,
    // unless funds aren't confirmed AND slot isn't verified.
    if (m.key === 'tt_direct_confirm') {
      seenKeys.add('tt_receipt');
      totalRequired++;
      if (m.isMet) {
        readyCount++;
      } else {
        blockers.push({
          key: m.key,
          label: m.label,
          kind: 'task',
          status: m.isPending ? 'pending' : 'missing',
          actionLabel: m.isPending ? 'Verify' : 'Confirm Funds',
          slotKey: 'tt_receipt'
        });
      }
      continue;
    }
    if (m.key === 'buyer_confirmed_pi') {
      seenKeys.add('proforma_invoice');
    }
    seenKeys.add(m.key);
    totalRequired++;
    if (m.isMet) {
      readyCount++;
    } else {
      blockers.push({
        key: m.key,
        label: m.label,
        kind: 'task',
        status: m.isPending ? 'pending' : 'missing',
        actionLabel: m.actionType === 'finalize_pi' ? 'Finalise PI' : 'Complete Step'
      });
    }
  }

  // 2. Evaluate all mandatory SSOT document cards for this phase
  const phaseGroup = index.phasesById.get(phaseId);
  const visibleCards = filterVisiblePhaseCards(phaseGroup?.docs || [], product, activeTransportMode, firmCountry);
  for (const card of visibleCards) {
    if (!card.required) continue;
    const key = card.key.toLowerCase();
    if (seenKeys.has(key)) continue;
    seenKeys.add(key);

    totalRequired++;
    if (isWorkspaceDocComplete(card)) {
      readyCount++;
    } else {
      const pending = isWorkspaceDocPending(card);
      blockers.push({
        key: card.key,
        label: card.name,
        kind: 'document',
        status: pending ? 'pending' : 'missing',
        actionLabel: card.source_type === 'upload'
          ? (pending ? 'Verify' : 'Upload')
          : (pending ? 'Finalise' : 'Generate'),
        slotKey: card.key,
        docType: card.doc_type
      });
    }
  }

  // 3. Merge any extra mandatory complianceMatrix items not already in workspaceDocState
  if (complianceMatrix?.checklist) {
    for (const req of complianceMatrix.checklist) {
      if (req.phase !== phaseId || !req.is_mandatory) continue;
      const key = (req.slot_key || '').toLowerCase();
      if (!key || seenKeys.has(key)) continue;
      seenKeys.add(key);
      const card = index.cardsBySlotKey.get(key) || (req.doc_type ? index.cardsByDocType.get(req.doc_type.toLowerCase()) : undefined);
      totalRequired++;
      if (isWorkspaceDocComplete(card)) {
        readyCount++;
      } else {
        const pending = isWorkspaceDocPending(card);
        blockers.push({
          key: req.slot_key,
          label: req.name,
          kind: 'document',
          status: pending ? 'pending' : 'missing',
          actionLabel: req.source_type === 'upload' ? (pending ? 'Verify' : 'Upload') : (pending ? 'Finalise' : 'Generate'),
          slotKey: req.slot_key,
          docType: req.doc_type
        });
      }
    }
  }

  return {
    canAdvance: blockers.length === 0,
    blockerCount: blockers.length,
    blockers,
    readyCount,
    totalRequired
  };
}

function resolveDocStepLabels(card: WorkspaceDocCard, status: ChecklistStepStatus): {
  title: string;
  plainSubtitle: string;
  fileName?: string;
  primaryCtaLabel: string;
  secondaryCtaLabel?: string;
} {
  if (card.source_type === 'upload') {
    const fileName = card.vault_doc?.file_name;
    if (status === 'complete') {
      return {
        title: `${card.name} Verified`,
        plainSubtitle: fileName ? `Completed · ${fileName}` : 'Completed · Ready to share',
        fileName,
        primaryCtaLabel: fileName ? 'Open PDF' : 'Replace',
        secondaryCtaLabel: fileName ? 'Replace' : undefined
      };
    }
    if (status === 'pending') {
      return {
        title: `Verify Your ${card.name}`,
        plainSubtitle: fileName
          ? `Uploaded: ${fileName} — open to check details, then click Verify.`
          : 'File uploaded — review and click Verify.',
        fileName,
        primaryCtaLabel: "✓ Verify It's Correct",
        secondaryCtaLabel: fileName ? 'Open PDF' : 'Replace'
      };
    }
    return {
      title: `Upload ${card.name}`,
      plainSubtitle: card.legacy_vault_doc
        ? `Previous file available: ${card.legacy_vault_doc.file_name} — or drop PDF/image here.`
        : (card.description || 'Needed before advancing. Click Upload or drop PDF or image.'),
      primaryCtaLabel: '↑ Upload File',
      secondaryCtaLabel: card.legacy_vault_doc ? `Assign "${card.legacy_vault_doc.file_name}"` : undefined
    };
  }

  const docNum = card.generated_doc?.doc_number || card.doc_type;
  if (status === 'complete') {
    return {
      title: `${card.name} Approved`,
      plainSubtitle: docNum ? `Completed · Official PDF ready (${docNum})` : 'Completed · Ready to share',
      fileName: docNum,
      primaryCtaLabel: 'Download PDF',
      secondaryCtaLabel: 'Open Studio'
    };
  }
  if (status === 'pending') {
    return {
      title: `Approve & Finalise ${card.name}`,
      plainSubtitle: docNum
        ? `Draft ready (${docNum}) — review and mark official.`
        : 'Draft created — review and finalise in Document Studio.',
      fileName: docNum,
      primaryCtaLabel: 'Finalise PDF',
      secondaryCtaLabel: 'Edit in Studio'
    };
  }
  return {
    title: `Create ${card.name}`,
    plainSubtitle: card.legacy_generated_doc
      ? `Pre-split v${card.legacy_generated_doc.version || 1} available — or create new in Studio.`
      : (card.description || 'Create this official document in Document Studio.'),
    primaryCtaLabel: 'Create in Studio',
    secondaryCtaLabel: card.legacy_generated_doc ? `Assign v${card.legacy_generated_doc.version || 1}` : undefined
  };
}

function buildDocStep(card: WorkspaceDocCard): UnifiedChecklistStep {
  const complete = isWorkspaceDocComplete(card);
  const pending = isWorkspaceDocPending(card);
  const status: ChecklistStepStatus = complete ? 'complete' : (pending ? 'pending' : 'missing');
  const copy = resolveDocStepLabels(card, status);

  return {
    key: card.key,
    kind: 'doc',
    status,
    required: !!card.required,
    title: copy.title,
    plainSubtitle: copy.plainSubtitle,
    fileName: copy.fileName,
    whyNeeded: card.risk_if_omitted || undefined,
    statute: card.statute || undefined,
    primaryCtaLabel: copy.primaryCtaLabel,
    secondaryCtaLabel: copy.secondaryCtaLabel,
    dragDropSlotKey: card.source_type === 'upload' ? card.key : undefined,
    docCard: card
  };
}

function buildMilestoneStep(
  m: NonDocMilestone,
  linkedCard?: WorkspaceDocCard
): UnifiedChecklistStep {
  const status: ChecklistStepStatus = m.isMet ? 'complete' : (m.isPending ? 'pending' : 'missing');

  // Merged Special Case: Phase 2 TT Advance Wire Receipt OR Direct Confirmation
  if (m.key === 'tt_direct_confirm') {
    const fileName = linkedCard?.vault_doc?.file_name;
    if (status === 'complete') {
      return {
        key: m.key,
        kind: 'task',
        status,
        required: true,
        title: 'Advance Payment Confirmed',
        plainSubtitle: fileName
          ? `Completed · Wire slip ${fileName} verified.`
          : 'Completed · Advance funds confirmed received.',
        fileName,
        primaryCtaLabel: fileName ? 'Open PDF' : 'Confirmed',
        secondaryCtaLabel: linkedCard ? 'Replace' : undefined,
        dragDropSlotKey: linkedCard?.key || 'tt_receipt',
        milestone: m,
        docCard: linkedCard
      };
    }
    if (linkedCard?.vault_doc && !linkedCard.vault_doc.is_verified) {
      return {
        key: m.key,
        kind: 'task',
        status: 'pending',
        required: true,
        title: 'Verify Advance Wire Slip (MT103)',
        plainSubtitle: fileName
          ? `Uploaded: ${fileName} — open to check amount, then verify.`
          : 'Wire slip uploaded — review details and verify.',
        fileName,
        whyNeeded: linkedCard.risk_if_omitted || m.note,
        statute: linkedCard.statute,
        primaryCtaLabel: "✓ Verify It's Correct",
        secondaryCtaLabel: 'Open PDF',
        dragDropSlotKey: linkedCard.key,
        milestone: m,
        docCard: linkedCard
      };
    }
    return {
      key: m.key,
      kind: 'task',
      status: 'missing',
      required: true,
      title: 'Upload Advance Wire Slip or Confirm Funds',
      plainSubtitle: m.note || 'Upload the buyer SWIFT MT103 wire slip or confirm funds received.',
      whyNeeded: linkedCard?.risk_if_omitted,
      statute: linkedCard?.statute,
      primaryCtaLabel: '↑ Upload Wire Slip',
      secondaryCtaLabel: 'Confirm Funds Received',
      dragDropSlotKey: linkedCard?.key || 'tt_receipt',
      milestone: m,
      docCard: linkedCard
    };
  }

  // Generic Non-Doc Operational Step Copy
  let primaryCtaLabel = 'Mark Complete';
  let secondaryCtaLabel: string | undefined;
  if (status === 'complete') {
    primaryCtaLabel = 'Completed';
    if (m.isManual && m.manualKey) secondaryCtaLabel = 'Undo';
  } else {
    switch (m.actionType) {
      case 'finalize_pi':
        primaryCtaLabel = 'Finalise PI';
        break;
      case 'select_payment':
        primaryCtaLabel = 'Choose Payment ↓';
        break;
      case 'edit_collecting_bank':
        primaryCtaLabel = 'Enter Collecting Bank';
        break;
      case 'mark_payment_received':
        primaryCtaLabel = 'Confirm Payment Received';
        break;
      case 'mark_export_declaration_filed':
        primaryCtaLabel = 'Mark Filing Complete';
        break;
      case 'authorize_telex':
        primaryCtaLabel = 'Authorize Telex Release';
        break;
      default:
        primaryCtaLabel = 'Mark Complete';
    }
  }

  return {
    key: m.key,
    kind: 'task',
    status,
    required: m.isRequired,
    title: m.label,
    plainSubtitle: status === 'complete'
      ? 'Completed · Step confirmed'
      : (m.note || (m.isRequired ? 'Required before moving to the next stage.' : 'Optional confirmation if applicable to your shipment.')),
    primaryCtaLabel,
    secondaryCtaLabel,
    canUndo: status === 'complete' && m.isManual && !!m.manualKey,
    milestone: m
  };
}

/**
 * Single-pass O(M + N) compiler building the Zero-Training Guided Checklist for any stage.
 * Guarantees mathematical SSOT parity with `evaluatePhaseGate`:
 * `counts.remainingMandatory === evaluatePhaseGate(...).blockerCount` and zero duplicate actions.
 */
export function buildStageChecklistProjection(
  phaseId: number,
  product: LeadProduct | null,
  index: WorkspaceSnapshotIndex,
  complianceMatrix: ComplianceMatrix | null,
  manualConfirmations: string[],
  firmCountry?: string | null,
  activeTransportMode?: string | null
): StageChecklistProjection {
  if (!product || phaseId < 1 || phaseId > 7) {
    return {
      phaseId,
      nextAction: null,
      actionableMandatory: [],
      completedMandatory: [],
      mandatorySteps: [],
      promotedOptionalSteps: [],
      optionalSteps: [],
      counts: { totalMandatory: 0, remainingMandatory: 0, completedMandatory: 0, optional: 0 }
    };
  }

  const missingMandatory: UnifiedChecklistStep[] = [];
  const pendingMandatory: UnifiedChecklistStep[] = [];
  const completedMandatory: UnifiedChecklistStep[] = [];
  const promotedOptionalSteps: UnifiedChecklistStep[] = [];
  const optionalSteps: UnifiedChecklistStep[] = [];
  const seenKeys = new Set<string>();

  const pushClassified = (step: UnifiedChecklistStep) => {
    if (!step.required) {
      optionalSteps.push(step);
      return;
    }
    if (step.status === 'missing') {
      missingMandatory.push(step);
    } else if (step.status === 'pending') {
      pendingMandatory.push(step);
    } else {
      completedMandatory.push(step);
    }
  };

  // 1. Operational / non-document milestones (merging overlapping slots in SSOT order)
  const milestones = deriveNonDocMilestones(phaseId, product, index, manualConfirmations, firmCountry);
  for (const m of milestones) {
    if (m.isHidden) continue;

    if (m.key === 'tt_direct_confirm') {
      seenKeys.add('tt_receipt');
      seenKeys.add(m.key);
      pushClassified(buildMilestoneStep(m, index.cardsBySlotKey.get('tt_receipt')));
      continue;
    }
    if (m.key === 'buyer_confirmed_pi') {
      seenKeys.add('proforma_invoice');
      seenKeys.add(m.key);
      const piCard = index.cardsByDocType.get('proformainvoice') || index.cardsBySlotKey.get('proforma_invoice');
      pushClassified(piCard ? buildDocStep(piCard) : buildMilestoneStep(m));
      continue;
    }

    seenKeys.add(m.key);
    pushClassified(buildMilestoneStep(m));
  }

  // 2. Stage catalog document slots (active shipment vault + master phases)
  const phaseGroup = index.phasesById.get(phaseId);
  const visibleCards = filterVisiblePhaseCards(phaseGroup?.docs || [], product, activeTransportMode, firmCountry);
  for (const card of visibleCards) {
    const key = card.key.toLowerCase();
    if (seenKeys.has(key)) continue;
    seenKeys.add(key);
    pushClassified(buildDocStep(card));
  }

  // 3. Extra mandatory compliance matrix items not yet represented
  if (complianceMatrix?.checklist) {
    for (const req of complianceMatrix.checklist) {
      if (req.phase !== phaseId || !req.is_mandatory) continue;
      const key = (req.slot_key || '').toLowerCase();
      if (!key || seenKeys.has(key)) continue;
      seenKeys.add(key);

      const matchedCard = index.cardsBySlotKey.get(key) || (req.doc_type ? index.cardsByDocType.get(req.doc_type.toLowerCase()) : undefined);
      if (matchedCard) {
        pushClassified(buildDocStep(matchedCard));
        continue;
      }

      pushClassified({
        key: req.slot_key,
        kind: 'doc',
        status: 'missing',
        required: true,
        title: req.source_type === 'upload' ? `Upload ${req.name}` : `Create ${req.name}`,
        plainSubtitle: req.description || 'Required for destination/origin trade compliance.',
        whyNeeded: req.risk_if_omitted || undefined,
        statute: req.statute || undefined,
        primaryCtaLabel: req.source_type === 'upload' ? '↑ Upload File' : 'Create in Studio',
        dragDropSlotKey: req.source_type === 'upload' ? req.slot_key : undefined,
        complianceSlotKey: req.slot_key,
        complianceDocType: req.doc_type,
        complianceSourceType: req.source_type
      });
    }
  }

  // Assign deterministic 1..K sequence numbers to actionable mandatory steps (missing first, then pending)
  const actionableMandatory = [...missingMandatory, ...pendingMandatory].map((step, idx) => ({
    ...step,
    stepNumber: idx + 1
  }));
  const mandatorySteps = [...actionableMandatory, ...completedMandatory];

  // Sort optional steps so started/completed items surface first inside the optional grid
  const statusRank: Record<ChecklistStepStatus, number> = { pending: 0, complete: 1, missing: 2 };
  optionalSteps.sort((a, b) => statusRank[a.status] - statusRank[b.status]);

  return {
    phaseId,
    nextAction: actionableMandatory[0] || null,
    actionableMandatory,
    completedMandatory,
    mandatorySteps,
    promotedOptionalSteps,
    optionalSteps,
    counts: {
      totalMandatory: mandatorySteps.length,
      remainingMandatory: actionableMandatory.length,
      completedMandatory: completedMandatory.length,
      optional: optionalSteps.length
    }
  };
}
