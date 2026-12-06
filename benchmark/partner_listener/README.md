# benchmark/partner_listener

Date: 2026-12-06 · Status: empty placeholder; nothing built

## What this is for
This folder is reserved for the reference partner listener: a small receiver that stands in for a partner's endpoint to take callbacks (for example "outcome updated" messages) in the demo setup. Nothing calls it today.

## Tasks and requirements
- REQ-API-006 and REQ-API-007 (the old README). No task ID in tasks.csv lists these two REQs by themselves; OUT-05 (outcome.updated callbacks) is the nearest row by topic – Backlog, blocked = true per tasks.csv – but no file ties it to this folder, so it is not claimed.
- PERD §65.1 puts the reference partner listener in the `demo` profile.

## What is done
Only this README. The folder contains no other file.

## What is not done
The listener itself. A comment in `deploy/compose/docker-compose.yml` says the demo profile's listener does not exist yet.

## Blockers and constraints

- **INV-22, REQ-AGT-004:** generated layer only. This folder never mounts, reads or infers anything from `benchmark-heldout`; held-out material is unreachable from this repository.
Nothing held out is read (INV-22). No owner track is named in the DEC-2026-10-20 build prompt. A new service needs an [OPEN] entry and approval (AGENT-14).

## What it needs
An owner and a task card; callback contracts from the core.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| deploy/compose | Names the demo profile | [docker-compose.yml](../../deploy/compose/docker-compose.yml) |
| contracts | Callback event schemas | [contracts/schemas](../../contracts/schemas) |

## How to run its tests
No test command found.

## Sources and gaps
Read: the old README, `ls`, one grep of deploy/compose. Not recorded: an owner or task.
