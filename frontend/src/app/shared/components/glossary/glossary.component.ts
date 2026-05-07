import { Component, Input, HostListener } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-glossary',
  standalone: true,
  imports: [CommonModule],
  template: `
    <span class="glossary-term" (mouseenter)="show()" (mouseleave)="hide()" (touchstart)="toggle()">
      <ng-content></ng-content>
      <div *ngIf="isVisible" class="glossary-tooltip">
        <strong>{{ term }}</strong>
        <p>{{ getDefinition() }}</p>
      </div>
    </span>
  `,
  styles: [`
    .glossary-term {
      position: relative;
      cursor: help;
      border-bottom: 1px dotted var(--accent);
      color: inherit;
      display: inline-block;
      transition: all 0.2s;
    }
    
    .glossary-term:hover {
      color: var(--accent);
    }

    .glossary-tooltip {
      position: absolute;
      bottom: 100%;
      left: 50%;
      transform: translateX(-50%);
      margin-bottom: 8px;
      width: max-content;
      max-width: 280px;
      padding: 0.75rem 1rem;
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 8px;
      box-shadow: 0 8px 30px rgba(0,0,0,0.4);
      z-index: 9999;
      pointer-events: none;
      animation: fadeIn 0.2s ease-out forwards;
      text-align: left;
    }
    
    .glossary-tooltip::after {
      content: '';
      position: absolute;
      top: 100%;
      left: 50%;
      transform: translateX(-50%);
      border-width: 6px;
      border-style: solid;
      border-color: var(--border) transparent transparent transparent;
    }

    .glossary-tooltip strong {
      display: block;
      color: var(--text);
      font-size: 0.85rem;
      margin-bottom: 0.3rem;
    }

    .glossary-tooltip p {
      color: var(--text-secondary);
      font-size: 0.75rem;
      margin: 0;
      line-height: 1.4;
      white-space: normal;
    }

    @keyframes fadeIn {
      from { opacity: 0; transform: translate(-50%, 5px); }
      to { opacity: 1; transform: translate(-50%, 0); }
    }
  `]
})
export class GlossaryComponent {
  @Input() term: string = '';
  isVisible = false;

  private readonly definitions: { [key: string]: string } = {
    'incoterm': 'International Commercial Term. Defines who pays freight and insurance and where risk transfers from seller to buyer.',
    'fob': 'Free On Board. Buyer arranges and pays all ocean freight. Seller\'s responsibility ends when goods cross the ship\'s rail at port of loading.',
    'cif': 'Cost, Insurance, Freight. Seller pays ocean freight and insurance to the destination port. Risk transfers when goods are loaded.',
    'cfr': 'Cost and Freight. Seller pays ocean freight to destination port but buyer arranges insurance.',
    'letter of credit': 'A bank-issued payment guarantee. The buyer\'s bank promises to pay you when you present correct documents.',
    'lc': 'Short for Letter of Credit. A bank-issued payment guarantee.',
    'bill of lading': 'The shipping line\'s official receipt for your goods and the title document. Whoever holds the original BL owns the cargo.',
    'bl': 'Short for Bill of Lading.',
    'proforma invoice': 'A draft invoice sent before shipment. Used by the buyer to arrange payment, open an LC, or get import approval.',
    'certificate of origin': 'An official document certifying where goods were produced. Required by most destination countries for customs clearance.',
    'hs code': 'Harmonized System Code. A 6-digit international product classification number used by customs in every country to calculate duties.',
    'swift': 'Society for Worldwide Interbank Financial Telecommunication. Your bank\'s unique identifier for receiving international wire transfers.',
    'tt advance': 'Telegraphic Transfer Advance. The buyer wires payment before or on the shipment date.',
    'dp': 'Documents Against Payment. You release shipping documents to the buyer only after they pay your bank.',
    'da': 'Documents Against Acceptance. You release documents when the buyer formally accepts a future payment obligation.',
    'sgs': 'Société Générale de Surveillance. A global inspection company that certifies cargo quality at the loading port.'
  };

  show() {
    this.isVisible = true;
  }

  hide() {
    this.isVisible = false;
  }

  toggle() {
    this.isVisible = !this.isVisible;
  }

  getDefinition(): string {
    const key = (this.term || '').toLowerCase().trim();
    return this.definitions[key] || 'Definition not found.';
  }
}
