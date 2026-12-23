# services/core/orchestrator/recovery

Date: 2026-12-06 · Status: built and composed in cmd/core

## What this is for

The `RecoverInvestigations` activity: it finds investigations that stopped part-way (the process died) by the age of their last move, and resumes them from the Record. A grant the Record shows as spent or attempted is verified by its key and never dispatched again. An unknown or compensated outcome, and anything the write path cannot resume, stops for a person. It does no I/O of its own: rows come through the `Reader` port.

## Tasks and requirements

- STM-05 – Recovery of investigations and the stored session of the investigation row – In progress (blocked=false) per tasks.csv. Code cites REQ-STM-001, REQ-RCV-003; INV-03, INV-07, INV-12, INV-30; A204, A377 item 15.

## What is done

- `config.go` (`Config`, `LoadConfig(getenv)`: no defaults), `recover.go` (`Activity.Recover`, `StartupPass`, `Item`, `Report`, `Resumer`), `session.go`, `nodispatch.go` (`NoDispatch` executor that refuses).
- Tests: after spend before verify it never dispatches again; unknown or compensated stops for a person; it never spends an unspent grant; the Record comes first; tenant scoped; the batch is bounded; single flight per correlation; the startup pass runs each tenant; the config has no default; the idle age must exceed the run timeout; a missing part is refused; `no_trust_test.go` holds that it imports no Trust package.
- Composed in `cmd/core/recovery_write.go` and `compose_surfaces_recovery.go`.

## What is not done

- tasks.csv says In progress. Known gaps stated in `../README.md` debt note: a crash while EVALUATING or RECOVERING is `ErrNotResumable`; RECOVERY_REQUESTED is not written by the runner.

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- Never touches Temporal or the database, dispatches a grant, takes a value from a request, or decides an outcome (package comment). The idle age and batch have no default (AGENT-16).

## What it needs

- Configuration for the idle age, batch and run timeout; per-tenant rows via `recoverypg`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| orchestrator | the package whose port this folder fills | [services/core/orchestrator](..) |
| recoverypg | Postgres reader behind `Reader` | [services/core/orchestrator/portadapters/recoverypg](../portadapters/recoverypg) |
| investigations | stored session of the row | [services/core/orchestrator/investigations](../investigations) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../cmd/core) |
| workflows | a workflow may call it as an activity | [services/core/workflows](../../workflows) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/recovery/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: `recover.go` package comment, test names, `status/STM-05*.md` names.
