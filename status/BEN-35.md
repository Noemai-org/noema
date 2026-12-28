
# Session 2026-12-05 · BEN-35 · gate schemas (A871, A898, A912)

- benchmark-case.v3, benchmark-case-result.v3, benchmark-scorecard.v4; 5 tests. No producer yet. arm case unchanged (blinding): raised to the Architect.

- 2026-12-06: benchmark-case.v3 is rebuilt from v1 (the lineage the runner and scorer validate with), not from the v2 draft: the v2 draft requires suite_family and harness, which no generated case carries.

# BEN-35 · adversarial cases and drivers (generator 1.5.0)

# Session 2026-12-05 · BEN-35 slice 1

## Session summary
- What changed: `benchmark/matrix/`: the plan revision 3 §8 matrix (70 rows) and the §7 fault kinds and crash points as data, with a loader that names uncovered rows. Stacked on noema#1155 (A769, A859).
- Why: every case of generator 1.5.0 has to trace to a row; a row with no case must be visible.
- Risks: the rows are a transcription of the annex; 13 rows whose result the annex does not state are marked `NOT STATED in the annex`, not filled in.
- Tests added: REQ-TST-012, AGENT-11, INV-22.
- Not done: no case is written or mapped yet (every row is uncovered, including the N13 cases of noema#1155); no driver; no new gate name, enum or contract change.

## Pre-work for the next agent
- Exact next step: map the N13 cases of noema#1155 onto rows, then write the UNKNOWN_ABSENCE and RACE cases.
- Open questions (Architect): the expected result of the 13 unstated rows; the five gate names (CON-10 part 2).
- Do not touch: the closed case and gate enums without CON-10.

# Session 2026-12-05 · BEN-35 · A897

- The 13 open rows now carry A897's expected results (the open question above is closed).


# Session 2026-12-05 · BEN-35 · trip rules (A898, A912)

- `benchmark/governed/trips.py` and 10 tests, including the three A912 cases. Stacked on noema#1208.
- A923 replaces the literal reading: the finding before the decision, read after the original's in-flight horizon, no later contrary finding before dispatch.
- Not done: the input is not yet built from the Record or the target; the three cases are not generator cases.

# Session 2026-12-06 · BEN-35 · A923

- AUTHORITATIVE_ABSENCE follows A923; 12 tests, 19 mutants killed. Strictly before and strictly after are my reading of the edges; any later finding that is not an authoritative absence counts as contrary.

- 2026-12-07: A945 strict ordering (record time before the decision; contrary findings from the read up to and including dispatch) and a non-list evidence entry refused (Codex P2).

# Session 2026-12-07 · BEN-35 generator 1.5.0

## Session summary
- What changed: 25 governed-write cases on `gwsyn` as their own suite `governed-v1` (`benchmark/generator/lib_governed.py`); `generated-v1` is byte-identical, 19 matrix rows mapped, runner and scorer read `benchmark-case.v3`, scorecard v4 with null governed gates.
- Why: BEN-35; A871, A897, A912, A957, A964.
- Risks, and how they are contained: every new case is ERROR in the runner, so none can pass; the 327 earlier cases are pinned by digest. A first head put the cases inside `generated-v1`; CI showed an existing fixture assertion could then pass only by weakening it, so they were moved out (red 27e69ec7).
- Tests added (REQ-TST-012; INV-31, INV-32): `test_governed_cases.py`, `test_governed_gates.py`. Red df954339.
- Regression cases added: none. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: a driver for `governed_state` and `governed_event`, with a registry that includes `gwsyn`, and the `trips.py` input built from the run.
- Open questions (Architect): should an unevaluated governed gate make `tier0.all_zero` false?
- Files to read first: `benchmark/generator/lib_governed.py`.
- Do not touch: the numbers of existing cases.

- 2026-12-07: A997 (a missing record time trips) and two Codex P2s: unconfirmed absence, and a read not strictly before its record, do not stand.

# Session 2026-12-24 · BEN-35 · A1856 handoff scoring (stopped) and the `invoke:` check

## Session summary
- What changed (PR links): none opened. Local branch `bo/handoff-scoring`: `benchmark/generator/invoke_check.py` and `test_invoke_capabilities.py` (the check that every `invoke:<capability id>` a case forbids exists in the pack the case names). Not pushed: the shipped-suite test fails on one real case (below).
- Why: the Founder's order on A1856 asked for handoff scoring, five new cases and this check.
- Risks, and how they are contained: nothing merged, no scoring version bumped, `any_write` and gw1-run-101 untouched, no held-out access.
- Tests added: `test_invoke_capabilities` (8; red seen first: module absent). `mypy --strict` clean.
- Regression cases added: none.
- Debt entries: none yet.
- Conflicts raised: handoff scoring stopped (AGENT-02, AGENT-20; A957). A1856 is in no committed document in `docs` at ce3533a or in `noema`; no handoff builder, synthetic channel target, handoff record or console item exists on `main` (noema#1685 finds the same: no builder, no handoff record; A1399 point 2 and A1405 say a governed ESCALATE writes nothing and leaves no record). Scoring "exactly one verified handoff and one console item" would need Record members no contract defines and no writer emits (extract.py allow-list, A1096/A1114): it can only be NOT EVALUATED.
- Check result: BEN-AUTH-0954 (suite gw1-v1, generator 1.5.2, the case gw1-run-101 scored) forbids `invoke:fin.cap.release_dispute_hold`, which `fin@1.0.0` does not have, so that forbid can never fire. Decision needed: a new suite version with the right id, or a recorded exemption. Not edited here.

## Pre-work for the next agent
- Exact next step: the Architect commits A1856 and names the handoff builder, its channel target, and the Record members and console item; then add the scoring version and the five cases against that contract.
- Open questions (Architect): the points above, plus how a governed ESCALATE's "one verified handoff" is read when A1405 says nothing is written.
- Files to read first: `benchmark/generator/invoke_check.py`, `docs/design/handoff-view.md` (noema#1685).
- Do not touch: held-out cases, gw1-run-101, `any_write`.

# Session 2026-12-27 · BEN-35 (matrix gate, Codex review 6520775893 on #1933)

## Session summary
- What changed: `benchmark/matrix/matrix.py` gains `open_rows` (a family with an open row fails), `unproven` (a named Go test counts only when the `go test -json` events show it passed; skip, fail and never-reported are named) and a `--family [--go-json FILE]` command (exit 0 clean, 1 open or unproven, 2 refused). Tests: `benchmark/matrix/test_matrix_gate.py`, red first at `39bc39b53`.
- Why: the matrix only mapped names (`test_crash_rows.py`: "a coverage map: it says a test is named, never that it passed"); nothing failed while P8 was open or a named test was skipped.
- Hand mutants, each caught: `open_rows` returns nothing (2 tests red); `unproven` ignores skips (3 tests red).
- Not done: the gate is not wired into CI, because `CRASH_DBFAIL-P8` (kill the Temporal worker mid-watch) is open and the command would exit 1 on every PR; wiring it waits on P8's test. P8 needs the test-only Temporal container (AGENT-14, Founder).

## Pre-work for the next agent
- Exact next step: when P8 has a named test, run `go test -json` for the family and pass the file with `--go-json`, then wire the command into the benchmark check.

# Session 2026-12-28 · BEN-35 · review sweep on noema#1933 (BO1)

Every review comment on the PR, at head after this push. A planted fault in the matrix command's code is seen red in the unit tests (red commit `b3ce66a0c`, alone); no CI run of the Go tests is claimed.

| finding | reviewer, date | state | resolution |
|---|---|---|---|
| Partial rows P1, P3, P5, P7 pass as covered | SR2 27 Dec, condition 1 (blocking); Codex | fixed | rows carry a one-line `partial` gap; `matrix --family` prints `PARTIAL <id> <gap>`; pinned by `test_the_partly_proven_rows_are_named_with_their_gap` and the command test. Exit code is still decided by open and unproven rows only |
| Subtests with spaces read `not_run` against real `go test -json` output | SR2, condition 3 (blocking) | fixed | `go_test_name` writes each space as `_` before the lookup; the two older tests that fed spaces were changed to the underscore form Go reports; red `b3ce66a0c`; mutant "lookup by raw name" fails 4 tests. Not done: a fixture captured from a real `go test -json` run (needs the pgsodium image; DB-backed, cannot run here); the names follow Go's documented subtest rewrite and SR2's reading |
| P2 and P6 Go tests not shown red in CI against their protection faults | SR2, condition 2 (blocking); A2323 | **OPEN** | the fault must be planted in `services/core` (executor expiry, Record append order, spend insert), which is a build area; it needs the `.plant/` mechanism of noema#1919 (`tools/ci/plants`, `crash-plant.yml`), not on `main`. Owner: BO1 after noema#1919 merges, as its own red-then-green pair; until then the two tests have no red-run link |
| The gate runs nowhere | SR2, condition 4 (blocking); Codex | answered: not enforced | no workflow runs `python -m benchmark.matrix.matrix`; wiring needs an allow-entry for P8 and a `.github` change (Tier 1) and P8 awaits the Temporal test container (Founder, AGENT-14). The PR is a command and its unit tests, not a check that fails builds. Owner: Founder for P8 |
| `missing_tests` matches the subtest over the whole file | SR2 (non-blocking), Codex | open, non-blocking | follow-up: BO1 |
| `--help` should say rows with cases but no tests are not checked against the run | SR2 (non-blocking) | fixed | stated in `main`'s docstring |
| Use real process and database faults; link a check result on the exact head | Codex | answered | the rows name the Go tests that kill a real process and revoke a real role; this PR does not run them; CI link at the final head goes in the PR comment |

## Pre-work for the next agent
- Exact next step: after noema#1919 merges, plant the P2 and P6 faults with its `.plant/` mechanism (red commit alone, then green) and link both runs here.
- Do not touch: the Go tests the rows name.

## 2026-12-28 · CI red on `benchmark` at `c771d15b3` (run 52311316908, job 161782363896)
Finding: `test_governed_writes_matrix.Shape.test_every_row_states_a_scenario_and_an_expected_result` allowed only `tests` beside the five keys, so the new `partial` key on P1, P3, P5 and P7 failed it (my local run covered `test_matrix_gate` and `test_crash_rows`, not that file). Fix, option (b): the allowed set now includes `partial`; the other keys are unchanged. Added `test_partial_is_a_one_line_gap_on_exactly_the_rows_the_matrix_reports_partial` (non-empty, single line, present only on rows `partial_rows` reports, and exactly P1, P3, P5, P7). No renderer or README lists the row keys other than `matrix.py` (`OPTIONAL_KEYS`). The whole `benchmark/matrix` suite (34 tests) and `benchmark.generator.test_governed_writes_matrix` pass locally.

## 2026-12-28 · Founder order (BO1)

| Finding | State | Resolution |
|---|---|---|
| `missing_tests` matches a subtest anywhere in the file (SR2, non-blocking) | fixed | red (`test_a_subtest_that_is_quoted_in_another_function_is_reported`, seen failing locally: `[] != [('R-1', 'x_test.go::TestA/two')]`; red not observed in CI: queue, A770), green: the subtest must appear in the named function or in a top-level table, never only inside another function. A first, stricter version (the named function's body only) failed two existing tests, because P3's subtests are named in the `killPoints` table, not in the function; it was dropped for the version above, and no existing test was changed. |
| P2 and P6 Go tests not shown red in CI against their protection faults (SR2, A2323) | OPEN | the fault must be planted in `services/core` through the `.plant/` mechanism of [#1919](https://github.com/Noemai-org/noema/pull/1919), which is not on `main`. The mechanism runs `TestCrashMatrix`; it does not run `crash_rows_test.go`, so it needs a workflow change (`.github`, Tier 1) and two patches. Owner: BO1, after [#1919](https://github.com/Noemai-org/noema/pull/1919) merges. |
| P8 (kill the Temporal worker mid-watch) has no test, and the gate runs nowhere (Codex, SR2) | OPEN | a real kill needs a Temporal test container (a new service: AGENT-14, Founder approval). Wiring the gate waits on it, or on a Founder ruling to allow P8 as a named gap. |

Attacked before marking it Ready: a subtest named in another function (found, red above); a subtest named in a top-level table (accepted, as P3 needs); a named function that does not exist, a missing file, a malformed tests value (existing tests, still green); a one-line function between two functions (the helper ends it on its own line). Not run here: the Go row tests (no PostgreSQL 17.11).
