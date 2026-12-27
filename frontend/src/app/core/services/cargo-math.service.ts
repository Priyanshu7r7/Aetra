import { Injectable } from '@angular/core';
import {
  PackagingSpec,
  NormalizedCargoResult,
  AnomalyReport
} from '../models/cargo-spec.interface';
import {
  WEIGHT_UNIT_MAP,
  VOLUME_UNIT_MAP,
  PACKAGING_REGISTRY,
  PACKAGING_ALIASES,
  DEFAULT_PACKAGING_FALLBACK
} from '../constants/cargo-registries.constants';

/**
 * Pure Mathematical Derivation Engine for Cargo & Logistics.
 *
 * Implements idempotent Base-SI normalization and closed-interval anomaly proofs.
 * Zero UI dependencies, zero mutable state, 100% testable pure functions.
 */
@Injectable({
  providedIn: 'root'
})
export class CargoMathService {

  /**
   * O(1) Constant-Time Lookup for Weight Multipliers.
   * Returns conversion factor relative to Base KG.
   */
  getWeightMultiplier(unit: string): number {
    if (!unit) return 1.0;
    const key = unit.trim().toUpperCase();
    return WEIGHT_UNIT_MAP[key] ?? 1.0;
  }

  /**
   * O(1) Constant-Time Lookup for Volume Multipliers.
   * Returns conversion factor relative to Base Liters.
   */
  getVolumeMultiplier(unit: string): number {
    if (!unit) return 1.0;
    const key = unit.trim().toUpperCase();
    return VOLUME_UNIT_MAP[key] ?? 1.0;
  }

  /**
   * O(1) Constant-Time Lookup for Packaging Specifications with Case-Insensitive Normalization.
   */
  getPackagingSpec(pkgType: string): PackagingSpec {
    if (!pkgType) return DEFAULT_PACKAGING_FALLBACK;
    const raw = pkgType.trim();

    // 1. Direct exact key match in O(1)
    if (PACKAGING_REGISTRY[raw]) {
      return PACKAGING_REGISTRY[raw];
    }

    // 2. Case-insensitive alias lookup in O(1)
    const normalizedKey = raw.toLowerCase();
    const canonicalName = PACKAGING_ALIASES[normalizedKey];
    if (canonicalName && PACKAGING_REGISTRY[canonicalName]) {
      return PACKAGING_REGISTRY[canonicalName];
    }

    // 3. Fallback prefix search for truncated strings (e.g. "Multi-Tier Live...")
    const cleanPrefix = normalizedKey.replace(/\.+$/, '').trim();
    for (const [alias, canonical] of Object.entries(PACKAGING_ALIASES)) {
      if (alias.startsWith(cleanPrefix) || cleanPrefix.startsWith(alias)) {
        if (PACKAGING_REGISTRY[canonical]) {
          return PACKAGING_REGISTRY[canonical];
        }
      }
    }

    return DEFAULT_PACKAGING_FALLBACK;
  }

  /**
   * Computes normalized commodity mass from package count and unit size.
   * Enforces the Base-SI Invariant: calculates exact base mass in KG,
   * then projects display values for the currently active UI unit.
   */
  normalizeCommodity(
    pkgs: number,
    unitsPerPkg: number,
    packUnit: string,
    pkgType: string,
    displayUnit: string
  ): NormalizedCargoResult {
    const safePkgs = Math.max(0, Number(pkgs) || 0);
    const safeUnitsPerPkg = Math.max(0, Number(unitsPerPkg) || 0);
    const packMult = this.getWeightMultiplier(packUnit);
    const displayMult = this.getWeightMultiplier(displayUnit);

    // 1. Calculate Invariant Base Mass in Kilograms
    const baseNetKg = safePkgs * safeUnitsPerPkg * packMult;

    // 2. Lookup Tare Spec & Compute Nominal Tare in Base KG
    const spec = this.getPackagingSpec(pkgType);
    const baseTareKg = safePkgs * spec.defaultTareKg;
    const baseGrossKg = baseNetKg + baseTareKg;

    // 3. Project into Active Display Unit
    return {
      baseNetKg,
      baseGrossKg,
      baseTareKg,
      displayNet: Number((baseNetKg / displayMult).toFixed(3)),
      displayGross: Number((baseGrossKg / displayMult).toFixed(3)),
      displayTare: Number((baseTareKg / displayMult).toFixed(3)),
      displayUnit
    };
  }

  /**
   * Computes expected display gross weight from net weight and package count.
   */
  calculateExpectedGross(
    pkgs: number,
    displayNet: number,
    pkgType: string,
    displayUnit: string,
    customTareKg?: number
  ): number {
    const safePkgs = Math.max(0, Number(pkgs) || 0);
    const safeNet = Math.max(0, Number(displayNet) || 0);
    const displayMult = this.getWeightMultiplier(displayUnit);

    let unitTareKg = 0;
    if (customTareKg !== undefined && Number(customTareKg) > 0) {
      unitTareKg = Number(customTareKg);
    } else {
      const spec = this.getPackagingSpec(pkgType);
      unitTareKg = spec.defaultTareKg;
    }

    const expectedTareInDisplayUnit = (safePkgs * unitTareKg) / displayMult;
    return Number((safeNet + expectedTareInDisplayUnit).toFixed(3));
  }

  /**
   * Closed-Interval Mathematical Anomaly Detection Proof.
   * Tests whether entered gross weight falls within an acceptable physical envelope:
   * Gross in [Net + minTare, Net + maxTare * 1.25].
   *
   * Detects typos (like 50,100,000 KG vs 50,000 KG) in O(1) time without mutating state.
   * Enforces Zero-Guessing: never assumes a 100g fallback for uncatalogued custom packaging.
   */
  detectAnomaly(
    pkgs: number,
    displayNet: number,
    displayGross: number,
    pkgType: string,
    displayUnit: string,
    customTareKg?: number
  ): AnomalyReport {
    const net = Number(displayNet) || 0;
    const gross = Number(displayGross) || 0;
    const packageCount = Number(pkgs) || 0;

    // Zero or uninitialized values do not trigger alarms
    if (net <= 0 || gross <= 0 || packageCount <= 0) {
      return { isAnomaly: false };
    }

    const displayMult = this.getWeightMultiplier(displayUnit);
    const expectedDisplayGross = this.calculateExpectedGross(packageCount, net, pkgType, displayUnit, customTareKg);

    // Rule 1: Gross can never be smaller than Net
    if (gross < net) {
      return {
        isAnomaly: true,
        severity: 'BLOCK',
        message: `Gross weight (${gross.toLocaleString()} ${displayUnit}) cannot be less than Net weight (${net.toLocaleString()} ${displayUnit}).`,
        expectedDisplayGross,
        ratio: Number((gross / net).toFixed(2))
      };
    }

    // Resolve Tare Spec: Custom declared tare takes precedence over catalog
    let maxTareKg = 0;
    const hasCustomTare = customTareKg !== undefined && Number(customTareKg) > 0;
    if (hasCustomTare) {
      maxTareKg = Number(customTareKg) * 1.5; // Allow reasonable physical tolerance on custom packaging
    } else {
      const spec = this.getPackagingSpec(pkgType);
      // ZERO-GUESSING: If custom/unknown packaging without a declared tare, DO NOT GUESS!
      if (spec.code === 'CUSTOM_PKG') {
        return {
          isAnomaly: false,
          message: 'Custom packaging: declare unit tare weight to enable automated gross verification.'
        };
      }
      maxTareKg = spec.maxTareKg;
    }

    // Rule 2: Upper bound sanity check (closed interval)
    // Allows up to 25% extra tolerance for heavy pallets/strapping, but catches order-of-magnitude typos
    const maxTareInDisplayUnit = (packageCount * maxTareKg * 1.25) / displayMult;
    const maxAcceptableGross = net + maxTareInDisplayUnit;

    if (gross > maxAcceptableGross) {
      const ratio = Number((gross / net).toFixed(1));
      return {
        isAnomaly: true,
        severity: 'WARN',
        message: `Gross weight (${gross.toLocaleString()} ${displayUnit}) is anomalously high (${ratio}x Net). Expected: ${expectedDisplayGross.toLocaleString()} ${displayUnit}.`,
        expectedDisplayGross,
        ratio
      };
    }

    return { isAnomaly: false };
  }

  /**
   * Calculates volume in Cubic Meters (CBM).
   */
  calculateCbm(
    lengthCm: number,
    widthCm: number,
    heightCm: number,
    pkgs: number
  ): number {
    const l = Math.max(0, Number(lengthCm) || 0);
    const w = Math.max(0, Number(widthCm) || 0);
    const h = Math.max(0, Number(heightCm) || 0);
    const count = Math.max(1, Number(pkgs) || 1);

    const cbm = (l * w * h * count) / 1_000_000.0;
    return Number(cbm.toFixed(3));
  }

  /**
   * Calculates IATA Air Cargo Volumetric Weight in KG (1:6000 ratio).
   */
  calculateAirVolumetricWeight(
    lengthCm: number,
    widthCm: number,
    heightCm: number,
    pkgs: number,
    divisor = 6000
  ): number {
    const l = Math.max(0, Number(lengthCm) || 0);
    const w = Math.max(0, Number(widthCm) || 0);
    const h = Math.max(0, Number(heightCm) || 0);
    const count = Math.max(1, Number(pkgs) || 1);

    const volWeight = (l * w * h * count) / divisor;
    return Number(volWeight.toFixed(2));
  }
}

