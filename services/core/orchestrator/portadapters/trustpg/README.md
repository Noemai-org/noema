# services/core/orchestrator/portadapters/trustpg

Date: 2026-12-06 · Status: built and composed in cmd/core

## What this is for

The Postgres side of the Trust adapter: small readers that Trust's adapter and the recovery pass consume. Each reads as the tenant's own login, so the database (row-level security) and not this code decides what a tenant can see. Readers: `Intents` (admitted intents), `Records` (decision, grant and intent rows), `KeyDispatches` (from the Record: the dispatch count of a key, and whether one of its writes was acknowledged by the target and then found without its effect, PERD 30.2, A1549 D-2), `Dispositions` (the ESCALATE disposition by correlation) and `Decisions` (the recorded ALLOW by correlation).

## Tasks and requirements

- STM-01 – Investigation projection... – Done per tasks.csv (package comment cites STM-01).
- TRU-10 – Disposition and action decision linkage – In progress (blocked=false) per tasks.csv (cited in `dispositions.go`).
- STM-05 – Recovery of investigations... – In progress per tasks.csv (`decisions.go`, the recovery decision read, A696).
- REQ-TRU-009, REQ-RCV-003; INV-03, INV-12; REQ-SEC-004 and DEBT-04 per the package comment.

## What is done

- `intents.go`, `records.go`, `dispatches.go`, `postcondition.go`, `dispositions.go`, `decisions.go`, `pools.go` as above, with tests in `decisions_test.go`, `dispatches_test.go`, `dispositions_test.go`, `records_test.go` and `world_test.go`.
- Tests include: the ALLOW of a correlation is read with its grant and intent reference; the newest ALLOW wins; another tenant's correlation is not found; two ESCALATEs on one correlation are ambiguous and none is returned; every question that cannot be answered is an error, never none; source tests show the readers write nothing.
- Used by `cmd/core/compose_recorder_facts.go`, `compose_surfaces_recovery.go`, `compose_trustinputs.go`.

## What is not done

- Nothing found missing in the folder.

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- No INSERT, UPDATE or DELETE anywhere, no key, no secret (package comment). A tenant with no login is `ErrNoPool`, never another tenant's pool. Noema code never reads another system's database.

## What it needs

- Per-tenant `trust_rw` and `record_read` pools from the composition; migrations 0025, 0026, 0027, 0034, 0038, 0040 for the tables read.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust adapters | consumer of these readers | [services/core/orchestrator/portadapters/trust](../trust) |
| recoverypg | uses `Decisions` | [services/core/orchestrator/portadapters/recoverypg](../recoverypg) |
| migrations | tables read | [services/core/migrations](../../../migrations) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/portadapters/trustpg/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`. (database tests need PostgreSQL).

## Sources and gaps

- Read: `doc.go`, file headers and test names.
- Not recorded: which of the readers is exercised in CI against a real database (not checked).
