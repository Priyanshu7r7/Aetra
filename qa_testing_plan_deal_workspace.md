# QA Testing Plan: Deal Workspace

This document provides a comprehensive QA testing script for the Aetra deal workspace. Follow these steps sequentially to verify all features, edge cases, and UI consistencies.

## SECTION 1 — TEST ENVIRONMENT SETUP

Before starting the test, create a clean environment by following these steps:

1. **Create a Firm Account:**
   - Create a new firm account with the country set to India (IN).
   - Set `firm_country` to IN.
   - Fill in the IEC code in the correct format (5 letters + 4 digits + 1 letter, e.g., `ABCDE1234F`).
   - Fill in GSTIN and bank details.
   - Upload a test logo image (any PNG).
   - Upload a test stamp image.
   - Upload a test signature image.
   - Set the default currency to USD.

2. **Create a Test Lead:**
   - Contact Name: `QA Buyer`
   - Email: `qa@testbuyer.com`
   - Country: `UAE`

3. **Create a Test Deal:**
   - Create a deal on the "QA Buyer" lead with the following details:
     - Product Name: `ICUMSA 45 Sugar`
     - Category: `Agri Products`
     - Sub-category: `Sugar`
     - HS Code: `170199`
     - Origin Country: `India`
     - Destination Country: `UAE`
     - Incoterm: `FOB`
     - Loading Port: `Nhava Sheva`
     - Destination Port: `Jebel Ali`
     - Target Price: `420`
     - Currency: `USD`
     - Quantity: `5000`
     - Unit: `MT`
     - Validity: `30 Days`
     - Payment Method: `Letter of Credit`

*This setup gives a complete deal at Phase 1 with all fields populated. Record the URL of this deal workspace — all tests will run on this URL.*

---

## SECTION 2 — STICKY HEADER BAR TESTS

**Test ID H-01: Verify the header shows the correct product name "ICUMSA 45 Sugar".**
- **Expected:** Product name visible in the sticky bar.
- **Pass condition:** Correct text visible.
- **Fail condition:** Shows undefined, empty, or wrong product name.

**Test ID H-02: Verify the header shows the correct buyer name "QA Buyer".**
- **Expected:** Buyer name visible after the separator.
- **Pass condition:** Correct text visible.
- **Fail condition:** Shows undefined, empty, or wrong buyer name.

**Test ID H-03: Verify the phase badge shows "Phase 1 of 7 — Buyer Qualification".**
- **Expected:** Teal pill with correct text.
- **Pass condition:** Exact text matches.
- **Fail condition:** Shows wrong phase number, wrong name, or no badge.

**Test ID H-04: Verify the health score pill shows a number between 0 and 100 with "% health" suffix.**
- **Expected:** Score pill visible with correct colour (red below 40, amber 40-69, green 70+).
- **Pass condition:** Number renders, colour is correct for the value shown.
- **Fail condition:** Shows NaN, undefined, wrong colour, or no pill.

**Test ID H-05: Scroll down past the pipeline stepper and action card. Verify the sticky header remains visible and does not scroll away.**
- **Expected:** Header stays at top of viewport at all times.
- **Pass condition:** Header visible after scrolling 500px down.
- **Fail condition:** Header scrolls away with content.

**Test ID H-06: Click the back arrow button in the header.**
- **Expected:** Navigates to the lead detail page.
- **Pass condition:** URL changes to lead detail page for QA Buyer.
- **Fail condition:** Nothing happens, error, or wrong navigation.

---

## SECTION 3 — PIPELINE STEPPER TESTS

**Test ID S-01: Verify Phase 1 node shows the pulsing animation and is active.**
- **Expected:** Phase 1 circle has teal border and pulsing glow ring. Phase 1 name shows "Buyer Qualification" in white below the node.
- **Pass condition:** Animation visible, correct colour.
- **Fail condition:** No animation, wrong colour, no label.

**Test ID S-02: Verify phases 2 through 7 show as future state.**
- **Expected:** Dimmed circles with dashed border, phase names in grey.
- **Pass condition:** All future phases correctly dimmed.
- **Fail condition:** Any future phase shows as active or completed.

**Test ID S-03: Verify phases 2, 5, and 7 show the amber critical dot.**
- **Expected:** Small amber dot visible at top-right of Phase 2, Phase 5, and Phase 7 nodes only.
- **Pass condition:** Three amber dots present, no dots on phases 1, 3, 4, 6.
- **Fail condition:** Missing dots, wrong phases have dots, dots on wrong phases.

**Test ID S-04: Click Phase 3 node to view its details.**
- **Expected:** Phase detail panel updates to show "Pre-Shipment" heading. Phase 3 node gets a selection ring. Phase 1 remains the active (pulsing) node.
- **Pass condition:** Both the selected view and active phase show correctly and independently.
- **Fail condition:** Clicking Phase 3 changes the active pipeline stage, or the panel does not update.

**Test ID S-05: Click Phase 1 node after clicking Phase 3.**
- **Expected:** Phase detail panel returns to Phase 1 content. Phase 3 selection ring disappears.
- **Pass condition:** Panel correctly shows Phase 1 content again.
- **Fail condition:** Panel still shows Phase 3, or both phases appear selected.

**Test ID S-06: Verify bottom summary line shows "0 phases complete · 0 documents verified · Health [score]%".**
- **Expected:** Correct counts shown, health score matches the header pill value.
- **Pass condition:** All three values accurate and consistent.
- **Fail condition:** Wrong counts, inconsistent health score.

---

## SECTION 4 — PRIMARY ACTION CARD TESTS

**Test ID A-01 (Condition 1): With Phase 1 active and no PI generated, verify the action card shows "Generate your Proforma Invoice" with a teal Generate PI button.**
- **Expected:** Teal card with correct title and button.
- **Pass condition:** Title matches, button visible and teal.
- **Fail condition:** Wrong title, wrong colour, no button, or wrong condition shown.

**Test ID A-02: Click the "Generate PI" button.**
- **Expected:** Button shows spinner during generation. After success, card transitions to Condition 2 state — "Finalise your Proforma Invoice" in amber.
- **Pass condition:** Spinner shows during loading. Card state updates to Condition 2 after success.
- **Fail condition:** No spinner, nothing happens, or card does not update.

**Test ID A-03 (Condition 2): Verify the action card now shows "Finalise your Proforma Invoice" with amber styling.**
- **Expected:** Amber card with Finalise PI button.
- **Pass condition:** Amber background and border, correct title.
- **Fail condition:** Still shows Condition 1, wrong colour.

**Test ID A-04: Click "Finalise PI" button.**
- **Expected:** Spinner shows. After success, card transitions to Condition 3 — "PI finalised — confirm and move to payment" in green.
- **Pass condition:** Spinner shows, card updates to Condition 3 after success.
- **Fail condition:** No spinner, nothing happens, card stays at Condition 2.

**Test ID A-05 (Condition 3): Verify the green card shows "Advance to Phase 2 →" button.**
- **Expected:** Green card, correct text, teal/green advance button.
- **Pass condition:** Correct state shown.
- **Fail condition:** Wrong state, wrong colour.

**Test ID A-06: Click "Advance to Phase 2 →".**
- **Expected:** Stage advances, stepper updates Phase 1 to completed (checkmark) and Phase 2 to active (pulsing). Action card transitions to Condition 4 "Select how your buyer will pay".
- **Pass condition:** Stage advances, stepper updates, action card updates.
- **Fail condition:** Any one of the three fails to update.

**Test ID A-07 (Condition 4): Verify "Select how your buyer will pay" shows with blue styling.**
- **Expected:** Blue card, Set payment method button scrolls to the payment method selector.
- **Pass condition:** Blue card shows, button scrolls correctly.
- **Fail condition:** Wrong colour, button does nothing.

**Test ID A-08: In the payment method selector inside the phase panel, click "Letter of Credit".**
- **Expected:** payment_method saved. Action card transitions to Condition 5 "Upload Letter of Credit when received" in amber.
- **Pass condition:** Condition 5 shows correctly after selection.
- **Fail condition:** Card does not update, wrong condition shows.

**Test ID A-09 (Condition 5): Click "Upload LC" button.**
- **Expected:** File picker opens. Select any PDF file. Upload completes. Action card transitions to Condition 6 "Payment confirmed — move to pre-shipment" in green.
- **Pass condition:** File picker opens, upload completes, card updates to Condition 6.
- **Fail condition:** File picker does not open, upload fails, card does not update.

**Test ID A-10 (Condition 9 — Phase 5): Advance the deal to Phase 5. Verify the action card shows "Upload the Bill of Lading immediately" with red styling.**
- **Expected:** Red card visible.
- **Pass condition:** Red card with correct text.
- **Fail condition:** Wrong phase, wrong colour, wrong text.

**Test ID A-11: Click "Upload BL" button.**
- **Expected:** File picker opens targeting the `bill_of_lading` vault slot.
- **Pass condition:** File picker opens, file uploads to correct slot.
- **Fail condition:** File picker does not open, uploads to wrong slot.

**Test ID A-12 (Condition 12 — Deal Closed): Advance the deal through all 7 phases and mark payment received. Verify the action card shows the green closed state with a checkmark SVG and no button.**
- **Expected:** Green card, "Payment received — this deal is closed" title, green checkmark SVG on the right, no button.
- **Pass condition:** Checkmark visible, no button present.
- **Fail condition:** Button still shows, checkmark missing, "Phase 8 of 7" text appears anywhere.

---

## SECTION 5 — PHASE DETAIL PANEL TESTS

**Test ID P-01: With Phase 1 active, verify the panel header shows "Buyer Qualification" and the "Your current phase" teal badge.**
- **Expected:** Correct heading and badge.
- **Pass condition:** Both visible and correct.
- **Fail condition:** Wrong text or wrong badge.

**Test ID P-02: Verify the phase description block shows the correct plain-English description for Phase 1.**
- **Expected:** The Phase 1 description text starting with "You have a buyer interested in your product."
- **Pass condition:** Correct description shown.
- **Fail condition:** Empty, wrong phase description, or "undefined" text.

**Test ID P-03: Verify the Phase 1 checklist shows three items.**
- **Expected:** Items: "Send quotation to buyer", "Generate Proforma Invoice", "PI finalised and accepted by buyer". All three visible. First two unchecked. Third item only shown after PI exists.
- **Pass condition:** Correct items shown in correct state.
- **Fail condition:** Missing items, wrong items, all items checked when they should not be.

**Test ID P-04: Click Phase 3 in the stepper to view it while Phase 1 is active.**
- **Expected:** Panel header shows "Pre-Shipment" with "Upcoming" grey badge. Notice block appears: "You are viewing Phase 3 — Pre-Shipment. Your active phase is Phase 1." No advance or revert buttons visible.
- **Pass condition:** All three elements present.
- **Fail condition:** Advance button visible, wrong badge, no notice block.

**Test ID P-05: Click Phase 1 node to return to active phase view.**
- **Expected:** Notice block disappears. "Your current phase" badge returns. Advance and revert buttons visible.
- **Pass condition:** Returns to normal active phase view.
- **Fail condition:** Notice block remains, buttons missing.

**Test ID P-06: With Phase 1 active, verify the REVERT button is NOT visible.**
- **Expected:** No revert button rendered anywhere in the panel (Phase 1 has no previous phase).
- **Pass condition:** Revert button absent.
- **Fail condition:** Revert button visible but disabled, or visible and broken.

**Test ID P-07: Advance to Phase 2. Now verify the REVERT button shows "← Back to Buyer Qualification".**
- **Expected:** Revert button visible with correct label.
- **Pass condition:** Button visible, correct text.
- **Fail condition:** Button missing, wrong label.

**Test ID P-08: Click the REVERT button.**
- **Expected:** Inline confirmation block appears with warning text and two buttons "Yes, revert stage" and "Cancel".
- **Pass condition:** Inline block appears correctly in place.
- **Fail condition:** Modal opens, page navigates, nothing happens, browser alert appears.

**Test ID P-09: Click "Cancel" in the revert confirmation.**
- **Expected:** Block hides. Stage stays at Phase 2.
- **Pass condition:** Block hidden, stage unchanged.
- **Fail condition:** Block remains, stage reverts despite cancel.

**Test ID P-10: Click REVERT button again, then click "Yes, revert stage".**
- **Expected:** Stage reverts to Phase 1. Stepper updates. Action card updates. Confirmation block hides.
- **Pass condition:** All three UI elements update correctly.
- **Fail condition:** Stage does not revert, or UI does not update.

**Test ID P-11: Verify the ADVANCE button is disabled when required checklist items are not met.**
- **Expected:** Grey disabled button (cursor not-allowed) with tooltip "Complete all required steps above to advance" on hover.
- **Pass condition:** Button is non-interactive, tooltip shows on hover.
- **Fail condition:** Button is clickable when requirements not met.

**Test ID P-12: Complete all required Phase 1 checklist items.**
- **Expected:** ADVANCE button becomes active (teal).
- **Pass condition:** Teal button, cursor pointer, clickable.
- **Fail condition:** Button stays grey despite requirements being met.

**Test ID P-13: Verify the document cards for Phase 1.**
- **Expected:** Shows Quotation (optional not uploaded), Proforma Invoice (generated or finalised), Sales Contract (required missing).
- **Pass condition:** States match actual document existence.
- **Fail condition:** All cards show wrong state, or states do not update after generation.

---

## SECTION 6 — DOCUMENTS HUB TESTS

**Test ID D-01: Verify seven phase tabs are visible and current active phase tab is pre-selected.**
- **Expected:** Seven tabs, correct tab active.
- **Pass condition:** Seven tabs present, correct one highlighted.
- **Fail condition:** Wrong number of tabs, wrong tab pre-selected.

**Test ID D-02: Click each of the seven phase tabs. Verify the document grid updates.**
- **Expected:**
  - **Phase 1:** Quotation, PI, Sales Contract
  - **Phase 2:** LC, LC Compliance Report
  - **Phase 3:** Inspection cert, Phytosanitary, Packing List, Shipping Instructions
  - **Phase 4:** Shipping Bill, e-Way Bill (India only)
  - **Phase 5:** BL Draft, Final BL
  - **Phase 6:** Commercial Invoice, Certificate of Origin, Non-DG, Insurance
  - **Phase 7:** Bank Cover Letter, Bill of Exchange, eBRC (India only)
- **Pass condition:** Each tab shows correct document list.
- **Fail condition:** Wrong documents, missing documents, or grid does not update.

**Test ID D-03: Verify the e-Way Bill slot is visible on Phase 4 tab (firm country is India).**
- **Expected:** e-Way Bill card present in Phase 4 grid.
- **Pass condition:** Card visible.
- **Fail condition:** Card missing for Indian firm.

**Test ID D-04: Change the test firm's `firm_country` to "US" temporarily. Reload the deal workspace.**
- **Expected:** India-only slots hidden for non-Indian firm. e-Way Bill absent from Phase 4, eBRC absent from Phase 7.
- **Pass condition:** Slots absent.
- **Fail condition:** India-only slots still visible for non-Indian firm.
*(Reset `firm_country` back to `IN` after this test.)*

**Test ID D-05: Click the Generate button on the Quotation card in the Phase 1 tab.**
- **Expected:** Button shows spinner during generation. Card updates to Draft state after success.
- **Pass condition:** Generation succeeds, card shows Draft badge.
- **Fail condition:** Nothing happens, error, card does not update.

**Test ID D-06: Verify the phase tab colour dots update correctly.**
- **Expected:** Phase 1 tab should show a red dot before all required documents are verified, and green dot after.
- **Pass condition:** Red when incomplete, green when all verified.
- **Fail condition:** Dot stays same colour regardless of state.

---

## SECTION 7 — ACTIVITY LOG TESTS

**Test ID L-01: Verify the activity log form is COLLAPSED by default when the workspace loads.**
- **Expected:** Only 5 quick-log pills visible. Full form hidden.
- **Pass condition:** Collapsed state on load.
- **Fail condition:** Full form always visible on load.

**Test ID L-02: Click the "📞 Called buyer" quick-log pill.**
- **Expected:** Full form expands. Platform dropdown pre-set to "Phone Call". Summary field pre-filled with "Called buyer. " and cursor positioned at end.
- **Pass condition:** All three things correct.
- **Fail condition:** Form does not expand, platform not pre-set, summary not pre-filled.

**Test ID L-03: Click "Just now" date chip.**
- **Expected:** Datetime updates to current time formatted as (e.g., "22 May 2026 · 10:30 PM").
- **Pass condition:** Correct format, current time.
- **Fail condition:** Wrong format (MM/DD/YYYY), wrong time, chip does nothing.

**Test ID L-04: Type "Called buyer about LC opening date" in the summary field. Click "Log activity" button.**
- **Expected:** Button shows "Logging..." with spinner. After success: toast notification appears, activity appears in history panel, form collapses back to pills-only state, summary field clears.
- **Pass condition:** All four things happen.
- **Fail condition:** Any one fails (no spinner, no toast, activity not in list, form stays open).

**Test ID L-05: Click the logged activity entry in the history panel.**
- **Expected:** Entry expands to show full summary text and any remarks or follow-up data.
- **Pass condition:** Entry expands smoothly.
- **Fail condition:** Entry does not expand, or expand causes layout shift.

**Test ID L-06: Click the activity entry again.**
- **Expected:** Entry collapses.
- **Pass condition:** Entry collapses.
- **Fail condition:** Entry stays expanded.

**Test ID L-07: Type "LC" in the activity history search input.**
- **Expected:** Only activities containing "LC" in their summary or remarks appear. Other activities are hidden.
- **Pass condition:** Filtering works correctly.
- **Fail condition:** All activities still show, or no activities show.

**Test ID L-08: Click "WhatsApp" filter chip.**
- **Expected:** Only activities with platform "WhatsApp" shown. "Called buyer..." activity is hidden.
- **Pass condition:** Filter works.
- **Fail condition:** Filter does nothing.

**Test ID L-09: Verify the system milestone activity "Milestone Reached: Payment Arrangement".**
- **Expected:** Shows with blue left border and `[MILESTONE]` or `[SYSTEM]` badge.
- **Pass condition:** Visually distinct from user activities.
- **Fail condition:** Same appearance as user activities.

**Test ID L-10: Click "Export diary PDF →" link.**
- **Expected:** Button shows "Exporting..." text. PDF downloads to the browser with filename (e.g., `Aetra_DealDiary_ICUMSA_45_Sugar_2026-05-22.pdf`).
- **Pass condition:** PDF downloads successfully.
- **Fail condition:** 500 error, nothing happens, wrong filename.

---

## SECTION 8 — PHASE 8 / DEAL CLOSED STATE TESTS

**Test ID C-01: Advance the deal through all 7 phases and mark payment received to reach the closed state.**
- **Expected:** No "Phase 8 of 7" text appears anywhere on the page.
- **Pass condition:** "Phase 8 of 7" is never rendered anywhere.
- **Fail condition:** "Phase 8 of 7" appears in header, title, or anywhere.

**Test ID C-02: Verify the header pill shows "Deal Closed ✓" in green.**
- **Expected:** Green pill with "Deal Closed ✓" text.
- **Pass condition:** Correct text and colour.
- **Fail condition:** Shows "Phase 8 of 7 —" or empty phase name.

**Test ID C-03: Verify the action card shows "Payment received — this deal is closed".**
- **Expected:** Green checkmark SVG and NO button.
- **Pass condition:** SVG checkmark rendered, no button element.
- **Fail condition:** Button present (even if blank), checkmark missing, "undefined in progress" text shows.

**Test ID C-04: Verify the pipeline stepper shows all 7 nodes in completed (checkmark) state.**
- **Expected:** Seven teal circles with white checkmarks. No pulsing animation on any node.
- **Pass condition:** All 7 completed correctly.
- **Fail condition:** Phase 8 node appears, pulsing still shows.

**Test ID C-05: Verify the phase detail panel shows the closed state.**
- **Expected:** Large checkmark, "This deal is complete" heading, description text, "View all documents" and "Export deal diary PDF" buttons.
- **Pass condition:** Both elements present.
- **Fail condition:** Empty panel, or checklist and document cards showing blank.

**Test ID C-06: Click a specific phase node (e.g., Phase 3) in the stepper while deal is closed.**
- **Expected:** Phase detail panel updates to show Phase 3's historical data — its completed checklist items and verified documents.
- **Pass condition:** Phase 3 data shown correctly.
- **Fail condition:** Error, blank panel, or closed state still shows.

**Test ID C-07: Click the help icon (?) in the sticky header while deal is closed.**
- **Expected:** Help drawer opens with "Deal Complete — What happens now?" content, NOT Phase 1 content.
- **Pass condition:** Correct closed-state help content shown.
- **Fail condition:** Shows Phase 1 help content or empty drawer.

---

## SECTION 9 — THREE BOTTOM ACCORDIONS TESTS

**Test ID AC-01: Verify all three accordions are CLOSED by default when the workspace loads.**
- **Expected:** P&L, Trade Lane Compliance, and Deal Notes all collapsed.
- **Pass condition:** Three closed accordion bars visible.
- **Fail condition:** Any accordion open on load.

**Test ID AC-02: Verify P&L accordion header shows preview text "No costs entered — click to track your profit margin" when no costs exist.**
- **Expected:** Preview text visible without opening accordion.
- **Pass condition:** Preview text correct.
- **Fail condition:** Empty header, or wrong preview text.

**Test ID AC-03: Click P&L accordion to open it. Click "Edit Costs". Enter cost of goods 350000. Click "Save Costs".**
- **Expected:** Total costs update in real time. Margin percentage recalculates. Accordion header preview updates to show revenue and margin without closing and reopening.
- **Pass condition:** Real-time update works.
- **Fail condition:** Values do not update without page reload.

**Test ID AC-04: Verify Trade Lane Compliance accordion header shows "2 requirements for India → United Arab Emirates" (or similar based on deal countries).**
- **Expected:** Route and requirements count visible in header.
- **Pass condition:** Correct text shown.
- **Fail condition:** Empty header, or countries not detected.

**Test ID AC-05: Click Trade Lane Compliance accordion.**
- **Expected:** Advisory notes and required documents are shown correctly for the India → UAE trade lane.
- **Pass condition:** Rules visible.
- **Fail condition:** Empty body, error message.

**Test ID AC-06: Click Deal Notes accordion. Type "Test note for QA". Wait 1.5 seconds.**
- **Expected:** "Saving..." then "Saved ✓" appears without clicking any save button.
- **Pass condition:** Auto-save triggers after 1.5 seconds of no typing.
- **Fail condition:** No auto-save, requires button click, or "Saved" never appears.

---

## SECTION 10 — TOAST NOTIFICATIONS TESTS

**Test ID T-01: Perform any successful action (generate a document, log an activity, verify a document).**
- **Expected:** Toast slides in from right, shows correct message, disappears after 3.5 seconds.
- **Pass condition:** Toast visible, correct message, auto-dismisses.
- **Fail condition:** No toast, toast in wrong position, toast does not dismiss.

**Test ID T-02: Hover over a toast while it is visible.**
- **Expected:** Auto-dismiss timer pauses. Toast remains until mouse leaves.
- **Pass condition:** Toast stays during hover.
- **Fail condition:** Toast dismisses during hover.

**Test ID T-03: Click the × button on a toast.**
- **Expected:** Toast immediately dismisses.
- **Pass condition:** Toast hides instantly.
- **Fail condition:** × button does nothing.

---

## SECTION 11 — RESPONSIVE AND MOBILE TESTS

**Test ID M-01: Open the workspace in browser developer tools at 390px width (iPhone 14 size).**
- **Expected:** Sticky header is readable and does not overflow. Header shows product name and phase badge. Buyer name and icon buttons are hidden.
- **Pass condition:** No horizontal overflow, key info visible.
- **Fail condition:** Content overflows, header breaks layout.

**Test ID M-02: At 390px width, verify the pipeline stepper switches to vertical layout.**
- **Expected:** Seven phases stacked vertically with connecting lines on the left.
- **Pass condition:** Vertical layout renders correctly.
- **Fail condition:** Horizontal stepper crammed into 390px width, overlapping text.

**Test ID M-03: At 390px width, verify the activity log stacks vertically.**
- **Expected:** Single-column layout (form on top, history below).
- **Pass condition:** No side-by-side columns on mobile.
- **Fail condition:** Side-by-side columns forced on mobile causing overflow.

---

## SECTION 12 — RECORDING RESULTS

After completing all tests, record results in this table format. Create a new file called `qa_results_[date].md` and fill it in:

| Test ID | Description | Result (Pass/Fail) | Observed behaviour if Fail | Priority |
| :--- | :--- | :--- | :--- | :--- |
| H-01 | Header product name | | | |
| H-02 | Header buyer name | | | |
| H-03 | Phase badge | | | |
| H-04 | Health score pill | | | |
| H-05 | Header sticky scroll | | | |
| H-06 | Header back button | | | |
| S-01 | Phase 1 pulsing state | | | |
| S-02 | Future phases dimming | | | |
| S-03 | Amber critical dots | | | |
| S-04 | Phase 3 view selection | | | |
| S-05 | Return to Phase 1 view | | | |
| S-06 | Bottom summary line | | | |
| A-01 | Cond 1 - Action card state | | | |
| A-02 | Generate PI button action | | | |
| A-03 | Cond 2 - Action card state | | | |
| A-04 | Finalise PI button action | | | |
| A-05 | Cond 3 - Action card state | | | |
| A-06 | Advance to Phase 2 action | | | |
| A-07 | Cond 4 - Action card state | | | |
| A-08 | Payment method selection | | | |
| A-09 | Cond 5 - Action card state | | | |
| A-10 | Cond 9 - Action card state | | | |
| A-11 | Upload BL button action | | | |
| A-12 | Cond 12 - Action card state | | | |
| P-01 | Phase 1 panel header | | | |
| P-02 | Phase 1 description block | | | |
| P-03 | Phase 1 checklist items | | | |
| P-04 | Phase 3 panel view active | | | |
| P-05 | Return to Phase 1 view | | | |
| P-06 | Revert button hidden | | | |
| P-07 | Revert button shows | | | |
| P-08 | Revert button confirmation | | | |
| P-09 | Cancel revert confirmation | | | |
| P-10 | Execute revert phase | | | |
| P-11 | Advance button disabled | | | |
| P-12 | Advance button enabled | | | |
| P-13 | Document cards state | | | |
| D-01 | Phase tabs visibility | | | |
| D-02 | Phase tabs document grid | | | |
| D-03 | e-Way Bill slot (IN) | | | |
| D-04 | e-Way/eBRC slots hidden (US) | | | |
| D-05 | Generate document action | | | |
| D-06 | Tab dot colours | | | |
| L-01 | Activity form collapsed | | | |
| L-02 | Quick-log pill action | | | |
| L-03 | Datetime shortcut | | | |
| L-04 | Submit activity log | | | |
| L-05 | Expand activity entry | | | |
| L-06 | Collapse activity entry | | | |
| L-07 | Search activities | | | |
| L-08 | Filter activities | | | |
| L-09 | System milestone badge | | | |
| L-10 | Export diary PDF action | | | |
| C-01 | Phase 8 label hidden | | | |
| C-02 | Deal Closed header pill | | | |
| C-03 | Closed action card | | | |
| C-04 | Stepper completed state | | | |
| C-05 | Closed phase detail panel | | | |
| C-06 | Historical phase view | | | |
| C-07 | Closed state help drawer | | | |
| AC-01 | Accordions collapsed init | | | |
| AC-02 | P&L empty state preview | | | |
| AC-03 | P&L real-time updates | | | |
| AC-04 | Compliance header count | | | |
| AC-05 | Compliance rules body | | | |
| AC-06 | Deal Notes auto-save | | | |
| T-01 | Toast shows & dismisses | | | |
| T-02 | Toast pause on hover | | | |
| T-03 | Toast manual dismiss | | | |
| M-01 | Mobile sticky header | | | |
| M-02 | Mobile vertical stepper | | | |
| M-03 | Mobile activity log layout | | | |

*Mark Priority as: Critical (blocks core workflow), High (significant UX issue), Medium (cosmetic or minor), Low (nice to have).*

**After recording all results, list all Failed tests grouped by priority at the top of the results file.**
