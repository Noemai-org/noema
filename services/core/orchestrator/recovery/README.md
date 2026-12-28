# services/core/orchestrator/recovery

Date: 2026-12-06 · Status: built and composed in cmd/core

## What this is for

The `RecoverInvestigations` activity: it finds investigations that stopped part-way (the process died) by the age of their last move, and resumes them from the Record. A grant the Record shows as spent or attempted is verified by its key and never dispatched again. An unknown or compensated outcome, and anything the write path cannot resume, stops for a person. It does no I/O of its own: rows come through the `Reader` port.

## Tasks and requirements

- STM-05 – Recovery of investigations and the stored session of the investigation row – In progress (blocked=false) per tasks.csv. Code cites REQ-STM-001, REQ-RCV-003; INV-03, INV-07, INV-12, INV-30; A204, A377 item 15.

## What is done

- `config.go` (`Config`, `LoadConfig(getenv)`: no defaults), `recover.go` (`Activity.Recover`, `StartupPass`, `Item`, `Report`, `Resumer`), `session.go`, `nodispatch.go` (`NoDispatch` executor that refuses).
- Tests: after spend before verify it never dispatches again; unknown or compensated stops for a person; it never spends an unspent grant; the Record comes first; tenant scoped; the batch is bounded; single flight per correlation; the startup pass runs each tenant; the config has no default; the idle age must exceed the run timeout; a missing part is refused; `no_dispatch_test.go` holds that no file of the package can reach a dispatch, a grant issue or a connector (by an import at any depth, by a name of the orchestrator, or by a port it declares); `trust_answers_test.go` holds that Trust may be asked again and that only a handoff or a hold follows, for each answer it can give (A1953); `voided_test.go` holds that a voided grant is never spent.
- A pass reads the whole list, a page at a time, from the oldest move (`pages_test.go`). A row that rests with a person is not moved and stays at the front for good, so it does not count towards the batch: the batch is the most a pass resumes, and the size of a page. Example: with a batch of 2 and five old rows that rest with a person, the sixth, whose write was sent, is found in the same pass. A tenant's share is the time of a batch of runs (batch x run timeout) from the start of its pass. The first page may run past it; from the second page on the pass ends with it, so it takes no time from the other tenants. A resume that is cut short there is `Failed` and the next pass takes it up again. A pass that ends before its list does sets `Report.Unfinished`; the startup log line counts those tenants as `unfinished`.
- Composed in `cmd/core/recovery_write.go` and `compose_surfaces_recovery.go`.

## What is not done

- tasks.csv says In progress. A `NEEDS_PERSON` result is counted in the log line of the startup pass and names no investigation; no operator alert is raised for it. RECOVERY_REQUESTED is written by Outcome with the verdict, not by the runner.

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
