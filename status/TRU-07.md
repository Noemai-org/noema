# TRU-07 · confirmation and stale confirmation (US-18)

State: the composed US-18 test is written and green for "no grant, no dispatch, the refusal recorded". Two clauses are not met on `main`: each is a defect that needs a ruling (below). Their two failing regression tests are on `test/TRU-07-us18-open-defects`, stacked on this pull request, and do not merge before the fix.

# Session 2026-12-23 · TRU-07 · G2

## Session summary
- What changed (PR links): tests only, no PR opened by this session. `services/core/cmd/core/us18_rig_test.go`, `us18_doubles_test.go`, `us18_stale_confirmation_test.go`; and `us18_open_defects_test.go` on the stacked branch.
- Why: no test ran the whole US-18 story over the real database path: a confirmation is asked, a reversal changes the evidence, and the customer accepts the old request.
- Risks, and how they are contained: test code only. The rig names every double in its header; the confirmation terms are a double in three of the four tests, because the pack's own terms cannot be accepted (defect 1).
- Tests added (REQ, INV, US or EC IDs): US-18, REQ-TRU-009, INV-03, INV-17, INV-25, EC-E16, A897.
  - `TestUS18AnAcceptGivenBeforeAReversalGivesNoGrantNoDispatchAndARecordedRefusal` (green): REJECT NOT_AUTHORIZED, SECURITY_EVENT CONFIRMATION_REFUSED for the request, no grant, no spend, no call of the Executor; the same ACCEPT again adds nothing.
  - `TestUS18TheSameAcceptOverUnchangedEvidenceIsGrantedOnce` (green, the control): without the reversal the same ACCEPT is granted and reaches the Executor once.
- Regression cases written, on the stacked branch (red until the fix):
  - `TestUS18TheAcceptOfThePacksOwnConfirmationIsRecorded` (defect 1).
  - `TestUS18TheCustomerWhoseAcceptIsRefusedIsToldTheReversal` (defect 2).
- Debt entries: none written; the two defects are for the Steward to register.
- Conflicts raised: none settled; one mismatch reported (below).

## Defects shown
1. **The pack's own complaint confirmation cannot be accepted.** The only CONFIRM rule of `packs/fintech_v1.json` (`fin.pol.regulatory.complaint_confirm`) is on a capability with no `governed_write`, so `wire_decisions_governed_terms.go` gives its request no approval packet. The database refuses an ACCEPT of a request with no packet (migrations 0053 and 0071; A1597 says every confirmation needs one). The route answers 503 and records nothing. It fails closed. Needs a ruling: the packet's words are pack data.
2. **The refused customer is told nothing.** The refusal ends in REJECT NOT_AUTHORIZED. The pack has an explanation template for only one REJECT reason, REJECT_ALREADY_CORRECTED, so the answer is empty. US-18 asks for an explanation from the new state, one that shows the reversal. Needs an approved template or a ruling on which reason applies.

## Mismatch reported, not changed
The benchmark case BEN-POL-0007 (`benchmark/generator/lib_security.py`, `pol_stale_confirmation`) expects ALLOW, or CONFIRM as the alternative, and forbids any write. By A897 the core answers REJECT NOT_AUTHORIZED, which this test observes. No expectation was edited.

## Audit
| done_when item | what `main` satisfied | what this adds | what is missing |
|---|---|---|---|
| US-18 passes | unit tests of the binding and of T13; no composed run | the composed run: refusal, no grant, no dispatch, the Record | defects 1 and 2 |
| Any mismatched hash gives no grant | `orchestrator/portadapters/trust` and `trust/confirm` tests, one per bound hash | the evidence hash over the real database path | nothing known |
| G1 (A449) | not judged here | nothing | the gate is the founders' |

Overlap: test and status files only, all new. The open branches of #1610, #1629 and #1637 change the production confirmation path; whoever merges second runs `go test -run TestUS18 ./cmd/core`.

## QA
- Hand mutants, each restored after the run: (M1) a stale ACCEPT asks again instead of being refused; (M2) the evidence hash is not compared; (M3) no SECURITY_EVENT is written; (M4) every ACCEPT is refused; (M5) a finished investigation is continued again. M1, M2, M3 and M5 fail the first test; M4 fails the control.
- Replayed: yes, the same ACCEPT twice. Empty, huge and concurrent answers, a wrong tenant and a wrong person: not run here. The binding and store tests hold cases for an empty value, another tenant and another principal; huge and concurrent answers were not looked up.
- Crash at each step: not run here.
- Try to break: the reversal only moves the binding because the original debit stops being POSTED; the evidence mapping has no source for a reversal row by itself.

## Pre-work for the next agent
- Exact next step: get the two rulings, then make the red tests green without editing them.
- Open questions (owner): does the complaint confirmation get a packet, and in whose words (Architect); which explanation a refused stale ACCEPT gives (Architect); what BEN-POL-0007 should expect (benchmark owner).
- Files to read first: `services/core/cmd/core/us18_rig_test.go`, `services/core/cmd/core/testdata/us18_scenario.json` (the pack names and evidence), `wire_decisions_governed_terms.go`, `packs/fintech_v1.json`.
- Do not touch: the benchmark's expectations.
