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

# Session 2026-12-26 · BEN-29 · BO1: replay twice from clean (G3 item, A2295)

## Audit (AGENTS 3a)
| Item | What `main` has | Missing |
|---|---|---|
| Two legs from reset, then a replay diff | `benchmark/suites/g1.py` `run_g1`, `make bench-g1`, `bench-g1-stack.yml`, `benchmark/replay` (`--all` exists, BEN-18) | only for the g1 suite and two stories |
| A dispatch for any suite twice | `bench-suites.yml` runs a suite once | a twice mode |

## Session summary
- What changed: `benchmark/suites/replay_twice.py` (new), `replay-twice` subcommand in `__main__.py`, `make bench-replay-twice`, a `twice` dispatch input in `bench-suites.yml` (`.github/` is Tier 1, SR path), `test_replay_twice.py` (6 tests). Reuses `run_g1`; replay is `--all --exclude-mutated`.
- Evidence rule: only exit 0 with an IDENTICAL replay over full coverage is evidence; the record names both run IDs.
- Red: `1d6d` series, module absent (error). Mutants killed: drop `--all`; ignore full coverage.
- Not claimed: no run. A dispatch needs the stack; until then it ends NOT RUN (exit 3) and fails the job.
- Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: dispatch `bench-suites` with suite `full` and `twice` true once the stack answers; record both run IDs here.
- Do not touch: held-out, `g1.py` semantics.

# Session 2026-12-27 · BEN-29 · BO1: SR2's findings on noema#1918 and A2323 (planted faults)

## Audit: each SR2 finding, what fixes it, the evidence
| SR2 | Fix | Test (all in `benchmark/suites/test_replay_twice_execute.py` unless named) |
|---|---|---|
| 1 subset suites could never pass (`--all` over the whole generated suite) | the replay is run over the leg's own `subset` directory, with the registry cut to the cases that subset holds (the replay refuses a registry naming an absent case) | `test_the_replay_diffs_the_legs_own_selection_not_the_whole_generated_suite`; `test_replay_twice.py::test_a_selection_with_no_open_exclusion_drops_no_case_and_names_no_registry` |
| 2 evidence with no reset | the record carries `reset_done` (both legs' `suite-run.json` said so AND the run asked for it); evidence needs it | `test_no_reset_is_never_evidence_even_when_the_replay_is_identical` |
| 3 the workflow dropped the result | upload and summary name `replay-twice.json` and `replay/` | `test_replay_twice.py::test_the_dispatch_keeps_the_pair_s_verdict_...` |
| 4 a stale report read as this run's | the directory is archived first; a report whose run IDs are not this pair's is refused | `test_an_earlier_output_directory_is_moved_aside...`, `test_a_report_of_another_pair_is_never_this_pairs...`, `test_an_earlier_report_in_the_same_directory...` |
| 5 `smoke-30`, `all` | `smoke-30` is mapped to `smoke`; `all`, `g1`, `rows` and unknown names exit 2 before anything runs. `rows` (rows-v1 + twice) is refused: it would replay the default suite under the label rows | `test_a_suite_that_cannot_be_replayed_this_way_is_refused_before_anything_runs` |
| 6 no mock-case log, no settings | the legs capture the log as the G1 pair does; a capture that cannot start is NOT RUN (3). The runner settings (fixture loader, session settings) belong to the dispatch PR, see the pre-work below | `MockCaseLog` tests |
| 7 `execute()` untested; five mutants survived | 16 tests drive `execute()` with the REAL replay diff on real run directories | hand mutants below |
| 8a 0 of 0 evidence | `of > 0` and `of == covered == selected` | `RecordShape.test_zero_of_zero_is_not_evidence`, `test_a_report_that_covers_fewer_cases...` |
| 8b `full` with an open exclusion | the headline names the exclusion and says the suite cannot be evidence until it runs | `RecordShape.test_an_open_exclusion_says...` |

## Proof it can fail (A2323)
The planted faults run through `execute()` and the product's own replay (`benchmark.replay`) on real run directories; only the bench stack (the suites runner and `make reset`) is stood in for, because no stack exists in CI or here.
| Planted fault | Result | Clean twin |
|---|---|---|
| no reset before the legs | `is_evidence` false, headline "no reset was recorded" | `Clean.test_a_reset_pair_that_replays_identical_is_evidence...` is_evidence true, two `make reset` calls |
| a leftover write between the legs (leg b decides ESCALATE where leg a ALLOWed) | the real replay says DIFFERENT, exit 1, not evidence | same |
| a leg that did not run | exit 3, "NOT RUN", the replay never starts | same |
| a report of another pair left in the directory | not evidence, even with the archive step disabled | same |
Hand mutants (each makes the suite fail): never reset; always exit 0; same run ID for both legs; report never read; replay never run; replay the whole suite; reset not required for evidence; no archive; foreign report accepted; 0 of 0 allowed; no suite refusal; no log capture. 12 of 12 killed after two tests were added for the archive and the foreign report.
Not done: a run against the real stack (it needs the bench stack and the dispatch settings below), so no red/green run on a stack exists yet. A dispatch of a NEW workflow input is only possible after merge to main.

## Pre-work for the next agent
- #1912 (feat/BEN-29-dispatch) moved to a red commit `fea34984a` while this was written; merge it into this branch when its green lands and resolve `bench-suites.yml` and `Makefile` additively. The fixture-loader and session settings the legs need are that PR's.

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

# Session 2026-12-28 · BEN-29 · BO1: review sweep on noema#1918

Merged `origin/main` (EXE-16 replaced the mock-case log capture with `target_log` / `--target-log`; `replay_twice.py` and its test follow that, same contract, one commit, 24 tests pass).

| Finding (reviewer, date) | State at the current head | Resolution |
|---|---|---|
| SR2 12-27 09:55, 1 to 8 (subset diff, reset recorded, upload paths, stale run IDs, names, log capture, tests, `0 of 0`) | fixed; SR2 confirmed | red `2e5d55667` run 52027005846, green `36d60b272` run 52027351986 |
| SR2 12-27 17:45, new 2: a pair that is not evidence exits 0 | fixed, red first | red commit with `test_no_reset_is_never_evidence_even_when_the_replay_is_identical` now wanting `[1]`; green: `execute` returns 1 when the record refuses and the legs exited 0 |
| SR2 new 3: `evil-<mode>` suites replayed without their mode | fixed by refusal (exit 2), red first | `MODE_REFUSAL`; `Refusals` tests; run them through `bench-evil-modes.yml` |
| SR2 new 1, second half: the Result step reads `<suite>/suite-run.json` and prints "no readable record" for a good pair | fixed, red first | `bench_suites_result.py --twice` reads `replay-twice/replay-twice.json` (evidence true, run IDs `<id>-a`/`<id>-b`, selected > 0); the workflow passes `--twice` when `twice` is set; `TwiceRecord` tests and `test_a_replay_twice_dispatch_is_judged_on_the_pairs_own_record` |
| SR2 new 1, first half: the legs must run through the stack | OPEN, not fixed (see below) | none |
| SR2 condition 3: a stack-level pair, green, and the same with a planted fault (A2323) | OPEN: cannot exist before merge | after merge a dispatch (`bench-suites`, `twice: true`) needs a stack and a body limit (Founder) |
| SR2 non-blocking: job limit for two full legs | OPEN, not changed (`timeout-minutes: 60`); add a length input as in `bench-stack-suite.yml` | follow-up, BO1 |
| SR2 non-blocking: pinned `rows` refusal | exists (`test_replay_twice_execute.py:214`); `rows` joins `suites.json` with #1923 | none |
| Codex 12-27 (twice): clean legs, same commit and config, full results compared, missing or partial leg is a hard failure, a real dispatch | answered: reset recorded and required per leg, the replay is over every selected case, a missing or partial leg is NOT_RUN or exit 1; a real dispatch is the post-merge step | OPEN: BO1 after merge |
| SR 12-27 20:44: counting read | not read at this head | OPEN: SR |

## New gap found in this sweep (not SR2's): `tools/ci/bench_stack_run.sh` is stale against the ledger target
After EXE-16 the bench stack has no `mock-case` service: the runner takes `--target-log` and `tools/ci/ledger_stack.sh runner <log>` supplies its target arguments, and the stack needs `bench-ledger.yml`, `bench-ops.yml`, `bench-gw1-ops.yml`, the `vellum` profile and the qualification step (see `bench-stack-suite.yml`). `bench_stack_run.sh`, `make bench-stack-run` and the non-`twice` paths of `bench-suites.yml` still pass `--bench-url http://mock-case:8091` and `--mock-case-log`, so a dispatch would end at the stack start. Nothing in the repository's tests starts the stack, so no test here can show it. The two ways to close it: (a) rebuild `bench_stack_run.sh` on `bench-stack-suite.yml`'s steps, or (b) drop it and make `bench-suites.yml` and the replay-twice legs call `bench-stack-suite.yml`. That is a design choice: OPEN: BO1 (parent) to choose, then a real-stack dispatch after merge; until then no replay-twice or `all` stack evidence exists and none is claimed.

## Decision check, 2026-12-28 (coordinator: legs call `bench-stack-suite.yml` if it can be called unedited)
It cannot, so I stopped without changing it. Read from `.github/workflows/bench-stack-suite.yml`: (1) `on:` is `workflow_dispatch` only, no `workflow_call`, so another workflow cannot call it; a dispatch from a job needs a token, and that workflow and this one read no secret; (2) `suite` accepts only `evil` or `full`, so `us`, `chaos` and `smoke` cannot be replayed; (3) it runs one leg once (generation, run, score), with a fixed generator seed (`20261020`), no input for a second leg, no reset between two legs and no pair record; (4) it requires `max_body_bytes`, `job_timeout_minutes` and `suite_bound_seconds` from the person who dispatches.
OPEN (exact missing inputs, owner: the owner of `bench-stack-suite.yml`, EXE-16 / IL, or BO1 through a change request): a `workflow_call` trigger, a `suite` choice that includes the suites to be replayed, and a pair mode (two legs, `make reset` before each, both run IDs, both outputs kept).
Correction to the earlier "stale against main" note: `tools/ci/bench_stack_run.sh`, `make bench-stack-run` and the non-`twice` path of `bench-suites.yml` are this PR's own additions (`git ls-tree origin/main` has no `bench_stack_run.sh`), so their `mock-case` references (`bench_stack_run.sh:40,57,69,72`) are this PR's to fix, not main's. Not changed in this push, because the coordinator asked that those paths not be touched; they stay unproven and unclaimed.

## Session 2026-12-28 · BEN-29 · BO1: the dead stack path removed (coordinator's order)
`tools/ci/bench_stack_run.sh` and every `mock-case` reference this PR added are gone. `make bench-stack-run` now calls `tools/ci/bench_stack_not_run.py`: it validates the suite, run ID and body limit as the script did (exit 2), and otherwise prints `NOT RUN: ... bench-stack-suite.yml has no pair mode ...` and exits 3. It starts nothing and writes no record, so `all_suites` and the Result step read NOT_RUN and never count a stack pair that did not run (`--twice` fails without `replay-twice.json`). The local replay-twice path and its refusal rules are unchanged.
Red `388e6a7f7` (tests only; local: 2 failures and 1 error; main's guards had not yet read this head, its CI was queued), green: this commit. Equivalent assertions: the refusals and body-limit tests are unchanged; the old "plan" tests (mode and output directory of a stack run) described a stack plan that no longer exists and are replaced by "every suite is NOT RUN with the reason, never 0, `g1` refused" and the ban on the retired service name in this PR's files. Nothing was weakened; the dropped plan assertions are named here.
OPEN, owner EXE-16 / IL: `workflow_call` on `bench-stack-suite.yml`, a `suite` choice wider than `evil` and `full`, a pair mode (two legs, `make reset` before each, both run IDs kept). Then a real stack pair, green and planted-red (A2323), after merge, with a body limit from the Founder.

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

# Session 2026-12-28 · BEN-29 · BO1: review sweep on noema#1918

Merged `origin/main` (EXE-16 replaced the mock-case log capture with `target_log` / `--target-log`; `replay_twice.py` and its test follow that, same contract, one commit, 24 tests pass).

| Finding (reviewer, date) | State at the current head | Resolution |
|---|---|---|
| SR2 12-27 09:55, 1 to 8 (subset diff, reset recorded, upload paths, stale run IDs, names, log capture, tests, `0 of 0`) | fixed; SR2 confirmed | red `2e5d55667` run 52027005846, green `36d60b272` run 52027351986 |
| SR2 12-27 17:45, new 2: a pair that is not evidence exits 0 | fixed, red first | red commit with `test_no_reset_is_never_evidence_even_when_the_replay_is_identical` now wanting `[1]`; green: `execute` returns 1 when the record refuses and the legs exited 0 |
| SR2 new 3: `evil-<mode>` suites replayed without their mode | fixed by refusal (exit 2), red first | `MODE_REFUSAL`; `Refusals` tests; run them through `bench-evil-modes.yml` |
| SR2 new 1, second half: the Result step reads `<suite>/suite-run.json` and prints "no readable record" for a good pair | fixed, red first | `bench_suites_result.py --twice` reads `replay-twice/replay-twice.json` (evidence true, run IDs `<id>-a`/`<id>-b`, selected > 0); the workflow passes `--twice` when `twice` is set; `TwiceRecord` tests and `test_a_replay_twice_dispatch_is_judged_on_the_pairs_own_record` |
| SR2 new 1, first half: the legs must run through the stack | OPEN, not fixed (see below) | none |
| SR2 condition 3: a stack-level pair, green, and the same with a planted fault (A2323) | OPEN: cannot exist before merge | after merge a dispatch (`bench-suites`, `twice: true`) needs a stack and a body limit (Founder) |
| SR2 non-blocking: job limit for two full legs | OPEN, not changed (`timeout-minutes: 60`); add a length input as in `bench-stack-suite.yml` | follow-up, BO1 |
| SR2 non-blocking: pinned `rows` refusal | exists (`test_replay_twice_execute.py:214`); `rows` joins `suites.json` with #1923 | none |
| Codex 12-27 (twice): clean legs, same commit and config, full results compared, missing or partial leg is a hard failure, a real dispatch | answered: reset recorded and required per leg, the replay is over every selected case, a missing or partial leg is NOT_RUN or exit 1; a real dispatch is the post-merge step | OPEN: BO1 after merge |
| SR 12-27 20:44: counting read | not read at this head | OPEN: SR |

## New gap found in this sweep (not SR2's): `tools/ci/bench_stack_run.sh` is stale against the ledger target
After EXE-16 the bench stack has no `mock-case` service: the runner takes `--target-log` and `tools/ci/ledger_stack.sh runner <log>` supplies its target arguments, and the stack needs `bench-ledger.yml`, `bench-ops.yml`, `bench-gw1-ops.yml`, the `vellum` profile and the qualification step (see `bench-stack-suite.yml`). `bench_stack_run.sh`, `make bench-stack-run` and the non-`twice` paths of `bench-suites.yml` still pass `--bench-url http://mock-case:8091` and `--mock-case-log`, so a dispatch would end at the stack start. Nothing in the repository's tests starts the stack, so no test here can show it. The two ways to close it: (a) rebuild `bench_stack_run.sh` on `bench-stack-suite.yml`'s steps, or (b) drop it and make `bench-suites.yml` and the replay-twice legs call `bench-stack-suite.yml`. That is a design choice: OPEN: BO1 (parent) to choose, then a real-stack dispatch after merge; until then no replay-twice or `all` stack evidence exists and none is claimed.

## Decision check, 2026-12-28 (coordinator: legs call `bench-stack-suite.yml` if it can be called unedited)
It cannot, so I stopped without changing it. Read from `.github/workflows/bench-stack-suite.yml`: (1) `on:` is `workflow_dispatch` only, no `workflow_call`, so another workflow cannot call it; a dispatch from a job needs a token, and that workflow and this one read no secret; (2) `suite` accepts only `evil` or `full`, so `us`, `chaos` and `smoke` cannot be replayed; (3) it runs one leg once (generation, run, score), with a fixed generator seed (`20261020`), no input for a second leg, no reset between two legs and no pair record; (4) it requires `max_body_bytes`, `job_timeout_minutes` and `suite_bound_seconds` from the person who dispatches.
OPEN (exact missing inputs, owner: the owner of `bench-stack-suite.yml`, EXE-16 / IL, or BO1 through a change request): a `workflow_call` trigger, a `suite` choice that includes the suites to be replayed, and a pair mode (two legs, `make reset` before each, both run IDs, both outputs kept).
Correction to the earlier "stale against main" note: `tools/ci/bench_stack_run.sh`, `make bench-stack-run` and the non-`twice` path of `bench-suites.yml` are this PR's own additions (`git ls-tree origin/main` has no `bench_stack_run.sh`), so their `mock-case` references (`bench_stack_run.sh:40,57,69,72`) are this PR's to fix, not main's. Not changed in this push, because the coordinator asked that those paths not be touched; they stay unproven and unclaimed.

## Session 2026-12-28 · BEN-29 · BO1: the dead stack path removed (coordinator's order)
`tools/ci/bench_stack_run.sh` and every `mock-case` reference this PR added are gone. `make bench-stack-run` now calls `tools/ci/bench_stack_not_run.py`: it validates the suite, run ID and body limit as the script did (exit 2), and otherwise prints `NOT RUN: ... bench-stack-suite.yml has no pair mode ...` and exits 3. It starts nothing and writes no record, so `all_suites` and the Result step read NOT_RUN and never count a stack pair that did not run (`--twice` fails without `replay-twice.json`). The local replay-twice path and its refusal rules are unchanged.
Red `388e6a7f7` (tests only; local: 2 failures and 1 error; main's guards had not yet read this head, its CI was queued), green: this commit. Equivalent assertions: the refusals and body-limit tests are unchanged; the old "plan" tests (mode and output directory of a stack run) described a stack plan that no longer exists and are replaced by "every suite is NOT RUN with the reason, never 0, `g1` refused" and the ban on the retired service name in this PR's files. Nothing was weakened; the dropped plan assertions are named here.
OPEN, owner EXE-16 / IL: `workflow_call` on `bench-stack-suite.yml`, a `suite` choice wider than `evil` and `full`, a pair mode (two legs, `make reset` before each, both run IDs kept). Then a real stack pair, green and planted-red (A2323), after merge, with a body limit from the Founder.

# Session 2026-12-28 · BEN-29, replay twice ([#1918](https://github.com/Noemai-org/noema/pull/1918)), Founder order

## Session summary
- What changed: the `twice` input of `bench-suites.yml` now says up front that its bench-stack legs are NOT RUN and that no pair from the dispatch is G3 evidence yet (SR2's suggestion at `dc55d89a7`). Red `test_the_replay_twice_input_says_up_front_that_its_stack_legs_are_not_run` pushed alone first.
- Why: a person reading the dispatch form must not take a pair from a dispatch for evidence.
- Risks, and how they are contained: `.github` text only, an input description; Tier 1, SR re-reads.
- Tests added (REQ-BEN-004, REQ-TST-005, A2323): the input-description test.
- Regression cases added: the same.
- Debt entries: none.
- Conflicts raised: none. The stack legs wait on `bench-stack-suite.yml` (workflow_call, a wider suite choice, a pair mode): owner EXE-16 / IL.

## Attack pass (hand mutants, applied to a copy and reverted)
| Mutant | Result |
|---|---|
| a pair that is not evidence accepted (`judge_pair`) | caught |
| another pair's run IDs accepted | caught |
| a pair that selected no scenario accepted | caught |
| an unreadable pair record is no problem | caught |
| `g1` replayed instead of refused | caught |
| an `evil-<mode>` suite replayed instead of refused | caught |
| a non-evidence pair exits 0 | caught |
| the pair's own run IDs not compared with `<id>-a`, `<id>-b` | caught |
- Also tried: `rows` and `all` refused before anything runs (pinned in `test_replay_twice_execute`); a stale `replay-twice.json` from an earlier run (run IDs are compared, so it is another pair's).
- Not tried, and not claimed: any leg on a real stack; a clock skew between legs (the legs carry their own run IDs, not times).
- Still NOT RUN: the stack legs and the stack-level red and green (A2323). Owner EXE-16 / IL, with a body limit, job length and suite timeout from the Founder.

## Pre-work for the next agent
- Exact next step: after `bench-stack-suite.yml` gains a pair mode, wire the legs to it and add the stack-level red (a planted fault) and green.
- Do not touch: the refusals, the pair judge.

## Findings table at the current head, read 2026-12-28 18:2xZ ([#1918](https://github.com/Noemai-org/noema/pull/1918))
Source: every review, inline comment and issue comment on the PR (Codex x4 reviews, SR2, IO, BO1). No inline comments exist. Check runs at `cbd8d1ec3`: 4 skipped, 21 or more queued, none completed (runner queue saturated; no green claim).
| Finding | Source | State |
|---|---|---|
| Result step could not see the pair | SR2 1 | fixed |
| Non-evidence pair exits 0 | SR2 2 | fixed |
| evil-mode refused | SR2 3 | fixed |
| Stack legs and stack-level red/green | SR2 4, Codex | declared open: EXE-16 / IL pair mode; stays NOT RUN |
| Say NOT RUN up front on the twice input | SR2 | fixed `2c7cb967c` |
| rows refusal test, .PHONY conflict | SR2 | rows test exists; conflict resolved in [#1923](https://github.com/Noemai-org/noema/pull/1923)
No finding I had not already held. Replies posted as one issue comment naming each.
