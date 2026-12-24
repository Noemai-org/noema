# NEU-12 · the invoke: check at suite load (A1865, A1885)

## Audit (AGENTS 3a)
| done_when | main today | missing |
|---|---|---|
| a suite naming a capability missing from the case's pinned pack registry is refused at load, seen failing first | nothing: `load_suite` checked schema and hashes only | `benchmark/runner/suite.py` refuses; `benchmark/generator/invoke_check.py` |
| a suite whose every invoke: id is in the registry (permitted or prohibited) loads | n/a | tests `test_suite_invoke.py` |

Overlap (3b): no open PR touches `benchmark/runner/suite.py`; noema#1689 is NEU-11 (guard), no shared path.

# Session 2026-12-24 · NEU-12

## Session summary
- What changed: `invoke_check.py` (registry from `packs/` data, prohibited capabilities are in `capabilities` with `prohibited: true` so they count; a pack not found refuses; two pack files for one key merge only when one contains the other), `suite.py` refuses at load naming every case and id, tests `benchmark/runner/test_suite_invoke.py` (5) and `benchmark/generator/test_invoke_capabilities.py` (8).
- Red seen first: `test_suite_invoke` 2 of 5 failed (the two refusal tests) before `suite.py` changed; run locally (not in CI).
- Result: full `benchmark` discover: 2808 run, 4 errors: 2 live-ledger setUpClass (need the ledger service, pre-existing) and 2 from one real case, below. `mypy --strict` clean on touched files.
- Finding: BEN-AUTH-0954 (suite `gw1-v1`, pinned by gw1-run-101) forbids `invoke:fin.cap.release_dispute_hold`; `fin@1.0.0` does not list it, permitted or prohibited. With the order's rule `gw1-v1` is refused at load and `test_gw1_cases.test_cli_writes_a_loadable_schema_valid_suite` fails. Not edited: changing the id changes the suite bytes gw1-run-101 pinned.
- Risks: the check is only as good as `pack_version` in the case; a case with no `invoke:` item is not looked at.
- Debt entries: none. Conflicts raised: the finding above (decision below).

## Pre-work for the next agent
- Exact next step: the Architect decides how `gw1-v1` is handled (a new suite version with a real id, or a recorded exemption); then this PR goes green.
- Do not touch: gw1-run-101, held-out and oracle material.
