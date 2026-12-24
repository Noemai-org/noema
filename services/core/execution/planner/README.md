# services/core/execution/planner

Date: 2026-12-23 · Status: built: plan construction, the canonical plan hash, and the path check over the Action Graph (PLN-03)

## What this is for

A plan is the list of steps Noema will take for one decision. This package builds a plan only from registered, non-prohibited capabilities and gives it a canonical hash (SHA-256 of the canonical JSON form). The hash binds the plan to the grant. It holds the steps to the pack's Action Graph: a plan is a path of the graph or there is no plan.

## Tasks and requirements

- PLN-01 – Deterministic Planner and canonical plan hash – tasks.csv says In progress (blocked: true)
- PLN-02 – Compound requests: planned within scope only – tasks.csv says Backlog (blocked: true)
- PLN-03 – The planner selects a path through the graph: every plan step is a node reached through a declared ... – tasks.csv says Backlog (blocked: true)
- PCK-04 – Action Graph verification: confirm the pack's graph has real nodes and edges with preconditions ... – tasks.csv says Done
- PERD REQs in code: REQ-PLN-001, REQ-PLN-002, REQ-PLN-003, REQ-AG-001, REQ-AG-003. SoT: INV-18, INV-05.

## What is done

- `New(reg, graphVersion, intentNode, specs)` builds a `plan.v1` document; every capability must resolve through `registry`; params are strings, integers, booleans and null only (`planner.go`).
- `Plan.Hash` and `HashDocument` give `plan_hash` as `sha256:<64 hex>`; the zero `Plan` has no hash.
- Tests: `planner_test.go`; `property_test.go` (rapid): same inputs give the same hash whatever the map order, and any field change changes it.
- `NewPath(reg, PathRequest)` builds a plan that is a path of the graph (`path.go`, REQ-AG-003). Every step is a declared root or comes after every node it depends on; a step listed before one it depends on is moved after it, and otherwise the order given is kept. A gap, a missing edge, a cycle, a repeated or undeclared node gives `ErrNotAPath` and no plan. Example: for the graph a, b (depends on a), c (depends on b), the steps `c, a, b` plan as `a, b, c`; the steps `a, c` are refused.
- `PathRequest.Continuation` is the one next step after a verified one (A1258): the step before it has run and is not in the plan. The planner has no execution history, so this is the caller's claim.
- `Plan.Admissions()` says, for each step, whether it is a root or which declared edges admitted it, and whether the claim above was relied on. It is not in `plan.v1`, is not hashed and is not stored.
- Tests: `path_test.go` (a rapid property over random graphs, the refusals, and a check that no product code builds a plan with `New`, which does not see the graph).
- Used by `orchestrator/portadapters/trust` (`planner.NewPath` is the default build function), by the plan source in `cmd/core`, and by `internal/vectors` (hashes only).

## What is not done

- The signature `plan(intent_node, disposition, ...)` of REQ-PLN-001 and `PLAN_PRECONDITION_UNMET`: which steps may run is decided before the planner, by `portadapters/runnable`; the planner evaluates no predicate.
- Storing the admitting edge (REQ-AG-003, "the plan records"): `plan.v1` has no member for it, and where it is stored is an open decision (`status/PLN-03.md`).
- Storing the plan and the `PLAN_CREATED` event are Trust's (see `trust/recorder`).

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- No model: deterministic only (INV-01). The planner imports neither Trust nor Outcome. INV-18: a plan holds only registered, non-prohibited IDs.

## What it needs

- A decision on where the admitting edge is stored.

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
