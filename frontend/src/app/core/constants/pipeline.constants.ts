export interface PipelineStage {
  id: number;
  label: string;
  icon: string;
  sub: string;
  description: string;
  tip: string;
  advanceLabel: string;
  crucial?: boolean;
}

export const PIPELINE_STAGES: PipelineStage[] = [
  {
    id: 1,
    label: 'Buyer Qualification',
    icon: '🤝',
    sub: 'Quotation & Proforma',
    advanceLabel: 'Quotation sent, PI issued',
    description: 'You have received an enquiry from a buyer. Send a formal quotation with your price, terms, and product specifications. If the buyer agrees, issue a Proforma Invoice.',
    tip: 'A Proforma Invoice locks in the price and payment terms. The buyer uses it to apply for a Letter of Credit or arrange wire transfer.'
  },
  {
    id: 2,
    label: 'Payment Arrangement',
    icon: '🏛️',
    sub: 'Payment & Contract Terms',
    advanceLabel: 'Payment terms confirmed',
    crucial: true,
    description: 'Payment terms are established. For Letter of Credit (UCP 600) or TT Advance, verify bank instrument or wire receipt before production. For DP and DA collections (URC 522), confirm the signed contract and buyer\'s destination collecting bank.',
    tip: 'CRITICAL: For LC and TT Advance, do not produce or ship goods until payment instrument/wire is verified. For DP/DA, confirm the buyer\'s nominated collecting bank before commencing production.'
  },
  {
    id: 3,
    label: 'Pre-Shipment Preparation',
    icon: '📦',
    sub: 'Production & Packing',
    advanceLabel: 'Goods packed and ready',
    description: 'Goods are being produced, sourced, or prepared. Arrange quality inspection if required. Pack goods into containers or cartons. Prepare packing list and shipping instructions for your freight forwarder.',
    tip: 'Verify every carton count and gross weight matches your packing list exactly. Any mismatch will cause document discrepancy rejection at the bank.'
  },
  {
    id: 4,
    label: 'Export Clearance',
    icon: '🛃',
    sub: 'Customs Declaration',
    advanceLabel: 'Customs clearance approved',
    description: 'Your freight forwarder or customs agent is filing the export declaration with your country\'s customs authority. The shipping bill or export declaration must be approved before goods can leave the country.',
    tip: 'Get the customs-approved Shipping Bill (India) or Export Declaration before loading. No goods may leave without it. File all HS codes correctly to avoid delays.'
  },
  {
    id: 5,
    label: 'Shipment',
    icon: '🚢',
    sub: 'Loading & Bill of Lading',
    advanceLabel: 'Bill of Lading received',
    crucial: true,
    description: 'Your freight forwarder has loaded the goods onto the vessel. The shipping line will issue the Bill of Lading. You will receive a BL draft for review — check every single field carefully against your Proforma Invoice and Letter of Credit before approving. Any error on the final BL causes a document discrepancy and LC payment rejection. Once you approve the draft, the shipping line issues the original Bills of Lading. Upload the final BL to the Document Vault.',
    tip: 'Check the BL draft line by line: consignee name, notify party, port of loading, port of discharge, description of goods, and container numbers must all match the LC exactly.'
  },
  {
    id: 6,
    label: 'Post-Shipment Documents',
    icon: '📄',
    sub: 'Invoice, Origin Certificate',
    advanceLabel: 'All documents ready',
    description: 'The shipment is at sea. Generate the final Commercial Invoice using the actual BL number and ship date. Obtain the Certificate of Origin from your Chamber of Commerce. Prepare all documents for the buyer or bank.',
    tip: 'Documents must be presented to the bank within the LC presentation period (typically 21 days from BL date). Late presentation means LC payment rejection.'
  },
  {
    id: 7,
    label: 'Payment Collection',
    icon: '💰',
    sub: 'Bank Presentation & Receipt',
    advanceLabel: 'Payment received — close deal',
    crucial: true,
    description: 'Present all documents to your bank (for LC payments) or send them directly to the buyer (for TT payments). Payment will be released when the bank verifies all documents match the LC terms.',
    tip: 'Keep originals of the Bill of Lading, Commercial Invoice, and Certificate of Origin. Once the buyer receives the originals, they can clear customs. Hold them until payment is confirmed.'
  }
];
