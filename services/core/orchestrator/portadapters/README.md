# services/core/orchestrator/portadapters

Date: 2026-12-06 · Status: container folder of adapters

## What this is for

Each subfolder fills one port that the orchestrator or the Trust intake defines, by calling a real component (the Controller, the verifier, the Record, Postgres, the Interpreter, the explainer). The composition root `cmd/core` builds them. This README is an index; open the child README for details.

## Tasks and requirements

- See each child. Most cite STM-01 (Done per tasks.csv), STM-03 (Backlog), STM-05 (In progress), TRU-02 (Done), TRU-07 (In progress), TRU-12 (In progress), TRU-14 (Backlog), EXP-01 (In progress), UND-04 (Done), INP-01 (Backlog), AMB-03 (Backlog).

## What is done

- Children and what they fill:
- [`admissions`](admissions/README.md): Record read of the INPUT_RECEIVED event.
- [`executor`](executor/README.md): Execution Controller to `Executor`.
- [`verifier`](verifier/README.md): Outcome verifier to `Verifier`.
- [`journal`](journal/README.md): Record-backed `Journal`.
- [`explainer`](explainer/README.md): template explainer to `Explainer`.
- [`interpreter`](interpreter/README.md): core Interpreter to `Interpreter`.
- [`handoffbind`](handoffbind/README.md): which handoff setting an ESCALATE is bound to.
- [`resumestate`](resumestate/README.md): has the investigation ended.
- [`recoverypg`](recoverypg/README.md): idle investigations for recovery.
- [`slotanswer`](slotanswer/README.md): answer to a SLOT question.
- [`plangraphs`](plangraphs/README.md), [`runnable`](runnable/README.md), [`runnableport`](runnableport/README.md): action-graph planning and which steps may run.
- [`trust`](trust/README.md) and its children [`ownership`](trust/ownership/README.md), [`reconciler`](trust/reconciler/README.md), [`intakesources`](trust/intakesources/README.md), [`ranker`](trust/ranker/README.md), [`labeller`](trust/labeller/README.md): the Trust intake adapters.
- [`trustpack`](trustpack/README.md): the pack-data adapters of Trust.
- [`trustpg`](trustpg/README.md), [`trustpg2`](trustpg2/README.md): Postgres readers and writers for Trust.

## What is not done

- Gaps are listed in each child. Known: `runnableport` has no production facts source (see its README); `ranker`, `labeller` are not imported by non-test code outside their folders.

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- Adapters decide nothing and hold no credential; they only translate between a port and a real component.

## What it needs

- See each child.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| orchestrator | the package whose port this folder fills | [services/core/orchestrator](..) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| `arch-lint.yml` workflow | CI check of the import boundaries (SoT section 51) | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |

## How to run its tests

See each child. Whole tree: `cd services/core && go test ./orchestrator/...` (command from `../README.md`).

## Sources and gaps

- Read: folder listing, each child's package comment, import search in `cmd/core`.
