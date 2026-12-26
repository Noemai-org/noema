# BEN-35 · the matrix rows that named no case

# Session 2026-12-26 · BEN-35 · BO1 fork (A2295)

## Audit (AGENTS 3a, 3b), at `origin/main` f2bb86cd5
| Matrix rows (`benchmark/matrix/governed_writes.v1.json`) | `main` | Missing |
|---|---|---|
| 70 rows | 19 name a case (governed-v1, 0921 to 0926 and so on) | 51 named none |
| generator-shaped (45) | none | 39 cases built here in `rows-v1` |
| CRASH_DBFAIL-P1..P8, CONFORMANCE-01..03, THIRD_PARTY_AGENT-01 (12) | none | not generator-shaped: Go crash tests (TST-05), connector conformance, third-party agent |
Overlap: no open PR touches `lib_rows.py`, `generate.py`'s new function or the matrix JSON; PR #1909 edits only `stories_s1_s44.v1.json` and the README tail (stacking not needed; a README merge may conflict, resolved by merging main).

## Session summary
- What changed: `benchmark/generator/lib_rows.py` (new, 39 cases), `generate_rows`/`ROWS_VERSION 1.5.5`/`rows` command, the matrix `cases` lists, `test_rows_cases.py` (9 tests), and two existing tests made precise: the governed-suite mapping test now counts the rows governed-v1 maps (it asserted "every other row stays uncovered"), and the matrix test builds its own uncovered row. No assertion was weakened.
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
