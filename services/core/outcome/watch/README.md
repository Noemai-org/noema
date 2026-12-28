# services/core/outcome/watch

Date: 2026-12-06 · Status: empty boundary package (`doc.go` only)

## What this is for

This package is reserved for durable outcome watches with deadlines, so a pending outcome is checked again later and never silently collapses into a terminal state. Nothing is built in it. The verifier stores a watch row today; the scheduling (a Temporal workflow with a Postgres fallback) is not built.

## Tasks and requirements

- OUT-03 – Temporal workflows: outcome watch (schedule, time limit), confirmation expiry, recovery, callback ... – tasks.csv says Backlog
- STM-02 – Pending or unknown never collapses into a terminal state – tasks.csv says Backlog
- PERD REQs in `doc.go`: REQ-VER-004, REQ-STM-002. SoT: INV-30 (Temporal is never authoritative).

## What is done

- `doc.go` states the boundary: may import `platform/*` and `internal/contracts`, and workflows only through an interface.
- The watch row write exists in `outcome/store` and `outcome/verifier/watch.go`.

## What is not done

- No Go code beyond `doc.go`. OUT-03 is Backlog in tasks.csv; STM-02 is Backlog. No importer.

## Blockers and constraints

- The import rules in `outcome/doc.go`: Outcome may import `platform/*`, `internal/contracts` and `evidence` for its own reads; it must never import `trust` or `execution` internals, a model or provider client (INV-01, SoT §51). The verifier must not import anything under `trust/` or `evidence/` (the verifier-independence lint, INV-04). The CI check is `arch-lint.yml`.
- Must never hold authoritative state in Temporal (INV-30), collapse a pending state into a terminal one, or execute.
- Workflow code does no I/O.

## What it needs

- The Temporal workflow task (OUT-03) and the fallback sweeper (REQ-VER-004).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| outcome/verifier | writes the watch row | [services/core/outcome/verifier/README.md](../verifier/README.md) |
| outcome/store | stores it | [services/core/outcome/store/README.md](../store/README.md) |
| workflows | Temporal workflows | [services/core/workflows](../../workflows) |
| Outcome root | parent | [services/core/outcome/README.md](../README.md) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

No test command found (no tests in this package).

## Sources and gaps

- Read: `doc.go`, importer grep, tasks.csv.
- Not recorded: a schedule for OUT-03.
