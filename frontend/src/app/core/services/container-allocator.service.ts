import { Injectable } from '@angular/core';
import {
  ContainerSpec,
  ContainerPayloadReport,
  NormalizedCargoResult
} from '../models/cargo-spec.interface';
import {
  CONTAINER_REGISTRY,
  DEFAULT_CONTAINER_FALLBACK
} from '../constants/cargo-registries.constants';
import { CargoMathService } from './cargo-math.service';

/**
 * Container Payload & Allocation Service.
 *
 * Implements:
 * 1. ISO CSC container payload rating evaluations.
 * 2. O(k) Symmetrical Greedy Allocation Algorithm for balanced cargo splits.
 * 3. Multi-container bin synchronization.
 */
@Injectable({
  providedIn: 'root'
})
export class ContainerAllocatorService {

  constructor(private cargoMath: CargoMathService) {}

  /**
   * O(1) / Smart Canonical Matcher for Container Specifications.
   * Resolves raw container names, labels, and ISO codes to ContainerSpec.
   * Returns null if non-FCL transport mode is specified (e.g. Air, LCL, Bulk).
   */
  getContainerSpec(containerType: string | null | undefined): ContainerSpec | null {
    if (!containerType) {
      return CONTAINER_REGISTRY['20GP'] || DEFAULT_CONTAINER_FALLBACK;
    }

    const raw = containerType.trim();
    const upper = raw.toUpperCase();

    // 1. Non-FCL modes do not have ocean container payload limits
    if (
      upper.includes('AIR') ||
      upper.includes('LCL') ||
      upper.includes('LOOSE') ||
      upper.includes('BREAKBULK') ||
      upper.includes('BULK VESSEL')
    ) {
      return null;
    }

    // 2. Livestock carrier deck pens (0 container tare, breakbulk deck rating)
    if (upper.includes('LIVESTOCK') || upper.includes('DECK PEN')) {
      return CONTAINER_REGISTRY['LIVESTOCK_PENS'] || null;
    }

    // 2. Direct exact key match
    if (CONTAINER_REGISTRY[upper]) {
      return CONTAINER_REGISTRY[upper];
    }

    // 3. Canonical pattern matching based on ISO dimensions and equipment codes
    if (upper.includes('45HC') || (upper.includes('45') && upper.includes('HIGH CUBE'))) {
      return CONTAINER_REGISTRY['45HC'];
    }
    if (upper.includes('40HR') || (upper.includes('40') && upper.includes('REEFER'))) {
      return CONTAINER_REGISTRY['40HR'];
    }
    if (upper.includes('20RE') || (upper.includes('20') && upper.includes('REEFER'))) {
      return CONTAINER_REGISTRY['20RE'];
    }
    if (upper.includes('40HC') || (upper.includes('40') && upper.includes('HIGH CUBE'))) {
      return CONTAINER_REGISTRY['40HC'];
    }
    if (upper.includes('40OT') || (upper.includes('40') && upper.includes('OPEN TOP'))) {
      return CONTAINER_REGISTRY['40OT'];
    }
    if (upper.includes('20OT') || (upper.includes('20') && upper.includes('OPEN TOP'))) {
      return CONTAINER_REGISTRY['20OT'];
    }
    if (upper.includes('40FR') || (upper.includes('40') && upper.includes('FLAT RACK'))) {
      return CONTAINER_REGISTRY['40FR'];
    }
    if (upper.includes('20FR') || (upper.includes('20') && upper.includes('FLAT RACK'))) {
      return CONTAINER_REGISTRY['20FR'];
    }
    if (upper.includes('40') || upper.includes("40'")) {
      return CONTAINER_REGISTRY['40GP'];
    }
    if (upper.includes('20') || upper.includes("20'")) {
      return CONTAINER_REGISTRY['20GP'];
    }

    return DEFAULT_CONTAINER_FALLBACK;
  }

  /**
   * Evaluates cargo weight against container legal payload ratings.
   * Based on ISO 668 and CSC (Convention for Safe Containers) safety limits.
   */
  evaluatePayload(
    netWeight: number,
    grossWeight: number,
    displayUnit: string,
    containerType?: string | null
  ): ContainerPayloadReport {
    const spec = this.getContainerSpec(containerType);

    // If transport mode is non-FCL or unrestricted, no FCL overload applies
    if (!spec) {
      return {
        isOverloaded: false,
        netKg: 0,
        grossKg: 0,
        maxPayloadKg: Infinity,
        maxGrossMassKg: Infinity,
        overloadKg: 0,
        recommendedContainers: 1,
        containerName: containerType || 'Custom'
      };
    }

    const mult = this.cargoMath.getWeightMultiplier(displayUnit);
    const safeNet = Math.max(0, Number(netWeight) || 0);
    const safeGross = Math.max(0, Number(grossWeight) || 0);

    const netKg = safeNet * mult;
    const grossKg = safeGross * mult;

    // Check payload rating (cargo mass) and gross rating (cargo + tare mass)
    const isOverNetPayload = netKg > spec.maxPayloadKg;
    const isOverGrossRating = grossKg > 0 && (grossKg + spec.standardTareKg) > spec.maxGrossMassKg;
    const isOverloaded = isOverNetPayload || isOverGrossRating;

    const overloadKg = isOverloaded
      ? Math.max(
          netKg > spec.maxPayloadKg ? netKg - spec.maxPayloadKg : 0,
          grossKg > 0 ? (grossKg + spec.standardTareKg) - spec.maxGrossMassKg : 0
        )
      : 0;

    const recommendedContainers = isOverloaded && spec.maxPayloadKg > 0
      ? Math.max(1, Math.ceil(netKg / spec.maxPayloadKg))
      : 1;

    let message: string | undefined;
    if (isOverloaded) {
      const formattedOverload = Math.round(overloadKg).toLocaleString();
      const formattedMax = spec.maxPayloadKg.toLocaleString();
      const formattedNet = Math.round(netKg).toLocaleString();
      message = `Cargo (${formattedNet} KG) exceeds ${spec.name} maximum legal payload (${formattedMax} KG) by ${formattedOverload} KG. Requires at least ${recommendedContainers} containers.`;
    }

    const utilizationPercent = spec.maxPayloadKg > 0
      ? Number(((netKg / spec.maxPayloadKg) * 100).toFixed(1))
      : 0;

    return {
      isOverloaded,
      netKg: Math.round(netKg),
      grossKg: Math.round(grossKg),
      maxPayloadKg: spec.maxPayloadKg,
      maxGrossMassKg: spec.maxGrossMassKg,
      overloadKg: Math.round(overloadKg),
      utilizationPercent,
      recommendedContainers,
      recommendedContainerCount: recommendedContainers,
      containerName: spec.name,
      message
    };
  }

  /**
   * Symmetrical Greedy Allocation Algorithm (O(k) Complexity).
   *
   * Splits an overloaded commodity line item across k balanced containers.
   * Guarantees:
   * 1. Total package count is perfectly conserved (sum of bins = total packages).
   * 2. Zero fractional packages.
   * 3. Symmetrical distribution (e.g. 1000 bags into 2 bins = 500 & 500 bags).
   * 4. Idempotent re-normalization of net and gross weights per container.
   */
  splitCommodityLineItem(
    lineItem: any,
    displayUnit: string,
    containerType?: string | null
  ): any[] {
    const spec = this.getContainerSpec(containerType);
    if (!spec) {
      return [lineItem];
    }

    const mult = this.cargoMath.getWeightMultiplier(displayUnit);
    const totalPkgs = Math.max(0, Number(lineItem.pkgs) || Number(lineItem.quantity) || 0);
    const netWeight = Math.max(0, Number(lineItem.net_weight) || 0);
    const netKg = netWeight * mult;

    // If not overloaded or cannot be split, return as-is
    if (netKg <= spec.maxPayloadKg || totalPkgs <= 1 || spec.maxPayloadKg <= 0) {
      return [lineItem];
    }

    const k = Math.ceil(netKg / spec.maxPayloadKg);
    const basePkgs = Math.floor(totalPkgs / k);
    const remainder = totalPkgs % k;

    const unitsPerPkg = Number(lineItem.units_per_pkg) || 0;
    const packUnit = lineItem.pack_size_unit || lineItem.unit || 'KG';
    const pkgType = lineItem.pkg_type || 'PP Bags';

    const result: any[] = [];

    for (let i = 0; i < k; i++) {
      const pkgsThisBin = basePkgs + (i < remainder ? 1 : 0);

      // Re-derive mathematically exact weights for this container
      const norm: NormalizedCargoResult = this.cargoMath.normalizeCommodity(
        pkgsThisBin,
        unitsPerPkg,
        packUnit,
        pkgType,
        displayUnit
      );

      result.push({
        ...lineItem,
        id: i === 0 ? lineItem.id : undefined, // First preserves DB id, others create new records
        container_no: i === 0 ? (lineItem.container_no || '') : '',
        pkgs: pkgsThisBin,
        quantity: pkgsThisBin,
        net_weight: norm.displayNet,
        gross_weight: norm.displayGross,
        cbm: lineItem.dimensions_cm
          ? this.cargoMath.calculateCbm(
              lineItem.length_cm || 0,
              lineItem.width_cm || 0,
              lineItem.height_cm || 0,
              pkgsThisBin
            )
          : lineItem.cbm
      });
    }

    return result;
  }

  /**
   * Synchronizes containers_data array when a line item is split into k bins.
   * Ensures that containers_data contains at least k container entries.
   */
  syncContainersData(
    existingContainers: any[],
    requiredCount: number,
    defaultType = "20' Standard (20GP)"
  ): any[] {
    const updated = Array.isArray(existingContainers) ? [...existingContainers] : [];
    while (updated.length < requiredCount) {
      updated.push({
        container_no: '',
        seal_no: '',
        tare_weight: '',
        type: defaultType
      });
    }
    return updated;
  }
}

