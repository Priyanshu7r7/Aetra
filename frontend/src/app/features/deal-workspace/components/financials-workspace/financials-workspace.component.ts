import { Component, EventEmitter, Input, OnChanges, Output, SimpleChanges, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { PnlAccordionComponent } from '../pnl-accordion/pnl-accordion.component';
import { TariffLookupService, TariffBenefitResult } from '../../../../core/services/tariff-lookup.service';

@Component({
  selector: 'app-financials-workspace',
  standalone: true,
  imports: [CommonModule, FormsModule, PnlAccordionComponent],
  template: `
    <div class="fin-wrap" *ngIf="product">
      <app-pnl-accordion
        [isExpanded]="true"
        [dealCosts]="dealCosts"
        [estimatedRevenue]="estimatedRevenue"
        [totalCosts]="totalCosts"
        [actualTotalCosts]="actualTotalCosts"
        [forecastTotalCosts]="forecastTotalCosts"
        [grossProfit]="grossProfit"
        [actualGrossProfit]="actualGrossProfit"
        [forecastGrossProfit]="forecastGrossProfit"
        [marginPercentage]="marginPercentage"
        [actualMarginPercentage]="actualMarginPercentage"
        [forecastMarginPercentage]="forecastMarginPercentage"
        [liveMarginPercentage]="liveMarginPercentage"
        [hasActualCosts]="hasActualCosts"
        [showMarginAlert]="showMarginAlert"
        [liveExchangeRate]="liveExchangeRate"
        [editingCosts]="editingCosts"
        [savingCosts]="savingCosts"
        [costsForm]="costsForm"
        [costCurrencies]="costCurrencies"
        [isValuesConverted]="isValuesConverted"
        [product]="product"
        (toggleEdit)="toggleEdit.emit()"
        (save)="save.emit()"
        (useLiveRate)="useLiveRate.emit()"
        (convertCostAmounts)="convertCostAmounts.emit($event)"
        (resetCostAmounts)="resetCostAmounts.emit()"
        (manualFxChange)="manualFxChange.emit($event)"
        (costItemChange)="costItemChange.emit($event)"
        (currencyChange)="currencyChange.emit($event)">
      </app-pnl-accordion>

      <!-- India RoDTEP Export Incentive Lookup (official Appendix 4R DB, $0 cost, zero AI) -->
      <section class="rodtep-card" *ngIf="isIndiaOrigin">
        <div class="rodtep-head">
          <div>
            <h3 class="rodtep-title">
              India RoDTEP Export Rebate Estimator
              <span class="rodtep-badge">Appendix 4R · Official DB</span>
            </h3>
            <p class="rodtep-sub">
              Check indicative export-duty rebate using the notified Indian RoDTEP schedule (10,642 HS entries). Does not modify your P&amp;L automatically.
            </p>
          </div>
          <button type="button" class="rodtep-btn" (click)="checkRodtep()" [disabled]="rodtepLoading">
            {{ rodtepLoading ? 'Checking…' : 'Check RoDTEP Rebate' }}
          </button>
        </div>

        <div class="rodtep-inputs">
          <label class="rodtep-field">
            <span>HS Code (4–8 digits)</span>
            <input type="text" [(ngModel)]="rodtepHs" placeholder="e.g. 10063020" />
          </label>
          <label class="rodtep-field">
            <span>Quantity</span>
            <input type="number" min="0" step="any" [(ngModel)]="rodtepQty" />
          </label>
          <label class="rodtep-field">
            <span>Unit</span>
            <input type="text" [(ngModel)]="rodtepUnit" placeholder="KGS / MT / UNT" />
          </label>
          <label class="rodtep-field">
            <span>FOB Value ({{ dealCurrency }})</span>
            <input type="number" min="0" step="any" [(ngModel)]="rodtepFob" />
          </label>
          <label class="rodtep-field" *ngIf="dealCurrency !== 'INR'">
            <span>INR per 1 {{ dealCurrency }}</span>
            <input type="number" min="0" step="any" [(ngModel)]="rodtepFx" placeholder="e.g. 84" />
          </label>
        </div>

        <div class="rodtep-error" *ngIf="rodtepError">{{ rodtepError }}</div>

        <div class="rodtep-result" *ngIf="rodtepResult as r">
          <div class="rodtep-metrics">
            <div class="rodtep-metric">
              <span class="rodtep-metric-label">Notified Rate</span>
              <strong class="rodtep-metric-val">{{ r.rate_label }}</strong>
              <span class="rodtep-chip" [class.exact]="r.match_level === 'EXACT_8_DIGIT'" [class.partial]="r.match_level === 'SUBHEADING_6_DIGIT' || r.match_level === 'HEADING_4_DIGIT'">
                {{ formatMatchLevel(r.match_level) }}
              </span>
            </div>
            <div class="rodtep-metric">
              <span class="rodtep-metric-label">Cap per Unit</span>
              <strong class="rodtep-metric-val">{{ r.cap_label || 'No Cap' }}</strong>
              <span class="rodtep-chip warn" *ngIf="r.cap_applied">Cap Applied</span>
            </div>
            <div class="rodtep-metric">
              <span class="rodtep-metric-label">Estimated Rebate (INR)</span>
              <strong class="rodtep-metric-val rebate">₹ {{ r.benefit_local | number:'1.2-2' }}</strong>
              <span class="rodtep-sub-amt" *ngIf="dealCurrency !== 'INR' && r.benefit_fc > 0">
                ≈ {{ dealCurrency }} {{ r.benefit_fc | number:'1.2-2' }}
              </span>
            </div>
          </div>

          <div class="rodtep-warn" *ngIf="r.unit_mismatch">
            Unit mismatch detected — verify your shipment quantity in <strong>{{ r.statutory_uqc }}</strong> before relying on cap/fixed-rate math.
          </div>
          <div class="rodtep-warn" *ngIf="r.match_level === 'SUBHEADING_6_DIGIT' || r.match_level === 'HEADING_4_DIGIT'">
            Matched by {{ r.match_level === 'SUBHEADING_6_DIGIT' ? '6-digit subheading' : '4-digit heading' }} ({{ r.hsn_code }}). Enter your exact 8-digit Indian HS code to confirm.
          </div>
          <p class="rodtep-note">
            <strong>{{ r.status_note }}</strong>
            <span *ngIf="r.description"> — {{ r.description }}</span>
          </p>
          <p class="rodtep-disclaimer">
            <span *ngIf="r.notification">{{ r.notification }} · </span>
            Indicative Appendix 4R estimate only — confirm final RoDTEP eligibility on ICEGATE Shipping Bill.
          </p>
        </div>
      </section>
    </div>
  `,
  styles: [`
    .fin-wrap ::ng-deep .accordion-chevron { display: none; }
    .rodtep-card {
      margin-top: 1.25rem;
      background: var(--revoxim-bg-inset, var(--bg-card));
      border: 1px solid var(--revoxim-border, var(--border-default));
      border-radius: 12px;
      padding: 1.25rem 1.5rem;
    }
    .rodtep-head {
      display: flex;
      justify-content: space-between;
      align-items: flex-start;
      gap: 1rem;
      flex-wrap: wrap;
      margin-bottom: 1rem;
    }
    .rodtep-title {
      margin: 0 0 0.25rem 0;
      font-size: 1rem;
      font-weight: 700;
      color: var(--revoxim-text-primary, var(--text-primary));
      display: flex;
      align-items: center;
      gap: 0.5rem;
      flex-wrap: wrap;
    }
    .rodtep-badge {
      font-size: 0.7rem;
      font-weight: 600;
      padding: 2px 8px;
      border-radius: 999px;
      background: rgba(16, 185, 129, 0.14);
      color: #10b981;
      border: 1px solid rgba(16, 185, 129, 0.3);
    }
    .rodtep-sub {
      margin: 0;
      font-size: 0.82rem;
      color: var(--revoxim-text-tertiary, var(--text-secondary));
    }
    .rodtep-btn {
      background: #2563eb;
      color: #fff;
      border: none;
      border-radius: 8px;
      padding: 0.55rem 1rem;
      font-size: 0.82rem;
      font-weight: 600;
      cursor: pointer;
      white-space: nowrap;
    }
    .rodtep-btn:hover:not(:disabled) { background: #1d4ed8; }
    .rodtep-btn:disabled { opacity: 0.6; cursor: not-allowed; }
    .rodtep-inputs {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
      gap: 0.75rem;
      margin-bottom: 0.75rem;
    }
    .rodtep-field {
      display: flex;
      flex-direction: column;
      gap: 0.25rem;
      font-size: 0.72rem;
      font-weight: 600;
      color: var(--revoxim-text-secondary, var(--text-secondary));
    }
    .rodtep-field input {
      background: var(--revoxim-bg-card, var(--bg-card));
      border: 1px solid var(--revoxim-border, var(--border-default));
      border-radius: 6px;
      padding: 0.45rem 0.6rem;
      font-size: 0.85rem;
      color: var(--revoxim-text-primary, var(--text-primary));
    }
    .rodtep-error {
      margin-top: 0.5rem;
      padding: 0.55rem 0.75rem;
      border-radius: 6px;
      font-size: 0.8rem;
      color: #dc2626;
      background: rgba(239, 68, 68, 0.1);
      border: 1px solid rgba(239, 68, 68, 0.25);
    }
    .rodtep-result {
      margin-top: 0.9rem;
      padding-top: 0.9rem;
      border-top: 1px solid var(--revoxim-border, var(--border-default));
    }
    .rodtep-metrics {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
      gap: 0.75rem;
      margin-bottom: 0.75rem;
    }
    .rodtep-metric {
      background: var(--revoxim-bg-card, var(--bg-card));
      border: 1px solid var(--revoxim-border, var(--border-default));
      border-radius: 8px;
      padding: 0.7rem 0.9rem;
      display: flex;
      flex-direction: column;
      gap: 0.2rem;
    }
    .rodtep-metric-label {
      font-size: 0.7rem;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      color: var(--revoxim-text-tertiary, var(--text-secondary));
    }
    .rodtep-metric-val {
      font-size: 1.15rem;
      color: var(--revoxim-text-primary, var(--text-primary));
      font-family: monospace;
    }
    .rodtep-metric-val.rebate { color: #10b981; }
    .rodtep-sub-amt {
      font-size: 0.76rem;
      color: var(--revoxim-text-secondary, var(--text-secondary));
      font-family: monospace;
    }
    .rodtep-chip {
      align-self: flex-start;
      font-size: 0.68rem;
      font-weight: 600;
      padding: 1px 6px;
      border-radius: 4px;
      background: rgba(148, 163, 184, 0.16);
      color: var(--revoxim-text-secondary, var(--text-secondary));
    }
    .rodtep-chip.exact { background: rgba(16, 185, 129, 0.15); color: #10b981; }
    .rodtep-chip.partial, .rodtep-chip.warn { background: rgba(245, 158, 11, 0.16); color: #d97706; }
    .rodtep-warn {
      margin-bottom: 0.5rem;
      padding: 0.5rem 0.75rem;
      border-radius: 6px;
      font-size: 0.78rem;
      color: #b45309;
      background: rgba(245, 158, 11, 0.12);
      border: 1px solid rgba(245, 158, 11, 0.3);
    }
    .rodtep-note {
      margin: 0.35rem 0;
      font-size: 0.8rem;
      color: var(--revoxim-text-secondary, var(--text-secondary));
    }
    .rodtep-disclaimer {
      margin: 0.25rem 0 0 0;
      font-size: 0.74rem;
      color: var(--revoxim-text-tertiary, var(--text-tertiary));
    }
  `]
})
export class FinancialsWorkspaceComponent implements OnChanges {
  @Input() product: any;
  @Input() originCountry: string = '';
  @Input() dealCosts: any;
  @Input() estimatedRevenue: number | null = null;
  @Input() totalCosts = 0;
  @Input() actualTotalCosts = 0;
  @Input() forecastTotalCosts = 0;
  @Input() grossProfit = 0;
  @Input() actualGrossProfit = 0;
  @Input() forecastGrossProfit = 0;
  @Input() marginPercentage = 0;
  @Input() actualMarginPercentage = 0;
  @Input() forecastMarginPercentage = 0;
  @Input() liveMarginPercentage: number | null = null;
  @Input() hasActualCosts = false;
  @Input() showMarginAlert = false;
  @Input() liveExchangeRate: number | null = null;
  @Input() editingCosts = false;
  @Input() savingCosts = false;
  @Input() costsForm: any = {};
  @Input() costCurrencies: string[] = [];
  @Input() isValuesConverted = false;

  @Output() toggleEdit = new EventEmitter<void>();
  @Output() save = new EventEmitter<void>();
  @Output() useLiveRate = new EventEmitter<void>();
  @Output() convertCostAmounts = new EventEmitter<'multiply' | 'divide'>();
  @Output() resetCostAmounts = new EventEmitter<void>();
  @Output() manualFxChange = new EventEmitter<any>();
  @Output() costItemChange = new EventEmitter<{ key: string; value: any }>();
  @Output() currencyChange = new EventEmitter<string>();

  rodtepHs = '';
  rodtepQty = 0;
  rodtepUnit = 'KGS';
  rodtepFob = 0;
  rodtepFx: number | null = null;
  rodtepLoading = false;
  rodtepError = '';
  rodtepResult: TariffBenefitResult | null = null;

  constructor(private tariffLookup: TariffLookupService, private cdr: ChangeDetectorRef) {}

  get dealCurrency(): string {
    return (this.product?.target_currency || 'USD').toUpperCase();
  }

  get isIndiaOrigin(): boolean {
    const raw = (this.originCountry || this.product?.dispatch_country || '').trim().toUpperCase();
    return raw === 'IN' || raw === 'IND' || raw === 'INDIA';
  }

  ngOnChanges(changes: SimpleChanges) {
    if (changes['product'] || changes['estimatedRevenue'] || changes['liveExchangeRate']) {
      if (this.product) {
        if (!this.rodtepHs || changes['product']) {
          this.rodtepHs = (this.product.hs_code || '').toString().replace(/\D/g, '');
          this.rodtepQty = Number(this.product.estimated_qty || 0);
          this.rodtepUnit = (this.product.estimated_qty_unit || 'KGS').toString();
          this.rodtepResult = null;
          this.rodtepError = '';
        }
        if (this.estimatedRevenue !== null && !isNaN(this.estimatedRevenue)) {
          this.rodtepFob = Math.round(this.estimatedRevenue * 100) / 100;
        }
        if (this.dealCurrency === 'INR') {
          this.rodtepFx = 1;
        } else if (!this.rodtepFx && this.dealCosts?.currency === 'INR' && this.liveExchangeRate && this.liveExchangeRate > 0) {
          this.rodtepFx = Math.round(this.liveExchangeRate * 100) / 100;
        }
      }
    }
  }

  checkRodtep() {
    this.rodtepError = '';
    this.rodtepResult = null;
    const hs = (this.rodtepHs || '').replace(/\D/g, '');
    if (hs.length < 4 || hs.length > 10) {
      this.rodtepError = 'Enter a valid 4 to 8 digit HS code.';
      return;
    }
    const fx = this.dealCurrency === 'INR' ? 1 : Number(this.rodtepFx || 0);
    if (!Number.isFinite(fx) || fx <= 0) {
      this.rodtepError = `Enter the INR per 1 ${this.dealCurrency} exchange rate so the rebate calculates accurately.`;
      return;
    }
    const qty = Number(this.rodtepQty || 0);
    const fob = Number(this.rodtepFob || 0);
    if (!Number.isFinite(qty) || qty < 0 || !Number.isFinite(fob) || fob < 0) {
      this.rodtepError = 'Quantity and FOB value must be non-negative numbers.';
      return;
    }

    this.rodtepLoading = true;
    this.cdr.detectChanges();
    this.tariffLookup.lookupRoDTEP({
      hs_code: hs,
      qty,
      qty_unit: this.rodtepUnit || 'KGS',
      fob_local: fob * fx,
      fx_rate: fx,
      country: 'IN',
      scheme: 'RODTEP',
    }).subscribe({
      next: (res) => {
        this.rodtepResult = res;
        this.rodtepLoading = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        this.rodtepError = err?.error?.error || 'Could not look up RoDTEP rate.';
        this.rodtepLoading = false;
        this.cdr.detectChanges();
      }
    });
  }

  formatMatchLevel(level: string): string {
    switch (level) {
      case 'EXACT_8_DIGIT': return 'Exact 8-digit';
      case 'SUBHEADING_6_DIGIT': return '6-digit match';
      case 'HEADING_4_DIGIT': return '4-digit match';
      case 'FIRM_OVERRIDE': return 'Firm Override';
      default: return 'Not Found';
    }
  }
}
