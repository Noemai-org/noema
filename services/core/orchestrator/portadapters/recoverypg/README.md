# services/core/orchestrator/portadapters/recoverypg

Date: 2026-12-06 · Status: built and composed in cmd/core

## What this is for

The Postgres reader of the recovery pass: it lists a tenant's idle investigations in the configured states, oldest first, and attaches the ALLOW decision Trust recorded for each. It reads as the tenant's own orchestrator login under forced row-level security, in a read-only transaction. Idleness is measured by the database clock. It implements `recovery.Reader`.

## Tasks and requirements

- STM-05 – Recovery of investigations and the stored session of the investigation row – In progress (blocked=false) per tasks.csv. Code cites A696, A476, A477, A490; REQ-STM-001, REQ-RCV-003, REQ-SEC-004; INV-03, INV-12.

## What is done

- `reader.go`: `New(pools, decisions, states, timeout)` and `Reader.Idle(ctx, tenant, idleMS, limit, after)`. `after` is the last row that was read (the time it moved, as the database keeps it, and its ID); the zero place is before the first.
- `reader_test.go`: only the tenant's idle rows in the configured states, oldest first; the batch is a bound and the idle age is an argument on the database clock; a candidate carries the recorded decision or none; a failing read is an error, never none; a tenant with no login is refused with no fallback; incomplete setup is not built; a source test shows it writes nothing and imports no power.
- `pages_test.go`: reading on from the last row gives each row once, for every page size, with rows of one instant and rows a microsecond apart; and a whole pass over the real list finds the run behind those that rest with a person.
- Composed in `cmd/core/compose_surfaces_recovery.go`.

## What is not done

- Whether a crash while the state is EVALUATING or RECOVERING can be resumed is recorded as open debt in `../../README.md` (the runner returns `ErrNotResumable`).

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- No row is written; no import of `trust`, `execution` or `outcome` internals; no fallback to another tenant's login. The idle age and batch size have no code default (AGENT-16).

## What it needs

- Per-tenant orchestrator pools; `trustpg.Decisions` for the recorded ALLOW; configuration for idle age and batch.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| recovery | defines the `Reader` port and runs the pass | [services/core/orchestrator/recovery](../../recovery) |
| trustpg | `Decisions.AllowOf` supplies the decision | [services/core/orchestrator/portadapters/trustpg](../trustpg) |
| investigations | the table it reads | [services/core/orchestrator/investigations](../../investigations) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/portadapters/recoverypg/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`. (needs PostgreSQL).

## Sources and gaps

- Read: `reader.go` package comment, `reader_test.go` names, `status/STM-05*.md` names.
