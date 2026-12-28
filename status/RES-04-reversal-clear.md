# Session 2026-11-29 · RES-04 · A794, A799, A800 (C1, interim, relayed): a freeze row has a cause; a reversal freeze is lifted only by an operator-resolved decision

## Session summary
- What changed: `reconcile.FreezeCause` (CONTRADICTION, REVERSAL; empty reads as CONTRADICTION), `FreezeSet.Cause`, `NewReversalFreeze`, `ClearedByOperator`, `FreezeLift.Operator` and `FreezeRow`, `NewReversalCleared`, `OperatorName`. `FreezeRow.RecordFreezeSet` writes `cause` in the payload. `freezeOf` reads the cause of the latest SET: absent is CONTRADICTION (every row written before the member existed), a value that is neither cause makes the answer unknown (frozen). `RecordFreezeCleared`: a REVERSAL freeze is refused for a Trust escalation or resolution (never lifted automatically) and is lifted only by an operator-resolved decision (`clearByOperator`): the operator's name (the operator listener takes it from the verified certificate, INV-12, and EL builds that route, A799) and the freeze row it clears (the event id of the SET). Trust appends it as `core-trust`, in the SET's investigation, Record first, under the same advisory lock. An operator decision never lifts a contradiction freeze. Both clearings now carry `cause` in the payload.
- Why: A794 (the freeze row's cause; SOT-C-37 closed), A799 (the Trust side is C1's, the route is EL's, EXE-06), A800 (the `cause` payload member).
- Risks: the freeze events' payload is not schema'd in `/contracts` (only the event types are listed, `contracts/perd-32-2-event-types.md`), so the additive `cause` member that A800 sends to both Founders has no schema to extend. It is LISTED, not done: a contract pass must first say where the freeze payloads are defined. Until the route exists, a reversal freeze stays set (the safe outcome, A799).
- Tests added (REQ-RES-002; INV-12, INV-20): `freeze_cause_test.go` (four), `freeze_reversal_test.go` (eight). Hand mutants (five, all killed): the Trust-lift refusal dropped, an operator lifting a contradiction, the freeze-row match dropped, the operator-name check dropped, the decision-id check dropped. Regression cases: the red at `58ffbc198`. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: EXE-06's operator route calls `reconcile.NewReversalCleared(tenant, target, <certificate name>, <freeze row event id>)` and `FreezeRow.RecordFreezeCleared`; #1096's T10 reversal path builds its row with `reconcile.NewReversalFreeze`.
- Open: where the freeze payloads are defined for the contract pass (A800); whether "operator-resolved" needs an operator role check beyond the certificate (A799 says the certificate's name).
- Do not touch: the contradiction path of `RecordFreezeCleared` (SR's #1035 conditions).

# Session 2026-12-01 15:40 WAT · RES-04 · SR on 26d198bc, A802 (C1): the operator's clearing is written by `admin`, not by Trust

## Session summary
- What changed: removed `ClearedByOperator`, `FreezeLift.Operator` and `FreezeRow`, `OperatorName`, `NewReversalCleared` from `trust/reconcile` and `clearByOperator` (with the `freeze_row` and `operator_id` payload members) from the Trust adapter. `RecordFreezeCleared` now refuses, before any read, a lift whose kind is not an escalation or a resolution (`ErrClearingDecision`). Kept: the `cause` member in both freeze events, an empty cause reads as CONTRADICTION, an unknown cause reads as frozen, a Trust escalation or resolution never lifts a reversal freeze (BD-05, AGENT-22).
- Why: A802 (item 1: the clearing is written as `admin`, actor `admin:<certificate name>`, through EL's migration function and route; item 3: `freeze_event_id` on the decision contract). SR's finding 1 on 26d198bc: Trust writing the operator's clearing on the route's word is the self-authorising shape.
- Tests removed, by name, because the path they exercised moved to EL's route (#1124, #1125, #1126), not because anything was weakened: `TestAnOperatorLiftNamesTheOperatorAndTheFreezeRow` (reconcile); `TestAReversalFreezeIsLiftedByAnOperatorDecisionNamingTheFreezeRow`, `TestAnOperatorDecisionNamingAnotherFreezeRowIsRefusedAndWritesNothing`, `TestAnOperatorDecisionDoesNotLiftAContradictionFreeze`, `TestAnOperatorLiftBuiltByHandIsCheckedAgain` (adapter). Tests changed: `TestTheTrustClearingConstructorStillRefusesAnOperator` now spells the kind as a literal. Tests added (A802; INV-12): `TestTrustRefusesAnOperatorLiftAndWritesNothing` (a reversal and a contradiction freeze; the kinds OPERATOR, empty and unknown; nothing written).
- Hand mutants (reconcile, all killed): Reversal not a valid cause; an empty cause not read as CONTRADICTION; `NewFreezeCleared` accepting an operator. The adapter test and its guard need the database (pgsodium), so CI is their first run.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when EL's contract (`freeze_event_id` on the decision) and route land (#1124, #1125, #1126), C1 adapts to them if anything of Trust's own remains; the reader in #1126 accepts `core-trust` or `admin` as the writer of a freeze-cleared event.
- Do not touch: the contradiction path of `RecordFreezeCleared` (SR's #1035 conditions).

# Session 2026-12-02 22:00 WAT · RES-04 (A831: the effective freeze is the union; A815: Trust's clearing names the SET row)

## Session summary
- What changed (PR #1116): the freeze rows of a target are read as the union of their open SET rows (`freezeViewOf`). A later contradiction freeze never masks an uncleared reversal freeze, and clearing a contradiction never clears a reversal. A CLEARED row names the SET it lifts (`freeze_event_id`, A815; the contract member `decision-record.v2` of #1124) and lifts that SET and every earlier open SET of its cause; a row that names none (written before) lifts the open SETs of its cause, and a row with no cause is a contradiction. Trust's clearing writes `cause: CONTRADICTION` and the `freeze_event_id` of the latest open contradiction SET; with only a reversal open it is refused (`ErrClearingDecision`). `freezeOf` is replaced.
- Why: A831 (#1116): "a later contradiction freeze must not mask an uncleared reversal freeze. The effective freeze is the union, and clearing a contradiction never clears a reversal."
- Tests (REQ-RES-002; INV-20): `freeze_union_test.go`: four pure tests over chain rows and one on the real Record (`TestATrustClearingLiftsTheContradictionFreezeOnlyAndNamesTheSetRow`, CI only: the database needs pgsodium). Hand mutants: 3 run, 3 killed.
- Not done: T10 writing the REVERSAL row with `NewReversalFreeze` (A815: once EL's reader, #1126, exists).

## Pre-work for the next agent
- Exact next step: after #1126 merges, merge main here (both change `freeze_row.go`: keep the union view and EL's admin branch) and call `NewReversalFreeze` from T10.
