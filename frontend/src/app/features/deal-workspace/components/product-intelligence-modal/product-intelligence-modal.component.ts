import { Component, Input, Output, EventEmitter, OnInit, OnDestroy, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { HttpClient, HttpHeaders } from '@angular/common/http';

export interface ProductIntelligence {
  id: number;
  product_id: number;
  product_name: string;
  hs_code: string;
  origin_country: string;
  destination_country: string;
  import_duty_percent: number;
  vat_percent: number;
  anti_dumping_duty: number;
  export_taxes: number;
  prohibited_status: string;
  free_trade_agreements: { agreement_name: string; duty_percent: number }[];
  non_tariff_barriers: string[];
  workflow_steps: string[];
  identified_components: string[];
  required_certificates: string[];
  clearing_agencies: string[];
  summary: string;
}

@Component({
  selector: 'app-product-intelligence-modal',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './product-intelligence-modal.component.html',
  styleUrls: ['./product-intelligence-modal.component.css']
})
export class ProductIntelligenceModalComponent implements OnInit, OnDestroy {
  @Input() productId!: number;
  @Input() productName: string = '';
  @Output() close = new EventEmitter<void>();

  intelligence: ProductIntelligence | null = null;
  isLoading = true;
  error = '';

  // Loading animation steps
  loadingSteps = [
    'Identifying product HS Code...',
    'Querying WTO tariff database...',
    'Scanning Serper for live duty rates...',
    'Running Gemini AI component analysis...',
    'Detecting hidden compliance triggers...',
    'Building your Intelligence Vault...'
  ];
  currentStep = 0;
  private stepInterval: any;
  private timeoutId: any;

  constructor(private http: HttpClient, private cdr: ChangeDetectorRef) {}

  ngOnInit() {
    this.startLoadingAnimation();
    this.fetchIntelligence();
  }

  ngOnDestroy() {
    this.clearTimers();
  }

  private clearTimers() {
    if (this.stepInterval) clearInterval(this.stepInterval);
    if (this.timeoutId) clearTimeout(this.timeoutId);
  }

  private startLoadingAnimation() {
    this.currentStep = 0;
    this.stepInterval = setInterval(() => {
      if (this.currentStep < this.loadingSteps.length - 1) {
        this.currentStep++;
        this.cdr.detectChanges();
      }
    }, 5000); // Advance step every 5 seconds

    // Hard timeout after 90 seconds
    this.timeoutId = setTimeout(() => {
      if (this.isLoading) {
        this.isLoading = false;
        this.error = 'The AI analysis timed out (90s). The Gemini API may be rate limited. Please retry in 60 seconds.';
        this.cdr.detectChanges();
      }
    }, 90000);
  }

  private getHeaders(): { headers: HttpHeaders } {
    const token = localStorage.getItem('revoxim_auth_token') || '';
    return { headers: new HttpHeaders({ 'Authorization': `Bearer ${token}` }) };
  }

  fetchIntelligence() {
    this.isLoading = true;
    this.error = '';
    this.currentStep = 0;
    this.clearTimers();
    this.startLoadingAnimation();

    this.http.get<ProductIntelligence>(
      `http://localhost:8080/api/products/${this.productId}/intelligence`,
      this.getHeaders()
    ).subscribe({
        next: (res) => {
          this.clearTimers();
          this.intelligence = res;
          this.isLoading = false;
          this.cdr.detectChanges();
        },
        error: (err) => {
          this.clearTimers();
          console.error('Failed to fetch product intelligence', err);
          if (err.status === 400) {
            this.error = 'This product is missing Origin or Destination Country. Please set them in the shipment details first.';
          } else if (err.status === 401) {
            this.error = 'Session expired. Please refresh the page and log in again.';
          } else if (err.status === 500) {
            const msg = err.error?.error || '';
            if (msg.toLowerCase().includes('rate limit') || msg.includes('429') || msg.toLowerCase().includes('exhausted')) {
              this.error = 'All Gemini AI keys are temporarily rate-limited. Please wait 60 seconds and retry.';
            } else {
              this.error = msg || 'The AI analysis engine encountered an error. Please retry.';
            }
          } else {
            this.error = 'Failed to connect to the backend. Is the server running?';
          }
          this.isLoading = false;
          this.cdr.detectChanges();
        }
      });
  }
}
