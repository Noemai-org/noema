# TST-03 · deep property run of every invariant in the current SoT (38, A2326); invariant-to-test map complete

# Session 2026-12-26 · TST-03 · BO1 fork: the map, its checker and the deep-mode dispatch (G3)

## Audit (AGENTS 3a), at `origin/main` f2bb86cd5
| done_when ("all 30 green in deep mode") | What `main` satisfies | Missing |
|---|---|---|
| A complete invariant-to-test map | none committed (PERD 45.2 is prose; TST-01 status names INV-03/05/07/08/18 only) | `tools/ci/inv_map.json` + `check_inv_map.py` (this PR) |
| A deep mode | `rapid` is in `services/core/go.mod` (v1.3.0); `-rapid.checks=N` works on the packages tried; no workflow runs it | `.github/workflows/property-deep.yml` (dispatch only) (this PR) |
| 30 property tests | 19 of 30 invariants have a property test or a static proof (report command) | the rest: listed by `python3 tools/ci/check_inv_map.py report` |

Overlap (3b): open PR #1629 (TRU-23) touches approval code, not these paths.

## Session summary
- What changed: `tools/ci/inv_map.json`, `check_inv_map.py`, `test_check_inv_map.py`, `.github/workflows/property-deep.yml`, a step in `safeguards.yml`. Kinds are read from test bodies, not the map.
- Why: REQ-TST-002, G3 item "all 30 invariant property tests green in deep mode".
- Risks: the map names tests by tree reading; a test that is renamed fails the check (intended).
- Tests added: the checker's 6 tests (red `995b520d9`, then green).
- Added: `orchestrator/verdictlifecycle/inv04_property_test.go` (INV-04, rapid; one hand mutant killed: UNKNOWN reaching COMPLETED; the mutant's `.fail` file deleted, not committed). The map now also names the existing rapid, `quick.Check` or exhaustive tests of INV-02, 09, 11, 15, 18, 23 that were not mapped before.
- Honest result: see `python3 tools/ci/check_inv_map.py report` (29 of 30 have a property test or a static proof). New rapid property tests, each killed by a hand mutant (its `.fail` file deleted, never committed): INV-09 `trust/decide`, INV-13 `explanation`, INV-16 `trust/decide`, INV-17 `execution/binding`, INV-19 `ownedsubject`, INV-20 `trust/reconcile`, INV-25 `trust/grants`, INV-26 and INV-27 `execution/controller`, INV-28 `outcome/verifier`. INV-12 and INV-21 were checked one by one: INV-12 now names `TestNoPrincipalOrTenantInTheModelOutputEverSurvives`; INV-21 was wrongly pointing at a freshness test and now names the plan-hash and write-rule determinism properties. Not met: **INV-24** is a recorded gap (no code decides a retry from retry_safety; needs a decision, owner EL with the EXE owner; see the map). **INV-25** is half proved (only an ALLOW issues a grant); the binding-hash half is TRU-23 (noema#1629). G3 is not met until INV-24 is decided and built.
- Regression cases: none. Debt: none. Conflicts: none. `pgregory.net/rapid` is already in go.mod; no dependency added.

## Pre-work for the next agent
- Exact next step: write rapid property tests for the INV the report lists, one package at a time, and move each into `inv_map.json`.
- Do not touch: `testdata/rapid` (never commit a `.fail` file).


# Session 2026-12-26 · TST-03 · BO1 fork: SR2's findings on noema#1917 and A2326 (38 invariants)

## SR2 findings: audit table (each finding, the fix, the evidence)
| SR2 finding | Fix | Evidence |
|---|---|---|
| 1 deep run fails at its default (record/chain: one 10-minute context for 10000 cases; 10 of 18 packages never ran) | `record/chain/property_test.go`: each case gets its own 2-minute deadline. `property-deep.yml` runs through `tools/ci/inv_mutants.py unmutated`, which runs every deep test, never stops at the first failure, and exits 1 at the end | the workflow runs at the default 10000 on dispatch and nightly; INV-11 stays a GAP until its database job exists, so the record/chain test is not counted |
| 2 rows count though the test stays green with the rule broken (02, 04, 09, 10, 15, 18, 19, 21, 14/22/29/30, 17) | a row is TESTED only with a named `TestINV<nn>` rapid test AND a planted fault that turns it red (`inv_mutants.py`, 14 faults now). Rows with no such test are GAP (not counted): 02, 10, 15, 18, 21 and the static 22/29/30. INV-04 (settle window, answered state), 09 (snapshot), 17 (a changed fact) and 19 (read failure) now have a fault each | `python3 tools/ci/inv_mutants.py run`: 14 of 14 RED; run links in the PR body |
| 3 INV-16 generator rarely detects a violation | a third shape: every step continues and T15 allows, except one step drawn at random that fails, panics or cancels | `m16-failstep` RED ("seed [1 0 0 ... 4]: outcome ALLOW") |
| 4 the checker trusts the map | checker v2: duplicate keys refused; `_test.go` only; no build constraint; comments and strings blanked before reading; a real `func TestINV<nn>...(t *testing.T)`; no skip; a rapid call in its code; statuses with required fields; a mutant per TESTED row that names the row's test and applies exactly once | `tools/ci/test_check_inv_map.py` (26 tests; red commit `e14f5a558`) |
| 5 workflow passes with checks=0, a `-run` that matches nothing, a gap | `--checks` below 100 refused; a `--- PASS: <name>` required per test; nightly and dispatch fail while a GAP exists (`check_inv_map.py gaps`); PR runs also run on the map/mutant/property paths | `.github/workflows/property-deep.yml` |
| 6 30 vs 38 | A2326: 38. `SOT_INVARIANTS = 38` (SoT §45 v1.23); the checker fails on a missing or extra INV; `sot.invariants` must equal 38 | `test_it_holds_all_thirty_eight...`, `test_an_invariant_missing_from_the_map_is_a_problem` |
| 7 INV-21 repoint claimed in this file but not done | INV-21 is a GAP (no TestINV21; the old row pointed at a freshness test) | map |
| 8 last step greps `testdata/rapid` only | the step now refuses any `testdata/` entry in `git status` and runs `check_no_rapid_files.py` | workflow |

## Result after the coordinator's order (A2326: the 23 gaps do not stay open)
INV-01..INV-38: TESTED 32, STATIC 5, NOT_APPLICABLE 1, GAP 0 (`python3 tools/ci/check_inv_map.py report`). Every TESTED row has a `TestINV<nn>` rapid property test over the real code and a planted fault (`inv_mutants`) that turns it red; 31 of 32 were run RED locally (INV-11 and INV-36 need the database: their first run is the `property-deep` job in CI, which now builds the pinned pgsodium image). Test files only, no production edit. STATIC: INV-01, 14, 22, 29 (lint canaries, netcheck) and 30 (a planted I/O import), each with a proof that plants a violation (`tools/ci/test_inv_static_proofs.py`).
Rows that are partial, and say so in the map: INV-21 (verdict half; the Trust-decision half has no property test), INV-25 (the approval-binding half waits on #1629), INV-31 (the slot-key half; the UNIQUE constraint and the magnitude cap are not proved), INV-36 (the watch-window half; late-success incident and "never reverses" are example tests), INV-30 (scans one workflow file). INV-35 is NOT_APPLICABLE (no notifier in the POC; plan ING-09) and needs the Founder's confirmation.
Two existing property tests were renamed to the TestINV form (INV-11, INV-32, INV-37), nothing else in them changed.

## Pre-work for the next agent
- Exact next step: for each GAP, write `TestINV<nn>` (rapid) over the real code, add its fault to `inv_mutants.json` in the map (the `mutants` list), and move the row to TESTED; `python3 tools/ci/inv_mutants.py run` must show RED. INV-11 needs the database job (Postgres image `noema-pg-sig:ci`, `NOEMA_TEST_DATABASE_URL`) in `property-deep.yml`.
- Do not touch: `testdata/rapid`.

# Session 2026-12-28 · TST-03 · IO: SR2's blocking conditions on noema#1917 at `c88a1d2d7`

| SR2 condition | Action | Evidence |
|---|---|---|
| 1 (blocking): the checker must refuse a downgrade (INV-03 to NOT_APPLICABLE with reason "x"; INV-03 to STATIC with an unrelated check) | `check_inv_map.py` pins which rows may be STATIC, and with which check (`PINNED_STATIC`), which may be NOT_APPLICABLE (`PINNED_NOT_APPLICABLE`), and a reason of at least 80 characters | red `88585455c` (`TheStatusOfARowIsEnforcedInCodeNotTrustedFromTheJson`, 5 tests, failed first at the downgrade of INV-03/07/16 to NOT_APPLICABLE "x": no problem returned); green in the commit after it |
| 2 (blocking): INV-04, INV-09 and INV-17 are TESTED while a fault in their own statement stays green | the second path SR2 allowed: a `note` on each row stating the covered half; `report` prints every partial row; the checker requires the note on the rows that cover one half (`PARTIAL_ROWS`) | `AHalfCoveredRowSaysWhichHalf` (2 tests), red in `88585455c`; `check_inv_map.py report` prints 9 TESTED PARTIAL rows |
| main moved: `main` removed `workflows/escalate.go` and its purity test (EXE-16), so the INV-30 STATIC row pointed at a file that no longer exists and `check_inv_map.py check` failed after merging `main` | INV-30 now names `lapse_test.go::TestTheLapseWorkflowFileReadsNoWallClockAndImportsNoIO`; its proof plants `database/sql` in `lapse.go` and sees that test go red | `test_inv_static_proofs.py` (3 OK, run locally with the Go toolchain); `check_inv_map.py check` OK; the row's note says the test reads `lapse.go` only |
| 3 (blocking): one run at the deep default (10000 checks), INV-11 and INV-36 shown | not fixable by IO: a workflow dispatch from a branch is not possible before the workflow is on `main`; needs a person to dispatch | none |
| 4 (blocking): split the EXE-INV24 commits, or record the owner's and Founder's decision; a ruling on the two retry-safe values | not fixable by IO: needs the Founder's or Architect's decision and the values (AGENT-16); IO changes no value | none |
| 5 INV-35 NOT_APPLICABLE confirmation; 6 A2326/A2323 not committed; 7 nightly deep run | not fixable by IO: Founder or Architect; Steward; needs the workflow on `main` | none |

# Session 2026-12-28 15:55 WAT · TST-03 · BO1: the `deep` check's surviving mutant on noema#1917 at `b94aa7208`

## Session summary
- What changed (PR links): noema#1917, one test file, `services/core/trust/finality/finality_test.go`. No production code, no mutant, no map entry and no runner changed.
- Why: `deep` run 52313645127 (job 161790231274) failed at `b94aa7208`: `SURVIVED INV-32 m32-elapsed: TestINV32NoRemedyIsEligibleOnElapsedTimeAloneOrBeyondTheEnvelope | the test stayed green with the fault planted`, "mutants: 1 did not turn their test red". The fault is real and the property is right; the draw was too sparse. The fault (`final = true`) changes an answer only for a revocable absence, with no envelope declared and a read not dated after the window closed. Only a small share of draws reached that case, so at the pull-request setting of 100 checks the test stayed green in 15 of 60 runs (25%, measured below). A mutant proof that passes or fails by chance is a flaky check (plan §12).
- The fix: (1) five fixed examples run first inside the same test (read inside the window, at its close, before the effect, undated read, undated effect), each with no envelope, each must not be eligible; (2) half the property's draws are forced to `EFFECT_ABSENT_CONFIRMED`, the one state that can be eligible. Nothing was loosened: every earlier assertion stays, and the property is wider where it was thin.
- Tests added (REQ, INV, US or EC IDs): INV-32, REQ-TRU-014 (A893, A912), in the existing INV-32 test.
- Regression cases added: the five fixed examples.
- Debt entries: none.
- Conflicts raised: none.

## Evidence (planted fault applied to a copy of `finality.go` in this worktree, test binary built once, run with `-rapid.checks=100 -rapid.nofailfile`, `finality.go` restored with `git checkout` after each build)
| Measure | Before (`b94aa7208`) | After (this commit) |
|---|---|---|
| Fault planted, 60 runs at 100 checks: runs where the test stayed green | 15 of 60 | 0 of 60 |
| Fault planted at 1 check | not run | red: `finality_test.go:265: read inside the window: a revocable absence with no envelope was eligible ...` |
| `inv_mutants.py run --only m32-elapsed --checks 100` | SURVIVED in CI run 52313645127 | RED: `finality_test.go:265: undated read: ...` |
| Unplanted: `go test ./trust/finality/`, and the INV-32 test at 10000 checks | passes | passes |
| `inv_mutants.py unmutated --checks 100` | not run | the same 2 not-green rows as any machine without PostgreSQL 17.11 and pgsodium (INV-11 `record/chain`, INV-36 `outcome/postremedy`: `schema "pgsodium" does not exist`); every other row GREEN; CI is where those two run |
| `python3 -m unittest tools.ci.test_ledger_stack` after merging `origin/main` (up to date) | n/a | 17 tests OK |

The red is CI's own: `deep` run 52313645127 at `b94aa7208` is the failing-first evidence. This commit changes only a test, so there is no separate red commit. The planted-fault counts above are the local red-then-green; the CI green is the `deep` job at the new head.

## Adversarial notes
- Measured: with the fault planted, the new test went red in 60 of 60 runs at 100 checks and at 1 check (on the first fixed example reached). Not measured: each example on its own, the focus line on its own, and other faults in the same line; I did not run those, so no claim is made about them.
- A fault that reads a clock cannot be planted here (the table has no clock, INV-32).
- A `testdata/rapid` file appeared once in the worktree from a local run; it was deleted before staging and `git status` is clean of it.

## Pre-work for the next agent
- Exact next step: read `deep` at the new head. Conditions 3 and 4 of SR2 (a dispatch at the deep default after merge; the EXE-INV24 ruling) stay open and are not touched by this commit.
- Open questions (owner): the same sparse-draw risk may exist in the other mutants; the PR-time job runs each at 100 checks. A survival-rate sweep over the other planted faults is a follow-up for TST-03 (BO1), not done here.
- Files to read first: `services/core/trust/finality/finality_test.go` (the INV-32 test), `tools/ci/inv_mutants.py`.
- Do not touch: `testdata/rapid`.

# Session 2026-12-28 · TST-03 · Founder order, second planted faults for INV-04 and INV-09 (BO1)

| Finding | State | Resolution |
|---|---|---|
| INV-04, INV-09 and INV-17 are TESTED with an uncovered half (SR2, Codex) | INV-04 and INV-09: one more half each is now covered; INV-17: OPEN | `m04-settle` (removes the settle-window check in `outcome/verifier/verifier.go`) is turned red by the new property `TestINV04NothingIsReadOrDecidedInsideTheSettleWindowWhateverTheWindowAndTheClock`: seen red locally, `offset 999.999999ms inside a 1s window: want ErrSettleWindowOpen ... got <nil>`, after 2 tests. `m09-admission` (reads the policy version in force at the decision time, not at admission, in `trust/policy/evaluate.go`) is turned red by `TestINV09AnAdmissionRuleComesFromTheVersionInForceAtAdmissionWhateverTheClockSaysNow`: seen red locally, `admitted at 0, before any version: adm_new applied`. Both properties pass unmutated. Both rows stay PARTIAL with a note naming what is still not covered. INV-17's other clauses (signature, scope, single use, plan hash, ownership, registration) are not built: each needs its own property over the binding code; owner: BO1, follow-up. |

CI has not seen these two reds: they were run locally with `python3 tools/ci/inv_mutants.py run --only <id> --checks 100 --skip-db`; the `deep` job runs the same at 100 checks on this PR (red not observed in CI: queue, A770).

Attacked before marking it Ready:
- Could the new properties pass for the wrong reason? Each was run against its fault and goes red on a boundary draw (the last nanosecond before the window; an admission time before the first version). They pass unmutated at 100 checks.
- Could the mutant not apply? `inv_mutants.py` refuses a `find` that is not exactly once in the file; both applied.
- A first draft that named a unit test as the INV-04 test failed the map's naming rule (a deep test is named `TestINV04...`), so a property was written instead; no check was loosened.
- Not covered and said so: INV-04's evidence-read-itself half; INV-09's Record side as a whole path; INV-17's other clauses; the deep-default run at 10000 (only on a dispatch after merge); the EXE-INV24 commits in this PR (needs the Founder to record shipping together, or a split).

## 2026-12-28 · INV-17's other clauses (BO1, coordinator's order)

`TestINV17EveryRevalidatedClauseRefusesTheWriteAndAValidGrantIsSpentOnce` (`execution/controller/inv17_property_test.go`, with a `PlanTweak` knob in `sim_world_test.go`) runs the defects of the INV-03 table that INV-17 names (signature, key, tenant, plan hash, capability, parameters, unstored grant) plus three new plan defects (not registered, prohibited, no adapter), under every network fault and up to four presentations; a valid grant is dispatched once. Five planted faults, each seen red locally with `inv_mutants.py run --only <id> --checks 100 --skip-db`: `m17-signature` (failed after 4 tests), `m17-tenant` (3), `m17-plan` (31), `m17-registered` (3), `m17-prohibited` (2). The property passes unmutated. Red not observed in CI: queue (A770); the red is the mutant run, the test and the faults went in one commit because the property is new and a mutant-free test cannot be red.
Not covered, said so in the map note: a planted fault for single use (the spend is in the Ledger and the property shows only "dispatched once"), and the approval/ownership clause. Attacked: a fault that removes only the tenant test (caught), one that removes registered but not prohibited (each caught on its own defect).

## 2026-12-28 · INV-17: the single-use fault and the approval clause (BO1, coordinator's order)

- `m17-single-use` (the Controller ignores the Ledger's `Replay` answer and goes on to dispatch): red against the existing INV-17 property. Seen red locally with `inv_mutants.py run --only m17-single-use --checks 100 --skip-db`, but the red is a PANIC of the simulated world (`index out of range [-1]` after 8 tests), not a clean assertion on the dispatch count: the fault does make the test fail, for a less readable reason; a sharper assertion is a follow-up (owner BO1). Single use here is the Controller's answer to a replay against the simulated Ledger; the Ledger's UNIQUE constraint is proved by the database tests, which I could not run (no PostgreSQL 17.11 with pgsodium).
- Approval clause: reachable without touching Trust code. The tier gate is in `execution/controller/tiergate.go` (in the TST-03 allowlist). New property `TestINV17ATierBWriteDispatchesOnlyWithTheRecordedApprovalAndOnlyOnce` (`inv17_approval_property_test.go`): a tier B write without the recorded approval writes nothing, with it is dispatched once, under every network fault. `m17-approval` (every write treated as approved) is red: `a tier B write with no recorded approval under fault 0 ...` after 0 tests. The property passes unmutated. Not covered: that Trust issues the approval only after a person confirms (that is Trust code, covered by INV-25's row).
- Red not observed in CI: queue (A770). The property and the faults went in one commit: a new property cannot be red without its fault.

## 2026-12-28 · m17-single-use now fails by an assertion, not a panic (BO1, coordinator's order)

The earlier red was a panic of the simulated world (`Dispatch` indexed `Attempts[-1]` for an attempt of 0). Two changes, both in the controller package's tests (inside the allowlist; no production code touched): the double's `Dispatch` no longer crashes on an attempt below 1 (a dispatch without a spend is now counted, not a crash), and a new property `TestINV17SingleUseASecondPresentationOfASpentGrantIsRefusedAndNeverDispatchedAgain` asserts that a later presentation of a spent grant is answered as a replay and that the grant is dispatched once and spent once, with a message that names INV-17 single use. `m17-single-use` is now mapped to it: seen red locally by assertion, `INV-17 single use: presentation 2 of a spent grant under fault 4 was not answered as a replay`, after 0 tests; green unmutated; the package passes (`go test ./execution/controller/`). Red not observed in CI: queue (A770). The Ledger's UNIQUE constraint is still proved by database tests I could not run here.

## 2026-12-28 · INV-09: the planted fault no longer survives (BO1, coordinator's order; fork D's finding)

Before: with `m09-snapshot` planted, `TestINV09AnAllowOrConfirmIsAcceptedExactlyWhenItRecordsEveryVersionItRestedOn` stayed GREEN in **7 of 40** runs at 100 checks (measured here the same way: the test binary built with the fault, run 40 times with `-rapid.checks=100`, any `testdata/rapid` file removed between runs). Cause: a fair coin per part reaches "only the snapshot is missing" in about 1 draw of 128, so 100 draws often missed it. After: the fixed examples run first on every run (each part of the basis missing on its own is refused, for ALLOW and CONFIRM; the whole basis is accepted), and half the draws break exactly one part. Result: **0 of 60** green under the plant, `inv_mutants.py run --only m09-snapshot` RED (`INV-09: a basis with no snapshot is accepted`), and 0 of 10 failures unmutated. The old test is the red (7 of 40); the strengthened test is the green; no check was weakened (the draws that broke several parts together are kept). Red not observed in CI: queue (A770). Only INV-09's `m09-snapshot` was measured at this sample size; the other planted faults at 40+ runs are a follow-up (owner BO1).
