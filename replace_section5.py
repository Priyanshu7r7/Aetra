import re

content = """
## SECTION 5 — The "God-Tier" Rocksolid Features (Pure Operational Leverage)

> **The Reality Check:** Calculators and expiry trackers are nice utilities, but they don't change the game. To build a billion-dollar platform, you must solve the fundamental, bloody problems of export: **Information Asymmetry, Execution Chaos, and Cash Flow.**
>
> Here are 4 "OG" paradigm-shifting features. They require zero external APIs. They cost $0 to build. They use data Aetra already possesses. And absolutely nobody in the global EXIM SaaS market is doing them.

---

````carousel
### 🚀 OG FEATURE 1: Crowdsourced Freight Rate Benchmark (The Black Market Killer)

**The Bloody Problem:** 
Ocean freight is a dark market. Exporters get ripped off by freight forwarders every single day because they have no idea what the "actual" market rate is. An exporter in Mumbai might pay $600 for a container to Dubai, while the guy next door pays $400. The forwarder pockets the $200 spread. Exporters lose thousands of dollars simply due to information asymmetry.

**The Smart, Rocksolid Solution:** 
Aetra has a multi-tenant database. Thousands of deals flow through it. Aetra already captures the `loading_port`, `destination_port`, `container_type`, and the actual `freight_cost` paid in the `DealCosts` model.

Aetra anonymizes and aggregates this data. When an exporter creates a deal from "Nhava Sheva to Jebel Ali" for a 20ft container, Aetra queries the database for the 14-day trailing average of what *other Aetra users* actually paid for that exact route.

**✅ What Your Customer Gets:**
> The exporter's forwarder quotes $650 for a container. Aetra flashes: *"📊 Aetra Network Benchmark: The average rate paid by exporters on this route this week is $480."* Armed with hard data, the exporter replies to the forwarder: *"The market rate is $480, match it or I use someone else."* Aetra just saved the exporter $170 on a single shipment. Over a year, this feature alone saves an exporter ₹10–20 Lakh. **It destroys the forwarder's information advantage. It is pure data leverage.**
<!-- slide -->
### 🚀 OG FEATURE 2: The Multi-Player "Vendor Room" (Zero-WhatsApp Execution)

**The Bloody Problem:** 
EXIM software tracks the shipment, but the *actual execution* happens in a chaotic nightmare of WhatsApp groups and email threads between the Exporter, the CHA (Customs Broker), and the Freight Forwarder. "Send me the Draft BL." "Here is the Shipping Bill." "Can you fix the weight?" Documents get lost, versions get confused, and the exporter spends 4 hours a day just forwarding PDFs between vendors.

**The Smart, Rocksolid Solution:** 
Stop trying to make the exporter do all the data entry. Instead, Aetra generates a unique, secure, password-less **"Vendor Access Link"** for every deal. 

The exporter pastes this link to their CHA and Forwarder on WhatsApp. When the vendors click it, they see a stripped-down, mobile-friendly webpage. 
- The CHA sees the Commercial Invoice/Packing List and has an upload button: *[Upload Shipping Bill]*. 
- The Forwarder sees the container details and has an upload button: *[Upload Draft BL]*.

**✅ What Your Customer Gets:**
> The exporter creates the deal and sends the link. They go to sleep. Overnight, the Forwarder uploads the Draft BL directly into the Aetra Vendor Room. Aetra automatically extracts the data, updates the `LeadProduct` record, and saves the PDF to the Vault. The CHA uploads the Shipping Bill, and the exact same thing happens. The exporter wakes up to a fully updated deal board without having sent a single email. **Aetra becomes a multi-player operating system (like Google Docs or Figma) for trade execution.**
<!-- slide -->
### 🚀 OG FEATURE 3: Reverse-Auction Freight Procurement 

**The Bloody Problem:** 
To get the best freight rate, an exporter must email or WhatsApp 4 different forwarders with the cargo dimensions, weight, port of loading, and destination. Then they wait for 4 different replies, which come in different formats, scattered across different chat apps. It is a slow, manual procurement nightmare.

**The Smart, Rocksolid Solution:** 
Since Aetra already holds the cargo details (CBM, weight, ports, dates), Aetra generates a **"Freight RFQ (Request for Quote) Link"**.

The exporter blasts this single link to 5 forwarders. The forwarder clicks the link, sees the cargo specs, and sees an input box: *[Enter Your Best Price USD]*. When the forwarders submit their prices, the bids populate instantaneously into a unified bidding table inside the Aetra Deal Workspace.

**✅ What Your Customer Gets:**
> The exporter clicks "Generate RFQ", sends it to 5 forwarders, and watches their Aetra dashboard. Over the next hour, bids pop up: $1,200... $1,150... $1,100. Aetra highlights the lowest bid in green. The exporter clicks "Accept", and the winning forwarder gets an automated email awarding them the shipment. **You just gave a small SME exporter the automated procurement power of a Fortune 500 company. Zero external APIs. Pure workflow automation.**
<!-- slide -->
### 🚀 OG FEATURE 4: Predictive Cash-Flow & Capital Lock-Up Engine

**The Bloody Problem:** 
Exporters don't go bankrupt because they aren't profitable; they go bankrupt because they run out of cash. Money is locked up in raw materials, freight costs, delayed buyer payments, and pending government refunds for 90–150 days. EXIM software tells the logistics manager where the box is, but it tells the CEO *nothing* about business survival.

**The Smart, Rocksolid Solution:** 
Aetra tracks pipeline stages (`StageHistory`) and `DealCosts`. Aetra can mathematically project the cash cycle for every single deal:
- **Cash Out:** Supplier payment (Stage 2), Freight payment (Stage 6)
- **Cash In:** Buyer Payment (Stage 8), Duty Drawback/GST Refund (90 days after Stage 6)

Aetra aggregates this timeline across ALL active deals in the firm to create a **Rolling Cash Flow Forecast Graph**.

**✅ What Your Customer Gets:**
> The CEO logs into Aetra. Instead of just seeing "15 Active Deals," they see a red line on a chart: *"🚨 Cash Flow Alert: Based on your pipeline, you have ₹80 Lakh in payables (freight + suppliers) next month, but only ₹30 Lakh in scheduled receivables. You will face a working capital crisis in Week 3 of November."* The CEO immediately pushes buyers for early payment or secures short-term financing. **You just elevated Aetra from a logistics tracker to a CFO-level survival tool. It becomes the most important software the business owns.**
````

---

### Why These Are "God-Tier" Features

These features are not "noise" or "calculators." They fundamentally alter the power dynamics of international trade.

1. **They attack the bottom line:** Destroying forwarder margins and enabling reverse auctions directly impacts the exporter's profitability on every single shipment.
2. **They eliminate operational friction:** The Vendor Room kills the email/WhatsApp chain entirely, outsourcing data entry to the vendors.
3. **They elevate the software's value:** The Cash Flow Engine turns Aetra into a strategic financial tool for the business owner, not just a data entry tool for the documentation clerk.

None of the 15 competitors you are fighting have built these because they are obsessed with integrating with customs portals and enterprise ERPs. They have completely forgotten the human chaos of SME exporting. Building these 4 features makes Aetra a monopoly in the SME space.
"""

with open('/home/yakuza/.gemini/antigravity-ide/brain/daa29625-f845-4450-80be-9b8c10d222b8/aetra_godmode_market_audit.md', 'r') as f:
    text = f.read()

# We need to replace everything from "## SECTION 5 — The "Nobody Has This" Features" to the end of the file.
parts = text.split('## SECTION 5 — The "Nobody Has This" Features')
new_text = parts[0] + content

with open('/home/yakuza/.gemini/antigravity-ide/brain/daa29625-f845-4450-80be-9b8c10d222b8/aetra_godmode_market_audit.md', 'w') as f:
    f.write(new_text)

