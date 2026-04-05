export interface PipelineStage {
  id: number;
  label: string;
  icon: string;
  sub: string;
  description: string;
  tip: string;
  crucial?: boolean;
}

export const PIPELINE_STAGES: PipelineStage[] = [
  { 
    id: 1, label: 'RFQ', icon: '📩', sub: 'Inquiry',
    description: 'The buyer sends an **RFQ (Request for Quotation)**. You reply with a **Soft Corporate Offer (SCO)**. This document contains your rough price, quantity, and payment terms.',
    tip: 'An SCO is a preliminary offer. It helps you see if the buyer is serious before you reveal your production secrets.'
  },
  { 
    id: 2, label: 'LOI & BCL', icon: '📜', sub: 'Funds', crucial: true,
    description: 'The buyer sends a **Letter of Intent (LOI)**. You MUST demand a **Bank Comfort Letter (BCL)** from their bank. This proves they actually have the money to pay for your goods.',
    tip: 'CRITICAL: Never skip the BCL. Many fake buyers waste time without funds. The BCL is your first line of defense.'
  },
  { 
    id: 3, label: 'ICPO', icon: '📝', sub: 'Order',
    description: 'Once funds are verified, you send a **Full Corporate Offer (FCO)**. The buyer accepts by sending an **Irrevocable Corporate Purchase Order (ICPO)**—the official order.',
    tip: 'The ICPO is a binding commitment. Make sure the unit prices and total values are exactly as agreed.'
  },
  { 
    id: 4, label: 'Signed SPA', icon: '🤝', sub: 'Contract',
    description: 'Both parties sign the **Sales & Purchase Agreement (SPA)**—the main contract. You then issue a **Proforma Invoice (PI)** so the buyer can apply for their Letter of Credit.',
    tip: 'Review every clause in the SPA carefully. It is your main legal safety net if something goes wrong.'
  },
  { 
    id: 5, label: 'Active L/C', icon: '🔒', sub: 'Payment Locked', crucial: true,
    description: 'The buyer’s bank opens a **Letter of Credit (L/C)**. Once your bank confirms the **Instrument (SBLC or DLC)** is active, the money is LOCKED and waiting for you.',
    tip: 'STOP! Do not manufacturer or load anything until your bank says the L/C is 100% active and verifiable.'
  },
  { 
    id: 6, label: 'SGS REPORT', icon: '🏗️', sub: 'Inspection',
    description: 'An SGS inspection is an independent inspection service that can be initiated by either the buyer or the seller, depending on the contract terms. However, in most international trade, the buyer requests it to ensure quality, and the seller arranges for the inspector to visit their facility.',
    tip: 'An SGS report prevents the buyer from claiming the goods were bad later on. It is mandatory for safe export.'
  },
  { 
    id: 7, label: 'Bill of Lading', icon: '🚢', sub: 'Proof',
    description: 'Load the goods. The ship captain gives you the **Bill of Lading (B/L)**. You also prepare the **Commercial Invoice**, **Packing List**, and **Certificate of Origin**.',
    tip: 'The B/L is your proof of title. Whoever holds the original B/L owns the cargo. Only release it when the terms are met.'
  },
  { 
    id: 8, label: 'PAID', icon: '💰', sub: 'Settled',
    description: 'You submit all documents to the bank. They release the funds via **Swift MT103**. Payment is settled and you receive the **Payment Advice** from your bank.',
    tip: 'Congratulations! You have successfully completed a secure export deal using international bank standards.'
  }
];
