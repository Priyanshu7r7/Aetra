export type SchemaFieldScope = 'commodity' | 'exporter' | 'importer' | 'deal_cert';

export interface SectorLicenseCatalogEntry {
  key: string;
  label: string;
  countries?: string[];
  semanticSlot?:
    | 'food'
    | 'vet'
    | 'pharma'
    | 'chemical'
    | 'polymer'
    | 'leather'
    | 'forestry'
    | 'paper'
    | 'textiles'
    | 'ceramics'
    | 'precious'
    | 'minerals'
    | 'metals'
    | 'oem'
    | 'defense'
    | 'general';
  placeholder?: string;
}

const EU_EFTA_CODES = [
  'AL', 'AT', 'BE', 'BG', 'CH', 'CY', 'CZ', 'DE', 'DK', 'EE', 'ES', 'EU',
  'FI', 'FR', 'GR', 'HR', 'HU', 'IE', 'IS', 'IT', 'LI', 'LT', 'LU', 'LV',
  'MT', 'NL', 'NO', 'PL', 'PT', 'RO', 'SE', 'SI', 'SK'
];
const GCC_CODES = ['AE', 'BH', 'KW', 'OM', 'QA', 'SA'];
const ASEAN_BLOC_FALLBACK_CODES = ['BN', 'KH', 'LA', 'MM', 'MY', 'PH', 'SG', 'TH', 'TL', 'VN'];

export const EXPORTER_SECTOR_LICENSE_CATALOG: SectorLicenseCatalogEntry[] = [
  { key: 'fssai_license_no', label: 'India FSSAI Food Safety License No.', countries: ['IN'], semanticSlot: 'food', placeholder: '14-digit FSSAI Central License' },
  { key: 'apeda_reg_no', label: 'India APEDA Livestock / Meat Reg No.', countries: ['IN'], semanticSlot: 'vet', placeholder: 'APEDA RCMC / Abattoir Reg No.' },
  { key: 'cdsco_mfg_license', label: 'India CDSCO Drug & Medical Export License', countries: ['IN'], semanticSlot: 'pharma', placeholder: 'Form 25/28 or MD Mfg License No.' },
  { key: 'fda_registration_no', label: 'US FDA Food Facility Registration No.', countries: ['US'], semanticSlot: 'food', placeholder: '11-digit FDA Facility Reg No.' },
  { key: 'us_fda_est_id', label: 'US FDA Establishment / FEI No.', countries: ['US'], semanticSlot: 'pharma', placeholder: 'FEI or NDC Labeler Code' },
  { key: 'us_epa_reg_no', label: 'US EPA TSCA / FIFRA Exporter Reg No.', countries: ['US'], semanticSlot: 'chemical', placeholder: 'EPA Establishment / TSCA ID' },
  { key: 'aqta_license_no', label: 'Azerbaijan AQTA Food Safety Register No.', countries: ['AZ'], semanticSlot: 'food', placeholder: 'AQTA Exporter Facility ID' },
  { key: 'cn_exporter_reg_no', label: 'China Customs (GACC) Exporter Reg No.', countries: ['CN'], semanticSlot: 'food', placeholder: 'GACC / CIQ Export Facility Code' },
  { key: 'cn_nmpa_reg_no', label: 'China NMPA Drug / Medical Export License', countries: ['CN'], semanticSlot: 'pharma', placeholder: 'NMPA Mfg / Export Cert No.' },
  { key: 'uk_fsa_fbo_no', label: 'UK FSA / DEFRA Export Approval No.', countries: ['GB'], semanticSlot: 'food', placeholder: 'UK Approval / FBO Reference' },
  { key: 'gb_mhra_mfg_license', label: 'UK MHRA Mfg / Medical Export License', countries: ['GB'], semanticSlot: 'pharma', placeholder: 'MIA / WDA / MHRA ID' },
  { key: 'br_mapa_sif_no', label: 'Brazil MAPA / SIF Establishment No.', countries: ['BR'], semanticSlot: 'food', placeholder: 'SIF / DIPOA Federal Inspection No.' },
  { key: 'au_daff_est_no', label: 'Australia DAFF Export Establishment No.', countries: ['AU'], semanticSlot: 'food', placeholder: 'DAFF Registered Establishment ID' },
  { key: 'ca_sfcr_license_no', label: 'Canada CFIA SFCR Export License No.', countries: ['CA'], semanticSlot: 'food', placeholder: '8-character SFCR License ID' },
  { key: 'jp_maff_exporter_id', label: 'Japan MAFF / MHLW Export Facility ID', countries: ['JP'], semanticSlot: 'food', placeholder: 'MHLW Approved Establishment No.' },
  { key: 'kr_mfds_exporter_id', label: 'Korea MFDS / APQA Export Facility ID', countries: ['KR'], semanticSlot: 'food', placeholder: 'MFDS Approved Facility No.' },
  { key: 'id_bpom_exporter_id', label: 'Indonesia BPOM / Kementan Exporter ID', countries: ['ID'], semanticSlot: 'food', placeholder: 'BPOM MD / PSAT Export Registration' },
  { key: 'eu_plant_approval_no', label: 'EU Approved Establishment / TRACES ID', countries: EU_EFTA_CODES, semanticSlot: 'food', placeholder: 'e.g. DE NI 10023 EG' },
  { key: 'eu_reach_reg_no', label: 'EU REACH / ECHA Registration Ref', countries: EU_EFTA_CODES, semanticSlot: 'chemical', placeholder: 'REACH Registration / OR No.' },
  { key: 'eu_mdr_eudamed_id', label: 'EU GMP / EUDAMED Actor Registration ID', countries: EU_EFTA_CODES, semanticSlot: 'pharma', placeholder: 'EUDAMED SRN / EudraGMDP MIA' },
  { key: 'gcc_food_authority_no', label: 'GCC Municipal / Food Safety Reg No.', countries: GCC_CODES, semanticSlot: 'food', placeholder: 'Food Authority Export Reg No.' },
  { key: 'asean_food_authority_no', label: 'ASEAN Food / Sanitary Authority ID', countries: ASEAN_BLOC_FALLBACK_CODES, semanticSlot: 'food', placeholder: 'e.g. NAFIQAD / Thai FDA Reg No.' },
  { key: 'origin_food_authority_no', label: 'Exporter Food Safety / Sanitary License', semanticSlot: 'food', placeholder: 'National Food Authority Reg No.' },
  { key: 'origin_vet_quarantine_id', label: 'Exporter Veterinary / Quarantine Facility ID', semanticSlot: 'vet', placeholder: 'Export Quarantine Facility Reg No.' },
  { key: 'origin_pharma_gmp_no', label: 'Exporter GMP / Medical Device License No.', semanticSlot: 'pharma', placeholder: 'WHO-GMP / ISO 13485 Regulatory ID' },
  { key: 'origin_chemical_mfg_license', label: 'Exporter Chemical / Hazmat Mfg License No.', semanticSlot: 'chemical', placeholder: 'Chemical / Hazardous Export Permit No.' },
  { key: 'origin_forestry_exporter_id', label: 'Exporter Forestry / ISPM-15 Facility ID', semanticSlot: 'forestry', placeholder: 'Timber / Kiln Treatment Facility Reg' },
  { key: 'origin_precious_metals_license', label: 'Exporter Bullion / Kimberley / Jewellery License', semanticSlot: 'precious', placeholder: 'Precious Metals / Kimberley Permit' },
  { key: 'origin_minerals_export_license', label: 'Exporter Mining / Petroleum Export License', semanticSlot: 'minerals', placeholder: 'Mining / Hydrocarbon Concession No.' },
  { key: 'origin_steel_mill_iso_no', label: 'Exporter Mill / ISO 9001 Quality Registration', semanticSlot: 'metals', placeholder: 'Mill / ISO Metal Producer Reg No.' },
  { key: 'origin_oem_mfg_license', label: 'Exporter OEM / ISO / WMI Manufacturing ID', semanticSlot: 'oem', placeholder: 'Manufacturer WMI / ISO Export ID' },
  { key: 'origin_polymer_mfg_license', label: 'Exporter Polymer / Plastics & Tyre Reg No.', semanticSlot: 'polymer', placeholder: 'Polymer / EPR / Tyre Mfg Export ID' },
  { key: 'origin_leather_export_license', label: 'Exporter Leather / Tannery & CITES Permit ID', semanticSlot: 'leather', placeholder: 'Tannery / Veterinary Hide Export Permit No.' },
  { key: 'origin_paper_forestry_license', label: 'Exporter Pulp / Paper & FSC Mill Reg No.', semanticSlot: 'paper', placeholder: 'Mill / FSC Chain-of-Custody Export ID' },
  { key: 'origin_textile_mfg_license', label: 'Exporter Textile / Apparel & Footwear Reg No.', semanticSlot: 'textiles', placeholder: 'Textile Export Council / Factory Reg No.' },
  { key: 'origin_ceramics_export_license', label: 'Exporter Stone / Ceramics & Glass Quality ID', semanticSlot: 'ceramics', placeholder: 'Quarry / Ceramic Export Quality Reg No.' },
  { key: 'origin_defense_export_license', label: 'Exporter Defense / Controlled Goods License No.', semanticSlot: 'defense', placeholder: 'National Arms / Dual-Use Export License No.' },
  { key: 'origin_consumer_mfg_license', label: 'Exporter Chamber / Product Conformity License No.', semanticSlot: 'general', placeholder: 'Sector Manufacturing / Export Registration ID' }
];

const LICENSE_LABEL_MAP = new Map<string, string>(
  EXPORTER_SECTOR_LICENSE_CATALOG.map((e) => [e.key, e.label])
);

export function getSectorLicenseLabel(key: string): string {
  return LICENSE_LABEL_MAP.get(key) || key.replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());
}

export function getSectorLicensesForCountry(countryCode?: string): SectorLicenseCatalogEntry[] {
  const up = (countryCode || '').trim().toUpperCase();
  const specific = EXPORTER_SECTOR_LICENSE_CATALOG.filter((e) => e.countries && e.countries.includes(up));
  const coveredSlots = new Set(specific.map((e) => e.semanticSlot).filter(Boolean));
  const global = EXPORTER_SECTOR_LICENSE_CATALOG.filter(
    (e) => !e.countries && (!e.semanticSlot || !coveredSlots.has(e.semanticSlot))
  );
  return [...specific, ...global];
}

export function applyFirmDefaultsToCategoryData(
  uiSchema: any,
  existingCategoryData: Record<string, any> | null | undefined,
  firmDefaults: Record<string, string> | null | undefined
): { mergedData: Record<string, any>; autoFilledKeys: string[] } {
  const mergedData: Record<string, any> = { ...(existingCategoryData || {}) };
  const autoFilledKeys: string[] = [];
  const props = uiSchema?.properties;
  if (!props || !firmDefaults) {
    return { mergedData, autoFilledKeys };
  }

  for (const key of Object.keys(props)) {
    const def = props[key];
    if (!def?.firm_default_eligible) continue;
    const defVal = String(firmDefaults[key] || '').trim();
    if (!defVal) continue;
    const curRaw = mergedData[key];
    const curVal = curRaw === null || curRaw === undefined ? '' : String(curRaw).trim();
    if (!curVal) {
      mergedData[key] = defVal;
      autoFilledKeys.push(key);
    }
  }
  return { mergedData, autoFilledKeys };
}

const UNLOCODE_EXACT_RE = /^[A-Z]{2}[A-Z2-9]{3}$/;
const UNLOCODE_PAREN_RE = /\(([A-Z]{2}[A-Z2-9]{3})\)/;

/** Strictly infers ISO-2 country code from uppercase 5-char UN/LOCODE tokens (e.g. "USLAX", "Port of Houston (USHOU)"). Free-text/title-case cities return "". */
export function inferCountryFromPortCode(port?: string | null): string {
  const trimmed = (port || '').trim();
  if (!trimmed) return '';
  if (UNLOCODE_EXACT_RE.test(trimmed)) {
    return trimmed.slice(0, 2);
  }
  const match = UNLOCODE_PAREN_RE.exec(trimmed);
  if (match && match[1]) {
    return match[1].slice(0, 2);
  }
  return '';
}

export function isFieldOwnedByFirmCountry(
  def: any,
  uiSchema: any,
  firmCountry?: string | null
): boolean {
  const firmUp = (firmCountry || '').trim().toUpperCase();
  if (!firmUp) return true;
  const meta = uiSchema?._meta;
  if (!meta) return true;
  const fieldCountry = (def?.source_license_key ? meta.effective_dispatch : meta.effective_origin) || '';
  const fieldUp = String(fieldCountry).trim().toUpperCase();
  if (!fieldUp) return true;
  return firmUp === fieldUp;
}

export function computeDefaultSyncSelection(
  uiSchema: any,
  formValue: Record<string, any> | null | undefined,
  firmDefaults: Record<string, string> | null | undefined,
  userToggledOverrides: Record<string, boolean>,
  firmCountry?: string | null
): string[] {
  const props = uiSchema?.properties;
  if (!props || !formValue) return [];

  const keysToSync: string[] = [];
  for (const key of Object.keys(props)) {
    const def = props[key];
    if (!def?.firm_default_eligible) continue;
    if (!isFieldOwnedByFirmCountry(def, uiSchema, firmCountry)) continue;

    const curVal = formValue[key] === null || formValue[key] === undefined ? '' : String(formValue[key]).trim();
    if (!curVal) continue;

    const existingDefault = String(firmDefaults?.[key] || '').trim();
    if (existingDefault === curVal) continue; // unchanged

    if (key in userToggledOverrides) {
      if (userToggledOverrides[key]) keysToSync.push(key);
      continue;
    }

    // Auto-check first-time learning; keep merchant overrides unchecked by default
    if (!existingDefault) {
      keysToSync.push(key);
    }
  }
  return keysToSync;
}

export function getScopeBadgeInfo(scope?: string): { text: string; cssClass: string } | null {
  switch (scope) {
    case 'exporter':
      return { text: 'Exporter License', cssClass: 'scope-exporter' };
    case 'importer':
      return { text: 'Importer Permit', cssClass: 'scope-importer' };
    case 'deal_cert':
      return { text: 'Deal Cert', cssClass: 'scope-cert' };
    case 'commodity':
      return { text: 'Spec', cssClass: 'scope-spec' };
    default:
      return null;
  }
}
