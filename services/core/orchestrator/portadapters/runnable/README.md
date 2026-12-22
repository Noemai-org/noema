# services/core/orchestrator/portadapters/runnable

Date: 2026-12-06 · Status: built; used through runnableport

## What this is for

Decides which steps of an action graph may run now. Pure: no I/O, no clock, no model. `Runnable(Graph, Facts)` returns the sorted capability ids whose preconditions and incoming edge conditions are true on the facts and whose dependencies are themselves runnable. A fact the snapshot lacks is unknown, never true.

## Tasks and requirements

- TRU-14 – The TRUST_REFUSED Record event... – Backlog per tasks.csv; `status/TRU-14-runnable-adapter.md` and `STM-01-runnable.md` describe it. REQ-AG-001; SoT INV-03; ruling A363.

## What is done

- `runnable.go`, `runnable_test.go`. Imported by `portadapters/runnableport`.

## What is not done

- Nothing found missing in the folder.

## Blockers and constraints

- No industry or country term in code in `services/core` (INV-14, AGENT-04). The four powers stay separate (BD-05, AGENT-22); `trust`, `execution` and `outcome` internals are not imported across (SoT section 51, `arch-lint.yml`). Tenant and principal come only from the authenticated session (INV-12). `.github/CODEOWNERS` has no line for this folder; a PR that also touches `contracts/`, `packs/` or `AGENTS.md` is Tier 1 (AGENTS.md section 11).
- Predicates are evaluated only by `internal/predicate`.

## What it needs

- Graph and facts from `runnableport`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| runnableport | joins graphs and facts to this package | [services/core/orchestrator/portadapters/runnableport](../runnableport) |
| plangraphs | plans the runnable steps | [services/core/orchestrator/portadapters/plangraphs](../plangraphs) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test -race ./orchestrator/portadapters/runnable`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: old README, test file, importers.

## Earlier notes (kept from earlier sessions)

Decides which steps of an action graph may run now (A363, interim, relayed, not yet committed). Implements REQ-AG-001 for the Trust adapter; SoT INV-03. Pure: no I/O, no clock, no model. Predicates are evaluated only by `internal/predicate`.

`Runnable(Graph, Facts) ([]string, error)` returns the sorted capability ids whose preconditions and incoming edge conditions are true on the facts and whose dependencies are themselves runnable. Anything not evaluable is not runnable and is listed in `*Errors`. A fact the snapshot lacks is unknown, never true.

Run its tests: `cd services/core && go test -race ./orchestrator/portadapters/runnable`.
