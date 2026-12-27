import { Injectable, NgZone } from '@angular/core';
import { ApiService } from '../../../core/services/api.service';
import { ToastService } from '../../../core/services/toast.service';
import { DealCosts } from '../../../core/models/deal-costs.interface';
import { LeadProduct } from '../../../core/models/lead-product.interface';

export const PNL_COST_ITEM_KEYS = [
  'cost_of_goods', 'actual_cost_of_goods',
  'freight_cost', 'actual_freight_cost',
  'insurance_cost', 'actual_insurance_cost',
  'inspection_fees', 'actual_inspection_fees',
  'customs_fees', 'actual_customs_fees',
  'bank_charges', 'actual_bank_charges',
  'other_costs', 'actual_other_costs'
] as const;

export const PNL_CURRENCIES = [
  'USD', 'EUR', 'GBP', 'AED', 'INR', 'CNY', 'AUD', 'CAD', 'SGD', 'JPY',
  'CHF', 'ZAR', 'BRL', 'NGN', 'KES', 'MYR', 'THB', 'IDR', 'PKR', 'BDT'
];

/**
 * Component-scoped facade handling Deal Profit & Loss calculation,
 * FX conversion snapshots, and expense persistence.
 */
@Injectable()
export class DealPnlFacade {
  dealCosts: DealCosts | null = null;
  costsRestricted = false;
  editingCosts = false;
  savingCosts = false;
  isValuesConverted = false;
  costsForm: Partial<DealCosts> & { manual_fx_rate?: number | null } = {};
  baseCostValuesSnapshot: Record<string, number> = {};

  estimatedRevenue: number | null = null;
  totalCosts = 0;
  actualTotalCosts = 0;
  forecastTotalCosts = 0;
  grossProfit = 0;
  actualGrossProfit = 0;
  forecastGrossProfit = 0;
  marginPercentage = 0;
  actualMarginPercentage = 0;
  forecastMarginPercentage = 0;
  hasActualCosts = false;

  liveMarginPercentage: number | null = null;
  showMarginAlert = false;
  liveExchangeRate: number | null = null;
  liveGrossProfit: number | null = null;
  liveEstimatedRevenue: number | null = null;

  constructor(
    private api: ApiService,
    private toast: ToastService,
    private zone: NgZone
  ) {}

  get activeEffectiveProfit(): number | null {
    if (this.estimatedRevenue === null) return null;
    if (!this.dealCosts && !this.editingCosts) return null;
    return this.hasActualCosts ? this.forecastGrossProfit : this.grossProfit;
  }

  get activeEffectiveMargin(): number | null {
    if (this.estimatedRevenue === null || (!this.dealCosts && !this.editingCosts)) return null;
    return this.hasActualCosts ? this.forecastMarginPercentage : this.marginPercentage;
  }

  load(product: LeadProduct | null, firmProfile: any, onUpdate: () => void): void {
    if (!product) return;
    this.api.getDealCosts(product.id).subscribe({
      next: (costs) => {
        this.zone.run(() => {
          this.costsRestricted = false;
          this.dealCosts = costs;
          this.calculate(product, firmProfile, onUpdate);
          onUpdate();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          if (err?.status === 403) {
            this.costsRestricted = true;
            this.dealCosts = null;
            this.editingCosts = false;
            onUpdate();
            return;
          }
          console.error('Failed to load deal costs', err);
        });
      }
    });
  }

  calculate(product: LeadProduct | null, firmProfile: any, onUpdate: () => void): void {
    if (!product) return;

    this.estimatedRevenue = null;
    if (product.target_price && product.estimated_qty) {
      const price = parseFloat(String(product.target_price).replace(/,/g, ''));
      const qty = parseFloat(String(product.estimated_qty).replace(/,/g, ''));
      if (!isNaN(price) && !isNaN(qty)) {
        this.estimatedRevenue = price * qty;
      }
    }

    this.totalCosts = 0;
    this.actualTotalCosts = 0;
    this.forecastTotalCosts = 0;
    this.hasActualCosts = false;
    const source = (this.editingCosts && this.costsForm) ? this.costsForm : this.dealCosts;

    if (source) {
      const lines = [
        { est: Number(source.cost_of_goods) || 0, act: Number(source.actual_cost_of_goods) || 0 },
        { est: Number(source.freight_cost) || 0, act: Number(source.actual_freight_cost) || 0 },
        { est: Number(source.insurance_cost) || 0, act: Number(source.actual_insurance_cost) || 0 },
        { est: Number(source.inspection_fees) || 0, act: Number(source.actual_inspection_fees) || 0 },
        { est: Number(source.customs_fees) || 0, act: Number(source.actual_customs_fees) || 0 },
        { est: Number(source.bank_charges) || 0, act: Number(source.actual_bank_charges) || 0 },
        { est: Number(source.other_costs) || 0, act: Number(source.actual_other_costs) || 0 }
      ];
      this.totalCosts = lines.reduce((sum, l) => sum + l.est, 0);
      this.actualTotalCosts = lines.reduce((sum, l) => sum + l.act, 0);
      this.forecastTotalCosts = lines.reduce((sum, l) => sum + (l.act > 0 ? l.act : l.est), 0);
      this.hasActualCosts = lines.some(l => l.act > 0);
    }

    if (this.estimatedRevenue !== null) {
      let contractedRev = this.estimatedRevenue;
      const revCurrency = product.target_currency || 'USD';
      const costCurrency = (this.editingCosts && this.costsForm?.currency) ? this.costsForm.currency : (this.dealCosts?.currency || 'USD');

      let fxRate: number | null = null;
      if (revCurrency !== costCurrency) {
        const formFx = this.costsForm?.['manual_fx_rate'];
        if (formFx && Number(formFx) > 0) fxRate = Number(formFx);
        else if (product.manual_fx_rate && product.manual_fx_rate > 0) fxRate = product.manual_fx_rate;
        else if (this.liveExchangeRate && this.liveExchangeRate > 0) fxRate = this.liveExchangeRate;
      }

      if (fxRate !== null && fxRate > 0) {
        contractedRev = this.estimatedRevenue * fxRate;
      }

      this.grossProfit = contractedRev - this.totalCosts;
      this.marginPercentage = contractedRev > 0 ? (this.grossProfit / contractedRev) * 100 : 0;
      this.forecastGrossProfit = contractedRev - this.forecastTotalCosts;
      this.forecastMarginPercentage = contractedRev > 0 ? (this.forecastGrossProfit / contractedRev) * 100 : 0;
      this.actualGrossProfit = contractedRev - this.actualTotalCosts;
      this.actualMarginPercentage = contractedRev > 0 ? (this.actualGrossProfit / contractedRev) * 100 : 0;
    } else {
      this.grossProfit = -this.totalCosts;
      this.marginPercentage = 0;
      this.forecastGrossProfit = -this.forecastTotalCosts;
      this.forecastMarginPercentage = 0;
      this.actualGrossProfit = -this.actualTotalCosts;
      this.actualMarginPercentage = 0;
    }

    this.checkLiveMargin(product, firmProfile, onUpdate);
  }

  checkLiveMargin(product: LeadProduct | null, firmProfile: any, onUpdate: () => void): void {
    if (!product || !this.dealCosts || this.estimatedRevenue === null || this.estimatedRevenue <= 0) {
      this.liveMarginPercentage = null;
      this.showMarginAlert = false;
      return;
    }

    const revCurrency = product.target_currency || 'USD';
    const costCurrency = (this.editingCosts && this.costsForm?.currency) ? this.costsForm.currency : (this.dealCosts?.currency || 'USD');

    if (revCurrency === costCurrency) {
      this.liveMarginPercentage = this.forecastMarginPercentage;
      this.showMarginAlert = false;
      return;
    }

    this.api.getLiveExchangeRate(revCurrency).subscribe({
      next: (data) => {
        if (data?.rates?.[costCurrency]) {
          this.liveExchangeRate = data.rates[costCurrency];
          const rate = this.liveExchangeRate || 1;
          this.liveEstimatedRevenue = (this.estimatedRevenue || 0) * rate;
          this.liveGrossProfit = this.liveEstimatedRevenue - this.forecastTotalCosts;
          this.liveMarginPercentage = this.liveEstimatedRevenue > 0
            ? (this.liveGrossProfit / this.liveEstimatedRevenue) * 100
            : 0;

          if (!product.manual_fx_rate || product.manual_fx_rate <= 0) {
            const convertedRevenue = (this.estimatedRevenue || 0) * rate;
            this.grossProfit = convertedRevenue - this.totalCosts;
            this.marginPercentage = convertedRevenue > 0 ? (this.grossProfit / convertedRevenue) * 100 : 0;
            this.forecastGrossProfit = convertedRevenue - this.forecastTotalCosts;
            this.forecastMarginPercentage = convertedRevenue > 0 ? (this.forecastGrossProfit / convertedRevenue) * 100 : 0;
            this.actualGrossProfit = convertedRevenue - this.actualTotalCosts;
            this.actualMarginPercentage = convertedRevenue > 0 ? (this.actualGrossProfit / convertedRevenue) * 100 : 0;
          }

          const threshold = firmProfile?.margin_drop_alert_threshold ?? 2.0;
          const baselineMargin = this.hasActualCosts ? this.forecastMarginPercentage : this.marginPercentage;
          this.showMarginAlert = this.liveMarginPercentage < (baselineMargin - threshold);
          onUpdate();
        }
      },
      error: (err) => console.error('Failed to fetch live FX rate', err)
    });
  }

  toggleEdit(product: LeadProduct | null, firmProfile: any, onUpdate: () => void): void {
    this.editingCosts = !this.editingCosts;
    const revCurrency = product?.target_currency || 'USD';

    if (this.editingCosts) {
      const tgt = product?.target_currency;
      const defaultCurrency = tgt && PNL_CURRENCIES.includes(tgt) ? tgt : 'USD';
      if (this.dealCosts) {
        this.costsForm = {
          ...this.dealCosts,
          manual_fx_rate: product?.manual_fx_rate,
          currency: this.dealCosts.currency || defaultCurrency
        };
      } else {
        this.costsForm = {
          cost_of_goods: 0, actual_cost_of_goods: 0,
          freight_cost: 0, actual_freight_cost: 0,
          insurance_cost: 0, actual_insurance_cost: 0,
          inspection_fees: 0, actual_inspection_fees: 0,
          customs_fees: 0, actual_customs_fees: 0,
          bank_charges: 0, actual_bank_charges: 0,
          other_costs: 0, actual_other_costs: 0,
          other_costs_description: '',
          currency: defaultCurrency,
          manual_fx_rate: product?.manual_fx_rate
        };
      }

      this.isValuesConverted = false;
      this.baseCostValuesSnapshot = {};
      const source = this.costsForm as any;
      const formCurrency = this.costsForm.currency || revCurrency;
      const existingFx = Number(product?.manual_fx_rate || this.costsForm['manual_fx_rate'] || 1);

      for (const k of PNL_COST_ITEM_KEYS) {
        let val = Number(source[k]) || 0;
        if (val > 1e6 || isNaN(val)) {
          val = 0;
          source[k] = 0;
        }
        if (formCurrency !== revCurrency && existingFx > 0) {
          this.baseCostValuesSnapshot[k] = Math.round((val / existingFx) * 100) / 100;
          this.isValuesConverted = true;
        } else {
          this.baseCostValuesSnapshot[k] = val;
        }
      }
      this.fetchLiveRateForForm(product, firmProfile, onUpdate);
    }
    onUpdate();
  }

  onCostFieldChange(event: { key: string; value: any }, product: LeadProduct | null, firmProfile: any, onUpdate: () => void): void {
    const key = event.key;
    const num = parseFloat(String(event.value || 0)) || 0;
    const revCurrency = product?.target_currency || 'USD';
    const formCurrency = this.costsForm?.currency || revCurrency;
    const rate = Number(this.costsForm?.['manual_fx_rate']) || this.liveExchangeRate || 1;

    this.baseCostValuesSnapshot[key] = (formCurrency === revCurrency || rate <= 0)
      ? num
      : Math.round((num / rate) * 100) / 100;

    this.calculate(product, firmProfile, onUpdate);
    onUpdate();
  }

  onCostCurrencyChange(newCurrency: string, product: LeadProduct | null, firmProfile: any, onUpdate: () => void): void {
    if (!this.costsForm) this.costsForm = {};
    const revCurrency = product?.target_currency || 'USD';
    const formRef = this.costsForm as any;
    this.costsForm.currency = newCurrency;

    if (newCurrency === revCurrency) {
      for (const key of PNL_COST_ITEM_KEYS) {
        formRef[key] = Number(this.baseCostValuesSnapshot[key]) || 0;
      }
      this.isValuesConverted = false;
      this.costsForm['manual_fx_rate'] = undefined;
      this.liveExchangeRate = null;
      if (product) product.manual_fx_rate = undefined;
      this.calculate(product, firmProfile, onUpdate);
      onUpdate();
      this.toast.success(`Restored to base ${revCurrency} values.`);
      return;
    }

    this.api.getLiveExchangeRate(revCurrency).subscribe({
      next: (data) => {
        if (data?.rates?.[newCurrency]) {
          const rate = data.rates[newCurrency];
          this.liveExchangeRate = rate;
          this.costsForm['manual_fx_rate'] = rate;
          if (product) product.manual_fx_rate = rate;

          for (const key of PNL_COST_ITEM_KEYS) {
            const baseVal = Number(this.baseCostValuesSnapshot[key]) || 0;
            formRef[key] = baseVal > 0 ? Math.round(baseVal * rate * 100) / 100 : 0;
          }
          this.isValuesConverted = true;
          this.calculate(product, firmProfile, onUpdate);
          onUpdate();
          this.toast.success(`Currency switched to ${newCurrency} (1 ${revCurrency} = ${rate.toFixed(4)} ${newCurrency})`);
        }
      },
      error: () => {
        this.liveExchangeRate = null;
        this.calculate(product, firmProfile, onUpdate);
        onUpdate();
      }
    });
  }

  fetchLiveRateForForm(product: LeadProduct | null, firmProfile: any, onUpdate: () => void): void {
    const revCurrency = product?.target_currency || 'USD';
    const costCurrency = this.costsForm?.currency || this.dealCosts?.currency || 'USD';
    if (revCurrency === costCurrency) {
      this.liveExchangeRate = null;
      this.calculate(product, firmProfile, onUpdate);
      return;
    }

    this.api.getLiveExchangeRate(revCurrency).subscribe({
      next: (data) => {
        if (data?.rates?.[costCurrency]) {
          this.liveExchangeRate = data.rates[costCurrency];
          if (!this.costsForm['manual_fx_rate']) {
            this.costsForm['manual_fx_rate'] = this.liveExchangeRate;
          }
          this.calculate(product, firmProfile, onUpdate);
          onUpdate();
        }
      },
      error: () => {
        this.liveExchangeRate = null;
        this.calculate(product, firmProfile, onUpdate);
      }
    });
  }

  applyLiveRate(product: LeadProduct | null, firmProfile: any, onUpdate: () => void): void {
    if (!this.liveExchangeRate) return;
    this.costsForm['manual_fx_rate'] = this.liveExchangeRate;
    if (product) product.manual_fx_rate = this.liveExchangeRate;
    this.calculate(product, firmProfile, onUpdate);
    onUpdate();
    this.toast.success(`Live rate applied: 1 ${product?.target_currency || 'USD'} = ${this.liveExchangeRate.toFixed(4)} ${this.costsForm?.currency || 'USD'}`);
  }

  convertAmounts(direction: 'multiply' | 'divide', product: LeadProduct | null, firmProfile: any, onUpdate: () => void): void {
    const rate = Number(this.costsForm['manual_fx_rate']) || this.liveExchangeRate;
    if (!rate || rate <= 0) {
      this.toast.error('No exchange rate available to convert amounts.');
      return;
    }
    const formRef = this.costsForm as any;
    if (direction === 'multiply') {
      if (this.isValuesConverted) {
        this.toast.warning(`Values already converted to ${this.costsForm.currency}.`);
        return;
      }
      for (const key of PNL_COST_ITEM_KEYS) {
        const baseVal = Number(this.baseCostValuesSnapshot[key]) || 0;
        if (baseVal > 0) formRef[key] = Math.round(baseVal * rate * 100) / 100;
      }
      this.isValuesConverted = true;
      this.costsForm['manual_fx_rate'] = rate;
      if (product) product.manual_fx_rate = rate;
    } else {
      for (const key of PNL_COST_ITEM_KEYS) {
        formRef[key] = this.baseCostValuesSnapshot[key] || 0;
      }
      this.isValuesConverted = false;
    }
    this.calculate(product, firmProfile, onUpdate);
    onUpdate();
  }

  resetAmounts(product: LeadProduct | null, firmProfile: any, onUpdate: () => void): void {
    const formRef = this.costsForm as any;
    const revCurrency = product?.target_currency || 'USD';
    const rate = Number(this.costsForm['manual_fx_rate']) || this.liveExchangeRate || 1;
    const dbSource = (this.dealCosts || {}) as any;

    for (const key of PNL_COST_ITEM_KEYS) {
      let val = Number(dbSource[key]) || 0;
      if (val > 1e6 || isNaN(val)) val = 0;
      this.baseCostValuesSnapshot[key] = val;
      formRef[key] = (this.costsForm.currency !== revCurrency && rate > 0)
        ? Math.round(val * rate * 100) / 100
        : val;
    }
    this.calculate(product, firmProfile, onUpdate);
    onUpdate();
    this.toast.success('Cost values reset to saved baseline.');
  }

  onManualFxChange(newRate: any, product: LeadProduct | null, firmProfile: any, onUpdate: () => void): void {
    const rate = parseFloat(String(newRate || 0));
    if (rate > 0) {
      this.costsForm['manual_fx_rate'] = rate;
      if (product) product.manual_fx_rate = rate;
      const formRef = this.costsForm as any;
      for (const key of PNL_COST_ITEM_KEYS) {
        const baseVal = Number(this.baseCostValuesSnapshot[key]) || 0;
        formRef[key] = baseVal > 0 ? Math.round(baseVal * rate * 100) / 100 : 0;
      }
      this.isValuesConverted = true;
    }
    this.calculate(product, firmProfile, onUpdate);
    onUpdate();
  }

  save(product: LeadProduct | null, firmProfile: any, onUpdate: () => void): void {
    if (!product) return;
    this.savingCosts = true;
    const payload: DealCosts = {
      id: this.dealCosts?.id || 0,
      product_id: product.id,
      cost_of_goods: Number(this.costsForm.cost_of_goods) || 0,
      actual_cost_of_goods: Number(this.costsForm.actual_cost_of_goods) || 0,
      freight_cost: Number(this.costsForm.freight_cost) || 0,
      actual_freight_cost: Number(this.costsForm.actual_freight_cost) || 0,
      insurance_cost: Number(this.costsForm.insurance_cost) || 0,
      actual_insurance_cost: Number(this.costsForm.actual_insurance_cost) || 0,
      inspection_fees: Number(this.costsForm.inspection_fees) || 0,
      actual_inspection_fees: Number(this.costsForm.actual_inspection_fees) || 0,
      customs_fees: Number(this.costsForm.customs_fees) || 0,
      actual_customs_fees: Number(this.costsForm.actual_customs_fees) || 0,
      bank_charges: Number(this.costsForm.bank_charges) || 0,
      actual_bank_charges: Number(this.costsForm.actual_bank_charges) || 0,
      other_costs: Number(this.costsForm.other_costs) || 0,
      actual_other_costs: Number(this.costsForm.actual_other_costs) || 0,
      other_costs_description: this.costsForm.other_costs_description || '',
      currency: this.costsForm.currency || 'USD'
    };

    this.api.updateDealCosts(product.id, payload).subscribe({
      next: (savedCosts) => {
        const rawFx = this.costsForm['manual_fx_rate'];
        const newFx = (rawFx !== undefined && rawFx !== null && String(rawFx) !== '') ? Number(rawFx) : null;
        const oldFx = product.manual_fx_rate || null;
        if (newFx !== oldFx) {
          this.api.updateLeadProduct(product.id, { ...product, manual_fx_rate: newFx }).subscribe({
            next: () => {
              product.manual_fx_rate = newFx === null ? undefined : newFx;
              this.finishSave(savedCosts, product, firmProfile, onUpdate);
            },
            error: () => this.finishSave(savedCosts, product, firmProfile, onUpdate)
          });
        } else {
          this.finishSave(savedCosts, product, firmProfile, onUpdate);
        }
      },
      error: (err) => {
        this.savingCosts = false;
        if (err?.status === 403) {
          this.costsRestricted = true;
          this.editingCosts = false;
          this.toast.error('Cost data is restricted by firm policy.');
          onUpdate();
          return;
        }
        this.toast.error('Changes not saved — check your connection');
        onUpdate();
      }
    });
  }

  private finishSave(savedCosts: DealCosts, product: LeadProduct, firmProfile: any, onUpdate: () => void): void {
    this.zone.run(() => {
      this.dealCosts = savedCosts;
      this.calculate(product, firmProfile, onUpdate);
      this.savingCosts = false;
      this.editingCosts = false;
      onUpdate();
      this.toast.success('Costs saved — margin updated.');
    });
  }
}
