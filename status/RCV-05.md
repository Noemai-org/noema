# Status · RCV-05 · recovery on authoritative absence, slice 1: the retry half (Voice Engineer)

Updated 2026-12-05. All data is SYNTHETIC. State: slice 1 built, stacked on noema#1186 (OUT-06). Not wired: nothing in production calls `recovery.Handler`.

# Session 2026-12-05 · RCV-05

## Session summary
- What changed: `execution/recovery` `Handler.Handle` authorises a retry only when Trust says ALLOW and the same `ABSENT_AUTHORITATIVE` finding, later than the latest dispatch, is on record before and after (new port `Findings`). PR: noema#1226. Hand mutants: six, each failed a test.
- Why: REQ-VER-008; INV-37, INV-07, AGENT-07, AGENT-08; rulings A887, A888.
- Risks, and how they are contained: a P0 path (Execution). The change only adds refusals; with no `Findings` port there is no retry. One existing test gained the absence as a precondition; its assertions are unchanged.
- Tests added: `execution/recovery/absence_test.go` (REQ-VER-008, INV-37).
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the `Findings` adapter over the Record, once the payload of the recorded absence finding is defined (A888 says Outcome records it; no event payload names it yet; `record-event.v4` is CON-10).
- Not built: slot release (A888: only inside the spend transaction of a new grant; EXE-14 slice 2); the decision citing the finding (Trust); escalation of `NOT_YET_KNOWN` at its deadline (OUT-03 watch); crash points P3 and P4 and the fault `status_lag` end to end; the audit events.
- Open questions (Architect): (1) the ops alert cause `ABSENCE_NOT_PROVEN` is a new internal code of `recovery.Alert`, not a contract member; confirm or rename. (2) A voided-grant request with no dispatch on record now escalates, because nothing was ever sent to find; should a first dispatch after a pre-dispatch void be allowed another way? The safer reading is applied (AGENT-20).
- Files to read first: `execution/recovery/recovery.go`, `outcome/effectverify/decide.go`.
- Do not touch: `CheckRetryOrder` and the budget gate.

## Messages
- 2026-12-05 accepted: the task from the launching agent (stack on noema#1186); used to scope this slice.

# Session 2026-12-07 · RCV-05 (A945, A977, A951)

## Session summary
- What changed: `Finding` carries `InFlightHorizonSeconds` (from the qualification record's `absence_conditions.in_flight_horizon_seconds`); an absence counts only when read strictly after the latest dispatch plus that horizon. Not declared or negative is no proof; the contract's maximum is not repeated in decision code (arch-lint: no numeric threshold there). `ABSENCE_NOT_PROVEN` stays internal.
- Tests: not run locally (A961). Red commit `3b21a8aa` on noema#1339 (RED CHECK ONLY).
- Risks: whoever implements the `Findings` port must fill the horizon, or every retry escalates (fail closed).

## Pre-work for the next agent
- Exact next step: read CI; post the red run's link on noema#1226 and close noema#1339; then SR reads again.
