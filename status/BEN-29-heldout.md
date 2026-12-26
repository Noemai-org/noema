# Session 2026-12-26 · BEN-29 · BO1: the held-out command (A2300)

## Audit (AGENTS 3a), at `8cdc71000`
| Need | What `main` had | Missing |
|---|---|---|
| A runner input for the custodian's folder | `--suite DIR` only: `load_suite` refuses any layer but GENERATED and any path containing "heldout" (`benchmark/runner/suite.py`) | `--cases-dir` |
| Scoring a held-out layer | `python -m benchmark.scoring --cases --oracles` takes any folder not named `benchmark-heldout`; `scorecard.py` counts the HELD_OUT layer | nothing |
| One command for the Founder | none committed | `benchmark/runner/HELDOUT-COMMAND.md` |

No held-out or oracle material was read. The suites in the tests are synthetic copies of a generated case, rewritten as layer HELD_OUT in a temp folder.

## Session summary
- What changed: `benchmark/runner/custodian.py` (new), `--cases-dir` in `__main__.py`, a `layer`/`guard` parameter in `suite.load_suite`, `HELDOUT-COMMAND.md`, `test_cases_dir.py`.
- Why: A2300. The custodian needs one input to point at their own folder; this repository never holds it.
- Risks: the path guard is lifted for `--cases-dir` only, replaced by: outside the checkout, never `benchmark-heldout`, every case HELD_OUT. `--suite` is unchanged. The command's own output is ids and counts; the run's working files under `--out` can carry case content and stay with the custodian (said on the page).
- Tests: REQ-BEN-002, INV-22, REQ-AGT-004; 11 in `test_cases_dir.py`, red `be0dfe0b3` (no flag). Four hand mutants killed (guard kept, layer check removed, error text printed, inside-checkout allowed). The 604 runner tests pass locally.
- Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: the custodian's first run; a folder shape check tool if the custodian wants one.
- Open: the shape of the custodian's manifest is theirs; `benchmark-suite-manifest` is the contract.
- Do not touch: held-out and oracle material; `--suite`'s guard.
