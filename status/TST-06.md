# TST-06 · chaos subset as a required check, full matrix nightly

# Session 2026-12-26 · TST-06 · BO1 fork (A2295)

## Audit (AGENTS 3a), at `origin/main` f2bb86cd5
| done_when / part of the row | What `main` satisfies | Missing |
|---|---|---|
| Four crash points | `services/core/adapters/outcome_e2e/crash_test.go` `TestCrashMatrix`: the first four `killPoints` are the REQ-TST-008 points (before spend commits; after spend before dispatch; after dispatch before the response; target commits and the response is lost). Run today only inside the core test shards | no separate check that names them |
| One fault per proxy family | `benchmark/hostility_proxy/internal/proxy/ten06_test.go` `TestTEN06...` prints `TEN_RESULT id=TEN-06 ... families=5`; `hostility-proxy.yml` runs it, but only when the proxy changes | not run on a Trust, Execution, Outcome, Evidence or adapter change |
| Required check on merges touching Trust, Execution, Outcome, Evidence Layer, adapters | no workflow | `.github/workflows/chaos.yml`, job `chaos` |
| Under 15 minutes | n/a | `timeout-minutes: 15` on the subset job, held by a test; the measured time is read from the first CI run |
| Full chaos matrix nightly, run IDs recorded | `sec07-nightly.yml`, `record-verify-nightly.yml` are the pattern | `nightly` job: all crash points x3 and the whole proxy suite; run id in the summary and an artifact |

Not in this PR: the crash point after the verdict and seeded repeats (TST-05, another PR). The nightly runs the points that exist and will pick up new ones. "Required" is a branch-protection setting: the job named `chaos` is the check to require; this PR changes no protection (AGENTS 11).

## Session summary
- What changed: `.github/workflows/chaos.yml` (Tier 1 path), `tools/ci/test_chaos_workflow.py` (9 tests), this file.
- Why: REQ-TST-009, G3 checklist item (A2295).
- Risks: the subset adds a DB image build (~minutes) to merges in scope; the 15-minute bound is a timeout, so a slow runner fails the check rather than passing late. The crash tag is never passed to an image: a test scans every Dockerfile and deploy compose file.
- Tests added (REQ-TST-009): red `tools/ci/test_chaos_workflow.py` (7 of 9 failing, no workflow); green after the workflow. Hand mutants killed: timeout 20, pass count 3, families 4, `pull_request_target`, run-id line, cron removed, subset ungated, aggregator `if: success()`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.
- Not claimed: a CI run. The first run on this PR's head is the evidence; the nightly's first run id is recorded in the daily note after it fires or is dispatched.

## Pre-work for the next agent
- Exact next step: read the first `chaos` run on the merged head; if the subset exceeds 12 minutes, ask IL to trim, never raise the bound. After merge the Founder or IL sets `chaos` as a required check.
- Files to read first: `.github/workflows/chaos.yml`, `status/TST-05.md`.
- Do not touch: thresholds, the bound of 15, the crash-point assertions.

# Session 2026-12-26 · TST-06 · BO1 fork: SR2's NOT READY on noema#1913 (A2323)

## SR2 findings and what changed
| # | SR2 finding | Change | Evidence |
|---|---|---|---|
| 1 | the required `checks` job is red: concurrency group, and the 9 guard tests never run | group is exactly the base group (`...head.sha`, no `|| run_id` after it); `test_chaos_workflow` and the new `test_chaos_behaviour` are run by `safeguards.yml` | `test_workflow_concurrency.py` and `test_safeguards_wires_every_ci_test.py` pass locally |
| 2 | nothing asserts "no ALLOW": `o = Allow` in `build()` leaves the subset green | the subset adds a Trust step on the REAL decide package and the REAL writer on real PostgreSQL: `TestTEN02...` (decide), `TestAnEarlyReject...`, `TestAnEarlyEscalate...` (recorder, real writer) and `TestAGrantTheRealWriter...` (real writer, ledger, controller, mock-case); each PASS line is required. With every decision ALLOW these fail. The at-most-one-effect half stays with the crash points (`TestCrashMatrix` asserts the target holds exactly one create). | local mutant: `go test ./trust/decide` with `o = Allow` fails (`outcome ALLOW, want REJECT`). The CI red and green runs are linked in the PR body ("Proof it can fail"). |
| 3 | `chaos` is not a required check | not mine: the Founder or IL adds it to branch protection after the first green nightly (A2299) | open, named in the PR |
| 4 | `-eq 4` counts subtests and breaks with #1919's seeds | each of the four named points must have at least one PASS line under it; the seeded subtests (`<point>/seed_N`) are counted under their point | `test_chaos_behaviour` runs the step with 1 and 3 passes per point |
| 5 | the nightly is not the full matrix; no regression case | nightly runs `TestCrashMatrix` and `TestCrashAfterVerdictStored` with `NOEMA_CRASH_SEEDS=20`, count 3, and requires 3 x 21 passes for each of the 7 points; a failure writes a regression-case file (failing lines, seed, commit, reproduce command) to the job summary and the artifact. Filing an issue would need `issues: write`, which is not taken. | the nightly counts are exercised by `test_chaos_behaviour` (complete run passes; 12 of 63 passes fails; missing verdict point fails). Until #1919 merges its test and seeds do not exist, so the nightly is red on main in that window by design. |
| 6 | the guard tests are text greps that stay green on mutants | `test_chaos_behaviour` RUNS every step in a shell with a stand-in `go`, in a throwaway git repo and over a copy of the decision file; 10 hand mutants (exit 0, `true` for the status check, continue-on-error, commented TEN-06 grep, removed point check, a pattern that matches nothing, unchecked planted fault, nightly count 0, removed Trust PASS check, a diff failure turned into a skip) each fail it | 13 tests pass locally; all 10 mutants caught; against the old workflow the file fails (7 failures, 4 errors) |
| 7 | the path filter misses code the property rests on | widened to record, migrations, workflows, platform, internal, `go.mod`/`go.sum`, packs, contracts, `deploy/spike/pgsodium`, `.plant/`; `--no-renames`; an unresolvable base or a failing diff is an error, never `run=false` | each in-scope path and four out-of-scope paths are run through the real script |

## Not done, and why
- TEN-06 still runs against the proxy's stand-in. Running the five proxy faults through the real decide/execute/verify path needs the bench stack (compose, minutes); that G3 line stays OPEN. The step is renamed "against the proxy's stand-in" so it is not read as more.
- `chaos` required: branch protection (Founder/IL).
- The planted-fault proof needs CI runs; links are in the PR body.

# Session 2026-12-27 · TST-06 · BO1 fork: wave order, Codex on noema#1913 (A2323)

## Summary
- What changed: `origin/main` (82bfc3337) merged into the branch (no rebase). New `tools/ci/chaos_families.py` (the ledger) and `tools/ci/test_chaos_families.py` (14 tests); `chaos.yml`: the change detection now asks `tools/ci/changed_gate.py` (the one gate; the base-commit guard stays, so an unreadable base is an error), a ledger step in the subset and in the nightly (`if: always()`), and a plant step for the marker `.plant/chaos-notrun`; `test_chaos_behaviour.py` runs the real gate in its throwaway repo and has two new mutants; `safeguards.yml` runs the new test.
- Codex asks: (a) path filter across events: `changed_gate.py` returns run=true for push, schedule, dispatch and an unreadable list, and `test_chaos_behaviour` runs the real step for each in-scope and out-of-scope path and for `push`; (b) every family has a row, and PASS / FAIL / SKIPPED / ERROR / NOT_RUN are each their own state (`test_chaos_families`); (c) seeded post-verdict repeats stay with #1919, not rebuilt here.
- Tests added (REQ-TST-009, REQ-TST-008): red `fa70e76a2` (ModuleNotFoundError), green after it. Hand mutants caught: ledger without `if: always()`, ledger swallowed by `|| true`, no plant step, no base guard, gate replaced by `run=false`.
- Not done: the CI red and green runs of the planted marker (`.plant/chaos-notrun`) on the real stack are run links in the PR; a real dispatch of the nightly can only happen after merge; `chaos` required is branch protection (Founder/IL).

## Pre-work for the next agent
- Exact next step: read the first `chaos` run on the new head; add the marker commit alone (red) and remove it (green) for A2323; never merge with `.plant/` present.
- Do not touch: the bound of 15, the crash-point assertions.

# Session 2026-12-28 · TST-06 · BO1 fork: review sweep on noema#1913 (every reviewer finding, one table)

## Findings table (SR2, SR, Codex), state at the head the PR had before this push, `c2bbff9b7`
CI at `c2bbff9b7`: 35 success, 1 skipped, 0 failed (read 28 Dec).

| Reviewer, date | Finding | State | Evidence |
|---|---|---|---|
| SR2 26 Dec 22:35 (1) | required `checks` job red: concurrency group; guard tests never wired | fixed | `chaos.yml` uses the base group; `safeguards.yml` runs `test_chaos_workflow`, `test_chaos_behaviour`, `test_chaos_families` |
| SR2 26 Dec 22:35 (2) | nothing asserts "no ALLOW" | fixed for the Trust and writer steps; TEN-06 stays on the proxy's stand-in (OPEN) | `chaos.yml` Trust step requires each PASS line; table in the session of 26 Dec above |
| SR2 26 Dec 22:35 (3) | `chaos` not a required check | OPEN, not mine: branch protection (Founder/IL, after the first green nightly, A2299) | none to give; no protection setting was changed |
| SR2 27 Dec 09:51 | path filter, crash-point count, nightly shape | fixed | `tools/ci/changed_gate.py` is the one gate; `test_chaos_behaviour` runs the real step |
| SR2 27 Dec 17:45 | head moved by a merge of `main` only | read; no finding | n/a |
| SR2 27 Dec 20:49 | **READY** at `c2bbff9b7`; two non-blocking: status file and PR body still say the plant result is pending; the plant proves the ledger can fail, not that a crash point fails in real code | status and body fixed in this push; the second point is true and stated here: the plant proves the ledger of families fails when a family is NOT_RUN, nothing more | plant red and green runs below |
| SR 27 Dec 20:45 | counting read NOT READY because the PR is Draft (A2168) | stands: the PR stays Draft until SR2/SR read the final head and the Founder decides | n/a |
| Codex 27 Dec 00:36 | changed-path rules, 15-minute budget, merge queue cannot skip, every family exercised, infrastructure failure is not a pass | paths: fixed (above). Budget: `timeout-minutes: 15`, held by a test; the measured time is OPEN until the first run after merge. Merge queue: branch protection (Founder). Every family has a row; an unreadable base or failing diff is an error | `test_chaos_families` (14 tests), `test_chaos_behaviour` |
| Guard 28 Dec (coordinator, `checks` run 52310742245 job 161780421997) | `test_nothing_that_runs_names_the_retired_case_system` failed on `.github/workflows/chaos.yml` (header comment said "the real mock-case") | fixed in `d943c0e4f`: comment text now says "the synthetic ledger target"; guard untouched; no assertion dropped; `tools.ci.test_ledger_stack` 17 OK locally after merging main; Tier 1 `.github` comment-text push | red = `checks` at `5e2a6f3c2` |
| Codex 27 Dec 10:46 | first CI run, nightly run id, seeded post-verdict repeats delegated, path filter across events, explicit not-run per family | CI run: green at `c2bbff9b7` (link below). Nightly run id: OPEN, a workflow dispatch can only run from `main`. Seeded repeats: #1919. Events: `changed_gate.py` returns run=true for push, schedule, dispatch and an unreadable list. Not-run: the ledger has PASS, FAIL, SKIPPED, ERROR, NOT_RUN per family | same |

## Planted-fault proof (A2323), the one that counts
- Red, ledger test first: `fa70e76a2`, `checks` failed (ModuleNotFoundError for the ledger tool): run 52125047999, job 161178542159.
- Red, plant `.plant/chaos-notrun` alone: `5d60a8331`. `subset` failed at the Family ledger ("1 of 13 families are not PASS: before_the_spend_commits"): run 52125612041, job 161194978864; `chaos` job 161222251577; `checks` failed on `test_no_fault_is_planted_in_a_merged_tree`: run 52125611924, job 161180333280.
- Green, marker removed: `c2bbff9b7`: 35 success, 1 skipped.
- Not observed in CI: the older planted commits `4cdf9ba2f` and `494dddfc5` (the `.plant/chaos-allow` Trust plant) have no check runs (superseded); the Trust-ALLOW claim rests on a local run (`go test ./trust/decide` fails with `o = Allow`) and on SR2's own hand plant. It is not claimed as a CI result.

## What is not done
- `chaos` required: Founder/IL (branch protection). The nightly run id and the measured subset time: after merge. TEN-06 runs against the proxy's stand-in.
- Merge order: before #1919; both #1913 and #1915 edit `safeguards.yml` (one line, keep both).

## Pre-work for the next agent
- Exact next step: after merge, dispatch `chaos` nightly and record the run id and the subset time; then the Founder sets `chaos` required.
- Do not touch: the bound of 15, the crash-point assertions.

# Session 2026-12-28 · TST-06 (Founder order: attack your own work, mark ready)

## Session summary
- What changed ([#1913](https://github.com/Noemai-org/noema/pull/1913)): one test, `test_each_guard_line_that_turns_the_job_red_is_pinned` in `tools/ci/test_chaos_workflow.py`. No workflow edit.
- Why: the attack pass found that the older tests pinned the workflow's structure but not the lines that turn the job red.
- Risks, and how they are contained: a test-only push; the workflow and the crash points are untouched.
- Tests added (REQ-TST-009, REQ-TST-008): the guard-line pin above.
- Regression cases added: the pin is the regression case for the survivors below.
- Debt entries: none.
- Conflicts raised: none.

## Attack pass (what I tried, against `chaos.yml` at `f5b19fd6c`)
| Hand mutant (one line of `.github/workflows/chaos.yml`) | Before the new test | After it |
|---|---|---|
| M1: the `--- SKIP` guard on the crash log replaced by `true` | SURVIVED (`test_chaos_workflow` and `test_chaos_families`: OK) | caught |
| M2: the `--- FAIL` guard on the crash log replaced by `true` | SURVIVED | caught |
| M3: "the planted fault did not apply" `exit 1` softened to `exit 0` | SURVIVED | caught |
| M4: "the base commit is not in the checkout" `exit 1` softened to `exit 0` | SURVIVED | caught |
Each mutant was applied to a copy and reverted; `git diff` shows only the test file.
- Not tried: a runner that dies mid-job (the `cancel-superseded` and `always()` structure cover it; nothing here proves it); a seeded repeat that skips only one subtest (the guard is on the whole log, so one skip fails the step).
- Still true: this test reads text. The planted-fault run (red `5d60a8331`, green `c2bbff9b7`) is what proves the job fails on a real fault.

## Pre-work for the next agent
- Exact next step: after merge, dispatch `chaos` nightly and record its run id and the subset time; the Founder sets `chaos` required.
- Do not touch: the bound of 15, the crash-point assertions.

## Findings table at the current head, read 2026-12-28 18:2xZ ([#1913](https://github.com/Noemai-org/noema/pull/1913))
Source: every review, inline comment and issue comment on the PR (Codex x4 reviews, SR2, IO, BO1). No inline comments exist. Check runs at `61a15efd8`: 4 skipped, 21 or more queued, none completed (runner queue saturated; no green claim).
| Finding | Source | State |
|---|---|---|
| Guard lines not pinned (not a reviewer finding) | BO1 attack pass | fixed `6d1b0a381` |
| First workflow run, duration, nightly run ID | Codex | open: run 52313207498 queued; owner Founder/IL |
| Post-verdict seeded repeat depends on [#1919](https://github.com/Noemai-org/noema/pull/1919) | Codex | open: merge #1913 first |
| Required-check config is not execution proof | Codex | open: Founder sets branch protection after first run |
| No findings | SR2 READY | none
No finding I had not already held. Replies posted as one issue comment naming each.

# Session 2026-12-29 · TST-06 · BO1 fork: the first `chaos` runs (noema#1975 bundle)
- First run of workflow `chaos.yml` on #1913's content: https://github.com/Noemai-org/noema/actions/runs/52015625484 (head `0c88b0afc`, ended cancelled by a newer push, not a finding).
- First run that finished: https://github.com/Noemai-org/noema/actions/runs/52020011291 (head `aeb66a42a`; `changed`, `subset` and the required-check job `chaos` read success; `nightly` skipped, as on a pull request).
- On the bundle ([#1975](https://github.com/Noemai-org/noema/pull/1975)) the job `chaos` read success at head `8e633c961`: https://github.com/Noemai-org/noema/actions/runs/52372584342
- Not measured here: the subset's time against the bound of 15 minutes; read it from the job's start and end times.
