import { Component, Input, Output, EventEmitter } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';

@Component({
  selector: 'app-pnl-accordion',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './pnl-accordion.component.html',
  styleUrls: ['./pnl-accordion.component.css']
})
export class PnlAccordionComponent {
  @Input() isExpanded = false;
  @Input() product: any;
  @Input() dealCosts: any;
  @Input() estimatedRevenue: number | null = null;
  @Input() totalCosts: number = 0;
  @Input() grossProfit: number = 0;
  @Input() marginPercentage: number = 0;
  
  @Input() editingCosts = false;
  @Input() savingCosts = false;
  @Input() costsForm: any = {};
  @Input() costCurrencies: string[] = [];

  @Output() toggleExpand = new EventEmitter<void>();
  @Output() toggleEdit = new EventEmitter<void>();
  @Output() save = new EventEmitter<void>();

  getMarginColor(margin: number): string {
    if (margin >= 15) return '#3B6D11';
    if (margin >= 5) return '#854F0B';
    return '#A32D2D';
  }
}
