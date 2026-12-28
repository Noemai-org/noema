# RES-02 · the contradiction freeze row

Task state: freeze-row facts and effective answer built (green written); the Record side and the US-14 end to end are C1's and EL's (see below). Owner: C2 (A640). Instruction: A642 (`DEC-2026-11-24-architect-rulings-a624-a643`) and the Founder's decision D1 (`DEC-2026-11-24-founder-decisions-t10-wait-and-921`), both committed on docs main.

## Session 2026-11-24 · RES-02

### Session summary
- What was already on main (RES-01 and the first RES-02 work): rules R1 to R7 as pack data, `FreezeGate`/`Permission`, TARGET_FROZEN at T10 and T14, `Frozen` derived from the sealed classification.
- What changed: `trust/reconcile/freeze_row.go`: `NewFreezeSet` (the facts of CONTRADICTION_FREEZE_SET, only for CONTRADICTORY_STATE, sorted, deterministic), `NewFreezeCleared` (the facts of CONTRADICTION_FREEZE_CLEARED, only with a recorded RESOLUTION or ESCALATION decision id: a changed classification is not one), `EffectiveFrozen(derived, recorded)` (a recorded freeze outlives the classification until cleared; an unknown recorder answer is frozen; a cleared freeze does not mask a new contradiction), and the consumer-side ports `FreezeRecorder` and `FreezeReader`.
- Safer reading taken (AGENT-20, A642): a recorded freeze is lifted only by a Trust-recorded decision, never because the evidence converged.
- Tests: `trust/reconcile/freeze_row_test.go` (REQ-RES-002, INV-20, US-14 in part). Hand mutants: 6 run, 6 killed.

### What is NOT done, and why
1. **Appending the events.** `CONTRADICTION_FREEZE_SET` and `_CLEARED` are Record event types, but no code writes them (and no code writes STATE_RECONCILED). The Recorder is C1's (`trust/recorder`, `trust/intake`): it must implement `FreezeRecorder` in the same transaction as the decision that causes the freeze, and `FreezeReader` from the Record (the latest of SET and CLEARED for the target). A migration is not expected (the event types exist); if C1 needs one, 0041 is next free (0040 is C1's key).
2. **The allow-list.** `AllowedUnderFreeze` comes from `trust_limits.json` (#910, A544, A567, A579, A596), which has not merged: the production accessor does not exist, and EL's consumer must fail closed when the entry is missing. Not built here.
3. **US-14 end to end** ("the freeze row exists; any other write to the frozen target is refused by Trust"): it needs 1 and 2 and the reconciler adapter passing `EffectiveFrozen` in place of the derived flag. The Trust refusal itself (TARGET_FROZEN at T10 and T14) is already merged and tested.
- Open entries: none new. The earlier question stands: REQ-RES-002's text says "descriptors" while A544/A567 put the list in `trust_limits.json` (A567: the conflicts register; the Steward drafts the CR).

## Pre-work for the next agent
- C1: implement `FreezeRecorder` and `FreezeReader` over the Record; call `NewFreezeSet` when T10 sees CONTRADICTORY_STATE, and `NewFreezeCleared` from the resolution or escalation decision.
- EL: the reconciler adapter (`orchestrator/portadapters/trust/reconciler`) passes `EffectiveFrozen(derived, rec)` as `Reconciliation.Frozen`.
- Do not touch: `trust/intake`, `trust/recorder`.

## Session 2026-11-26 · RES-02 · review findings on #958 (A677)
- Merged main (#949 RES-05 is in): `Result.Contradictions` is the freezing set only and `Result.InWindow` holds the pairs still waiting.
- `NewFreezeSet` takes its labels from the freezing set alone and its evidence from the union of both ends of each freezing pair and `Contributing`, so the row always names what disagreed, even when the matched rule `uses` nothing (EL 3). A waiting pair is in neither `Labels` nor `Evidence` (A677, EL 2; test with one expired and one in-window pair).
- A freeze cleared by an ESCALATION, then a second contradiction inside a window: not frozen while it waits, frozen at the deadline by a new freeze row, never by a clearing (C1 2, EL 5).
- `ReadFreeze(ctx, reader, tenant, target)` returns `FreezeUnknown` on any error (even if the reader returned a value with it), on a missing reader and on an out-of-range value (SR 2). The adapter calls only this, never the port.
- `NewFreezeCleared` checks the shape of the decision id: the `dec_` prefix, something after it, no control character or space (SR 1, EL 1; cheap, in this package).
- The freeze allow-list now has its source: #910 merged (`trust_limits.json`). EL owns the consumer, which must fail closed on a missing entry. Not built here.

### Acceptance list for the Recorder (C1; not built here)
`FreezeRecorder.RecordFreezeCleared` must, in the same transaction as the append and against the Record, refuse a clearing unless the decision (SR 1, EL 1):
1. exists and belongs to the same tenant;
2. is a RESOLUTION or ESCALATE outcome (kind), not any other decision;
3. names this target (not another intent's decision in the same tenant: the gap Codex found on #733);
4. has a `dec_`-prefixed id with no control character (the shape check here is the cheap first line, not the proof).
Each with its own test. Also (C1 note 1): the freeze row is appended in the decision's transaction before the grant is issued, so a freeze that cannot be recorded stops the write (PERD 32.4, EC-E16), with the failure case tested; `FreezeReader` answers from the latest of SET and CLEARED for the target and the adapter reads it only through `ReadFreeze`.

# Session 2026-11-27 · RES-02 · A642, A677 (C1, interim, relayed): the Record side of the freeze row

## Session summary
- What changed: `orchestrator/portadapters/trust.FreezeRow` implements `reconcile.FreezeRecorder` and `reconcile.FreezeReader` over the Record. `RecordFreezeSet` and `RecordFreezeCleared` append CONTRADICTION_FREEZE_SET and CONTRADICTION_FREEZE_CLEARED as `core-trust`, each in a transaction of its own; `RecordFreezeCleared` also needs a recorded freeze for the target and a decision of the tenant that lifts it (an ESCALATE for an escalation, an ALLOW for a resolution). `RecordedFreeze` reads the tenant's chain through `record_read_chain_t` (as the tenant's own read login) and returns the latest row for the target; any failure is an error, which `reconcile.ReadFreeze` turns into FreezeUnknown. `reconcile.FreezeSet` gained a `CorrelationID` the caller sets (the Record's events carry one).
- Why: A642 and A677: the port was on `main` (#958) with no implementation.
- Risks (listed, not decided): (1) The append is not in the transaction of the decision that caused it (the port passes no transaction). Both losses fail closed: a lost SET leaves the derived freeze, a lost CLEARED leaves the target frozen. (2) The reader reads the whole tenant chain per question (the only read path into the Record is `record_read_chain_t`): a dedicated read function by target is a candidate, DEBT-60 proposed. (3) That the clearing decision names the target is NOT checked: the Record holds no link from a decision to a target. Needs a ruling (Architect). (4) The emitter `core-trust` is my reading of "the Recorder's side" (PERD 32.1); the Record's events table does not say which emitter writes these two types.
- Tests added (REQ-RES-002; INV-20): `freeze_row_test.go` (none, set, cleared only by a recorded escalation, nothing to clear, a new contradiction after a clearing, a reader that cannot answer). Regression cases: the red at `46cf56090`. Debt entries: DEBT-60 proposed for the Steward (the whole-chain read). Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the composition builds `NewFreezeRow` and gives it to the reconcile adapter; the caller of `NewFreezeSet` sets `CorrelationID`.
- Do not touch: `trust/reconcile` rules.

# Session 2026-11-27 · RES-02 · A756 (C1, interim, relayed): the target reference in both events, verified

- Both CONTRADICTION_FREEZE_SET and CONTRADICTION_FREEZE_CLEARED carry `target_ref` in their payload. The reader checks it against the row's own object reference: a row that names another target, or none, is a defect and the answer is an error (FreezeUnknown, frozen), which also stops `RecordFreezeCleared`. This is the verification against the freeze row; the decision-to-target link of the first session is now carried by the event, not the Decision Record (which has no target member). `core-trust` is confirmed as the emitter (A756). DEBT-60 (the by-target read function, instead of reading the whole tenant chain) is the Steward's to file; I propose it. Red at `45bf17f88`.

# Session 2026-11-28 · RES-02 · SR on #1035 (C1)

- Finding 1 (a decision of the right outcome but of another investigation could clear a freeze): `RecordFreezeCleared` requires the named decision to be recorded after the SET (`decisionFollows`) and to carry the SET's correlation; an ALLOW or ESCALATE of another investigation, or one recorded before the freeze, is `ErrClearingDecision`. The Decision Record has no target member, so the link is the investigation and the order on the chain; a `target_ref` member on the Decision Record is a contracts PR for both Founders (AGENT-15): LISTED, not done here.
- Finding 2 (the SET is outside the decision's transaction): `RecordFreezeSet` returns an error whenever the append fails, and `ErrFreezeCorrelation` when the SET names no investigation, so the caller treats it as a refusal (no grant, no write, retry). Giving `reconcile.FreezeRecorder` a transaction parameter, as A724 did for the confirmation store, changes `trust/reconcile` (pure) and is LISTED for a ruling.
- Condition 3 (race): the clearing takes a transaction-scoped advisory lock per tenant and target and reads the state after the lock, so concurrent clearings write one CLEARED. Condition 5: DEBT-60 (the by-target read) stays proposed.
- Red at `b9ec82404`. The green on the branch is `199480637`; a second green written in this session (`9bafbc7b1`, never pushed) was dropped because that one already passed the same tests (checked: 10 freeze tests pass).

# Session 2026-11-28 · RES-02 · SR condition 1 on #1035 (C1, fork)
- A clearing by RESOLUTION is refused (`ErrClearingDecision`) unless the ALLOW's own sealed snapshot is readable and its classification is not `CONTRADICTORY_STATE`: the decision's `evidence_snapshot_id` is joined to `context_snapshot` in the same transaction (tenant-scoped, RLS), and an absent snapshot reads as no proof (fail closed). An ESCALATE keeps clearing as an escalation. This closes SR's condition 1 on `d3f24db7`: an allow-listed ALLOW of the same investigation under the freeze (the escalation case write) is no longer a resolution.
- Tests (REQ-RES-002; INV-20): `TestAnAllowWhoseSealedSnapshotStillSaysContradictoryCannotClearTheFreeze`, `TestAnAllowWithNoReadableSnapshotCannotClearTheFreeze`, `TestAnAllowWhoseSealedSnapshotIsNotContradictoryClearsTheFreeze`; the ESCALATE case stays in `TestAFreezeIsClearedOnlyByARecordedEscalationOrResolution`. The ALLOW is written through the real Recorder and its snapshot is sealed by the real `snapshot.Sealer` over a real evidence item (no SQL-inserted decision). Red at `97c3cd078`.
- Hand mutants (each caught): dropped the whole snapshot check (2 tests fail); dropped the CONTRADICTORY check (1); dropped the absent-snapshot check (1).
- Not done: only `CONTRADICTORY_STATE` is read as "still stands", as SR named it; another classification that should also hold a freeze is a ruling, not a guess here.

# Session 2026-12-23 · RES-02 · G2

## Audit (what `main` at `78a91b241` had, what this adds)

| done_when item | On `main` before | This session | Still missing |
|---|---|---|---|
| US-14: the freeze row exists | `NewFreezeSet`, `NewCompensationFreeze` and `FreezeRow.RecordFreezeSet` existed and nothing called them; a contradiction wrote `STATE_RECONCILED` and no freeze | T10 asks for the row, the Recorder carries it and the Writer appends it in the decision's transaction, in the composed core (`cmd/core/compose_freeze_test.go`) | the US-14 benchmark run |
| Any other write to the target is refused by Trust | `TARGET_FROZEN` at T10 and T14 from the classification; `SealedSteps.StepFacts` refuses a step on a recorded freeze | the row it reads now exists, so the refusal outlives the classification (`TestADecisionThatFreezesItsTargetWritesTheRowAndNoStepOnTheTargetIsPermittedAfterIt`) | the operator's clearing for a REVERSAL freeze is a separate task |

## Overlap (open pull requests, read 2026-12-23)
- `trust/intake/steps_t10_t12.go`: #1590, #1591. `trust/intake/ports_t13_t15.go` and `portadapters/trust/recorder.go`: #1583, #1586, #1588 to #1597, #1609, #1625, #1629, #1637 (the adapter also #1622, #1628). `trust/recorder/recorder.go`: #1593, #1622, #1625, #1628, #1629, #1637. `cmd/core/wire_decisions.go`: #1590, #1622, #1625, #1630. `compose_trust_wiring.go`: #1590, #1591, #1625, #1630. `compose_recorder_facts.go`: #1625. `readseal.go`: #1464, #1635.
- Edits in those files are a few lines each; the behaviour is in new files. The wiring is the last code commit. Cut from `main`, not stacked: the overlaps are textual.

## Session summary
- What changed: `trust/reconcile/freeze_basis.go`, `trust/intake/freeze_set.go`, `trust/recorder/freeze.go` and `portadapters/trust/freeze_pending.go` (new). The classifier hands on the rule set and result of a freezing classification, T10 keeps a `FreezeSet`, and the Writer appends `CONTRADICTION_FREEZE_SET` between `STATE_RECONCILED` and `DECISION_MADE`. Branch `feat/RES-02-freeze-row`, no pull request yet.
- Why: `RecordFreezeSet` had no caller, so a contradiction left no freeze behind it (REQ-RES-002, INV-20, A793, A794).
- Risks, and how they are contained: a freezing decision reads the tenant's whole chain (DEBT-60), only when it freezes. A freeze that cannot be read or is not wired stops the decision: UNKNOWN, no grant.
- Tests added (REQ-RES-002, REQ-RES-004, INV-11, INV-16, INV-20, EC-E16, US-14 in part): `compose_freeze_test.go`, `freeze_decision_db_test.go`, `freeze_set_test.go`, `freeze_basis_test.go`, and one assertion in `reconciler_test.go`. The pack names and evidence of the composed tests are in `cmd/core/testdata/freeze_scenario.json` (read by `freeze_scenario_test.go`), so no industry word is in Go text (INV-14, A1051).
- Regression cases added: the red commit `fdb02bdcf`, seen failing locally with "events STATE_RECONCILED,DECISION_MADE, want STATE_RECONCILED,CONTRADICTION_FREEZE_SET,DECISION_MADE". Not seen in CI (not pushed).
- Debt entries: none new; DEBT-60 stands.
- Conflicts raised: none.

- Found by the free rehearsal of US-13 (SYNTHETIC) and fixed (red `9f115a037`): the freeze row held its evidence as `<evidence ID>/<entity>`. The Record refuses a string with five digits in a row unless the whole string is one of its IDs, and about three in a hundred minted IDs have such a run, so such a freeze failed with the decision it belonged to. It failed closed (no write), and the person got no answer. The ID and the entity are now two members (`freeze_guard_test.go`). A stored row keeps its form; nothing reads this member back.

## Readings taken (to confirm)
1. "No second row when an open SET exists" is applied per target and cause. An open CONTRADICTION row does not stand in for a REVERSAL one: a Trust escalation may clear the first and must never lift the second (A794, A831).
2. An intent with no target writes no freeze row: there is nothing to freeze, and T14 gives such an intent no step.
3. An adapter that gives no fact status writes neither `STATE_RECONCILED` nor a freeze row, as before (A1290). The composed adapter always gives one.

## Adversarial QA
- Hand mutants: 20 non-equivalent, each failed a named test, among them no target lock, the open row ignored, any cause counting as open, a read error taken as free, the tenant, correlation and cause checks dropped, the event never appended, either request path dropping the freeze, a mismatched basis accepted, a waiting result freezing, the classifier or the adapter dropping the basis, and the wiring removed. "No freeze rows wired is silent" failed by a nil call and a test timeout, not by an assertion. The full-request mutant survived at first; `TestARefusalAfterAConfirmedCompensationCarriesTheFreezeRowThroughTheComposedCore` was added for it.
- Empty: no target, no rule set, no basis. Huge: 2,000 evidence items. Concurrent: eight decisions about one target, one row. Replayed: same decision, no second row.
- Crash: the database refuses `DECISION_MADE` after the freeze was appended, and nothing remains; a cancelled call writes nothing. Each other step fails inside the same transaction and was not crashed one by one.
- Wrong tenant: refused, and the other tenant's chain is empty. Wrong identity: a login that may not read the chain is refused.
- Try to break: a caller cannot hand the Writer a freeze its own reconciliation does not support. Clock skew: not applicable, the row holds no time of its own.
- Goldens and recorded replays: none moved. No model call, prompt or contract changed.

## Pre-work for the next agent
- Exact next step: run US-14 once the runner can serve its split state, and check the event in the reconstruction.
- Open questions (owner): the three readings above (Architect).
- Limits to know: (1) after a clearing, the next decision that still finds the contradiction or the compensation freezes the target again; for a reversal, that may defeat the operator's clearing, so the clearing task needs a ruling. (2) A later evaluation whose evidence agrees again is still refused a grant on a frozen target, but as UNKNOWN from the Recorder, not as TARGET_FROZEN at T10. (3) The step's freeze read happens before the decision's transaction, so a freeze committed between the two is not seen by that decision (already so on `main`).
- Files to read first: `trust/recorder/freeze.go`, `portadapters/trust/freeze_pending.go`.
- Do not touch: the clearing rules in `freeze_row.go`.

# Session 2026-12-24 WAT · RES-02 · G2: a cleared target, and the freeze read by target

## Session summary
- What changed (noema#1657): migration `0079_record_read_freezes.sql`; `record/chain/read_freezes.go`; `trust/reconcile/freeze_row.go` and `trust/intake/freeze_set.go` (the freeze names the content of the evidence it was found on); `orchestrator/portadapters/trust/{freeze_pending.go,freeze_row.go}`. `origin/main` (856fac997) is merged; one import conflict in `evidence/readseal/readseal.go`, both lines kept.
- Why: A1966, "A cleared target freezes again only when the evidence differs from what the operator cleared", and DEBT-60 (each question read the tenant's whole chain).
- Red `dae5c932b`: `freeze_operator_cleared_test.go:73: 1 freeze rows, want one that names the evidence it was found on`. Green `f6b8ef1e9`.
- Tests added (REQ-RES-002, INV-20, INV-12): `TestATargetAnOperatorClearedFreezesAgainOnlyWhenTheEvidenceDiffers`, `TestEvidenceThatIsNotKnownToBeWhatTheOperatorClearedFreezesAgain`, `TestTheFreezeOfATargetIsReadWithoutTheWholeChain`, `TestTheFreezeNamesTheContentOfTheEvidenceItWasFoundOn`, `TestTheFreezesOfATargetAreReadByTargetForTheLoginsTenantOnly`, `TestAnOperatorsClearingHoldsUntilTheEvidenceDiffersThroughTheComposedCore`.
- Hand mutants: 12 run, 10 caught by a named test, 2 equivalent: an unknown content already never equals a stored one, and the row policy of `record_event` alone already hides another tenant's rows from the function.

- After the merge: 0079 failed the seven tests of `./platform/db` that apply every migration as the login that is not a superuser ("permission denied for schema public"). It now lends the function's new owner CREATE on the schema for the ownership change alone and takes it back, as 0055 and 0067 do. `./platform/db`, `./trust/...`, `./record/...`, `./cmd/core`: ok locally.

## Readings taken (to confirm)
1. "What the operator cleared" is the content digest of the whole evidence snapshot (A435), stored in the freeze row as `evidence_content_hash`. A change in any item, not only in the contradicting facts, freezes again: the stricter reading.
2. Only an operator's clearing (`admin`) counts. A contradiction that Trust's own escalation cleared freezes again on the next decision that finds it.
3. A clearing lifts the recorded freeze. The freeze that follows from the classification itself holds while the classification does, so a compensated target still takes no write.
4. Review condition 3 on noema#1657 stays as built: one open row for each target and cause, so an open contradiction does not stand in for a compensation.

## Pre-work for the next agent
- Exact next step: US-14 on the benchmark stack, once the runner can serve its split state.
- Open questions (owner): readings 1 to 3 (Architect).
- Files to read first: `freeze_pending.go`, `freeze_row.go`, migration 0079.
- Do not touch: the order of the events in `trust/recorder/recorder.go`; noema#1658, noema#1674 and noema#1678 edit it too.
