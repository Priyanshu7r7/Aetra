import { DocumentDescriptor } from '../models/document-catalog.interface';
import {
  PhaseStatusColor,
  WorkspaceDocCard,
  WorkspaceDocFilter,
  WorkspaceDocumentState,
  WorkspacePhaseGroup,
  WorkspaceProgress,
  WorkspaceShipmentVault
} from '../models/document-workspace.models';

/**
 * Builds an O(1) lookup table mapping every canonical_type, slot_key, and alias
 * (lowercased) to its unified DocumentDescriptor.
 */
export function buildCatalogAliasMap(catalog: DocumentDescriptor[]): Map<string, DocumentDescriptor> {
  const index = new Map<string, DocumentDescriptor>();
  for (const desc of catalog || []) {
    if (desc.canonical_type) index.set(desc.canonical_type.toLowerCase(), desc);
    if (desc.slot_key) index.set(desc.slot_key.toLowerCase(), desc);
    for (const alias of desc.aliases || []) {
      index.set(alias.toLowerCase(), desc);
    }
  }
  return index;
}

/**
 * Resolves any slot key or alias to its canonical slot_key in O(1) time.
 */
export function resolveCanonicalSlotKey(rawKey: string, aliasMap: Map<string, DocumentDescriptor>): string {
  const clean = (rawKey || '').trim().toLowerCase();
  if (!clean) return '';
  return aliasMap.get(clean)?.slot_key || clean;
}

/**
 * Returns the active shipment vault in O(S) using selectedShipmentId or falling back to Shipment 1.
 */
export function resolveActiveShipmentVault(
  state: WorkspaceDocumentState | null,
  activeShipmentId?: number | null
): WorkspaceShipmentVault | null {
  if (!state?.shipment_vaults?.length) return null;
  if (activeShipmentId) {
    const found = state.shipment_vaults.find(v => v.shipment?.id === activeShipmentId);
    if (found) return found;
  }
  return state.shipment_vaults[0];
}

/**
 * Returns ordered phase groups combining Master Phases (1..2) + active Shipment Phases (3..7)
 * for single-screen views (Deal Workspace Overview, Document Vault Page).
 */
export function getCombinedPhasesForShipment(
  state: WorkspaceDocumentState | null,
  activeShipmentId?: number | null
): WorkspacePhaseGroup[] {
  if (!state) return [];
  if (!state.has_shipments) {
    return state.master_phases || [];
  }
  const activeVault = resolveActiveShipmentVault(state, activeShipmentId);
  return [
    ...(state.master_phases || []),
    ...(activeVault?.phases || [])
  ].sort((a, b) => a.phase - b.phase);
}

/**
 * Returns cards for a given phaseId (or phaseId === 0 for all upload slots) in O(P).
 */
export function getCardsForPhase(
  state: WorkspaceDocumentState | null,
  phaseId: number,
  activeShipmentId?: number | null
): WorkspaceDocCard[] {
  const phases = getCombinedPhasesForShipment(state, activeShipmentId);
  if (phaseId === 0) {
    const uploads: WorkspaceDocCard[] = [];
    for (const p of phases) {
      for (const d of p?.docs || []) {
        if (d.source_type === 'upload') uploads.push(d);
      }
    }
    return uploads;
  }
  const target = phases.find(p => p.phase === phaseId);
  return target?.docs || [];
}

/**
 * Filters a phase's cards cleanly in O(N) according to Studio segmented tabs.
 */
export function filterDocCards(cards: WorkspaceDocCard[], filter: WorkspaceDocFilter): WorkspaceDocCard[] {
  if (!cards?.length || filter === 'all') return cards || [];
  if (filter === 'upload') return cards.filter(c => c.source_type === 'upload');
  if (filter === 'generated') return cards.filter(c => c.source_type === 'generated');
  return cards.filter(c => c.required && c.status === 'missing');
}

/**
 * Computes consistent completion progress across Master + active Shipment.
 */
export function computeCombinedProgress(
  state: WorkspaceDocumentState | null,
  activeShipmentId?: number | null
): WorkspaceProgress {
  const phases = getCombinedPhasesForShipment(state, activeShipmentId);
  let ready = 0;
  let total = 0;
  for (const p of phases) {
    for (const d of p?.docs || []) {
      if (!d.required) continue;
      total++;
      if (d.status === 'final' || d.status === 'sent' || d.status === 'verified') {
        ready++;
      }
    }
  }
  return {
    ready,
    total,
    percent: total > 0 ? (ready / total) * 100 : 0
  };
}

/**
 * Computes phase dot indicators (grey for future phases beyond pipelineStage).
 */
export function computePhaseDots(
  state: WorkspaceDocumentState | null,
  pipelineStage: number,
  activeShipmentId?: number | null
): Record<number, PhaseStatusColor> {
  const dots: Record<number, PhaseStatusColor> = {};
  const phases = getCombinedPhasesForShipment(state, activeShipmentId);
  for (const p of phases) {
    if (p.phase > (pipelineStage || 1)) {
      dots[p.phase] = 'grey';
    } else {
      dots[p.phase] = p.status_color;
    }
  }
  return dots;
}
