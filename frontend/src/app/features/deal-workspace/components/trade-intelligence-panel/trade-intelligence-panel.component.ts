import { Component, EventEmitter, Input, OnChanges, OnInit, Output, SimpleChanges, computed, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { FormsModule } from '@angular/forms';
import { ApiService } from '../../../../core/services/api.service';
import { AuthService } from '../../../../core/services/auth.service';
import {
  FTADetail,
  MarketIntelligence,
  NTMAlert,
  TradeIntelligenceResult,
  TradeIntelligenceService,
  applyShipmentValueToResult,
  normalizeTradeIntelKey
} from '../../../../core/services/trade-intelligence.service';

export type { FTADetail, NTMAlert, MarketIntelligence, TradeIntelligenceResult };

@Component({
  selector: 'app-trade-intelligence-panel',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="ti2-wrap">

      <!-- EMPTY / INITIAL STATE (before first run) -->
      <div class="ti2-banner" *ngIf="!result">
        <div class="ti2-banner-top">
          <div class="ti2-banner-left">
            <div class="ti2-title-row">
              <h2 class="ti2-banner-title">Trade Intelligence &amp; Tariffs</h2>
              <span class="ti2-pill blue" *ngIf="!loading && !hydrating && !error">Official Live + WITS</span>
            </div>
            <p class="ti2-banner-sub" *ngIf="!canRun">Add HS Code, Origin &amp; Destination countries, and Shipment Value to enable Trade Intelligence.</p>
            <p class="ti2-banner-sub" *ngIf="canRun && !loading && !hydrating && !error">Checks official government tariff APIs, WTO bans/notices, and UN Comtrade market stats.</p>
          </div>
          <button type="button" class="ti2-btn primary" (click)="runAnalysis($event, false)" [disabled]="loading || hydrating || !canRun">
            <span *ngIf="!loading && !hydrating">Analyse</span>
            <span *ngIf="loading || hydrating" class="ti2-spinner"></span>
          </button>
        </div>
        <div class="ti2-inline-alert bad" *ngIf="error">{{ error }}</div>
        <div class="ti2-loading" *ngIf="hydrating && !loading">
          <span class="ti2-spinner"></span>
          <span>Checking saved Trade Intelligence cache…</span>
        </div>
        <div class="ti2-loading" *ngIf="loading">
          <span class="ti2-spinner"></span>
          <span>Checking official live customs APIs (UK HMRC / USITC / Canada CBSA), WTO &amp; UN Comtrade…</span>
        </div>
      </div>

      <!-- LOADED STATE: FULL-WIDTH EXECUTIVE BANNER + BALANCED 2-COLUMN BODY -->
      <ng-container *ngIf="result">
        <div class="ti2-inline-alert bad" *ngIf="error">{{ error }}</div>

        <!-- 1. FULL-WIDTH EXECUTIVE TARIFF BANNER -->
        <section class="ti2-banner" [class.has-benefit]="!!(result.fta && result.fta.has_benefit)">
          <div class="ti2-banner-top">
            <div class="ti2-banner-left">
              <div class="ti2-title-row">
                <h2 class="ti2-banner-title">{{ result.fta?.name || 'Tariff & FTA Overview' }}</h2>
                <span class="ti2-code-pill" *ngIf="result.fta?.national_hs_code">HS {{ result.fta?.national_hs_code }}</span>
                <span class="ti2-pill ok" *ngIf="fetchedLabel && !loading">{{ fetchedLabel }}</span>
                <span class="ti2-pill" *ngIf="rateSourceBadge"
                      [class.ok]="rateSourceBadge.tone === 'live'"
                      [class.warn]="rateSourceBadge.tone === 'fallback'"
                      [class.muted]="rateSourceBadge.tone === 'unavailable'">
                  {{ rateSourceBadge.label }}
                </span>
              </div>
              <p class="ti2-banner-sub">
                {{ originISO }} → {{ destISO }}
                <ng-container *ngIf="shipmentValue > 0"> · Declared value {{ formatCurrency(shipmentValue, result.fta?.currency || currency) }}</ng-container>
                <ng-container *ngIf="result.fta?.has_benefit"> · <strong class="ti2-save-inline">Save {{ formatCurrency(result.fta?.duty_saved || 0, result.fta?.currency || currency) }} with FTA</strong></ng-container>
              </p>
            </div>
            <button type="button" class="ti2-btn ghost" (click)="runAnalysis($event, true)" [disabled]="loading">
              <span *ngIf="!loading">↻ Refresh</span>
              <span *ngIf="loading" class="ti2-spinner"></span>
            </button>
          </div>

          <!-- 4 Borderless KPI Metrics -->
          <div class="ti2-metrics">
            <div class="ti2-metric">
              <span class="ti2-metric-lbl">Standard (MFN)</span>
              <strong [class.crossed]="!!(result.fta && result.fta.has_benefit)">{{ hasUsableTariffRates ? displayMfnRate : '—' }}</strong>
              <small *ngIf="isNonAdValoremMfn">{{ result.fta?.duty_kind | uppercase }} duty</small>
              <small *ngIf="!isNonAdValoremMfn && hasUsableTariffRates">Base import duty</small>
              <small *ngIf="!hasUsableTariffRates">Unavailable</small>
            </div>

            <div class="ti2-metric">
              <span class="ti2-metric-lbl">FTA / Pref. Rate</span>
              <strong [class.ok]="hasVerifiedFtaRate" [class.muted]="!hasVerifiedFtaRate">
                {{ hasVerifiedFtaRate ? displayFtaRate : 'N/A' }}
              </strong>
              <small *ngIf="result.fta?.program_matched">{{ result.fta?.program_matched }}</small>
              <small *ngIf="!result.fta?.program_matched">{{ hasVerifiedFtaRate ? 'Preferential rate' : 'Confirm w/ broker' }}</small>
            </div>

            <div class="ti2-metric">
              <span class="ti2-metric-lbl">VAT / GST</span>
              <strong>
                {{ (result.fta?.vat_rate !== null && result.fta?.vat_rate !== undefined)
                  ? (result.fta!.vat_rate!.toFixed(result.fta!.vat_rate! % 1 === 0 ? 0 : 1) + '%')
                  : '—' }}
              </strong>
              <small [title]="result.fta?.vat_note || ''">
                {{ result.fta?.vat_source === 'simplyduty_api'
                  ? 'SimplyDuty'
                  : (result.fta?.vat_name ? (result.fta?.vat_name + ' Std' + (result.fta?.vat_year ? ' · ' + result.fta?.vat_year : '')) : 'Not checked') }}
              </small>
            </div>

            <div class="ti2-metric">
              <span class="ti2-metric-lbl">Market Size{{ result.market_intelligence?.data_year ? ' (' + result.market_intelligence?.data_year + ')' : '' }}</span>
              <strong>
                {{ (result.market_intelligence && result.market_intelligence.total_imports_usd > 0)
                  ? formatLargeNumber(result.market_intelligence.total_imports_usd)
                  : '—' }}
              </strong>
              <small *ngIf="result.market_intelligence && result.market_intelligence.yoy_growth_pct !== 0"
                     [class.ok]="result.market_intelligence.yoy_growth_pct > 0">
                {{ result.market_intelligence.yoy_growth_pct > 0 ? '+' : '' }}{{ result.market_intelligence.yoy_growth_pct.toFixed(1) }}% YoY
              </small>
              <small *ngIf="!result.market_intelligence || result.market_intelligence.yoy_growth_pct === 0">
                {{ result.market_intelligence?.source === 'un_comtrade_live' ? 'UN Comtrade' : 'Estimate' }}
              </small>
            </div>
          </div>
        </section>

        <!-- 2. BALANCED 2-COLUMN BODY -->
        <div class="ti2-grid">

          <!-- LEFT COLUMN: Unified Non-Tariff Measures (Hairline Rows, NO pink box wall!) -->
          <section class="ti2-card ti2-ntm-card">
            <div class="ti2-card-head">
              <div>
                <h3 class="ti2-card-title">Non-Tariff Measures ({{ ntmCount }})</h3>
                <p class="ti2-card-sub">Official WTO records appear first; AI guidance is separated below.</p>
              </div>
              <span class="ti2-pill muted" *ngIf="hasNtmAlerts">{{ ntmSummaryLabel }}</span>
            </div>

            <div class="ti2-empty" *ngIf="!hasNtmAlerts">No NTM barriers found for this product.</div>

            <!-- Group 1: Official WTO QR & ePing -->
            <div class="ti2-group" *ngIf="officialNtmAlerts.length > 0">
              <div class="ti2-group-label">Official WTO Rules &amp; Notices ({{ officialNtmAlerts.length }})</div>

              <div class="ti2-ntm-row"
                   *ngFor="let alert of officialNtmAlerts"
                   [class.is-qr]="alert.source === 'wto_qr'">
                <div class="ti2-ntm-top">
                  <div class="ti2-ntm-head-left">
                    <strong class="ti2-ntm-title">{{ alert.type }}</strong>
                    <span class="ti2-ntm-meta">{{ alert.code }}<ng-container *ngIf="alert.published_at"> · {{ alert.published_at }}</ng-container></span>
                    <span class="ti2-level-pill" *ngIf="alert.match_level === 'hs4'">HS4 Heading</span>
                  </div>
                  <span class="ti2-pill" [class.bad]="alert.source === 'wto_qr'" [class.muted]="alert.source !== 'wto_qr'">
                    {{ alert.source === 'wto_qr' ? (alert.flow === 'export' ? 'Export Rule' : 'Import Ban') : 'Advisory' }}
                  </span>
                </div>
                <p class="ti2-ntm-desc">{{ alert.description }}</p>
                <div class="ti2-ntm-actions" *ngIf="alert.official_url">
                  <a class="ti2-violet-link" [href]="alert.official_url" target="_blank" rel="noopener noreferrer">
                    <span>{{ alert.source === 'wto_qr' ? 'Official WTO Doc' : 'Official Notice' }}</span>
                    <span aria-hidden="true">↗</span>
                  </a>
                </div>
              </div>
            </div>

            <!-- Group 2: AI Compliance Guidance (collapsible, calm amber pills) -->
            <div class="ti2-group" *ngIf="aiNtmAlerts.length > 0">
              <button type="button" class="ti2-group-toggle" (click)="aiGuidanceOpen = !aiGuidanceOpen">
                <span>AI Compliance Guidance ({{ aiNtmAlerts.length }}) · Verify before shipping</span>
                <span class="ti2-toggle-cta">{{ aiGuidanceOpen ? 'Hide ▴' : 'Show ▾' }}</span>
              </button>
              <div class="ti2-ai-list" *ngIf="aiGuidanceOpen">
                <div class="ti2-ai-row" *ngFor="let alert of aiNtmAlerts">
                  <div class="ti2-ai-main">
                    <div class="ti2-ai-title">
                      {{ alert.type }}
                      <span class="ti2-ntm-meta">{{ alert.code }}</span>
                    </div>
                    <p class="ti2-ntm-desc">{{ alert.description }}</p>
                  </div>
                  <span class="ti2-pill warn">AI Advisory</span>
                </div>
              </div>
            </div>
          </section>

          <!-- RIGHT COLUMN: Action Card + Market Intelligence + Collapsible Origin Card -->
          <div class="ti2-side">

            <!-- Card 1: FTA Claim & P&L Actions -->
            <section class="ti2-card">
              <div class="ti2-card-head">
                <h3 class="ti2-card-title">FTA Claim &amp; P&amp;L Actions</h3>
                <a *ngIf="result.links?.itc_roo_url" class="ti2-violet-link" [href]="result.links?.itc_roo_url" target="_blank" rel="noopener noreferrer">
                  <span>ITC RoO</span>
                  <span aria-hidden="true">↗</span>
                </a>
              </div>

              <div class="ti2-claim-box" *ngIf="result.fta?.certificate">
                <strong>{{ result.fta?.has_benefit ? 'How to claim this savings' : 'How to claim preferential treatment' }}</strong>
                <p>
                  Obtain a <strong>{{ result.fta?.certificate }}</strong><ng-container *ngIf="result.fta?.issuing_authority"> issued by the <strong>{{ result.fta?.issuing_authority }}</strong></ng-container>.
                  <ng-container *ngIf="result.fta && result.fta.mfn_rate > 0"> Without it, standard {{ result.fta.mfn_rate.toFixed(1) }}% MFN duty applies.</ng-container>
                </p>
              </div>

              <div class="ti2-remedy-box" *ngIf="result.remedy_advisories?.length">
                <div class="ti2-remedy-head">Trade Remedy &amp; Export Control Watch</div>
                <div class="ti2-remedy-item" *ngFor="let rem of result.remedy_advisories">
                  <strong>{{ rem.title }}:</strong> {{ rem.detail }}
                </div>
              </div>

              <div class="ti2-note warn" *ngFor="let note of (result.fta?.tariff_footnotes || [])">
                ⚠ {{ note }}
              </div>

              <div class="ti2-note muted" *ngIf="isNonAdValoremMfn">
                Specific/compound duty ({{ displayMfnRate }}) — exact savings depend on shipment weight or units.
              </div>
              <div class="ti2-note muted" *ngIf="!hasUsableTariffRates">
                Tariff rate unavailable for this corridor. Verify duties with destination customs.
              </div>

              <!-- Exact 8/10-digit HS Picker -->
              <div class="ti2-hs-picker" *ngIf="showHsPicker">
                <div class="ti2-hs-head">Select exact HS sub-code ({{ result.fta?.hs_candidates?.length }} options)</div>
                <div class="ti2-hs-list">
                  <div class="ti2-hs-opt" *ngFor="let cand of result.fta?.hs_candidates">
                    <div class="ti2-hs-main">
                      <span class="ti2-code-pill">{{ cand.display_code || cand.code }}</span>
                      <span class="ti2-hs-rate" *ngIf="cand.raw_mfn_text">{{ cand.raw_mfn_text }}</span>
                      <span class="ti2-hs-desc">{{ cand.description }}</span>
                    </div>
                    <button type="button" class="ti2-btn ghost sm" [disabled]="lockingHsCode === cand.code || !productId" (click)="selectExactHS(cand.code)">
                      {{ lockingHsCode === cand.code ? 'Locking…' : 'Lock' }}
                    </button>
                  </div>
                </div>
              </div>

              <div class="ti2-action-row" *ngIf="productId > 0">
                <button type="button" class="ti2-btn primary" *ngIf="canViewCosts" [disabled]="!canApplyMfnToPnL || !!applyingRateType" (click)="applyToPnL('mfn')">
                  {{ applyingRateType === 'mfn' ? 'Applying…' : 'Apply MFN to P&L' }}
                </button>
                <button type="button" class="ti2-btn ok" *ngIf="canViewCosts && hasVerifiedFtaRate" [disabled]="!canApplyFtaToPnL || !!applyingRateType" (click)="applyToPnL('fta')">
                  {{ applyingRateType === 'fta' ? 'Applying…' : 'Apply FTA to P&L' }}
                </button>
                <button type="button" class="ti2-btn ghost" [disabled]="isSavingSnapshot" (click)="saveAuditSnapshot()">
                  {{ isSavingSnapshot ? 'Saving…' : 'Save Audit Snapshot' }}
                </button>
              </div>

              <a *ngIf="result.links?.eu_access2markets_url" class="ti2-violet-link ti2-self-start" [href]="result.links?.eu_access2markets_url" target="_blank" rel="noopener noreferrer">
                <span>EU Access2Markets</span>
                <span aria-hidden="true">↗</span>
              </a>

              <p class="ti2-hint" *ngIf="productId > 0 && !canApplyMfnToPnL && applyMfnDisabledReason">{{ applyMfnDisabledReason }}</p>
              <p class="ti2-hint warn" *ngIf="pnlDriftMessage">⚠ {{ pnlDriftMessage }}</p>
              <div class="ti2-inline-alert ok" *ngIf="actionMessage">{{ actionMessage }}</div>
              <div class="ti2-inline-alert bad" *ngIf="actionError">{{ actionError }}</div>
            </section>

            <!-- Card 2: Compact 3-Stat Market Intelligence -->
            <section class="ti2-card" *ngIf="result.market_intelligence">
              <div class="ti2-card-head">
                <h3 class="ti2-card-title">Market Intelligence</h3>
                <span class="ti2-pill"
                      [class.ok]="result.market_intelligence.source === 'un_comtrade_live'"
                      [class.warn]="result.market_intelligence.source !== 'un_comtrade_live'">
                  {{ result.market_intelligence.source === 'un_comtrade_live' ? ('UN Comtrade' + (result.market_intelligence.data_year ? ' · ' + result.market_intelligence.data_year : '')) : 'AI Estimate' }}
                </span>
              </div>
              <div class="ti2-mkt-grid">
                <div class="ti2-mkt-stat">
                  <strong>{{ result.market_intelligence.total_imports_usd > 0 ? formatLargeNumber(result.market_intelligence.total_imports_usd) : '—' }}</strong>
                  <span>Total Market</span>
                </div>
                <div class="ti2-mkt-stat">
                  <strong>{{ result.market_intelligence.origin_market_share_pct > 0 ? (result.market_intelligence.origin_market_share_pct.toFixed(1) + '%') : '—' }}</strong>
                  <span>Your Share</span>
                </div>
                <div class="ti2-mkt-stat">
                  <strong [class.ok]="result.market_intelligence.yoy_growth_pct > 0">
                    {{ result.market_intelligence.yoy_growth_pct !== 0 ? ((result.market_intelligence.yoy_growth_pct > 0 ? '+' : '') + result.market_intelligence.yoy_growth_pct.toFixed(1) + '%') : '—' }}
                  </strong>
                  <span>YoY Growth</span>
                </div>
              </div>
              <p class="ti2-mkt-foot" *ngIf="result.market_intelligence.opportunity_label">
                <strong>{{ result.market_intelligence.opportunity_label }}</strong> ·
                {{ result.market_intelligence.source === 'un_comtrade_live' ? 'Official annual HS6 bilateral imports.' : 'AI-estimated market overview.' }}
              </p>
            </section>

            <!-- Card 3: Collapsible Origin Self-Declaration (Phase 2) -->
            <section class="ti2-card ti2-origin-card" *ngIf="productId > 0">
              <button type="button" class="ti2-origin-head" (click)="originOpen = !originOpen">
                <span class="ti2-origin-head-left">
                  <span class="ti2-card-title">Origin Self-Declaration</span>
                  <span class="ti2-pill warn" *ngIf="originStale">Review Needed</span>
                  <span class="ti2-pill ok" *ngIf="originSaved && !originStale">Self-Declared</span>
                  <span class="ti2-pill muted" *ngIf="!originSaved">Not Declared</span>
                </span>
                <span class="ti2-origin-chevron">{{ originOpen ? '▾' : '▸' }}</span>
              </button>

              <div class="ti2-origin-body" *ngIf="originOpen">
                <div class="ti2-origin-intro">
                  <p>
                    <strong>Where did this product really come from?</strong>
                    Save your answer before claiming a lower tax rate under a trade deal.
                    Self-declared only — always double-check on
                    <a *ngIf="result.links?.itc_roo_url" class="ti2-inline-link" [href]="result.links?.itc_roo_url" target="_blank" rel="noopener noreferrer">ITC Rules of Origin ↗</a>
                    <ng-container *ngIf="!result.links?.itc_roo_url">official ITC Rules of Origin</ng-container>.
                  </p>
                </div>

                <div class="ti2-note blue" *ngIf="hasUsableTariffRates && result.fta?.duty_kind === 'free' && result.fta?.mfn_rate === 0">
                  Standard import duty is already <strong>0%</strong> on this lane — a trade-deal discount isn't needed to save tax, though customs may still ask for a standard CoO.
                </div>
                <div class="ti2-note warn" *ngIf="originStale && originStaleReason">⚠ {{ originStaleReason }}</div>

                <div class="ti2-origin-step-label">1. How was this product produced?</div>
                <div class="ti2-basis-cards" role="radiogroup" aria-label="Product origin type">
                  <button type="button" role="radio"
                          [attr.aria-checked]="originForm.qualification_basis === 'wholly_obtained'"
                          class="ti2-basis-card"
                          [class.active]="originForm.qualification_basis === 'wholly_obtained'"
                          (click)="originForm.qualification_basis = 'wholly_obtained'">
                    <span class="ti2-radio-dot" aria-hidden="true"></span>
                    <span class="ti2-basis-copy">
                      <strong>100% Local <span class="ti2-basis-tag">Wholly Obtained</span></strong>
                      <small>Grown, raised, or mined entirely in your country — e.g. goats, rice, fruit, spices.</small>
                    </span>
                  </button>

                  <button type="button" role="radio"
                          [attr.aria-checked]="originForm.qualification_basis === 'substantial_transformation'"
                          class="ti2-basis-card"
                          [class.active]="originForm.qualification_basis === 'substantial_transformation'"
                          (click)="originForm.qualification_basis = 'substantial_transformation'">
                    <span class="ti2-radio-dot" aria-hidden="true"></span>
                    <span class="ti2-basis-copy">
                      <strong>Made Locally with Imported Parts <span class="ti2-basis-tag">Local Mfg</span></strong>
                      <small>Processed or assembled in your country using some imported materials.</small>
                    </span>
                  </button>

                  <button type="button" role="radio"
                          [attr.aria-checked]="originForm.qualification_basis === 'unsure'"
                          class="ti2-basis-card"
                          [class.active]="originForm.qualification_basis === 'unsure'"
                          (click)="originForm.qualification_basis = 'unsure'">
                    <span class="ti2-radio-dot" aria-hidden="true"></span>
                    <span class="ti2-basis-copy">
                      <strong>Not Sure Yet <span class="ti2-basis-tag">Verify First</span></strong>
                      <small>Check with your supplier or customs broker before claiming any duty discount.</small>
                    </span>
                  </button>
                </div>

                <div class="ti2-origin-sub" *ngIf="originForm.qualification_basis === 'substantial_transformation'">
                  <label class="ti2-field">
                    <span>About how much of the value comes from imported parts? (%)</span>
                    <div class="ti2-input-wrap">
                      <input type="number" min="0" max="100" step="0.5" class="ti2-input" [(ngModel)]="originForm.non_originating_pct" placeholder="e.g. 25" />
                      <span class="ti2-input-suffix">%</span>
                    </div>
                  </label>
                  <label class="ti2-check">
                    <input type="checkbox" class="ti2-checkbox" [(ngModel)]="originForm.ctc_met" />
                    <span class="ti2-check-box" aria-hidden="true"></span>
                    <span class="ti2-check-copy">
                      <strong>Tariff-shift (CTC) rule checked</strong>
                      <small>Confirm imported parts change HS code after your manufacturing.</small>
                    </span>
                  </label>
                </div>

                <div class="ti2-origin-step-label">2. Shipping rule</div>
                <label class="ti2-check ti2-check-card">
                  <input type="checkbox" class="ti2-checkbox" [(ngModel)]="originForm.direct_transport_met" />
                  <span class="ti2-check-box" aria-hidden="true"></span>
                  <span class="ti2-check-copy">
                    <strong>Shipped directly without mixing or repacking</strong>
                    <small>Keeps goods eligible when passing through transit ports.</small>
                  </span>
                </label>

                <label class="ti2-field">
                  <span class="ti2-origin-step-label">3. Proof or supplier reference <em class="ti2-opt">(optional)</em></span>
                  <textarea rows="2" maxlength="1000" class="ti2-textarea" [(ngModel)]="originForm.notes" placeholder="e.g. Farm batch #124, mill certificate, or supplier invoice ref"></textarea>
                </label>

                <div class="ti2-action-row ti2-origin-actions">
                  <button type="button" class="ti2-btn primary" [disabled]="savingOrigin" (click)="saveOriginDeclaration()">
                    {{ savingOrigin ? 'Saving…' : (originSaved ? 'Update Declaration' : 'Save Declaration') }}
                  </button>
                  <button type="button" class="ti2-btn ghost" [disabled]="addingCooSlot || isCooInGuide" (click)="addCooToChecklist()" [title]="isCooInGuide ? 'Certificate of Origin is already in this deal checklist' : 'Adds a Certificate of Origin slot to your Step-by-Step Guide checklist'">
                    {{ isCooInGuide ? '✓ CoO in Guide' : (addingCooSlot ? 'Adding…' : '+ Add CoO to Guide') }}
                  </button>
                </div>
                <p class="ti2-origin-meta" *ngIf="originSaved && originMetaLabel">{{ originMetaLabel }}</p>
                <div class="ti2-inline-alert ok" *ngIf="originMessage">{{ originMessage }}</div>
                <div class="ti2-inline-alert bad" *ngIf="originError">{{ originError }}</div>
              </div>
            </section>

          </div>
        </div>

        <p class="ti2-disclaimer" *ngIf="result.disclaimer">{{ result.disclaimer }}</p>
      </ng-container>

    </div>
  `,
  styleUrls: ['./trade-intelligence-panel.component.css']
})
export class TradeIntelligencePanelComponent implements OnChanges, OnInit {
  @Input() productId: number = 0;
  @Input() canViewCosts: boolean = true;
  @Input() originISO: string = '';
  @Input() destISO: string = '';
  @Input() hsCode: string = '';
  @Input() shipmentValue: number = 0;
  @Input() currency: string = 'USD';
  @Input() jwtToken: string = '';
  @Input() savedCustomsFees: number | null = null;
  @Input() savedCostsCurrency: string = '';
  @Input() cooInChecklist: boolean = false;
  @Output() pnlUpdated = new EventEmitter<void>();
  @Output() hsCodeUpdated = new EventEmitter<string>();
  @Output() checklistUpdated = new EventEmitter<void>();

  applyingRateType: '' | 'mfn' | 'fta' = '';
  lockingHsCode = '';
  isSavingSnapshot = false;
  actionMessage = '';
  actionError = '';

  // Phase 2: Origin Self-Declaration state
  originOpen = false;
  aiGuidanceOpen = true;
  originSaved = false;
  originStale = false;
  originStaleReason = '';
  originMetaLabel = '';
  savingOrigin = false;
  addingCooSlot = false;
  originMessage = '';
  originError = '';
  cooInCustomSlots = false;
  private loadedOriginProductId = 0;

  get isCooInGuide(): boolean {
    return this.originForm.coo_requested || this.cooInChecklist || this.cooInCustomSlots;
  }
  originForm: {
    qualification_basis: 'wholly_obtained' | 'substantial_transformation' | 'unsure';
    non_originating_pct: number | null;
    ctc_met: boolean;
    direct_transport_met: boolean;
    coo_requested: boolean;
    notes: string;
  } = {
    qualification_basis: 'unsure',
    non_originating_pct: null,
    ctc_met: false,
    direct_transport_met: false,
    coo_requested: false,
    notes: ''
  };

  private readonly routeKey = signal<string>('');
  private readonly valueSig = signal<number>(0);
  private readonly currencySig = signal<string>('USD');

  readonly entry = computed(() => this.tiService.getEntry(this.routeKey()));
  readonly displayResult = computed(() =>
    applyShipmentValueToResult(this.entry().result, this.valueSig(), this.currencySig())
  );

  constructor(
    private tiService: TradeIntelligenceService,
    private http: HttpClient,
    private api: ApiService,
    private authService: AuthService
  ) {}

  private authHeaders(): { headers: HttpHeaders } {
    const token = this.jwtToken || this.authService.getToken() || '';
    return { headers: new HttpHeaders({ Authorization: `Bearer ${token}` }) };
  }

  get canApplyMfnToPnL(): boolean {
    const fta = this.result?.fta;
    if (!fta) return false;
    const auth = fta.rate_source === 'uk_hmrc_live' || fta.rate_source === 'us_itc_live' || fta.rate_source === 'ca_cbsa_live' || fta.rate_source === 'eu_taric_local' || fta.rate_source === 'wto_live' || fta.rate_source === 'wits_live';
    const adVal = !fta.duty_kind || fta.duty_kind === 'ad_valorem' || fta.duty_kind === 'free';
    return auth && adVal;
  }

  get canApplyFtaToPnL(): boolean {
    const fta = this.result?.fta;
    if (!fta) return false;
    const auth = fta.fta_rate_source === 'uk_hmrc_live' || fta.fta_rate_source === 'us_itc_live' || fta.fta_rate_source === 'ca_cbsa_live' || fta.fta_rate_source === 'wto_live' || fta.fta_rate_source === 'wits_live';
    const adVal = !fta.fta_duty_kind || fta.fta_duty_kind === 'ad_valorem' || fta.fta_duty_kind === 'free';
    return auth && adVal;
  }

  get showHsPicker(): boolean {
    const cands = this.result?.fta?.hs_candidates;
    if (!cands || cands.length <= 1) return false;
    const digits = String(this.hsCode || '').replace(/\D/g, '');
    return digits.length < 8;
  }

  get applyMfnDisabledReason(): string {
    const fta = this.result?.fta;
    if (!fta) return '';
    if (fta.duty_kind === 'specific' || fta.duty_kind === 'compound') {
      return `Specific/compound duty (${this.displayMfnRate}) — enter weight/unit amount manually in Profit & Costs.`;
    }
    if (fta.duty_kind === 'unknown' && fta.rate_source === 'wto_live') {
      return 'WTO 0.0% average has no non-ad-valorem check — confirm whether weight/quota duties apply before applying to P&L.';
    }
    if (fta.rate_source === 'simplyduty_api') {
      return 'Commercial estimate (SimplyDuty) — confirm exact duty with your customs broker before applying to P&L.';
    }
    if (fta.rate_source === 'estimated_fallback') {
      return 'Estimated fallback rate — confirm official customs duty before applying to P&L.';
    }
    if (fta.rate_source === 'unavailable') {
      return 'Official tariff rate unavailable for this corridor — enter customs duty manually.';
    }
    return '';
  }

  get pnlDriftMessage(): string {
    if (this.savedCustomsFees === null || this.savedCustomsFees === undefined) return '';
    if (!this.canApplyMfnToPnL || !this.shipmentValue || this.shipmentValue <= 0) return '';
    const savedCur = (this.savedCostsCurrency || '').trim().toUpperCase();
    const dealCur = (this.result?.fta?.currency || this.currency || 'USD').trim().toUpperCase();
    // Never trigger false drift warnings across mismatched currencies (e.g., AED vs USD)
    if (!savedCur || savedCur !== dealCur) return '';

    const fta = this.result?.fta;
    if (!fta) return '';
    const expectedMfn = Math.round(this.shipmentValue * ((fta.mfn_rate || 0) / 100) * 100) / 100;
    const diffMfn = Math.abs(this.savedCustomsFees - expectedMfn);
    if (diffMfn <= 1) return '';

    if (this.canApplyFtaToPnL) {
      const expectedFta = Math.round(this.shipmentValue * ((fta.fta_rate || 0) / 100) * 100) / 100;
      if (Math.abs(this.savedCustomsFees - expectedFta) <= 1) return '';
    }
    return `Saved P&L customs duty (${this.formatCurrencyAllowZero(this.savedCustomsFees, savedCur)}) differs from latest MFN estimate (${this.formatCurrencyAllowZero(expectedMfn, dealCur)}). Click Apply to update if needed.`;
  }

  private formatCurrencyAllowZero(value: number, currency: string): string {
    return new Intl.NumberFormat('en-US', {
      style: 'currency',
      currency: currency || 'USD',
      maximumFractionDigits: 0
    }).format(value || 0);
  }

  selectExactHS(code: string): void {
    if (!this.productId || !code || this.lockingHsCode) return;
    this.lockingHsCode = code;
    this.actionMessage = '';
    this.actionError = '';
    this.http
      .post<any>(`${this.api.apiUrl}/products/${this.productId}/intelligence/select-hs`, { hs_code: code }, this.authHeaders())
      .subscribe({
        next: (res) => {
          this.lockingHsCode = '';
          const locked = String(res?.hs_code || code);
          this.tiService.invalidateKey(this.routeKey());
          this.hsCode = locked;
          this.actionMessage = `Locked exact HS sub-code ${locked} and saved audit snapshot.`;
          this.hsCodeUpdated.emit(locked);
          this.syncInputsAndHydrate();
          this.runAnalysis(undefined, true);
          // Re-check origin declaration staleness because HS code just changed
          this.loadOriginDeclaration(true);
        },
        error: (err) => {
          this.lockingHsCode = '';
          this.actionError = err?.error?.error || 'Could not lock HS sub-code.';
        }
      });
  }

  ntmSourceLabel(alert: NTMAlert): string {
    if (alert.source === 'wto_qr') {
      return alert.flow === 'export' ? 'WTO QR · Export Rule' : 'WTO QR · Official Ban/Quota';
    }
    if (alert.source === 'wto_eping') {
      return 'WTO ePing · Official Notice';
    }
    return 'AI Advisory · Verify';
  }

  get officialNtmAlerts(): NTMAlert[] {
    return (this.result?.ntm_alerts || []).filter(a => a.source === 'wto_qr' || a.source === 'wto_eping');
  }

  get aiNtmAlerts(): NTMAlert[] {
    return (this.result?.ntm_alerts || []).filter(a => a.source !== 'wto_qr' && a.source !== 'wto_eping');
  }

  get ntmSummaryLabel(): string {
    const alerts = this.result?.ntm_alerts || [];
    const official = alerts.filter(a => a.source === 'wto_qr' || a.source === 'wto_eping').length;
    const ai = alerts.length - official;
    if (official > 0 && ai > 0) return `${official} Official · ${ai} AI Advisory`;
    if (official > 0) return `${official} Official WTO`;
    return `${ai} AI Advisory`;
  }

  applyToPnL(rateType: 'mfn' | 'fta'): void {
    if (!this.productId || this.applyingRateType) return;
    this.applyingRateType = rateType;
    this.actionMessage = '';
    this.actionError = '';
    this.http
      .post<any>(`${this.api.apiUrl}/products/${this.productId}/intelligence/apply-to-pnl`, { rate_type: rateType }, this.authHeaders())
      .subscribe({
        next: (res) => {
          this.applyingRateType = '';
          const amt = Number(res?.new_customs_fees ?? 0).toLocaleString('en-US', { maximumFractionDigits: 2 });
          this.actionMessage = `Applied ${rateType.toUpperCase()} (${res?.rate_percent}%) to Profit & Costs → ${res?.currency} ${amt} + saved snapshot.`;
          this.pnlUpdated.emit();
        },
        error: (err) => {
          this.applyingRateType = '';
          this.actionError = err.error?.error || 'Could not apply duty to Profit & Costs.';
        }
      });
  }

  saveAuditSnapshot(): void {
    if (!this.productId || this.isSavingSnapshot) return;
    this.isSavingSnapshot = true;
    this.actionMessage = '';
    this.actionError = '';
    this.http
      .post<any>(`${this.api.apiUrl}/products/${this.productId}/intelligence/snapshots`, {}, this.authHeaders())
      .subscribe({
        next: (snap) => {
          this.isSavingSnapshot = false;
          this.actionMessage = `Audit snapshot saved (SHA-256 ${String(snap?.snapshot_sha256 || '').slice(0, 10)}…).`;
        },
        error: (err) => {
          this.isSavingSnapshot = false;
          this.actionError = err.error?.error || 'Failed to save audit snapshot.';
        }
      });
  }

  get canRun(): boolean {
    return !!(this.originISO && this.destISO && this.hsCode);
  }

  get result(): TradeIntelligenceResult | null {
    return this.displayResult();
  }

  get loading(): boolean {
    return this.entry().loading;
  }

  get hydrating(): boolean {
    return this.entry().hydrating;
  }

  get error(): string | null {
    return this.entry().error;
  }

  get hasUsableTariffRates(): boolean {
    const fta = this.result?.fta;
    if (!fta) return false;
    if (fta.raw_mfn_text) return true;
    if (fta.rate_source === 'unavailable' && fta.mfn_rate === 0 && fta.fta_rate === 0) {
      return false;
    }
    return (
      fta.mfn_rate > 0 ||
      fta.fta_rate > 0 ||
      fta.rate_source === 'uk_hmrc_live' ||
      fta.rate_source === 'us_itc_live' ||
      fta.rate_source === 'ca_cbsa_live' ||
      fta.rate_source === 'eu_taric_local' ||
      fta.rate_source === 'simplyduty_api' ||
      fta.rate_source === 'wto_live' ||
      fta.rate_source === 'wits_live'
    );
  }

  get hasVerifiedFtaRate(): boolean {
    const fta = this.result?.fta;
    if (!fta) return false;
    return fta.fta_rate_source !== 'unavailable';
  }

  get isNonAdValoremMfn(): boolean {
    const k = this.result?.fta?.duty_kind;
    return k === 'specific' || k === 'compound';
  }

  get displayMfnRate(): string {
    const fta = this.result?.fta;
    if (!fta) return '—';
    if (fta.raw_mfn_text) return fta.raw_mfn_text;
    return `${fta.mfn_rate.toFixed(1)}%`;
  }

  get displayFtaRate(): string {
    const fta = this.result?.fta;
    if (!fta) return 'N/A';
    if (fta.raw_fta_text) return fta.raw_fta_text;
    return `${fta.fta_rate.toFixed(1)}%`;
  }

  get sourceProviderName(): string {
    const src = this.result?.fta?.rate_source;
    if (src === 'uk_hmrc_live') return 'GOV.UK Trade Tariff (HMRC)';
    if (src === 'us_itc_live') return 'USITC HTS';
    if (src === 'ca_cbsa_live') return 'Canada CBSA CARM';
    if (src === 'eu_taric_local') return 'EU TARIC (Local Snapshot)';
    if (src === 'simplyduty_api') return 'SimplyDuty API';
    if (src === 'wto_live') return 'WTO Timeseries (MFN Avg)';
    return 'World Bank WITS';
  }

  get rateSourceBadge(): { label: string; tone: 'live' | 'fallback' | 'unavailable' } | null {
    const fta = this.result?.fta;
    if (!fta) return null;
    if (fta.source_label) {
      const tone: 'live' | 'fallback' | 'unavailable' =
        fta.rate_source === 'uk_hmrc_live' || fta.rate_source === 'us_itc_live' || fta.rate_source === 'ca_cbsa_live' || fta.rate_source === 'eu_taric_local' || fta.rate_source === 'wto_live' || fta.rate_source === 'wits_live'
          ? 'live'
          : fta.rate_source === 'unavailable'
            ? 'unavailable'
            : 'fallback';
      return { label: fta.source_label, tone };
    }
    const src = fta.rate_source;
    if (src === 'uk_hmrc_live') return { label: 'Official Live · UK HMRC', tone: 'live' };
    if (src === 'us_itc_live') return { label: 'Official Live · USITC HTS', tone: 'live' };
    if (src === 'ca_cbsa_live') return { label: 'Official Live · Canada CBSA', tone: 'live' };
    if (src === 'eu_taric_local') return { label: 'Official · EU TARIC', tone: 'live' };
    if (src === 'simplyduty_api') return { label: 'SimplyDuty API', tone: 'fallback' };
    if (src === 'wto_live') return { label: 'WTO Applied MFN Avg', tone: 'live' };
    if (src === 'wits_live') return { label: 'WITS Live Rate', tone: 'live' };
    if (src === 'estimated_fallback') return { label: 'Estimated Fallback', tone: 'fallback' };
    if (src === 'unavailable') return { label: 'Rate Unavailable', tone: 'unavailable' };
    return { label: 'Legacy Cache · Refresh', tone: 'fallback' };
  }

  get hasNtmAlerts(): boolean {
    return !!(this.result?.ntm_alerts && this.result.ntm_alerts.length > 0);
  }

  get ntmCount(): number {
    return this.result?.ntm_alerts ? this.result.ntm_alerts.length : 0;
  }

  get fetchedLabel(): string {
    const raw = this.entry().fetchedAt || this.result?.fetched_at;
    if (!raw) return '';
    const ms = Date.parse(raw);
    if (Number.isNaN(ms)) return '';
    const diffMin = Math.max(0, Math.floor((Date.now() - ms) / 60000));
    const prefix = this.result?.from_cache ? 'Saved' : 'Updated';
    if (diffMin < 1) return `${prefix} · just now`;
    if (diffMin < 60) return `${prefix} · ${diffMin}m ago`;
    const diffHr = Math.floor(diffMin / 60);
    if (diffHr < 24) return `${prefix} · ${diffHr}h ago`;
    const diffDays = Math.floor(diffHr / 24);
    return `${prefix} · ${diffDays}d ago`;
  }

  private resetOriginState(closePanel = true): void {
    if (closePanel) {
      this.originOpen = false;
    }
    this.originSaved = false;
    this.originStale = false;
    this.originStaleReason = '';
    this.originMetaLabel = '';
    this.originMessage = '';
    this.originError = '';
    this.cooInCustomSlots = false;
    if (closePanel) {
      this.originForm = {
        qualification_basis: 'unsure',
        non_originating_pct: null,
        ctc_met: false,
        direct_transport_met: false,
        coo_requested: false,
        notes: ''
      };
    }
  }

  loadOriginDeclaration(force = false): void {
    if (!this.productId) return;
    if (!force && this.loadedOriginProductId === this.productId) return;
    const isSwitch = this.loadedOriginProductId !== this.productId;
    this.loadedOriginProductId = this.productId;
    if (isSwitch) {
      this.resetOriginState(true);
    }
    const reqProductId = this.productId;
    this.http
      .get<any>(`${this.api.apiUrl}/products/${reqProductId}/intelligence/origin-declaration`, this.authHeaders())
      .subscribe({
        next: (res) => {
          // Ignore stale response if user already switched to another deal
          if (reqProductId !== this.productId) return;
          this.cooInCustomSlots = !!res?.coo_in_guide;
          if (res?.found && res.declaration) {
            const d = res.declaration;
            this.originSaved = true;
            this.originStale = !!res.is_stale;
            this.originStaleReason = res.stale_reason || '';
            this.originForm = {
              qualification_basis: d.qualification_basis || 'unsure',
              non_originating_pct: d.non_originating_pct ?? null,
              ctc_met: !!d.ctc_met,
              direct_transport_met: !!d.direct_transport_met,
              coo_requested: !!d.coo_requested,
              notes: d.notes || ''
            };
            const hash = String(d.declaration_sha256 || '').slice(0, 10);
            const who = d.declared_by_name || 'Team member';
            const when = d.updated_at ? new Date(d.updated_at).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' }) : '';
            this.originMetaLabel = `Self-declared by ${who}${when ? ' · ' + when : ''}${hash ? ' · SHA-256 ' + hash + '…' : ''}`;
          } else {
            // Do not collapse the card or erase in-progress user selections on found:false
            this.originSaved = false;
            this.originStale = false;
            this.originStaleReason = '';
            this.originMetaLabel = '';
          }
        },
        error: () => {
          // Allow retry on next change/focus if GET failed transiently
          if (reqProductId === this.productId && this.loadedOriginProductId === reqProductId) {
            this.loadedOriginProductId = 0;
          }
        }
      });
  }

  saveOriginDeclaration(): void {
    if (!this.productId || this.savingOrigin) return;
    const reqProductId = this.productId;
    const rawPct: unknown = this.originForm.non_originating_pct;
    let pct: number | null = null;
    if (this.originForm.qualification_basis === 'substantial_transformation' && rawPct !== null && rawPct !== undefined && String(rawPct).trim() !== '') {
      const parsed = Number(rawPct);
      if (!Number.isFinite(parsed) || parsed < 0 || parsed > 100) {
        this.originError = 'Imported / non-originating materials % must be between 0 and 100.';
        return;
      }
      pct = parsed;
    }

    this.savingOrigin = true;
    this.originMessage = '';
    this.originError = '';
    const payload = {
      fta_name: this.result?.fta?.name || '',
      qualification_basis: this.originForm.qualification_basis,
      non_originating_pct: pct,
      ctc_met: this.originForm.qualification_basis === 'substantial_transformation' && this.originForm.ctc_met,
      direct_transport_met: this.originForm.direct_transport_met,
      coo_requested: this.isCooInGuide,
      notes: this.originForm.notes
    };
    this.http
      .put<any>(`${this.api.apiUrl}/products/${reqProductId}/intelligence/origin-declaration`, payload, this.authHeaders())
      .subscribe({
        next: (d) => {
          if (reqProductId !== this.productId) return;
          this.savingOrigin = false;
          this.originSaved = true;
          this.originStale = false;
          this.originStaleReason = '';
          // Sync all normalized fields from server so cleared ctc_met / truncated notes match DB
          this.originForm = {
            qualification_basis: d?.qualification_basis || this.originForm.qualification_basis,
            non_originating_pct: d?.non_originating_pct ?? null,
            ctc_met: !!d?.ctc_met,
            direct_transport_met: !!d?.direct_transport_met,
            coo_requested: !!d?.coo_requested,
            notes: d?.notes || ''
          };
          const hash = String(d?.declaration_sha256 || '').slice(0, 10);
          const who = d?.declared_by_name || 'Team member';
          this.originMetaLabel = `Self-declared by ${who} · just now${hash ? ' · SHA-256 ' + hash + '…' : ''}`;
          this.originMessage = 'Saved origin self-declaration and logged audit trail entry.';
        },
        error: (err) => {
          if (reqProductId !== this.productId) return;
          this.savingOrigin = false;
          this.originError = err?.error?.error || 'Could not save origin self-declaration.';
        }
      });
  }

  addCooToChecklist(): void {
    if (!this.productId || this.addingCooSlot || this.isCooInGuide) return;
    const reqProductId = this.productId;
    this.addingCooSlot = true;
    this.originMessage = '';
    this.originError = '';
    this.http
      .post(
        `${this.api.apiUrl}/leads/products/${reqProductId}/workspace-documents/custom-slots`,
        { slot_key: 'certificate_of_origin', action: 'add' },
        this.authHeaders()
      )
      .subscribe({
        next: () => {
          if (reqProductId !== this.productId) return;
          this.addingCooSlot = false;
          this.cooInCustomSlots = true;
          this.originForm.coo_requested = true;
          // Persist via custom_doc_slots (coo_in_guide=true on reload) without clobbering
          // this confirmation message, racing savingOrigin, or triggering unsaved % validation.
          this.originMessage = 'Added Certificate of Origin to Step-by-Step Guide checklist.';
          this.checklistUpdated.emit();
        },
        error: (err) => {
          if (reqProductId !== this.productId) return;
          this.addingCooSlot = false;
          this.originError = err?.error?.error || 'Failed to add Certificate of Origin to checklist.';
        }
      });
  }

  ngOnInit(): void {
    this.syncInputsAndHydrate();
    this.loadOriginDeclaration();
  }

  ngOnChanges(changes: SimpleChanges): void {
    const laneChanged = !!(changes['originISO'] || changes['destISO'] || changes['hsCode']);
    if (laneChanged || changes['shipmentValue'] || changes['currency']) {
      this.syncInputsAndHydrate();
    }
    if (changes['productId'] && this.productId) {
      this.loadOriginDeclaration();
    } else if (laneChanged && this.productId && this.loadedOriginProductId === this.productId) {
      // Re-check staleness immediately when Edit Deal changes origin, destination, or HS code
      this.loadOriginDeclaration(true);
    }
  }

  private syncInputsAndHydrate(): void {
    this.valueSig.set(this.shipmentValue || 0);
    this.currencySig.set(this.currency || 'USD');
    const key = normalizeTradeIntelKey(this.originISO, this.destISO, this.hsCode);
    this.routeKey.set(key);
    if (this.canRun) {
      this.tiService.hydrateFromCache({
        originISO: this.originISO,
        destISO: this.destISO,
        hsCode: this.hsCode,
        shipmentValue: this.shipmentValue || 0,
        currency: this.currency || 'USD',
        jwtToken: this.jwtToken
      });
    }
  }

  runAnalysis(event?: Event, forceRefresh = false): void {
    if (event) {
      event.stopPropagation();
    }
    if (!this.canRun || this.loading) return;
    this.tiService.runAnalysis(
      {
        originISO: this.originISO,
        destISO: this.destISO,
        hsCode: this.hsCode,
        shipmentValue: this.shipmentValue || 0,
        currency: this.currency || 'USD',
        jwtToken: this.jwtToken
      },
      forceRefresh
    );
  }

  formatCurrency(value: number, currency: string): string {
    if (!value) return '—';
    return new Intl.NumberFormat('en-US', {
      style: 'currency',
      currency: currency || 'USD',
      maximumFractionDigits: 0
    }).format(value);
  }

  formatLargeNumber(value: number): string {
    if (value >= 1_000_000_000) return `$${(value / 1_000_000_000).toFixed(1)}B`;
    if (value >= 1_000_000) return `$${(value / 1_000_000).toFixed(1)}M`;
    return `$${value.toLocaleString()}`;
  }
}
