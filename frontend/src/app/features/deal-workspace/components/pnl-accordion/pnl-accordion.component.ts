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
  @Input() forecastTotalCosts: number = 0;
  @Input() grossProfit: number = 0;
  @Input() actualGrossProfit: number = 0;
  @Input() forecastGrossProfit: number = 0;
  @Input() marginPercentage: number = 0;
  @Input() actualMarginPercentage: number = 0;
  @Input() forecastMarginPercentage: number = 0;
  @Input() liveMarginPercentage: number | null = null;
  @Input() liveExchangeRate: number | null = null;
  @Input() hasActualCosts: boolean = false;
  @Input() showMarginAlert: boolean = false;

  @Input() editingCosts = false;
  @Input() savingCosts = false;
  @Input() isValuesConverted = false;
  @Input() costsForm: any = {};
  @Input() costCurrencies: string[] = [];

  @Output() toggleExpand = new EventEmitter<void>();
  @Output() toggleEdit = new EventEmitter<void>();
  @Output() save = new EventEmitter<void>();
  @Output() useLiveRate = new EventEmitter<void>();
  @Output() convertCostAmounts = new EventEmitter<'multiply' | 'divide'>();
  @Output() resetCostAmounts = new EventEmitter<void>();
  @Output() manualFxChange = new EventEmitter<any>();
  @Output() currencyChange = new EventEmitter<string>();
  @Output() costItemChange = new EventEmitter<{ key: string; value: any }>();

  /** Cost line items config for the table */
  readonly costLines: { key: string; actualKey: string; label: string; desc: string }[] = [
    { key: 'cost_of_goods',    actualKey: 'actual_cost_of_goods',    label: 'Product Procurement', desc: 'Cost of buying goods from supplier' },
    { key: 'freight_cost',     actualKey: 'actual_freight_cost',     label: 'Ocean / Air Freight', desc: 'Shipping line & container booking' },
    { key: 'insurance_cost',   actualKey: 'actual_insurance_cost',   label: 'Cargo Insurance', desc: 'Marine cargo protection' },
    { key: 'inspection_fees',  actualKey: 'actual_inspection_fees',  label: 'Inspection & Testing', desc: 'SGS, pre-shipment quality audit' },
    { key: 'customs_fees',     actualKey: 'actual_customs_fees',     label: 'Customs & Port Duties', desc: 'Export clearance & terminal handling' },
    { key: 'bank_charges',     actualKey: 'actual_bank_charges',     label: 'Bank & LC Fees', desc: 'Swift, TT fees, documentary collection' },
    { key: 'other_costs',      actualKey: 'actual_other_costs',      label: 'Other Transport Costs', desc: 'Local trucking, packaging, miscellaneous' },
  ];

  get hasCostsEntered(): boolean {
    if (this.editingCosts && this.costsForm) {
      return this.formForecastTotal > 0 || this.formEstimatedTotal > 0;
    }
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

  get costCurrency(): string {
    if (this.editingCosts && this.costsForm?.currency) {
      return this.costsForm.currency;
    }
    return this.dealCosts?.currency || this.costsForm?.currency || this.product?.target_currency || 'USD';
  }

  get targetCurrency(): string {
    return this.product?.target_currency || 'USD';
  }

  get isCrossCurrency(): boolean {
    const revCurr = this.targetCurrency;
    const costCurr = this.costCurrency;
    return revCurr !== costCurr;
  }

  /** Total revenue expressed in the costs currency (handles FX if cross-currency) */
  get effectiveRevenueInCostCurrency(): number {
    if (this.isCrossCurrency) {
      if (this.convertedRevenueInCostCurrency !== null) {
        return this.convertedRevenueInCostCurrency;
      }
      const fx = this.effectiveFxRate || 1;
      return (this.estimatedRevenue || 0) * fx;
    }
    return this.estimatedRevenue || 0;
  }

  /** Current effective total costs: If editing, form forecast. If view mode: forecastTotalCosts if hasActualCosts else totalCosts */
  get currentEffectiveCosts(): number {
    if (this.editingCosts) {
      return this.formForecastTotal;
    }
    return this.hasActualCosts ? this.forecastTotalCosts : this.totalCosts;
  }

  /** Current effective profit in cost currency */
  get currentEffectiveProfit(): number {
    if (this.editingCosts) {
      return this.effectiveRevenueInCostCurrency - this.formForecastTotal;
    }
    return this.hasActualCosts ? this.forecastGrossProfit : this.grossProfit;
  }

  /** Current profit converted to revenue currency (e.g. USD) when cross-currency */
  get currentEffectiveProfitInTargetCurrency(): number | null {
    if (!this.isCrossCurrency) return null;
    if (this.effectiveFxRate && this.effectiveFxRate > 0) {
      return this.currentEffectiveProfit / this.effectiveFxRate;
    }
    if (this.hasActualCosts && this.convertedForecastProfitInRevCurrency !== null) {
      return this.convertedForecastProfitInRevCurrency;
    }
    if (this.convertedProfitInRevCurrency !== null) {
      return this.convertedProfitInRevCurrency;
    }
    return null;
  }

  /** Clean effective margin percentage */
  get currentEffectiveMargin(): number {
    const rev = this.effectiveRevenueInCostCurrency;
    if (rev <= 0) return 0;
    return (this.currentEffectiveProfit / rev) * 100;
  }

  /** Cost breakdown amounts for the visual progress bar */
  get goodsCostAmount(): number {
    if (this.editingCosts) {
      const act = parseFloat(String(this.costsForm?.['actual_cost_of_goods'] || 0)) || 0;
      const est = parseFloat(String(this.costsForm?.['cost_of_goods'] || 0)) || 0;
      return act > 0 ? act : est;
    }
    if (!this.dealCosts) return 0;
    return (this.dealCosts.actual_cost_of_goods > 0) ? this.dealCosts.actual_cost_of_goods : (this.dealCosts.cost_of_goods || 0);
  }

  get freightCostAmount(): number {
    if (this.editingCosts) {
      const act = parseFloat(String(this.costsForm?.['actual_freight_cost'] || 0)) || 0;
      const est = parseFloat(String(this.costsForm?.['freight_cost'] || 0)) || 0;
      return act > 0 ? act : est;
    }
    if (!this.dealCosts) return 0;
    return (this.dealCosts.actual_freight_cost > 0) ? this.dealCosts.actual_freight_cost : (this.dealCosts.freight_cost || 0);
  }

  get otherExpensesAmount(): number {
    const total = this.currentEffectiveCosts;
    const known = this.goodsCostAmount + this.freightCostAmount;
    return Math.max(0, total - known);
  }

  /** Visual waterfall percentages (out of total revenue) */
  get costOfGoodsPct(): number {
    const rev = this.effectiveRevenueInCostCurrency;
    if (rev <= 0) return 0;
    return Math.min(100, Math.max(0, (this.goodsCostAmount / rev) * 100));
  }

  get freightPct(): number {
    const rev = this.effectiveRevenueInCostCurrency;
    if (rev <= 0) return 0;
    return Math.min(100, Math.max(0, (this.freightCostAmount / rev) * 100));
  }

  get otherExpensesPct(): number {
    const rev = this.effectiveRevenueInCostCurrency;
    if (rev <= 0) return 0;
    return Math.min(100, Math.max(0, (this.otherExpensesAmount / rev) * 100));
  }

  get netProfitPct(): number {
    const rev = this.effectiveRevenueInCostCurrency;
    if (rev <= 0) return 0;
    const profit = this.currentEffectiveProfit;
    if (profit <= 0) return 0;
    return Math.min(100, Math.max(0, (profit / rev) * 100));
  }

  /** Cost variance between current actual/forecast costs and initial budget */
  get totalCostVariance(): number {
    return this.currentEffectiveCosts - this.totalCosts;
  }

  get formCostVariance(): number {
    return this.formForecastTotal - this.formEstimatedTotal;
  }

  /** Plain-English status badge helper for table line items */
  getItemBudgetStatus(est: any, act: any): { label: string; type: 'saved' | 'over' | 'exact' | 'unbudgeted' | 'pending' | 'none'; amount?: number } {
    const actNum = parseFloat(String(act || 0)) || 0;
    const estNum = parseFloat(String(est || 0)) || 0;

    if (actNum === 0 && estNum === 0) {
      return { label: '—', type: 'none' };
    }
    if (actNum === 0 && estNum > 0) {
      return { label: 'Pending invoice', type: 'pending' };
    }
    if (actNum > 0 && estNum === 0) {
      return { label: 'Invoiced', type: 'unbudgeted', amount: actNum };
    }
    if (Math.abs(actNum - estNum) < 0.001) {
      return { label: 'On budget', type: 'exact' };
    }
    if (actNum < estNum) {
      return { label: 'Saved', type: 'saved', amount: estNum - actNum };
    }
    return { label: 'Over', type: 'over', amount: actNum - estNum };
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

  get forecastLandedCostPerUnit(): number | null {
    if (!this.hasCostsEntered || this.estimatedQty <= 0) return null;
    return this.forecastTotalCosts / this.estimatedQty;
  }

  get actualLandedCostPerUnit(): number | null {
    if (!this.hasActualCosts || this.estimatedQty <= 0) return null;
    return this.actualTotalCosts / this.estimatedQty;
  }

  get effectiveFxRate(): number | null {
    const formFx = this.costsForm?.['manual_fx_rate'];
    if (formFx && Number(formFx) > 0) {
      return Number(formFx);
    }
    if (this.product?.manual_fx_rate && this.product.manual_fx_rate > 0) {
      return this.product.manual_fx_rate;
    }
    if (this.liveExchangeRate && this.liveExchangeRate > 0) {
      return this.liveExchangeRate;
    }
    return null;
  }

  get convertedTotalCostsInRevCurrency(): number | null {
    if (!this.effectiveFxRate || this.effectiveFxRate <= 0) return null;
    const costs = this.editingCosts ? this.formEstimatedTotal : this.totalCosts;
    return costs / this.effectiveFxRate;
  }

  get convertedForecastCostsInRevCurrency(): number | null {
    if (!this.effectiveFxRate || this.effectiveFxRate <= 0) return null;
    const costs = this.editingCosts ? this.formForecastTotal : this.forecastTotalCosts;
    return costs / this.effectiveFxRate;
  }

  get convertedActualCostsInRevCurrency(): number | null {
    if (!this.effectiveFxRate || this.effectiveFxRate <= 0) return null;
    const costs = this.editingCosts ? this.formActualTotal : this.actualTotalCosts;
    return costs / this.effectiveFxRate;
  }

  get convertedRevenueInCostCurrency(): number | null {
    if (!this.effectiveFxRate || this.effectiveFxRate <= 0 || this.estimatedRevenue === null) return null;
    return this.estimatedRevenue * this.effectiveFxRate;
  }

  get convertedProfitInRevCurrency(): number | null {
    if (!this.effectiveFxRate || this.effectiveFxRate <= 0) return null;
    const profit = this.editingCosts ? this.currentEffectiveProfit : this.grossProfit;
    return profit / this.effectiveFxRate;
  }

  get convertedForecastProfitInRevCurrency(): number | null {
    if (!this.effectiveFxRate || this.effectiveFxRate <= 0) return null;
    const profit = this.editingCosts ? this.currentEffectiveProfit : this.forecastGrossProfit;
    return profit / this.effectiveFxRate;
  }

  /** Dynamic totals while editing in costsForm */
  get formEstimatedTotal(): number {
    return this.costLines.reduce((sum, line) => sum + (parseFloat(String(this.costsForm[line.key] || 0)) || 0), 0);
  }

  get hasOverExtrapolatedValues(): boolean {
    if (!this.costsForm) return false;
    return this.costLines.some(line => {
      const v1 = parseFloat(String(this.costsForm[line.key] || 0));
      const v2 = parseFloat(String(this.costsForm[line.actualKey] || 0));
      return v1 > 1e10 || v2 > 1e10;
    });
  }

  get formActualTotal(): number {
    return this.costLines.reduce((sum, line) => sum + (parseFloat(String(this.costsForm[line.actualKey] || 0)) || 0), 0);
  }

  get formForecastTotal(): number {
    return this.costLines.reduce((sum, line) => {
      const act = parseFloat(String(this.costsForm[line.actualKey] || 0)) || 0;
      const est = parseFloat(String(this.costsForm[line.key] || 0)) || 0;
      return sum + (act > 0 ? act : est);
    }, 0);
  }

  /** Three-state status: PENDING / UNBUDGETED / ENTERED / NONE */
  getVarianceStatus(est: any, act: any): 'PENDING' | 'ENTERED' | 'UNBUDGETED' | 'NONE' {
    const actNum = parseFloat(String(act || 0)) || 0;
    const estNum = parseFloat(String(est || 0)) || 0;
    if (actNum > 0 && estNum > 0) return 'ENTERED';
    if (actNum > 0 && estNum === 0) return 'UNBUDGETED';
    if (actNum === 0 && estNum > 0) return 'PENDING';
    return 'NONE';
  }

  getVariance(est: any, act: any): number {
    const actNum = parseFloat(String(act || 0)) || 0;
    const estNum = parseFloat(String(est || 0)) || 0;
    return actNum - estNum;
  }

  getVariancePercent(est: any, act: any): number {
    const actNum = parseFloat(String(act || 0)) || 0;
    const estNum = parseFloat(String(est || 0)) || 0;
    if (estNum === 0) return actNum > 0 ? 100 : 0;
    return ((actNum - estNum) / estNum) * 100;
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
    return '#94a3b8';
  }
}
