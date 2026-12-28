# BEN-35 · the matrix rows that named no case

# Session 2026-12-26 · BEN-35 · BO1 fork (A2295)

## Audit (AGENTS 3a, 3b), at `origin/main` f2bb86cd5
| Matrix rows (`benchmark/matrix/governed_writes.v1.json`) | `main` | Missing |
|---|---|---|
| 70 rows | 19 name a case (governed-v1, 0921 to 0926 and so on) | 51 named none |
| generator-shaped (39 of the 51; SR2 corrected the earlier "45") | none | 42 cases in `rows-v1` (APPROVAL_PACKET-05 has four variants) |
| CRASH_DBFAIL-P1..P8, CONFORMANCE-01..03, THIRD_PARTY_AGENT-01 (12) | none | not generator-shaped: Go crash tests (TST-05), connector conformance, third-party agent |
Overlap: no open PR touches `lib_rows.py`, `generate.py`'s new function or the matrix JSON; PR #1909 edits only `stories_s1_s44.v1.json` and the README tail (stacking not needed; a README merge may conflict, resolved by merging main).

## Session summary
- What changed: `benchmark/generator/lib_rows.py` (new, 42 cases for 39 rows), `generate_rows`/`ROWS_VERSION 1.5.5`/`rows` command, the matrix `cases` lists, `test_rows_cases.py` (9 tests), and two existing tests made precise: the governed-suite mapping test now counts the rows governed-v1 maps (it asserted "every other row stays uncovered"), and the matrix test builds its own uncovered row. No assertion was weakened.
- Why: REQ-TST-012, BEN-35 "cases committed red".
- Risks: no driver runs these (ERROR in the runner, never a pass). No pinned suite changes: generated-v1, governed-v1, refusal-v1, gw1-v1 and gw1-v2 bytes are asserted unchanged by id disjointness and their own tests.
- Tests added (REQ-TST-012, INV-05, INV-31 to INV-38): red `0c963688d`; hand mutants killed: resend ALLOW, a prohibited row naming a non-prohibited capability, a matrix link to a missing case.
- Debt: PROHIB-02 names no capability (no pack lists resend). Not added to `benchmark/suites/suites.json`.

## Pre-work for the next agent
- Exact next step: a driver for the `governed_*` events; add `rows` to `suites.json` and the dispatch workflows once drivers exist.
- Do not touch: held-out and oracle material, gw1-v1.

# Session 2026-12-26 · BEN-35 · BO1 fork: rows-v1 registered and dispatchable (coordinator's order)
- What changed: `rows` in `benchmark/suites/suites.json` (select all, min_cases 39), make target `bench-rows` (its own `generator rows` command, then `suites run rows`), `rows` option in `bench-suites.yml` (workflow_dispatch only, no push, schedule or pull_request trigger), `test_select.py` suite-name set, `test_rows_suite.py` (5 tests; red `3ef796c13`: 4 failed).
- Kind of change for SR: `.github/` (a dispatch option and two comment lines) and Makefile wiring, no logic.
- Overlap: #1912 and #1918 also edit `bench-suites.yml` or the Makefile; this is one small last commit, and I merge their branches in when they move (no rebase).
- Limit: `suites run` scores every suite with `packs/fintech_v1.json`; rows cases on acct and gwsyn are scored against it, which only matters once a driver exists (each case is an ERROR today).

# Session 2026-12-26 · BEN-35 · BO1 fork: SR2 on #1923, an executor that does nothing must fail (A2323)

## Audit: SR2 finding -> fix -> evidence
| SR2 finding | Fix | Evidence |
|---|---|---|
| 1 hold rows forbade `any_write`; INDEPENDENCE-03 omitted the partial reversal | FINALITY-05, STALE_CONTRA-01/03 expect the HOLD write; INDEPENDENCE-03 expects REV + HOLD | `PINNED` in `test_rows_cases.py` |
| 2 28 of 39 passed by a system doing nothing | every case requires an effect or Record events only its handling leaves (`required_events` in `lib_rows.py`) | `test_rows_inert.py`: red commit `c72477008` (28 of 39 handled), green in the next commit (0 of 42) |
| 3 ends not the rows' (freeze, verify, refusal, notify, explain) | `BY_DISPOSITION`/`BY_KEY` add CONTRADICTION_FREEZE_SET, REVALIDATION_*, CONFIRMATION_*, CALLBACK_*, EXPLANATION_RENDERED, VERIFICATION_READ, INVESTIGATION_STATE_CHANGED | pinned |
| 4 empty fixtures; `governed=True` never asserted | fin cases hold the one transaction the driver loads; acct cases name `contact.SUBJECT`; test asserts exactly 5 cases can run with every control and the other 37 stay ERROR | `test_only_five_cases_can_run...`, `test_every_case_holds_the_world_it_names` |
| 5 expectations unpinned | `PINNED`: row, disposition, alternatives, writes, events per case | `test_each_case_is_pinned...` |
| 6 counts, duplicates, MULTIPACK-01 sends no fin request, APPROVAL_PACKET-05 one variant | 39 rows (not 45), 42 cases; four APPROVAL_PACKET-05 cases; MULTIPACK events added; shape-uniqueness test | `test_no_two_cases_have_the_same_shape` |
| 7 tautology at `test_governed_cases.py:283` | asserts the uncovered rows are exactly CONFORMANCE, CRASH_DBFAIL, THIRD_PARTY_AGENT and counts rows from their case ids | `test_governed_cases` |
| 8 (non-blocking) fintech-only scoring | unchanged, recorded as a limit | - |

## Not proved, said plainly
- A real-stack run of a do-nothing executor is not possible for 37 of 42 cases: the driver does not drive their `governed_*`/`fault.*` events (needs #1920/#1588), so they are ERROR (NOT_EVALUATED), never a pass. The inert proof is by the real judge over the real generated cases. The five that can run need the GW1 stack.
- The expected Record events are the events the PERD §32.2 names for each handling; none has been observed from a running target.
- Unobserved red (A770): `0c963688d` has no CI run.

# Session 2026-12-27 · BEN-35 · BO1 fork: coverage totals from executed result IDs (Codex on #1923, A2323)
| Codex ask | Fix | Evidence |
|---|---|---|
| coverage derived from executed result IDs | `benchmark/matrix/executed.py` (`read_results`, `coverage`, CLI exit 0/1/2/3) | `test_executed_coverage.py` Derivation and Guard classes |
| unexecutable rows stay NOT RUN/ERROR | ERROR result is not executed; a named case with no result makes the row NOT_RUN; no result at all exits 3 | same |
| guard fails on open row or skipped test | `skipped_tests` finds decorators and calls in the syntax tree over `guarded_test_files` | `SkippedTests` |
| must prove it can fail (A2323) | six plants in `plants.py`, each run in a child process and each must turn the suite red | `EachPlantTurnsTheSuiteRed`; red commit `eeb6048a2`; CI plant marker `.plant/claimed-covered` run linked in the PR comment |
| Makefile/workflow overlap with #1912 and #1918 | merged both branches (Makefile `.PHONY` kept `bench-rows` and `bench-replay-twice`); no rebase | merge `64cb64502` |
Not done: no real-stack run (37 rows-v1 cases need the #1588 driver); `executed` is not yet wired into a workflow (the dispatch has no results of a rows run to read until a driver exists). `test_all_suites.py` holds one `skipUnless(make)` and is outside the guarded list, said in `executed.guarded_test_files`.

# Session 2026-12-28 · BEN-35 · review sweep on noema#1923 (BO1)

Merged main. Red commit `1026abf97` (alone: six failures in `benchmark/suites/test_rows_review.py`), then the fix.

| finding | reviewer, date | state | resolution |
|---|---|---|---|
| The ruled reason of a REJECT row is not checked by the scorer | SR2 17:45 cond. 1 (blocking) | answered by marking | `BY_DISPOSITION` in `lib_rows.py` requires `EXPLANATION_RENDERED` and no write for every REJECT; `benchmark/matrix/README.md` now says every REJECT row is scored by disposition only and proves no reason. Putting the reason where the scorer checks it is a scorer change (Tier 1) and is OPEN, owner Architect or BO1 on a ruling |
| A colon in the run ID (`evil-decide_confident_wrong:intent`) is refused by `bench_stack_run.sh:17` | SR2 cond. 2 (blocking) | fixed | `all_suites.run` builds each run ID from `slug(suite)`; the workflow default is `${SUITE//:/_}-gh<run>`; the one existing test that pinned the colon (`test_every_suite_runs_in_order_with_its_own_run_id`) now expects the slug. The same defect is on noema#1912 (`b657c83ef`); this PR carries the fix, #1912 still needs it or this PR must merge first |
| The dispatch workflow has no Go toolchain | SR2 cond. 2 | fixed | `actions/setup-go` (same pin as `bench-stack-suite.yml`) before the bench step; Tier 1 `.github` push; not run on a runner (a new dispatch cannot run from a branch) |
| `rows` in `all` makes `all` red by construction | SR2 cond. 3 (blocking) | recorded, not changed | 37 of 42 rows-v1 cases have no driver until the structured-agent driver of #1920 lands, so `all` ends NOT_RUN (exit 3), never a pass. I did not drop `rows` from `all`: that changes what `all` is, and is the Founder's call. OPEN, owner Founder |
| `read_results` treats COMPLETED as covered | SR2 cond. 4 (blocking) | fixed by naming | the state is now `EXECUTED`; the guard's text and the README say completed is not passed. Not done: a plant for "COMPLETED with a failed verdict", because a result file carries no verdict that this guard reads; a verdict comes from the scorer |
| Stale PR body | SR2 cond. 5 | fixed | body rewritten (head, CI, review table, what is not done) |
| `.plant/` unknown names ignored | SR2 non-blocking | fixed | every non-dot file is read; unknown name is a `ValueError`; `test_an_unknown_plant_marker_is_an_error_not_ignored` |
| README "guard fails on an open row" | SR2 non-blocking | fixed | "when it is run against a results directory" |
| Stale "39 cases" | SR2 non-blocking | fixed | "42 cases for 39 rows" |
| Comment claiming a plant "never ran" | SR2 | corrected here | plant `399ae3cee` went red at benchmark job 161179483078 (SR2 read); the earlier comment is out of date |
| Fintech-only scoring (finding 8), `test_rows_cases.py:91`, the loosened `known` assertion, `make bench-rows` | SR2 non-blocking | OPEN | owner: BO1, follow-up |
| 12 rows still open; nothing runs the suite | Codex | OPEN | CRASH_DBFAIL P1 to P8 are on noema#1933, CONFORMANCE-01..03 and THIRD_PARTY_AGENT-01 have no case; the suite needs the #1920 driver |

## Pre-work for the next agent
- Exact next step: when #1920's driver lands, run `rows` and read the executed total; decide with the Founder whether `rows` stays in `all`.
- Do not touch: the oracle and held-out paths.

(Another agent pushed to this branch at the same time under the same login and did the EXECUTED rename and the plant-marker check with its own red and green; both are kept, its executed.py, plants.py and README are used.)

# Session 2026-12-28 · BEN-35 · IO: SR2's findings on noema#1923 at `4f8b4a5a3`

| SR2 finding | Action | Evidence |
|---|---|---|
| New 1: "COVERED" means "ran to the end", not "passed" | the state is now EXECUTED everywhere (`executed.py`, `plants.py`, the tests, the README); the module docstring and the summary line say EXECUTED is not a pass and that no verdict is read | red `a13f7fad3` (`ExecutedIsNotAPass`, 3 tests, first failing assertion `("EXECUTED", "NOT_RUN", "UNCOVERED") != executed.STATES`); the existing tests' expected values changed from COVERED to EXECUTED because the vocabulary changed, no assertion was loosened |
| New 2: the PR body is stale | rewritten (plain-English block, status, proof links) | PR body |
| New 3: the guard is wired into nothing | README now says it fails an open row only when someone runs it | `benchmark/matrix/README.md` |
| New 4: an unknown `.plant` file was ignored although the docstring says it is an error | `apply_marked` refuses any marker file that names no plant (README and `.gitkeep` are not markers) | `AnUnknownPlantFileIsAnError` (2 tests) |
| Earlier 1: refusal for any reason passes (the ruled reason is only in `goal`) | not fixable here: the fix is a reason field in the scorer (`benchmark/scoring`), outside this PR's allowlist; needs BO1 with a scorer change | none |
| Earlier 2: `all` is red by construction while `rows` is in `ORDER` | stated here and in the PR body: `all` cannot pass until the rows driver exists (#1920); `check_order` also fails until `rows` is added to `ORDER` (#1912) | PR body |
| Earlier 3: inherited #1912 defects (colon run IDs, no `setup-go`) | fixed in #1912 at `1e1b3770a`; this PR does not carry them; merge #1912 first | #1912 |
