# services/core/platform/priorityrouting

Date: 2026-12-06 · Status: built parser with tests; no production caller

## What this is for

A pack can say, for each SLA phase it names, how urgent a case is (HIGH, NORMAL, LOW) and which owner queue it goes to. This package parses that member from the bytes `platform/packload` has already verified and hands out a read-only table (`Table.Lookup`, `Table.Phases`). It refuses a member that is not exactly its shape. The core holds no phase name, queue name or value; the pack does (INV-14). It reads no file, network or database.

## Tasks and requirements

- The source cites "PCK-09" and ruling A644 (interim, relayed, not yet committed). tasks.csv's PCK-09 is "acct pack v1: acct.cap.update_contact_channel (GUARDED_UPDATE)", status Unassessed, so the link is not confirmed.
- No other task ID found in tasks.csv, status/ or the code.
- SoT: INV-07, INV-14, INV-21. TM-25 appears in `egress`, not here.

## What is done

`priorityrouting.go`: `Parse(raw)`, `Table`, `Entry`, the closed `Priority` set, limits (at most 64 phases, notes 4000 characters), duplicate-member refusal, label must be SYNTHETIC. `priorityrouting_test.go` has 10 test functions.

## What is not done

No caller outside tests: `packload` returns the bytes in `Pack.PriorityRouting` but nothing under `cmd/core`, `trust` or `orchestrator` calls `Parse` (grep). No routing decision is built on it.

## Blockers and constraints

Standard library only. Errors never quote content (AGENT-13). Data is SYNTHETIC (AGENT-25).

## What it needs

A task that routes cases by SLA phase, and a ruling to confirm the task ID (A644 is interim).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/packload` | supplies the verified bytes | [packload](../packload/) |
| Pack data and schema | `priority_routing.v1` in the pack | [packs](../../../../packs/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./platform/priorityrouting/`.

## Sources and gaps

Read: `priorityrouting.go` header and function list, tasks.csv, import grep. Not recorded: an owning task.
