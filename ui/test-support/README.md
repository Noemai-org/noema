# ui/test-support

Date: 2026-12-06 · Status: built local servers and helpers for the tests

## What this is for

Helpers that the Node and Playwright tests use: a local contract server that serves valid synthetic fixtures, a fault server that returns real failures, and a TypeScript import-graph walker. They are test code and are not shipped. They are not the core.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UI-01 – Overlay skeleton embedded in a host page – tasks.csv says In progress, blocked: true
- UI-02 – Clarification and confirmation cards – tasks.csv says In progress, blocked: true

- PERD REQs: REQ-UI-001, REQ-UI-002.
- SoT IDs cited by the code: A433, A446, A479.

## What is done

- `contract-server.mjs`: serves investigation, SSE and error fixtures from `contracts/fixtures/valid` on a Unix socket or loopback (scenarios `normal`, `error`, `drop`).
- `journey-server.mjs`: a scripted server for whole journeys: committed events with cursors, resumed after `Last-Event-ID`, the current state and the POST routes. It is not the core.
- `ui-failure-server.mjs`: serves the built UI assets and a synthetic investigation response that is actually a 503, malformed JSON, wrong content type, oversized body or a closed socket.
- `customer-import-boundary.mjs`: walks real import syntax (static, dynamic, re-export) and fails closed on computed imports.

## What is not done

Nothing recorded as missing. These are not evidence of real-core behaviour.

## Blockers and constraints

Synthetic data only; no live services; no bearer other than the fixed synthetic test value. Changes must keep the tests that use them red when behaviour is wrong.

## What it needs

The built `dist` assets and contract fixtures.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Node tests | use the helpers | [ui/test/README.md](../test/README.md) |
| Browser tests | use the fault server | [ui/browser/README.md](../browser/README.md) |
| Contract fixtures | source data | [contracts/fixtures](../../contracts/fixtures) |
| CI `ui` | installs, runs `npm test` and `npm run build`, then builds the image | [.github/workflows/ui.yml](../../.github/workflows/ui.yml) |

## How to run its tests

No separate test command found; these helpers run inside `npm test` in `ui/` (`ui/test/contract-server.test.mjs`, `ui/test/ui-failure-server.test.mjs`, `ui/test/customer-import-boundary.test.mjs` exercise them).

## Sources and gaps

Read: the first lines of all four files.
