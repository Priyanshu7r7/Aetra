import { Injectable } from '@angular/core';
import {
  CargoValidationSummary,
  AnomalyReport,
  ContainerPayloadReport
} from '../models/cargo-spec.interface';
import { CargoMathService } from './cargo-math.service';
import { ContainerAllocatorService } from './container-allocator.service';

/**
 * Shared Cargo Validation Engine.
 *
 * Single source of truth for cargo and packaging rules across the system.
 * Evaluates mathematical consistency, closed-interval anomaly bounds,
 * container structural payload ratings, and regulatory safety overlays.
 *
 * Reusable by both real-time UI components (Shipment Accordion) and
 * pre-flight export gates (Document Readiness Modal).
 */
@Injectable({
  providedIn: 'root'
})
export class CargoValidationService {

  constructor(
    private cargoMath: CargoMathService,
    private allocator: ContainerAllocatorService
  ) {}

  /**
   * Reactively validates a single cargo line item in O(1) time.
   * Used for inline row diagnostics, instant badge coloring, and button state.
   */
  validateLineItem(
    lineItem: any,
    displayUnit: string,
    containerType?: string,
    isCommodity = false
  ): { anomaly: AnomalyReport; overload: ContainerPayloadReport } {
    if (!lineItem) {
      return {
        anomaly: { isAnomaly: false },
        overload: {
          isOverloaded: false,
          netKg: 0,
          grossKg: 0,
          maxPayloadKg: Infinity,
          overloadKg: 0,
          utilizationPercent: 0,
          recommendedContainers: 1,
          recommendedContainerCount: 1,
          containerName: containerType || 'Custom'
        }
      };
    }

    const pkgs = Number(lineItem.pkgs) || Number(lineItem.quantity) || 0;
    const net = Number(lineItem.net_weight) || 0;
    const gross = Number(lineItem.gross_weight) || 0;
    const pkgType = lineItem.pkg_type || '';

    // 1. Check Gross Anomaly via Closed-Interval Proof
    const anomaly = this.cargoMath.detectAnomaly(pkgs, net, gross, pkgType, displayUnit, lineItem.custom_tare_kg);

    // 2. Check Container Payload Overload Rating
    const overload = this.allocator.evaluatePayload(
      net,
      gross,
      displayUnit,
      containerType || lineItem.container_type
    );

    return { anomaly, overload };
  }

  /**
   * Comprehensive Shipment Validation.
   *
   * Analyzes an entire shipment model across:
   * - Individual line item mathematical invariants (Gross >= Net, packaging tare reasonableness).
   * - Commodity pack size cross-multiplication consistency.
   * - Container physical payload limits (individual and multi-line aggregates).
   * - Hazardous/IMDG mandatory regulatory declarations.
   *
   * Categorizes issues into BLOCKS (stops generation), WARNINGS (amber advisory), and INFOS.
   */
  validateShipment(formModel: any, isCommodity: boolean): CargoValidationSummary {
    const blocks: string[] = [];
    const warnings: string[] = [];
    const infos: string[] = [];

    if (!formModel) {
      return { blocks, warnings, infos, isValid: true };
    }

    const items: any[] = Array.isArray(formModel.line_items) ? formModel.line_items : [];
    const displayUnit: string = formModel.weight_unit || 'MT';
    const shipmentContainerType: string = formModel.container_type || "20' Standard (20GP)";

    if (items.length === 0) {
      infos.push('No cargo line items added to this shipment yet.');
      return { blocks, warnings, infos, isValid: true };
    }

    // Map to aggregate weights per container number for multi-line checks
    const containerAggregates = new Map<string, { netKg: number; grossKg: number; lines: number[] }>();

    items.forEach((item: any, idx: number) => {
      const lineNum = idx + 1;
      const desc = item.commodity_description?.trim() || item.description?.trim() || `Line #${lineNum}`;
      const pkgs = Number(item.pkgs) || Number(item.quantity) || 0;
      const net = Number(item.net_weight) || 0;
      const gross = Number(item.gross_weight) || 0;
      const pkgType = item.pkg_type || '';
      const lineContainerType = item.container_type || shipmentContainerType;

      // 1. Math Anomaly Detection
      const anomaly = this.cargoMath.detectAnomaly(pkgs, net, gross, pkgType, displayUnit, item.custom_tare_kg);
      if (anomaly.isAnomaly) {
        if (anomaly.severity === 'BLOCK') {
          blocks.push(`${desc}: ${anomaly.message}`);
        } else {
          warnings.push(`${desc}: ${anomaly.message}`);
        }
      }

      // 2. Individual Line Container Overload
      const overload = this.allocator.evaluatePayload(net, gross, displayUnit, lineContainerType);
      if (overload.isOverloaded) {
        warnings.push(`${desc}: ${overload.message}`);
      }

      // 3. Commodity Pack Consistency (pkgs * units_per_pkg * multiplier approx equal net)
      if (isCommodity && pkgs > 0 && Number(item.units_per_pkg) > 0) {
        const packUnit = item.pack_size_unit || 'KG';
        const packMult = this.cargoMath.getWeightMultiplier(packUnit);
        const displayMult = this.cargoMath.getWeightMultiplier(displayUnit);

        const expectedNetKg = pkgs * Number(item.units_per_pkg) * packMult;
        const actualNetKg = net * displayMult;
        const discrepancyKg = Math.abs(expectedNetKg - actualNetKg);

        // Allow small fractional rounding tolerance (<= 0.5 KG)
        if (discrepancyKg > 0.5) {
          const expectedDisplay = Number((expectedNetKg / displayMult).toFixed(3));
          warnings.push(
            `${desc}: Package count (${pkgs}) × Pack size (${item.units_per_pkg} ${packUnit}) equals ${expectedDisplay} ${displayUnit}, but Net Weight is set to ${net} ${displayUnit}.`
          );
        }
      }

      // 4. Packaging Selection
      if (isCommodity && !pkgType) {
        infos.push(`${desc}: Packaging type not specified. Default tare assumptions applied.`);
      }

      // 5. Container Aggregation
      const containerNo = (item.container_no || '').trim().toUpperCase();
      if (containerNo) {
        const current = containerAggregates.get(containerNo) || { netKg: 0, grossKg: 0, lines: [] };
        current.netKg += overload.netKg;
        current.grossKg += overload.grossKg;
        current.lines.push(lineNum);
        containerAggregates.set(containerNo, current);
      }
    });

    // 6. Multi-Line Container Aggregates Evaluation
    containerAggregates.forEach((agg, containerNo) => {
      if (agg.lines.length > 1) {
        const spec = this.allocator.getContainerSpec(shipmentContainerType);
        if (spec && agg.netKg > spec.maxPayloadKg) {
          const overloadKg = Math.round(agg.netKg - spec.maxPayloadKg).toLocaleString();
          warnings.push(
            `Container [${containerNo}]: Aggregate cargo across lines (${agg.lines.join(', ')}) is ${Math.round(agg.netKg).toLocaleString()} KG, exceeding ${spec.name} limit (${spec.maxPayloadKg.toLocaleString()} KG) by ${overloadKg} KG.`
          );
        }
      }
    });

    // 7. Dangerous Goods / Hazardous Compliance
    if (formModel.is_hazardous) {
      const un = (formModel.un_number || '').trim().toUpperCase();
      if (!un) {
        blocks.push('Hazardous cargo: Mandatory UN Number (e.g. UN 1993) is missing.');
      } else if (!un.startsWith('UN') && !/^\d{4}$/.test(un)) {
        warnings.push(`Hazardous cargo: UN Number "${un}" does not match standard 4-digit format (e.g. UN 1203).`);
      }

      if (!formModel.imdg_class || !String(formModel.imdg_class).trim()) {
        blocks.push('Hazardous cargo: Mandatory IMDG Hazard Class is missing.');
      }

      if (!formModel.dg_emergency_contact || !String(formModel.dg_emergency_contact).trim()) {
        warnings.push('Hazardous cargo: 24/7 Emergency Response Telephone Contact is recommended.');
      }
    }

    return {
      blocks,
      warnings,
      infos,
      isValid: blocks.length === 0
    };
  }
}

