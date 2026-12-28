# benchmark/reports

Date: 2026-12-06 · Status: empty placeholder; reports are written elsewhere

## What this is for
This folder was reserved for the machine-readable run manifest and the human report. Today the scorer writes the report and the runner writes the run manifest into the output folder (`benchmark/out/...`, git-ignored), so nothing is stored here.

## Tasks and requirements
- REQ-BEN-004, REQ-BEN-008 (old README). BEN-27 – Release evidence bundle – Backlog, blocked = true per tasks.csv. BEN-12 – G2 table – In progress, blocked = true per tasks.csv.

## What is done
Only this README (checked with `ls`). Reports come from `benchmark/scoring` and `benchmark/runner`.

## What is not done
No file of its own. The release evidence bundle (BEN-27) is not built.

## Blockers and constraints

- **INV-22, REQ-AGT-004:** generated layer only. This folder never mounts, reads or infers anything from `benchmark-heldout`; held-out material is unreachable from this repository.
Every number shows its n, how the cases were generated, the conditions and the bound. Nothing held out (INV-22, REQ-AGT-004). Publication goes through `benchmark/publication`.

## What it needs
A decision to keep or retire the folder; not recorded.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/scoring | Writes the scorecard and report | [README](../scoring/README.md) |
| benchmark/runner | Writes the run manifest | [README](../runner/README.md) |
| benchmark/publication | Checks numbers before release | [README](../publication/README.md) |

## How to run its tests
No test command found.

## Sources and gaps
Read: the old README, `ls`, tasks.csv. Not recorded: why the folder was kept.
