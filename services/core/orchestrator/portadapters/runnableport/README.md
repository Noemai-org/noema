# services/core/orchestrator/portadapters/runnableport

Date: 2026-12-06 · Status: built; no production facts source yet

## What this is for

Implements `intake.Runnable`: which capabilities of an intent node's action graph may run now. It joins two seams the composition fills, `Graphs` (read from the verified pack) and `FactsSource` (the facts the predicates read), to the pure `runnable` package. "None runnable" is an empty answer; a defective graph or an unevaluable start is an error.

## Tasks and requirements

- TRU-14 – The TRUST_REFUSED Record event... – Backlog per tasks.csv; `status/TRU-14-runnable-adapter.md`. REQ-AG-001, REQ-TRU-004; INV-01, INV-03, INV-14, INV-16; rulings A363, A511, A684.

## What is done

- `runnableport.go`, `runnableport_test.go`, `scan_test.go` (a source scan: the package names no capability, node or graph).

## What is not done

- A production `FactsSource` (the old note points to an [OPEN] on noema#987). No non-test import of this package outside its folder was found.

## Blockers and constraints

- No industry or country term in code in `services/core` (INV-14, AGENT-04). The four powers stay separate (BD-05, AGENT-22); `trust`, `execution` and `outcome` internals are not imported across (SoT section 51, `arch-lint.yml`). Tenant and principal come only from the authenticated session (INV-12). `.github/CODEOWNERS` has no line for this folder; a PR that also touches `contracts/`, `packs/` or `AGENTS.md` is Tier 1 (AGENTS.md section 11).

## What it needs

- A production facts source and the composition step that sets `Service.Runnable`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| runnable | pure evaluator | [services/core/orchestrator/portadapters/runnable](../runnable) |
| trustpack | `PackGraphs` reads the pack | [services/core/orchestrator/portadapters/trustpack](../trustpack) |
| trust intake | defines `intake.Runnable` | [services/core/trust](../../../trust) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test -race ./orchestrator/portadapters/runnableport`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: old README, importer search.

## Earlier notes (kept from earlier sessions)

Implements `intake.Runnable` (A363, A511, A684): which capabilities of the intent node's action graph may run now. It joins two seams the composition fills, `Graphs` (the graph of an intent node; `PackGraphs` reads it from the verified pack) and `FactsSource` (the facts the predicates read, from the sealed snapshot and the caller's facts), to the pure `runnable` package. Implements REQ-AG-001 and REQ-TRU-004; SoT INV-01, INV-03, INV-14, INV-16.

The answer is sorted, free of repeats and never more than the graph holds. A step the facts cannot evaluate is not runnable. When nothing is runnable the answer is "none" (an empty set, no error), unless the start of the graph could not be evaluated or the graph is defective: that is `ErrNotEvaluable`, never "none". A source that fails or gives no facts, a node with no graph (`ErrNoGraph`) and a question missing a part (`ErrQuery`) are errors. The package names no capability, node or graph; a source scan pins it.

Not built: a production `FactsSource` (see the [OPEN] of noema#987). The composition sets `Service.Runnable` from `Adapter{Graphs: PackGraphs{...}, Facts: ...}`.

Run its tests: `cd services/core && go test -race ./orchestrator/portadapters/runnableport`.
