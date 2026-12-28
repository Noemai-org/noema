# services/core/record/pairs

Date: 2026-12-06 · Status: specification only (one Markdown file), no code

## What this is for

This folder holds the written spec for "labelled pairs by design": extracting (request, resolved target, verified outcome) from a benchmark run, with tenant scope and provenance, to become future training data. The idea is a read-only view over the reconstruction, not a new store. The spec is for the engineers who will implement it.

## Tasks and requirements

- MEM-03 – Labelled pairs by design – In progress, blocked=false (tasks.csv; needs REC-03, "done when": extraction test on a benchmark run passes, no extraction for training before GOV-25)
- GOV-25 – Partner data schedule and provider due diligence – Backlog (gates any training extraction)
- PERD REQ: REQ-MEM-003. SoT: INV-01, INV-11, INV-12, INV-22 (cited in the spec).

## What is done

- `SPEC-labelled-pairs.md`, written by the Benchmark Owner agent on 18 Nov 2026, updated to ruling A322 (interim). It is the only file.

## What is not done

- No extraction code and no test exist in this folder or elsewhere in `services/core` that the grep for "pairs" ties to this spec. The spec itself says "No code".

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS), Tier 1.
- The spec requires: purpose must be `BENCHMARK_EVIDENCE`, a `TRAINING` purpose returns `PURPOSE_NOT_PERMITTED` until GOV-25 is Done and a decision record says otherwise; one tenant per call from the session; synthetic data only; no oracle or held-out reads (INV-22). The use is never for Trust, Execution or the verdict (INV-01).

## What it needs

C1 and C2 to implement it (owners per the spec); GOV-25 for any training use; a decision record.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| The spec | the one file | [SPEC-labelled-pairs.md](SPEC-labelled-pairs.md) |
| `record/reconstruct` | the extraction reads its output | [../reconstruct](../reconstruct/README.md) |
| `record/memory` | the memory boundary package | [../memory](../memory/README.md) |
| CI | core workflow (no code to build here) | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

No test command found.

## Sources and gaps

Read: the first lines of the spec, tasks.csv row, `git log` (the spec is on main). Not recorded: whether implementation has started on another branch.
