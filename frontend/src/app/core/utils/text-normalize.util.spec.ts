import { describe, expect, it } from 'vitest';
import {
  cleanHSCodeDigits,
  normalizeByMode,
  normalizeCodeUpper,
  normalizeCompactCode,
  normalizeEmail,
  normalizeEntityTitle,
  normalizePortNameOrCode,
  normalizeSentence,
  normalizeSmartTitle
} from './text-normalize.util';

describe('text-normalize.util parity with Go utils/text_normalize', () => {
  it('matches all SmartTitle, EntityTitle, Sentence, CodeUpper, Port, Email parity vectors and is idempotent', () => {
    const vectors: Array<[string, (s: string) => string, string, string]> = [
      ['product lowercase', normalizeSmartTitle, 'cotton yarn', 'Cotton Yarn'],
      ['product units', normalizeSmartTitle, 'white rice 50 kg in 10 cm bags', 'White Rice 50 kg in 10 cm Bags'],
      ['product attached digit unit', normalizeSmartTitle, 'rice 50kg bags 200ml', 'Rice 50kg Bags 200ml'],
      ['product preserves acronyms', normalizeSmartTitle, 'ICUMSA 45 sugar', 'ICUMSA 45 Sugar'],
      ['product preserves mixed brand', normalizeSmartTitle, 'iPhone 16 pro pH 7 mRNA kit', 'iPhone 16 Pro pH 7 mRNA Kit'],
      ['product unicode', normalizeSmartTitle, 'münchen wheat & são paulo coffee', 'München Wheat & São Paulo Coffee'],
      ['product paren punctuation', normalizeSmartTitle, '(grade a) basmati', '(Grade A) Basmati'],
      ['entity legal suffix', normalizeEntityTitle, 'alpha grain exporters llc', 'Alpha Grain Exporters LLC'],
      ['entity gmbh & pvt ltd', normalizeEntityTitle, 'krupp engineering gmbh pvt ltd.', 'Krupp Engineering GmbH Pvt Ltd.'],
      ['sentence preserves newlines and mixed', normalizeSentence, '  grade a rice\n  pH 6.5 neutral  \n50kg bags ', 'Grade a rice\npH 6.5 neutral\n50kg bags'],
      ['sentence post-period preserves abbrev', normalizeSentence, 'good quality. fresh harvest; e.g. rice. 50kg bags! ready now?', 'Good quality. Fresh harvest; e.g. rice. 50kg bags! Ready now?'],
      ['code upper preserves multiline', normalizeCodeUpper, '  consignee: dubai  \n  cargo: goats ', 'CONSIGNEE: DUBAI\nCARGO: GOATS'],
      ['compact code strips space', normalizeCompactCode, '  mscu 1234567 ', 'MSCU1234567'],
      ['port delhi safe', normalizePortNameOrCode, 'delhi', 'Delhi'],
      ['port australia safe', normalizePortNameOrCode, 'australia', 'Australia'],
      ['port paren unlocode', normalizePortNameOrCode, 'port of houston (ushou)', 'Port of Houston (USHOU)'],
      ['port city abbr', normalizePortNameOrCode, 'houston, usa', 'Houston, USA'],
      ['port explicit upper', normalizePortNameOrCode, 'USLAX', 'USLAX'],
      ['port digit terminal', normalizePortNameOrCode, 'innsa1', 'INNSA1'],
      ['email lower trim', normalizeEmail, '  Buyer.Name@Example.COM ', 'buyer.name@example.com']
    ];

    for (const [, fn, input, want] of vectors) {
      const got = fn(input);
      expect(got).toBe(want);
      expect(fn(got)).toBe(got);
    }

    expect(cleanHSCodeDigits('8471.50.00')).toBe('84715000');
    expect(normalizeByMode('  kept untouched  ', 'none')).toBe('  kept untouched  ');
  });
});
