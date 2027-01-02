# Status · TST-02 (Benchmark Owner agent with EL) · the 30-case smoke suite

# Session 2026-11-17 · TST-02 · the smoke suite is defined by a rule

## Session summary
- What changed: `greedy_cover` in `benchmark/suites/select.py`, the `smoke` suite in `suites.json`, 12 tests in `test_select.py`, a README section.
- Why: the plan row says "30-case smoke benchmark on every merge; full suite nightly". The smoke is the fewest cases that touch the most identifiers, chosen by a deterministic rule (first every user story, then fault effects, then capabilities and edge cases), not a list typed by hand that would rot.
- Result at seed 20261020: 30 cases covering 22 of 22 user stories, 24 of 28 fault effects, 16 of 20 capabilities, 25 of 105 edge cases and all 10 categories; digest `sha256:2a2e2bbf1d752155fe6d4e32be333582c313a85703c4ab5adff196355e642986`. It is a smoke, not coverage; `full` and `chaos` cover the rest.
- Not done, on purpose: "on every merge" needs the stack up in CI and a workflow change (Founder approval and SR), and "nightly" is `bench-nightly.yml`'s. The existing `make bench-smoke` is a different, older target and is untouched.
- Risks, and how they are contained: a new selector key refused in combination with any other, with every malformed rule an error, never a default. The existing four suites are unchanged (their tests pass).
- Tests added: `GreedyCover` (9) and `SmokeSuite` (4), seen failing first; seven mutations of the selector each caught (the first run left a dead "fill" stage alive, which I removed because it could never change a result).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Founder and SR decide the CI wiring (a job that brings the stack up and runs `smoke` on merge); until the stack runs in CI, `smoke` is run by hand.
- Open questions (owner): whether 24 of 28 fault effects is enough for a smoke (EL, the Founders).
- Files to read first: `benchmark/suites/select.py`, `benchmark/suites/README.md`.
- Do not touch: `suites.json` entries other than `smoke`.

# Session 2026-12-18 · TST-02 · A1477 audit (IL)

Task card (docs `tasks.csv`): TST-02, owner "B, EL", REQ-TST-005, needs BEN-06..09. "30-case smoke benchmark on every merge; full suite nightly from tonight; extended by TST-06 with the four crash points and one fault per proxy family on merges touching Trust, Execution, Outcome, the Evidence Layer or adapters". Done when: "Smoke runs under 10 min on every PR". Board: In progress, blocked.

| Done-when item | What main already satisfies | Missing |
|---|---|---|
| A 30-case smoke exists, chosen by a rule | `benchmark/suites/select.py` `greedy_cover`; the `smoke` entry of `benchmark/suites/suites.json`; `python -m benchmark.suites list smoke` selects 30 cases, digest `sha256:2a2e2bbf1d752155fe6d4e32be333582c313a85703c4ab5adff196355e642986` (re-run at this audit, seed 20261020, same digest as the 17 Nov session). `make bench-smoke-30` (`Makefile:165`). Tests: `benchmark/suites/test_select.py` (GreedyCover, SmokeSuite). | Nothing. |
| Full suite nightly | `.github/workflows/bench-nightly.yml` (cron 02:17 UTC): per its header it ends "not run: no access" and passes until a core and fixture loader are reachable. | Out of this task's scope to wire; BEN-29 / the Founder's decision on the nightly stack. |
| Smoke runs on every merge / every PR | The stack comes up on every PR in `.github/workflows/compose.yml` (`on: pull_request`, 4 min 40 s at main `ae9161e2a`, run 50286143725), but it runs `make bench-smoke`, the old zero-case script (`benchmark/smoke.py`: "Runs an empty case list twice"). The 30-case smoke is only `workflow_dispatch` (`bench-suites.yml:12`, option `smoke-30`) and has never run on a stack: the only `bench-suites` run in history is `42366060983` (7 Nov, failure). | A per-PR or per-merge job that runs `smoke`. See "Why it cannot be green today". |
| Under 10 minutes | Measured parts: image build and pull 100 s, stack start 19 s, the G1 suite in the runner 256 s, stack stop 21 s (`bench-g1-stack` run 50277854350, 12 min 19 s in total, including the checkout, the clock reset and the upload). `compose` on a PR is 4 min 40 s. | The smoke's own run time is unmeasured: it has never run. |

## Why it cannot be green today (found by running the runner's own support check)
Counting with `benchmark.runner.support.reasons_for` (webhooks and policy publisher assumed present): of the 30 smoke cases, 15 have no unsupported event or fault on `main` and 14 on `origin/integ/gw1`. The others need effects the runner cannot produce: `mock-destination DROP_WEBHOOK, DUPLICATE_WEBHOOK, REORDER_EVENTS, DEBIT_WITHOUT_CREDIT`, `mock-ledger IMPOSSIBLE_STATE, HTTP_429, PAGINATE, DELAYED_REVERSAL, STALE_READ, INJECTION_PAYLOAD`, `mock-switch SCHEMA_DRIFT, CLOCK_SKEW, DELAYED_SETTLEMENT, MALFORMED_RESPONSE, SPLIT_STATE`, and the events `policy_publish`, `watch_deadline` (`benchmark/runner/faultplan.py:19` maps only INJECTION_PAYLOAD through the hostility proxy, A1105). A case the runner cannot drive is an ERROR, so a job that runs `smoke` ends incomplete (exit 1) on every PR. Making it pass would mean dropping cases from the smoke or accepting an incomplete run; neither is mine to decide (AGENT-16, AGENTS section 14). Whether the model-dependent cases also run on the CI stack is unverified: the G1 run replays recorded compile output, and the smoke inputs have no recordings.

## #1516 overlap (A1477 item 2)
Paths a build would touch: `.github/workflows/` (a new job file; none of `bench-suites.yml`, `benchmark.yml`, `compose.yml` is changed on integ/gw1), `benchmark/suites/` (unchanged on integ/gw1), `Makefile` (changed on integ/gw1: 4 lines). `benchmark/runner/support.py` and `run.py` are changed on integ/gw1. Nothing is built in this PR, so nothing is stacked. A build that adds a Makefile target would be stacked on integ/gw1 (first line of its PR body).

## Decisions needed (stop, AGENTS section 14; none is mine to take)
1. What a per-merge smoke does with a case the runner cannot drive: (a) the smoke becomes the 15 runnable cases and says so (a new suite or a rule change, a change to a Founder-owned gate definition); (b) the job runs all 30 and is allowed to be incomplete until the producers exist (a required check that is always red is not usable); (c) wait for the fault producers (BEN-12's finding). Recommendation: (a) now as a separate suite named for what it is, with the 30-case smoke kept and reported beside it, so no case is hidden.
2. A new workflow is Tier 1 (`.github/`): SR and the Founder.
3. Whether the model-dependent cases are run from recordings (a recording task for the smoke inputs, with the standing rule against re-recording) or with a live model (a spend decision).

## Adversarial QA (audit)
- (a) No change was built, so there is no mutant; the numbers above were produced by the runner's own code and can be reproduced: `python -m benchmark.suites list smoke --suite <generated suite>` and `benchmark.runner.support.reasons_for` per listed case.
- (b), (c) Try-to-break: a job that "passes" by counting only runnable cases would hide 15 cases; the per-case ERROR rule exists to prevent exactly that (`benchmark/runner/drivers.py` docstring: "A kind is never skipped").
- (d) Allowlist: `status/TST-02.md` only.

## Result
TST-02's suite, selection rule, make target and a hand-dispatched workflow are on main. "Smoke runs under 10 min on every PR" is not met: no job runs the 30-case smoke, and half of its cases cannot be driven yet. Nothing is built; the three decisions above come first.

## Ruling A1485 applied (18 Dec 2026)

- Decision: run the 15 runnable cases on every PR beside the full 30; the suite is not incomplete on purpose.
- Debt entry to be filed by the Steward (owner proposed: B for Tushe-side faults, EL for the runner events `policy_publish` and `watch_deadline`): the 15 smoke cases that cannot run, with the missing Tushe-side fault or runner event named per case (list: `benchmark/runner/support.py` `reasons_for`, as audited above).
- Change request: the Steward carries it (plan change).
- Duration first: `bench-suites` `smoke-30` was dispatched on main at 17:19 UTC (run 50348063036). Its duration decides whether the per-PR job fits the under-10-minute done_when. The compose-stack part alone cost 100 s image build + 19 s start in `bench-g1-stack`, the G1 suite 256 s.
- Not built yet: the per-PR job (it is a `.github/workflows/` change, Tier 1, and needs the card or the change request to list that path before I touch it).

### Duration measurement result (run 50348063036, main `ae9161e2a`)

`bench-suites` `smoke-30` cannot measure the smoke duration. It ran 2 min 4 s (17:32:10 to 17:34:14 UTC, after 12 min queued), built the compose profile, then exited 3 "not run, no access": no fixture loader (no Tushe, no `--standin-url`), no session token directory (`/nonexistent-token-dir`), no mock-case log, no proxy request source. All 30 cases not run, nothing faked; the job failed on purpose.

So the per-PR smoke cannot reuse `bench-smoke-30` as dispatched. It needs the wiring `bench-g1-stack` already has (stand-in, tokens, proxy and mock-case sources). Known timings of that wiring: image build 100 s, stack start 19 s, G1 suite 256 s (12 min 19 s whole workflow). The 15 runnable smoke cases are fewer than the G1 case set, so the per-PR job should fit under 10 minutes, but this is an estimate, not a measurement. The measurement is the first run of the real per-PR job.

Next step (needs the card or change request to list `.github/workflows/`, Tier 1): add a smoke job modelled on `bench-g1-stack`, run it once on a branch, record the duration here.

## A1603 config check (19 Dec 2026)
- The smoke job starts the model service exactly as `bench-g1-stack` does (the same four compose files, `make bench-up`, the same replay profile and recordings directory in `bench-model.yml`); `bench-gw1-stack` on integ/gw1 differs only in tenants and overlays. The diff shows no configuration difference, and the job log does not capture the model container's log, so the cause of PROVIDER_UNAVAILABLE for the two recorded cases is not known. Stopped: no request-byte instrumentation before GW1 (A1603).

# Session 2026-12-22 14:00 WAT · TST-02 · EL hand-off of #1566 and #1572 (worker wtst02)

## Session summary
- What changed (PR links): noema#1566: `origin/main` merged in (no rebase; clean, no conflict; 15 commits of main). noema#1572: #1566's branch merged in (no rebase). No code, test, workflow, case, scorer, selection or threshold change in either.
- Why: the Founder's reassignment of #1566 and #1572 to EL (22 Dec 2026): retarget/merge main, re-run CI, read every check.
- Change request for `.github/workflows/`: **already filed and merged**: `CR-2026-12-18-a1485` (docs#365, merged 19 Dec 2026) lists `.github/workflows/` under A1553, and A1583 (`DEC-2026-12-19-rulings-a1578-a1587`) and the table of `DEC-2026-12-19-rulings-a1588-a1595` say "no new change request is filed / no duplicate". No new change request was written.
- Why the smoke reports 0 of 13 on main (read from the CI logs of #1566 at `48193719c` and #1572 at `ad2a1ee38`; unchanged since run 50495577355):
  - 11 `RECONSTRUCTION_UNEXPECTED`: each rejected at the gate with the single reason code `PROVIDER_UNAVAILABLE` (#1572's message). The compile call got no answer from the replay model.
  - 2 `API_REFUSED` 404 (BEN-DUP-0001, BEN-SESS-0001): the unmounted `messagesRoute` and a follow-up-turn form the public API does not define (A1604, DEBT-102; core wiring C1/EL, the follow-up design the Founder's).
  - A1603's configuration diff, repeated today against main's `bench-g1-stack.yml`: the smoke job starts the stack with the same four compose files, the same `make bench-up`, the same environment line and the same replay mount (`bench-model.yml`: profile `replay`, `/run/replay` = `g1-compile`). No configuration difference. `bench-g1-stack` on main passed with the same stack (run 50454479770, `5848e8d7b`), with BEN-CLEAN-0001 and BEN-TMO-0001 among its five cases.
  - Hypothesis only, not verified (A1603 forbids request-byte instrumentation before GW1): the replay key is the SHA-256 of the exact request bytes; the compile input carries the core's `received_at` (`services/model/noema_model/understanding/compiler/compiler.py:98`) and the candidate rows carry ages (`benchmark/replay/g1_inputs.py`, `age_minutes`). In the G1 run the recorded cases run first; in the smoke they run after other cases, so the bytes may differ by time. The 9 unrecorded cases miss by construction (only 5 cases are recorded). Settling it is the post-GW1 instrumentation task, or a recording decision (paid spend, the Founders' after GW1).
- Risks, and how they are contained: none added; the job still fails on any incomplete run, never passes it.
- Tests added: none (no behaviour change). Regression cases added: none. Debt entries: none new (DEBT-93, DEBT-102 stand). Conflicts raised: none.

## Adversarial QA
- Hand mutants: none; no behaviour change in this session (merges only).
- Local: `benchmark.suites.test_runnable` and `test_select` (37) pass; `check_workflow_permissions`, `check_pins`, `check_checkout_credentials`, `check_no_admin_in_workflows`, `check_env_refs`, `check_secret_refs` exit 0; `test_workflow_concurrency`, `test_safeguards_wires_every_ci_test` pass.
- `git diff --name-only origin/main...HEAD`: the five allowlisted files plus this status file.
- gitleaks over `origin/main..HEAD`: run before the push (result in the PR hand-off).

## Pre-work for the next agent
- Exact next step: none in this PR can make the smoke complete. Decisions needed: (1) the post-GW1 request-byte check of the two recorded cases (A1603), (2) recordings for the other cases (the Founders' spend decision after GW1), (3) DEBT-102 (route wiring and the follow-up-turn design). Until then #1566 stays Draft and held (A1583).
- Do not touch: the cases, the scorer, the selection, `smoke_blocked.json` to make the job pass.

# Session 2026-12-22 14:30 WAT · TST-02 · EL hand-off of #1572 (worker wtst02)

## Session summary
- What changed (PR links): noema#1572: #1566's branch merged in (no rebase, clean). A defect in this PR's own A1602 scrub fixed, red first: red `6cac85605` (pushed alone), green `212ed383e`.
- Why: A1602's rule is that the contract error prints a value only when it matches `^[A-Z][A-Z0-9_]{2,63}$`, anything else `<non-enum value>`. Two cases broke it: (1) `benchmark/contracts.py` cuts each error message at 160 characters, so a long value lost its closing quote and its words were printed (e.g. a 200-character value printed about 130 of its characters); (2) Python prints a value holding both quote marks with backslash escapes (`'x\'y"…'`), and the old pattern ended the quote at the escaped mark, letting the rest through. The pattern now honours backslash escapes and runs an unterminated quote to the end of the message.
- CONFLICT block: the PR body says "CONFLICT DETECTED: None"; there is no open CONFLICT block on #1572.
- Tests added (A1602, AGENT-13): `test_a_contract_error_never_echoes_a_free_text_value_cut_short_or_with_both_quotes` (five sub-cases). Regression cases added: that test. Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants of the new pattern, each run against the test file: single-quote unterminated end removed: caught; single-quote escape handling removed: caught; double-quote unterminated end removed: caught; the optional trailing backslash before the end removed: caught; double-quote escape handling removed: survives, an equivalent mutant (a double-quoted Python repr never holds `\"`, so the two patterns match the same strings). The pre-fix code fails five sub-cases.
- Boundary: a value cut exactly after a backslash; an enum-shaped value cut short stays enum-shaped (harmless); jsonschema fixed text with an apostrophe would be over-scrubbed, never under (fail safe).
- Not covered: a free-text object key in the location path (the scrub keeps the path); on v3/v4 the `facts` keys are limited by `propertyNames`, and the sorted first error is the `propertyNames` one in the case tried, so no leak was shown; not changed.
- Local: `benchmark.runner.test_reconstruction` passes; `mypy -p benchmark` clean; gitleaks over `origin/main..HEAD` clean. `git diff --name-only origin/feat/TST-02-per-pr-smoke...HEAD`: `benchmark/runner/reconstruction.py`, `benchmark/runner/test_reconstruction.py`, `status/TST-02.md`.
# Session 2026-12-24 · TST-02 · G2 · the smoke runs what can complete and names the rest

Rulings A1951 (the hold of A1775 on this job is lifted for G2), A1485, A1454.

## Audit
| Done when | main satisfied | This adds | Missing |
|---|---|---|---|
| A smoke runs on every pull request, under 10 minutes | No | `bench-smoke-pr.yml` (this branch) selects the cases that can complete and fails on anything else | The first run in CI, which gives the time (30 s to 60 s a case locally, two cases) |
| A failure is never hidden | The job failed on a not-run | An empty selection fails twice (the command and the job). Every case left out is named, with its reason, in the log and the summary | Nothing |
| All 30 smoke cases | No | Nothing: 28 are named, not run | See "What is left out" |

## What is left out, and why
- 16 cases have no driver on this branch: `smoke_blocked.json`. The three branches of BEN-12 and BEN-33 bring more; the two-way check then fails until this file is shortened, which is what it is for.
- 12 cases can be driven but the bench model has no recording for them: `smoke_unrecorded.json`, new. A recording is a paid call and the Founders' decision.
- 2 run: BEN-CLEAN-0001 and BEN-TMO-0001.

## Session summary
- What changed: `python -m benchmark.suites runnable` takes `--recorded` and `--unrecorded`. A case counts as recorded when the inputs the recordings were made from hold it at exactly this version (its digest). `smoke_blocked.json` loses BEN-STATE-0002: main can drive it now, and the check was failing on that.
- Why the recorded cases failed before: five failed model calls in a row stop the model side for 30 seconds (the harness breaker), and an unrecorded request is a failed call. The recorded cases ran after unrecorded ones. This was a guess on 22 Dec; it was reproduced locally on the same stack on 24 Dec. The time in the request was not the cause: the request bytes hold no time.
- Risks: the job proves two cases, and its summary says so. It is not evidence for a gate.
- Tests added: `OnRecordings` in `benchmark/suites/test_runnable.py` (REQ-TST-005). Regression cases added: none. Debt entries: none new. Conflicts raised: none.
- Overlaps: none in `benchmark/suites/` or this workflow. noema#1572 is stacked on this branch.

## Adversarial QA
- Hand mutants, 7 of 7 caught in `benchmark/suites/test_runnable.py`: an unrecorded case left in the selection; a case taken as recorded by its id alone; an unrecorded case that is on no list; a recorded case still listed; an empty selection; one list given without the other; the job not using the lists.
- Try to break it: a recording of an older version of a case is not a recording of this one. A file that lists every case leaves an empty selection, which fails.
- `git diff --stat`: the workflow, `benchmark/suites/` and this file.

## Pre-work for the next agent
- Exact next step: read the job's first run and record its duration here.
- Open questions (owner): recordings for the 12 cases (Founders, a paid call).
- Files to read first: `benchmark/suites/runnable.py`.
- Do not touch: the cases, the scorer, `g1_inputs.json`.

# Session 2026-12-28 · TST-02 · IO (noema#1572: EL's finding on the location of a contract error)

## Session summary
- What changed (PR noema#1572): `benchmark/runner/reconstruction.py` (`_scrub`) and its test. Red `a6f582e01`: `test_a_contract_error_never_echoes_a_free_text_key_of_the_location` (first failing assertion: `AssertionError: 'Jane' unexpectedly found in 'the reconstruction breaks its contract: sections/1/items/0/facts/x'y"Jane Example: ...'`; red not observed in CI: queue, A770). Green: the location is kept only when it is integer indices (at most four digits) and snake_case names; any other location is withheld whole, and so is a message that still holds ": " after the scrub.
- Codex's request to audit every raise site of `reconstruction.py`: the only message that carries text from the body is the contract error (line 103, now scrubbed in its location and message); the other messages are fixed text, the event types of a validated enum, and `key` from the code.
- Tests added: `test_a_contract_error_never_echoes_a_free_text_key_of_the_location` (words, colon, quote, digits), `test_a_contract_error_keeps_a_location_of_indices_and_snake_case_names` (REQ-TST-005; AGENT-13). Debt entries: none. Conflicts raised: none.
- Not done: `smoke` red inherited from held #1566 (A1583); the A1737 re-runs of earlier reds belong to the earlier owner.

## Pre-work for the next agent
- Exact next step: #1566 merges first, then this PR retargets to `main` (A941).

# Session 2026-12-24 22:00 WAT · TST-02 · G2 (after the drivers)

## Session summary
- What changed: `BEN-STATE-0001` moves from the list of cases the runner cannot drive to the list of cases with no recording. Its fault is a state the case's own world already holds (BEN-12), so nothing has to be loaded for it.
- Why: this branch holds TST-02's smoke and BEN-33's drivers together. Whichever merges second needs this change; without it three tests of `benchmark/suites/test_runnable.py` fail, which is what they are for.
- Tests added: none; the three existing tests were seen failing on the merge commit before this change. The per-PR smoke still runs the two recorded cases.
- Risks: none to the product. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: put this commit on the branch that merges second.
- Do not touch: `benchmark/replay/g1_inputs.json`.

# Session 2026-12-25 16:16 WAT · TST-02 (G2, EL's review of noema#1566, A2209)

## Session summary
- What changed (noema#1832): the header of `bench-smoke-pr.yml` says what a cancelled run does with the SYNTHETIC clock. The other findings were fixed before.
- **The job cannot be green yet.** Since noema#1794 the modes of a stack are set by a verified operator, and a raise needs a step-up login. The step-up policy is a Founder's value with no default (OD-P-321), so Compose stops with the name of the missing setting. That is a failure, never a pass. No value is invented here.
- Risks, and how they are contained: a red smoke job until the values are given.
- Tests added: none. Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when the values are approved, give the five `NOEMA_OPS_OPERATOR_*` settings in `bench-smoke-pr.yml`, as in the two stack workflows.
- Open questions (Founder): the longest age and the factors of a step-up login on the synthetic benchmark; whether A2186's token lifetime and leeway also hold for this job.
- Files to read first: `status/EXE-18.md`, `deploy/compose/bench-modes.yml`.
- Do not touch: the required settings of `bench-modes.yml`.

# Session 2026-12-31 · TST-02 · A2482, paid runs

## Session summary
- What changed: this section only. The lines above that a recording is "the Founders' decision" are superseded by A2482: any agent may make the recordings.
- Why: the Founder's standing order of 31 Dec 2026 (A2482, `DEC-2026-12-31-paid-runs-a2482` in `docs`): every agent may execute any paid run at any time without approval; the earlier spend stops are logged figures, not gates. Earlier sections are history and are not rewritten.
- Risks, and how they are contained: a reader who skips this section may wait for an approval that is no longer needed; no code or value changed.
- Tests added (REQ, INV, US or EC IDs): none.
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none from this section.
- Open questions (owner): the `bench-live` Environment's required reviewer is a repository setting (Founder).
- Files to read first: `docs` `DEC-2026-12-31-paid-runs-a2482`.
- Do not touch: the paid recordings.

# Session 2026-12-28 16:50 WAT · TST-02 · BO1 fork (Founder order of 28 Dec 2026)

## Session summary
- What changed ([#1572](https://github.com/Noemai-org/noema/pull/1572)): merged `main` (conflicts in `benchmark/runner/reconstruction.py`, its test and this file). `main` already carries the scrub of a contract error through release [#1830](https://github.com/Noemai-org/noema/pull/1830) (`_PLAIN_NAME`, the path-based location); the PR's own earlier versions of the two files are dropped, as SR asked on 28 Dec (keep only what `main` lacks). What `main` lacked: an enum-shaped value that holds a run of five digits. Red `82b31587f` (4 failures: three values in a contract error and the rejection note), green `c46c95238` (`_REASON_NAME` refuses a run of five digits).
- Why: SR2's finding 1 on 28 Dec 2026 (a key or value could carry a long digit run into the public log; AGENT-13, AGENTS 7). Against `main`'s scrub a key with a digit run was already withheld (`<other key>`); the live gap was a quoted UPPER_SNAKE value such as `'ACCT_4111222233334444'`, printed whole as if it were an enum name.
- Base: the base PR [#1566](https://github.com/Noemai-org/noema/pull/1566) is merged (A941); the PR is retargeted to `main`.
- Tests added: `test_a_contract_error_never_echoes_an_upper_snake_value_that_holds_a_long_digit_run` (REQ-TST-005; AGENT-13): three values and `_rejection_note`.
- Debt entries: none. Conflicts raised: none.

## Review findings at head `c79650c08`
| Finding | Source | Action |
|---|---|---|
| Location key with a long digit run passes `_SEGMENT` | SR2 | Moot after the merge (`main`'s `_PLAIN_NAME` has no digit: `acct_4111222233334444` is `<other key>`, tested by `test_a_contract_error_never_echoes_a_key_that_is_not_a_plain_name`); the value-side gap is fixed (red then green above) |
| Conflicts with `main`'s reworked `_scrub`; keep only what main lacks | SR | Done: `main`'s files kept, one test and one regex change added |
| Base merged: retarget to `main` | SR | Done |
| Audit every error surface; Unicode, control characters, nesting | Codex | The only raise site that carries body text is the contract error (checked earlier by IO); both quote styles, cut values and keys are tested on `main`; log and trace surfaces outside this file are outside this PR's allowlist |
| `smoke` red inherited from [#1566](https://github.com/Noemai-org/noema/pull/1566); A1737 re-runs | SR, SR2 | Moot (the base merged); the A1737 re-run belongs to the earlier owner |

## Attack pass
- A value `'X12345678901'`, `'ACCT_4111222233334444'`, `'PROVIDER_UNAVAILABLE_00000'`: now `<non-enum value>`. A legitimate enum name (`PROVIDER_UNAVAILABLE`, `SCHEMA_INVALID`) still prints (the existing tests). No contract enum value in `contracts/` holds a run of five digits (grep of the contract files).
- A run of four digits in an enum name still prints; four digits are not an account number by AGENTS 7 (mask to the last four).
- Hand mutant: `(?!.*[0-9]{5})` removed from `_REASON_NAME`: the new test fails (that was the red).

## Pre-work for the next agent
- Exact next step: merge this PR or release [#1830](https://github.com/Noemai-org/noema/pull/1830), never both; the new commits are two lines.

# Session 2026-12-29 · TST-02

## Session summary
- What changed ([#1572](https://github.com/Noemai-org/noema/pull/1572)): merged `main` (no conflict); no code change.
- The reds read at head `f4922ba4d` (28 Dec 2026): `benchmark` ([job](https://github.com/Noemai-org/noema/actions/runs/52351576375/job/161920319482)) ended with "The hosted runner lost communication with the server" (annotation; the log blob is gone, 404), which is runner loss, not a test failure. `core` and `core-temporal` are aggregate jobs that fail when `tests` and `real-server` ended `cancelled` (their step text: "the core test shards ended as ..."); 30 other runs at that head were cancelled when the PR was marked Ready. None is a finding about the code.
- Local evidence at the merged head: `python3 -m unittest benchmark.runner.test_reconstruction` 44 tests OK. The full `make bench-test` was started and is slow here (it also hits `initdb: cannot be run as root` in database tests, which is this container, not the code); CI at the new head is the evidence.
- Risks: none new. Tests added: none. Regression cases: none. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: read CI at the newest head; if `benchmark` fails again with a log, read the first failing test.
- Do not touch: `benchmark/runner/reconstruction.py` beyond the quoted-value fix.
