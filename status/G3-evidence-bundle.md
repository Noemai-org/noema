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

## Not in the bundle, and why

| PR | Reason |
|---|---|
| [#1918](https://github.com/Noemai-org/noema/pull/1918) (head `143a4fbcf`) | A conflict of meaning with [#1912](https://github.com/Noemai-org/noema/pull/1912). #1912 adds four tests (`ResetBeforeEverySuite` in `tools/ci/test_bench_stack_run.py`) for `tools/ci/bench_stack_run.sh`. #1918 deletes that script because it addressed a service the ledger stack no longer has. With both, those four tests fail; removing them would delete tests, which is not allowed. One of the two owners must change the other's PR. |
| [#1923](https://github.com/Noemai-org/noema/pull/1923) (head `1e0bd5d1c`) | It carries [#1918](https://github.com/Noemai-org/noema/pull/1918), so it has the same conflict. |
| [#1933](https://github.com/Noemai-org/noema/pull/1933) (head `a58341bc7`) | Red against current `main` on its own: its `crash_rows_test.go` calls `startMockCase`, which `main` removed, and its branch has not merged `main` since. `go vet ./adapters/outcome_e2e/...` fails at `crash_rows_test.go:18`. It needs `main` merged and its rows ported onto the ledger-target harness, as [#1919](https://github.com/Noemai-org/noema/pull/1919) did in `82cf737fa`. |
| [#1921](https://github.com/Noemai-org/noema/pull/1921) | Its `g3-scanners` job is red by design until the Founder approves the two missing scanners. A red member would stop the bundle. |
| [#1919](https://github.com/Noemai-org/noema/pull/1919) | Plant proofs for `verdict-wrong` and `chaos-allow` are not read red in CI yet. |
| [#1914](https://github.com/Noemai-org/noema/pull/1914), [#1916](https://github.com/Noemai-org/noema/pull/1916), [#1920](https://github.com/Noemai-org/noema/pull/1920), [#1926](https://github.com/Noemai-org/noema/pull/1926) | Stacked on [#1588](https://github.com/Noemai-org/noema/pull/1588). |

## Conflicts resolved while merging (both sides kept)

- `.github/workflows/safeguards.yml`, at [#1915](https://github.com/Noemai-org/noema/pull/1915) and [#1910](https://github.com/Noemai-org/noema/pull/1910): each PR adds test lines to the same step. All lines kept.
- `tools/ci/test_ci_capacity_gates.py`, at [#1910](https://github.com/Noemai-org/noema/pull/1910) and [#1917](https://github.com/Noemai-org/noema/pull/1917): the reviewed allowlist of workflows that start no required check holds `g3-drills.yml`, `g3-record-proof.yml` and `property-deep.yml`. `python3 -I tools/ci/test_ci_capacity_gates.py` passes.

## What was run on the bundle tree (this machine, not a check-run)

- `python3 -m unittest tools.ci.test_ledger_stack` (the retired-case-system guard): 17 tests OK.
- Every `tools/ci/test_*.py` run directly: 59 passed, 2 failed for the environment only. `test_check_regression_link.py` passes the way CI runs it (`python3 -m unittest tools.ci.test_check_regression_link`). `test_gitleaks_range.py` needs the pinned `gitleaks` binary, which CI installs and this machine does not have.
- `gofmt -l` on every touched Go file: nothing listed. `go vet` on the touched Go packages: clean, after leaving [#1933](https://github.com/Noemai-org/noema/pull/1933) out.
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
