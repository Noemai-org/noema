# services/core/outcome/predicate

Date: 2026-12-06 · Status: built: binds outcome definitions to the shared predicate language

## What this is for

Outcome definitions in a pack say when an action counts as achieved, using a predicate. This package loads a pack's descriptors, variables and outcome definitions and type-checks every success predicate when the pack loads, so a bad predicate fails at start and not at verification time. The language itself is `internal/predicate`; this package adds no second language.

## Tasks and requirements

- OUT-02 – Predicate language v1 complete: case exists by key, status set, owner queue equals, attachment hash ... – tasks.csv says Done
- OUT-01 – Outcome Verifier: settle window – tasks.csv says Done
- PERD REQ: REQ-VER-002. SoT §43.7 (expression language).

## What is done

- `LoadPack(raw)` and `Compile(src, scope)` in `pack.go`.
- Tests: `pack_test.go`, `outcomes_eval_test.go` (the fintech outcomes), `all_packs_eval_test.go` (every pack under `packs/`). A new pack, or a new outcome, fails the last one until it has a true and a false case in `packs/tests/outcome_cases/<pack file name>`.

## What is not done

- Nothing recorded as open in this folder.

## Blockers and constraints

- The import rules in `outcome/doc.go`: Outcome may import `platform/*`, `internal/contracts` and `evidence` for its own reads; it must never import `trust` or `execution` internals, a model or provider client (INV-01, SoT §51). The verifier must not import anything under `trust/` or `evidence/` (the verifier-independence lint, INV-04). The CI check is `arch-lint.yml`.
- May import `internal/predicate`, `internal/contracts` and `platform/config` only (`doc.go`); it must never define a second language or evaluate with different semantics.

## What it needs

- Pack outcome definitions.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| outcome/verifier | evaluates the compiled predicate | [services/core/outcome/verifier/README.md](../verifier/README.md) |
| outcome/store | loads the pack through it | [services/core/outcome/store/README.md](../store/README.md) |
| internal/predicate | the language | [services/core/internal/predicate](../../internal/predicate) |
| packs | outcome definitions | [packs](../../../../packs) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test ./outcome/predicate/` (the command in the earlier `outcome/README.md`, which runs against a real PostgreSQL through `internal/testpg`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). No database needed.

## Sources and gaps

- Read: `doc.go`, `pack.go` heads, tests, importers.
- Not recorded: the outcome definition schema details.
