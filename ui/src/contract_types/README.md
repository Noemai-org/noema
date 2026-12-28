# ui/src/contract_types

Date: 2026-12-06 · Status: generated code, committed; not edited by hand

## What this is for

Generated TypeScript types and parsers for the contracts the UI reads. The UI parses every response and every server-sent event with these before it shows anything, so it shows only what a contract admits (PERD §40.4). Nothing here is written by hand.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- CON-03 – Codegen to Go and Pydantic – tasks.csv says Done, blocked: false
- UI-01 – Overlay skeleton embedded in a host page – tasks.csv says In progress, blocked: true
- UI-02 – Clarification and confirmation cards – tasks.csv says In progress, blocked: true
- UI-03 – Evidence panel – tasks.csv says In progress, blocked: true
- UI-05 – Benchmark inspector – tasks.csv says Backlog, blocked: true

- PERD REQs: REQ-UI-001, REQ-API-001.
- SoT IDs cited by the code: AGENT-15, INV-12, INV-22; A250, A258, A433, A435 (named in the earlier README).

## What is done

Four entry points (`customer.ts`, `operator.ts`, `benchmark.ts`, `approver.ts`) plus the shared runtime and one module per contract; no `index.ts`.

### Detail kept from the earlier README

Generated TypeScript types and parsers for the contracts the UI reads (REQ-UI-001, REQ-API-001, AGENT-15). **Nothing here is edited by hand**: `python3 -I tools/codegen/generate.py --write` regenerates it from `contracts/schemas`, and `--check` (run by CI) fails when a file differs or was added by hand.

- Which contracts: `tools/codegen/ts.json` (the roots the UI reads); the contracts they refer to are generated with them.
- `parseX(value: unknown): X` for every type: it refuses what the schema refuses at the shape and at the bounds a parser can hold (JSON types, required and unknown members, enums, constants, whole-string patterns, string lengths in code points, number bounds, list lengths, `oneOf`) and at the conditional rules of the schema (`prefixItems`, `allOf`, `if`/`then`/`else`, `not`, `anyOf`, `contains`; written as checks, see `tools/codegen/README.md`). A `ContractError` names the place and the rule, never the value.
- The UI parses every response and every SSE event before it shows anything, so it shows only what a contract admits and never anything outside it (PERD §40.4).
- Tests: `ui/test/contracts.test.mjs` runs every valid and invalid fixture of the customer and operator contracts through the parsers: every valid one parses and every invalid one is refused (noema#682), `ui/test/benchmark_contracts.test.mjs` does the same for `scorecard-view.v1`, and `ui/test/approver_contracts.test.mjs` for `confirmation-answer.v1`. Run: `cd ui && npm test`.
- Entry points (A258): import from `customer.ts` in a customer-facing page (the four public contracts and `errors.v3`) and from `operator.ts` only in the operator and auditor UI (adds `reconstruction.v3` and `record-event.v3`, which carry `tenant_id`, the full events and their hashes). `benchmark.ts` is the third, for the benchmark UI (`ui/bench`, REQ-UI-004) only: it parses `scorecard-view.v1` (the approved aggregate view of a run, A250: counts and rates, no case id, no failure list, no oracle or held-out reference, INV-22) and imports nothing but the runtime and that view; no customer or operator entry point reaches it, and it reaches none of theirs (`tools/codegen/test_codegen.py`, `ui/test/benchmark_contracts.test.mjs`). There is no `index.ts`.
- The fourth entry point, `approver.ts` (noema#760, after #758): it parses `confirmation-answer.v1`, the closed `{request_id, response}` body an approver sends (identity is never in the body, INV-12; ACCEPT leads to a fresh Trust evaluation, not a grant, INV-25). It imports the runtime, that one module and the two shared definition files it refers to (`common_v1`, `enums_v1`); no other entry point reaches it, and no page of the build reaches it, directly or through another module (`ui/test/approver_contracts.test.mjs` and `ui/test/confirmation_answer_customer.test.mjs`). A433: a customer answers a SELF confirmation, so `customer.ts` (and `operator.ts`, which holds the customer set) also exports `confirmation-answer.v1`; `ui/src/confirmation.ts` parses an answer for a given path id and refuses a body whose `request_id` is another request.

## What is not done

The benchmark entry point has no page that uses it yet (`ui/bench` is empty).

## Blockers and constraints

Regenerate with `python3 -I tools/codegen/generate.py --write`; CI runs `--check` and fails on any difference or hand-added file. The entry-point isolation rules are tested (`ui/test/benchmark_contracts.test.mjs`, `approver_contracts.test.mjs`, `confirmation_answer_customer.test.mjs`, `customer-import-boundary.test.mjs`). `/contracts/` is protected in CODEOWNERS.

## What it needs

Contract changes follow AGENT-15 (version bump, migration note, regenerated types).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Codegen | generator and README | [tools/codegen/README.md](../../../tools/codegen/README.md) |
| Contracts | source schemas | [contracts/README.md](../../../contracts/README.md) |
| UI tests | fixtures run through the parsers | [ui/test/README.md](../../test/README.md) |
| CI `ui` | installs, runs `npm test` and `npm run build`, then builds the image | [.github/workflows/ui.yml](../../../.github/workflows/ui.yml) |
| CI `contracts` | codegen check | [.github/workflows/contracts.yml](../../../.github/workflows/contracts.yml) |

## How to run its tests

From `ui/`: `npm test` (see the tests listed above).

## Sources and gaps

Read: the old README (kept), tasks.csv. Not re-verified: the list of contracts in `tools/codegen/ts.json`.
