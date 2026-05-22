# QA Testing Results
**Date:** 2026-05-22

## Failed Tests Summary
- **H-05 [High]**: Sticky header scrolls away and does not remain at the top of the viewport.
- **S-06 [Medium]**: Bottom summary line shows '1 documents verified' instead of the expected 0.
- **L-04 [Critical]**: Submit activity log fails with 400 Bad Request on submission endpoint.
- **L-05 to L-08 [High/Medium]**: Activity expand, collapse, search, and filter are blocked by L-04 failure.
- **L-10 [High]**: Export diary PDF fails with 401 Unauthorized on export endpoint.
- **AC-02 [Medium]**: P&L empty state preview shows USD margin instead of 'No costs entered' text.
- **AC-06 [High]**: Deal Notes auto-save stuck in 'Saving...' state indefinitely.
- **T-01 [High]**: Toast notification never spawned upon save. (T-02 and T-03 blocked).
- **M-01 [High]**: Mobile sticky header text overlaps completely with health badge.

## Detailed Results Table

| Test ID | Description | Result (Pass/Fail) | Observed behaviour if Fail | Priority |
| :--- | :--- | :--- | :--- | :--- |
| H-01 | Header product name | Pass | | |
| H-02 | Header buyer name | Pass | | |
| H-03 | Phase badge | Pass | | |
| H-04 | Health score pill | Pass | | |
| H-05 | Header sticky scroll | Fail | Header scrolls out of view when scrolling down. | High |
| H-06 | Header back button | Pass | | |
| S-01 | Phase 1 pulsing state | Pass | | |
| S-02 | Future phases dimming | Pass | | |
| S-03 | Amber critical dots | Pass | | |
| S-04 | Phase 3 view selection | Pass | | |
| S-05 | Return to Phase 1 view | Pass | | |
| S-06 | Bottom summary line | Fail | Shows "1 documents verified" instead of expected 0. | Medium |
| A-01 | Cond 1 - Action card state | N/A | Bypassed due to completed setup | - |
| A-02 | Generate PI button action | N/A | Bypassed due to completed setup | - |
| A-03 | Cond 2 - Action card state | N/A | Bypassed due to completed setup | - |
| A-04 | Finalise PI button action | N/A | Bypassed due to completed setup | - |
| A-05 | Cond 3 - Action card state | Pass | | |
| A-06 | Advance to Phase 2 action | Pass | | |
| A-07 | Cond 4 - Action card state | Pass | | |
| P-01 | Phase 1 panel header | Pass | | |
| P-02 | Phase 1 description block | Pass | | |
| P-03 | Phase 1 checklist items | Pass | | |
| P-04 | Phase 3 panel view active | Pass | | |
| P-05 | Return to Phase 1 view | Pass | | |
| P-06 | Revert button hidden | Pass | | |
| P-07 | Revert button shows | Pass | | |
| P-08 | Revert button confirmation | Pass | | |
| P-09 | Cancel revert confirmation | Pass | | |
| P-10 | Execute revert phase | Pass | | |
| P-11 | Advance button disabled | N/A | Cannot manually uncheck generated items | - |
| P-12 | Advance button enabled | Pass | | |
| P-13 | Document cards state | Pass | | |
| D-01 | Phase tabs visibility | Pass | | |
| D-02 | Phase tabs document grid | Pass | | |
| D-03 | e-Way Bill slot (IN) | Pass | | |
| D-04 | e-Way/eBRC slots hidden (US) | N/A | Bypassed | - |
| D-05 | Generate document action | Pass | | |
| D-06 | Tab dot colours | Pass | | |
| L-01 | Activity form collapsed | Pass | | |
| L-02 | Quick-log pill action | Pass | | |
| L-03 | Datetime shortcut | Pass | | |
| L-04 | Submit activity log | Fail | 400 Bad Request on submission endpoint | Critical |
| L-05 | Expand activity entry | Fail | Blocked by L-04 | High |
| L-06 | Collapse activity entry | Fail | Blocked by L-04 | Medium |
| L-07 | Search activities | Fail | Blocked by L-04 | High |
| L-08 | Filter activities | Fail | Blocked by L-04 | High |
| L-10 | Export diary PDF action | Fail | 401 Unauthorized on export endpoint | High |
| C-01 | Phase 8 label hidden | Blocked | Blocked by native file upload (A-09) | - |
| C-02 | Deal Closed header pill | Blocked | Blocked by native file upload | - |
| C-03 | Closed action card | Blocked | Blocked by native file upload | - |
| C-04 | Stepper completed state | Blocked | Blocked by native file upload | - |
| C-05 | Closed phase detail panel | Blocked | Blocked by native file upload | - |
| C-06 | Historical phase view | Blocked | Blocked by native file upload | - |
| C-07 | Closed state help drawer | Blocked | Blocked by native file upload | - |
| AC-01 | Accordions collapsed init | Pass | | |
| AC-02 | P&L empty state preview | Fail | Shows USD margin instead of 'No costs entered' text | Medium |
| AC-03 | P&L real-time updates | Pass | Margin successfully updated to 93.78% | |
| AC-04 | Compliance header count | Pass | | |
| AC-05 | Compliance rules body | Pass | | |
| AC-06 | Deal Notes auto-save | Fail | Stuck in 'Saving...' state indefinitely | High |
| T-01 | Toast shows & dismisses | Fail | Toast notification never spawned upon save | High |
| T-02 | Toast pause on hover | Fail | Blocked by T-01 | Medium |
| T-03 | Toast manual dismiss | Fail | Blocked by T-01 | Low |
| M-01 | Mobile sticky header | Fail | Header text overlaps completely with health badge | High |
| M-02 | Mobile vertical stepper | Pass | | |
| M-03 | Mobile activity log layout | Pass | | |
