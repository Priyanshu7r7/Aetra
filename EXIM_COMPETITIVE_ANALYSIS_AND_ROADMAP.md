# Aetra vs Global EXIM Software: Competitive Reality & Feature Roadmap

---

## Executive Summary: The Plain Truth

### Can your app compete with existing EXIM software?
**The short, honest answer is: It depends on WHO you are fighting.**

| Competitor Tier | Examples | Can Aetra Beat Them Today? | The Reality |
| :--- | :--- | :---: | :--- |
| **Tier 1: Enterprise Giants** | **SAP GTS, Descartes, CargoWise** | ❌ **NO** | They have 25+ years of customs EDI with 50+ governments, bonded warehouse management, direct shipping line bookings, and multi-currency ERP ledgers. Trying to compete head-on with them right now is suicide. |
| **Tier 2: Digital Freight Forwarders** | **Flexport, Freightos, Cogoport** | ❌ **NO** | They are freight forwarders with boots on the ground at ports, customs brokers on staff, and direct vessel/container space contracts. Aetra is software, not a freight forwarding company. |
| **Tier 3: SME Export Documentation** | **IncoDocs, Shipping Solutions, Regional Exim Software** |  **YES** | **You can beat them.** IncoDocs and similar tools are basic invoice-makers. Your app has features they don't even dream of: OFAC 50% ownership graph checking, live vessel satellite tracking, cryptographic TSA timestamp certificates, and split payments. |
| **Tier 4: Trade Finance & RegTech** | **Traydstream, Enigio, Kharon** | ⚡ **Partial / Niche** | You have the foundation of their high-end compliance features (sanctions screening, LC checklists) for a fraction of their $50,000/year enterprise cost. |

### Your Winning Identity
Do not try to be CargoWise. Do not try to be Flexport.  
Your winning identity is:  
**"The Shopify + Palantir for SME Exporters"** — an all-in-one deal workspace where small and medium exporters manage orders, calculate split payments/shipments, generate print-perfect trade documents, check trade compliance, and track cargo in one slick, modern app.

---

## Part 1: What Competitors Do That Aetra Does NOT Do (The Big Missing Pieces)

Here is the straightforward breakdown of what the industry leaders do that your application currently lacks:

### 1. Direct Customs Electronic Filing (The #1 Gap)
* **What CargoWise / Descartes / SAP GTS do:**  
  When an exporter clicks "Submit Shipping Bill" or "File Customs", the software directly talks via EDI (Electronic Data Interchange) or API to government customs servers:
  * India: **ICEGATE**
  * United States: **CBP ACE / AES Direct**
  * United Kingdom: **CDS / CHIEF**
  * European Union: **ATLAS / Delta**  
  Customs generates the real **Let Export Order (LEO)** or **Export Declaration Document** directly inside their app.
* **What Aetra does now:**  
  Aetra generates a *Shipping Bill Data Sheet* (a PDF cheat sheet). The exporter or their Customs House Agent (CHA) still has to manually type those numbers into the ICEGATE portal.
* **Why this matters:** Large companies pay $50,000+ for CargoWise specifically so they don't have to manually re-type data into government customs websites.

---

### 2. Live Freight Rates & Instant Carrier Booking
* **What Flexport / Freightos / CargoWise do:**  
  They connect to shipping line APIs (Maersk, MSC, CMA CGM, Hapag-Lloyd) or rate engines. The user sees: *"20ft container from Nhava Sheva to London: $1,450 USD. Click here to book vessel MSC ANNA on Nov 12."* The container is booked automatically.
* **What Aetra does now:**  
  You allow the user to type in the vessel name and logistics info, but you do not provide live freight rate quotes or direct booking buttons. The exporter must call their freight forwarder separately.

---

### 3. Automated Accounting & ERP Sync (Two-Way)
* **What IncoDocs / CargoWise / SAP do:**  
  When an invoice is issued in the EXIM tool, it automatically synchronizes with the accounting ledger:
  * For SMEs: **Tally Prime, Zoho Books, QuickBooks, Xero**
  * For Enterprises: **SAP ERP, Oracle NetSuite**  
  Accounts receivable, GST/VAT ledgers, debit/credit entries, and currency exchange gains/losses update automatically.
* **What Aetra does now:**  
  Aetra is completely isolated. If an exporter generates a $160,000 invoice in Aetra, their accountant still has to open Tally or QuickBooks and manually re-enter the entire invoice.

---

### 4. Real AI / OCR Ingestion of Paper Documents (Zero Typing)
* **What Traydstream / Modern EXIM apps do:**  
  An exporter receives a 5-page PDF Purchase Order or Letter of Credit from an overseas buyer. They drag and drop the PDF into the software. The AI/OCR reads every single line item, quantity, price, port, and clause, and automatically fills the deal without the user typing a single word.
* **What Aetra does now:**  
  You have an `ai-extraction-overlay` component in progress, but for the most part, the exporter has to manually type all product specifications, quantities, prices, and bank details into forms.

---

### 5. Legally Enforceable Electronic Signatures (E-Sign)
* **What IncoDocs / DocuSign / Adobe Sign do:**  
  When a Sales Contract (SPA) or Proforma Invoice is created, the system sends an email to the foreign buyer with a secure link to digitally sign with legal non-repudiation (eIDAS / ESIGN Act compliant audit trail).
* **What Aetra does now:**  
  Aetra pastes a pre-stored PNG image of the seller's stamp and signature onto the PDF. It does not send the contract to the buyer for an actual countersignature.

---

### 6. Live Automated KYC & Business Registry Checks
* **What Enterprise Compliance tools do:**  
  When you enter a buyer's company name:
  * In the EU: It pings the **VIES API** to verify their VAT number is real and active.
  * In India: It pings the **GSTIN / IEC API** to verify company incorporation and director names.
  * In the US/Global: It pulls **Dun & Bradstreet (D&B)** or **Creditsafe** credit risk ratings.
* **What Aetra does now:**  
  You let the user type in the company name and choose a dropdown status (Verified, Suspicious, Scammer). It relies on human intuition rather than live registry lookup.

---

### 7. Vessel Name to MMSI / IMO Auto-Resolution
* **What MarineTraffic / VesselFinder / Flexport do:**  
  The user types: *"MSC ANNA"*. The system automatically finds IMO `9313931` and MMSI `371813000` behind the scenes.
* **What Aetra does now:**  
  Your AISStream worker needs the 9-digit MMSI number. If the user doesn't know the MMSI number (and 95% of exporters don't know it, they only know the boat name on their bill of lading), live tracking cannot start.

---

# Part 2: Feature-by-Feature Teardown & Exact Additions Needed

Let us go through **every single feature** of Aetra, compare it with competitors, and detail what must be added to win.

---

### Feature 1: Trade Contacts & CRM
* **What Aetra has today:** Lead profiles, contact person, mobile/phone with country dial codes, trade role (Importer, Exporter, Agent), platform discovery (Alibaba, LinkedIn, IndiaMART), scammer status tagging with notes, soft delete & trash bin.
* **What competitors do:**
  * Hubspot/Salesforce: Deep email tracking, meeting scheduling, LinkedIn auto-enrichment.
  * Tracxn/D&B: Instant company revenue, employee count, credit score, import-export history.
* **What to add to Aetra:**
  1. **One-Click Tax ID Validation:**
     * For EU buyers: Add a button to verify the buyer's VAT number via the free EU VIES API.
     * For Indian buyers/suppliers: Add an API check for GSTIN and IEC validity via DGFT API.
  2. **Buyer Import History Insights:**
     * Integrate with customs public trade records (e.g., ImportYeti / Panjiva data feeds) to show: *"This buyer has imported 42 shipments of steel from India in the last 12 months."*
  3. **Direct Email & WhatsApp Communication Log:**
     * Allow sending quotations directly via WhatsApp Web API or direct SMTP email with open/click tracking.

---

### Feature 2: Deal Workspace & Multi-Stage Stepper
* **What Aetra has today:** 8-stage visual workflow: RFQ -> Negotiation -> SPA -> Payment Arrangement -> Pre-Shipment -> Logistics -> Customs -> Payment Release.
* **What competitors do:**
  * IncoDocs has no workflow stepper.
  * CargoWise has a milestone checklist, but it is text-heavy and looks like Windows 95.
* **What to add to Aetra:**
  1. **Kanban Pipeline Board:**
     * Add a high-level visual Kanban board (like Trello/Pipedrive) where exporters can see all active deals across stages (`RFQ [4]`, `Payment Due [2]`, `In Transit [5]`, `Customs [1]`).
  2. **Automated Stage Advancers via Webhooks:**
     * Automatically advance deal from Stage 6 (Logistics) to Stage 7 (Customs) when Terminal49 reports vessel arrival at destination port.
     * Automatically trigger payment alert when B/L date passes.
  3. **Buyer Approval Checklist:**
     * Allow foreign buyers in the Deal Share room to check off clauses or accept the quote with one click.

---

### Feature 3: Split Shipment & Custom Payment Allocation
* **What Aetra has today:** Dynamic split payment sliders (30% Advance / 70% Balance on B/L), wire slip upload, multi-shipment split allocations (100 MT + 100 MT) with container types, weights, PO and BL numbers.
* **What competitors do:**
  * Most SME tools force users to create completely separate deals or manually calculate splits on a calculator.
  * CargoWise handles split consignments at the freight forwarding level (master/house bills).
* **What to add to Aetra:**
  1. **Multi-Currency Real-Time Exchange Rate Engine:**
     * Add automated daily exchange rates (USD/EUR, USD/INR, USD/GBP, USD/AED) via an API like OpenExchangeRates or Fixer.io.
     * Calculate forex gain/loss between Proforma Invoice date and final payment settlement date.
  2. **Balance Due Milestone Alarms:**
     * Automated reminder: *"Vessel MSC ANNA has departed. Balance payment of $112,000 USD (70%) is now due from Apex Metals UK. Send B/L copy & payment reminder email."*
  3. **Smart Document Splitting:**
     * When generating Commercial Invoice or Packing List, provide a dropdown: `[All Shipments (200 MT)]`, `[Shipment 1 Only (100 MT)]`, `[Shipment 2 Only (100 MT)]`. The PDF should automatically populate line items, gross/net weights, and container numbers specifically for that split shipment.

---

### Feature 4: Document Studio & PDF Generation
* **What Aetra has today:** 12+ documents (PI, CI, PL, SPA, SI, Bank Cover, Bill of Exchange, COO, Compliance Certificate, Non-DG, RoDTEP, Shipping Bill Sheet, LC Checklist) generated via headless Chrome (`chromedp`), Go HTML templates, company logo/signature/rubber stamp overlay, PDF versioning, and locking.
* **What competitors do:**
  * IncoDocs: Super fast web-based preview, customizable column reordering, custom payment bank instructions.
  * CargoWise: 500+ documents, highly customizable via XML, multi-language support (Chinese, Spanish, Arabic).
* **What to add to Aetra:**
  1. **Bilingual Document Generation (Crucial for Exports):**
     * Add one-click language toggle: English/Arabic (for Middle East), English/Spanish (for Latin America), English/French (for West Africa/Europe).
  2. **Multi-Item Product Tables with Dynamic Tax/Discount:**
     * Support multi-product deals (e.g. 5 different steel grades in one container) with per-line HS codes, unit quantities, unit prices, discounts, and line-item totals.
  3. **Legally Binding E-Signatures (DocuSign / HelloSign API):**
     * Instead of just pasting a static PNG stamp, add a button: *"Send to Buyer for Digital Signature"*.
  4. **Electronic Bill of Lading (e-B/L) Readiness:**
     * Connect with digital title registries (like Enigio trace:original, CargoX, or Bolero) to export machine-readable UN/CEFACT XML data.

---

### Feature 5: Document Readiness Scoring
* **What Aetra has today:** Real-time 0–100% readiness score with critical vs recommended fields checklist and direct navigation links to missing fields.
* **What competitors do:**
  * Virtually none of the SME competitors have this. Usually, the user finds out a field is missing when customs or the bank rejects the paper document.
* **What to add to Aetra:**
  1. **Input Format Verification:**
     * Don't just check if `bank_swift` is not empty; verify that it matches standard SWIFT/BIC syntax (`^[A-Z]{6}[A-Z0-9]{2}([A-Z0-9]{3})?$`).
     * Verify that HS Code is either 6, 8, or 10 digits without weird punctuation.
  2. **Country-Specific Document Rule Bundles:**
     * If destination is **Saudi Arabia**, flag that **SABER / SASO certificate** is missing.
     * If destination is **Kenya**, flag that **IDF / PVoC (Pre-Export Verification of Conformity)** is missing.
     * If destination is **Egypt**, flag that **ACID (Advanced Cargo Information Declaration)** number is missing from the Bill of Lading.

---

### Feature 6: Sanctions Screening & OFAC 50% Rule Engine
* **What Aetra has today:** Screening of Buyer, Contact, Notify Party, Vessel, and Bank SWIFT against OpenSanctions; Jaro-Winkler fuzzy matching; depth-2 recursive graph traversal for OFAC 50% beneficial ownership; 24h cron checks on US Federal Register, OFAC RSS, and EUR-Lex.
* **What competitors do:**
  * SME tools (IncoDocs): Zero sanctions screening.
  * Enterprise tools (Descartes Visual Compliance, Kharon, Dow Jones Risk & Compliance): Screen against 500+ global sanctions lists, PEPs (Politically Exposed Persons), adverse media, military end-users, and daily updated beneficial ownership databases.
* **What to add to Aetra:**
  1. **PEP (Politically Exposed Persons) & Adverse Media Filter:**
     * Expand OpenSanctions query to flag if a company director is a government official, minister, or military officer.
  2. **Real-Time Automated SDN Delta Updates:**
     * Instead of just scraping RSS feeds, download the official daily OFAC SDN CSV/XML updates directly into your PostgreSQL database so screening is instantaneous even without external API calls.
  3. **False Positive Whitelisting:**
     * Add a feature to permanently whitelist a buyer or bank once a compliance officer marks it as "False Positive - Cleared", so the user isn't alerted repeatedly every time they open the deal.

---

### Feature 7: Cryptographic Compliance Certificate (RFC 3161 TSA)
* **What Aetra has today:** Cryptographic SHA-256 deal state snapshotting, RFC 3161 TimeStampReq sent to DigiCert / Sectigo, storing ASN.1 response tokens in database and Cloudflare R2, verifiable via OpenSSL.
* **What competitors do:**
  * Neither CargoWise, nor IncoDocs, nor SAP GTS provide native RFC 3161 timestamping for deal-level due diligence. This is a standout innovation.
* **What to add to Aetra:**
  1. **Built-In Public Web Verifier:**
     * Create a public page (`/verify-certificate/:hash`) with a file dropzone where a customs officer or bank manager can drag-and-drop the PDF and instantly see:
       * 🟢 *Cryptographic Proof Valid: DigiCert TSA timestamp verified.*
       * 🟢 *Timestamped at: 2026-10-25 14:32:10 UTC.*
       * 🟢 *Content Hash Match: 100% Unaltered.*
  2. **Replace Hardcoded ASN.1 Query with Robust Library:**
     * In `tsa_service.go`, use a battle-tested Go ASN.1 timestamping library (such as `github.com/digitorus/timestamp`) to handle nonces and varying TSA provider policies cleanly.

---

### Feature 8: Hybrid Trade Intelligence & FTA Tariff Calculator
* **What Aetra has today:** WITS (World Bank / UN Comtrade) API client for MFN vs FTA duty rate comparison and dollar savings calculation; UNCTAD NTM non-tariff measure alerts; Gemini AI scraper for trade agreement names and certificate types.
* **What competitors do:**
  * Descartes Customs Info / Thomson Reuters ONESOURCE: Real-time tariff databases down to the 10-digit national tariff line for 170+ countries, including specific duties, quotas, and anti-dumping rates.
* **What to add to Aetra:**
  1. **National Tariff Line Support (8 to 10 Digits):**
     * WITS works at the 6-digit international HS code level. But import duties are charged at the 8-to-10 digit level (e.g. India 8-digit ITC-HS, US 10-digit HTSUS, EU 10-digit TARIC).
     * Add an auto-suggest dropdown that helps the exporter pick the exact 8-digit code for their destination country.
  2. **Rules of Origin (RoO) Qualification Wizard:**
     * Just because an FTA exists does NOT mean your goods qualify! The goods must satisfy specific Rules of Origin (e.g., Regional Value Content >= 40%, or Change in Tariff Classification).
     * Add a simple 3-question wizard:
       * *"Are raw materials sourced locally or imported?"*
       * *"What is the domestic value addition percentage?"*
       * Wizard answers: 🟢 *Your goods qualify for 0% duty under India-UAE CEPA.*

---

### Feature 9: Red Flag & Sanctions Evasion Detection
* **What Aetra has today:** Pattern detection for high-risk transit hubs (`RF001`), sanctioned bank SWIFT locations (`RF002`), dual-use HS codes (`RF003`), and shadow fleet vessel flags (`RF004`).
* **What competitors do:**
  * Banks use $100,000+ Trade-Based Money Laundering (TBML) engines (Fircosoft, Quantexa, NetGuardians).
* **What to add to Aetra:**
  1. **Unit Price Outlier / Under-Invoicing Alert (TBML Rule):**
     * If an exporter enters steel coils at $200/MT when global market benchmark is $800/MT, flag an alert:
       * ⚠️ *Warning: Unit price is 75% below global market average. Customs will suspect under-invoicing to evade customs duties.*
  2. **Port Congestion & Sanctioned Port Warnings:**
     * Cross-reference loading and discharge ports against sanctioned ports (e.g. Crimean ports, Bandar Abbas, Tartus) and flag high-risk maritime chokepoints.

---

### Feature 10: Letter of Credit (LC) Compliance Verification
* **What Aetra has today:** Database structure for MT700 Swift fields, basic consistency check between deal data and LC requirements, and LC compliance audit report generation.
* **What competitors do:**
  * Traydstream, Enigio, Conpend: Automated AI engines that ingest scanned paper Letters of Credit, run full OCR, and cross-check 100+ UCP 600 rules across every scanned page in 3 minutes.
* **What to add to Aetra:**
  1. **PDF LC Uploader with Gemini Vision OCR:**
     * Allow the exporter to upload the raw PDF Letter of Credit issued by the foreign bank.
     * Use Gemini 1.5 Pro to automatically extract MT700 fields:
       * Field 40A (Form of LC), 31C (Date of Issue), 31D (Expiry), 44C (Latest Shipment Date), 45A (Description of Goods), 46A (Required Documents), 47A (Additional Conditions).
  2. **Automated Cross-Document Discrepancy Check:**
     * Compare the extracted LC description word-for-word against the generated Commercial Invoice and Bill of Lading.
     * Flag any difference: *"LC requires 'Hot Rolled Steel Coils Grade A36', but your Commercial Invoice says 'Steel Coils ASTM A36'. The negotiating bank will reject this discrepancy."*

---

### Feature 11: Multi-Modal Live Tracking (Ocean, Air, Container)
* **What Aetra has today:** AISStream WebSocket listener for live ocean vessel AIS coordinates, AirLabs API worker for flight radar, Terminal49 webhook receiver for container milestones.
* **What competitors do:**
  * Project44 / FourKites: End-to-end container tracking covering 98% of ocean carriers, predictive ETA calculation, rail tracking, and terminal gate appointment tracking.
* **What to add to Aetra:**
  1. **Vessel Name-to-MMSI Automatic Resolver (CRITICAL):**
     * Connect to a vessel registry API (or cache a database of vessels from IMO/ITU data) so when the user enters `"MSC ANNA"`, the backend automatically resolves MMSI `371813000` without asking the user.
  2. **Automated Carrier Container Scraper / Fallback:**
     * Exporters track containers using Carrier Code + Container Number (e.g. `MSCU1234567`). If Terminal49 API credits run out, integrate open-source carrier tracking scrapers for major lines (Maersk, MSC, Hapag-Lloyd, CMA CGM, COSCO).
  3. **Visual Interactive Map on Deal Workspace:**
     * Embed a live Leaflet / Mapbox map right on the Deal Workspace showing the vessel's current position, historical track, and animated distance-to-go.

---

### Feature 12: Buyer Collaboration & Public Deal Sharing
* **What Aetra has today:** Guest tokens (`/share/:token`), PIN authentication, interactive deal preview, digital document download pack, and buyer acknowledgment logging.
* **What competitors do:**
  * Most legacy software sends static email attachments.
  * Modern B2B portals allow two-way negotiation and document upload.
* **What to add to Aetra:**
  1. **Two-Way Document Upload for Foreign Buyers:**
     * Allow foreign buyers to upload their Import Permits, Tax Exemption Certificates, or signed Purchase Orders directly into the deal vault.
  2. **Live Chat / Clarification Thread:**
     * Add a simple, deal-specific message thread between exporter and foreign buyer right inside the shared portal.

---

### Feature 13: Technical Architecture & Production Stability
* **What Aetra has today:** Go backend, PostgreSQL, Redis/Asynq job queue, Angular 17+, Headless Chrome.
* **What to fix immediately to make it production-ready:**
  1. **Eliminate Hardcoded Localhost URLs:**
     * Move `http://localhost:4200` in `router.go` to an environment variable (`ALLOWED_ORIGINS`).
     * Move `http://localhost:8080/api` in frontend `api.service.ts` to `environment.ts` / `environment.prod.ts`.
  2. **Replace Free Gemini Key Cycling with Paid Tier:**
     * In `gemini_service.go`, replace the free-tier key rotation hack with a standard production Google Cloud Vertex AI or Gemini API key with enterprise quotas.
  3. **Add Comprehensive End-to-End Test Suite:**
     * Add automated Playwright / Cypress integration tests simulating: *Create Lead -> Add Product -> Set 30/70 TT Split -> Split Shipment -> Generate Proforma & Commercial Invoice -> Screen Sanctions -> Download PDF*.

---

# Part 3: The Strategic 3-Phase Roadmap

To transform Aetra from a brilliant, high-potential application into a commercial market leader that dominates the SME export market, follow this sequence:

```
┌────────────────────────────────────────────────────────────────────────┐
│                          AETRA UPGRADE ROADMAP                         │
├────────────────────────────────────────────────────────────────────────┤
│ PHASE 1: Immediate Market Hardening (Weeks 1 - 4)                      │
│ • Vessel Name → MMSI Auto-Resolver (unblocks real ocean tracking)      │
│ • Production URLs & Environment Config (removes localhost)             │
│ • Multi-Shipment Document Data Isolation (fixes split invoice totals)  │
│ • Public TSA Certificate Verification Page (/verify-certificate)       │
├────────────────────────────────────────────────────────────────────────┤
│ PHASE 2: High-Value Differentiators (Weeks 5 - 10)                     │
│ • AI Letter of Credit OCR (Gemini Vision extracts MT700 from PDF)      │
│ • One-Click Tax ID Check (EU VIES & India GSTIN/IEC APIs)              │
│ • E-Signature Integration (DocuSign/HelloSign countersign workflow)    │
│ • Two-Way Buyer Upload in Deal Share Portal                            │
├────────────────────────────────────────────────────────────────────────┤
│ PHASE 3: Enterprise Stickiness & Ecosystem (Weeks 11 - 18)             │
│ • Two-Way Accounting Sync (Tally Prime, Zoho Books, QuickBooks)       │
│ • Direct ICEGATE / Customs Filing API integration (India first)        │
│ • 8-to-10 Digit National Tariff Dropdown & Rules of Origin Wizard      │
│ • Multi-Currency Forex Gain/Loss Engine                                │
└────────────────────────────────────────────────────────────────────────┘
```

---

## Final Takeaway: The Clear Conclusion

* **Can you beat CargoWise, SAP GTS, or Flexport overall?**  
  **No.** You do not have customs clearing licenses in 50 countries, carrier space contracts, or 30-year-old enterprise ERP ledgers.
* **Can you beat IncoDocs, Shipping Solutions, and regional tools to win millions of SME exporters?**  
  **YES, absolutely.**  
  Your tech stack is faster, your UI is vastly superior, and your feature combination—**Split Payments + Headless Chrome Document Studio + OFAC 50% Ownership Graph + Cryptographic TSA Proof + Live AIS Tracking**—is something no other SME export software in the world offers at your price point.
