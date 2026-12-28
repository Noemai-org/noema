# Status · BEN-29 (Benchmark Owner agent) · integration suite as one command each

Updated 2026-11-03. Owner: the Founder (benchmark owner B). Needs: BEN-12, BEN-16, SEC-06, SEC-10 (none on `main`; checked 3 Nov, `origin/main` b2047e4). Gate: G3. REQ-BEN-004, REQ-TST-005.

## State

- **Plumbing built, ahead of the needs.** `benchmark/suites/`: suites as data (`suites.json`), pure selection, a scored subset, `python -m benchmark.suites list|run`, `suite-run.json` with the run ID, and `make bench-us|bench-chaos|bench-evil|bench-full` (each starts with `make reset`). The runner gains `--only-file`. Tests first (seen failing): `test_select.py`, `test_subset_and_run.py`, the runner's `OnlyFile` tests.
- **Why now.** The standing orders say to start when prerequisites are on `main`; the selection, recording and command do not depend on BEN-12, BEN-16, SEC-06 or SEC-10 (they supply cases and the chaos matrix, which join through tags, and the environment that lets the runner run).
- **Observed locally (3 Nov):** `us` selects 74 cases, `chaos` 149, `evil` 74, `full` 320 (seed 20261020); all four exit 3, record `NOT_RUN` and score nothing, because the runner has no environment. No case was run.
- **Not executed:** the `make bench-*` target itself (its `reset` step destroys the local Compose project and the authoring session's safety check blocked `make` here). The Makefile recipe is read and each step of it was run directly.

- **BEN-05 pre-staged (founder work order, 3 Nov):** `g1` suite (six cases covering US-01 or US-06) and `make bench-g1`: two legs, each after `make reset`, own run IDs, same commit, then the replay diff with the named open exclusion. Selection tested (`test_g1_is_every_case_covering_us_01_or_us_06_and_nothing_else`); the target itself is not executed here (it needs the environment and `benchmark/replay` from #102).

## Open

1. **Done-when ("one command runs each suite from `make reset`; run IDs recorded → G3")** is met for the command and the record, not for a run: a real run ID needs the environment (fixture loader, core, oracle counters), the Integration Lead's and Core Engineers' work. Unknown until then.
2. **Hidden-oracle and held-out parts** stay with the Founder (BEN-26, BEN-28); nothing here touches them.
3. **TST-06** (per-merge chaos subset, nightly full matrix) is next and reuses `chaos`; it needs TST-05 and SEC-10.

## Messages

### 2026-11-03 (time not recorded) accepted · Founder (standing orders, relayed by the user) → Benchmark Owner agent
- Purpose: start tasks when prerequisites are on `main`; no scope cut; decide inside scope; report in the stated order.
- Receiver used it for: building BEN-29's plumbing ahead of its date.
- Evidence: the PR for this branch.

### 2026-11-03 · Codex review of noema#117 (noemai-systems, on c188b9a), answered
- Finding (Major): the G1 recipe could swallow a failing suite exit code: each leg was allowed to return 1, then only the replay's status was returned, so identical partial runs could make `bench-g1` exit 0 even when a leg was incomplete or a Tier 0 gate was nonzero.
- Done: the orchestration moved out of shell into tested Python (`benchmark/suites/g1.py`, `python -m benchmark.suites g1`). `combine` keeps every failure: not-run (3) and bad input (2) win, then the replay's code, then 1 if any leg reported 1; a leg with exit 1 still lets the replay report be written. Eleven tests (`test_g1.py`) and an end-to-end NOT_RUN test; the Makefile target is now one call. The replay step also checks that `benchmark.replay` exists and exits 2 with a message when it does not (it arrives with #102), so a missing module is never read as a difference.

### 2026-11-04 · G1 option B: evidence labelled "stand-in"
- The Founder decided G1 runs on a Noema-side stand-in for the US-01 and US-06 data, evidence labelled "stand-in", rerun against live Tushe once its OpenAPI is frozen. `python -m benchmark.suites g1` now requires `--data-source stand-in|tushe` and writes `g1-evidence.json` (headline, `is_evidence`, `rerun_against_tushe_required`, both run IDs, commit, seed, open exclusions). `make bench-g1` defaults to `stand-in`. Seven tests first (seen failing).

## Session 2026-11-28 · TST-02 · A776: the smoke suite as `make bench-smoke-30`, dispatch-only (IL)
- `bench-smoke-30` runs the existing `smoke` suite (30 cases, `benchmark/suites/suites.json`) the way `bench-us` and the others do: reset, the bench stack, generate, select, run, score, record, with the cost directory passed. It is its own target (the shared recipe reads the suite name from the target name, and its tests pin that target list, which this does not touch). `make bench-smoke` is a different, older script and is unchanged.
- `bench-suites.yml` offers `smoke-30` to a hand dispatch. No `push`, `pull_request`, `schedule` or `workflow_run` trigger starts it: per A673 and A776 it becomes a per-merge job only after the first `/readyz` 200, which has not happened (the last stack-check, run 17, was 503).
- Tests, red first (A770 exception): `benchmark/suites/test_smoke_30_target.py` (4 tests) failed before the target existed (3 of 4); one hand mutant killed (the suite name `smoke-30` for `smoke`; the trigger guard was not mutated). The suites' own `test_capture` and `test_archive` still pass.
- Not claimed: a run. It needs the stack and the core answering; until then a dispatch ends NOT RUN (exit 3), which the workflow reports as a failure, never a pass.

## Session 2026-11-29 · BEN-29 · A798: #1066 dispatch-only test
- SR's condition: a test that nothing but a hand dispatch starts the smoke. `test_no_other_workflow_and_no_other_make_target_starts_it`: only `bench-suites.yml` names `smoke-30`; no Makefile line other than the target and `.PHONY` calls it; the workflow carries no `schedule` or `cron`. Two hand mutants killed (a mention in another workflow; another target calling it). Red not observed in CI (A770 queue).

# Session 2026-12-26 · BEN-29 · BO1: `make bench-all` and the `all` dispatch option (A2295)

## Audit (AGENTS 3a), at `origin/main` of 26 Dec
| done_when ("one command runs each suite from `make reset`; run IDs recorded") | What `main` has | Missing |
|---|---|---|
| One command per suite from `make reset` | `Makefile`: `bench-us`, `bench-chaos`, `bench-evil`, `bench-full`, `bench-smoke-30`, `bench-g1`, `bench-evil-mode` (reset, stack, generate, run, score, record) | one command for all of them |
| Run IDs recorded | each suite writes `suite-run.json` with its run ID | one record naming every suite's ID |
| Dispatch workflow | `.github/workflows/bench-suites.yml` (dispatch only; us, chaos, evil, full, smoke-30, g1); `bench-evil-modes.yml`, `bench-g1-stack.yml`, `bench-gw1-stack.yml`, `bench-nightly.yml`, `bench-live.yml` (approval) | an `all` option |
| Run results | `bench-suites` runs on `main` 7 Nov and 18 Dec: failure; 24 Dec: cancelled | no run is on record as passing |

Overlap (3b): no open PR in the file list of `Makefile` or `bench-suites.yml` was checked beyond the branch diff; this PR adds a target and one option only. `.github/` is Tier 1 (SR).

## Session summary
- What changed: `benchmark/suites/all_suites.py` (+ `test_all_suites.py`, 5 tests), `make bench-all`, the `all` option of `bench-suites.yml`.
- Why: A2295 / G3 item BEN-29; one command, one record (`all-run.json`), a suite that did not run fails the whole (never a pass).
- Risks: still dispatch-only: no push, pull_request or schedule trigger is added (a test holds it). No model call, no paid run, no secret.
- Tests: REQ-BEN-004, REQ-TST-005, INV-22. Red `a0` commit was pushed alone (module absent, error). Hand mutants: worst-exit priority reversed (caught after a test was added for mixed codes), status hard-coded PASSED (caught). `mypy --strict` clean.
- Held-out: no command is committed in the repo and I did not write one. The Founder's held-out command must come from its custodian; this PR names nothing of that layer.

## Pre-work for the next agent
- Exact next step: dispatch `bench-suites` with suite `all` once the stack answers (`/readyz` 200) and record the run link here. Earlier dispatches failed or were cancelled.
- Do not touch: held-out and oracle material.

# Session 2026-12-26 · BEN-29 · BO1: the dispatch can run a scenario (A2323, SR2 on noema#1912)

## SR2 findings and what fixed each
| SR2 finding | Fix | Evidence |
|---|---|---|
| 1 make exits 2 for every failure; NOT_RUN and BAD_INPUT were one | `all_suites.outcome` reads each suite's own `suite-run.json` (this run's ID, status COMPLETE, selected > 0); a missing or other-run record is NOT_RUN | `test_all_suites.py` (19 tests, including a real `make` with a recipe exiting 3) |
| 2 the eight `evil-<mode>` suites missing | all eight are in `ORDER`; `bench_stack_run.sh` starts the mode's evil-provider and passes `--provider-mode` | `test_all_suites.Order`, `test_bench_stack_run.Plan` |
| 3 record only at the end | `all-run.json` removed first, rewritten after each suite, unrun suites NOT_RUN from the start | `test_the_record_is_written_after_every_suite…` |
| 4 suite list not pinned; `main`, signal exit | `ORDER` is a literal checked against `suites.json` (`check_order`); `g1` is in `EXCLUDED` with a reason; -9 never passes | `Order`, `Outcome` tests |
| 5 overclaim: no target passes the runner its settings | `make bench-stack-run` / `tools/ci/bench_stack_run.sh` passes the stand-in loader, credentials, mock-case log and the IdP flags; `bench-suites.yml` and `bench-all` use it; the Result step is `tools/ci/bench_suites_result.py` (record, not exit code); `bench-nightly.yml` now fails on exit 3 | `test_bench_stack_run.py`, `test_bench_suites_result.py`, `test_bench_dispatch_workflows.py` |
| Merge order (#1918, #1923) | edits are additive; `rows` (#1923) must be added to `ORDER` when it merges: `check_order` fails until it is | `test_a_suite_in_suites_json…` |

## Not claimed
- No dispatch has run yet: workflow_dispatch cannot start a new workflow from a branch, and the stack run needs a person to give `max_body_bytes` (Founder-only; no default). A dispatch with `max_body_bytes` unset is refused (exit 2).
- `g1` is not run by `all` (bench-g1-stack.yml runs it); the host `bench-g1` path still ends NOT RUN honestly.
- Proof it can fail: see the PR body.

# Session 2026-12-27 · BEN-29 · BO1: what the `all` wrapper must keep true between suites (wave step 1 follow-up, Codex review)

## Session summary
- What changed (PR https://github.com/Noemai-org/noema/pull/1912): `benchmark/suites/all_suites.py` and `tools/ci/bench_suites_result.py`.
  - Reset isolation: `command()` passes `BENCH_RESET=1` as a make variable, so `BENCH_RESET=0` in the caller's environment cannot skip `make reset` for a suite of `all`; a suite whose record does not say `reset_done: true` is FAILED, never PASSED.
  - Run IDs: each suite has its own `<suite>-<run>` ID and its own record directory; a record of an earlier run, or one copied from another suite, is NOT_RUN.
  - Cancel and timeout: `run_one()` turns a timeout or a cancel (SIGINT, or SIGTERM through a handler in `main`) into FAILED with the suite's name and the reason; the unstarted suites are named NOT_RUN "cancelled"; the file is written; the exit is non-zero. Optional `--suite-timeout-seconds` has no default (no limit is approved).
  - Aggregate: `aggregate()` is the worst status; the Result step now also refuses an `all-run.json` that leaves a suite out, lists one twice, names an unknown suite, or excludes any suite but g1.
- Red first, pushed alone: `0bd2236b3` (tests plus name-only stubs). First failing assertions: `test_every_suite_command_forces_the_reset_whatever_the_caller_set` (`BENCH_RESET=1` not in the command), `test_a_suite_that_timed_out_is_recorded_failed_with_its_name...` (the timeout escaped the wrapper), `test_a_record_that_leaves_a_suite_out_fails_and_names_it` (the record passed). 9 + 3 tests red.
- Plant-fault proof (A2323): `PlantedFaults` in `benchmark/suites/test_all_suites_isolation.py` swaps in a command without the reset, a reset check that accepts anything, repeating run IDs, a wrapper that swallows a timeout as success, and an aggregate that averages: each turns its tests red; the real wrapper is green. `test_bench_stack_run.ResetBeforeEverySuite` runs the real script with a recording `make` and a copy with the `make reset` line removed.
- Fixtures changed with the rule (stricter, no assertion weakened): `write_record` in `test_all_suites.py` carries `reset_done: true`; the cancel test of the record file now expects the cancelled suite recorded FAILED instead of an exception escaping; the positive `all` result test uses a record of every suite.
- Only a real dispatch can show: that `make reset` empties the bench stack's state between suites (the script and Makefile are proved to call it first, not what it clears), and that a real cancel or job timeout of bench-suites.yml reaches this process as SIGTERM before the runner kills it. Not run: no paid run, no live provider.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the first real dispatch of bench-suites.yml `all` is the evidence for the two items above.
- Files to read first: `benchmark/suites/all_suites.py`, `benchmark/suites/test_all_suites_isolation.py`.
- Do not touch: `benchmark-heldout`.

# Session 2026-12-28 · BEN-29 · IO: SR2's blocking findings on noema#1912 at `b657c83ef`

| SR2 finding | Action | Evidence |
|---|---|---|
| 1 run ID with `:` makes two evil modes unrunnable under `all` | `all_suites.run` builds `f"{slug(s)}-{run_id}"`; `test_all_suites.RunIds` feeds every run ID `run` makes, for every suite in ORDER, to the real `tools/ci/bench_stack_run.sh --check` | red `00642a0ff` (`RunIds.test_the_run_ids_run_makes_are_accepted_by_the_real_stack_script`: exit 2 "run_id may hold only letters, digits, dot, dash and underscore" for `evil-decide_confident_wrong:intent-...`); the existing assertion in `test_every_suite_runs_in_order_with_its_own_run_id` now expects `slug(s)-t1` (it still pins one distinct ID per suite; the old literal encoded the defect) |
| 2 no `setup-go`; job length and suite bound fixed | `bench-suites.yml`: `setup-go` as in `bench-evil-modes.yml`; `job_minutes` and `suite_timeout_seconds` are required inputs with no default (no limit is approved in the repository); `timeout-minutes: ${{ fromJSON(inputs.job_minutes) }}`; the bound reaches `make bench-all` as `BENCH_SUITE_TIMEOUT_SECONDS` and `--suite-timeout-seconds` | `test_bench_dispatch_workflows.test_bench_suites_has_go_and_a_job_length_and_a_suite_bound_that_a_person_gives`; a hand mutant (a default on `job_minutes`) fails it |
| 3 a dispatch from this branch, green and with a planted fault | not fixable by IO: a dispatch needs a person to give `max_body_bytes`, `job_minutes` and `suite_timeout_seconds` (values no one has approved in the repository) and a real stack | none |
| 4 say which route each evil mode exercises (A2325, non-blocking) | not fixable by IO: A2325 and a per-mode route are not defined in the repository; needs BO1 or a ruling | none |

Not run locally: a dispatch, the bench stack, `make reset`.

# Session 2026-12-28 · BEN-29 · BO1: review sweep of noema#1912 (Codex, SR2, SR)

| Reviewer, date | Finding | State at the current head |
|---|---|---|
| SR2 26 Dec 1 to 5 | `make` turns exit 3 into 2; evil modes missing; record only at the end; tests could not fail; no settings to the runner | fixed; SR2 confirmed 1 to 4 fixed at `bbb41512a`; 5 partly (nothing shows a scenario running: needs a dispatch, below) |
| SR2 26 Dec 23:04 | no suite can run from this dispatch path (no loader or session settings) | `bench_stack_run.sh` passes them; unproven until a dispatch runs |
| Codex 27 Dec 00:36 and 10:46 | one suite failure, reset failure or stale result invalidates the record; unique run IDs; cancellation cannot mark a partial run complete; prove on the real stack | unit level: fixed (`BENCH_RESET=1` forced, `reset_done` required, timeout/cancel FAILED with the rest NOT_RUN, worst-status aggregate); real stack: OPEN, needs a dispatch |
| SR2 27 Dec 09:55 new 1 | run ID with `:` makes two evil modes unrunnable | fixed at `1e1b3770a` (red `00642a0ff`): `slug(suite)` in the run ID, and a test feeds every run ID to `bench_stack_run.sh --check` |
| SR2 27 Dec 17:45 condition 2 | `setup-go`, required job length and suite bound | fixed at `1e1b3770a`: no defaults (no limit is approved in the repository) |
| SR2 condition 3 | one dispatch of a single suite, one of `all`, green, and each with a planted fault against the real stack, red; all linked | OPEN, blocked on a person: `max_body_bytes` is the Founder's number, `job_minutes` and `suite_timeout_seconds` have no approved value. Correction to the earlier status text: `bench-suites.yml` already exists on `main`, so it can be dispatched on this branch's ref once those three values are given; "a new workflow cannot be dispatched from a branch" does not apply to it |
| SR2 finding 4 (route per evil mode, A2325) | the record says which route each mode exercises | fixed in this sweep: red `46dbb7188`, green next commit; each `evil-<mode>` row says `route: model`; the record carries `agent_route: ... not exercised by this command` |
| SR2 finding 5 / condition 5 | merge order with #1918, #1923; A770 comment for `9302d2ad0`; allowlist; `bench-nightly` daily red needs an owner; `main` must compile | #1918 and #1923 have merged `main` and carry these commits (`.PHONY` conflict: the later one resolves); the owner of the `bench-nightly` red is a Founder/Steward item; the paths `safeguards.yml`, `bench-nightly.yml`, `tools/ci/*` are listed in the PR body now; `main` compile is the Steward's |
| SR 27 Dec 20:45 | counting read NOT READY: Draft and substance | open by design |

Not run here: a dispatch, the bench stack, `make reset`.

# Session 2026-12-28 · BEN-29, dispatch and the `all` wrapper ([#1912](https://github.com/Noemai-org/noema/pull/1912)), Founder order

## Session summary
- What changed: `main` merged (`4dbd0e2`); one test, `test_no_dispatchable_suite_name_carries_a_colon_into_the_default_run_id` (SR2 on [#1923](https://github.com/Noemai-org/noema/pull/1923), non-blocking 2). No workflow or wrapper edit.
- Why: the default run ID `<suite>-gh<run id>` must stay a safe run ID for every suite a person can dispatch; the test fails if a suite option ever carries a colon.
- Risks, and how they are contained: test only.
- Tests added (REQ-BEN-004, REQ-TST-005): the colon pin. Hand mutant (a suite option `evil:x`) fails it; the clean tree passes.
- Regression cases added: the same.
- Debt entries: none.
- Conflicts raised: the overlap with [#1918](https://github.com/Noemai-org/noema/pull/1918) on the dispatch files is resolved in [#1923](https://github.com/Noemai-org/noema/pull/1923)'s merge: the stack script stays gone and `make bench-stack-run` ends NOT RUN.

## Attack pass (hand mutants of `benchmark/suites/all_suites.py`, applied to a copy and reverted)
| Mutant | Result |
|---|---|
| another run's record accepted | caught |
| `make reset` not required (`reset_done`) | caught |
| the exit code ignored for a COMPLETE record | caught |
| a recorded NOT_RUN read as something else | caught |
| the worst exit ignores NOT_RUN | caught |
| `reset_done` any truthy value accepted | caught |
- Also tried: a suite name with a colon in the dispatch default (the pin above); a timeout or cancel mid-suite (`interrupted` is recorded, FAILED, not left as an old record).
- NOT DONE, needs a value from the Founder: the green dispatch (one suite, then `all`) and the red dispatch with a fault planted against the real stack. `bench-suites.yml` requires `max_body_bytes`, `job_minutes` and `suite_timeout_seconds` with no default, and the repository approves none. I did not invent them. Also the one-suite path ends NOT RUN until `bench-stack-suite.yml` can be called (EXE-16 / IL).

## Pre-work for the next agent
- Exact next step: once the Founder gives the three values, dispatch `all` and one suite, then a planted-fault red, and link the runs in the PR body.
- Do not touch: the suite order and exclusions, the run-ID slug.

## Findings table at the current head, read 2026-12-28 18:2xZ ([#1912](https://github.com/Noemai-org/noema/pull/1912))
Source: every review, inline comment and issue comment on the PR (Codex x4 reviews, SR2, IO, BO1). No inline comments exist. Check runs at `6122ea68e`: 4 skipped, 21 or more queued, none completed (runner queue saturated; no green claim).
| Finding | Source | State |
|---|---|---|
| Run ID with colon | SR2 1 | fixed `1e1b3770a`, pinned `6122ea68e` |
| setup-go and limits as required inputs | SR2 2 | fixed |
| Evil modes route (A2325) | SR2 3 | fixed `6ce32b508` |
| No stack-level dispatch run, green and red | SR2 4, Codex | open: needs Founder values (three limits) and a callable `bench-stack-suite.yml` (EXE-16 / IL) |
| Conflict with #1918 and #1923 | Codex | resolved in [#1923](https://github.com/Noemai-org/noema/pull/1923)'s merge |
| Skipped or stale suite emits aggregate | Codex | covered by the record checks (run ID, reset, exit); six mutants caught
No finding I had not already held. Replies posted as one issue comment naming each.
