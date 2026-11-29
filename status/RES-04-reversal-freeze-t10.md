# Session 2026-11-29 · RES-04 · A789 (C1, interim, relayed): T10 treats a confirmed reversal like a contradiction freeze

## Session summary
- What changed: `trust/intake` T10 sets the freeze for the check of the plan (T14) and for the write it refuses when the classification is `REVERSED_CONFIRMED` as well as when the reconciler says frozen (a contradiction). `freezesTarget` is the one place. The writes that pass are the capabilities the pack allows under the freeze (`FreezeGate`, pack data: escalation case and evidence record); the allow-list default is empty, so with none given every write is refused with `TARGET_FROZEN`. Reads continue.
- Why: A789 (RES-04). C2's `controller.Precedence` at E7 is the second layer. Applied as the fail-closed reading of SOT-C-37: both freeze; a freeze ROW is written for a contradiction only (A793); a reversal's freeze is the derived one and holds while the classification does.
- Risks: SOT-C-37 is open (the Architect confirms or replaces the reading). If A793 wins (only CONTRADICTORY_STATE holds a freeze), the one clause in `freezesTarget` goes, and the voided grants of REQ-RES-004 are the other path.
- Tests added (REQ-RES-004, REQ-RES-002; INV-16, INV-20): `reversal_freeze_test.go` (four, with the names A789's table proposes: `TestAConfirmedReversalSetsFrozenInT10`, `TestTheAllowListDefaultIsEmptyAndRefusesEveryOtherWrite`). Regression cases: the red at `5c831a5f1`. Hand mutants (three, all killed): the clause dropped, ReversalPending frozen too, the contradiction's own freeze dropped. Debt entries: none. Conflicts raised: SOT-C-37 is already in the register.

## Pre-work for the next agent
- Exact next step: `TestAFreezeRowIsWrittenForAContradictionOnly` and `TestAReversalFreezeStaysUntilATrustDecisionClearsIt` (A789's table names them for C1 and C2) need a caller of `RecordFreezeSet`, which has none outside tests today; they follow when the Recorder writes the freeze row.
- Do not touch: `reconcile.Result.Frozen` (still the contradiction's), the allow-list's source (`trust-limits` `allowed_under_freeze`).

# Session 2026-11-29 · RES-04 · A794 (C1, interim, relayed): SOT-C-37 closed
- A794 closes SOT-C-37: both a contradiction and a confirmed reversal freeze, with the same write allow-list (the escalation case and the evidence record, pack data, default empty). The clause of `freezesTarget` that waited on A793 stays. A contradiction freeze is lifted by an ALLOW whose sealed snapshot is no longer CONTRADICTORY_STATE (A793, #1035); a reversal freeze is never lifted automatically, only by an operator-resolved decision, built on the Trust side in #1116 (a `cause` of CONTRADICTION or REVERSAL on the freeze row, `NewReversalFreeze`, `NewReversalCleared`).
- No code of this PR changes. Still not written: `TestAReversalFreezeStaysUntilATrustDecisionClearsIt`, which needs a caller of `RecordFreezeSet` (none outside tests); that caller builds its reversal row with `reconcile.NewReversalFreeze`.
