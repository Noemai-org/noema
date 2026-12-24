# services/core/trust/policystore

Date: 2026-12-06 · Status: built (slice 1): published policy versions and the active version

## What this is for

When a tenant publishes a policy version, this package records it and answers which version is active. The Record keeps the hash of the policy document. Publishing does not void grants already issued; Execution voids them at spend time (Founder decision D8, 7 Nov 2026, as cited in `doc.go`). The policy publication command and the intake adapters use it.

## Tasks and requirements

- TRU-08 – Policy publication does not void grants eagerly (Block D, D8 – tasks.csv says In progress (blocked: true)
- TRU-02 – Gate order T1 to T15 with evaluation trace – tasks.csv says Done
- PERD REQs: REQ-TRU-005, REQ-OPS-003 (in part), REQ-TRU-004, REQ-TRU-007, REQ-AUD-001, REQ-AUD-003, REQ-SEC-004.

## What is done

- `Store.Publish`, `Active` (`store.go`) and `Published` (`published.go`); typed errors with fixed public text.
- Only the operations path publishes (SEC-04, A1963, migration 0078): `Publish` calls `policy_publish_t` as the tenant's admin emitter login and answers `ErrNotOperator` for any other; `ActiveForOperator` is that login's read. Trust's login reads and cannot write a publication.
- Tests: `store_test.go`, `published_test.go`, `publisher_test.go`, `document_hash_test.go`, `event_hash_test.go`, `errors_test.go`.

## What is not done

- `doc.go` lists as not built: the composite production binder, the control-plane endpoint and the policy document store (DEBT-23, still open per that file). A binder now exists on the Execution side (`execution/ledger/binder.go`, StoreBinder).
- tasks.csv says TRU-08 is In progress, blocked true.

## Blockers and constraints

- The import rules in `trust/doc.go`: Trust may import `platform/*`, `internal/contracts` and read-only `evidence`; it must never import `execution`, `outcome`, a model, a provider or an explanation package (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Trust is deterministic, uses no model and no float for anything it decides on, and reads time only through `platform/clock` (INV-21).
- `/services/core/trust/` is a protected path in `.github/CODEOWNERS`, and it is a Tier 1 path for review (AGENTS.md section 11), so a change needs SR READY, green CI and a Founder approval.
- Only `execution_rw` writes `decision_grant.status` (`doc.go`). Tenant isolation is database-enforced (REQ-SEC-004).

## What it needs

- The migrations for the publication table (in `migrations/`); a decision on the document store (DEBT-23).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/intakeadapters | reads publications | [services/core/trust/intakeadapters/README.md](../intakeadapters/README.md) |
| cmd/policypublish | writes publications | [services/core/cmd/policypublish](../../cmd/policypublish) |
| execution/ledger | StoreBinder reads the active version | [services/core/execution/ledger/README.md](../../execution/ledger/README.md) |
| migrations | tables | [services/core/migrations](../../migrations) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test -race ./trust/policystore/` (the command in the earlier `trust/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). Tests that need PostgreSQL build a throwaway database through `internal/testpg`; they need a reachable PostgreSQL server. 

## Sources and gaps

- Read: `doc.go`, `store.go`, `published.go`, tests, importers.
- Not recorded: the current state of DEBT-23 (the register is in the docs repository).
