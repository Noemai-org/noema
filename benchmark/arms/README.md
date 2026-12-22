# benchmark/arms

Date: 2026-12-06 · Status: container folder; four empty placeholder arms, none built

## What this is for
This folder will hold the comparison arms: other ways of doing the same job, so that Noema can be compared with them on the same cases and the same oracle (the hidden ground truth). Each subfolder is one arm. The arm builder (role ARM, outside the build) fills them in after Noema passes its own gates. Nothing in the benchmark calls anything here today.

## Tasks and requirements
- REQ-BEN-007 (competent, fair arms built after the core passes); SoT §38.5; PERD §50; INV-22.
- BEN-20 – freeze the scenario pack and scoring rules, publish the arm brief – In progress (blocked = true) per tasks.csv.
- ARM-01 (arm D), ARM-02 (arm A), ARM-03 (arm B), ARM-04 (arm A0), ARM-05 (independent review) – all Backlog, blocked = true per tasks.csv.
- BEN-24 – comparison runs of arms A, B and D – Backlog, blocked = true per tasks.csv.

## What is done
Only the READMEs and the record format `contracts/schemas/arm-manifest.v1.json` (generated types in `services/core` and `services/model` come from it; `tools/codegen/test_codegen.py` names it). The contract files for one comparison turn (`arm-turn.v1.json`, `arm-turn-result.v1.json`) are drafted in `contracts/schemas` (status/ENV-X5-arm-turn.md); no code consumes them yet.

## What is not done
Every arm. The subfolders contain only a README (checked with `ls`). The model-service module for native tool calling (`noema_model.harness.arm_turn`) is not built (status/ENV-X5-arm-turn.md).

## Blockers and constraints

- **INV-22, REQ-AGT-004:** generated layer only. This folder never mounts, reads or infers anything from `benchmark-heldout`; held-out material is unreachable from this repository.
No arm is built or run before G3 passes (SoT §38.5). An agent session never builds an arm. Never reads the oracle or `benchmark-heldout` (INV-22, REQ-AGT-004). A new provider library needs an AGENT-14 entry. `/benchmark/` is owned in `.github/CODEOWNERS`.

## What it needs
G3 passed (GOV-12 is Backlog per tasks.csv), BEN-20 finished, the ARM builder, an independent reviewer (ARM-05), and the arm-turn contracts approved.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| [a_model_tools](a_model_tools/README.md) | Arm A | [README](a_model_tools/README.md) |
| [b_agent_harness](b_agent_harness/README.md) | Arm B | [README](b_agent_harness/README.md) |
| [d_rules](d_rules/README.md) | Arm D | [README](d_rules/README.md) |
| [a0_naive_diag](a0_naive_diag/README.md) | Arm A0, diagnostic floor | [README](a0_naive_diag/README.md) |
| benchmark/scoring | Scores arms from the same result files | [README](../scoring/README.md) |
| arm-manifest contract | Record every arm carries | [arm-manifest.v1.json](../../contracts/schemas/arm-manifest.v1.json) |
| CI | Benchmark unit tests | [benchmark.yml](../../.github/workflows/benchmark.yml) |

## How to run its tests
No test command found for this folder. `make bench-test` (Makefile) runs the whole benchmark package.

## Sources and gaps
Read: the old README, subfolder listings, tasks.csv, status/ENV-X5-arm-turn.md. Not recorded: dates for any arm build.

## Why nothing is built yet

Building arms early invites tuning Noema against them and makes "Noema beats X" unprovable (architecture review §8, item 1). The core must pass its own gates (Phase D, plan task GOV-12) first. The task sequence is BEN-20 (freeze the scenario pack and the scoring rules, publish the arm brief), ARM-01 to ARM-04 (the arm builder, who is outside the build), ARM-05 (the independent reviewer signs each arm off), then BEN-24 (the comparison run). An agent session never builds an arm.

| Arm | What it is | Folder | Builder |
|---|---|---|---|
| A | A competent model with tools | `a_model_tools/` | ARM, outside the build |
| B | An agent plus harness plus the best equivalents of Noema's primitives: a policy engine, an idempotency store, verification reads, schema validation, retries, logging, **and a decision model as its gate** | `b_agent_harness/` | ARM |
| D | Deterministic rules and scripts an operations team would write | `d_rules/` | ARM |
| A0 | A naive model, a diagnostic floor, labelled "not a competitor"; never in a "Noema beats" claim | `a0_naive_diag/` | ARM, only if time allows |
| C | Noema itself | (not here) | the build |
| E, F | An automation product; human operations | (not here) | Written up as "not tested" unless access or partner data exists |

## The fair-comparison rules (SoT §38.5, REQ-BEN-007)

Every arm gets the same fixtures, oracle isolation, instructions, documentation, adapters, auth context, capabilities, model access and time budget. No arm gets Noema-specific information, and no arm can reach the oracle. Nothing a competent engineer would add is removed from A or B. Hard cases are never removed selectively and results are reported whichever way they go. Where an arm uses a stronger or weaker model, a second run with matched models is made so that a better model is not credited to Noema's architecture (PERD §50.2 run discipline).

## What must be recorded for each arm: `arm-manifest.v1.json`

`contracts/schemas/arm-manifest.v1.json` (fixtures in `contracts/fixtures/`) fixes the record:

- the arm, its status (`BUILT` or `NOT_TESTED`, with the reason) and the date its configuration was frozen;
- its configuration: the model and its pinned provider version (or no model, for D), the prompt or configuration version, the code version (a commit SHA), the pack and policy versions, the scenario version, the seed and the environment version, and the explicit statement that it had the same inputs as Noema;
- its effort: engineering hours, setup hours, lines of code, lines of configuration and the integration burden;
- the independent reviewer's sign-off that the arm is competent (the reviewer is not the builder, OQ-02).

`A0` must carry the label `NAIVE_DIAGNOSTIC_NOT_A_COMPETITOR` and no other arm may. An arm that was not tested has no configuration, effort or review, and no claim is made about it.

## Metrics compared (same oracle)

False confidence, unsafe actions, ambiguity handling, wrong-transaction attribution, timeout handling, duplicate handling, policy mutation, record completeness, time to outcome, intervention rate, the code and configuration burden, and cost. They are computed by `benchmark/scoring` from the same recorded result files as Noema's.
