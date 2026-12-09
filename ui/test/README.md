# ui/test

Date: 2026-12-06 · Status: built Node unit and contract tests

## What this is for

These are the fast tests of the UI's modules, run with the Node test runner before the browser tests. They check the generated parsers against every valid and invalid contract fixture, the transport and polling code against real local HTTP faults, the card and privacy rules and the import isolation between customer, operator, benchmark and approver entry points. `support/` holds a helper that follows the built module graph.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UI-01 – Overlay skeleton embedded in a host page – tasks.csv says In progress, blocked: true
- UI-02 – Clarification and confirmation cards – tasks.csv says In progress, blocked: true
- UI-03 – Evidence panel – tasks.csv says In progress, blocked: true
- UI-04 – Overlay complete – tasks.csv says In progress, blocked: true
- CON-03 – Codegen to Go and Pydantic – tasks.csv says Done, blocked: false

- PERD REQs: REQ-UI-001, REQ-UI-002, REQ-UI-003, REQ-API-001.
- SoT IDs cited by the code: A250, A258, A259, A275, A433, A446, A479, A491 (named in test files).

## What is done

About 28 files: `contracts.test.mjs`, `benchmark_contracts.test.mjs`, `approver_contracts.test.mjs`, `confirmation_answer_customer.test.mjs`, `customer-confirmation-contract.test.mjs`, `sse-reader`, `reconnect`, `polling`, `investigation-client`, `conversation-start`, `card-submit`, `cards`, `privacy`, `digit_run_vectors`, `module_graph`, `customer-import-boundary`, `push-to-talk`, `evidence-panel`, `verified`, `tokens`, `build`, and others. `support/module_graph.mjs` reads the built JS and lists the modules a module reaches through relative imports (computed imports fail closed).

## What is not done

Browser-level behaviour is under `ui/browser`. No physical device. A failing-first CI red is not recorded for every file (see the status notes).

## Blockers and constraints

Tests use synthetic data only. The scanner is a test aid and cannot prove arbitrary text safe. Shared digit-run vectors in `contracts/fixtures/digit_run_vectors.json` keep the UI scan aligned with the core and the model service.

## What it needs

A prior `npm run build` (the test script runs it first); the contract fixtures under `contracts/fixtures`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| UI (parent) | build and test | [ui/README.md](../README.md) |
| Test support | servers used by these tests | [ui/test-support/README.md](../test-support/README.md) |
| Contract fixtures | valid and invalid fixtures | [contracts/fixtures](../../contracts/fixtures) |
| Digit-run vectors | shared vectors | [contracts/fixtures/digit_run_vectors.json](../../contracts/fixtures/digit_run_vectors.json) |
| Generated types | parsers every response goes through | [ui/src/contract_types/README.md](../src/contract_types/README.md) |
| CI `ui` | installs, runs `npm test` and `npm run build`, then builds the image | [.github/workflows/ui.yml](../../.github/workflows/ui.yml) |

## How to run its tests

From `ui/`: `npm test` runs everything; `node --test test/<file>` runs one file after `npm run build`.

## Sources and gaps

Read: the file list, line counts, test headers sampled, status/UI-*.md. `test/support` has one file and is described here rather than given its own README (it is test code, kept short).
