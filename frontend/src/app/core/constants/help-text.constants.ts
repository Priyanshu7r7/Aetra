export interface HelpContent {
  what: string;
  example: string;
  tip: string;
}

export const HELP_TEXTS: Record<string, HelpContent> = {
  incoterm: {
    what: "The delivery rule that decides exactly where your responsibility as the seller ends and the buyer's begins, and who pays for freight and insurance.",
    example: "FOB Nhava Sheva means the buyer arranges and pays all ocean freight from your port. CIF Rotterdam means you pay freight and insurance all the way to the buyer's port.",
    tip: "A wrong incoterm means you might pay costs you never agreed to. Use FOB for your first deal — it is the global standard for most commodity exports."
  },
  hs_code: {
    what: "A 6-digit international code that customs authorities in every country use to classify and tax your product.",
    example: "170199 for refined white sugar. 270900 for crude petroleum oil. 610910 for cotton T-shirts.",
    tip: "An incorrect HS code at the destination can mean double the duty rate or shipment held indefinitely at customs."
  },
  port_of_loading: {
    what: "The specific seaport or airport where your goods are physically loaded onto the vessel or plane.",
    example: "Nhava Sheva (Mumbai, India). Jebel Ali (Dubai, UAE). Apapa (Lagos, Nigeria). Dar es Salaam (Tanzania).",
    tip: "This must be spelled exactly the same way as it appears in any Letter of Credit. One character difference causes LC rejection."
  },
  port_of_destination: {
    what: "The port where the buyer will receive and clear the goods through their country's customs authority.",
    example: "Port Klang (Malaysia). Mombasa (Kenya). Hamburg (Germany). Long Beach (California, USA).",
    tip: "Confirm the exact port name with your buyer — it must match the LC perfectly or the bank will refuse payment."
  },
  swift_code: {
    what: "Your bank's unique 8 or 11 character international identifier used when receiving payments from foreign buyers. Also called a BIC code.",
    example: "HDFCINBBXXX for HDFC Bank India. BARCGB22XXX for Barclays UK. CBAUAU2SXXX for Commonwealth Bank Australia.",
    tip: "One wrong character means the buyer's bank returns your payment. Verify this directly with your branch manager."
  },
  target_price: {
    what: "Your selling price per unit of this product. This becomes the basis of your Proforma Invoice, Sales Contract, and Letter of Credit amount.",
    example: "420 for USD 420 per MT. 0.85 for USD 0.85 per litre. 2500 for USD 2500 per tonne.",
    tip: "Enter numbers only — no dollar signs, no commas, no currency symbols. Select the currency in the dropdown next to this field."
  },
  payment_method: {
    what: "The agreement you and your buyer have about when and how they will pay you for this shipment.",
    example: "TT Advance means they wire the money before or on shipment date. LC means their bank guarantees payment when you present the correct documents.",
    tip: "For a buyer you have never worked with before, always use TT Advance or Letter of Credit. Never use Open Account for new buyers regardless of how trustworthy they seem."
  },
  specifications: {
    what: "The exact technical quality standards the product must meet. This is what the buyer and their inspection agency will verify at the loading port.",
    example: "ICUMSA 45 maximum, moisture 0.04% maximum, for white refined sugar. Sulphur content 10ppm maximum, density 0.84 kg/L minimum, for EN590 diesel.",
    tip: "Copy this word-for-word from your supplier's specification sheet. Vague specs create quality disputes that delay or block payment."
  },
  quote_validity: {
    what: "How long your quoted price and terms remain valid for the buyer to accept. After this period, you have no obligation to honour the price.",
    example: "7 Days. 15 Days. 30 Days.",
    tip: "For energy, metals, and agriculture commodities where prices move daily, keep validity to 7 days maximum or you risk being locked into a loss-making price."
  },
  packaging_type: {
    what: "How your goods will be physically packed and containerised for transport.",
    example: "50kg jute bags for sugar or grain. Flexitanks for liquids. ISO tank containers for bulk liquids. Big bags (FIBC) for powders.",
    tip: "Packaging type affects freight rates, insurance premiums, and the inspection method used at the loading port."
  }
};
