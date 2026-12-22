# services/core/orchestrator/portadapters/executor

Date: 2026-12-06 · Status: built and composed in cmd/core

## What this is for

Adapts the Execution Controller to the orchestrator's `Executor` port: it spends and dispatches one grant and maps what the Controller reports to a receipt class the runner understands (Applied, Unknown, Voided, budget spent). It decides nothing and holds no credential. Package name is `executorport`.

## Tasks and requirements

- STM-03 – Composition and orchestrator write path for US-01 and US-06 through the core – Backlog (blocked=true) per tasks.csv. Code cites STM-03, A204, REQ-EXE-001; INV-07, AGENT-07, AGENT-21.

## What is done

- `port.go`: `Port.Execute(ctx, session, grantID)`. A receipt other than OUTCOME_UNKNOWN is Applied (the verdict is Outcome's); OUTCOME_UNKNOWN is Unknown; a void is Voided; a spent dispatch budget is its own receipt class; a replay or lost race is an error.
- `port_test.go`: receipt-state mapping, voided grant, controller error returned with no guess, spent dispatch budget.
- Composed in `cmd/core/execution_side.go`.

## What is not done

- tasks.csv shows STM-03 as Backlog and blocked; the adapter is in use.

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- An HTTP 200 or a receipt is not an outcome (AGENT-21, INV-04); a timeout is OUTCOME_UNKNOWN (INV-07). No retry without a new grant (AGENT-08).

## What it needs

- `execution/controller` (the Controller) wired by the composition root.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| orchestrator | the package whose port this folder fills | [services/core/orchestrator](../..) |
| execution/controller | the Controller it calls | [services/core/execution/controller](../../../execution/controller) |
| verifier port | verifies by key after an unknown receipt | [services/core/orchestrator/portadapters/verifier](../verifier) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/portadapters/executor/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: `port.go` package comment, `port_test.go` names.
