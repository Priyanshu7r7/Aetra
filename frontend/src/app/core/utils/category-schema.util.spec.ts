import { describe, it, expect } from 'vitest';
import {
  applyFirmDefaultsToCategoryData,
  computeDefaultSyncSelection,
  getSectorLicenseLabel,
  getSectorLicensesForCountry,
  inferCountryFromPortCode
} from './category-schema.util';

describe('category-schema.util', () => {
  const sampleSchema = {
    properties: {
      animal_breed: { type: 'string', label: 'Breed', scope: 'commodity' },
      fssai_license_no: {
        type: 'string',
        label: 'FSSAI Food Safety License No.',
        scope: 'exporter',
        firm_default_eligible: true
      },
      moccae_import_permit_no: {
        type: 'string',
        label: 'UAE MOCCAE Permit',
        scope: 'importer',
        firm_default_eligible: false
      }
    }
  };

  it('pre-fills empty firm_default_eligible fields while preserving historical saved values', () => {
    const emptyDeal = applyFirmDefaultsToCategoryData(
      sampleSchema,
      { animal_breed: 'Basmati' },
      { fssai_license_no: '10023022000111' }
    );
    expect(emptyDeal.mergedData['fssai_license_no']).toBe('10023022000111');
    expect(emptyDeal.autoFilledKeys).toEqual(['fssai_license_no']);

    // Historical saved deal value must never be overwritten by FirmProfile defaults
    const closedDeal = applyFirmDefaultsToCategoryData(
      sampleSchema,
      { fssai_license_no: '99999999999999' },
      { fssai_license_no: '10023022000111' }
    );
    expect(closedDeal.mergedData['fssai_license_no']).toBe('99999999999999');
    expect(closedDeal.autoFilledKeys).toEqual([]);
  });

  it('auto-syncs on first-time capture but defaults merchant overrides to per-deal only unless opted in', () => {
    // First-time: firmDefaults has no fssai -> checked automatically
    expect(
      computeDefaultSyncSelection(sampleSchema, { fssai_license_no: '10023022000111' }, {}, {})
    ).toEqual(['fssai_license_no']);

    // Merchant override: existing firmDefault present -> NOT synced unless toggled true
    expect(
      computeDefaultSyncSelection(
        sampleSchema,
        { fssai_license_no: '22222222222222' },
        { fssai_license_no: '10023022000111' },
        {}
      )
    ).toEqual([]);

    expect(
      computeDefaultSyncSelection(
        sampleSchema,
        { fssai_license_no: '22222222222222' },
        { fssai_license_no: '10023022000111' },
        { fssai_license_no: true }
      )
    ).toEqual(['fssai_license_no']);

    expect(getSectorLicenseLabel('fssai_license_no')).toContain('FSSAI');

    const afKeys = getSectorLicensesForCountry('AF').map((e) => e.key);
    expect(afKeys).toContain('origin_food_authority_no');
    expect(afKeys).toContain('origin_chemical_mfg_license');
    expect(afKeys).toContain('origin_textile_mfg_license');
    expect(afKeys).toContain('origin_consumer_mfg_license');
    expect(afKeys.length).toBe(16);

    const inKeys = getSectorLicensesForCountry('IN').map((e) => e.key);
    expect(inKeys).toContain('fssai_license_no');
    expect(inKeys).toContain('apeda_reg_no');
    expect(inKeys).toContain('cdsco_mfg_license');
    expect(inKeys).toContain('origin_textile_mfg_license');
    expect(inKeys.length).toBe(16);

    const usKeys = getSectorLicensesForCountry('US').map((e) => e.key);
    expect(usKeys).toContain('us_epa_reg_no');
    expect(usKeys).not.toContain('origin_chemical_mfg_license');
  });

  it('infers ISO country strictly from 5-char uppercase UN/LOCODE tokens without city false positives', () => {
    expect(inferCountryFromPortCode('USLAX')).toBe('US');
    expect(inferCountryFromPortCode('Port of Houston (USHOU)')).toBe('US');
    expect(inferCountryFromPortCode('INNSA')).toBe('IN');
    expect(inferCountryFromPortCode('Delhi')).toBe('');
    expect(inferCountryFromPortCode('Perth')).toBe('');
    expect(inferCountryFromPortCode('Cairo')).toBe('');
    expect(inferCountryFromPortCode('Mundra Port')).toBe('');
    expect(inferCountryFromPortCode('Singapore')).toBe('');
    expect(inferCountryFromPortCode('Mumbai')).toBe('');
  });

  it('guards Firm Profile auto-sync against third-country fields while permitting owned dispatch fields', () => {
    const reexportSchema = {
      _meta: {
        effective_origin: 'US',
        effective_dispatch: 'IN',
        effective_dest: 'AE',
        is_reexport: true
      },
      properties: {
        fda_registration_no: { type: 'string', label: 'US FDA', firm_default_eligible: true },
        dispatch_fssai_license_no: {
          type: 'string',
          label: 'Re-Exporter FSSAI',
          firm_default_eligible: true,
          source_license_key: 'fssai_license_no'
        }
      }
    };

    // Firm is IN: US origin FDA must never auto-sync; Indian dispatch FSSAI (first-time) must auto-sync
    expect(
      computeDefaultSyncSelection(
        reexportSchema,
        { fda_registration_no: 'FDA-123', dispatch_fssai_license_no: '10023022000111' },
        {},
        {},
        'IN'
      )
    ).toEqual(['dispatch_fssai_license_no']);
  });
});
