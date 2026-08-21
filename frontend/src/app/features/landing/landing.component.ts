import { Component, OnInit, Inject, PLATFORM_ID } from '@angular/core';
import { CommonModule, isPlatformBrowser } from '@angular/common';
import { RouterModule, Router } from '@angular/router';
import { AuthService } from '../../core/services/auth.service';

@Component({
  selector: 'app-landing',
  standalone: true,
  imports: [CommonModule, RouterModule],
  templateUrl: './landing.component.html',
  styleUrls: ['./landing.component.css']
})
export class LandingComponent implements OnInit {
  
  openFaqIndex: number | null = null;
  
  faqs = [
    {
      q: 'Do I need to understand export documents to use Revoxim?',
      a: 'No. Revoxim guides you through each step in the correct order with plain-English explanations. Every field has a built-in tooltip explaining what it means and why it matters. Thousands of first-time exporters have used it without any prior training.'
    },
    {
      q: 'Does Revoxim work for exporters outside India?',
      a: 'Yes. Revoxim supports exporters from 195 countries. When you set up your firm profile, the system automatically shows the correct tax ID fields for your country — IEC for India, EIN for USA, VAT and EORI for UK, TRN for UAE, and the correct identifier for every other country.'
    },
    {
      q: 'What trade documents does Revoxim generate?',
      a: 'Proforma Invoice, Quotation, Sales Contract, Packing List, Shipping Instructions, Commercial Invoice, Certificate of Origin, Bill of Exchange, Bank Cover Letter, and application helpers for Pre-Shipment Inspection, Phytosanitary Certificate, Fumigation Certificate, and Insurance Certificate — 27 documents in total.'
    },
    {
      q: 'Is my data secure and private?',
      a: 'Yes. Every firm\'s data is completely isolated. No other firm can see your deals, your buyers, or your documents. All data is stored securely with encryption at rest and in transit.'
    },
    {
      q: 'Can I cancel anytime?',
      a: 'Yes. There are no long-term contracts. You can upgrade, downgrade, or cancel your subscription from your billing settings at any time with immediate effect.'
    }
  ];

  constructor(
    private authService: AuthService,
    private router: Router,
    @Inject(PLATFORM_ID) private platformId: Object
  ) {}

  ngOnInit(): void {
    if (isPlatformBrowser(this.platformId)) {
      if (this.authService.isLoggedIn()) {
        this.router.navigate(['/redirect']);
      }
    }
  }

  toggleFaq(index: number): void {
    this.openFaqIndex = this.openFaqIndex === index ? null : index;
  }

  scrollToHowItWorks(): void {
    if (isPlatformBrowser(this.platformId)) {
      const el = document.getElementById('how-it-works');
      if (el) {
        el.scrollIntoView({ behavior: 'smooth' });
      }
    }
  }
}
