# ui/inspector

Date: 2026-12-06 · Status: empty placeholder

## What this is for

This folder is reserved for the benchmark inspector (runs, Tier 0 results first, per-family results and failure drill-down). Nothing is built here. The evidence panel (UI-03) lives in `ui/src/evidence-panel.ts`, not here.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UI-05 – Benchmark inspector – tasks.csv says Backlog, blocked: true
- UI-06 – Benchmark inspector complete – tasks.csv says Backlog, blocked: true

- PERD REQs: REQ-UI-004.
- SoT IDs cited by the code: INV-22 (no oracle or held-out reference in a view).

## What is done

Only this README. Created empty by T1 of DEC-2026-10-20.

## What is not done

Everything: runs list, Tier 0 first, per-family results, failure drill-down, curve and comparison table. tasks.csv says UI-05 and UI-06 are Backlog, blocked.

## Blockers and constraints

Thin: no business logic, only state the backend has verified. It may read only the approved aggregate view `scorecard-view.v1` (no case id, failure list, oracle or held-out reference).

## What it needs

BEN-16 (per the UI-05 row), the scorecard view served by a route, and the benchmark entry point of the generated types.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Benchmark view | sibling placeholder | [ui/bench/README.md](../bench/README.md) |
| Generated types | parsers every response goes through | [ui/src/contract_types/README.md](../src/contract_types/README.md) |
| UI (parent) | build and test | [ui/README.md](../README.md) |

## How to run its tests

No test command found.

## Sources and gaps

Read: the old README, `ls`, tasks.csv.
