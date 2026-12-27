import { PackagingSpec, ContainerSpec } from '../models/cargo-spec.interface';

/**
 * Constant-Time O(1) Weight Unit Multiplier Registry.
 * Normalizes all mass units to the SI Base Unit: Kilograms (KG).
 */
export const WEIGHT_UNIT_MAP: Readonly<Record<string, number>> = Object.freeze({
  'KG': 1.0,
  'KGS': 1.0,
  'KILOGRAM': 1.0,
  'KILOGRAMS': 1.0,
  'MT': 1000.0,
  'MTS': 1000.0,
  'TON': 1000.0,
  'TONS': 1000.0,
  'METRIC TON': 1000.0,
  'METRIC TONS': 1000.0,
  'LBS': 0.45359237,
  'LB': 0.45359237,
  'POUND': 0.45359237,
  'POUNDS': 0.45359237,
  'G': 0.001,
  'GRAM': 0.001,
  'GRAMS': 0.001,
  'OZ': 0.028349523125,
  'OUNCE': 0.028349523125,
  'OUNCES': 0.028349523125,
  'QUINTAL': 100.0,
  'QUINTALS': 100.0,
  'QTL': 100.0
});

/**
 * Constant-Time O(1) Volume Unit Multiplier Registry.
 * Normalizes all liquid and volumetric units to the Base Unit: Liters (L).
 */
export const VOLUME_UNIT_MAP: Readonly<Record<string, number>> = Object.freeze({
  'L': 1.0,
  'LITER': 1.0,
  'LITERS': 1.0,
  'LTR': 1.0,
  'CBM': 1000.0,
  'M3': 1000.0,
  'CUBIC METER': 1000.0,
  'CUBIC METERS': 1000.0,
  'GAL': 3.785411784,
  'GALLON': 3.785411784,
  'GALLONS': 3.785411784,
  'US GAL': 3.785411784,
  'BBL': 158.987295,
  'BARREL': 158.987295,
  'BARRELS': 158.987295
});

/**
 * Constant-Time O(1) Packaging Tare Registry.
 * Provides physical tare weight boundaries for closed-interval anomaly proofs.
 * Gross weight is mathematically validated against: [Net + minTare, Net + maxTare].
 */
export const PACKAGING_REGISTRY: Readonly<Record<string, PackagingSpec>> = Object.freeze({
  'PP Bags': {
    code: 'PP_BAG',
    name: 'PP Bags (Polypropylene)',
    category: 'bag',
    minTareKg: 0.060,
    defaultTareKg: 0.100,
    maxTareKg: 0.180,
    description: 'Standard woven polypropylene bags for grain, rice, and sugar (typically 25kg/50kg).'
  },
  'Jute Bags': {
    code: 'JUTE_BAG',
    name: 'Jute / Gunny Bags',
    category: 'bag',
    minTareKg: 0.350,
    defaultTareKg: 0.500,
    maxTareKg: 0.900,
    description: 'Traditional natural burlap/gunny sacks for coffee, cocoa beans, and potatoes.'
  },
  'Paper Bags': {
    code: 'PAPER_BAG',
    name: 'Paper Bags',
    category: 'bag',
    minTareKg: 0.080,
    defaultTareKg: 0.150,
    maxTareKg: 0.250,
    description: 'Multi-wall kraft paper sacks for flour, cement, and powdered chemicals.'
  },
  'Bags': {
    code: 'BAGS_GEN',
    name: 'Bags (General)',
    category: 'bag',
    minTareKg: 0.080,
    defaultTareKg: 0.120,
    maxTareKg: 0.300,
    description: 'General industrial bags.'
  },
  'Jumbo Bags': {
    code: 'FIBC_JUMBO',
    name: 'Jumbo Bags (FIBC 1 MT)',
    category: 'bag',
    minTareKg: 1.500,
    defaultTareKg: 2.200,
    maxTareKg: 3.500,
    description: 'Flexible Intermediate Bulk Containers (big bags) for 1 to 1.5 Metric Ton payloads.'
  },
  'Master Cartons': {
    code: 'MASTER_CARTON',
    name: 'Master Cartons',
    category: 'carton',
    minTareKg: 0.400,
    defaultTareKg: 0.800,
    maxTareKg: 1.600,
    description: 'Heavy 5-ply corrugated export outer boxes for manufactured goods.'
  },
  'Cartons': {
    code: 'CARTON_GEN',
    name: 'Cartons / Boxes',
    category: 'carton',
    minTareKg: 0.300,
    defaultTareKg: 0.600,
    maxTareKg: 1.200,
    description: 'Standard corrugated inner and outer boxes.'
  },
  'Wooden Crates': {
    code: 'WOODEN_CRATE',
    name: 'Wooden Crates',
    category: 'specialist',
    minTareKg: 8.000,
    defaultTareKg: 18.000,
    maxTareKg: 45.000,
    description: 'Fumigated ISPM-15 compliant timber crates for machinery, stone, and heavy parts.'
  },
  'Steel Drums': {
    code: 'STEEL_DRUM',
    name: 'Steel Drums (200L)',
    category: 'drum',
    minTareKg: 16.000,
    defaultTareKg: 19.500,
    maxTareKg: 24.000,
    description: 'Standard 200 Liter (55 Gallon) tight-head or open-top carbon steel drums.'
  },
  'Plastic Drums': {
    code: 'PLASTIC_DRUM',
    name: 'Plastic Drums (200L)',
    category: 'drum',
    minTareKg: 8.000,
    defaultTareKg: 9.500,
    maxTareKg: 12.000,
    description: 'High-density polyethylene (HDPE) 200L chemical and food-grade drums.'
  },
  'IBC Totes': {
    code: 'IBC_TOTE',
    name: 'IBC Totes (1,000L)',
    category: 'bulk_liquid',
    minTareKg: 50.000,
    defaultTareKg: 58.000,
    maxTareKg: 65.000,
    description: '1,000 Liter composite intermediate bulk container with galvanized steel tubular cage.'
  },
  'Flexitank': {
    code: 'FLEXITANK',
    name: 'Flexitank (24,000L)',
    category: 'bulk_liquid',
    minTareKg: 90.000,
    defaultTareKg: 120.000,
    maxTareKg: 160.000,
    description: 'Multi-layer food-grade polyethylene bladder with steel bulkhead installed in 20ft box.'
  },
  'Pallets': {
    code: 'PALLET',
    name: 'Pallets',
    category: 'pallet',
    minTareKg: 15.000,
    defaultTareKg: 22.000,
    maxTareKg: 30.000,
    description: 'Standard wooden Euro or ISO 4-way entry pallets.'
  },
  'Tins': {
    code: 'TINS',
    name: 'Tins / Cans',
    category: 'specialist',
    minTareKg: 0.400,
    defaultTareKg: 0.800,
    maxTareKg: 1.500,
    description: 'Metal cans and tins for edible oils and ghee.'
  },
  'Bales': {
    code: 'BALES',
    name: 'Bales',
    category: 'specialist',
    minTareKg: 0.500,
    defaultTareKg: 1.200,
    maxTareKg: 3.000,
    description: 'Compressed and strapped bales for raw cotton, wool, and textile fibers.'
  },
  'Rolls': {
    code: 'ROLLS',
    name: 'Rolls',
    category: 'specialist',
    minTareKg: 0.200,
    defaultTareKg: 0.500,
    maxTareKg: 1.500,
    description: 'Rolls on cardboard cores for fabric, plastic film, and paper.'
  },
  'Air Stalls': {
    code: 'AIR_STALL',
    name: 'Air Stalls (ST)',
    category: 'specialist',
    minTareKg: 700.000,
    defaultTareKg: 850.000,
    maxTareKg: 1100.000,
    description: 'IATA Live Animals Regulations (LAR) certified twin air stalls for horses.'
  },
  'Livestock Pens': {
    code: 'LIVESTOCK_PEN',
    name: 'Livestock Pens (Multi-Tier)',
    category: 'specialist',
    minTareKg: 70.000,
    defaultTareKg: 100.000,
    maxTareKg: 150.000,
    description: 'Galvanized tubular steel pen modules with slatted composite flooring, feed troughs, and water nipples for small ruminants.'
  },
  'Livestock Crates': {
    code: 'LIVESTOCK_CRATE',
    name: 'Livestock Crates',
    category: 'specialist',
    minTareKg: 15.000,
    defaultTareKg: 25.000,
    maxTareKg: 45.000,
    description: 'Ventilated timber and wire-mesh transit crates for small animals, sheep, or poultry.'
  }
});

/**
 * O(1) Hash Map for Case-Insensitive Packaging Alias Normalization.
 * Eliminates false-positive weight anomaly warnings caused by variations in user packaging strings.
 */
export const PACKAGING_ALIASES: Readonly<Record<string, string>> = Object.freeze({
  'multi-tier livestock pens': 'Livestock Pens',
  'livestock pens (multi-tier)': 'Livestock Pens',
  'livestock pen': 'Livestock Pens',
  'livestock pens': 'Livestock Pens',
  'multi-tier live...': 'Livestock Pens',
  'multi-tier live': 'Livestock Pens',
  'livestock crate': 'Livestock Crates',
  'livestock crates': 'Livestock Crates',
  'air stalls (live animals)': 'Air Stalls',
  'air stalls': 'Air Stalls',
  'air stall': 'Air Stalls',
  'flexitank (24,000l)': 'Flexitank',
  'flexitank': 'Flexitank',
  'flexitanks': 'Flexitank',
  'ibc totes (1,000l)': 'IBC Totes',
  'ibc totes': 'IBC Totes',
  'ibc tote': 'IBC Totes',
  'wooden crates': 'Wooden Crates',
  'wooden crate': 'Wooden Crates',
  'crates': 'Wooden Crates',
  'pallets': 'Standard Pallet',
  'standard pallet': 'Standard Pallet',
  'pp bags': 'PP Bags (50kg)',
  'jute bags': 'Jute Bags (50kg)',
  'paper bags': 'Paper Bags (25kg)',
  'master cartons': 'Master Cartons',
  'steel drums': 'Steel Drums (200L)',
  'rolls': 'Rolls',
  'bales': 'Bales'
});

/**
 * Constant-Time O(1) Container Specification Registry.
 * Enforces ISO 668 dimensions and Convention for Safe Containers (CSC) maximum ratings.
 */
export const CONTAINER_REGISTRY: Readonly<Record<string, ContainerSpec>> = Object.freeze({
  '20GP': {
    code: '20GP',
    name: "20' Standard (20GP)",
    standardTareKg: 2280,
    maxGrossMassKg: 30480,
    maxPayloadKg: 28200,
    internalVolumeCbm: 33.2
  },
  '40GP': {
    code: '40GP',
    name: "40' Standard (40GP)",
    standardTareKg: 3750,
    maxGrossMassKg: 30480,
    maxPayloadKg: 26730,
    internalVolumeCbm: 67.7
  },
  '40HC': {
    code: '40HC',
    name: "40' High Cube (40HC)",
    standardTareKg: 3900,
    maxGrossMassKg: 32500,
    maxPayloadKg: 28600,
    internalVolumeCbm: 76.4
  },
  '45HC': {
    code: '45HC',
    name: "45' High Cube (45HC)",
    standardTareKg: 4800,
    maxGrossMassKg: 32500,
    maxPayloadKg: 27700,
    internalVolumeCbm: 86.0
  },
  '20RE': {
    code: '20RE',
    name: "20' Reefer",
    standardTareKg: 3050,
    maxGrossMassKg: 30480,
    maxPayloadKg: 27430,
    internalVolumeCbm: 28.3
  },
  '40HR': {
    code: '40HR',
    name: "40' Reefer High Cube",
    standardTareKg: 4480,
    maxGrossMassKg: 34000,
    maxPayloadKg: 29520,
    internalVolumeCbm: 67.5
  },
  '20OT': {
    code: '20OT',
    name: "20' Open Top",
    standardTareKg: 2400,
    maxGrossMassKg: 30480,
    maxPayloadKg: 28080,
    internalVolumeCbm: 32.5
  },
  '40OT': {
    code: '40OT',
    name: "40' Open Top",
    standardTareKg: 4000,
    maxGrossMassKg: 30480,
    maxPayloadKg: 26480,
    internalVolumeCbm: 66.5
  },
  '20FR': {
    code: '20FR',
    name: "20' Flat Rack",
    standardTareKg: 2750,
    maxGrossMassKg: 31000,
    maxPayloadKg: 28250,
    internalVolumeCbm: 27.9
  },
  '40FR': {
    code: '40FR',
    name: "40' Flat Rack",
    standardTareKg: 5200,
    maxGrossMassKg: 45000,
    maxPayloadKg: 39800,
    internalVolumeCbm: 55.0
  },
  'LIVESTOCK_PENS': {
    code: 'LIVESTOCK_PENS',
    name: 'Livestock Carrier (Deck Pens)',
    standardTareKg: 0,
    maxGrossMassKg: 500000,
    maxPayloadKg: 500000,
    internalVolumeCbm: 400.0
  }
});

/**
 * Universal fallback packaging specification for custom/uncatalogued goods.
 */
export const DEFAULT_PACKAGING_FALLBACK: PackagingSpec = Object.freeze({
  code: 'CUSTOM_PKG',
  name: 'Custom / Other Packaging',
  category: 'specialist',
  minTareKg: 0,
  defaultTareKg: 0,
  maxTareKg: 0,
  description: 'Custom or uncatalogued packaging profile requiring explicit user-declared tare.'
});

/**
 * Universal fallback container specification (Standard 20GP).
 */
export const DEFAULT_CONTAINER_FALLBACK: ContainerSpec = CONTAINER_REGISTRY['20GP'];

/**
 * Strict Mode-to-Equipment Contract.
 * Enforces that transport mode strictly dictates valid equipment options.
 * Zero string-sniffing across unrelated fields.
 */
export const MODE_EQUIPMENT_MAP: Readonly<Record<string, readonly string[]>> = Object.freeze({
  'Sea': Object.freeze([
    "20' Standard (20GP)",
    "40' Standard (40GP)",
    "40' High Cube (40HC)",
    "45' High Cube (45HC)",
    "20' Reefer",
    "40' Reefer",
    "20' Open Top",
    "40' Open Top",
    "20' Flat Rack",
    "40' Flat Rack",
    "LCL (Loose Cargo)"
  ]),
  'Livestock Carrier (Sea)': Object.freeze([
    "Livestock Carrier (Deck Pens)"
  ]),
  'Air': Object.freeze([
    "Air Freight (ULD Pallet)",
    "Air Stalls (Triple)",
    "Air Stalls (Twin)"
  ]),
  'Road': Object.freeze([
    "Standard Trailer (40ft)",
    "Flatbed Truck",
    "Refrigerated Truck"
  ])
});

/**
 * Master Standard Packaging Catalog (aligned with UN/ECE Rec 21 and ISO 2165).
 * Used across the Deal Wizard and Shipment Details line items.
 */
export const STANDARD_PACKAGING_OPTIONS: ReadonlyArray<{ label: string; value: string; unCode: string }> = Object.freeze([
  { label: 'PP Bags (Polypropylene) — 50kg', value: 'PP Bags', unCode: 'BG' },
  { label: 'Jute / Gunny Bags — 50kg', value: 'Jute Bags', unCode: '5H' },
  { label: 'Paper Bags — 25kg', value: 'Paper Bags', unCode: '5M' },
  { label: 'Bags (General)', value: 'Bags', unCode: 'BG' },
  { label: 'Jumbo Bags (FIBC) — 1,000kg', value: 'Jumbo Bags', unCode: '4G' },
  { label: 'Master Cartons / Boxes', value: 'Master Cartons', unCode: 'CT' },
  { label: 'Cartons / Boxes', value: 'Cartons', unCode: 'BX' },
  { label: 'Wooden Crates', value: 'Wooden Crates', unCode: 'CR' },
  { label: 'Steel Drums (200L)', value: 'Steel Drums', unCode: '1A' },
  { label: 'Plastic Drums (200L)', value: 'Plastic Drums', unCode: '1H' },
  { label: 'IBC Totes (1,000L)', value: 'IBC Totes', unCode: '31HA1' },
  { label: 'Flexitank (24,000L)', value: 'Flexitank', unCode: 'FX' },
  { label: 'Air Stalls (Live Animals)', value: 'Air Stalls', unCode: 'ST' },
  { label: 'Livestock Pens (Multi-Tier)', value: 'Livestock Pens', unCode: 'PEN' },
  { label: 'Livestock Crates', value: 'Livestock Crates', unCode: 'CR' },
  { label: 'Standard Pallets', value: 'Pallets', unCode: 'PX' },
  { label: 'Tins / Cans', value: 'Tins', unCode: 'TN' },
  { label: 'Bales', value: 'Bales', unCode: 'BL' },
  { label: 'Rolls', value: 'Rolls', unCode: 'RO' },
  { label: 'Custom / Other Packaging', value: 'Custom', unCode: 'ZZ' }
]);

