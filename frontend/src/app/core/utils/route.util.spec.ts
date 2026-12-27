import { describe, it, expect } from 'vitest';
import {
  buildDealDocumentsRoute,
  buildDealRoute,
  buildLeadRoute,
  getRoleBasePrefix,
  isOpaquePublicId,
  resolveWtoNoticeUrl
} from './route.util';

describe('route.util', () => {
  it('resolves role prefixes cleanly', () => {
    expect(getRoleBasePrefix('individual')).toBe('individual');
    expect(getRoleBasePrefix('/individual/lead/lead_123')).toBe('individual');
    expect(getRoleBasePrefix('firm_owner')).toBe('firm');
    expect(getRoleBasePrefix('/firm/lead/30')).toBe('firm');
  });

  it('builds canonical lead and deal routes', () => {
    expect(buildLeadRoute('lead_abc', 'firm_owner')).toEqual(['/firm/lead', 'lead_abc']);
    expect(buildDealRoute('lead_abc', 'deal_xyz', 'firm_owner')).toEqual([
      '/firm/lead',
      'lead_abc',
      'deal',
      'deal_xyz'
    ]);
    expect(buildDealDocumentsRoute('lead_abc', 'deal_xyz', '/individual/lead/1')).toEqual([
      '/individual/lead',
      'lead_abc',
      'deal',
      'deal_xyz',
      'documents'
    ]);
  });

  it('detects opaque public IDs accurately', () => {
    expect(isOpaquePublicId('lead_fe3d8484')).toBe(true);
    expect(isOpaquePublicId('deal_ed7a6874')).toBe(true);
    expect(isOpaquePublicId('30')).toBe(false);
    expect(isOpaquePublicId(51)).toBe(false);
  });

  it('rewrites retired docs.wto.org directdoc links to working ePing portal URLs', () => {
    expect(
      resolveWtoNoticeUrl(
        'https://docs.wto.org/imrd/directdoc.asp?DDFDocuments/T/G/SPS/NJPN459.doc',
        'G/SPS/N/JPN/459'
      )
    ).toBe('https://eping.wto.org/en/Search/Index?documentSymbol=G%2FSPS%2FN%2FJPN%2F459');

    expect(resolveWtoNoticeUrl('', 'G/SPS/N/JPN/695')).toBe(
      'https://eping.wto.org/en/Search/Index?documentSymbol=G%2FSPS%2FN%2FJPN%2F695'
    );
    expect(resolveWtoNoticeUrl('https://eping.wto.org/en/Notification/123', 'G/SPS/N/JPN/695')).toBe(
      'https://eping.wto.org/en/Notification/123'
    );
  });
});
