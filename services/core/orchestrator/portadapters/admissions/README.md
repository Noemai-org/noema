# services/core/orchestrator/portadapters/admissions

Date: 2026-12-06 · Status: built and composed in cmd/core

## What this is for

The orchestrator's `Admissions` port over the Record-backed reader. For the session's tenant and a turn's reference it hands back what the Record holds about the INPUT_RECEIVED event, including whether the input was spoken (AMB-04). The runner compares every field itself; this port decides nothing. Package name is `admissionsport`.

## Tasks and requirements

- STM-01 – Investigation projection: transitions.yaml (PERD 28.2), guarded commands, optimistic lock – Done per tasks.csv. Code cites STM-01, A161, A169.

## What is done

- `port.go`: `Port.Lookup(ctx, session, ref)`.
- `port_test.go`: asks for the session's tenant and the reference only; a reader error is returned unchanged; an answer about another tenant is refused; an unusable call is refused before the reader is asked.
- Composed in `cmd/core/compose.go`.

## What is not done

- Nothing found missing in the folder.

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- `INPUT_RECEIVED` is written by the input gateway, never by the orchestrator (A161). The port never carries answer content in an error (AGENT-13).

## What it needs

- `record/admission` reader.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| orchestrator | the package whose port this folder fills | [services/core/orchestrator](../..) |
| record/admission | the Record reader it calls | [services/core/record/admission](../../../record/admission) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/portadapters/admissions/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: `port.go` package comment, test names.
