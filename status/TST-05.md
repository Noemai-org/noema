# Status · TST-05 · crash-point matrix (design note)

Date: 2026-11-03 · Owner of the task: Integration Lead with the Security Reviewer (plan task TST-05) · Status: design, no code yet
Requirement: REQ-TST-008 (DEC-2026-10-31 D14), a G3 requirement. This file defines no requirement; the PERD does.

## Decision from the Architect (3 Nov 2026)

Option 2. The crash harness lives in the benchmark runner's side (it already holds the fault-plan client and the truth endpoint). It drives a **compiled crash-injection build of the core (a build tag)** against real PostgreSQL and the real mock-case through a FaultPlan. The Security Reviewer checks that the tag can never be built into a production image. This adds no exception to DEC-2026-10-26.

## What exists on main (checked 3 Nov 2026)

- `execution/controller`: a `Boundary func(Point) error` hook and 14 named `Point`s, one per step boundary of PERD §27.1 (`PointBeforeE1` ... `PointAfterComplete`); `ErrCrash`.
- `controller/crash_test.go` and `sim_crash_test.go`: every point under every network fault, against a **simulated** target; one crash point against real PostgreSQL in `ledger/ledger_test.go`.
- `execution/e2e`: real PostgreSQL ledger, real `CaseClient`, real mock-case, but **no crash injection and no FaultPlan** (its README keeps the control and truth endpoints out of core test code).
- `benchmark/runner/control.py` and `benchmark/oracle_client/`: the FaultPlan client and the truth client (effect counts) the harness needs.
- **`cmd/core` serves only `/healthz` and `/readyz`.** It has no request path that runs the protocol, so there is nothing in it to kill in the middle of E1 to E11 today.

## Consequence for the build tag

The tag cannot go on `cmd/core` yet. The crash build is a **separate driver**: `services/core/cmd/crashdriver`, a `package main` every file of which carries `//go:build crashinject`. It wires the real ledger, case client, bridge and controller (the same wiring as `execution/e2e/stack_test.go`), reads its crash point and the grant to execute from its environment, and sets `Controller.Boundary` to `syscall.Kill(os.Getpid(), SIGKILL)` at that point. When `cmd/core` serves the protocol, the same hook file moves under the same tag into `cmd/core`.

## Kill mechanics: two styles, both real process death

- **Self-kill at a boundary** (exact, deterministic): SIGKILL at the named `Point`. No deferred cleanup runs; the PostgreSQL connection drops and the server rolls back the open transaction.
- **External kill on an observable condition** (for "in flight" and "response lost"): the harness SIGKILLs the driver when mock-case's truth endpoint shows a condition (a command received, a command committed). It waits on observable state, never on time.

## The four REQ-TST-008 points

| # | Point | How | Must hold at the kill | Must hold after recovery |
|---|---|---|---|---|
| 1 | controller boundary: before the spend call (NOT inside the spend transaction) | self-kill at the controller's `PointInSpendBeforeCommit`, before `Ledger.Spend` is called | no `grant_spend` row; target saw nothing; effects 0 | grant still unspent; exactly one effect once executed |
| 2 | after the spend commits, before dispatch | self-kill at `PointAfterSpend` | spend row present; target saw nothing; effects 0 | no re-dispatch under the spent grant; attempt marked UNKNOWN by the sweeper; at most one effect, under a **new** grant |
| 3 | after dispatch, before the response | FaultPlan `TIMEOUT_BEFORE_COMMIT` (request held before commit); kill when truth shows the command received, not committed | spend present; no receipt; effects 0 | UNKNOWN, found by key (nothing there); a new grant gives exactly one effect |
| 4 | after the target commits, response lost | FaultPlan `TIMEOUT_AFTER_COMMIT` / `DROP_RESPONSE` / `NEAR_TIMEOUT_AFTER`; kill when truth shows committed | spend present; no receipt; effects 1 | still exactly 1; found by idempotency key (TEN-04 mechanism); no second effect |

All 14 points are run the same way as the extended matrix (the nightly of REQ-TST-009). At every sampled moment the effect count in truth must be 0 or 1.

## Seeds and the recorded run

A seed picks the subject, the idempotency inputs, the fault variant in points 3 and 4, and `delay_ms`. The harness prints one `CRASH_RESULT point=<n> seed=<s> effects_at_kill=<n> effects_final=<n> pass=<bool>` line per run and writes a run record (seed, commit SHA, FaultPlan, truth digest). Each point is repeated for N seeds (N to be set with the Security Reviewer; 20 is the proposal).

## Where it lives and the overlap with the Benchmark agent

New package `benchmark/crash_matrix/` (Python, standard library plus the existing runner clients, imported read-only). **No existing file under `benchmark/runner/` is edited**, so BEN-30 (#112, which changes the runner) cannot conflict with it; the chaos subset (TST-06) calls `python -m benchmark.crash_matrix --subset chaos`. To confirm with the Benchmark agent: the name of the hook BEN-29's `chaos` suite (#117, #138) expects.

## The Security Reviewer's control: the tag can never reach an image

Proposed, for the Security Reviewer to own and adjust:
1. Every file of `cmd/crashdriver` has `//go:build crashinject`; without the tag `go build ./...` builds nothing from it.
2. No non-tagged file may import it or reference `NOEMA_CRASH_POINT` or the kill call (an architecture-lint rule with a canary; `tools/lint` is a protected path).
3. No Dockerfile, Compose file or workflow passes `-tags` containing `crashinject`, except the one crash-matrix job (a CI check).
4. After the production image is built, `go version -m` of its `core` binary shows no `crashinject` build tag.
5. The driver refuses to start unless `NOEMA_CRASH_HARNESS=1` and the profile is `ci` or `bench`.

## What this needs, and what it does not

- **Needs, to start:** nothing outside my area for points 1, 2 and the "at most one effect" assertions (EXE-02 is on main). The driver needs a Trust stand-in to create grants: `execution/e2e/stack_test.go` has `trustStandIn` in test code; the driver would carry its own copy behind the tag, with a synthetic key.
- **Needs before "correct final state after recovery" is the real path:** OUT-01 (#136, draft) and RCV-01 (absent). Until then the recovery step uses the same stand-ins as `sim_crash_test.go` (the sweeper, a read of the target by key, a new grant from the stand-in); this is stated in every record.
- **Held:** EXE-04 (#90, #94) changes the receipt path (DEBT-01); the matrix is re-run when it merges.
- **Not covered:** Tushe. The target is mock-case. Nothing here says anything about Tushe's behaviour.

## Open questions

1. Is a copy of the Trust stand-in in tagged non-test code acceptable to the Security Reviewer (it holds a synthetic signing key, only in a `crashinject` build)? The alternative is a driver that is itself a compiled `go test` binary.
2. N seeds per point, and the CI time budget (REQ-TST-009: the chaos subset under 15 minutes per merge).

## 2026-11-07 · ruling A30: option B; slice 1 built

The Architect chose option B (a Go test, real SIGKILL, no new CI job; A30). Slice 1 is `services/core/adapters/outcome_e2e/crash_test.go` (points 1 and 2, in noema#TST-05-slice-1's PR). The shared kill-point list with RESIST S9 is in that package's README (A40). Not yet built: slice 2 (points 3 and 4, with a FaultPlan and a kill on the truth endpoint's state) and the third S9 point, which needs an Outcome boundary hook from Core Engineer 2. The earlier sections of this file describe the superseded option 2.

# Session 2026-11-12 · TST-05 (slice 2, the points after the write)

## Session summary
- What changed: four kill points added to the crash matrix in `services/core/adapters/outcome_e2e/crash_test.go`: after dispatch before the response is classified; the target commits and the response is lost (the real `TIMEOUT_AFTER_COMMIT` fault); while the receipt is being completed; after the receipt commits. Each is a real SIGKILL of a child process (ruling A30, A40).
- Why: REQ-TST-008, G3, the S9.2 half of the shared kill-point list (README).
- What each point proves after the kill: the target holds exactly one committed create under the key; the grant is spent, so executing it again is not a write; the sweeper writes one OUTCOME_UNKNOWN when no receipt committed (none when it had) and never dispatches (EC-E09); neither the replay nor the recovery sends the target a second create (INV-07, AGENT-08). For the lost response the command log must show `response_suppressed` (the fault was real).
- Honest limit: the database tests need the pinned PostgreSQL with pgsodium; the session that wrote this had none (`schema "pgsodium" does not exist`), so the matrix was compiled and vetted here and its first run is CI.
- Not built: the third S9 point after the verdict (the Outcome hook exists since #320; its kill needs the verifier wired into the child) and a fresh grant after a post-write kill (the target's behaviour on a duplicate create under the same key is not asserted here).

## Pre-work for the next agent
- Exact next step: the S9.3 point (after verify, before the note) through the Outcome boundary hook.
- Do not touch: the first two kill points' assertions (slice 1).

# Session 2026-12-26 · TST-05 · BO1: the S9.3 point and seeded repeats (A2295)

## Audit (AGENTS 3a), at `origin/main` f2bb86cd5
| done_when: "all four points pass, repeated with seeds; run ID recorded" | What `main` satisfies | Missing |
|---|---|---|
| Points 1 and 2 (controller boundary before the spend call; after the spend, before dispatch) | `crash_test.go` `killPoints[0..1]`, real SIGKILL (slice 1) | none |
| Points 3 and 4 (after dispatch before the response; target commits, response lost) | `killPoints[2..3]`, TIMEOUT_AFTER_COMMIT, truth log asserts `response_suppressed` (slice 2) | none |
| The receipt points (before the receipt tx, inside it, after it) | `killPoints[4..6]` | none |
| S9.3, after verify, before the note | `verifier.PointAfterVerdictStored` exists (boundary.go); no kill used it | a child process that verifies and dies there; the redelivery assertions |
| Repeated with seeds | each point ran once; `status` proposed N=20 | seeds on every point; the seed on the CRASH_RESULT line |
| Run ID recorded | none | the CI run of this head (below) |

Overlap (3b): no open PR touches `outcome_e2e/crash_*`; new behaviour is in two new files, and `crash_test.go` changes only to loop over seeds.

## Session summary
- What changed: `crash_verdict_test.go` (TestCrashAfterVerdictStored), `crash_verdict_child_test.go` (the helper process: Outcome's verifier over the real store and mock-case, SIGKILL at `PointAfterVerdictStored`), `crash_test.go` (every point repeated for `NOEMA_CRASH_SEEDS` seeds, default 3, nightly 20; the seed sets the hold of the lost-response fault, always above the dispatch timeout; `seed=` on every CRASH_RESULT line).
- What S9.3 proves: after the kill exactly one verdict and its Record events survive; the redelivery of the same verification returns the stored ACHIEVED verdict as a replay (INV-04), changes neither the verdict table nor the Record, and the target still holds exactly one create (INV-07, AGENT-08); the chain verifies.
- Risks: the seed varies the fault hold only, not the subject or key (those are constants of the package's helpers). It is stated, not hidden.
- Tests added: REQ-TST-008, INV-04, INV-07, AGENT-08. Red `a5686fb50` (compile error: `killVerifyAt` undefined, `go vet` locally). Green: this head.
- Honest limit: the database tests need the pinned PostgreSQL with pgsodium. Local run reaches `schema "pgsodium" does not exist`; the first real run is CI (A770).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read the CI run of the head; if the nightly sets `NOEMA_CRASH_SEEDS=20`, record its run ID here (TST-06).
- Do not touch: the first seven points' assertions.

# Session 2026-12-27 · TST-05 · BO1: SR2's findings on noema#1919 and the proof that the crash checks can fail (A2323)

## Audit of SR2's findings (head `1a820ee98`), second push
| # | Finding | Done | Planted fault (marker `.plant/<name>`, patch in `tools/ci/plants/`) |
|---|---|---|---|
| 1 | A blind re-send under a new key passed all 7 points | `effects()` counts every create the target received and every case it holds, under any key. The first plant sent a create with no params, which the connector refuses as malformed: it could not have been red. `blind-resend.patch` now carries the step's params. | `blind-resend`: red/green runs in the PR body |
| 2 | No kill while the request is in flight | New point "while the request is in flight": the parent SIGKILLs the child when the target's own command log shows the create received with its response held (`killWhileInFlight`), the kill moved later by seed (0 to 405 ms). | `recover-resend`: Recover sends a create under a new key; only the in-flight subtest runs |
| 3 | Point 1 fires before `Ledger.Spend` is called | OPTION B, the Founder's ruling 7 (27 Dec 2026): the ledger hook is NOT in production. Crash coverage for point 1 is a controller boundary, not in-transaction. The row is named "controller boundary: before the spend call" and driven by the test controller using only merged exported surfaces. The matrix does not claim a kill inside the spend transaction. `services/core/execution/ledger/{boundary.go,retry.go,boundary_test.go}` are restored to `origin/main`; `git diff origin/main -- services/core/execution` is empty. | `spend-hook-after-commit` removed: its patch edits `retry.go`, which main's code no longer lets it apply to. Replaced by `test_the_ledger_package_carries_no_spend_hook` and `test_point_one_is_a_row_labelled_controller_boundary_and_never_in_transaction` in `tools/ci/test_crash_plant.py` |
| 4 | Seeds vary nothing that matters | PARTLY. A seed now picks the fault variant at the lost-response point (odd: held connection, even: dropped connection) and the kill delay at the in-flight point. NOT PROVEN: no planted fault is caught only by a seed, because the core dies before it classifies the response. The "seeded repeats" claim stays withdrawn; the subject and key inputs are not varied. | none |
| 5 | Final state not verified after Recover | After `Recover`, Outcome verifies the receipt (`st.verify`) and the test asserts ACHIEVED / PREDICATE_TRUE and that verifying wrote nothing. | `verdict-wrong`: the verifier answers NOT_ACHIEVED for a true predicate |
| 6 | Claims: nightly `NOEMA_CRASH_SEEDS=20`; `-eq 4` | Claim withdrawn. #1913 merged into this branch, no edit to it; its concurrency group and `-eq 4` findings are its owner's. `test_workflow_concurrency` fails on `chaos.yml` in the merged tree until that owner pushes. | n/a |

Finding 3 is settled by the Founder's ruling 7 (option B): no production hook. What is NOT claimed now: that a kill happens inside the spend transaction after its writes. That property has no crash test in this PR.

## Pre-work for the next agent
- Exact next step: read the eight `crash-plant` runs listed in the PR body (four red with a marker, four green without); merge #1913's branch again when its owner fixes `chaos.yml`.
- Open: finding 4 (a plant only a seed can catch); the seeds claim returns only with it.
- Do not touch: `.plant/` markers except to add (red) and remove (green) for a proof run.

# Session 2026-12-27 · TST-05 (option B, Founder's ruling 7)

## Session summary
- What changed (PR noemai-org/noema#1919): the ledger hook is out of production (`execution/ledger` equals `origin/main`). Point 1 of the crash matrix is a CONTROLLER BOUNDARY ("controller boundary: before the spend call"), not in-transaction. The `spend-hook-after-commit` plant is removed because it cannot apply to main's `retry.go`.
- Why: the Founder's ruling 7 (27 Dec 2026), option B.
- Risks, and how they are contained: crash coverage for point 1 is a controller boundary, not in-transaction; a kill inside the spend transaction is no longer claimed. Two tests keep the label honest (`tools/ci/test_crash_plant.py`).
- Tests added: `test_the_ledger_package_carries_no_spend_hook`, `test_point_one_is_a_row_labelled_controller_boundary_and_never_in_transaction` (REQ-TST-008, INV-03, AGENT-08). Red commit `c135d5e8d`, pushed alone.
- Removed: `TestAKillInsideTheSpendTransaction...` and the ledger-points test (they exercised the removed hook). The property they proved is no longer claimed.
- Debt entries: none. Conflicts raised: none (finding 3 settled by the ruling).

## Pre-work for the next agent
- Exact next step: read the CI run of the green head. DB-backed crash tests could not run locally (no PostgreSQL 17.11); CI is their first run.
- Do not touch: `services/core/execution/ledger`.

# Session 2026-12-28 · TST-05 · BO1: merge of main (EXE-16, noema#1942) and the port of the crash rows to the synthetic ledger

## Session summary
- What changed (PR noemai-org/noema#1919): noema#1942 deleted `adapters/outcome_e2e/bench_test.go` and rewrote `crash_test.go` to run on the synthetic ledger (`st.tg`, the wire in front of it, `newConnector`). The merge takes main's deletion and main's `crash_test.go` as the base, and puts this PR's rows back on it. Nothing under `services/core/execution` or `services/core/outcome` changes (`git diff origin/main -- services/core/execution` is empty).
- Ported, each against the new target:
  - the in-flight row: the parent kills the child when the wire in front of the target shows the write forwarded and not yet answered (`killWhileInFlight`), later by seed (0 to 405 ms; the core gives up at `dispatchMS`, 1000 ms);
  - seeded repeats of every kill point (`crashSeeds`, `NOEMA_CRASH_SEEDS`, default 3, nightly 20): the seed picks the wire fault at the lost-answer row (odd: held, `TIMEOUT_AFTER_COMMIT`; even: dropped, `DROP_RESPONSE`) and its hold, always longer than `dispatchMS`; the row checks that the seeded fault really fired;
  - the count of every write at the wire under any key (`effects` reads `tg.writes`) and a fatal for any effect the target holds under another key, so a blind re-send under a new key is not invisible;
  - the verdict after recovery (ACHIEVED / PREDICATE_TRUE) and that verifying wrote nothing;
  - point 1 stays "controller boundary: before the spend call" (Founder's ruling 7);
  - the post-verdict point (`TestCrashAfterVerdictStored`, child `TestCrashVerifyChild`) over the connector reader of the new target.
- Main's own change adopted: after "the spend commits and before dispatch", a new grant is held at the slot (`VERIFY_BY_KEY`) and writes nothing, so that row ends with 0 writes.
- Plants: `verdict-wrong` applies and changes the only line that answers ACHIEVED / PREDICATE_TRUE. `recover-resend` APPLIED but was dead on the new target: its dispatch had no target reference, slot key, principal or expected version, and `ConnectorDispatcher.Dispatch` refuses that before any request leaves (`bridge/connector_dispatch.go`, first check), so no write could reach the wire. It is re-made: Recover loads the grant and its plan and sends the step's write under a new key with the target reference, slot key, principal, params and expected versions. `test_crash_plant.py` now requires those fields in the patch text.
- Properties NOT claimed on the new target: none dropped. The old "cases held" count is the target's held effects now (`tg.effects`), which is the same fact.
- Not observed: no database-backed Go test ran (no PostgreSQL 17.11 with pgsodium here). `go vet ./adapters/outcome_e2e/` and `make arch-lint` pass; `test_crash_plant`, `test_chaos_behaviour`, `test_chaos_workflow` pass locally. The earlier `crash-plant` red/green runs were on the old harness and are superseded: the plants must be proved again at the new head (marker `.plant/<name>` red, then removed green).
- Tests added: REQ-TST-008, INV-04, INV-07, AGENT-08. Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read CI at the head of this merge. Then prove each plant again: `.plant/recover-resend` red (the in-flight subtests), `.plant/verdict-wrong` red (the lost-answer subtests), each removed for its green; record the run links here and in the PR body.
- Do not touch: `services/core/execution`, `services/core/outcome` (equal to main).

# Session 2026-12-28 · TST-05 · IO: the greens for BO1's three reds on noema#1919 (red `1e828201b`)

| SR2 finding (head `48d1d9a1a`, 27 Dec) | Action | Evidence |
|---|---|---|
| New finding 3: a row missing from the nightly's loop could not fail the count guard | `chaos.yml`'s nightly counts `while_the_request_is_in_flight` as well (eight rows) | `test_chaos_workflow.test_the_nightly_names_every_row_of_the_crash_matrix`, red `1e828201b`, green here; the count itself (3 x (seeds + 1) passes per row) is the first CI run's to show |
| Finding 2: a `chaos-allow` marker made `crash-plant.yml` fail with "unknown plant" | the scope step takes only a marker that names a patch in `tools/ci/plants` (`grep -Fx -f`); a stand-in run of that shell: chaos-allow alone gives none, chaos-allow with verdict-wrong gives verdict-wrong | `test_crash_plant.test_the_workflow_takes_only_a_marker_that_names_a_crash_plant`, red `1e828201b`, green here |
| Condition 4: the `verdict-wrong` plant failed a database check on the row's shape, not the test's own comparison | the plant now returns `unknown(ReasonInconsistent)` (a well-formed, wrong verdict); `go vet ./outcome/verifier` passes with the patch applied | `test_crash_plant.test_the_verdict_plant_returns_a_wrong_verdict_the_database_accepts`, red `1e828201b`, green here; the plant's run in CI is still owed |
| Finding 1 (the `recover-resend` plant needs its patch fixed and a RED run linked, then green); finding 2 (a red of the chaos plant observed in CI) | not fixable by IO: needs the marker pushed alone and a runner to execute it (A2323); no PostgreSQL 17.11 with pgsodium here | none |

# Session 2026-12-28 · TST-05 · Founder order (BO1): the nightly's rows and the two plant proofs

| Finding | State | Resolution |
|---|---|---|
| The nightly's stand-in `ALL_POINTS` named seven of the eight crash rows (SR2) | fixed | red `cbaf93ff0` (`test_the_nightly_points_are_every_row_of_the_crash_matrix`, seen failing locally), green `86b17b3cf` (`tools.ci.test_chaos_behaviour` 14 tests OK, `test_crash_plant` 8 OK locally) |
| `verdict-wrong` and `chaos-allow` plants not proved red in CI (A2323) | OPEN until the run links below are read | red marker commit `2485dd838` (both markers, nothing else), green marker removal in the next commit. Expected: `crash-plant` fails on `verdict-wrong` and ignores `chaos-allow`; `chaos` fails on `chaos-allow`; `test_no_fault_is_planted_in_a_merged_tree` fails while a marker is committed. The runs were still queued when the green was pushed (A770: red not observed in CI: queue); the red runs are `crash-plant` https://github.com/Noemai-org/noema/actions/runs/52350921327 and `checks` https://github.com/Noemai-org/noema/actions/runs/52350921727; the reader (SR2) must read both as failing before this counts. |

Run links so far: red `crash-plant` run 52266726772 (recover-resend plant, failed at `crash_test.go:382`); green `crash-plant` run 52276672122 at `cd05ca93c`; `checks` run 52276671997; guard red run 52276141532; red `checks` at `1e828201b` run 52311768724; the two runs above at `2485dd838`.

Merge order: this PR merges after [#1913](https://github.com/Noemai-org/noema/pull/1913).

Attacked before marking it Ready: a marker that names no patch (`crash-plant` ignores it, `grep -Fx`); both markers at once (each job takes only its own); a marker left in the tree (the guard fails; removed here in its own commit). Not done: the green of the two plant proofs at a head with the markers removed is read only after CI runs.

## 2026-12-28 · Plant-proof status, stated plainly (BO1, coordinator's order)

Rule: a green without its red does not count.

| Plant | Red | Green | State |
|---|---|---|---|
| recover-resend | `crash-plant` run 52266726772 (job 161633444057, failed at `crash_test.go:382`) | `crash-plant` run 52276672122 at `cd05ca93c` | PROVEN: both run links read |
| `verdict-wrong` | marker commit `2485dd838ae79b597d2cac4f0acb6908e0389829` (`.plant/verdict-wrong` alone with `.plant/chaos-allow`); `crash-plant` run 52350921327 and `checks` run 52350921727 were still queued when read | marker removed at `91a8ccfaf`; runs 52354248920 and 52354248959 queued | NOT PROVEN: no red read |
| `chaos-allow` | same marker commit; no `chaos` run exists at `2485dd838` | none | NOT PROVEN: no red read, and no `chaos` job has run at that head |

Nothing here claims the last two plants fail in CI. Whoever reads the runs adds the verdicts here.

## 2026-12-29 · Plant proofs read (BO1 F8, standing rule A2381)

Both reds were read from the marker commit `2485dd838ae79b597d2cac4f0acb6908e0389829`, each for the right reason. Both greens were read at head `d1067a94df7f7b6c2d44b788632cb21170255ada` (markers removed at `91a8ccfaf`).

| Plant | Red (read) | Why it failed | Green (read) | State |
|---|---|---|---|---|
| `verdict-wrong` | `crash-plant` https://github.com/Noemai-org/noema/actions/runs/52350921327/job/161918060318 | `TestCrashMatrix/the_target_commits_and_the_response_is_lost` seeds 1 to 3: verdict after recovery UNKNOWN / INCONSISTENT_EVIDENCE, want ACHIEVED / PREDICATE_TRUE (`crash_test.go:382`); the chaos marker was ignored by this job | `crash-plant` https://github.com/Noemai-org/noema/actions/runs/52354991501/job/161932037642 | PROVEN |
| `chaos-allow` | `chaos` https://github.com/Noemai-org/noema/actions/runs/52350921410/job/162121577993, subset job https://github.com/Noemai-org/noema/actions/runs/52350921410/job/162026192522 | every Trust decision was ALLOW under the marker: `TestTEN02ReplayedScenariosGiveIdenticalTrustDecisions`, `TestAnEarlyEscalateIsRecordedWithTheBasisNullAndNoGrant` and `TestAnEarlyRejectIsRecordedWithTheBasisNullAndNoGrant` failed | `chaos` https://github.com/Noemai-org/noema/actions/runs/52354991443/job/162185366955 | PROVEN |

The `checks` job at the marker commit (https://github.com/Noemai-org/noema/actions/runs/52350921727/job/161918061936) also read failure, which is the merged-tree guard `test_no_fault_is_planted_in_a_merged_tree`.

#1919's ALL_POINTS fix (`tools/ci/test_chaos_behaviour.py`) does not depend on the content of https://github.com/Noemai-org/noema/pull/1913; it stays out of https://github.com/Noemai-org/noema/pull/1975 only until this proof was read, and now may join.
