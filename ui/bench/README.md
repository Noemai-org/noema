# ui/bench

Date: 2026-12-06 · Status: empty placeholder

## What this is for

This folder is reserved for the benchmark view (REQ-UI-004). Nothing is built here. It would read the approved aggregate `scorecard-view.v1` through `ui/src/contract_types/benchmark.ts` and nothing else.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UI-05 – Benchmark inspector – tasks.csv says Backlog, blocked: true
- UI-06 – Benchmark inspector complete – tasks.csv says Backlog, blocked: true

- PERD REQs: REQ-UI-004.
- SoT IDs cited by the code: INV-22; A250.

## What is done

Only this README. The parser it will use exists and is tested (`ui/test/benchmark_contracts.test.mjs`).

## What is not done

The view itself (tasks.csv: UI-05 Backlog, UI-06 Backlog, both blocked).

## Blockers and constraints

Import from `benchmark.ts` only, never from `customer.ts` or `operator.ts`, and never a hand-written type of the view. Thin; no business logic.

## What it needs

BEN-16 and a route that serves the scorecard view.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Inspector | sibling placeholder | [ui/inspector/README.md](../inspector/README.md) |
| Benchmark parser | the one entry point it may use | [ui/src/contract_types/benchmark.ts](../src/contract_types/benchmark.ts) |
| Generated types | parsers every response goes through | [ui/src/contract_types/README.md](../src/contract_types/README.md) |
| Benchmark | produces the scorecard | [benchmark/README.md](../../benchmark/README.md) |

## How to run its tests

No test command found in this folder; the parser is tested by `ui/test/benchmark_contracts.test.mjs` through `npm test` in `ui/`.

## Sources and gaps

Read: the old README (its contract note is kept), tasks.csv.
