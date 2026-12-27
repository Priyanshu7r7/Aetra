import { describe, expect, it } from 'vitest';
import { ComplianceAdvisory } from '../models/document-workspace.models';
import {
  classifyWtoAdvisory,
  detectAffectedOriginCountries,
  getWtoExporterGuidance,
  sortAndDedupeAdvisories
} from './wto-advisory.util';

const makeAdv = (overrides: Partial<ComplianceAdvisory>): ComplianceAdvisory => ({
  id: 'G/SPS/N/ARE/35',
  document_symbol: 'G/SPS/N/ARE/35',
  title: 'Quarantine measures to regulate the importation of live sheep and goat and their products originating from Serbia',
  summary: 'In compliance with Ministerial Decree...',
  area: 'SPS',
  country_iso: 'AE',
  country_name: 'United Arab Emirates',
  published_date: '2014-07-14',
  source: 'WTO_EPING',
  ...overrides
});

describe('wto-advisory.util', () => {
  it('extracts distinct affected origin countries and ignores destination country', () => {
    expect(detectAffectedOriginCountries(makeAdv({}))).toEqual(['Serbia']);
    expect(
      detectAffectedOriginCountries(
        makeAdv({
          document_symbol: 'G/SPS/N/ARE/37',
          title: 'Quarantine measures to regulate the importation of live sheep and goat and their products originating from Bosnia and Herzegovina'
        })
      )
    ).toEqual(['Bosnia and Herzegovina']);
    expect(
      detectAffectedOriginCountries(
        makeAdv({
          document_symbol: 'G/SPS/N/ARE/149',
          title: 'United Arab Emirates is imposing a temporary ban on the importation of all kinds of live ruminants from South Africa, in addition to a ban from Letsemeng in South Africa'
        })
      )
    ).toEqual(['South Africa']);
    expect(
      detectAffectedOriginCountries(
        makeAdv({
          document_symbol: 'G/SPS/N/ARE/69',
          title: 'Ministerial Decree concerning the regulation of the import of Live animals (sheep, goat and cattle) and their products (Proposal)',
          summary: 'General authorization procedures for exporting to the United Arab Emirates.'
        })
      )
    ).toEqual([]);
  });

  it('classifies origin-scoped notices accurately without hiding deal-origin matches', () => {
    const serbia = classifyWtoAdvisory(makeAdv({}), 'IN', 'AE');
    expect(serbia.scope).toBe('other_origin');
    expect(serbia.isOtherOrigin).toBe(true);

    const general = classifyWtoAdvisory(
      makeAdv({
        document_symbol: 'G/SPS/N/ARE/69',
        title: 'Ministerial Decree concerning the regulation of the import of Live animals',
        summary: 'General requirements for live animals.'
      }),
      'IN',
      'AE'
    );
    expect(general.scope).toBe('general');
    expect(general.isOtherOrigin).toBe(false);

    const multiWithIndia = classifyWtoAdvisory(
      makeAdv({
        title: 'Temporary ban on live goats originating from Serbia, India and Mexico'
      }),
      'IN',
      'AE'
    );
    expect(multiWithIndia.scope).toBe('match');
    expect(multiWithIndia.isOtherOrigin).toBe(false);
    expect(multiWithIndia.affectedCountries).toEqual(['Serbia', 'India', 'Mexico']);
  });

  it('deduplicates case/whitespace symbols and sorts newest-first', () => {
    const result = sortAndDedupeAdvisories([
      makeAdv({ id: 'g/sps/n/are/35', document_symbol: ' g/sps/n/are/35 ', published_date: '2014-07-14' }),
      makeAdv({ id: 'G/SPS/N/ARE/35', document_symbol: 'G/SPS/N/ARE/35', published_date: '2014-07-14' }),
      makeAdv({ id: 'G/SPS/N/ARE/69', document_symbol: 'G/SPS/N/ARE/69', published_date: '2015-11-10' }),
      makeAdv({ id: 'G/SPS/N/ARE/149', document_symbol: 'G/SPS/N/ARE/149', published_date: '2018-06-05' }),
      makeAdv({ id: 'G/SPS/N/ARE/99', document_symbol: 'G/SPS/N/ARE/99', published_date: '' })
    ]);
    expect(result.map(a => a.document_symbol.trim().toUpperCase())).toEqual([
      'G/SPS/N/ARE/149',
      'G/SPS/N/ARE/69',
      'G/SPS/N/ARE/35',
      'G/SPS/N/ARE/99'
    ]);
  });

  it('tailors SPS guidance by HS chapter instead of always saying Phytosanitary', () => {
    const liveGoat = getWtoExporterGuidance(makeAdv({ area: 'SPS' }), '0104', 'United Arab Emirates');
    expect(liveGoat.toLowerCase()).toContain('veterinary health certificate');
    expect(liveGoat.toLowerCase()).not.toContain('phytosanitary');

    const meat = getWtoExporterGuidance(makeAdv({ area: 'SPS' }), '0204', 'United Arab Emirates');
    expect(meat.toLowerCase()).toContain('cold-chain');

    const rice = getWtoExporterGuidance(makeAdv({ area: 'SPS' }), '100630', 'United Arab Emirates');
    expect(rice.toLowerCase()).toContain('phytosanitary');

    const oil = getWtoExporterGuidance(makeAdv({ area: 'SPS' }), '151219', 'United States');
    expect(oil.toLowerCase()).toContain('food safety');

    const tbt = getWtoExporterGuidance(makeAdv({ area: 'TBT' }), '848180', 'Germany');
    expect(tbt.toLowerCase()).toContain('labeling');
  });
});
