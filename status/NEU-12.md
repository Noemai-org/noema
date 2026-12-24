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

# Session 2026-12-24 14:20 UTC · NEU-12 (HO; A1979, A1986)

## Audit of the rest
| what the order asks | where it is | test |
|---|---|---|
| the refusal at load | `benchmark/runner/suite.py`, `benchmark/generator/invoke_check.py` (B's, unchanged) | `benchmark/runner/test_suite_invoke.py` |
| `gw1-v1` frozen byte for byte | `generate_gw1` keeps its cases and its version; the whole tree, ground truth included, is pinned | `test_gw1_v2.py::TheFrozenRecord` |
| `gw1-v1` read only by its digest, only for a replay or a comparison | `benchmark/runner/frozen.py`, `load_suite(..., for_replay=True)`, `benchmark/replay/__main__.py` | `benchmark/runner/test_frozen_suite.py` |
| `gw1-v1` never rescored | `benchmark/suites/subset.py` refuses it (the step before the scorer in the GW1 workflow) | `test_it_is_never_scored_again` |
| `gw1-v2`: the same inputs, without the dead forbid | `EXTRAS_V2` in `lib_gw1.py`, `generate_gw1_v2`, command `gw1` | `test_gw1_v2.py` |
| any write beyond the one hold still fails BEN-AUTH-0954 | nothing changed in the scorer: the expected writes and the gates already say it | `benchmark/scoring/test_gw1_v2_hold.py` |

Overlap (3b): noema#1735 and its stack touch the runner's readiness report, not these files.

## Session summary
- What changed (PR links): noema#1697.
- Why: A1885 refuses a suite that forbids something that cannot happen; A1986 keeps gw1-run-101's suite as a record and gives GW1 a version without the dead check. This closes the conflict in the section above.
- Red: `4650e4202`, read in CI (job `benchmark`: 2825 tests, 5 errors: four modules that import `generate_gw1_v2`, and `test_cli_writes_a_loadable_schema_valid_suite` with the refusal itself). Green: the next commit. One test of the red named its second transaction without its type, which the result contract refuses; the green corrects the name, not an assertion.
- Digests: the generation at `64ba49cdb` (gw1-run-101's head) and today's are the same bytes. Files the runner may read: `b7e5722d…`; the whole tree with the ground truth: `ecd84edc…`, the `tree_sha256` that `benchmark/replay/gw1_inputs.json` already holds. The runner never opens the ground truth (INV-22), so its digest leaves it out and the generator's test pins it.
- Hand mutants, 13 of 13 caught: a frozen suite runs; its digest is not checked; the loader ignores the refusal; every replayed suite is exempt; no exemption; the replay command reads any copy; a frozen suite is scored; v2 keeps the forbid; v2 drops every forbid; v2 under v1's version; the command `gw1` writes v1; the ground truth in the runner's digest; a second write not scored.
- Boundaries: a changed byte, an added file, a missing file, another seed, another suite id over v1's cases, an empty forbid list, every other write and prohibited capability of both packs.
- Try to break it: renaming a suite `gw1-v1` gives it no exemption, the digest does; asking for a replay gives another suite none, its id does; a hand-made subset of v1 is not made by the repository's tool.
- Risks: the scorer itself takes case files, not a suite, so someone who copies v1's cases by hand can still score them. The subset step, the only one the workflow uses, refuses.
- Not covered by v2, as in v1 (no scoring rule may change here): a second hold that was dispatched and that the target never applied has no effect to count. The judge compares writes by the target's effects.
- Debt entries: none. Conflicts raised: none open.

## Pre-work for the next agent
- Exact next step: the wording of `.github/workflows/bench-gw1-stack.yml` still says `gw1-v1` in step names and comments; its command `gw1` now writes `gw1-v2`. The file is not on this card.
- Open questions (owner): none.
- Files to read first: `benchmark/runner/frozen.py`.
- Do not touch: gw1-run-101, `gw1_inputs.json`, `gw1_acct_inputs.json` (pinned to v1; the inputs are the same), held-out and oracle material.
