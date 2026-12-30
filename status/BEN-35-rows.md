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

Two agents pushed to this branch in the same hour under the same login. IO's red `a13f7fad3` and green `da739bc90` (the EXECUTED rename, the plant-marker check) are the record for those findings; the table below says where every other review finding stands. My own red commit `1026abf97` (a duplicate of the colon and Go-toolchain fixes, which belong to noema#1912 and are fixed there at `1e1b3770a`) was removed again; its red run is not a record of anything in this PR.

| finding | reviewer | state | resolution |
|---|---|---|---|
| The ruled reason of a REJECT row is not checked by the scorer | SR2 17:45 cond. 1 | OPEN | needs a reason field in `benchmark/scoring` (Tier 1, outside this PR); `BY_DISPOSITION` in `lib_rows.py` requires only `EXPLANATION_RENDERED`, so every REJECT row is scored by disposition only. I did not add the README line (IO's README text is kept). Owner: BO1 on an Architect ruling |
| Colon run ID and no `setup-go` in the dispatch | SR2 cond. 2 | moved | fixed in noema#1912 (`1e1b3770a`); this PR carries none of it; merge #1912 first |
| `rows` in `all` makes `all` red by construction | SR2 cond. 3 | OPEN | 37 of 42 cases have no driver until #1920; `all` ends NOT_RUN (exit 3), never a pass. Dropping `rows` from `all` is the Founder's call |
| COMPLETED read as covered | SR2 cond. 4 | fixed by IO | state named EXECUTED, "not a pass" stated; no plant for a failed verdict, because no verdict is read here |
| Stale body | SR2 cond. 5 | fixed | rewritten 28 Dec |
| Stale "39 cases" line | SR2 non-blocking | fixed | "42 cases for 39 rows" |
| Fintech-only scoring, `test_rows_cases.py:91`, loosened `known` assertion, `make bench-rows` | SR2 non-blocking | OPEN | BO1 follow-up |
| 12 rows still open, nothing runs the suite | Codex | OPEN | CRASH_DBFAIL on noema#1933; CONFORMANCE-01..03 and THIRD_PARTY_AGENT-01 have no case |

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

# Session 2026-12-28 · BEN-35, the matrix rows ([#1923](https://github.com/Noemai-org/noema/pull/1923)), Founder order

## Session summary
- What changed: [#1912](https://github.com/Noemai-org/noema/pull/1912)'s branch merged in first (SR2 condition 1), then `main`, then [#1918](https://github.com/Noemai-org/noema/pull/1918)'s branch (it carries the replay-twice code this branch had in an older form). The merge broke five tests that read the stack script [#1918](https://github.com/Noemai-org/noema/pull/1918) removed; the merge commit `6a726870b` is the red (local result: four failures and one error in `benchmark.suites`), the next commit adapts them.
- Adaptation (nothing deleted, each assertion kept in an equivalent form): the two run-ID tests in `test_all_suites.py` now check that `bench_stack_not_run.py` accepts every run ID `all` and `run` make (exit 3, NOT RUN, instead of exit 0 from a script that no longer exists); `test_a_caller_with_bench_reset_zero...` checks that the recipe the wrapper reaches is the NOT RUN validator and that no `BENCH_RESET="0"` is printed, and that `BENCH_RESET=1` is in the wrapper's command; `test_the_workflow_offers_it_to_a_hand_dispatch_only` checks that the stack script is gone and that `bench-rows` builds the suite with its own generator command.
- Why: the stack script addressed a service the ledger stack no longer has, so [#1918](https://github.com/Noemai-org/noema/pull/1918) made the stack legs NOT RUN. The first of the two PRs to merge decides; the second adapts (ruling of 27 Dec).
- Risks, and how they are contained: tests only in this commit; the reset property for stack legs is moot until a pair mode exists and is said so in the test.
- Tests added: none new; five adapted.
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: the meaning conflict between [#1912](https://github.com/Noemai-org/noema/pull/1912) and [#1918](https://github.com/Noemai-org/noema/pull/1918) on the stack script is resolved here as NOT RUN.

## The 37 NOT_RUN rows, said plainly
`rows-v1` has 42 scenarios; 37 need the structured-request driver of [#1920](https://github.com/Noemai-org/noema/pull/1920). Until it lands and runs, those 37 end NOT_RUN, never a pass, and `rows` inside `all` ends NOT_RUN. Whether to drop `rows` from `all` is the Founder's call.

## Attack pass (hand mutants of `benchmark/matrix/executed.py`, applied to a copy and reverted)
| Mutant | Result |
|---|---|
| another run's result counted | caught |
| a result that is not COMPLETED counted as executed | caught |
| a row with no scenario EXECUTED | caught |
| one absent scenario still EXECUTED | caught |
| exit 0 with NOT_RUN rows | caught |
| an unreadable result file not counted | caught |
- Not tried, and not claimed: any scenario on a stack; scoring a ruled reason (the scorer judges disposition only; owner Architect).

## Pre-work for the next agent
- Exact next step: when [#1920](https://github.com/Noemai-org/noema/pull/1920)'s driver is merged, run `rows` and read the 37 from their own results.
- Do not touch: the EXECUTED wording (not a pass).

## Findings table at the current head, read 2026-12-28 18:2xZ ([#1923](https://github.com/Noemai-org/noema/pull/1923))
Source: every review, inline comment and issue comment on the PR (Codex x4 reviews, SR2, IO, BO1). No inline comments exist. Check runs at `63fcdc1e8`: 4 skipped, 21 or more queued, none completed (runner queue saturated; no green claim).
| Finding | Source | State |
|---|---|---|
| COMPLETED counted as COVERED | SR2 1 | fixed |
| Ruled reason scored by disposition only | SR2 2, Codex | open: Architect |
| rows in all (37 need [#1920](https://github.com/Noemai-org/noema/pull/1920)) | SR2 3 | recorded: NOT_RUN |
| Colon and setup-go | SR2 4 | fixed by merging [#1912](https://github.com/Noemai-org/noema/pull/1912) |
| Merge order and conflicts | SR2 cond 1 | done in merge `6a726870b`, `f095863d8`, `63fcdc1e8` |
| Wire executed into a workflow | SR2 cond 3 | open: BO1 / Architect |
| Scorer/driver integration run | Codex | open: [#1920](https://github.com/Noemai-org/noema/pull/1920)'s driver
No finding I had not already held. Replies posted as one issue comment naming each.
