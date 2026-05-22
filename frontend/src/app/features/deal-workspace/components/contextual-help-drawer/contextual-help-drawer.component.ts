import { Component, Input, Output, EventEmitter, HostListener } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-contextual-help-drawer',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './contextual-help-drawer.component.html',
  styleUrls: ['./contextual-help-drawer.component.css']
})
export class ContextualHelpDrawerComponent {
  @Input() isOpen = false;
  @Input() currentPhase = 1;
  @Output() close = new EventEmitter<void>();

  phaseHelpData = [
    {
      phase: 1,
      title: "Buyer Qualification",
      body: "You have received an enquiry from a buyer. Your goal in this phase is to agree on price, terms, and product specifications, and then issue a formal Proforma Invoice. The Proforma Invoice is the document your buyer uses to arrange payment or open a Letter of Credit at their bank. Do not proceed to phase 2 until your buyer has confirmed they accept the PI terms.",
      mistakes: [
        "Sending the PI before confirming the buyer has accepted all terms.",
        "Using a different price or quantity than what was discussed verbally.",
        "Not specifying the incoterm clearly."
      ]
    },
    {
      phase: 2,
      title: "Payment Arrangement",
      body: "Your buyer is now arranging to pay you. If paying by TT Advance they will wire transfer the funds directly. If paying by Letter of Credit their bank will issue an LC to your bank via SWIFT. An LC is a bank guarantee — it means their bank has committed to pay you when you present the correct documents. Wait for written or SWIFT confirmation before proceeding to shipment preparation.",
      mistakes: [
        "Shipping goods before the LC is received and reviewed.",
        "Not reading the LC carefully for discrepancies against your PI.",
        "Accepting an LC with terms you cannot meet."
      ]
    },
    {
      phase: 3,
      title: "Pre-Shipment Preparation",
      body: "Your goods need to be physically prepared for export. This includes: arranging quality inspection if required by your buyer or their LC, packing goods into containers or bags, generating your Packing List for the freight forwarder, and sending Shipping Instructions to your freight forwarder telling them exactly how to handle your cargo.",
      mistakes: [
        "Failing to pack goods according to destination country regulations.",
        "Generating shipping instructions with typos in the consignee address.",
        "Not arranging third-party inspection when the LC requires it."
      ]
    },
    {
      phase: 4,
      title: "Export Clearance",
      body: "Your Customs House Agent (CHA) or freight forwarder will file the export declaration with your country's customs authority. In India this is the Shipping Bill filed on ICEGATE. In other countries it is the equivalent export declaration. Goods cannot leave your country without customs approval. Upload the approved Shipping Bill or export clearance document here.",
      mistakes: [
        "Incorrect HS code applied to the export declaration.",
        "Declaring a value different from the Commercial Invoice.",
        "Not filing the declaration in time for vessel cut-off."
      ]
    },
    {
      phase: 5,
      title: "Shipment",
      body: "Your goods are being loaded onto the vessel at the port. The shipping line will send you a Bill of Lading draft to review. Check every single field — especially the consignee name, port names, description of goods, and quantity. Any error on the final BL causes document discrepancy. Once you approve the draft, the final BL is issued. Upload it here immediately.",
      mistakes: [
        "Approving the BL draft without checking it against the LC.",
        "Not getting 3 originals of the BL when the LC requires them.",
        "Allowing the BL date to be after the LC's latest shipment date."
      ]
    },
    {
      phase: 6,
      title: "Post-Shipment Documents",
      body: "The vessel has sailed. Now generate your final Commercial Invoice using the actual BL number and ship date. Get your Certificate of Origin draft stamped by your Chamber of Commerce. Prepare your complete document set for the bank (if LC) or buyer (if TT). Every document must be consistent with every other document — the bank will reject the entire presentation if anything conflicts.",
      mistakes: [
        "Generating the Commercial Invoice with estimated dates instead of actual ship date.",
        "Not matching the goods description exactly to the BL and LC.",
        "Forgetting to get the CoO stamped by the Chamber of Commerce."
      ]
    },
    {
      phase: 7,
      title: "Payment Collection",
      body: "Present all your original documents to your negotiating bank (for LC payments) or send them directly to your buyer (for TT balance payments). Your bank will check every document against the LC terms. If everything matches, payment is released within 3 to 7 business days. If there are discrepancies, your bank will notify you — fix them and re-present.",
      mistakes: [
        "Presenting documents after the LC presentation period has expired.",
        "Losing original documents in transit to the bank.",
        "Not following up with the bank on payment status."
      ]
    },
    {
      phase: 8,
      title: "Deal Complete — What happens now?",
      body: "Your deal has been fully closed. Here is what to do next: \n\n1. File your eBRC through ICEGATE within 9 months of payment receipt (Indian exporters only). \n\n2. Claim your RoDTEP incentive through the DGFT portal if eligible (Indian exporters only). \n\n3. Use the Export Deal Diary PDF as a record for your accounts and any future dispute resolution. \n\n4. Review your Profit and Loss figures in the P&L accordion below to record your final margin for this shipment.",
      mistakes: [
        "Do not neglect eBRC filing — missed filings can block your IEC for future exports."
      ]
    }
  ];

  get currentHelp() {
    return this.phaseHelpData.find(p => p.phase === this.currentPhase) || this.phaseHelpData[0];
  }

  @HostListener('document:keydown', ['$event'])
  handleKeyDown(event: KeyboardEvent) {
    if (this.isOpen && event.key === 'Escape') {
      this.closeDrawer();
    }
  }

  closeDrawer() {
    this.close.emit();
  }

  onBackdropClick(event: MouseEvent) {
    if ((event.target as HTMLElement).className === 'help-backdrop') {
      this.closeDrawer();
    }
  }
}
