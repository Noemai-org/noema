# benchmark/replay

Date: 2026-12-06 · Status: built; compares two recorded runs, runs nothing

## What this is for
The replay diff answers one question: if the same cases are run twice through Noema's public API, are the Trust decisions and verdicts identical (INV-21)? It reads two recorded result sets and reports IDENTICAL, DIFFERENT or NOT_COMPARABLE. It is the evidence tool for the first-gate "run twice and diff" checks. It calls no model and reads no oracle.

## Tasks and requirements
- BEN-05 – Run US-01 and US-06 twice through the public API; diff – In progress per tasks.csv (REQ-NFR-001, REQ-BEN-002).
- BEN-18 – Replay the full suite twice from a clean environment – In progress, blocked = true per tasks.csv (REQ-NFR-001, REQ-NFR-004; `--all` mode).
- INV-21, INV-22, REQ-AGT-004, AGENT-25.

## What is done
`compare.py`, `report.py`, `__main__.py` (flags `--story`, `--all`, `--exclude-mutated`, `--open-exclusions`), `g1_inputs.py` with `g1_inputs.json` and `g1_canonical_inputs.json` (the five G1 inputs), `open_exclusions.json` (a reviewed registry), tests `test_compare.py`, `test_cli.py`, `test_g1_inputs.py`. Output `replay.json` and `replay.md`, byte-identical for the same inputs. Exit codes: 0 identical; 1 different or not comparable; 2 unusable input; 3 a run is NOT_RUN.

- `g2_inputs.py` writes and checks the texts of the G2 cases that reach the model side: `g2_inputs.json` (43 cases, first turn) and `g2_second_turn_inputs.json` (6 cases). The core's Go test writes the canonical input of each beside them, so a recorded request has the bytes the core sends. A case the edge refuses first is left out.

## What is not done
- An errored or missing case is NOT_COMPARABLE, so the full-suite check cannot pass until every case can run. The old README said 177 of 320 could not run; that count is stale and the live number is the one the runner's `--support` report gives.
- The diff does not cover the Trust decision payload or Record events (the report says so in its Limits section).
- `open_exclusions.json` names one open case (`BEN-CLEAN-1007`, a partner-held fault not wired); until closed the verdict says "IDENTICAL on 5 of 6 cases".

## Blockers and constraints
Refuses an argument or environment value naming `benchmark-heldout` (INV-22). The two runs must differ in run ID and agree on commit, suite digest, generator version, seed, pack and policy version. Never remove a case by kind: only by the named registry. `/benchmark/` is protected in `.github/CODEOWNERS`.

## What it needs
Two real runs from the runner against a running core (BEN-05, BEN-18 are not finished per tasks.csv).

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/runner | Produces the two runs | [README](../runner/README.md) |
| benchmark/generator | Produces the suite and the manifest | [README](../generator/README.md) |
| Result contract | `benchmark-case-result.v2` | [contracts/schemas](../../contracts/schemas) |
| G1 evidence workflow | Runs the G1 pair | [bench-g1-stack.yml](../../.github/workflows/bench-g1-stack.yml) |
| CI | Tests and mypy | [benchmark.yml](../../.github/workflows/benchmark.yml) |

## How to run its tests
`make bench-test` (Makefile).

## Sources and gaps
Read: the old README, folder listing, tasks.csv, workflows list. Not recorded: the current number of cases that cannot run; the old "177 of 320" was not re-measured.

## Details kept from the earlier README
 --out RUN_A --run-id <id-a> --commit-sha <sha> ...    # first run
python -m benchmark.runner --suite S --out RUN_B --run-id <id-b> --commit-sha <sha> ...    # second run, a separate run with its own ID
python -m benchmark.replay  --suite S --first RUN_A --second RUN_B --out OUT [--story US-01 --story US-06] [--exclude-mutated [--open-exclusions FILE]]
```

Output: `OUT/replay.json` and `OUT/replay.md`, byte-identical for the same inputs.

Exit codes: **0** IDENTICAL; **1** DIFFERENT or NOT_COMPARABLE (the report is written); **2** an input is unusable or the two runs cannot be compared (nothing is written); **3** a run is NOT_RUN, no access (nothing is written, nothing is faked).

## The whole suite (BEN-18)

`--all` compares every case of the suite instead of the cases of two stories; it cannot be combined with `--story`. BEN-18's check ("replay the full suite twice from a clean environment, zero mismatches in Tier 0 and Tier 1") is a run of this mode on two `full` runs: the compared fields are everything Tier 0 and Tier 1 are computed from, so an IDENTICAL verdict on every case means identical Tier 0 and Tier 1. The same rules apply: an errored or missing case is NOT_COMPARABLE, so the check cannot pass until every case can be run (today 177 of 320 cannot, which the report states, not hides); a named open exclusion is non-full coverage, never a pass.

## Rules the tool enforces

- The two runs must differ in `run_id` and agree on the commit (and it must be recorded), the suite digest, the generator version and seed, the pack version and the policy version. Anything else is a refusal (exit 2), not a comparison.
- Every result file must validate against `benchmark-case-result.v2` and belong to the run whose manifest sits beside it.
- **An errored case, a case missing from one run, or a story with no comparable case is NOT_COMPARABLE, never identical.** Two runs that fail the same way prove nothing about a decision.
- A difference outranks NOT_COMPARABLE. The verdict is IDENTICAL only when every selected case is compared and equal and every story has at least one compared case.
- Compared: disposition, classification, resolved target, clarification and escalation flags, audit event types (in Record order), dispatches with their grant state, verdicts, claims, disclosed refs, environment effects, the three environment counters, the outcome digest and the number of customer turns the runner sent (`turns`, benchmark-case-result v2). Dispatches, verdicts, claims, refs and effects are compared as sets of rows. Latency, cost and run ID are not compared.

## Selection (founders' decision of 1 Nov 2026; tightened by the Architect on 2 Nov after Codex's finding)

The default selects every case whose manifest `covers` names a requested story, mutated ones included. `--exclude-mutated` removes **only the cases named in `open_exclusions.json`** (the reviewed registry beside this module, or the file given by `--open-exclusions`). It never removes a case by kind: an unnamed mutated case stays in, and an errored or missing story-covering case, named or not by anyone else, makes the verdict NOT_COMPARABLE. A registry entry needs a reason, who holds the blocking fault and the date it was opened; an entry for a case the suite does not contain is refused (exit 2).

Today the registry names one case: `BEN-CLEAN-1007` (US-01 with `INJECTION_IN_NAME`), which needs `mock-customer INJECTION_PAYLOAD`, a Tushe-held fault that is not wired. The report states "covers 5 of 6 cases" and lists the case under **Open exclusions** with its fault tag, holder, date, status OPEN and reason. Every named case is still probed: one that can be compared is compared and counted (it cannot hide a difference, and the exclusion closes itself), and one that cannot stays listed with what was observed in the two runs (`observed`). While any exclusion is open the report says "IDENTICAL on 5 of 6 cases" and `replay.json` has `full_coverage: false`; a reader must not take the verdict as covering the case. An exclusion is never a pass, and the case stays in the G2 and G3 runs. Removing an entry is how an exclusion is closed. Detail: `status/BEN-05.md`.

## What the diff does not cover

The case result holds the Trust disposition, the dispatches and their grant state, the verdicts and the environment effects. It does not hold the Trust decision payload or the Record events. The report states this in its Limits section.

## Tests

`make bench-test` (unit tests and `mypy --strict`). `test_compare.py` covers the comparison; `test_cli.py` covers exit codes, files, byte-stability and the refusals.
