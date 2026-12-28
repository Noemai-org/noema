# G3 evidence bundle (BO1, 28 Dec 2026)

One release PR for the G3 evidence family, made with merge commits (no rebase, no squash) while every member was still open (A941). The Founder's order of 28 Dec 2026 asked for it. This file is new on purpose: `status/G3.md` exists only on [#1950](https://github.com/Noemai-org/noema/pull/1950)'s branch, and a second `status/G3.md` here would conflict with it.

## Members in the bundle (head at bundling)

| Order | PR | Branch | Head |
|---|---|---|---|
| 1 | [#1913](https://github.com/Noemai-org/noema/pull/1913) | `feat/TST-06-chaos-required-check` | `daf290dc7` |
| 2 | [#1915](https://github.com/Noemai-org/noema/pull/1915) | `feat/G3-record-proof` | `c5743d28f` |
| 3 | [#1912](https://github.com/Noemai-org/noema/pull/1912) | `feat/BEN-29-dispatch` | `52dcb5d28` |
| 4 | [#1909](https://github.com/Noemai-org/noema/pull/1909) | `feat/BEN-35-stories-matrix` | `a72469eea` |
| 5 | [#1910](https://github.com/Noemai-org/noema/pull/1910) | `feat/G3-drills` | `0557b50f4` |
| 6 | [#1911](https://github.com/Noemai-org/noema/pull/1911) | `feat/SEC-13-debt-01` | `f0383ccba` |
| 7 | [#1917](https://github.com/Noemai-org/noema/pull/1917) | `feat/G3-property-deep` | `19c8ef10d` |
| 8 | [#1922](https://github.com/Noemai-org/noema/pull/1922) | `feat/SEC-15-tenant-secrets` | `8138b6521` |
| 9 | [#1930](https://github.com/Noemai-org/noema/pull/1930) | `feat/BEN-29-heldout-command` | `177db20a0` |
| 10 | [#1931](https://github.com/Noemai-org/noema/pull/1931) | `feat/BEN-42-audit-gaps` | `6e293deea` |
| 11 | [#1932](https://github.com/Noemai-org/noema/pull/1932) | `feat/BEN-38-audit-gaps` | `5386c6e8b` |
| 12 | [#1918](https://github.com/Noemai-org/noema/pull/1918) | `feat/G3-replay-twice` | `143a4fbcf` |
| 13 | [#1923](https://github.com/Noemai-org/noema/pull/1923) | `feat/BEN-35-matrix-rows` | `1e0bd5d1c` |
| 14 | [#1933](https://github.com/Noemai-org/noema/pull/1933) | `feat/BEN-35-crash-rows` | `252c3456d` (own branch first merged `origin/main`, `b5e980a53`, then ported) |

## Not in the bundle, and why

| PR | Reason |
|---|---|
| [#1921](https://github.com/Noemai-org/noema/pull/1921) | Its `g3-scanners` job is red by design until the Founder approves the two missing scanners. A red member would stop the bundle. |
| [#1919](https://github.com/Noemai-org/noema/pull/1919) | Plant proofs for `verdict-wrong` and `chaos-allow` are not read red in CI yet. |
| [#1914](https://github.com/Noemai-org/noema/pull/1914), [#1916](https://github.com/Noemai-org/noema/pull/1916), [#1920](https://github.com/Noemai-org/noema/pull/1920), [#1926](https://github.com/Noemai-org/noema/pull/1926) | Stacked on [#1588](https://github.com/Noemai-org/noema/pull/1588). |

## Resolution of the reset-before-suite meaning conflict (#1912 with #1918) and every changed assertion

Property pinned by #1912's four `ResetBeforeEverySuite` tests: the stack is reset (`make reset`) before it starts (`make bench-up`), a failed reset stops the run before the stack starts (exit 2), `BENCH_RESET=0` is the only way to skip it, and a script with the reset removed is caught. #1918 deletes `tools/ci/bench_stack_run.sh` (it ran a retired service), so nothing that runs can honestly claim a stack run. Nothing was deleted or weakened: the four tests were ported assertion for assertion to a new minimal helper, `tools/ci/bench_stack_reset.sh` (names no service; nothing calls it until `bench-stack-suite.yml` has a pair mode, EXE-16 / IL). Red `93d00a8ed`, green `28a17d791`.

| Test (all in `tools/ci/test_bench_stack_run.py`, class `ResetBeforeEverySuite`) | Change |
|---|---|
| `test_every_suite_resets_before_the_stack_starts` | Target is `bench_stack_reset.sh` in the sandbox; same four suites, same `(2, ["reset","bench-up"])` |
| `test_a_failed_reset_stops_the_suite_before_the_stack_starts_and_is_exit_2` | Same assertion `(2, ["reset"])` |
| `test_the_documented_skip_is_the_only_way_to_run_without_a_reset` | Same two assertions |
| `test_a_script_with_the_reset_removed_runs_no_reset_so_the_checks_above_would_go_red` | Same planted fault and assertion |
| Added, not weakening | the mode mapping (`BENCH_PROVIDER_MODE=<mode>` / empty), `reset_done` true/false message, a missing body limit runs nothing |

Also changed: `benchmark/suites/test_all_suites.py`, `RunIds` (two tests): they called `bench_stack_run.sh --check` and asserted exit 0; they now call `bench_stack_not_run.py` and assert exit 3 (accepted, NOT RUN) and that the suite is named. A refused run ID is exit 2, so the property (every run ID `all` makes is accepted by the stack entry point) is kept. Removed by #1918 itself, not by this bundle: the stack-plan assertions (`Plan` tests: plan keys, the stack-settings text), which described the retired script's output; `status/BEN-29.md` names them.

Hand mutants of `bench_stack_reset.sh`, each caught: reset removed (4 tests), exit 2 turned to 0 (5), body check removed (1), mode dropped (1), `reset_done=true` -> false in both places (1 each).

## Conflicts resolved while merging (both sides kept)

- #1918, #1923: `status/BEN-29.md`, `tools/ci/test_bench_dispatch_workflows.py` (one copy of the replay-twice test), `tools/ci/test_bench_stack_run.py`, `benchmark/matrix/README.md`; #1933: `status/BEN-35.md`, `benchmark/matrix/README.md`, `benchmark/matrix/test_governed_writes_matrix.py` (imports), `benchmark/generator/test_governed_cases.py` (row count includes the seven rows that name a Go test).
- #1933 on its own branch: `origin/main` merged cleanly (`b5e980a53`); `crash_rows_test.go` ported from `startMockCase`/`issueCreate`/`totalCreates` to `newStack(t)`/`st.issued(t, write{})`/`killAt(t, st, grant, kp)`/`st.tg.writes(t)`; assertions unchanged; `go vet` clean; needs PostgreSQL 17, so CI is its first run.

- `.github/workflows/safeguards.yml`, at [#1915](https://github.com/Noemai-org/noema/pull/1915) and [#1910](https://github.com/Noemai-org/noema/pull/1910): each PR adds test lines to the same step. All lines kept.
- `tools/ci/test_ci_capacity_gates.py`, at [#1910](https://github.com/Noemai-org/noema/pull/1910) and [#1917](https://github.com/Noemai-org/noema/pull/1917): the reviewed allowlist of workflows that start no required check holds `g3-drills.yml`, `g3-record-proof.yml` and `property-deep.yml`. `python3 -I tools/ci/test_ci_capacity_gates.py` passes.

## What was run on the bundle tree (this machine, not a check-run)

- `python3 -m unittest tools.ci.test_ledger_stack` (the retired-case-system guard): 17 tests OK.
- Every `tools/ci/test_*.py` run directly: 59 passed, 2 failed for the environment only. `test_check_regression_link.py` passes the way CI runs it (`python3 -m unittest tools.ci.test_check_regression_link`). `test_gitleaks_range.py` needs the pinned `gitleaks` binary, which CI installs and this machine does not have.
- `gofmt -l` on every touched Go file: nothing listed. `go vet` on the touched Go packages: clean, after leaving [#1933](https://github.com/Noemai-org/noema/pull/1933) out.
- Full `python3 -m unittest discover -s benchmark -t .` on head `80e521310` (before this status commit): 3700 tests, 2442 s, 2 errors and 3 skipped, no failures. The two errors are `benchmark.connector_kit.test_live.LiveLedger` and `benchmark.connector_kit.test_native_live.TestGwsynQualification`, both in `setUpClass`: `initdb` refuses to run as root on this machine (the same limit as below). They are the unidentified `F` of the earlier run; no test failed on an assertion.
- The database-backed tests cannot run here (no PostgreSQL 17.11 as a non-root user). CI is their first run.

## Attack pass on the bundle

- Merge order: every member that another member depends on goes first ([#1913](https://github.com/Noemai-org/noema/pull/1913) before [#1915](https://github.com/Noemai-org/noema/pull/1915); [#1912](https://github.com/Noemai-org/noema/pull/1912) before the rest of the dispatch work).
- A member that is red against `main` on its own is left out, so the bundle never hides a member's red inside a merge.
- `git merge-base --is-ancestor <member head> HEAD` is checked for every member before it is closed.
- No migration is in the bundle. Neither [#1911](https://github.com/Noemai-org/noema/pull/1911) nor [#1922](https://github.com/Noemai-org/noema/pull/1922) adds one, so ruling 7 (renumbering) does not apply.

## Pre-work for the next agent

- Exact next step: SR reads the bundle once (Tier 1: `.github`, `tools/ci`, deploy and secrets through [#1922](https://github.com/Noemai-org/noema/pull/1922)).
- Open questions: who changes [#1912](https://github.com/Noemai-org/noema/pull/1912) or [#1918](https://github.com/Noemai-org/noema/pull/1918) so the reset-before-suite property is kept honestly (BO1 owns both; a ruling on which one wins is welcome).
- Do not touch: the member branches that were folded. Reopen a member if the bundle is not merged.
