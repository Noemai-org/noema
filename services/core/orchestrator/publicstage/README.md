# services/core/orchestrator/publicstage

Date: 2026-12-06 · Status: built and used by the core routes

## What this is for

Maps each of the 21 internal investigation states (PERD 28.2) to one of six public stages the client may be told (`investigation-response.v1`). The core owns the map; the front end owns the plain-language text of each stage. The core routes in `cmd/core` call it so an internal state name never reaches a client (AGENT-13).

## Tasks and requirements

- No task ID found in tasks.csv, status/ or the code. The package cites rulings A187, A207, A211 and A243 only.
- Closest rows, for orientation only (not claimed as owners): STM-01 – Investigation projection... – Done per tasks.csv.

## What is done

- `publicstage.go`: `Of(state)` returns the stage or `ErrUnknownState`; a state outside the table is an error, never a guess.
- `publicstage_test.go`: every internal state has a stage; a state outside the table is refused; all six stages are used and none is an internal name.
- Used by `cmd/core/investigation.go` and `cmd/core/wire_events.go`.

## What is not done

- Nothing found missing in the folder. The map is written in code, not read from `transitions.yaml`; no test found that compares the two lists beyond `TestEveryInternalStateHasAPublicStage` (it uses the orchestrator table).

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- The package reads no store, clock or Record and returns no internal state name (package comment).

## What it needs

- The state names of `../transitions.yaml`; the generated contract type `InvestigationResponseV1PublicStage` from `contracts/`; a decision if a state is added to the machine (the table must then get a row, or `Of` fails closed).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| orchestrator | the package whose port this folder fills | [services/core/orchestrator](..) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../cmd/core) |
| contracts | the generated stage enum comes from `investigation-response.v1` | [contracts](../../../../contracts) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| `arch-lint.yml` workflow | CI check of the import boundaries (SoT section 51) | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/publicstage/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: `publicstage.go`, `publicstage_test.go`, callers in `cmd/core`.
- Not recorded: which task owns this package.
