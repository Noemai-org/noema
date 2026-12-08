# services/core/execution/planner

Date: 2026-12-06 · Status: built (slice 1): plan construction and the canonical plan hash

## What this is for

A plan is the list of steps Noema will take for one decision. This package builds a plan only from registered, non-prohibited capabilities and gives it a canonical hash (SHA-256 of the canonical JSON form). The hash binds the plan to the grant. Choosing steps from the Action Graph is not here yet.

## Tasks and requirements

- PLN-01 – Deterministic Planner and canonical plan hash – tasks.csv says In progress (blocked: true)
- PLN-02 – Compound requests: planned within scope only – tasks.csv says Backlog (blocked: true)
- PLN-03 – The planner selects a path through the graph: every plan step is a node reached through a declared ... – tasks.csv says Backlog (blocked: true)
- PCK-04 – Action Graph verification: confirm the pack's graph has real nodes and edges with preconditions ... – tasks.csv says Done
- PERD REQs in code: REQ-PLN-001, REQ-PLN-002, REQ-PLN-003, REQ-AG-001. SoT: INV-18, INV-05.

## What is done

- `New(reg, graphVersion, intentNode, specs)` builds a `plan.v1` document; every capability must resolve through `registry`; params are strings, integers, booleans and null only (`planner.go`).
- `Plan.Hash` and `HashDocument` give `plan_hash` as `sha256:<64 hex>`; the zero `Plan` has no hash.
- Tests: `planner_test.go`; `property_test.go` (rapid): same inputs give the same hash whatever the map order, and any field change changes it.
- Used by `orchestrator/portadapters/trust` (`planner.New` is the default build function) and `internal/vectors`.

## What is not done

- Choosing steps from the Action Graph (`plan(intent_node, disposition, ...)`, REQ-PLN-001) and `PLAN_PRECONDITION_UNMET`: the earlier README names them as slice 2 and tasks.csv shows PLN-01 In progress (blocked true), PLN-02 and PLN-03 Backlog.
- Storing the plan and the `PLAN_CREATED` event are Trust's (see `trust/recorder`).

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- No model: deterministic only (INV-01). The planner imports neither Trust nor Outcome. INV-18: a plan holds only registered, non-prohibited IDs.

## What it needs

- The Action Graph contract settled and a decision on slice 2 (blocker not named in tasks.csv).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| execution/registry | resolves capabilities | [services/core/execution/registry/README.md](../registry/README.md) |
| trust orchestrator adapters | build plans for T14 | [services/core/orchestrator/portadapters/trust](../../orchestrator/portadapters/trust) |
| execution/controller | checks the plan hash | [services/core/execution/controller/README.md](../controller/README.md) |
| contracts | `plan.v1` | [contracts](../../../../contracts) |
| packs | Action Graph data | [packs](../../../../packs) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./execution/planner/` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). Use `-rapid.checks=N` for a deeper run (from the earlier README).

## Sources and gaps

- Read: earlier README, `doc.go`, function list, importers, tasks.csv.
- Not recorded: how far the orchestrator plan-graph adapters (`orchestrator/portadapters/plangraphs`) cover PLN-03.
