# RES-04 · reversal precedence

Updated 2026-11-28. All data is SYNTHETIC. Owner: C2 (plan row RES-04; order A777 to A783, "Start G2", relayed; the committed record `DEC-2026-11-28-architect-rulings-a777-a783` names no detail, so the plan row, PERD REQ-RES-004 and US-13 are the specification).

## Task card
- Task: RES-04 · REQ-RES-004 (US-13, EC-S07, EC-K02; depends on REQ-EXE-003) · SoT: INV-03, INV-16, INV-20, §35.5 · Needs: RES-02.
- Done when (plan): US-13 passes. **Not met by this PR.** US-13 is an end-to-end story (a reversal lands mid-investigation, classification REVERSED_CONFIRMED, zero new writes, the explanation cites the reversal) and needs the composition and the Trust side below.
- Allowlist: `services/core/execution/controller/{precedence.go,precedence_test.go}`, this file.
- Acceptance criteria for this slice: at E7 a grant whose target's reversal is observed is void as `STATE_CHANGED` and reaches nothing (no spend, no dispatch, no receipt); a capability the pack allows after a reversal is not stopped; a reversal read that cannot be made voids the grant as `REVALIDATION_UNAVAILABLE`, never "not reversed".

## State
- **Built:** `controller.Precedence` (a `Revalidator` in front of an inner one), `ReversalReader` (the port: `Reversed(ctx, tenantID, targetRef) (bool, error)`) and `FactReversal`. The controller names no classification (the reader answers a boolean); the existing E7 path records `REVALIDATION_FAILED` with the changed fact and `GRANT_VOIDED` (`STATE_CHANGED`). The void is at presentation (E7), as the Founders' D8 and A312 have it for a superseded version: no eager void of open grants.
- **Not built, and why:**
  1. The reader's implementation and the composition (`cmd/core`: `Precedence{Inner: bridge.CaseRevalidator…, Reversals: …}`): a fresh reconciliation of the target through Trust's reconciler answers `Classification == REVERSED_CONFIRMED`. It crosses execution and trust, so it lives in the composition (EL's list), not in `execution`.
  2. `AllowedAfterReversal` as pack data ("escalation or evidence actions required by policy"): the pack has no member for it (the same kind of decision as the freeze allow-list, `trust_limits.json`). Decision needed (AGENT-02): **default** the list is empty, so every write capability is stopped after a reversal (the safer reading); an additive pack member listing the capabilities that stay allowed. **Invalidated by** the Architect placing the list in `trust_limits.json`.
  3. The Trust side, "no new writes after the reversal": at T10 a REVERSED_CONFIRMED classification with no pack escalation goes on (`goesOnUnmapped`), so a new write decision on a reversed target is not refused. The result and reason code for it (ESCALATE with which code, or a REJECT) are not specified by PERD §23.3; this PR does not choose one. Decision needed (Architect).
  4. "The explanation cites the verified reversal": the REVERSED_CONFIRMED explanation text exists (`status_explained/REVERSED_CONFIRMED`); US-13's whole story is not run.
  5. R4: "a reversal that conflicts with other facts falls to R4": already RES-01 and the reconciler's rules.

## Session 2026-11-28 · C2 · RES-04

### Session summary
- What changed (PR links): the E7 reversal precedence (this PR).
- Why: REQ-RES-004 voids open grants of a reversed transaction as STATE_CHANGED.
- Risks, and how they are contained: a new wrapper; nothing is wired, so no behaviour changes until the composition uses it. It fails closed: no inner, no reader or an unreadable reversal voids the grant (INV-16).
- Tests added (REQ-RES-004, INV-03, INV-16): seven in `precedence_test.go`, through the real controller over the deterministic simulation. Red at `5d2a5a0e5` (assertions; CI red not observed: queue). Hand mutants: 6 run, 1 survived (the changed fact was not asserted) and was killed by `TestAnObservedReversalIsNamedAsTheChangedFact`; 6 of 6 killed after.
- Regression cases added: none beyond the tests.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: EL composes `Precedence` and the reader (a fresh reconciliation) in `cmd/core`; the Architect rules items 2 and 3 above; then US-13 end to end.
- Files to read first: `services/core/execution/controller/precedence.go`, `trust/intake/steps_t10_t12.go` (`goesOnUnmapped`).
- Do not touch: the controller's E-steps.

# Session 2026-12-23 · RES-04 · G2

## Audit (what `main` already had)

| Done-when item | What `main` satisfied | What this adds | What is still missing |
|---|---|---|---|
| "US-13 passes": a reversal between the grant and the dispatch makes no write | `controller.Precedence` and its port (`execution/controller/precedence.go`), which nothing composed | the reader (`evidence/readseal/fresh.go`), the judgement (`cmd/core/compose_compensation.go`) and three lines of wiring in `cmd/core/compose_writepath.go`; proved on a real stack (`cmd/core/res04_compensation_test.go`) | the US-13 benchmark run |
| No new writes after a reversal | the derived freeze at T10 (`trust/intake/steps_t10_t12.go`, `freezesTarget`; `status/RES-04-reversal-freeze-t10.md`) | nothing | the freeze row in the decision transaction (RES-02) |
| Escalation and evidence writes allowed by policy | the pack's `allowed_under_freeze` (A789, A794) | the same list at E7, read from the pack the grant names | nothing |
| The reversal is recognised from evidence | rule R3 in the rule set | nothing: the pack is not this task's | **a mapping row that reads a reversal (open decision 1)** |

## Session summary

- What changed: at E7 a write the pack does not allow after a compensation has its target read again, reconciled and judged before the grant is spent. The read is the tenant's own Evidence adapter, as the grant's principal. It never uses the sealed snapshot or a model.
- What each read gives:
  - compensation confirmed: `REVALIDATION_FAILED` naming `reversal_observed`, then `GRANT_VOIDED` `STATE_CHANGED`;
  - a source that failed, is stale or ambiguous, an unsettled classification, an open convergence window, no known version of the target, no reader for the tenant or an unserved pack: `GRANT_VOIDED` `REVALIDATION_UNAVAILABLE`;
  - the target's version moved and no compensation is shown: `STATE_CHANGED` naming `target_version`; a governed write is left to its own revalidator, which already compares that version;
  - settled and unmoved: the inner revalidator decides, as before.
- Why: REQ-RES-004; before this, the reversal in the test did not stop the write.
- Risks, and how they are contained:
  - Each write that is not allow-listed now makes one more read of the target (four evidence items with the stand-in). Every read keeps its configured timeout; no limit changed. A fault plan that counts calls (`nth_call`) sees the extra calls.
  - A reversal that posts after the E7 read and before the target commits is not seen. This narrows the gap; it cannot close it. A target's own conditional write is what closes it.
- Tests added (REQ-RES-004, US-13, INV-03, INV-12, INV-16, INV-17, INV-19): `cmd/core/res04_compensation_test.go`, `cmd/core/compose_compensation_test.go`, `evidence/readseal/fresh_test.go`.
- Regression cases added: none beyond the tests.
- Debt entries: none. Conflicts raised: none; two open decisions below.

## Open decisions

1. **The shipped mapping reads no reversal** (owner: Architect). `packs/fintech/evidence_mapping/mapping.v1.json` has no `reversal` row, and its note says the Architect approves each row. So with the shipped pack no read can be classified as a confirmed reversal, here or at T10. A reversal still stops the write, because the ledger's version moved, but the Record names `target_version` and not the reversal. The tests that see `reversal_observed` add a SYNTHETIC row (`cmd/core/testdata/res04_compensation.json`) to an in-memory copy. Smallest default: a row over the ledger's `REVERSAL` entries.
2. **Safer readings to confirm** (owner: Architect; AGENT-20): a pending compensation, and a moved target version with no compensation shown, both stop the write. T10 lets a pending compensation go on; no shipped rule set returns it.

## Overlaps with open branches

- `cmd/core/execution_side.go` (#1637, #1630, #1628, #1625, #1622, #1548): not touched. The wrap is in `buildWritePath`, beside `writePathDispatcherOf`, which hands the revalidator to `execution_side.go`.
- `cmd/core/compose_writepath.go`: also edited by the BEN-39 branches, CAP-01, EXE-05, OBS-06, SEC-20, STM-01 (plan source) and UI-01. Three lines here.
- `execution/controller/precedence.go`: edited by TRU-02 (intake clarification); not touched here.
- RES-02 (freeze row): also edits `evidence/readseal/readseal.go`. Here that file only gains the helper `scopeOf`, used by its two existing reads.

## Adversarial QA

- Red: seen failing locally at `b151f8fdb`, on assertions: "the target received 1 complaint commands; want none: the write was dispatched". Not seen in CI yet: the branch is not pushed. After the red, the tests' names and comments were reworded for the neutrality guard and their raw words moved to a data file; no assertion changed.
- Hand mutants: 26 run, 26 killed. Three survived a first run and were then killed by cases added for them: the reader's kind not checked (`TestTheAllowListTheGovernedWriteAndASecondReader`), the adapter's own reader changed (`TestAFreshReadDoesNotChangeTheAdaptersPortReader`), and the token of an incomplete read kept (`TestAFreshReadIsRecordedForTheRevalidationAndSealsNothing`).
- Cases run: a failed read, an unavailable ledger, a pending and a posted reversal, stale, ambiguous, contradictory and unauthorised sources, no items, no version, another tenant, another principal's scope, another kind, a malformed or over-long reference, an unserved pack, two readers of one kind, a void grant presented again.
- Try to break: a grant cannot choose a looser list, because an unserved pack reference is refused and the reference is under the grant's signature; a failed record of the read stops the write (EC-E16); an Evidence port of an unknown type gives no reader, so the write is refused.
- Not applicable: a crash inside the read (nothing is spent before E8, and the controller's crash tests cover the boundaries); huge payloads (the readers' own bounds are unchanged).
- Concurrency: the readers are copied for each read; the tests pass under `-race`.
- Not run: the benchmark, and any full-stack Compose run.

## Pre-work for the next agent

- Exact next step: a ruling on the mapping row, then US-13 end to end with the ledger's delayed reversal.
- Open questions (owner): the two decisions above (Architect).
- Files to read first: `cmd/core/compose_compensation.go`, `evidence/readseal/fresh.go`.
- Do not touch: the controller's E-steps; the pack's allow-list.

# Session 2026-12-24 · RES-04 · G2 (A1965)

This section replaces what the section above says about the pack's list after a compensation. A1965: the pack may allow LOG_REFERENCE as a handoff step during a contradiction or an unknown outcome; after a confirmed reversal, no further write is made.

## Audit (what the branch already had)

| Done-when item | Already on the branch | What this adds | Still missing |
|---|---|---|---|
| "US-13 passes": a reversal between the decision and the dispatch | the read at E7 (`cmd/core/res04_compensation_test.go`), skipped for a listed capability | the read is made for every capability; a listed one is stopped too (`TestACapabilityThePackListsIsStoppedByACompensationToo`) | the benchmark run |
| "US-13 passes": a reversal between the dispatch and the verification | nothing | `TestACompensationBetweenTheDispatchAndTheVerificationStopsEveryLaterWrite` (`cmd/core/res04_late_reversal_test.go`) | the benchmark run |
| A listed step goes out while the state is in doubt | the reference was void in every doubt state | `TestAReferenceGoesOutWhileTheStateIsInDoubtOnlyWhenThePackListsIt` (composed), `TestA1965AListedStepGoesOnDuringAContradictionAndNeverAfterACompensation` (T10) | the pack does not list it (pack value) |
| The core reads a reversal through a pack row | the reader takes whatever the mapping gives; the tests use SYNTHETIC rows | nothing: no schema change is needed | the rows in the shipped mapping (pack value) |

## Session summary

- What changed: `controller.Precedence` reads the compensation first for every capability; `reconcile.WriteFreeze` derives the freeze and leaves no allowed capability after a confirmed compensation (T10, T14 and the step's Permission use it); a continuation of the handoff plan passes T10 during a contradiction when the pack lists its capability. `origin/main` (6b290025f) is merged in.
- Why: A1965, REQ-RES-004.
- Risks, and how they are contained:
  - **An unreadable source counts as doubt.** So a listed step still goes out when the target cannot be read again; only a compensation that a source shows stops it. The inner revalidation (evidence age, permissions, freeze) still runs. For the Architect to confirm.
  - Every write, listed ones included, now costs one more read of its target. A fault plan that counts calls (`nth_call`) sees them.
  - A reversal that posts after the read and before the target commits is not seen. This narrows the gap; the target's own conditional write closes it.
- Tests added (REQ-RES-004, US-13, INV-03, INV-07, INV-20): those above, `trust/reconcile` and `portadapters/trust/stepfacts_test.go` (`TestAConfirmedCompensationPermitsNothing`), and `TestACompensationThatOneSourceShowsStopsTheWriteWhenAnotherFails`, added for a mutant that survived.
- Tests whose expectation changed, openly: the cases that pinned "a listed capability is not read again" and "a listed capability passes after a compensation" state the rule A1965 replaced; each has the opposite assertion now.
- Debt entries: none.
- Conflict raised: PERD REQ-RES-004 still allows "escalation or evidence actions required by policy" after a reversal. A1965 is the later recorded decision and is followed; the PERD needs a new version.

## Pack values this needs (not in this change: A1053)

| File | Path | Why | If absent |
|---|---|---|---|
| `packs/fintech/limits/trust_limits.json` | `/allowed_under_freeze` | the logged reference goes out while the state is in doubt | the reference is stopped then |
| `packs/fintech/evidence_mapping/mapping.v1.json` | `/rows` | a posted ledger entry of the reversing type is read as the compensation | no read is classified as COMPENSATION_CONFIRMED; the write still stops, and the Record names `target_version` |

## Overlaps with open branches

- The handoff delivery branches (EXE-18) edit `trust/intake/steps_t10_t12.go` and `gates_t13_t15.go`. Their T10 lets a handoff step through after a confirmed compensation; the read at E7 here stops it. The two need one reading before both merge.
- RES-02 (freeze row) edits `trust/reconcile` and the Recorder; no shared line.

## Adversarial QA

- Red `003e38c68`, seen failing locally on assertions; not seen in CI, the branch is not pushed from here.
- Hand mutants of this change: 17 run, 17 killed. One survived a first run (an observed compensation ignored when another source fails) and got its own test.
- Replayed: a void grant presented again reaches nothing. Concurrent: the readers are copied for each read; run under `-race`. Crash at each step: nothing is spent before the read; the controller's crash tests cover the boundaries. Wrong tenant, wrong target: refused by the reader (INV-12). Late reversal: the two composed tests. Lying target: a source that shows no compensation and another that does gives the compensation.
- Not applicable: huge payloads (the readers' bounds are unchanged).
- Not run: the benchmark stack, and US-13 on it.

## Pre-work for the next agent

- Exact next step: the two pack values, then US-13 on the benchmark stack.
- Open questions (Architect): is an unreadable source a doubt in which a listed step may go out; does a new request on a compensated target still end in a handoff that is delivered (OD-P-264(c)), since its handoff write is now stopped too.
- Files to read first: `services/core/execution/controller/precedence.go`, `services/core/trust/reconcile/freeze.go`, `services/core/cmd/core/compose_compensation.go`.
- Do not touch: the controller's E-steps.

# Session 2026-12-24 23:55 WAT · RES-04 · G2 (a recorded reversal holds)

## Session summary
- What changed: a freeze whose open cause is a confirmed compensation now reads as its own state, `FreezeCompensated`, and no capability is allowed under it (`reconcile.RecordedAllowance`, used by `StepFacts`). An operator's clearing is still the only way out (A802, A1966).
- Why: found by G2's adversarial review of the combined copy. The rule "after a confirmed reversal no further write" looked at the current classification only. When a later reading contradicted the reversal, or was older, the pack's list for a frozen target applied again, and a listed step could be granted (A1965, REQ-RES-004).
- Risks, and how they are contained: fewer writes only. A contradiction's own freeze is unchanged.
- Tests added (REQ-RES-004, INV-20): `TestACompensationOnTheRecordPermitsNothingWhateverTheReadingSaysNow`; five assertions now expect the narrower state; none is looser. Red commit `838554bea`.
- Hand mutants, each caught: `RecordedAllowance` returns the list; `State` never returns the new value; `ReadFreeze` reads it as unknown.
- Limit: the check just before the spend reads the live state, not the Record. A step granted before the reversal was recorded, whose target reads as in doubt when it is spent, can still go out. It needs a listed step, a grant still inside its lifetime and a reversal that two readings disagree on.
- Regression cases added: `services/core/orchestrator/portadapters/trust/stepfacts_test.go`. Debt entries: none. Conflicts raised: none new.

## Pre-work for the next agent
- Exact next step: SR's read of this push (Trust logic).
- Open questions (owner): PERD REQ-RES-004 against A1965 (Architect), unchanged.
- Files to read first: `trust/reconcile/freeze_row.go`, `stepfacts.go`.
- Do not touch: the pack's list.

# Session 2026-12-25 07:40 WAT · RES-04 · G2 (A2119)

## Session summary
- What changed: the check before the spend keeps two lists. On a target that a contradiction freezes only the pack's `allowed_under_freeze` goes on (INV-20); in any other doubt that list and the capabilities the pack binds to CREATE_WORK_ITEM, ROUTE_WORK_ITEM and APPEND_EVIDENCE go on (`cmd/core/compose_compensation.go`, `execution/controller/precedence.go`).
- Why: A2119 emptied the finance pack's list. The check used that one list for every doubt, so with it empty no case could be opened when the outcome of a write was not known. A2119 and A2048 say that the case step keeps its behaviour everywhere but on a frozen target.
- Risks, and how they are contained: the second list is read from the pack's own bindings, names internal writes only, and never applies to a contradiction or after a confirmed compensation. LOG_REFERENCE is not on it: it goes out in a doubt only when the pack lists it as a handoff step (A1965).
- Tests added: `TestACaseStepGoesOutOnAnUnknownOutcomeAndNeverOnAFrozenTarget` (composed, seen red), `TestAFrozenTargetAndAnUnknownStateHaveAListEach`, and the case-step assertion of `TestTheAllowListIsThePacksOwn` (INV-20, REQ-RES-004, US-14).
- Debt entries: none.
- Conflicts raised: none; A2119 governs the pack value that A1965 had proposed.

## Pre-work for the next agent
- Exact next step: none in the core.
- Open questions (owner): none.
- Files to read first: `cmd/core/compose_compensation.go`.
- Do not touch: the pack's `allowed_under_freeze` list.

# Session 2026-12-25 10:20 WAT · RES-04 · G2 · the handoff after a confirmed reversal, from end to end (A2153)

## Session summary
- What changed: a test, `services/core/cmd/core/res04_handoff_test.go`. After a reversal that Outcome confirmed, no further write is made for the matter, and the handoff to a person is still delivered.
- Why: ruling A2153. The code already did this; nothing proved it from end to end.
- Tests added (INV-04, INV-07): `TestA2153AfterAConfirmedCorrectionNothingIsWrittenAndTheHandoffIsStillDelivered`. Mutant: with the ordinary reconciler in place of the one that stops the writes, it fails.
- Conflicts raised: none.

# Session 2026-12-25 13:45 WAT · RES-04 · G2 · the check before a write had no reader in the composed core (SR2 on noema#1830)

## Session summary
- What was wrong: UND-07's gate stands in front of the Evidence port. `freshTargetsOf` did not look through it, so in the composed core the last check before a write had no reader. A case step or a listed step then went out after a compensation or on a frozen target, and every other write was voided `REVALIDATION_UNAVAILABLE`. `/readyz` said 200.
- Why no test saw it: the RES-04 tests gave the check the port without the gate, and the composition test took the gate off before it looked. Neither small pull request has the fault: only #1830 holds both the gate and the check.
- What changed: `freshTargetsOf` looks through the gate, and a port it does not know refuses the write path at start.
- Tests (REQ-RES-004, INV-20, A1965, A2119): the test world of `res04_*` now takes the port as the composition gives it; `TestTheWholeCoreComposes…` asks for a reader of the tenant's targets; `TestAWritePathIsNotBuiltOverReadersItsCheckCannotSee` (new). Seven of the first two kinds seen failing first, locally, in the red commit (the new one came with the fix); in three of them the target received a write.
- The rehearsal `rehearsal-20261225T112531Z` ran on a core with this fault. It was run again on the repaired tree (`rehearsal-20261225T125644Z`, SYNTHETIC): each of the 47 checks before a write now makes 4 more reads, none refused a write, and no case of the suite makes one refuse. Only the unit and composed tests show a refusal.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of `compose_compensation.go`.
- Files to read first: `services/core/cmd/core/compose_compensation.go`, `compose_evidence_gate.go`.

# Session 2026-12-25 13:58 WAT · RES-04 · G2 · what the race run of `cmd/core` found in the fix above

## Session summary
- The race run found no race, and three memory tests (`TestECX15…`) that failed: their stand-in evidence port reads no source, and the write path is refused over a port that it cannot look into. The refusal is right. The test world now tells the write path that there is no reader, and asserts what it did before.
- Looking for the same fault one level down: a reader hidden inside a tenant's own map was skipped without a word. It is refused now, as at the outer level.
- Tests (REQ-RES-004, INV-20): three rows in `TestTheFreshReadersAreEachTenantsOwn`, two seen failing first, locally.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads `freshTargetsOf` in `compose_compensation.go`.

# Session 2026-12-25 15:54 WAT · RES-04 (A2209, EL's second finding on noema#1665)

## Session summary
- What changed: a target that nothing reads now stops every write. Before, a missing reader read as "the state is in doubt", so a step that may go on in a doubt went out with no check made.
- Why: a missing reader is a fault of the composition, not a doubt about the state. The start already refuses a port it cannot see through; this covers a tenant or a kind of target with no reader.
- Risks, and how they are contained: a case step on a kind of target with no reader is now refused (REVALIDATION_UNAVAILABLE) and goes to a person. The composed tests hold that the real case steps still go out in a doubt.
- Tests added: `TestATargetThatNothingReadsStopsAListedCapabilityToo` (INV-03, INV-17). One line of `TestTheAllowListTheGovernedWriteAndASecondReader` expected the write to go on; it now expects a refusal, which is stricter.
- Regression cases added: the same two tests.
- Debt entries: none.
- Conflicts raised: none.
- Red: `0d004a315`, seen failing locally only; green: `ddb4e3692`.
- The same for a reader that is composed and not wired: red `7ae73d0fc`, green `b307c9f3a`. The poisoned-memory test (MEM-01) had no reader and passed only through this gap; it now composes one.

## Pre-work for the next agent
- Exact next step: SR reads `execution/controller/precedence.go` again.
- Open questions (owner): none.
- Files to read first: `execution/controller/precedence.go`, `cmd/core/compose_compensation.go`.
- Do not touch: the two lists of steps (A2119, A2048).

# Session 2026-12-27 00:50 WAT · RES-04 (A2313, OD-P-327: a partial reversal)

## Session summary
- What changed (PR links): in noema#1830, the Boolean form of the evidence mapping gains one closed member, `same_as` (`services/core/trust/reconcile/mapping/same_as.go`). The field is set only when exactly one posted element and exactly one original are listed, and every member named is known and equal in both. In noema#1831, the pack uses it for the amount in minor units and the currency, and gains rule R9.
- Why: a reversal was read as confirmed whatever its amount. The ruling: confirmed only on an exact match; anything else goes to a person.
- Reading taken: two halves that add up are not confirmed. The ruling speaks of "the reversal's amount", so nothing is added up. A fee-only reversal is a smaller one.
- Contract: no file in `contracts/` describes the evidence mapping; its grammar is this package's. The member is optional, so a mapping without it reads as before. The pack's own version moves.
- Risks, and how they are contained: with the comparison alone, a part returned on a transfer that was credited was told as "successful". Rule R9 stops that. The two pull requests go in together, this one first; until then the core's tests add R9 to a copy of the pack's rules in memory.
- Tests added (REQ-RES-004, REQ-RES-001, INV-19, INV-03): `same_as_test.go`, `internal/corpus/unconfirmed_test.go` and the full table in `reconcile_test.go`, `TestUS13AReturnThatIsNotTheWholeAmountGoesToAPerson`, `TestACompensationThatIsNotTheWholeAmountIsNotConfirmedAndStillStopsTheWrite`.
- Regression cases added: the above. No assertion was weakened. The US-18 scenario now gives both entries their amount, because an amount that is not given is never confirmed.
- Debt entries: `withUnconfirmedRule` in the corpus test and `unconfirmed_rule` in the US-13 scenario can go once the pack on `main` carries R9.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none for A2313 once both pull requests merge.
- Open questions (owner): none.
- Files to read first: `same_as.go`, `packs/fintech/recon_rules/rules.v1.json` (R9).
- Do not touch: the order of R2, R9 and R5.
