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
  @Input() actualTotalCosts: number = 0;
  @Input() grossProfit: number = 0;
  @Input() actualGrossProfit: number = 0;
  @Input() marginPercentage: number = 0;
  @Input() actualMarginPercentage: number = 0;
  @Input() liveMarginPercentage: number | null = null;
  @Input() liveExchangeRate: number | null = null;
  @Input() hasActualCosts: boolean = false;
  @Input() showMarginAlert: boolean = false;

  @Input() editingCosts = false;
  @Input() savingCosts = false;
  @Input() costsForm: any = {};
  @Input() costCurrencies: string[] = [];

  @Output() toggleExpand = new EventEmitter<void>();
  @Output() toggleEdit = new EventEmitter<void>();
  @Output() save = new EventEmitter<void>();
  @Output() useLiveRate = new EventEmitter<void>();

  /** Cost line items config for the table */
  readonly costLines: { key: string; actualKey: string; label: string }[] = [
    { key: 'cost_of_goods',    actualKey: 'actual_cost_of_goods',    label: 'Cost of Goods' },
    { key: 'freight_cost',     actualKey: 'actual_freight_cost',     label: 'Freight Cost' },
    { key: 'insurance_cost',   actualKey: 'actual_insurance_cost',   label: 'Insurance Cost' },
    { key: 'inspection_fees',  actualKey: 'actual_inspection_fees',  label: 'Inspection Fees' },
    { key: 'customs_fees',     actualKey: 'actual_customs_fees',     label: 'Customs & Duties' },
    { key: 'bank_charges',     actualKey: 'actual_bank_charges',     label: 'Bank Charges' },
    { key: 'other_costs',      actualKey: 'actual_other_costs',      label: 'Other Costs' },
  ];

  get hasCostsEntered(): boolean {
    if (!this.dealCosts) return false;
    return (
      (this.dealCosts.cost_of_goods || 0) > 0 ||
      (this.dealCosts.freight_cost || 0) > 0 ||
      (this.dealCosts.insurance_cost || 0) > 0 ||
      (this.dealCosts.inspection_fees || 0) > 0 ||
      (this.dealCosts.customs_fees || 0) > 0 ||
      (this.dealCosts.bank_charges || 0) > 0 ||
      (this.dealCosts.other_costs || 0) > 0
    );
  }

  get hasRevenue(): boolean {
    return this.estimatedRevenue !== null && !isNaN(this.estimatedRevenue) && this.estimatedRevenue > 0;
  }

  get estimatedQty(): number {
    if (!this.product?.estimated_qty) return 0;
    const q = parseFloat(String(this.product.estimated_qty).replace(/,/g, ''));
    return isNaN(q) ? 0 : q;
  }

  get landedCostPerUnit(): number | null {
    if (!this.hasCostsEntered || this.estimatedQty <= 0) return null;
    return this.totalCosts / this.estimatedQty;
  }

  get actualLandedCostPerUnit(): number | null {
    if (!this.hasActualCosts || this.estimatedQty <= 0) return null;
    return this.actualTotalCosts / this.estimatedQty;
  }

  getVariance(est: number, act: number): number {
    return act - est;
  }

  getVariancePercent(est: number, act: number): number {
    if (est === 0) return act > 0 ? 100 : 0;
    return ((act - est) / est) * 100;
  }

  getMarginColor(margin: number | null): string {
    if (margin === null) return 'inherit';
    if (margin >= 15) return '#3B6D11';
    if (margin >= 5) return '#854F0B';
    return '#A32D2D';
  }

  getVarianceColor(variance: number): string {
    if (variance > 0) return '#F05454';  // Over budget = red
    if (variance < 0) return '#22c55e';  // Under budget = green
    return 'inherit';
  }
}
