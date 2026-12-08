# benchmark/arms/a0_naive_diag

Date: 2026-12-06 · Status: placeholder folder, README only. Arm A0 is not built.

## What this is for
This folder is reserved for comparison arm A0: a naive model, a diagnostic floor labelled "not a competitor" (PERD §50.1); it is never used in a "Noema beats" claim. Arms exist so Noema can be compared with competent alternatives on the same cases and the same oracle (the hidden ground truth the scorer checks results against). Nothing runs from here. The arm builder (role ARM, outside the build) will put the arm here, after Noema passes its own gates. See the [arms README](../README.md) for all arms.

## Tasks and requirements
- ARM-04 – see tasks.csv row – Backlog, blocked = true (tasks.csv says so; it names ARM as the builder).
- ARM-05 – independent review signs each arm off as competent – Backlog, blocked = true.
- BEN-20 – freeze the scenario pack and scoring rules, publish the arm brief – In progress, blocked = true.
- BEN-24 – comparison runs – Backlog, blocked = true.
- REQ-BEN-007 (competent, fair arms). SoT §38.5 and PERD §50 govern the comparison. INV-22 (oracle unreachable).

## What is done
Only this README. The record format for an arm exists as `contracts/schemas/arm-manifest.v1.json`.
- The `A0` label `NAIVE_DIAGNOSTIC_NOT_A_COMPETITOR` is the only one the manifest allows for this arm, and no other arm may carry it (see the [arms README](../README.md)).

## What is not done
The arm itself: there is no code, config or prompt here. The folder holds nothing else (checked with `ls`).

## Blockers and constraints

- **INV-22, REQ-AGT-004:** generated layer only. This folder never mounts, reads or infers anything from `benchmark-heldout`; held-out material is unreachable from this repository.
- No comparison arm may be built or run before G3 passes (SoT §38.5, AGENTS section 3); an agent session never builds an arm.
- The arm gets the same fixtures, instructions, adapters, auth context, capabilities, model access and time budget as Noema, and no Noema-specific information (REQ-BEN-007).
- Never mounts, reads or infers anything from `benchmark-heldout` or the oracle (INV-22, REQ-AGT-004).
- A model for this arm would be called through `providers/` only (AGENT-05); a new library needs an [OPEN] entry first (AGENT-14).

## What it needs
G3 passed, BEN-20 finished, the arm builder, an arm manifest, and the independent reviewer's sign-off (ARM-05).

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/arms | Parent index and the fair-comparison rules | [README](../README.md) |
| arm-manifest contract | Record every arm must carry | [arm-manifest.v1.json](../../../contracts/schemas/arm-manifest.v1.json) |
| benchmark/scoring | Scores arms from the same result files as Noema | [README](../../scoring/README.md) |
| CI workflow | Runs the benchmark unit tests (no arm tests exist) | [benchmark.yml](../../../.github/workflows/benchmark.yml) |

## How to run its tests
No test command found for this folder. `make bench-test` runs the whole benchmark package and finds nothing here.

## Sources and gaps
Read: the old README, `arms/README.md`, tasks.csv rows ARM-01 to ARM-05, BEN-20, BEN-24, `ls` of the folder. Not recorded: a build date for the arm.
