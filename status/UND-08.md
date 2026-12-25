# UND-08 · provider outage

Updated 2026-11-28. All data is SYNTHETIC. Owner: C2 (plan row UND-08; order A777 to A783, "Start G2", relayed; the committed record names no detail, so the plan row, PERD REQ-INT-002, PUS-04 and EC-E15 are the specification).

## Task card
- Task: UND-08 · REQ-INT-002 (PUS-04, EC-E15) · SoT: INV-02, INV-16, AGENT-07, AGENT-28, BD-16 · Needs: UND-03.
- Done when (plan): PUS-04 and EC-E15 pass. **Not met by this PR.**
- Allowlist: `services/core/understanding/{gate.go,interpreter/interpreter.go,interpreter/interpreter_test.go,interpreter/provider_outage_test.go}`, this file.
- Acceptance criteria for this slice: when every provider errors, times out or returns a refused reply (the model service's `PROVIDER_UNAVAILABLE` envelope), the Interpreter records `INTENT_REJECTED_AT_GATE` with the reason `PROVIDER_UNAVAILABLE` first, returns the gate's `*understanding.Rejection` (so the run ends `REJECTED_AT_GATE`, a safe "try again"), and saves nothing; any other model-service failure is unchanged.

## State
- **Built:** `understanding.ReasonProviderUnavailable`; `Interpreter.providerUnavailable`. Before this, a provider outage was a bare `CompileFailure` error: the orchestrator's run returned an error and the investigation stayed in INTERPRETING with nothing recorded. The port (`portadapters/interpreter`) already maps a `*Rejection` to `GateFailed`, so the run now ends `REJECTED_AT_GATE` with no change there.
- **One existing assertion changed (disclosed):** `TestEveryWayTheModelServiceCanFailIsClassifiedAndNothingIsRecordedOrSaved` listed `FailureProviderUnavailable` among the four classes that stay an unrecorded `CompileFailure`; REQ-INT-002 now says it is `REJECTED_AT_GATE (PROVIDER_UNAVAILABLE)`, so that class is removed from that loop and covered by the new, stricter tests. The three other classes keep their assertions.
- **Not built, and why:**
  1. `PROVIDER_FAILOVER` in the Record (PUS-04: `noema_provider_failover_total` incremented). The metric and the telemetry event exist in the model service (`harness/core.py`); the core never writes `PROVIDER_FAILOVER` to the Record, because the model service holds no Record credential (INV-29) and the compile response carries no failovers. Decision needed (AGENT-02, a contract change): an optional `failovers` member of the compile response (provider ids and `ProviderFailoverReason` only, additive v1, AGENT-15) that the core's Interpreter records. **Smallest safe default:** that member. **Invalidated by** the Architect choosing to leave the Record without the event and keep the metric only.
  2. EC-E15 end to end: a failover that reads the turn differently is a new Intent Object version (INP-01's version identity and the contradiction flag already make the version and flag a change); resolution and Trust running again, and the refusal of the old decision, confirmation or grant at its next use (E3, `INTENT_SUPERSEDED`), exist in pieces but no test runs the whole story. It needs the composition of INP-01 (EL's list, A783).
  3. A model service that cannot be reached (`UNAVAILABLE`), answers badly (`MALFORMED`) or refuses the input (`INPUT_INVALID`) is still an unrecorded error and leaves the run in INTERPRETING. REQ-INT-002 speaks only of every provider failing; the "try again" for these is a separate decision (Architect).

## Session 2026-11-28 · C2 · UND-08

### Session summary
- What changed (PR links): the provider outage path of the Interpreter (this PR).
- Why: REQ-INT-002 says the result is REJECTED_AT_GATE (PROVIDER_UNAVAILABLE), never a heuristic guess.
- Risks, and how they are contained: a new reason code in an existing recorded event (`reason_codes` is a free upper-case list; `Recorder.Rejected` already validates the shape). The Record comes first: if it cannot take the event the result is `ErrRecord`, never a "try again".
- Tests added (REQ-INT-002, INV-16): `provider_outage_test.go` (3). Red at `b55a84b89` (assertions; CI red not observed: queue). Hand mutants: 4 run (no mapping, every class mapped, Record error ignored, wrong reason), 4 killed.
- Regression cases added: none beyond the tests.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Architect rules item 1 (the failovers member) and item 3; then EL composes INP-01 and the EC-E15 story is run.
- Files to read first: `services/core/understanding/interpreter/interpreter.go` (`providerUnavailable`), `services/model/noema_model/harness/core.py` (failover accounting).
- Do not touch: the model service's failover order or timeouts (AGENT-28).

# Session 2026-12-23 · UND-08 · G2

## Audit
| Done-when item | What `main` satisfied | What this adds | What is missing |
|---|---|---|---|
| PUS-04: failover, then a safe "try again", no guessed intent | The failover order and the metric in the model service; the outage refusal in the Interpreter (`provider_outage_test.go`); the recording of failovers in the Interpreter (`failover_record_test.go`, `record_test.go`). **But `cmd/core` never set `interpreter.Config.Failovers`, so the real core never wrote PROVIDER_FAILOVER** | `cmd/core` sets it at both places it makes an Interpreter; tests through `buildUnderstanding` | A stack run that really fails over: the bench harness file has one provider, and it is a recorded decision that this change does not touch (A1232) |
| EC-E15: another reading is a new intent version; old decisions and grants are void | The E3 check (`execution/controller`, `execution/ledger`) | Nothing | The end-to-end story. It needs the follow-up path (INP-01), which nothing calls yet |

## Session summary
- What changed (PR links): `services/core/cmd/core/wire_understanding.go` (two settings of the same member), a new test file, the Interpreter's README, this file.
- Why: a requirement that was built and tested was switched off in the real core.
- Risks, and how they are contained: a turn with a failover now writes one more Record event for each failover, and a Record that refuses one stops the turn with nothing saved (EC-E16, the rule the Interpreter already had). Nothing is decided on a failover (INV-02). No new setting, contract, event type or migration: the event, its writer and its reasons were already in the contract.
- Tests added (REQ-INT-002, PUS-04, REQ-AUD-001, INV-02, INV-12), `cmd/core/wire_understanding_failovers_test.go`, each for the one pack and for a pack of a tenant's set: `TestTheComposedCoreRecordsTheFailoversOfAnAdmittedTurn`, `TestTheComposedCoreRecordsTheFailoversOfAnOutageBeforeTheRefusal`, `TestTheComposedCoreRecordsNoFailoverWhenNoneHappened`. They assert the order, the reason, the two providers, the turn's correlation, the actor, the emitter, and that another tenant's Record holds nothing.
- Red: commit `898af9d38`, seen failing locally: `the Record holds [INTENT_ADMITTED]; want [PROVIDER_FAILOVER alpha>beta TIMEOUT PROVIDER_FAILOVER beta>gamma REFUSED_REPLY INTENT_ADMITTED]`. The "none happened" test passes on both sides; it is a guard.
- Regression cases added: the tests above. Debt entries: none. Conflicts raised: none.

## Overlap
- noema#1630 (draft, OBS-06) changes the `Compiler:` line of the same two settings blocks. A trial merge of the two branches has no conflict (`git merge-tree`).

## Adversarial QA
- (a) Hand mutants, each restored: the one-pack place not wired, killed; the pack-set place not wired, killed; a nil recorder at the one-pack place, killed (all by the first two tests above).
- (b) Boundary and fault cases. Empty: no failover gives no event. Huge or malformed: the client refuses more than 32 failovers and any other shape (`understanding/client_failovers_test.go`, unchanged). The Record refuses a failover: `TestAFailoverThatCannotBeRecordedStopsTheCompileAndSavesNothing` (Interpreter level, unchanged). Wrong tenant: the second tenant's Record is asserted empty; each event goes through the tenant's own login. Crash between two events: each event is its own transaction, so the Record may hold some failovers and no result for that try; a new try records its own. That is a true log of what happened, and nothing is decided on it. Concurrent turns: each has its own correlation; nothing is shared. Clock skew: not applicable.
- (c) Try to break it. A model service that invents failovers can add at most 32 log events of provider names and one of three reasons to its own turn; it cannot change the intent, a decision or another tenant's Record.
- (d) `git diff --stat origin/main...HEAD`: the four files above. (e) gitleaks, (f) CI and (g) `check_pr_trace.py`: see the PR body.

## Pre-work for the next agent
- Exact next step: the EC-E15 story end to end, once INP-01's follow-up path is composed (`UnderstandingParts.ResumeResolver` has no caller).
- Open questions (owner): should a missing `Failovers` stop the build of an Interpreter, so that this cannot happen again (Security Reviewer)? `failover_record_test.go` says today that it is allowed. How should a run end on UNAVAILABLE, MALFORMED or INPUT_INVALID from the model service (Architect; asked above)?
- Files to read first: `services/core/cmd/core/wire_understanding.go`, `services/core/understanding/interpreter/interpreter.go` (`recordFailovers`).
- Do not touch: the failover order, the timeouts and the harness's provider file.

# Session 2026-12-24 14:50 WAT · UND-08 · G2, a core with no failover recorder does not start

## Session summary
- What changed: `services/core/cmd/core/wire_interpreter.go` (new) is the one place the composition makes an Interpreter, and it refuses a configuration with no `Failovers`. Both places in `wire_understanding.go` go through it.
- Why: SR2's condition 1 on #1650. The Interpreter allows none and then drops the failovers with no error, which is how the recording was built, tested and off in the real core.
- Risks, and how they are contained: the core stops at start instead of losing events. Today's composition always sets the recorder, so nothing changes in a run. The Interpreter's own rule is not changed: its tests still build one without a recorder.
- Tests added (REQ-INT-002, REQ-AUD-001, EC-E16), `cmd/core/wire_interpreter_test.go`: the refusal, and a read of the package's own source that `interpreter.New` is called only there. Both seen failing first.
- Regression case: `services/core/cmd/core/wire_interpreter_test.go`. Debt, conflicts: none.

## Overlap
- #1630 (draft, OBS-06) changes the line under one of the two calls, so whichever merges second has a one-line conflict: keep `composedInterpreter(` and #1630's `Compiler:` line. Stacking on it was not possible: its branch does not have #1650 yet.

## Adversarial QA
- Hand mutants, each killed: the check dropped (the red commit is that state); either place calling `interpreter.New` directly.
- Boundary: the Interpreter's own refusal of a missing gate still holds. Not covered: a recorder that is a typed nil pointer; both places build it as a literal.

## Pre-work for the next agent
- Exact next step: none for this. The EC-E15 story is still open (see above).
- Do not touch: the failover order.

# Session 2026-12-25 15:02 WAT · UND-08 · G2 · EL's findings on noema#1737

## Session summary
- What changed (noema#1830): a typed nil failover recorder is refused at start (`9bb6aab38`, `462c2ddcb`).
- Why: EL's adversarial review of 25 Dec 2026.
- Tests: each red was its own commit, seen failing first, locally. Hand mutants were caught.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: the green commit above.
