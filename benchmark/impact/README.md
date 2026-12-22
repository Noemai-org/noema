# benchmark/impact

Date: 2026-12-06 · Status: data file and its tests; the computation is not built

## What this is for
The IMPACT layer of the benchmark suite definition v1 answers "what would this save an operations team": resolution time, human investigation minutes, human touches, escalation rate, first-contact resolution, SLA exposure, cost per exception, backlog and customer effort. It is a modelled layer, computed from the results of other families under a published Operations Model that is identical for every arm, with a manual baseline (M0) beside it. Every figure is labelled "modelled" and shown across a sensitivity range. Founders supply the real parameter values.

## Tasks and requirements
- BEN-16 – Assemble the full suite – In progress, blocked = true per tasks.csv (the suite definition v1 work is recorded in `status/BEN-16.md`).
- REQ-BEN-001 (suite). AGENT-18 (no external number without a source).

## What is done
`operations-model.v1.json`: the Operations Model. Every parameter is `ASSUMED`: a placeholder with no source. It holds the escalation table (one row per routing destination in the pack, plus the clarification hand-off), the M0 baseline, the formulas and the sensitivity method. `test_operations_model.py` checks that an ASSUMED parameter has no source, low <= value <= high, the escalation table matches the pack's routing allowlist, and every IMPACT metric has a formula.

## What is not done
The computation itself. It needs the arm result schema, the scorer's per-case outputs and the founder's sourced values. No parameter is `SOURCED` yet (all are ASSUMED per the old README; not re-counted).

## Blockers and constraints
Nothing here is a claim about any institution (AGENT-18). A parameter becomes `SOURCED` only with a non-empty source, supplied by the founder. Do not turn an assumption into a fact (SoT section 0.2). `/benchmark/` is protected in `.github/CODEOWNERS`.

## What it needs
The founder's real values and sources; the scorer's per-case output; the arm result schema.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/scoring | Will feed the computation; holds the metric definitions | [README](../scoring/README.md) |
| benchmark/generator | Holds the suite specification (`SPEC-suite-v1.md`) | [SPEC-suite-v1.md](../generator/SPEC-suite-v1.md) |
| pack | Routing allowlist the escalation table must match | [packs](../../packs) |
| CI | Tests | [benchmark.yml](../../.github/workflows/benchmark.yml) |

## How to run its tests
`make bench-test`, or `python -m unittest benchmark.impact.test_operations_model` (old README).

## Sources and gaps
Read: the old README, folder listing, tasks.csv, status/BEN-16.md (head). Not recorded: which parameters are still ASSUMED today.
