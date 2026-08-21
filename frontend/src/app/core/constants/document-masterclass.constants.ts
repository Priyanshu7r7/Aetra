// ─── TYPES ────────────────────────────────────────────────────────────────────

export interface DocPage {
  title?: string;        // Optional section heading
  fields?: DocField[];   // Structured label-value pairs
  clauses?: DocClause[]; // Numbered body paragraphs (legal text)
  table?: DocTableRow[]; // For invoice-style tables
  rawLines?: string[];   // Monospace/verbatim Swift-style text
}

export interface DocField {
  label: string;
  value: string;
  full?: boolean; // Spans full width
  bold?: boolean;
}

export interface DocClause {
  num?: string;
  heading?: string;
  body: string;
}

export interface DocTableRow {
  description: string;
  qty?: string;
  unit?: string;
  unitPrice?: string;
  amount?: string;
  bold?: boolean;
  borderTop?: boolean;
  full?: boolean;
}

export interface FraudRedFlag {
  icon: '🚩' | '⚠️' | '🛑';
  title: string;
  detail: string;
}

export interface TradeDocument {
  id: string;
  name: string;
  abbr: string;
  type: 'inbound' | 'outbound';
  bankGrade: 'Standard' | 'High' | 'Critical';
  layoutType?: 'letter' | 'terminal' | 'legal' | 'bl' | 'invoice';
  description: string;
  ucpRef?: string;
  pages: DocPage[];
  howToVerify: string[];
  redFlags: FraudRedFlag[];
  stampText?: string;
}


// ─── CATALOG ──────────────────────────────────────────────────────────────────

export const DOCUMENT_CATALOG: TradeDocument[] = [

  // ══════════════════════════════════════════════════════
  // 1. REQUEST FOR QUOTATION (RFQ)  — Hub ID: 'RFQ'
  // ══════════════════════════════════════════════════════
  {
    id: 'RFQ',
    name: 'Request for Quotation',
    abbr: 'RFQ',
    type: 'inbound',
    bankGrade: 'Standard',
    description: "The buyer's initial inquiry detailing quantity, quality, target price, and destination port.",

    pages: [
      {
        fields: [
          { label: 'COMPANY',  value: 'Global Trade & Commodities LLC'   },
          { label: 'ADDRESS',  value: 'P.O. Box 23812, Dubai, UAE'       },
          { label: 'REF NO.',  value: 'GTC/RFQ/2024/0098'                },
          { label: 'DATE',     value: 'October 14, 2024'                 },
        ]
      },
      {
        title: 'REQUEST FOR QUOTATION',
        fields: [
          { label: 'To',      value: 'Revoxim Global Exports Ltd.',              full: true },
          { label: 'Subject', value: 'RFQ — ICUMSA 45 Refined White Sugar', full: true, bold: true },
        ],
        clauses: [
          { body: 'We, Global Trade & Commodities LLC, a registered trading entity under Commercial Registration No. 1128872-DU, hereby submit this formal Request for Quotation for the procurement of refined white cane sugar conforming to the specifications listed below.' }
        ]
      },
      {
        title: 'PRODUCT SPECIFICATIONS',
        fields: [
          { label: 'Product',          value: 'Refined White Cane Sugar'                },
          { label: 'Grade',            value: 'ICUMSA 45 (Maximum 45 IU)'               },
          { label: 'Purity',           value: 'Min. 99.8% Sucrose'                      },
          { label: 'Moisture',         value: 'Max. 0.04%'                              },
          { label: 'Ash Content',      value: 'Max. 0.04%'                              },
          { label: 'Reducing Sugars',  value: 'Max. 0.03%'                              },
          { label: 'Packing',          value: '50 kg Polypropylene Bags (Heat-Sealed)'  },
          { label: 'Total Quantity',   value: '12,500 Metric Tons (MT) — First Shipment'},
          { label: 'Frequency',        value: 'Monthly — Contract Duration 12 Months'  },
          { label: 'Total Contract',   value: 'Approximately 150,000 MT (Annual)'       },
        ]
      },
      {
        title: 'COMMERCIAL TERMS',
        fields: [
          { label: 'Incoterms',          value: 'CIF — Port of Jebel Ali, Dubai (UAE)'    },
          { label: 'Target Price',       value: 'USD 410.00 per Metric Ton (CIF)'         },
          { label: 'Origin',             value: 'Brazil / Thailand (Acceptable)'          },
          { label: 'Payment Terms',      value: '100% Irrevocable L/C at Sight'           },
          { label: 'Required Documents', value: 'Commercial Invoice, Packing List, B/L, SGS Inspection Certificate, COO', full: true },
          { label: 'Inspection',         value: 'SGS or Bureau Veritas at Loading Port'   },
          { label: 'Response Required',  value: 'Within 3 (three) Business Days of receipt' },
        ]
      },
      {
        clauses: [
          { body: 'Interested suppliers are requested to submit their best offer via Soft Corporate Offer (SCO) in accordance with the terms outlined above. Any offer deviating from the specifications or terms must clearly state the deviation for evaluation purposes.' },
          { body: 'This RFQ does not constitute a commitment to purchase. Global Trade & Commodities LLC reserves the right to accept, reject, or negotiate any offer received.' }
        ]
      }
    ],

    howToVerify: [
      'Google the company name and verify it has a real website with a physical address. Cross-check with the Dubai DED Trade License registry.',
      'Verify the Contact Email domain matches the company domain (not Gmail/Yahoo).',
      'Call the phone number on the letterhead. Scammers use WhatsApp-only numbers.',
      'Check if the quantity requested is realistic — 150,000 MT/year is large but legitimate. Be suspicious of 500,000 MT+ from unknown entities.',
      'Request a copy of their Commercial Registration Certificate before proceeding.',
    ],

    redFlags: [
      { icon: '🚩', title: 'Generic Gmail/Yahoo Email',            detail: 'Real commodity buyers always use corporate email domains (e.g. @gtcllc.ae). A Gmail RFQ is 80% likely to be a time-waster or scammer.' },
      { icon: '🚩', title: 'No Physical Company Address',          detail: 'If the letterhead only has a P.O. Box with no street address or no verifiable DED license number, proceed with extreme caution.' },
      { icon: '⚠️', title: 'Unrealistically Low Target Price',    detail: 'If target price is $100+ below current market rates, the buyer is uninformed or using a fake RFQ to gather intel.' },
      { icon: '🛑', title: 'Demands Seller\'s Banking Info Upfront', detail: 'No legitimate buyer needs your bank coordinates before an SPA is signed. This is a data harvesting scam.' },
    ]
  },

  // ══════════════════════════════════════════════════════
  // 2. SOFT CORPORATE OFFER (SCO)  — Hub ID: 'SCO'
  // ══════════════════════════════════════════════════════
  {
    id: 'SCO',
    name: 'Soft Corporate Offer',
    abbr: 'SCO',
    type: 'outbound',
    bankGrade: 'Standard',
    description: 'Your non-binding price and terms reply, used to assess buyer seriousness before committing to legal documents.',

    pages: [
      {
        fields: [
          { label: 'ISSUING COMPANY', value: 'Revoxim Global Exports Ltd.'                    },
          { label: 'ADDRESS',         value: '15 Trade Tower, DAFZA, Dubai, UAE'             },
          { label: 'REG. NUMBER',     value: 'DAFZA/CORP/2019/00872'                         },
          { label: 'SCO REF.',        value: 'AGE/SCO/2024-0192/INT'                         },
          { label: 'ISSUED DATE',     value: 'October 15, 2024'                              },
          { label: 'VALIDITY',        value: '5 (Five) Business Days from date of issuance'  },
        ]
      },
      {
        title: 'SOFT CORPORATE OFFER (SCO)',
        fields: [
          { label: 'To',      value: 'Global Trade & Commodities LLC, Dubai, UAE', full: true },
          { label: 'From',    value: 'Revoxim Global Exports Ltd., Dubai, UAE',      full: true },
          { label: 'Subject', value: 'SCO — ICUMSA 45 Refined White Sugar (12,500 MT)', full: true, bold: true },
        ],
        clauses: [
          { body: 'We, Revoxim Global Exports Ltd., a duly registered commodity trading company, hereby present this Soft Corporate Offer to supply Refined White Cane Sugar conforming to ICUMSA 45 grade. This offer is non-binding and subject to the issuance of proper banking instruments by the buyer.' }
        ]
      },
      {
        title: 'COMMODITY DETAILS',
        fields: [
          { label: 'Product',       value: 'Refined White Cane Sugar ICUMSA 45'                    },
          { label: 'Quantity',      value: '12,500 Metric Tons (MT) — First Shipment'              },
          { label: 'Annual Volume', value: 'Up to 150,000 MT over 12 months'                       },
          { label: 'Origin',        value: 'Brazil (Primary) / Thailand (Alternate)'               },
          { label: 'Packing',       value: '50 Kg PP Bags, Heat-Sealed, Palletized'                },
          { label: 'Loading Port',  value: 'Port of Santos, Brazil / Laem Chabang, Thailand'       },
          { label: 'Inspection',    value: 'SGS or Bureau Veritas at Port of Loading — Seller\'s cost' },
        ]
      },
      {
        title: 'PRICE & PAYMENT',
        fields: [
          { label: 'Offered Price',  value: 'USD 425.00 per MT (CIF Jebel Ali)' },
          { label: 'Incoterms',      value: 'CIF — Port of Jebel Ali, Dubai, UAE' },
          { label: 'Payment Method', value: '100% Irrevocable, Confirmed Documentary Letter of Credit (DLC) at Sight' },
          { label: 'Payment Bank',   value: 'Issuing Bank must be a Top 25 ICC-rated bank or Tier 1 correspondent' },
          { label: 'UCP Compliance', value: 'LC must comply with UCP 600 (ICC Publication No. 600)' },
        ]
      },
      {
        title: 'PROCEDURES & NEXT STEPS',
        clauses: [
          { num: '01', heading: 'Buyer Response',         body: 'Buyer issues Letter of Intent (LOI) with full banking details and Bank Comfort Letter (BCL) confirming available funds.' },
          { num: '02', heading: 'Seller Issues FCO',      body: 'Upon verification of BCL, Seller issues Full Corporate Offer (FCO) with complete banking coordinates.' },
          { num: '03', heading: 'Buyer Issues ICPO',      body: 'Buyer issues Irrevocable Corporate Purchase Order (ICPO) on company letterhead, signed and sealed.' },
          { num: '04', heading: 'SPA & Proforma Invoice', body: 'Parties sign a Sales & Purchase Agreement (SPA) and Seller issues Proforma Invoice (PI).' },
          { num: '05', heading: 'Payment Instrument',     body: 'Buyer\'s bank issues Documentary LC (MT700) or SBLC (MT760) as agreed. Shipment commences upon confirmation.' },
        ]
      },
      {
        clauses: [
          { body: 'This offer is soft and non-binding. It becomes binding only upon execution of a formal Sales & Purchase Agreement signed by authorized representatives of both parties.' }
        ]
      }
    ],

    howToVerify: [
      'A legitimate SCO will always state the exact ICUMSA grade, moisture %, and purity — not just "Sugar ICUMSA 45".',
      'Check that payment terms specify "UCP 600" for the LC. Absence is suspicious.',
      'Confirm the issuing company has a verifiable trade license (DAFZA, DMCC, Dubai DED, etc.).',
      'SCO validity of 3-7 days is normal. An SCO "valid for 60 days" is unrealistic and signals a fake offer.',
    ],

    redFlags: [
      { icon: '🚩', title: 'No Specific Product Specs',       detail: 'A real SCO lists ICUMSA number, purity %, ash content. If it just says "White Sugar", it\'s a broker bluffing without a real source.' },
      { icon: '⚠️', title: 'Unusually Long Validity',        detail: 'Commodity prices fluctuate daily. An SCO valid for 30+ days is from someone with no access to real product pricing.' },
      { icon: '🛑', title: 'Payment via Western Union/Crypto', detail: 'No international commodity deal is settled via WU or crypto. Any document requesting this is fraud.' },
    ]
  },

  // ══════════════════════════════════════════════════════
  // 3. BANK COMFORT LETTER (BCL)  — Hub ID: 'BCL'
  // ══════════════════════════════════════════════════════
  {
    id: 'BCL',
    name: 'Bank Comfort Letter',
    abbr: 'BCL',
    type: 'inbound',
    bankGrade: 'High',
    description: "An official letter from the buyer's bank confirming financial capability to fund the transaction.",

    pages: [
      {
        fields: [
          { label: 'ISSUING BANK',      value: 'Emirates NBD Bank P.J.S.C.'                   },
          { label: 'BRANCH',            value: 'Main Branch, Deira, Dubai, UAE'                },
          { label: 'SWIFT CODE',        value: 'EBILAEAD'                                      },
          { label: 'BCL REFERENCE',     value: 'ENBD/BCL/2024/29810-B'                         },
          { label: 'DATE',              value: 'October 18, 2024'                              },
          { label: 'OFFICER IN CHARGE', value: 'Ms. Fatima Al Rashidi, VP Corporate Banking'   },
          { label: 'OFFICER DIRECT',    value: '+971 4 201 2600 Ext. 8872'                     },
        ]
      },
      {
        title: 'BANK COMFORT LETTER',
        fields: [
          { label: 'To',      value: 'Revoxim Global Exports Ltd., Dubai, UAE',                  full: true },
          { label: 'Subject', value: 'Financial Comfort Letter — Global Trade & Commodities LLC', full: true, bold: true },
        ],
        clauses: [
          { body: 'We, Emirates NBD Bank P.J.S.C., a fully licensed commercial bank operating under the regulatory oversight of the Central Bank of the UAE (CBUAE), hereby confirm the following in response to the request by our valued client, Global Trade & Commodities LLC (hereinafter "the Client"), Account No. AE070260001015887253802.' },
          { body: 'This letter is issued in good faith at the request of our client and is intended as a general comfort statement. It does not constitute a guarantee, endorsement, or legally binding undertaking by Emirates NBD.' }
        ]
      },
      {
        title: 'CONFIRMATION OF FINANCIAL STANDING',
        clauses: [
          { num: 'A.', heading: 'Banking Relationship', body: 'The Client has maintained an active and satisfactory banking relationship with Emirates NBD for a period exceeding seven (7) years.' },
          { num: 'B.', heading: 'Credit Facility',      body: 'The Client has an approved trade finance credit facility of USD 15,000,000 (Fifteen Million US Dollars) designated for commodity trade transactions.' },
          { num: 'C.', heading: 'Fund Availability',    body: 'The Client has sufficient funds and/or credit lines available to support the issuance of a Documentary Letter of Credit (DLC) in conformance with UCP 600 for the contracted value of the trade transaction in question.' },
          { num: 'D.', heading: 'Account Standing',     body: 'The account has no record of default, fraud, or regulatory restriction as at the date of this letter.' },
        ]
      },
      {
        clauses: [
          { body: 'This letter should NOT be construed as a guarantee, obligation to lend, or approval of any commercial transaction. It is issued for informational purposes only.' },
          { body: 'For independent verification of this letter, counterparties may contact our Corporate Banking Division directly at the officer details listed above, or submit a verification request via SWIFT to EBILAEAD.' }
        ]
      }
    ],

    howToVerify: [
      'CALL the bank directly using the phone number from their OFFICIAL WEBSITE — not the number on the letter. Confirm the officer name, reference number, and client.',
      'Send a SWIFT MT199 authentication request to the bank\'s SWIFT code (EBILAEAD in this example). Your bank can do this on your behalf.',
      'Check the bank\'s SWIFT BIC code on www.swift.com/bsl to confirm it belongs to a real institution.',
      'Verify that the credit facility amount covers the contract value. A $5M facility for a $50M deal is a red flag.',
      'Real BCLs never "guarantee" payment — they only provide "comfort". A BCL claiming to guarantee funds is itself suspicious.',
    ],

    redFlags: [
      { icon: '🛑', title: 'Issued by Unknown/Offshore Bank',          detail: 'Banks from Belize, Seychelles, or Comoros are frequently used in trade fraud. Only accept BCLs from recognized Tier 1 banks.' },
      { icon: '🛑', title: 'BCL "Guarantees" Payment',                 detail: 'A BCL is a COMFORT letter, not a guarantee. If it says "we guarantee payment", it is either forged or legally meaningless.' },
      { icon: '🚩', title: 'No Verifiable Officer Contact Info',        detail: 'Every genuine BCL provides a direct line to a named officer. "Contact info@bank.com" is not a verification channel.' },
      { icon: '⚠️', title: 'Credit Facility Doesn\'t Match Deal Value', detail: 'If buyer claims $50M annual deal but BCL shows only $500K facility, the buyer cannot fund the LC.' },
    ]
  },

  // ══════════════════════════════════════════════════════
  // 4. FULL CORPORATE OFFER (FCO)  — Hub ID: 'FCO'
  // ══════════════════════════════════════════════════════
  {
    id: 'FCO',
    name: 'Full Corporate Offer',
    abbr: 'FCO',
    type: 'outbound',
    bankGrade: 'High',
    description: 'The official, binding offer issued after BCL verification. Includes complete company and banking details.',

    pages: [
      {
        fields: [
          { label: 'ISSUING COMPANY',  value: 'Revoxim Global Exports Ltd.'                },
          { label: 'ADDRESS',          value: '15 Trade Tower, DAFZA, Dubai, UAE'        },
          { label: 'TRADE LICENSE',    value: 'DAFZA/CORP/2019/00872'                    },
          { label: 'CONTACT',          value: 'trade@revoxim-exports.com · +971 4 123 4567'},
          { label: 'FCO REFERENCE',    value: 'AGE/FCO/2024-0045/GTC'                    },
          { label: 'ISSUE DATE',       value: 'October 20, 2024'                         },
          { label: 'VALIDITY',         value: '3 (Three) Business Days from date of issue'},
        ]
      },
      {
        title: 'FULL CORPORATE OFFER (FCO)',
        fields: [
          { label: 'To',      value: 'Global Trade & Commodities LLC', full: true },
          { label: 'Attn',    value: 'Mr. Karim Singh, CEO', full: true },
          { label: 'Subject', value: 'FCO — ICUMSA 45 Refined White Sugar | 12,500 MT CIF Jebel Ali', full: true, bold: true },
        ],
        clauses: [
          { body: 'Following the receipt and satisfactory verification of your Bank Comfort Letter (BCL Ref: ENBD/BCL/2024/29810-B), we, Revoxim Global Exports Ltd., hereby issue this Full Corporate Offer (FCO) to supply Refined White Cane Sugar as specified herein. This offer is binding upon acceptance via ICPO.' }
        ]
      },
      {
        title: 'PRODUCT SPECIFICATIONS',
        fields: [
          { label: 'Commodity',      value: 'Refined White Cane Sugar (ICUMSA 45)' },
          { label: 'Grade',          value: 'ICUMSA 45 Max — Codex Alimentarius Compliant' },
          { label: 'Sucrose Purity', value: 'Min. 99.80%' },
          { label: 'ICUMSA',         value: '≤ 45 IU (45 ICUMSA Units)' },
          { label: 'Moisture',       value: 'Max. 0.04%' },
          { label: 'Ash Content',    value: 'Max. 0.04%' },
          { label: 'Reducing Sugars',value: 'Max. 0.03%' },
          { label: 'Colour',         value: 'White, Sparkling' },
          { label: 'Packing',        value: '50 Kg New Polypropylene Bags, Heat-Sealed, Palletized on Standard Pallets' },
        ]
      },
      {
        title: 'COMMERCIAL TERMS',
        fields: [
          { label: 'Quantity',       value: '12,500 Metric Tons (MT) per month — Total Annual: 150,000 MT ± 5%' },
          { label: 'Price',          value: 'USD 425.00 (Four Hundred Twenty-Five USD) per MT — CIF Jebel Ali', bold: true },
          { label: 'Origin',         value: 'Brazil (Primary) / Thailand (Alternate)' },
          { label: 'Incoterms',      value: 'CIF — Port of Jebel Ali, Dubai, UAE (Incoterms® 2020)' },
          { label: 'Loading Port',   value: 'Port of Santos, Brazil' },
          { label: 'Inspection',     value: 'SGS S.A. or Bureau Veritas at Port of Loading, Seller\'s cost. Certificate final and binding.' },
          { label: 'Shipment',       value: 'Within 21 banking days of receipt of confirmed LC (MT700)' },
        ]
      },
      {
        title: 'PAYMENT & BANKING TERMS',
        fields: [
          { label: 'Payment',        value: '100% Irrevocable, Confirmed Documentary Letter of Credit (DLC) at Sight — UCP 600 Compliant', bold: true },
          { label: 'LC Type',        value: 'MT700 via SWIFT — Irrevocable, Non-Transferable' },
          { label: 'Issuing Bank',   value: 'Top 25 internationally rated bank (HSBC, Citi, BNP, Deutsche, Standard Chartered, etc.)' },
          { label: 'SELLER\'S BANK', value: 'HSBC Bank Middle East Ltd., Dubai — SWIFT: HSBCAEASXXXX', bold: true },
          { label: 'SELLER\'S IBAN', value: 'AE120400000123456789012' },
          { label: 'Beneficiary',    value: 'Revoxim Global Exports Ltd., 15 Trade Tower, DAFZA, Dubai, UAE' },
        ]
      },
      {
        title: 'PROCEDURES',
        clauses: [
          { num: '01', heading: 'Buyer accepts FCO', body: 'Buyer countersigns FCO and issues Irrevocable Corporate Purchase Order (ICPO) on company letterhead, signed by CEO/Director, sealed, dated, and addressed to Seller.' },
          { num: '02', heading: 'Parties sign SPA', body: 'Both parties execute a bilateral Sales & Purchase Agreement (SPA). Seller issues a Proforma Invoice (PI) within 2 banking days.' },
          { num: '03', heading: 'Buyer opens LC', body: 'Buyer instructs their bank to issue the Documentary LC (MT700) to Seller\'s Advising Bank within 10 banking days of signing of SPA.' },
          { num: '04', heading: 'Seller ships', body: 'Upon SWIFT confirmation of active LC from Seller\'s bank, production and loading commences. Shipping docs submitted to bank within 21 days of B/L.' },
        ]
      },
      {
        clauses: [
          { body: 'This FCO is confidential and issued exclusively to the named recipient. It may not be transferred or disclosed to third parties without written consent from Revoxim Global Exports Ltd. Acceptance of this FCO via ICPO constitutes agreement to the terms herein.' }
        ]
      }
    ],

    howToVerify: [
      'Verify FCO issuer\'s trade license on the DAFZA or DMCC online company registry.',
      'Confirm the seller\'s SWIFT BIC code for the advising bank on www.swift.com/bsl.',
      'A genuine FCO will always name a Tier 1 bank as the Advising Bank. "Any bank in seller\'s country" is vague and suspicious.',
      'The FCO price should closely match the SCO — a sudden 20%+ price increase in the FCO is a red flag for a bait-and-switch.',
    ],

    redFlags: [
      { icon: '🛑', title: 'Upfront Money Demanded Before LC', detail: '"Agent fee", "processing fee", or "registration" before shipment is 100% advance fee fraud. A real exporter needs only the LC, not cash upfront.' },
      { icon: '🚩', title: 'Unverifiable Trade License',        detail: 'If the company registration number cannot be verified on the government portal, the FCO is issued by a ghost company.' },
      { icon: '⚠️', title: 'Price Far Above Market Rate',       detail: 'If the FCO price is significantly above current ICUMSA 45 spot price, the seller has no real product and is padding for commission.' },
    ]
  },

  // ══════════════════════════════════════════════════════
  // 5. IRREVOCABLE CORPORATE PURCHASE ORDER (ICPO)  — Hub ID: 'ICPO'
  // ══════════════════════════════════════════════════════
  {
    id: 'ICPO',
    name: 'Irrevocable Corporate Purchase Order',
    abbr: 'ICPO',
    type: 'inbound',
    bankGrade: 'Critical',
    description: "The buyer's binding, irrevocable commitment to purchase. Must be signed by the authorized company director.",

    pages: [
      {
        fields: [
          { label: 'BUYER COMPANY',  value: 'Global Trade & Commodities LLC'                },
          { label: 'ADDRESS',        value: 'P.O. Box 23812, Deira, Dubai, UAE'             },
          { label: 'TRADE LICENSE',  value: 'Commercial Reg. No: 789456-DU'                 },
          { label: 'BANK',           value: 'Emirates NBD Bank P.J.S.C., Dubai — EBILAEAD'  },
          { label: 'BANK A/C',       value: 'AE070260001015887253802'                        },
          { label: 'ICPO REF.',      value: 'GTC/ICPO/2024/0071'                             },
          { label: 'DATE',           value: 'October 22, 2024'                              },
          { label: 'FCO REF.',       value: 'AGE/FCO/2024-0045/GTC'                         },
        ]
      },
      {
        title: 'IRREVOCABLE CORPORATE PURCHASE ORDER (ICPO)',
        fields: [
          { label: 'To',      value: 'Revoxim Global Exports Ltd., DAFZA, Dubai, UAE', full: true },
          { label: 'Attn',    value: 'Managing Director', full: true },
          { label: 'Subject', value: 'ICPO — ICUMSA 45 Refined White Sugar | Reference to FCO Ref: AGE/FCO/2024-0045/GTC', full: true, bold: true },
        ],
        clauses: [
          { body: 'We, Global Trade & Commodities LLC (hereinafter "Buyer"), hereby issue this Irrevocable Corporate Purchase Order to Revoxim Global Exports Ltd. (hereinafter "Seller") for the supply of Refined White Cane Sugar as detailed below, strictly in accordance with the terms set forth in your Full Corporate Offer (FCO) Ref: AGE/FCO/2024-0045/GTC dated October 20, 2024.' },
          { body: 'This ICPO is irrevocable and legally binding upon signature and seal of the authorized signatory below. The Buyer hereby commits to open the required Documentary Letter of Credit (DLC) within Ten (10) banking days of receiving the executed Sales & Purchase Agreement (SPA).' }
        ]
      },
      {
        title: 'ORDER DETAILS',
        fields: [
          { label: 'Commodity',      value: 'Refined White Cane Sugar — ICUMSA 45'                          },
          { label: 'Quantity',       value: '12,500 Metric Tons (MT) per shipment — 12 monthly shipments'   },
          { label: 'Total Volume',   value: '150,000 MT ± 5% over 12 (twelve) months'                      },
          { label: 'Price',          value: 'USD 425.00 per MT CIF Port of Jebel Ali, Dubai (UAE)'          },
          { label: 'Total Value',    value: 'USD 63,750,000.00 (Sixty-Three Million, Seven Hundred Fifty Thousand USD)', bold: true },
          { label: 'Incoterms',      value: 'CIF — Port of Jebel Ali, Dubai, UAE — Incoterms® 2020'        },
          { label: 'Origin',         value: 'Brazil (Primary) / Thailand (Alternate)'                      },
          { label: 'Packing',        value: '50 Kg New PP Bags, Heat-Sealed, Palletized'                   },
        ]
      },
      {
        title: 'BUYER\'S BANKING DETAILS (FOR SELLER\'S REFERENCE)',
        fields: [
          { label: 'BANK NAME',      value: 'Emirates NBD Bank P.J.S.C.'                  },
          { label: 'BANK ADDRESS',   value: 'Baniyas Road, Deira, P.O. Box 777, Dubai, UAE'},
          { label: 'SWIFT CODE',     value: 'EBILAEAD'                                    },
          { label: 'ACCOUNT NO.',    value: 'AE070260001015887253802'                      },
          { label: 'ACCOUNT NAME',   value: 'Global Trade & Commodities LLC'              },
          { label: 'ACCOUNT TYPE',   value: 'Corporate Current Account — USD'             },
        ]
      },
      {
        title: 'BUYER UNDERTAKINGS',
        clauses: [
          { num: '1.', body: 'The Buyer undertakes to execute the Sales & Purchase Agreement (SPA) with the Seller within Three (3) banking days of receipt of this ICPO.' },
          { num: '2.', body: 'The Buyer undertakes to instruct Emirates NBD Bank to issue an Irrevocable, Confirmed Documentary Letter of Credit (MT700) via SWIFT, UCP 600 compliant, to HSBCAEASXXXX within ten (10) banking days of signing the SPA.' },
          { num: '3.', body: 'The Buyer undertakes that the LC will cover 100% of the invoice value of each monthly shipment at sight presentation of compliant documents.' },
          { num: '4.', body: 'The Buyer confirms that all information provided in this ICPO is accurate and that they hold the authority to issue this Irrevocable Purchase Order on behalf of Global Trade & Commodities LLC.' },
        ]
      },
      {
        clauses: [
          { body: 'This document is issued under full corporate responsibility and any breach of its terms shall be subject to international commercial arbitration in accordance with the ICC Rules of Arbitration, with the seat of arbitration in London, United Kingdom.' }
        ]
      }
    ],

    howToVerify: [
      'The ICPO MUST be on official company letterhead with physical address, not a generic template.',
      'Verify the signatory is a Director or CEO — check their name against the company\'s public commercial registration.',
      'Confirm the bank SWIFT code (EBILAEAD) at www.swift.com/bsl. The bank named must exist and be active.',
      'Call the company using a number found on their official website (not the number on the ICPO) and confirm they issued this document.',
      'The ICPO reference number should match the FCO reference it responds to — mismatched references indicate a copied template.',
    ],

    redFlags: [
      { icon: '🛑', title: 'Signed by "Manager" or "Agent"',  detail: 'A $60M purchase commitment signed only by a manager (not CEO/Director) is legally invalid in most jurisdictions.' },
      { icon: '🚩', title: 'No Company Seal',                  detail: 'In UAE, GCC, and most commodity trading jurisdictions, a corporate document without an official company seal is not legally binding.' },
      { icon: '🚩', title: 'ICPO Before BCL Verification',    detail: 'A buyer who wants to skip BCL and go straight to ICPO is a broker with no funds. Demand BCL first, always.' },
      { icon: '⚠️', title: 'Vague Banking Details',           detail: 'An ICPO that says "bank details to follow" or gives no SWIFT code is from a buyer who has no bank facility.' },
    ]
  },

  // ══════════════════════════════════════════════════════
  // 6. SALES & PURCHASE AGREEMENT (SPA)  — Hub ID: 'SPA'
  // ══════════════════════════════════════════════════════
  {
    id: 'SPA',
    name: 'Sales & Purchase Agreement',
    abbr: 'SPA',
    type: 'outbound',
    bankGrade: 'Standard',
    description: 'The binding bilateral contract governing all commercial, logistical, and legal terms of the trade.',

    pages: [
      {
        title: 'SALES & PURCHASE AGREEMENT',
        fields: [
          { label: 'CONTRACT NO.', value: 'AGE/GTC/SPA/2024/001'                         },
          { label: 'DATE',         value: 'October 25, 2024'                              },
          { label: 'SELLER',       value: 'Revoxim Global Exports Ltd., DAFZA, Dubai, UAE' },
          { label: 'BUYER',        value: 'Global Trade & Commodities LLC, Dubai, UAE'   },
        ]
      },
      {
        clauses: [
          { num: 'ARTICLE 1', heading: 'COMMODITY', body: 'Seller agrees to sell and Buyer agrees to purchase: Refined White Cane Sugar conforming to ICUMSA 45 maximum color units, minimum 99.8% sucrose purity, maximum 0.04% moisture, maximum 0.04% ash content.' },
          { num: 'ARTICLE 2', heading: 'QUANTITY & DELIVERY', body: 'Total Contract Quantity: 150,000 Metric Tons (MT) ± 5% at Seller\'s option. Monthly delivery: 12,500 MT. Delivery schedule subject to mutual agreement no less than 30 days before each shipment month.' },
          { num: 'ARTICLE 3', heading: 'PRICE', body: 'Contract Price: USD 420.00 (Four Hundred and Twenty United States Dollars) per Metric Ton, CIF Port of Jebel Ali, Dubai, UAE, Incoterms 2020. Total contract value: USD 63,000,000.00.' },
          { num: 'ARTICLE 4', heading: 'PAYMENT TERMS', body: 'Payment shall be made by 100% Irrevocable Documentary Letter of Credit (DLC) at Sight, issued by a Top 25 internationally rated bank, transmitted via SWIFT MT700, compliant with UCP 600 (ICC Publication No. 600, 2007 Revision) and ISBP 821.' },
          { num: 'ARTICLE 5', heading: 'QUALITY & INSPECTION', body: 'Commodity shall be inspected at port of loading by SGS S.A. or Bureau Veritas. The inspection certificate shall be final and binding on both parties regarding quality and quantity at the loading port.' },
        ]
      },
      {
        clauses: [
          { num: 'ARTICLE 6', heading: 'SHIPPING & INSURANCE', body: 'Seller shall arrange freight and marine insurance (Institute Cargo Clauses A, 2009 revision) from port of loading to port of discharge. Insurance value shall be 110% of the CIF invoice value. Insurance certificate shall be issued in transferable/endorsable form.' },
          { num: 'ARTICLE 7', heading: 'FORCE MAJEURE', body: 'Neither party shall be liable for failure to perform if such failure is caused by circumstances beyond its reasonable control including, but not limited to, acts of God, war, international sanctions, port closures, government restrictions, or pandemic declarations under WHO protocols.' },
          { num: 'ARTICLE 8', heading: 'DISPUTE RESOLUTION — ARBITRATION', body: 'Any disputes arising out of or in connection with this agreement shall be submitted to arbitration in accordance with the Rules of Arbitration of the International Chamber of Commerce (ICC), with the seat of arbitration in London, United Kingdom. The arbitral proceedings shall be conducted in the English language and the resulting award shall be final and binding upon both parties.' },
          { num: 'ARTICLE 9', heading: 'GOVERNING LAW', body: 'This Agreement shall be governed by and construed in accordance with the Laws of England and Wales, without prejudice to any mandatory provisions of the law of the country of shipment.' },
          { num: 'ARTICLE 10', heading: 'ENTIRE AGREEMENT', body: 'This SPA constitutes the entire agreement between the parties with respect to its subject matter and supersedes all prior negotiations, representations, warranties, and agreements relating thereto, whether written or oral.' },
        ]
      }
    ],

    howToVerify: [
      'Article 4 MUST reference "UCP 600" for the LC. An SPA that specifies "telegraphic transfer" as only payment is extremely risky for the seller.',
      'Article 8 (Arbitration) should specify ICC London or DIAC Dubai. Vague clauses like "disputes settled amicably" provide no legal protection.',
      'Check cross-border law: if Seller is UAE and Buyer is India, the contract must specify which country\'s law governs.',
      'Both signatories must have verifiable corporate authority (Director/CEO). A manager\'s signature on a $63M deal is insufficient.',
    ],

    redFlags: [
      { icon: '🚩', title: 'No Arbitration Clause',         detail: 'An SPA without ICC/DIAC arbitration means the buyer can contest in their home courts, making enforcement nearly impossible for you.' },
      { icon: '🚩', title: 'Payment "By Agreement" (Vague)', detail: 'Payment terms must be exact. "Payment will be discussed" or "telegraphic transfer" without specifying MT100/MT103 SWIFT code is a major red flag.' },
      { icon: '⚠️', title: 'Unusual Penalty Clauses',        detail: 'Some fraudulent contracts include clauses requiring seller to pay large penalties for minor non-compliance, aiming to extract money.' },
    ]
  },

  // ══════════════════════════════════════════════════════
  // 7. PROFORMA INVOICE (PI)  — Hub ID: 'PI'
  // ══════════════════════════════════════════════════════
  {
    id: 'PI',
    name: 'Proforma Invoice',
    abbr: 'PI',
    type: 'outbound',
    bankGrade: 'Standard',
    layoutType: 'invoice',
    description: 'The pre-shipment invoice submitted by the seller. Required by the buyer\'s bank to issue the Letter of Credit.',

    pages: [
      {
        fields: [
          { label: 'SELLER (EXPORTER)', value: 'Revoxim Global Exports Ltd.'                },
          { label: 'ADDRESS',           value: '15 Trade Tower, DAFZA, Dubai, UAE'        },
          { label: 'TRADE LICENSE',     value: 'DAFZA/CORP/2019/00872'                    },
          { label: 'VAT REG.',          value: '100234567900003'                           },
          { label: 'BANK',              value: 'HSBC Bank Middle East Ltd. (HSBCAEASXXXX)' },
          { label: 'ACCOUNT NO.',       value: 'AE120400000123456789012'                  },
        ]
      },
      {
        fields: [
          { label: 'BUYER (IMPORTER)', value: 'Global Trade & Commodities LLC'           },
          { label: 'ADDRESS',          value: 'P.O. Box 23812, Deira, Dubai, UAE'        },
          { label: 'PI NUMBER',        value: 'AGE/PI/2024/001', bold: true              },
          { label: 'DATE',             value: 'October 26, 2024'                         },
          { label: 'REF SPA',          value: 'AGE/GTC/SPA/2024/001'                     },
          { label: 'VALIDITY',         value: '10 Banking Days (for LC opening)'         },
          { label: 'PAYMENT TERMS',    value: '100% Irrevocable L/C at Sight — UCP 600', bold: true },
        ]
      },
      {
        title: 'PROFORMA INVOICE',
        table: [
          { description: 'ITEM DESCRIPTION', qty: 'QUANTITY', unit: 'UNIT', unitPrice: 'UNIT PRICE', amount: 'TOTAL AMOUNT' },
          { description: 'Refined White Cane Sugar\nICUMSA 45 Max · Min. 99.8% Sucrose · Max. 0.04% Moisture\n50 Kg New PP Bags, Heat-Sealed, Palletized\nOrigin: Brazil (Port of Santos)', qty: '12,500', unit: 'MT', unitPrice: 'USD 420.00', amount: 'USD 5,250,000.00' },
          { description: 'Freight (Port Santos → Jebel Ali)', qty: 'Lump Sum', unit: '', unitPrice: '', amount: 'INCLUDED (CIF)' },
          { description: 'Marine Insurance (110% CIF Value — ICC Clause A)', qty: 'Lump Sum', unit: '', unitPrice: '', amount: 'INCLUDED (CIF)' },
          { description: 'SGS Inspection at Port of Loading', qty: 'Lump Sum', unit: '', unitPrice: '', amount: 'SELLER\'S ACCOUNT' },
          { description: 'TOTAL CIF VALUE — PORT OF JEBEL ALI', qty: '', unit: '', unitPrice: '', amount: 'USD 5,250,000.00', bold: true, borderTop: true },
        ]
      },
      {
        title: 'SHIPPING DETAILS',
        fields: [
          { label: 'Country of Origin',  value: 'Brazil'                          },
          { label: 'Port of Loading',    value: 'Port of Santos, Brazil'          },
          { label: 'Port of Discharge',  value: 'Port of Jebel Ali, Dubai, UAE'   },
          { label: 'Incoterms',          value: 'CIF Jebel Ali (Incoterms® 2020)' },
          { label: 'Shipment',           value: 'Within 21 banking days of LC confirmation' },
          { label: 'HS Code',            value: '1701.99 (Refined Cane Sugar)'    },
          { label: 'Vessel',             value: 'To be nominated by Seller'       },
        ]
      },
      {
        title: 'REQUIRED DOCUMENTS FOR LC PRESENTATION',
        clauses: [
          { num: '1.', body: 'Commercial Invoice (signed) — 3 originals' },
          { num: '2.', body: 'Full set (3/3) original Clean-On-Board Ocean Bills of Lading — to order of issuing bank' },
          { num: '3.', body: 'Packing List — 3 originals' },
          { num: '4.', body: 'SGS or Bureau Veritas Quality & Weight Certificate (original)' },
          { num: '5.', body: 'Certificate of Origin — issued by Chamber of Commerce of Brazil (original)' },
          { num: '6.', body: 'Phytosanitary Certificate (original)' },
          { num: '7.', body: 'Marine Insurance Certificate (transferable, covering 110% CIF value)' },
          { num: '8.', body: 'Beneficiary Certificate confirming non-negotiable copies sent to applicant within 5 days of B/L date' },
        ]
      },
      {
        clauses: [
          { body: 'This Proforma Invoice is issued for the purpose of enabling the Buyer to instruct their bankers to establish an Irrevocable Documentary Letter of Credit in favour of Revoxim Global Exports Ltd. It is not a final commercial invoice. Final invoice will be issued upon shipment.' }
        ]
      }
    ],

    howToVerify: [
      'Compare every line item in the Proforma Invoice against the signed SPA — price, quantity, packing, incoterms must match exactly.',
      'The PI must reference the SPA contract number — if there is no cross-reference, it may be a standalone scam document.',
      'Verify the Seller\'s IBAN and SWIFT code with your correspondent bank before instructing your bank to open the LC.',
      'The document list in the PI should only include documents the seller can actually produce. Impossible document requirements are designed to block payment.',
    ],

    redFlags: [
      { icon: '🛑', title: 'Asks for Wire Transfer (Not LC)', detail: '"Please send 30% down payment T/T" on a Proforma Invoice is advance fee fraud. Legitimate bulk commodity exports use LC, never T/T advance.' },
      { icon: '🚩', title: 'PI Price Higher Than SPA Price',   detail: 'If the PI is priced above the agreed SPA rate, the seller is attempting to extract excess funds from the bank against the inflated PI.' },
      { icon: '⚠️', title: 'No SPA Reference Number',          detail: 'A PI not linked to an SPA is a standalone document with no underlying contract — a common ghost-seller tactic.' },
    ]
  },

  // ══════════════════════════════════════════════════════
  // 8. LETTER OF CREDIT — UCP 600  — Hub ID: 'LC'
  // ══════════════════════════════════════════════════════
  {
    id: 'LC',
    name: 'Letter of Credit (MT700)',
    abbr: 'LC',
    type: 'inbound',
    bankGrade: 'Critical',
    ucpRef: 'Governed by UCP 600 — ICC Publication No. 600 (2007 Revision)',
    description: "An irrevocable bank undertaking to pay the seller upon presentation of compliant documents. Governed by UCP 600.",

    pages: [
      {
        rawLines: [
          '{1: F01EBILAEAD0000000001}',
          '{2: I700HSBCAEASXXXXN}',
          '{3: {108: MT700}}',
          '{4:',
          ':27:  1/1',
          ':40A: IRREVOCABLE',
          ':20:  LC2024-ENBD-98201',
          ':31C: 241101',
          ':40E: UCP LATEST VERSION',
          ':31D: 251201 DUBAI, UAE',
          ':50:  GLOBAL TRADE & COMMODITIES LLC',
          '      P.O. BOX 23812, DUBAI, UAE',
          ':51A: EBILAEAD',
          ':59:  /AE120400000123456789012',
          '      REVOXIM GLOBAL EXPORTS LTD.',
          '      15 TRADE TOWER, DAFZA, DUBAI, UAE',
          ':32B: USD5,250,000.00',
          ':39A: 10/10',
          ':41A: HSBCAEASXXXX BY NEGOTIATION',
          ':42C: SIGHT',
          ':43P: ALLOWED',
          ':43T: ALLOWED',
          ':44A: PORT OF SANTOS, BRAZIL',
          ':44B: PORT OF JEBEL ALI, DUBAI, UAE',
          ':44C: 241215',
          ':45A: +REFINED WHITE CANE SUGAR ICUMSA 45',
          '      50 KG PP BAGS, HEAT-SEALED, PALLETIZED',
          '      12,500 MT AT USD 420.00 PER MT CIF JEBEL ALI',
          ':46A: +DOCUMENTS REQUIRED',
          '      1) FULL SET (3/3) ORIGINAL CLEAN ON BOARD OCEAN',
          '         BILLS OF LADING MADE OUT TO ORDER OF',
          '         ISSUING BANK, MARKED FREIGHT PREPAID,',
          '         NOTIFY APPLICANT.',
          '      2) SIGNED COMMERCIAL INVOICE IN TRIPLICATE',
          '         SHOWING LC NUMBER AND GOODS DESCRIPTION.',
          '      3) PACKING LIST IN TRIPLICATE.',
          '      4) SGS INSPECTION CERTIFICATE AT LOADING PORT,',
          '         CERTIFYING ICUMSA 45, MOISTURE MAX 0.04%.',
          '      5) CERTIFICATE OF ORIGIN ISSUED BY CHAMBER OF',
          '         COMMERCE OF EXPORTING COUNTRY.',
          '      6) PHYTOSANITARY CERTIFICATE.',
          '      7) BENEFICIARY CERTIFICATE CONFIRMING COPIES OF',
          '         ALL DOCS SENT TO APPLICANT WITHIN 5 DAYS.',
          ':47A: +ADDITIONAL CONDITIONS',
          '      - DOCUMENTS MUST BE PRESENTED WITHIN 21 DAYS',
          '        OF B/L DATE BUT WITHIN LC VALIDITY.',
          '      - THIRD PARTY DOCS ACCEPTABLE EXCEPT INVOICE.',
          '      - ALL BANK CHARGES OUTSIDE UAE FOR ACCOUNT',
          '        OF BENEFICIARY.',
          '      - THIS CREDIT IS SUBJECT TO UCP 600,',
          '        ICC PUBLICATION NO. 600 (2007 REVISION).',
          ':71B: ALL CHARGES OUTSIDE UAE FOR BENEFICIARY',
          ':78:  UPON RECEIPT OF COMPLYING DOCUMENTS WE SHALL',
          '      REMIT PROCEEDS AS INSTRUCTED. ISSUING BANK',
          '      UNDERTAKES TO HONOUR PER UCP 600 ART 15(a).',
          '-}',
        ]
      },
      {
        title: 'REQUIRED DOCUMENTS (FIELD 46A)',
        clauses: [
          { num: '1.', body: 'Full set of original clean-on-board ocean/combined transport Bills of Lading (3/3) issued to the order of Issuing Bank (EBILAEAD), marked "Freight Prepaid". Notify applicant.' },
          { num: '2.', body: 'Signed commercial invoice in triplicate, quoting LC number, showing goods description, net/gross weight, and CIF value as per contract.' },
          { num: '3.', body: 'Full set packing list showing number of bags, bag weight, total net/gross weight per container.' },
          { num: '4.', body: 'SGS or Bureau Veritas original inspection certificate confirming commodity is ICUMSA 45, moisture max 0.04%, issued at port of loading.' },
          { num: '5.', body: 'Certificate of Origin (COO) issued by the Chamber of Commerce of the exporting country.' },
          { num: '6.', body: 'Phytosanitary Certificate issued by the relevant authority of the producing country.' },
          { num: '7.', body: 'Beneficiary\'s certificate confirming that one non-negotiable copy of all documents has been sent to the applicant within 5 days of shipment.' },
        ]
      },
      {
        title: 'ADDITIONAL CONDITIONS (FIELD 47A)',
        clauses: [
          { body: 'Documents must be presented within 21 days of the Bill of Lading date but within LC expiry.' },
          { body: 'Third-party documents acceptable except Commercial Invoice.' },
          { body: 'Partial shipments are allowed. Transhipment is allowed.' },
          { body: 'All bank charges outside UAE are for account of beneficiary.' },
          { body: 'This LC is subject to UCP 600 (Uniform Customs and Practice for Documentary Credits), ICC Publication No. 600, 2007 Revision.' },
        ]
      },
      {
        title: 'BANK CERTIFICATION (FIELD 78)',
        clauses: [
          { body: 'Upon receipt of complying documents, the Advising/Nominated Bank (HSBC Bank ME, HSBCAEASXXXX) is authorized to negotiate and remit proceeds to the Beneficiary. The Issuing Bank (Emirates NBD, EBILAEAD) irrevocably undertakes to honour the presentation to the Advising Bank on condition documents comply with the terms of this credit per UCP 600 Article 15(a).' }
        ]
      }
    ],

    howToVerify: [
      'Have YOUR BANK send a SWIFT MT999 or MT199 free message to the Issuing Bank\'s SWIFT code to confirm the LC is live and authentic before shipping anything.',
      'Check Field 40A must read "IRREVOCABLE" — not Revocable. A revocable LC (prohibited under UCP 600 Art. 3) offers no protection.',
      'Verify the LC value (Field 32B) exactly covers your contract amount including freight and insurance under CIF.',
      'Confirm Field 31D (expiry date) gives you at least 45 days from shipment to present documents. Banks reject late presentations per UCP 600 Art. 14(c).',
      'Do NOT start production until your Advising Bank (not just you) has authenticated the LC via SWIFT.',
      'Ensure the required documents list (Field 46A) only requires documents YOU can actually produce.',
    ],

    redFlags: [
      { icon: '🛑', title: 'SWIFT Code Is Invalid/Unverifiable', detail: 'Go to swift.com/bsl and type the SWIFT BIC code. If it doesn\'t resolve to a real, active bank, the LC is forged.' },
      { icon: '🛑', title: 'LC Sent via Email PDF Only',          detail: 'A real LC is transmitted via SWIFT MT700. If a buyer sends only a PDF and claims "SWIFT is coming," do not ship. Demand SWIFT confirmation from your Advising Bank first.' },
      { icon: '🚩', title: 'Impossible Document Requirements',    detail: 'Some fraudulent LCs require contradictory conditions or documents to make compliance impossible, ensuring the seller can never get paid.' },
      { icon: '⚠️', title: 'Very Short Presentation Period',      detail: 'A 5-day document presentation window after B/L is extremely tight. UCP 600 Art. 14(c) provides 21 days as standard.' },
    ]
  },

  // ══════════════════════════════════════════════════════
  // 9. BILL OF LADING (B/L)  — Hub ID: 'BL'
  // ══════════════════════════════════════════════════════
  {
    id: 'BL',
    name: 'Bill of Lading',
    abbr: 'BL',
    type: 'outbound',
    bankGrade: 'Critical',
    description: "The carrier's receipt of cargo and document of title. Whoever holds the original B/L controls the goods.",

    pages: [
      {
        title: 'COMBINED TRANSPORT BILL OF LADING',
        fields: [
          { label: 'CARRIER',      value: 'CMA CGM S.A. (MARSEILLE, FRANCE)' },
          { label: 'B/L NO.',      value: 'CMAU-7730291-SEA', bold: true      },
          { label: 'BOOKING REF.', value: 'BKG-2024-CMA-99012'                },
        ]
      },
      {
        fields: [
          { label: 'SHIPPER',           value: 'Revoxim Global Exports Ltd., DAFZA, Dubai, UAE'                 },
          { label: 'CONSIGNEE',         value: 'TO THE ORDER OF EMIRATES NBD BANK P.J.S.C., EBILAEAD'        },
          { label: 'NOTIFY PARTY',      value: 'Global Trade & Commodities LLC, P.O. Box 23812, Dubai, UAE'  },
          { label: 'VESSEL / VOYAGE',   value: 'CMA CGM LIBRA / VOY 112E'                                    },
          { label: 'PORT OF LOADING',   value: 'Port of Santos, Brazil'                                      },
          { label: 'PORT OF DISCHARGE', value: 'Port of Jebel Ali, Dubai, UAE'                              },
          { label: 'PLACE OF DELIVERY', value: 'Jebel Ali Free Zone, Dubai, UAE'                            },
          { label: 'DATE OF LOADING',   value: 'November 14, 2024'                                           },
          { label: 'B/L DATE',          value: 'November 15, 2024'                                           },
        ]
      },
      {
        title: 'DESCRIPTION OF GOODS',
        table: [
          { description: 'CONTAINER NO.',       qty: 'SEAL NO.',         unit: 'PKG TYPE', unitPrice: 'WEIGHT (KG)', amount: 'MEASUREMENT' },
          { description: 'CMAU7122981-0',       qty: 'SG992812',         unit: '500 BAGS', unitPrice: '25,000.00',  amount: '18.00 CBM'   },
          { description: 'CMAU7122982-1',       qty: 'SG992813',         unit: '500 BAGS', unitPrice: '25,000.00',  amount: '18.00 CBM'   },
          { description: 'CMAU7122983-2',       qty: 'SG992814',         unit: '500 BAGS', unitPrice: '25,000.00',  amount: '18.00 CBM'   },
          { description: '...AND 22 MORE CTRS', qty: '',                  unit: '',          unitPrice: '',           amount: ''            },
          { description: 'COMMODITY: REFINED WHITE SUGAR ICUMSA 45 — 50KG PP BAGS', qty: '', unit: '', unitPrice:'', amount: '', full: true } as any,
          { description: 'TOTAL GROSS WEIGHT', qty: '', unit: '12,500 MT', unitPrice: '12,500,000 KG', amount: '900.00 CBM', bold: true, borderTop: true },
        ]
      },
      {
        fields: [
          { label: 'FREIGHT',        value: 'PREPAID'                                                                                    },
          { label: 'SHIPPED STATUS', value: 'CLEAN ON BOARD'                                                                             },
          { label: 'ORIGINALS',      value: '3 (THREE) — ONE OF WHICH BEING ACCOMPLISHED, THE OTHERS TO STAND VOID', bold: true          },
          { label: 'PLACE OF ISSUE', value: 'Santos, Brazil'                                                                             },
        ],
        clauses: [
          { body: 'IN WITNESS WHEREOF the Carrier, Master or their Agent has signed THREE (3) ORIGINAL BILLS OF LADING, all of the same tenor and date, one of which being accomplished the others to stand void.' }
        ]
      }
    ],

    howToVerify: [
      'Verify the container numbers exist using CMA CGM\'s official tracking at www.cma-cgm.com — a real loaded container is trackable.',
      'The B/L must be "Clean on Board" — any notation like "damaged bags" or "short-loaded" creates a Foul B/L that banks will reject under UCP 600 Art. 27.',
      'Confirm the B/L is made out to "Order of Issuing Bank" (not to buyer directly) — this is what gives the LC its security.',
      'A full set of 3 originals must be presented to the bank. Presenting only 2/3 can cause payment delays under UCP 600 if the LC specifies 3/3.',
      'Check the B/L date is BEFORE the LC expiry date and within the latest shipment date in Field 44C of the LC.',
    ],

    redFlags: [
      { icon: '🛑', title: 'Unclean / Claused B/L',          detail: 'Any notations added by the carrier ("cargo received in apparent poor condition", "bags torn") creates a "Foul Bill of Lading" that banks will reject under UCP 600 Art. 27.' },
      { icon: '🛑', title: 'Buyer-Controlled Freight',        detail: 'If the buyer insists on booking their own vessel, there is a risk of them directing the carrier to reroute the cargo. Under CIF/CFR, the seller controls freight.' },
      { icon: '🚩', title: 'Container Numbers Not Trackable', detail: 'If the container numbers don\'t appear in the carrier\'s system, the shipment may be fictitious. This is used to get payment before actual loading.' },
    ]
  },

  // ══════════════════════════════════════════════════════
  // 10. SWIFT MT103 — PAYMENT ADVICE  — Hub ID: 'MT103'
  // ══════════════════════════════════════════════════════
  {
    id: 'MT103',
    name: 'SWIFT MT103 — Payment Advice',
    abbr: 'MT103',
    type: 'inbound',
    bankGrade: 'Standard',
    description: 'The international standard SWIFT message used to instruct a bank to transfer funds. It is the final proof of payment.',

    pages: [
      {
        title: 'SWIFT MT103 — SINGLE CUSTOMER CREDIT TRANSFER',
        rawLines: [
          '{1: F01HSBCAEASXXXX0000000002}',
          '{2: O103241120EBILAEAD0001000001241120N}',
          '{3: {108: MT103-SETTLEMENT}}',
          '{4:',
          ':20:  GTC/PAY/2024/INV001',
          ':23B: CRED',
          ':32A: 241120USD5,250,000.00',
          ':33B: USD5,250,000.00',
          ':50K: /AE070260001015887253802',
          '      GLOBAL TRADE & COMMODITIES LLC',
          '      P.O. BOX 23812, DUBAI, UAE',
          ':52A: EBILAEAD',
          '      EMIRATES NBD BANK P.J.S.C.',
          '      MAIN BRANCH, DEIRA, DUBAI, UAE',
          ':53B: /AE001122334455667788',
          ':56A: DEUTDEDBFRA',
          '      DEUTSCHE BANK AG, FRANKFURT',
          '      (CORRESPONDENT BANK)',
          ':57A: HSBCAEASXXXX',
          '      HSBC BANK MIDDLE EAST LTD.',
          '      DUBAI, UAE',
          ':59:  /AE120400000123456789012',
          '      REVOXIM GLOBAL EXPORTS LTD.',
          '      15 TRADE TOWER, DAFZA, DUBAI, UAE',
          ':70:  /INV/PI-GLP-2024-001',
          '      /SPA/AGE-GTC-2024-001',
          '      PAYMENT FOR SUGAR ICUMSA 45',
          '      12,500 MT — LC REF: LC2024-ENBD-98201',
          ':71A: OUR',
          ':71F: USD125.00',
          ':72:  /BNF/ PAYMENT AGAINST LC DOCUMENTS',
          '      /ACC/ COMPLIANT DOCUMENTS RECEIVED 241119',
          '-}',
        ]
      },
      {
        title: 'SWIFT FIELD REFERENCE GUIDE',
        fields: [
          { label: 'FIELD :20',  value: 'Transaction Reference: GTC/PAY/2024/INV001' },
          { label: 'FIELD :32A', value: 'Value Date: 20 Nov 2024 | Currency: USD | Amount: 5,250,000.00', bold: true },
          { label: 'FIELD :50K', value: 'Ordering Customer (BUYER): Global Trade & Commodities LLC'       },
          { label: 'FIELD :52A', value: 'Ordering Institution (BUYER\'S BANK): Emirates NBD, EBILAEAD'    },
          { label: 'FIELD :57A', value: 'Account With Institution (SELLER\'S BANK): HSBC ME, HSBCAEASXXXX'},
          { label: 'FIELD :59',  value: 'Beneficiary (SELLER): Revoxim Global Exports Ltd.'                },
          { label: 'FIELD :70',  value: 'Remittance Info: Payment per PI-GLP-2024-001 & SPA'             },
          { label: 'FIELD :71A', value: 'Details of Charges: OUR (All charges paid by sender)'           },
        ]
      }
    ],

    howToVerify: [
      'NEVER trust an MT103 screenshot or PDF emailed to you. The only valid verification is your bank\'s inbound SWIFT ledger confirmation.',
      'Call YOUR BANK treasury desk and ask if an MT103 with reference [Field :20 value] has been received and credited. Get the confirmation in writing.',
      'Field :32A is the single most important field — verify the value date is past or today, and amount matches your invoice exactly.',
      'Ensure Field :50K (Ordering Customer) matches the buyer name on your SPA. A third-party sender is suspicious.',
      'A cleared MT103 should show in your SWIFT UETR tracker. Ask your bank for the UETR (Unique End-to-End Transaction Reference).',
    ],

    redFlags: [
      { icon: '🛑', title: '"Blocked Funds" MT103 Scam',       detail: 'The most common fraud: scammer claims they sent USD 50M via MT103 but funds are "blocked" by the bank pending your "release fee" of $5,000. This is 100% fraud. Real MT103 funds are never blocked.' },
      { icon: '🛑', title: 'MT103 Screenshot via WhatsApp',    detail: 'A screenshot of any document is not proof of payment. SWIFT messages are only verifiable via your bank\'s authenticated SWIFT terminal.' },
      { icon: '🚩', title: 'Beneficiary Name Doesn\'t Match',  detail: 'If Field :59 shows a name different from your company, the funds are NOT going to your account. This can be a misdirection fraud.' },
      { icon: '⚠️', title: '"Conditional" MT103',              detail: 'A real MT103 is unconditional. If the document says "funds conditionally transferred pending X", it is fabricated. SWIFT does not support conditional credits in MT103.' },
    ]
  },

];
