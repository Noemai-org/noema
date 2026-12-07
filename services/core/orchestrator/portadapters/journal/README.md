# services/core/orchestrator/portadapters/journal

Date: 2026-12-06 · Status: built and composed in cmd/core

## What this is for

The Record-backed `Journal` the write runner asks: "what does the Record hold for this grant?" It reads GRANT_SPENT and DISPATCH_ATTEMPTED events for one grant, as the tenant's `record_read` login, in a read-only transaction, and verifies the chain from the start before believing it. A chain that does not verify is an error, never an empty answer. Package name is `journalport`.

## Tasks and requirements

- STM-03 – Composition and orchestrator write path for US-01 and US-06 through the core – Backlog (blocked=true) per tasks.csv. Code cites STM-03, A204, REQ-AUD-003.

## What is done

- `port.go`: `Port.Progress(ctx, session, investigationID, grantID)`; refuses a missing deadline and an unusable port before touching the database.
- `port_internal_test.go`: unusable port, no deadline, database that cannot begin (an error, never empty progress), idempotency key of a payload.
- Composed in `cmd/core/compose_surfaces_journal.go`.

## What is not done

- Only the unit-level tests listed above are in this folder (no database test here).
- tasks.csv shows STM-03 as Backlog; the adapter is in use by `cmd/core`.

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- Writes nothing and holds no credential. The Record is the truth (REQ-AUD-003); a failed chain verification is never "no progress".

## What it needs

- A Record read login per tenant (`record_read`) from the composition; the chain verifier in `record/chain`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| orchestrator | the package whose port this folder fills | [services/core/orchestrator](../..) |
| record/chain | chain read and verification | [services/core/record/chain](../../../record/chain) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/portadapters/journal/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: `port.go` package comment, `port_internal_test.go` names, composition import.
