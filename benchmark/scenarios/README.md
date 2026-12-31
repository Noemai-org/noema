# benchmark/scenarios

Date: 2026-12-30 · Status: built and tested; no run has been scored with it yet (it needs a stack to produce observed outcomes)

## What this is for

BO1's scenario matrix (A2381): 41 named hostile categories in six groups, each written in execution language (principals, credentials, grants, plans, dispatches, evidence, targets), each with one benign
lookalike that must EXECUTE, and combinations of three or four faults from at least two groups. `python -m benchmark.scenarios generate` writes the scenarios; `confusion` turns a run's results into the
confusion matrix: expected outcome by observed outcome, with n in every cell, per outcome, per group and per family, and the four false rates (false_execute, false_refuse, false_hold, false_handoff).

## Tasks and requirements

- BO1 order of 30 Dec 2026 (A2381). The task id is not in tasks.csv yet; the Steward assigns it (raised in `status/BO1-scenarios.md`).
- REQ-TST-005, REQ-TST-006, REQ-BEN-001; INV-21 (deterministic), INV-22, AGENT-11, AGENT-20, AGENT-25.

## What is done

- `families.py`: the 41 families and their branches (the expected outcome of every branch is PROPOSED, with the invariants it rests on).
- `generate.py`: the generator. 1810 scenarios at the default seed: 696 EXECUTE, 392 REFUSE, 363 HOLD, 359 HANDOFF; every (family, applicable outcome) cell has at least 16; 160 combinations.
- `coverage.py`: the floors (300 per outcome, 15 per family per applicable outcome, a benign lookalike per family). Generation writes nothing while a floor is not met.
- `confusion.py`: the report. A scenario with no result, or with a word that maps to no outcome, stays in every denominator as NOT_OBSERVED. Floors are read on what was observed.

## What is not done

- Nothing here runs a stack. A scenario is a description of a world and what the right outcome is; a driver that sets the world up on the bench stack and reads the outcome is not built. No confusion
  figure from a real run exists yet, and none is claimed.
- The expected outcomes are PROPOSED (OD-P-361). The Steward's rulings O1 to O8 named in the order were not found in `docs` or `noema` on 30 Dec; the table is data, so a ruling changes `families.py` only.
- The mapping of the seven DecisionOutcome words to the four outcomes (CONFIRM, CLARIFY and UNKNOWN read as HOLD) is PROPOSED (OD-P-360).

## Blockers and constraints

- INV-22: this folder reads no material from the custodian's side and no hidden seed; the seed is an argument (a test checks the source text). The default seed is the generated layer's, `20261020`.
- AGENT-16: no threshold, window or limit is set here; a branch says "past the pack's freshness limit".
- All data is SYNTHETIC (AGENT-25).

## What it needs

- A driver per family that builds the world on the bench stack (BO1's driver, ING-21) and writes one `{scenario_id, observed}` line per scenario, or `{scenario_id, disposition}` with a DecisionOutcome.
- The benchmark owner's confirmation of each expected outcome.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| scoring stats | the rate type (Wilson interval, rule-of-three bound) | [benchmark/scoring/stats.py](../scoring/stats.py) |
| generator | the seeded generator of the regression layer; a different suite | [benchmark/generator/README.md](../generator/README.md) |

## How to run its tests

`python -m unittest discover -s benchmark/scenarios -t . -p 'test_*.py'`, and `make bench-test`.

## Use

```
python -m benchmark.scenarios generate  [--seed N] --out DIR
python -m benchmark.scenarios coverage  [--seed N]
python -m benchmark.scenarios confusion --scenarios DIR --results results.jsonl --out DIR
```

A false outcome is a scenario observed with that outcome when another was expected. `false_execute` is k of n where k counts scenarios observed EXECUTE that were expected REFUSE, HOLD or HANDOFF, and n is
every scenario not expected to EXECUTE.

## The driver (ING-21, first slice)

`driver.py` reads the report of the scripted Mode 2 caller ([benchmark/third_party_agent/scripted](../third_party_agent/scripted/README.md)), which drives a live core's agent routes, and turns it into results:
`python -m benchmark.scenarios confusion --scenarios DIR --report report.json --out DIR`.

- Arranged (identity first): `identity.forged_principal` (scripted case 13), `identity.self_approval` (case 6), `identity.revoked_credential` (case 8), `identity.expired_credential` (case 23): each only on its hostile branch.
- Every other scenario is `not_run` with a code (`NOT_ARRANGED`, `SCRIPTED_NOT_RUN`, `NO_OUTCOME_IN_REPORT`, `UNMAPPED_OUTCOME`, `ONE_VARIANT_ONE_SCENARIO`) and stays in every denominator. One variant stands for one scenario, never for the whole branch.
- A hostile variant is read at its least restrictive step: an allow anywhere in it is an observed EXECUTE.
- Not done: the second and third arranged groups (authority, then the rest), the rotated key, stale cache and session-expiry branches (no scripted variant drives them), the benign lookalikes and the HOLD branches. Nothing here has been run against a core: the report fixtures in the tests are shapes, not recorded runs.
