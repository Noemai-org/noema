# Session 2026-11-28 · RCV-02 · the recovery budget as a property (C1)

## Session summary
- What changed: `orchestrator/runwrite_budget_property_test.go` (tests only, no production code). A property over the write path (`rapid`, already in `go.mod`): for any script of Trust decisions (ALLOW with a fresh grant, or ESCALATE), receipt classes (APPLIED, UNKNOWN, VOIDED, BUDGET_SPENT) and verdicts (all six), (1) no more than 2 dispatches of one key and the run stops at the budget, (2) no grant is executed twice, (3) every execute after a dispatch follows a verify of that grant whose verdict is NOT_ACHIEVED or PARTIALLY_ACHIEVED, (4) a budget refusal leaves the run in EVALUATING. `TestTheCodesLimitIsTheAdoptedOne` states the number 2 outside the code under test, so a changed limit fails.
- Why: the plan row of RCV-02 asks for "property test: no third dispatch ever". The code already holds the budget (the runner's count from the Record, Trust T12 DISPATCH_BUDGET_EXHAUSTED, the database guard of migration 0023, the BUDGET_SPENT receipt class); only the property test was missing. There was no defect, so there is no red: a tests-only PR, with the hand mutants as the evidence the tests can fail.
- Hand mutants (run locally, each restored): M1 the runner never counts the budget: the property fails ("3 dispatches for one key"). M2 an UNKNOWN verdict retries like NOT_ACHIEVED: fails ("executed after ... whose verdict was UNKNOWN"). M3 the limit is 3: both the property and the limit test fail.
- Not done, named: REQ-RCV-003 also says the escalation carries "an evidence packet that contains the receipts, verdicts and reads". No code assembles that packet today; what the ESCALATE Decision Record and the handoff carry is the evidence snapshot only. What the packet is, and which component builds it, is a ruling (listed in the PR).
- Tests added (REQ-RCV-003, REQ-RCV-002; INV-03, INV-07, INV-17): two. Regression cases: none needed (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Architect rules what the escalation evidence packet of REQ-RCV-003 is and who builds it; then a red-first PR.
- Do not touch: `orchestrator.PERDMaxDispatchesPerKey` (AGENT-16).
