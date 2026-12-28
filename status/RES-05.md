# RES-05 · convergence windows in the Reconciler

Task state: green written; CI to be read. Owner: C2 (A640: C2 keeps the Reconciler and the clocks and phase routing). Instruction: A642, interim, relayed by the Founder, not yet committed to `docs`.

## Session 2026-11-24 · RES-05

### Session summary
- What changed: `trust/reconcile` reads an optional `convergence_window_seconds` on a matrix pair (`incompatible`) and on a `single_valued` entry. A disagreement is expected lag while `now` is before the pair's deadline, the earlier fact's `effective_at` plus the window. The result then carries `Wait{Until, Labels}`, its classification is neither the freeze nor a verdict (a rule that would give a terminal classification falls back to INSUFFICIENT_EVIDENCE), its `ValidUntil` never passes the deadline, and `FreezeGate.PermitResult` refuses every capability with `ErrWaiting`, the freeze allow-list included. At the deadline and after it the disagreement is a contradiction again (CONTRADICTORY_STATE: the freeze and the escalation of the pack's routing). A pair with no window is a contradiction at once (fail closed, as before).
- Why: REQ-RES-005 and A642.
- Needs: RES-01 Done. PCK-05 (a window for every compared pair, a missing window fails packcheck) is Backlog: A642 is taken as the waiver in writing.
- Reading taken (safer, AGENT-20): the window starts at the EARLIER of the two facts (the shorter wait); the deadline itself is already the contradiction (`now < deadline` waits).
- Tests: `trust/reconcile/window_test.go` (REQ-RES-005, REQ-RES-002, INV-20, INV-21).
- Not done: no window value is declared in `packs/fintech/recon_rules/rules.v1.json`. The PERD and the SoT state none, so every pair stays contradictory at once until the Founders decide (AGENT-16). Trust's mapping of `Result.Wait` to the WAIT outcome with `reevaluate_at` is C1's (`trust/intake`); the durable timer is the orchestrator's.
- OPEN entry text for the Steward: OD-RES05-1, the convergence window of each compared fact pair (owner: Founders). Safest default: no window (fail closed). Evidence to invalidate: settlement and reversal lag observed in the benchmark world.

## Pre-work for the next agent
- Exact next step: C1 maps `Result.Wait` to a WAIT decision with `reevaluate_at = Wait.Until` and the Record event; PCK-05 declares the windows once decided and adds the packcheck rule that a compared pair without a window is reported.
- Files to read first: `trust/reconcile/reconcile.go` (`splitByWindow`), `freeze.go` (`PermitResult`), `window_test.go`.
- Do not touch: `trust/intake`, `trust/recorder`.

## Session 2026-11-25 · RES-05 · A659 (interim, relayed)
- A future-dated `effective_at` means NO WINDOW: the pair is contradictory at once (CONTRADICTORY_STATE, the freeze and the pack's escalation), never a wait, and the instant is never clamped to now: `deadlineOf` returns 0 when either fact is dated after `now` (a fact dated exactly now still opens its window).
- A waiting answer is now always INSUFFICIENT_EVIDENCE (the fallback), not only when a rule would give a terminal classification: a pending settlement, set against an in-window disagreement, would otherwise give SETTLEMENT_PENDING, which the Trust intake lets go on. The intake never lets INSUFFICIENT_EVIDENCE go on.
- Callers of `FreezeGate.Permit` and `PermitTarget` (every `.go` in the module): one production caller in the Trust intake (T10, `freezeBlocks`: it takes the sealed classification, so a waiting answer, sealed as INSUFFICIENT_EVIDENCE, is never let on), `cmd/grantdrill` (a synthetic target, nothing reconciled), and the gate itself; all the others are test fixtures that build a permission for a synthetic world. `permit_callers_test.go` walks every non-test file and fails on a new caller: it must use `PermitResult`, which refuses a waiting result.
- The window member is `convergence_window_seconds`; `rules.v1.json` is not changed here, and #963 (CAP-02, descriptor v2 contracts, per its title and its file list) does not touch it.

## Session 2026-11-25 · RES-05 · Codex's P2 on #949
- Finding (real, confirmed in the code): `Result.Contradictions` held every pair, including pairs still inside their window, while `Contributing` held the evidence of the expired pairs only. A freeze row built from the result (#958) would carry a waiting pair's label with none of its evidence.
- Fix: `Result.Contradictions` is the freezing set only (pairs outside their window or with none); the new `Result.InWindow` holds the pairs still inside their window, each with its deadline. When every pair is inside its window, `Contradictions` is empty and `Wait` is set; in a mixed result `Wait` is nil and the result is contradictory.
- A second defect the new test found: with one pair expired and another inside its window, the rules no longer saw the waiting pair, so a rule that guards against it (the reversal rule) gave REVERSED_CONFIRMED, a verdict while a contradiction stood. The rules now see every disagreement as soon as one is outside its window.
- #958 consumes `Result.Contradictions` and `Result.Contributing` only (`NewFreezeSet`), so it needs no change to use the fix; it gets it when it merges main. A mixed-pair test for the freeze row can be added to #958 after #949 merges.

# Session 2026-11-26 · RES-05 · A708 (C1, interim, relayed)

## Session summary
- What changed: `recon-rule-set.v1.json` allows `convergence_window_seconds` 0 (minimum 0); the 0 fixture moved from invalid to valid; packcheck docstring and the contracts README carry the note; generated Go and Pydantic types regenerated. The loader already accepted 0 (a negative is refused): a new test pins a version 2 set with every window 0 (CONTRADICTORY_STATE at once, no wait).
- Why: A708, REQ-RES-005 (0 is a window with no tolerance, fail closed).
- Risks: loosening within v1 (A698); no safety threshold is changed (AGENT-16): no pack declares a window by this change.
- Tests added: `tools/contracts/test_recon_rule_set.py`, `tools/packcheck/test_packcheck.py`, `trust/reconcile/window_test.go` (A708).
- Regression cases added: the valid fixture `fin_version_2_window_zero.json` (red at `f4eb552ab`).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: both Founders on the PR. PCK-05 (EL) declares real windows once decided.
- Do not touch: `rules.v1.json` values.

# Session 2026-11-27 · RES-05 · Result.Wait to WAIT (C1, interim, relayed)

## Session summary
- What changed: a reconciliation answer that waits inside a convergence window (`reconcile.Result.Wait`, REQ-RES-005) now reaches the decision. `readseal.Classified` gains `WaitUntil` (set by `evidence/reconciler` from `Result.Wait.Until`); the Trust reconciler adapter returns it from its re-classification as `Reconciliation.WaitUntil`; T10 keeps it (`evaluation.waitUntil`) and goes on; T11 ends in WAIT with `reevaluate_at = WaitUntil` and the core reason INSUFFICIENT_EVIDENCE, before it asks the policy anything. A waiting answer that names a settled classification, a freeze or an end that is not in the future fails closed at T10 (INV-16, INV-20).
- Why: the RES-05 hand-off ("C1 maps Result.Wait to a WAIT decision with reevaluate_at = Wait.Until").
- Design correction (listed): the red head `4139297b2` asserted that T10 ends in WAIT. PERD 23.3 (`decide.stepOutcomes`) lets only T11 end an evaluation in WAIT (T10: ESCALATE only), so the green carries the wait through T10 and ends it at T11; the T10 test changed from "ends in WAIT" to "goes on with the end of the window", and a T11 test was added.
- Not done (needs a ruling, A745): the WAIT decision is returned, not recorded as a Decision Record. A WAIT reached here has an incomplete basis (policy not evaluated), so recording it needs the early form (a turn and a principal) and migration 0043's CHECK (#1021) allows a turn only on an ESCALATE or a REJECT. The "Record event" of the hand-off is therefore open.
- Risks: a snapshot sealed during a wait and evaluated after the window ended fails closed (UNKNOWN) at T10 rather than waiting; the next evaluation reads fresh evidence.
- Tests added (REQ-RES-005; INV-16, INV-20, INV-21): `evidence/reconciler` (a window carries its end; no window or an expired one does not wait), the reconciler adapter, `trust/intake` T10 and T11. Regression cases: the red at `4139297b2`. Debt entries: none. Conflicts raised: none (the §23.3 limit is kept, not changed).

## Pre-work for the next agent
- Exact next step: a ruling on recording WAIT (early form with a turn; the CHECK of 0043); then the Record event.
- Do not touch: `decide.stepOutcomes` (PERD 23.3).

# Session 2026-12-25 03:40 WAT · RES-05 · G2 (the seconds of a pending value, contract)

- What changed: `recon-rule-set.v1` pending markers may carry `wait_seconds`, a whole number of at least 0. Additive (AGENT-15).
- Why: REQ-RES-005: a pack says how long a pending value is worth waiting for. No pack value is set here; the seconds are the Founders' (AGENT-16).
- Tests added: four refused examples and two accepted ones. Red `32d7a8815`, seen failing locally.
- Next: the core reads it on `feat/RES-05-pending-wait`; the pack's value goes last.
# Session 2026-12-24 · RES-05 · G2

## Audit (before building)

Base: `feat/OUT-04-inbound-inbox`. A WAIT that nothing ends would leave the investigation waiting for ever, and OUT-04 is what ends one, so this change must not merge before it.

| done_when item | On the base | Missing |
|---|---|---|
| Boundary tests at the window edge on the simulated clock | the pair windows: `trust/reconcile/window_test.go` | the same for a pending value |
| US-13 | T10 and T11 carry `WaitUntil` to a WAIT (`trust/intake/steps_t10_t12.go`); OUT-04 evaluates a waiting investigation afresh | a pending value never waits: the item is UNKNOWN (A160), `evidence/reconciler` does not read its payload, so the answer is the fallback and the pack escalates it at once |
| US-17, US-03, US-14 | convergence windows of pairs, `trust/reconcile` and `evidence/reconciler` tests | nothing here |

Overlaps (open branches): `trust/reconcile` and `evidence/reconciler` with feat/REC-14-rule-ids, feat/RES-04-precedence, feat/RES-02-freeze-row and feat/EXE-18; no branch touches the pending markers. New behaviour is in new files (`pending.go` in both packages).

Plan: `pending_markers[].wait_seconds` (optional); the value an UNKNOWN item showed goes to a member of its own that no rule reads; the wait goes through the existing `Wait` and `WaitUntil`. Tests first: `trust/reconcile/pending_test.go`, `evidence/reconciler/pending_test.go`. The contract member is a branch of its own; the pack's values are the pack owner's.

## Session summary
- What changed: a pending marker of the rule set may carry `wait_seconds`. When no rule speaks, nothing disagrees and every required source answered, an item that shows a marked value makes the answer wait until the item's own time plus those seconds, through the existing `Wait` and `WaitUntil` (T10, T11). With no seconds, or at that time, the answer is the one of today. What a source showed on an item that is not KNOWN goes to a member no rule reads, so it can only make the answer wait and never decide it (A160). The composed US-13 runs on PostgreSQL and the stand-in's own process.
- Why: REQ-RES-005 and A31 ("a decision on REVERSAL_PENDING is wait or escalate"); US-13 could only escalate.
- Risks, and how they are contained: a wait is never a verdict, a freeze or a permission; T10 refuses one that names any other classification. A marked value with no seconds ends the wait of the others (fail closed).
- Tests added: `trust/reconcile/pending_test.go`, `evidence/reconciler/pending_test.go`, `cmd/core/us13_pending_wait_test.go` (REQ-RES-005, US-13; INV-03, INV-19, INV-20, INV-21, INV-25).
- Debt entries: none. Conflicts raised: none new (a WAIT has no Decision Record: status/OUT-04.md).

## QA (the author's evidence, not acceptance)
- US-13: the first answer waits and nothing is said; the change lands and its notice comes twice; one fresh evaluation ends in a confirmed answer that names it; one INBOUND_EVENT_RECEIVED, no grant, no dispatch, a Record that verifies. A notice ahead of its source leaves the wait to the same time. With nothing landed the time ends the wait in an escalation, after a restart too. With no seconds the first answer escalates.
- In that test the policy, the plan and the interpreter are doubles; the sources, the evidence, the Reconciler, the recorder, the runner, the inbox and the explainer are the real ones.
- Hand mutants: 23. 20 were killed by a named test. Three survived: one got a test, and two showed a condition that was redundant or the less safe reading, which was removed.

## Limits
- US-17, US-03 and US-14 are not re-run here: nothing of theirs changes. RES-05 is not Done by this change.
- The time runs from what the source calls the item's own time. In the stand-in that is the time of the transaction, so the seconds must cover its age and the lag. A source that moves that time at each read would lengthen the wait at each reading.
- A snapshot sealed before the time and evaluated after it fails closed at T10, as before.
- Without the pack's rows (the mapping of the source's pending value, `wait_seconds`, and an escalation reason for INSUFFICIENT_EVIDENCE) nothing changes for a person.

## Pre-work for the next agent
- Exact next step: merge the contract member (feat/RES-05-wait-contract), then the pack owner decides the values, on a branch of their own.
- Open questions: the seconds (Founders, AGENT-16); a sentence for a person whose answer waits (there is none).
- Files to read first: `trust/reconcile/pending.go`, `cmd/core/us13_pending_wait_test.go`.
- Do not touch: `packs/` values.
