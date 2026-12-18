# Status · EXE-09 (Core Engineer 1) · complaint follow-up mapping

State (2026-12-18, A1477 audit): every item of the done_when is satisfied on main; nothing is left to build. The board row says "In progress" and `blocked true`; the Steward owns `tasks.csv` and I have not edited it.

# Session 2026-12-18 · EXE-09 · audit of main (C1; A1477 rule 1)

## Audit table

Task row: REQ-EXE-003, REQ-EXE-007; needs ENV-17 and EXE-05; "EXE-05 complaint follow-up: restore the log_complaint_reference mapping with the condition carried through, and a concurrent 'exactly one' test (A185)"; done when "The concurrent test says exactly one, and a human escalation is never counted as a pass". The ruling: A185 (DEC-2026-11-13-architect-rulings-a183-a192): "`log_complaint_reference` stays undispatchable until the target creates conditionally and atomically ... C1 then restores the mapping with a concurrent 'exactly one' test ... A human escalation never counts as a pass of anything", and A223 (the order of noema#588 and noema#594). Main read at `ae9161e2a`. The DB-backed and mock-case tests run in CI only here.

| done_when item | What main already satisfies | Missing |
|---|---|---|
| The mapping is restored, the condition carried through | noema#588 (merged; `33feebfc8`) with noema#594 (A223): the capability `fin.cap.log_complaint_reference` is dispatchable again (`execution/bridge/dispatch.go:24`) and its create is conditional: the adapter sends `If-None-Match: *` with the idempotency key (`adapters/synthetic_tushe/records.go:137-140`; the same for the case create at `adapters/synthetic_tushe/case_client.go:185`), and the target's conditional create is atomic and unique on case and epoch (IL). Tests: `adapters/synthetic_tushe/complaint_conditional_test.go`, `adapters/outcome_e2e/complaint_conditional_test.go:19` (`TestAConditionalComplaintIsLoggedOnceOnTheRealMockCase`). | none |
| The concurrent test says exactly one | `execution/e2e/records_test.go:237` `TestConcurrentComplaintsOfOneCaseCreateExactlyOne` (eight grants of one case, run at once: the mock-case holds exactly one complaint, exactly one receipt is ACKNOWLEDGED, and no outcome falls in the `other` bucket); `:256` `TestTheTargetIsTheGuardWhenRevalidationSeesNothing` (a blind E7 makes the window certain: the database lets a key dispatch twice at most, the target answers 412 to the second, REJECTED_BY_TARGET with no reference, the other six are refused by the budget; without the conditional create the test sees two complaints). `adapters/outcome_e2e/complaint_conditional_test.go:53` (`TestEightConcurrentConditionalComplaintsLogExactlyOneOnTheRealMockCase`). | none |
| A human escalation is never counted as a pass | The classification in the exactly-one tests counts only `ACKNOWLEDGED` as a success; a refusal by the target (`REJECTED_BY_TARGET`), a void and a budget refusal are counted apart, and anything else fails the test (`records_test.go:158-174` `complaintOutcomes`; `acked != 1 || other != 0`). At the orchestrator the handoff is a terminal of its own, never a result: `orchestrator/collapse_test.go:69-87` (`TestTheTableLeavesAPendingOrUnknownStateOnlyByTheListedArrows`: the only arrows out of a pending or unknown state are ACHIEVED to COMPLETED and BLOCKED_UNKNOWN to ESCALATED, "a handoff, not a result"), `orchestrator/stm02_test.go:146` (a trail never goes from a pending state into a closed one by timeout, silence or unknown; COMPLETED only after EXPLAINING after a verified ACHIEVED). `trust/intake/no_runnable_capability_test.go:61` ("never an ESCALATE nobody can take, never a pass"). | There is no test whose subject is the complaint capability and a human escalation together. The clause is carried by the three tests above (the success count and the state table), not by one test with the clause's name. I judge that enough for the done_when; I name it so the Steward and the Architect can say otherwise. |

Conclusion: EXE-09 is complete on main. No code is built in this task; this file is the whole change.

## Overlap with #1516 (A1477 rule 2)

`git diff origin/main...origin/integ/gw1` for the paths the table reads: `execution/bridge/*` and `execution/binding/*` are changed there (slot keys, `ErrValueHash`); `execution/e2e`, `adapters/outcome_e2e` and `orchestrator/collapse_test.go`, `orchestrator/stm02_test.go` are not. I edit none of them, so this task is cut from `origin/main` and not stacked.

## Not done
Nothing that the done_when names. Not run here: the DB-backed and mock-case tests (CI at the merge head of noema#588 is their evidence).

## Pre-work for the next agent
- Exact next step: the Steward sets the board row from the table above.
- Do not touch: the `If-None-Match: *` header of the complaint create; the tests in `adapters/synthetic_tushe/complaint_conditional_test.go` fail without it (A223).
