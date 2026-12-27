import { Component, EventEmitter, Input, Output, OnChanges, SimpleChanges } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';

@Component({
  selector: 'app-phase-payment-controls',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './phase-payment-controls.component.html',
  styleUrls: ['./phase-payment-controls.component.css']
})
export class PhasePaymentControlsComponent implements OnChanges {
  @Input() viewingStageId = 1;
  @Input() product: any;
  @Input() totalDealValue = 0;
  @Input() canEditPaymentTerms = true;
  @Input() isSettingPayment = false;
  @Input() showPaymentConfirm = false;
  @Input() hasBalanceReceipt = false;

  @Output() selectPaymentMethod = new EventEmitter<string>();
  @Output() applyCustomDeposit = new EventEmitter<number>();
  @Output() openCollectingBank = new EventEmitter<void>();
  @Output() confirmBalancePaid = new EventEmitter<void>();
  @Output() authorizeTelex = new EventEmitter<void>();
  @Output() confirmFinalPayment = new EventEmitter<void>();
  @Output() cancelFinalPayment = new EventEmitter<void>();

  customDepositPercent = 100;

  readonly paymentOptions = [
    { value: 'TT Advance', label: 'TT Advance', tag: 'Wire Transfer', desc: 'Buyer wires 100% or Split Advance + Balance against B/L' },
    { value: 'Letter of Credit', label: 'Letter of Credit', tag: 'UCP 600 Bank Guarantee', desc: 'Irrevocable bank undertaking via SWIFT MT700' },
    { value: 'DP', label: 'DP (At Sight)', tag: 'ICC URC 522', desc: 'Bank releases shipping documents against immediate payment' },
    { value: 'DA', label: 'DA (Usance Credit)', tag: 'ICC URC 522', desc: 'Buyer accepts term draft (e.g. 60 days) to release documents' },
    { value: 'Open Account', label: 'Open Account', tag: 'Net 30 / 60 Terms', desc: 'Direct shipment on credit terms with wire settlement on maturity' }
  ];

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['product'] && this.product) {
      this.customDepositPercent = this.product.payment_deposit_percent ?? 100;
    }
  }

  get activePipelineStage(): number {
    return this.product?.pipeline_stage || 1;
  }

  get isSplitTtDeal(): boolean {
    return this.product?.payment_method === 'TT Advance' && (this.product?.payment_deposit_percent ?? 100) < 100;
  }

  get isFullAdvanceTt(): boolean {
    return this.product?.payment_method === 'TT Advance' && (this.product?.payment_deposit_percent ?? 100) >= 100;
  }

  setPreset(val: number): void {
    if (!this.canEditPaymentTerms) return;
    this.customDepositPercent = Math.min(100, Math.max(0, val));
  }

  stepDeposit(delta: number): void {
    if (!this.canEditPaymentTerms) return;
    this.customDepositPercent = Math.min(100, Math.max(0, (Number(this.customDepositPercent) || 0) + delta));
  }

  onSliderInput(event: Event): void {
    if (!this.canEditPaymentTerms) return;
    const val = parseInt((event.target as HTMLInputElement).value, 10);
    if (!isNaN(val)) this.customDepositPercent = Math.min(100, Math.max(0, val));
  }

  onNumberInput(event: Event): void {
    if (!this.canEditPaymentTerms) return;
    const raw = (event.target as HTMLInputElement).value;
    if (raw === '') return;
    const val = parseInt(raw, 10);
    if (!isNaN(val)) this.customDepositPercent = Math.min(100, Math.max(0, val));
  }

  onNumberBlur(event: Event): void {
    const input = event.target as HTMLInputElement;
    const parsed = parseInt(input.value, 10);
    const valid = isNaN(parsed)
      ? (this.product?.payment_deposit_percent ?? 100)
      : Math.min(100, Math.max(0, parsed));
    this.customDepositPercent = valid;
    input.value = String(valid);
  }

  resetSplit(): void {
    this.customDepositPercent = this.product?.payment_deposit_percent ?? 100;
  }

  commitSplit(): void {
    if (!this.canEditPaymentTerms || this.isSettingPayment) return;
    if (this.customDepositPercent === (this.product?.payment_deposit_percent ?? 100)) return;
    this.applyCustomDeposit.emit(this.customDepositPercent);
  }
}
