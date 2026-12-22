# services/core/orchestrator/portadapters/explainer

Date: 2026-12-06 · Status: built and composed in cmd/core

## What this is for

The orchestrator's `Explainer` port over the template explainer. It turns the session into the explainer's subject, passes the decision ID, and returns text only for an answer the explainer did not block. The explainer renders, validates and records EXPLANATION_RENDERED or EXPLANATION_BLOCKED before this port returns anything. Package name is `explainerport`.

## Tasks and requirements

- EXP-01 – Template-only explanations for the slice (no model yet) – In progress (blocked=true) per tasks.csv. Code cites EXP-01 slice 4 and ruling A155.

## What is done

- `port.go`: `Port.Explain(ctx, session, decisionID)`.
- `port_test.go`: passes session as subject and decision ID and returns text; a blocked answer never carries text; an explainer error is the answer with no text; an unusable call is refused first.
- Composed in `cmd/core/compose_surfaces.go`.

## What is not done

- Model-written explanations are out of scope of this slice per the task row ("no model yet").

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- Never show text of a blocked answer, hide an error, or read the Record or Evidence Layer. Nothing under `evidence/` or `trust/` imports this package (package comment). Explanation output is never imported by decision, grant or verdict code (SoT section 51).

## What it needs

- `explanation` package (the template explainer).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| orchestrator | the package whose port this folder fills | [services/core/orchestrator](../..) |
| explanation | the explainer it wraps | [services/core/explanation](../../../explanation) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |
| `arch-lint.yml` workflow | CI check of the import boundaries (SoT section 51) | [.github/workflows/arch-lint.yml](../../../../../.github/workflows/arch-lint.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/portadapters/explainer/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: `port.go` package comment, test names.
