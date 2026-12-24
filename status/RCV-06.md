# RCV-06 · Recovery gaps 2, 3 and 4 (ruling A1424)

Owner: V (Voice). Tier 1. The pull request is stacked on `integ/gw1` (noema#1516; A773). This branch, `feat/RCV-06-recovery-gaps`, was cut from `integ/gw1` at `82ca8758`.

**Sources.**
- `docs` main: DEC-2026-12-17-rulings-a1421-a1424 (A1424); plan v1.48, row RCV-06; DEBT-84 to DEBT-87.
- `status/NEU-08.md` §14 to §16.
- REQ-RCV-001 and REQ-RCV-003; US-06 and US-16; INV-07; AGENT-08; A1405 (EL's commit `8d50eecbf` on `integ/gw1`); A1406.

## State (2026-12-17)

- **Gap 2: blocked.** It needs a ruling (§1) before any code.
- **Gaps 3 and 4: planned (§2), not started.** The order is 2, 3, 4.
- **Gap 1: memo sent to the Architect (§3). No code.**

## 1. Gap 2: what I need ruled

These are read on `integ/gw1` at `82ca8758`.

**Facts.**
1. `orchestrator/transitions.yaml:44`, PERD §28.2 RECOVERING: the only exit from RECOVERING is EVALUATING ("a RecoveryRequest is with Trust"). There is no arrow from RECOVERING to ESCALATED, nor to any other terminal state.
2. To reach a terminal Record-only state from RECOVERING with the existing arrows, the run must go to EVALUATING and get a fresh Trust decision. ESCALATE takes it to ESCALATING; that is EL's A1405 end state for a governed ESCALATE (`orchestrator/escalation.go:55-57` on `integ/gw1`). UNKNOWN takes it to BLOCKED_UNKNOWN.
3. **Trust has no recovery input.** No file under `services/core/trust` reads a prior verdict or a RecoveryRequest. A fresh evaluation is an ordinary evaluation, and the governed gate decides from the evidence lattice (`trust/intake/steps_governed.go:20-74`, `trust/finality/finality.go:66-77`). After an UNKNOWN or COMPENSATED write, the lattice can read EffectAbsentConfirmed, which is ELIGIBLE, then ALLOW, then a new grant, then a second dispatch under the same key. The key's budget (`runwrite.go:286-300`) allows a second dispatch. That breaks "no retry, no new grant" and the reason the runner stops today (`runwrite.go:249-258`; INV-07, A224).
4. A1424 says gap 2 "reuses A1405's Record-only path and adds nothing new". A1405's path starts from a governed ESCALATE decision. After an UNKNOWN verdict, no such decision exists unless Trust is asked again (fact 3).

**Options. I need one ruled.**
- **A. A Trust recovery rule.** In a fresh evaluation, the intake reads from the Record whether the plan's write step already has a verdict of UNKNOWN or COMPENSATED for its idempotency key. If it has, the gate decides ESCALATE (governed, so Record-only by A1405), before any other gate can ALLOW.
  - Touches `trust/intake` (a new read port and one gate line) and its adapter. That is Tier 1 Trust code, outside EL's A1405 lines.
  - Needs a reason code. Either a core code that already exists, or a new one, which is a contract change (AGENT-15).
  - The runner then takes the existing arrows: RECOVERING, EVALUATING, ESCALATING.
  - Satisfies "governed recovery always goes through a fresh Trust decision" and "no new grant".
- **B. A new arrow, RECOVERING to ESCALATED ("handoff, the verdict is UNKNOWN or COMPENSATED").** No Trust decision is involved. This is a change to PERD §28.2, which needs a change request and a decision record. It contradicts "governed recovery always goes through a fresh Trust decision".
- **C. A runner guard only.** The runner goes RECOVERING, EVALUATING, then asks Trust. It takes ESCALATE or UNKNOWN by the existing arrows. On ALLOW it never executes, and stops in EVALUATING with an error, as `ErrRecoveryBudgetSpent` does today (`runwrite.go:218-222`).
  - No new arrow, and no Trust change.
  - Trust may still issue a grant that is never spent; it expires by TTL.
  - The state is not terminal when Trust ALLOWs.

**My reading:** A is the only option that meets every line of the order. It adds a Trust rule and possibly a reason code, which is more than "adds nothing new". So it is the Architect's call.

## 2. Plan for gaps 3 and 4 (after the gap 2 ruling)

**Gap 3: a restart between a NOT_ACHIEVED verdict and Trust's new decision.**
- **Files:** `orchestrator/runwrite.go` (`ResumeWrite` accepts RECOVERING and EVALUATING) and `cmd/core/compose_surfaces_recovery.go:244` (adds those two states to the pass).
- **From RECOVERING:** re-read the verdict by key (`Verifier.Verify`, no write). On NOT_ACHIEVED or PARTIALLY_ACHIEVED, go to EVALUATING and get a fresh Trust decision. The budget count is taken from the Record through the last grant (`u.lastGrant`).
- **From EVALUATING:** the same, from the fresh decision onwards.
- **No second write:** the recovery runner's executor is `NoDispatch` (`compose_surfaces_recovery.go:44`). A new ALLOW therefore ends NEEDS_PERSON with its grant unspent, as STM-05 already rules (`orchestrator/recovery/recover.go:215`).
- **Test, red first:** testcontainers Postgres and `mock_ledger` with `lie_success`. Stop the run after the RECOVERING move, run the recovery pass, and assert:
  - Record events: a VERDICT of NOT_ACHIEVED, INVESTIGATION_STATE_CHANGED to EVALUATING, a new DECISION_MADE;
  - one DISPATCH_ATTEMPTED in total;
  - mock_ledger shows one call.

**Gap 4: the escalation workflow's outcome moves the investigation.**
- **Files:** `workflows/escalate.go` (a final activity that records the end) and `workflows/activities.go`. In `cmd/core`: the worker's activity wiring and the orchestrator recorder in the worker.
- **The move:** ESCALATING to ESCALATED, by the existing arrow "case verified, or handoff" (`transitions.yaml:48`). It is made for every end of the workflow: verified, stopped (any reason) and failed. The Record's verdicts say which.
- **Not added:** no new state, no queue, no owner, no new capability.
- **Test, red first:** a Temporal test environment and testcontainers. `mock_ledger` and mock-case faults on the create (timeout, then lying success), then assert:
  - the investigation is ESCALATED, never left in ESCALATING;
  - the Record shows a VERDICT for the create, and the state change.

## 3. Gap 1 memo (to the Architect; no code)

The RecoveryRequest is written in two places:
- `outcome/store/store.go:189-200,236-241`: the verdict's transaction, with the outbox topic `recovery.requested`;
- `execution/ledger/complete.go:18,22-60`: a void grant.

The table is `recovery_request` (migrations `0001`, `0007`), and the event `RECOVERY_REQUESTED` is in the record-event contracts v1 to v5. Nothing delivers it: `platform/outbox/dispatcher.go:72,91` has no production caller, and `cmd/core/compose_recoveryhandler.go:33-51` is built only in a test.

**Option A: wire the outbox dispatcher.**

Files:
- **Composition (new):** a composition file in `cmd/core` builds `outbox.New` with a handler for `recovery.requested`, plus its runner (a Temporal schedule or a loop).
- **Recovery handler:** `cmd/core/compose_recoveryhandler.go` is used in production.
- **Two missing ports:**
  - The Trust port that evaluates a RecoveryRequest (OUT-03, "a Temporal activity that calls Trust"). It does not exist, and Trust has no recovery evaluation (§1, fact 3), so it would be new Trust behaviour.
  - The ops-alert sink. Its home is an open question for the Ops Lead (`execution/recovery/recovery.go:52-55`).
- **New settings, with no defaults (AGENT-16):** the dispatcher's budget and timeout.

Contracts: `recovery-request.v1` exists. The outbox payload's shape for this topic would need to be pinned. Probably no Record contract change.

Tests: new composition and end-to-end tests. The existing tests of `outcome/store`, `execution/ledger` and `execution/recovery` stay.

Blast radius:
- **A live background path.** Every non-ACHIEVED verdict and every void grant becomes a Trust evaluation outside the run.
- **Double evaluation.** The write path already asks Trust again in-process after a NOT_ACHIEVED verdict (`runwrite.go:259-266`), so one verdict could get two fresh decisions.
- **An answer with nowhere to go.** A `RETRY_AUTHORISED` answer has no consumer that moves the investigation or spends a grant. Building one is a new resume path, which A1424 forbids. And nothing moves the investigation state off a background decision.

**Option B: stop writing the RecoveryRequest.**

Files:
- `outcome/store/store.go`: no recovery id, no outbox insert;
- `execution/ledger/complete.go`: no recovery row, no outbox event;
- possibly the SQL functions `outcome_record_verdict` and the void path, which would need a new forward-only migration (migrations are never edited);
- `execution/recovery` is left without a caller.

Contracts:
- The `RECOVERY_REQUESTED` event and the `recovery_request_id` fields stay readable (historical).
- The `GRANT_VOIDED` payload that names the request would need a minor version.

Tests that change:
- `execution/ledger` (`ledger_test.go`, `boundary_test.go`, `stale_version_test.go`);
- `execution/controller` (`controller_test.go`, `tier_gate_test.go`, `collision_test.go`, the `sim_*` tests);
- `outcome/store` and the verifier;
- `adapters/outcome_e2e` (`us06_test.go`, `effect_finding_recovery_test.go`);
- `execution/e2e`;
- `benchmark/runner/reconstruction.py`.

Blast radius:
- **It contradicts the SoT.** SoT §43.4 (line 2227) says "Anything except `ACHIEVED` creates a `RecoveryRequest` addressed to Trust". INV-28 (line 2397) says that at a watch's deadline "a RecoveryRequest goes to Trust". PERD §28.2 says RECOVERING means "a RecoveryRequest is with Trust", audited as `RECOVERY_REQUESTED`.
- **So B needs a SoT version** by the founders before any code (AGENTS §2, §11). Until then, B is a CONFLICT, not an option an agent can build.

**Summary.**
- **A:** no SoT change, but a live path and new Trust behaviour, and it overlaps the in-run re-evaluation.
- **B:** a smaller code change, but a SoT and PERD change first.
- **For both:** today the in-run re-evaluation after NOT_ACHIEVED is the only route back to Trust, and gap 3 makes it survive a restart.

# Session 2026-12-17 18:00 WAT · RCV-06

## Session summary
- What changed (PR links): this file only, on `feat/RCV-06-recovery-gaps`. No code.
- Why: A1424. AGENTS §3 step 6 (plan first) and §14 (stop on conflict).
- Risks, and how they are contained: none; no code.
- Tests added: none yet.
- Regression cases added: none.
- Debt entries: none new (DEBT-84 to DEBT-87 exist).
- Conflicts raised: gap 2 (§1). Gap 1, option B against SoT §43.4 and INV-28 (§3).

## Pre-work for the next agent
- Exact next step: the Architect rules on gap 2 (§1); then write gap 2's red test.
- Open questions (owner): gap 2 option; gap 1 option (Architect).
- Files to read first: `orchestrator/runwrite.go:140-300`; `orchestrator/escalation.go`; `trust/intake/steps_governed.go`; `orchestrator/recovery/recover.go`.
- Do not touch: EL's A1405 lines (`orchestrator/escalation.go:55-57`, `trust/intake` governed mark); C1's and C2's files; any threshold, TTL or retry budget.

# Session 2026-12-17 18:50 WAT · RCV-06 (after A1432 to A1434)

## State: stopped before code, on four findings that change what the A1432 tests can show (stop condition: sources conflict)

Each claim below was read at the file and line given, on `feat/RCV-06-recovery-gaps` after merging integ/gw1 `6ac55228a`.

1. **The real Outcome verifier never produces COMPENSATED.** `outcome/verifier/types.go:12-21` produces only ACHIEVED, NOT_ACHIEVED, PENDING_EXTERNAL and UNKNOWN ("COMPENSATED ... not produced in OUT-01"). No mock_ledger fault gives it. A COMPENSATED test needs a verifier stand-in for that one verdict.
2. **A spent dispatch budget is not a Record-only ESCALATE.** T12 escalates with `DISPATCH_BUDGET_EXHAUSTED` (`trust/intake/steps_t10_t12.go:429-430`). `Governed` is set only by the governed gate (`trust/intake/steps_governed.go:62`, `intake.go:133`). So `startEscalation` starts the escalation workflow (`orchestrator/escalation.go:55-57`), not the A1405 handoff. Making it Record-only is a Trust change.
3. **Trust never ends a governed write in WAIT.** The gate maps the table's WAIT to a governed ESCALATE (`steps_governed.go:17,57-62`, the AGENT-20 safer reading). Its query carries the sealed original, not the remedy's finding (`trust/intake/ports_governed.go:34-45`). After an UNKNOWN remedy, the original's finality is unchanged, so the table answers as it did the first time.
4. **After UNKNOWN, a re-ALLOW is never dispatched.** The effect slot answers VERIFY_BY_KEY for the same key on a DISPATCHED or UNKNOWN slot (`migrations/0049_effect_slot.sql:9-11`; `execution/ledger/spend.go:155-158`). The runner then takes the void arrow back to EVALUATING (`orchestrator/runwrite.go:200-214`). So "UNKNOWN, effect found by key, ends ACHIEVED" needs a re-verify of the old grant. No arrow or port does that today.

**Rig.** No Go test starts the real mock_ledger binary or runs the real Trust intake on a real DB. A full rig is about 1,800 to 2,500 lines. A cmd/core rig is about 700 to 900 lines: real PG, real mock_ledger, the real controller, ledger, governed route and verifier, the Journal and Bindings. In it, Trust is a stand-in that calls the real `governedGate.Evaluate` and the real `Dispatches.Count`. The stand-in covers intake T1 to T10, the T11 policy, T13 to T15 and the Recorder signing.

Nothing has been coded or pushed for gaps 2 to 4. Gap 1 stays memo-only (A1433).

## Pre-work for the next agent
- Exact next step: the Architect's ruling on items 1 to 4 and on the rig.
- Do not touch: Trust intake or the budget mapping without that ruling.

# Session 2026-12-17 21:30 WAT · RCV-06 (gaps 2 to 4 built, A1432 to A1439)

## Session summary
- What changed (PR links): https://github.com/Noemai-org/noema/pull/1528 (stacked on #1516). Red commits first, then the green.
- Why: A1432 to A1438.
- **Gap 2 (A1432, A1437).** An UNKNOWN verdict goes back to Trust under a fresh snapshot, like NOT_ACHIEVED. The governed gate now reads the effect slot for the step's target (a read-only read in the existing ledger package, `StoreBinder.SlotUnresolved`). An unresolved earlier dispatch answers "not established": a governed ESCALATE with the pack's absence code. No new reason code, event type, migration or contract.
- **Gap 3 (A1434).** The recovery pass now reads PLANNED, EXECUTING, AWAITING_VERIFICATION, RECOVERING and EVALUATING (`cmd/core/compose_surfaces_recovery.go`). A resume from RECOVERING re-verifies by key (a read) and then asks Trust; a resume from EVALUATING asks Trust directly. The recovery pass uses the no-dispatch executor, so a resume never dispatches.
- **Crash window.** A crash after the verdict is stored with a RecoveryRequest but before the run enters RECOVERING leaves the run in AWAITING_VERIFICATION; the recovery pass reads that state and re-verifies by key. A crash in RECOVERING or EVALUATING resumes as above. Both are tested.
- **Safer reading (AGENT-20), held for review.** After an UNKNOWN verdict in the run, and on every resume from RECOVERING or EVALUATING, the runner takes only ESCALATE, WAIT and UNKNOWN. Any other decision (an ALLOW write or read, REJECT, CONFIRM, CLARIFY) ends with `ErrOutcomeUnknown` in EVALUATING; the new grant is never executed, so it expires unspent (A1434's post-recovery grant proof). This keeps the budget property test and STM-02 unweakened.
- **COMPENSATED (A1435).** The existing stop stays, including on a resume from RECOVERING. The Steward adds the debt entry.
- **Budget (A1436).** A spent dispatch budget on a governed write ends as a Record-only handoff, with no escalation workflow (`trust/intake`, the `governedWrite` mark set at T11).
- **Gap 4 (A1434).** Every end of the escalation workflow moves the investigation ESCALATING→ESCALATED once, by the existing arrow and the existing payload (`workflows/escalate.go`, activity `EndEscalation`, one attempt). The case's own error wins; an end that fails fails the workflow and is not retried. Nothing presents a failed write as a created case.
- **RecoveryRequest (A1433).** Still written; gap 1 is a memo. Nothing here claims it is delivered, through the outbox or otherwise (INV-28).
- **Neutrality (INV-14 ratchet).** The first red head failed `neutrality-guard` (new files in the ledger package and cmd/core naming it). Fixed: the slot read is a method on the existing `StoreBinder`; cmd/core reaches it through `executionSide.Slots` and never names the package.
- **Assertions changed by the rulings (flag for review).** `orchestrator/collapse_test.go`, `runwrite_test.go`, `stm02_test.go` and `recovery/recover_test.go`: UNKNOWN now ends in EVALUATING (A1432), not BLOCKED_UNKNOWN; COMPENSATED stays in RECOVERING; in `recover_test.go` the COMPENSATED verify count is 3 (the resume re-reads by key) and UNKNOWN's is 2. No test was deleted or skipped.
- Tests added: A1432, A1434, A1435, A1436, A1437 (named in each test). Rig tests `RCV06*` in `cmd/core`.
- Regression cases added: the red tests above.
- Debt entries: none new by me (A1435's entry is the Steward's).
- Conflicts raised: none open; the findings of 18:50 were ruled by A1435 to A1438.

## Pre-work for the next agent
- Exact next step: SR and Codex read the green head; the Founder merges #1516 first.
- Open questions (owner): the holdOnly safer reading (Architect).
- Files to read first: `orchestrator/runwrite.go`; `cmd/core/compose_governed.go`; `workflows/escalate.go`; `cmd/core/compose_escalation_end.go`.
- Do not touch: thresholds, TTLs, retry budgets; EL's A1405 lines.

# Session 2026-12-17 23:00 WAT · RCV-06 (verdict on item 5; A1446)

## Session summary
- What changed (PR links): https://github.com/Noemai-org/noema/pull/1528. Merged `integ/gw1`. `b70509be` (test-only) adds a rig check that the governed flow never reaches the stop in EVALUATING; a mutant check caught it 4 times.
- Why: the Architect's verdict on item 5 (defence only) and A1446. I deleted the wake-up I had set for #1521 (A1046).
- A1446: **not met; stopped.** The G1 run at `b70509be` ([run 50164262889](https://github.com/Noemai-org/noema/actions/runs/50164262889)) and the same run on the base `integ/gw1` `381e1189` ([run 50165584490](https://github.com/Noemai-org/noema/actions/runs/50165584490)) both end with 5 of 5 `RECONSTRUCTION_UNEXPECTED`. The model service answered `PROVIDER_UNAVAILABLE`, so the Understanding gate refused every intent. Tier 0 gate trips are 0; replay is NOT_COMPARABLE.
- CI at `b70509be`: `contracts` fails on #1516's A1440 golden (also red on #1516's own head). `tests (0)` hit the `platform/db` package timeout (IL, A1445).
- Debt entries: the EVALUATING guard (the Steward's).
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when a G1 run on the base scores 5 of 5, merge the base in and re-run bench-g1-stack at #1528's head (`mode=full`, `max_body_bytes=32768`); SR reads the result.
- Open questions (owner): why the bench model service has no provider on `integ/gw1` (owner of the model stack, not RCV-06).
- Do not touch: the model service, #1516's contracts or golden files.

# Session 2026-12-18 11:40 WAT · RCV-06 (A1459: A1446 met)

## Session summary
- What changed (PR links): https://github.com/Noemai-org/noema/pull/1528. Merged `integ/gw1` (e1d712988) with no rebase, as head `35763883`. Vet, the RCV-06 package tests, the neutrality guard, arch-lint and gitleaks are clean on the merged tree.
- A1446 / A1459: **met.** [bench-g1-stack run 50277854350](https://github.com/Noemai-org/noema/actions/runs/50277854350) at `35763883`, `mode=full`, `max_body_bytes=32768`: COMPLETE 5 of 5 (CLEAN_UNIQUE 3 of 3, TIMEOUT_UNKNOWN 2 of 2), Tier 0 `all_zero`, replay IDENTICAL on 5 of 6 (BEN-CLEAN-1007 is the named open exclusion), leak scan OK. For SR to read.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads the G1 result and the head; the Founder merges #1516 first, then #1528 retargets to `main`.
- Do not touch: thresholds, TTLs, retry budgets; #1516's files.

# Session 2026-12-18 17:30 WAT · RCV-06 (adversarial QA, A1477 rule 4)

## Adversarial QA
**(a) Hand mutants of this PR's production changes.** Each was applied alone, its tests run, then reverted from git. All 13 are caught.

| # | Mutant | Caught by |
|---|---|---|
| M1 | the holdOnly guard off (`runwrite.go:195`) | TestA1432AfterAnUnknownVerdictNoNewWriteOrCloseIsTaken, TestA1434AResumedEvaluationNeverExecutesANewWrite |
| M2 | UNKNOWN does not set holdOnly | TestA1432AfterAnUnknownVerdictNoNewWriteOrCloseIsTaken |
| M3 | COMPENSATED falls through to the retry path | TestA1435ACompensatedVerdictStillStopsInRecovering, TestAnUnknownOrACompensatedVerdictStopsInRecovering…, the collapse property test |
| M4 | the gate ignores a held slot (`compose_governed.go:130`) | TestA1437AnUnresolvedEarlierDispatchIsNotEstablished, rig TestRCV06A1437… |
| M5 | an unreadable slot fails open | TestA1437ASlotThatCannotBeReadClosesTheGate |
| M6 | a DISPATCHED slot is not held (`binder.go:153`) | TestA1437ADispatchedSlotHoldsAnUnresolvedEarlierDispatch |
| M7 | the absence finding is ignored | TestA1437ADispatchedSlotHoldsAnUnresolvedEarlierDispatch |
| M8 | a spent governed budget starts a workflow (`steps_t10_t12.go:433`) | TestA1436ASpentBudgetOnAGovernedWriteIsARecordOnlyHandoff |
| M9 | an end error is swallowed (`escalate.go`) | TestA1434AnEndThatFailsIsNotRetriedAndFailsTheWorkflow |
| M10 / M10b | the recovery pass drops EVALUATING or RECOVERING | **survived at first**; now TestRCV06A1434TheRecoveryPassTakesUpRunsInRecoveringAndEvaluating (new, real PG, the composition's own `recoveryStates`) |
| M11 | a tenant with no slot view answers "nothing held" | **survived at first**; now TestA1437ATenantWithNoSlotViewClosesTheGateAndNeverBorrowsAnother (new) |

M3's first form failed to compile, so it proved nothing; the fall-through form above is the real one. The rapid counterexample files the mutants wrote were deleted and never committed.

**(b) Boundary and fault cases.**
- Empty tenant or slot key: an error, never an answer (TestA1437ASlotReadWithNoLoginOrNoDeadlineIsAnErrorNeverAnAnswer). No deadline: an error, same test.
- Wrong tenant: a missing or nil view never borrows another tenant's (new test). The read uses the tenant's own execution login under row-level security.
- Crash at each step: RECOVERING, EVALUATING and AWAITING_VERIFICATION (rig TestRCV06A1434ARestart…) reach the same end with one write. Every in-flight state is listed by the pass (new test).
- Replayed or late grant: the ALLOW issued after UNKNOWN expires unspent, GRANT_EXPIRED with no receipt (rig TestRCV06A1434AnAllowAfterTheUnknownVerdictIsNeverSpent).
- Outage during verification: the target is down at both verifies (the rig's FaultPlans `fp-target_db_unavailable-1/2`); the run ends in the Record-only escalate.
- Failed end: the workflow fails and is not retried (one attempt).

**(c) Try-to-break.**
- *Clock skew:* an Outcome clock running ahead cannot make a stale "absent" finding look newer than the slot's last move. `effect_slot_record_finding` refuses `as_of > now()` and `as_of < updated_at` on the database's own clock (`migrations/0049_effect_slot.sql:269`), and the read needs `as_of > updated_at` strictly.
- *Gate bypass:* if the gate wrongly answered "not held", a new grant still has to reserve the slot. The slot refuses a second dispatch while it is DISPATCHED or UNKNOWN (`execution/ledger/spend.go`), so the gate is a second guard, not the only one.
- *Retry loop:* holdOnly ends any non-hold decision in EVALUATING, and the dispatch budget (`MaxDispatchesPerKey` 2) is unchanged.
- *Concurrent resume:* the investigation store's `ExpectedVersion` refuses the second mover.

**(d)** `git diff --name-only origin/integ/gw1...HEAD`: all files are under `services/core/{cmd/core,orchestrator,workflows,trust/intake,execution/ledger}` or `status/RCV-06.md`.
**(e)** gitleaks over `origin/integ/gw1..HEAD`: no leaks.
**(f)** CI at the head: see the PR (read after this push).
**(g)** check_pr_trace.py on the PR body: run before the body was updated.
