# services/core/orchestrator/portadapters/resumestate

Date: 2026-12-06 · Status: built and composed in cmd/core

## What this is for

Answers one question for the follow-up resolver: has this investigation ended? It reads the investigation row as the session's tenant and principal and says "ended" when the stored state has no exit in the orchestrator's transition table. The table decides, not a list in this package.

## Tasks and requirements

- INP-01 – Conversation continuity: conversation_id; turn order; a contradicting turn raises CONTRADICTION – Backlog (blocked=false) per tasks.csv. Code cites INP-01 slice 6, REQ-INP-004, A320, A404; INV-12, INV-30. Status files: `status/INP-01-resume-states.md`, `INP-01-resumed.md`.

## What is done

- `resumestate.go`: `New(reader, table, timeout)` and `States.Terminal(ctx, tenant, principal, correlation)`.
- `resumestate_test.go`: a state with no exit is terminal and every other is not; the row is read as the session's tenant and principal; unknown state, another principal's row and a failing store are read failures; a row with no principal is read by tenant alone; malformed chain or incomplete session reads nothing; incomplete setup builds nothing.
- Composed in `cmd/core/wire_understanding.go`.

## What is not done

- tasks.csv shows INP-01 as Backlog; this slice is in the code.

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- Must not invent a principal for rows written before migration 0029 (they hold an empty one).

## What it needs

- `investigations.Store.Read`; the transition table from `orchestrator.LoadTable`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| investigations | row reader (`Store.Read`) | [services/core/orchestrator/investigations](../../investigations) |
| orchestrator | the package whose port this folder fills | [services/core/orchestrator](../..) |
| understanding | the follow-up resolver that asks | [services/core/understanding](../../../understanding) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/portadapters/resumestate/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: `resumestate.go` package comment, test names, `status/INP-01-resume-states.md` name.
