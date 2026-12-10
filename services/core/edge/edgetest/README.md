# services/core/edge/edgetest

Date: 2026-12-06 · Status: test helper only; imported by test files, never by production code

## What this is for

It makes synthetic, correctly signed session tokens so tests of the edge and of the core process can act as a customer, operator, approver or auditor. The signing key is generated per test and signs nothing outside the test that made it (AGENT-25).

## Tasks and requirements

- EDG-01 – Core edge session checks – In progress, blocked=true (tasks.csv)
- No REQ or INV IDs are cited in this package's code. Related: REQ-SEC-001, INV-12 (from `edge/session`).

## What is done

- `edgetest.go` generates an ES256 (P-256) key and builds tokens. Importers found by grep: test files in `edge`, `edge/events` and `cmd/core`.

## What is not done

- No tests of its own.

## Blockers and constraints

- No production package may import it (stated in its package comment). Data is SYNTHETIC.

## What it needs

Nothing.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `edge` | tests use it | [../README.md](../README.md) |
| `edge/session` | verifies its tokens | [../session](../session/README.md) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

No test command found for this package; `go test ./edge/...` exercises it through its users.

## Sources and gaps

Read: `edgetest.go` header and imports, grep of importers. This folder had no README before.
