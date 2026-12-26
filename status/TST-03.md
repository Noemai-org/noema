# TST-03 · deep property run of all 30 invariants; invariant-to-test map complete

# Session 2026-12-26 · TST-03 · BO1 fork: the map, its checker and the deep-mode dispatch (G3)

## Audit (AGENTS 3a), at `origin/main` f2bb86cd5
| done_when ("all 30 green in deep mode") | What `main` satisfies | Missing |
|---|---|---|
| A complete invariant-to-test map | none committed (PERD 45.2 is prose; TST-01 status names INV-03/05/07/08/18 only) | `tools/ci/inv_map.json` + `check_inv_map.py` (this PR) |
| A deep mode | `rapid` is in `services/core/go.mod` (v1.3.0); `-rapid.checks=N` works on the packages tried; no workflow runs it | `.github/workflows/property-deep.yml` (dispatch only) (this PR) |
| 30 property tests | 19 of 30 invariants have a property test or a static proof (report command) | the rest: listed by `python3 tools/ci/check_inv_map.py report` |

Overlap (3b): open PR #1629 (TRU-23) touches approval code, not these paths.

## Session summary
- What changed: `tools/ci/inv_map.json`, `check_inv_map.py`, `test_check_inv_map.py`, `.github/workflows/property-deep.yml`, a step in `safeguards.yml`. Kinds are read from test bodies, not the map.
- Why: REQ-TST-002, G3 item "all 30 invariant property tests green in deep mode".
- Risks: the map names tests by tree reading; a test that is renamed fails the check (intended).
- Tests added: the checker's 6 tests (red `995b520d9`, then green).
- Added: `orchestrator/verdictlifecycle/inv04_property_test.go` (INV-04, rapid; one hand mutant killed: UNKNOWN reaching COMPLETED; the mutant's `.fail` file deleted, not committed). The map now also names the existing rapid, `quick.Check` or exhaustive tests of INV-02, 09, 11, 15, 18, 23 that were not mapped before.
- Honest result: see `python3 tools/ci/check_inv_map.py report` (19 of 30 have a property test or a static proof; INV-09, 13, 16, 17, 19, 20, 24, 25, 26, 27, 28 do not). G3 is NOT met. INV-24 and the others were not written: each needs its own package's API read first, and a property test written blind would be weak.
- Regression cases: none. Debt: none. Conflicts: none. `pgregory.net/rapid` is already in go.mod; no dependency added.

## Pre-work for the next agent
- Exact next step: write rapid property tests for the INV the report lists, one package at a time, and move each into `inv_map.json`.
- Do not touch: `testdata/rapid` (never commit a `.fail` file).
