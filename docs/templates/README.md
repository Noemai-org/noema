# docs/templates

Date: 2026-12-06 · Status: two copied templates (task card, conflict block)

## What this is for
These are the templates every agent uses: the task card that opens a piece of work, and the CONFLICT DETECTED block pasted into a pull request when two sources disagree. They are copies of files in the separate `docs` repository; the original wins on any difference. Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- AGT-01 – Task-card and PR templates in both code repositories: trace IDs, module allowlist, tests-first list, faults, and the CONFLICT block – In progress, blocked true (tasks.csv)
- GOV-34 – re-point the vendored docs copies (git log "GOV-34: re-point the vendored docs copies to docs 498688d"); tasks.csv lists GOV-34 as a different plan row, so the git message and the plan row disagree.
- REQ-AGT-002, REQ-AGT-003, AGENT-26, AGENT-27.

## What is done
- [`task-card.md`](task-card.md) (PERD 61.4) and [`conflict-block.md`](conflict-block.md) (REQ-AGT-003), each starting with a comment naming the `docs` commit it was copied from (both say `e31a82f5...`).

## What is not done
- The PR template and the plan 13.1 checklist are not in this folder; they live in the `docs` repository.
- The copied commit may be older than the `docs` head; the git log mentions a later re-point to 498688d, which the file headers do not show.

## Blockers and constraints
- Never edit a copy by hand; re-point by copying the original again (the file header says so). The vendoring tools are under `tools/vendor`. `AGENTS.md` and `docs/decisions/` are Tier 1; these files are not listed as such.

## What it needs
- A re-point to the current `docs` commit when the originals change.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Vendoring tools | Re-point copies from `docs` | [`../../tools/vendor`](../../tools/vendor) |
| Docs overview | Parent | [`../README.md`](../README.md) |
| Root agent rules | Say when to use the templates | [`../../AGENTS.md`](../../AGENTS.md) |

## How to run its tests
No test command found for this folder. The vendor tools have their own tests under `tools/vendor` (not run here).

## Sources and gaps
- Read: both file headers and first lines, tasks.csv, `git log`.
- Not established: whether the headers' commit is still the one in force.
