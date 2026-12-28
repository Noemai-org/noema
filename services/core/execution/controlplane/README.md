# services/core/execution/controlplane

Date: 2026-12-26 · Status: built: the tenant kill switch control plane (set and clear) and the scoped brake (engage and clear)

## What this is for

The kill switch stops all writes for one tenant. This package is the one place a switch is set or cleared by a person or by the verification service, with a Record event that names who did it, in the same transaction. The caller is the control-plane listener's authenticated identity, never a value from a request body.

## Tasks and requirements

- EXE-06 – Tenant kill switch: no grant issued and no write dispatched while on – tasks.csv says Backlog
- EXE-10 – Tenant kill-switch listener (A309 – tasks.csv says Backlog (blocked: true)
- EXE-12 – N5 · Emergency brake – tasks.csv says Unassessed
- EXE-13 – N6 · Tripwires – tasks.csv says Unassessed
- SEC-04 – Control plane separated from data plane: policy publish, kill switch and key rotation only through ... – tasks.csv says Done
- PERD REQs in code: REQ-EXE-008, REQ-OPS-002. SoT: INV-03, INV-11, INV-12. Ruling A71 (cited in `doc.go` as interim, relayed, not yet committed).

## What is done

- `switch.go`: `Set` and `Clear` run as the tenant's own admin emitter login through the database function `kill_switch_apply_t`, which takes the tenant from the login only (migration 0011).
- `scope.go`: `Engage` and `Disengage` change one capability or principal scope through `kill_switch_scope_apply_t` (EXE-12; A866, A1959). A repeat writes nothing.
- `person.go`: only a person who may clear (`brake.clear`) and has a fresh sign-in clears a switch or a scope (A2268). The check is here, so a certificate alone, or a caller inside the process, cannot; a refused clear is recorded with its reason, and the person's token is spent in the transaction of the clear.
- `person.go`: a person's own act (A2165): the Record names `operator:<name>`, and the once-only ID of the person's token is spent in the transaction of the change.
- Tests: `switch_test.go`, `engage_test.go`, `disengage_test.go`, `world_test.go`.
- Importers: `cmd/ops` and `cmd/ops/opslistener`.

## What is not done

- tasks.csv: EXE-06 Backlog (blocked false) although code and `status/EXE-06*.md` exist; EXE-10 (the core learns of a change) Backlog; EXE-12 and EXE-13 (scoped brake, tripwires) Unassessed.
- No `KILL_SWITCH_*` events are emitted by `trust/recorder`; they come from here.

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Control plane stays separate from the data plane (SEC-04; REQ-SEC-006). The tenant comes from the login, never the request.
- Tier 1 and protected as for Execution.

## What it needs

- The ruling A71 to be committed; the core-side listener of switch changes (EXE-10).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| cmd/ops | hosts the listener | [services/core/cmd/ops/README.md](../../cmd/ops/README.md) |
| execution/ledger | reads the switch inside the spend | [services/core/execution/ledger/README.md](../ledger/README.md) |
| trust/recorder | refuses decisions with steps while on | [services/core/trust/recorder/README.md](../../trust/recorder/README.md) |
| migrations | the database function | [services/core/migrations](../../migrations) |
| record/chain | events | [services/core/record/chain/README.md](../../record/chain/README.md) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./execution/controlplane/` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). Tests that need PostgreSQL build a throwaway database through `internal/testpg`; they need a reachable PostgreSQL server. 

## Sources and gaps

- Read: `doc.go`, file list, importers, tasks.csv.
- Contradiction: tasks.csv EXE-06 Backlog vs the existing code and tests.
