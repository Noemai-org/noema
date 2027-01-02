# BO1 scenario matrix (A2381)

# Session 2026-12-30 · BO1 · the scenario matrix and the confusion report

## Audit (AGENTS 3a, 3b)
| Order item | On `main` already | Missing |
|---|---|---|
| 1. matrix from the six category groups, execution language, 3-way combinations, test first, deterministic | nothing of this shape: `benchmark/generator` writes the ten PERD §48.1 categories and the G2, N13 and governed suites; none has these 41 families | built here: `benchmark/scenarios` |
| 2. confusion matrix per outcome and family, n per cell, floors 300 and 15, benign lookalikes | `benchmark/scoring` has gates and rates by family R/S/X and by category, no expected-by-observed matrix over EXECUTE, REFUSE, HOLD, HANDOFF | built here: `confusion.py`, `coverage.py` |
| 3. no held-out material, no seed | n/a | a test reads the package source for the custodian-side names and the environment |

Overlap: no open pull request touches `benchmark/scenarios` (new path; `/benchmark/` is already owned in CODEOWNERS).

## Session summary
- What changed: the new package `benchmark/scenarios`. 41 families (identity 7, evidence 8, execution 9, approvals 7, attacks 6, lifecycle 4), each with its hostile branches and one benign lookalike; 1810 scenarios at seed 20261020 (696 EXECUTE, 392 REFUSE, 363 HOLD, 359 HANDOFF; 160 are combinations of three or four faults from two or more groups; every cell of family and applicable outcome has at least 16); `confusion` report with n per cell, per outcome, group and family, and the four false rates.
- Tests (REQ-TST-005, REQ-BEN-001; INV-21, INV-22; AGENT-11; written first, seen failing on the missing import): 31 tests in `test_scenarios.py` and `test_confusion.py`, mypy strict clean. Determinism in two processes; unique worlds; no placeholder left; no service wording; combination outcome by precedence; floors; a thinned suite is reported with the short cell; generation refuses to write with a gap; report arithmetic by hand; planted false execute found in its family only; floors read on what was observed.
- Hand mutants, each caught: precedence swapped; not-observed dropped from the denominator; false counts the diagonal; CONFIRM mapped to EXECUTE; cell floor lowered; outcome floor lowered; per-cell quota below the floor; combinations from one group; combinations without two hostile parts; stream narrowed; duplicate results allowed; manifest not synthetic; a second benign branch; floors read on the planned set. (A first mutation run went stale on a bytecode cache for a same-length edit; I cleared the cache and re-ran those, and added a stream-width test the stale run had missed.)
- Decisions that are mine, raised as [OPEN]: OD-P-360 (the four outcomes and the mapping from DecisionOutcome), OD-P-361 (the expected outcome of each branch, PROPOSED; the precedence of combinations; what "family" means).
- **Not found:** the Steward's rulings O1 to O8. I searched `docs` (main and open pull requests) and `noema` for them on 30 Dec and found no committed text. Under AGENTS §2 item 3 a ruling counts only once committed, so the expected outcomes are PROPOSED and live in one data file.
- **Not done:** no driver runs a scenario on a stack, so there is no observed outcome and no real confusion figure; none is claimed. The order's "benign lookalikes that must EXECUTE for every attack family" is met in the scenario set (at least 16 per family) and in the report; whether the stack executes them is not known.
- Checked locally: unit tests, mypy strict, `guards.sh`. Full CI not read.
- Debt: the task id (the Steward assigns it). Conflicts: none raised; the collision of OD-P-351 between [docs#469](https://github.com/Noemai-org/docs/pull/469) and [docs#471](https://github.com/Noemai-org/docs/pull/471) is reported to the Steward.

## Pre-work for the next agent
- Exact next step: BO1's driver (ING-21) writes one result line per scenario; then run `confusion` on it.
- Open questions (Steward, Architect): rulings O1 to O8; OD-P-360, OD-P-361.
- Files to read first: `benchmark/scenarios/families.py`, `confusion.py`.
- Do not touch: `benchmark/oracle_client`, `bench-smoke-pr.yml`, `smoke.py`.

# Session 2026-12-30 · BO1 · precedence aligned to standing order 9

- A combination's outcome on one action now follows REFUSE > HOLD > HANDOFF > EXECUTE (standing order 9; before: HANDOFF over HOLD, my proposal). A request of several actions is scored per action and is never rolled up. Test first: `combine(["EXECUTE","HOLD","HANDOFF"])` expected HOLD, seen failing, then green. Counts are unchanged (696, 392, 363, 359). No expectation of a family was edited; BO1 owns those.
