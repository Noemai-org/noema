# services/core

Date: 2026-12-06 · Status: the Go core service, built across 16 sub-areas; it can be composed and run, but several adapters and tasks are still open

## What this is for

This is the Go half of Noema (Python is the other deployable, `services/model`). It holds the four powers kept apart by design (Trust, Execution, Outcome, and the Record that witnesses them), the Evidence Layer that reads facts, the Input Gateway and edge that terminate client traffic, the orchestrator that tracks an investigation's state, the Temporal workers, and the commands that set up and check a deployment. Only the model service holds a model credential; the core reaches enterprise systems only through adapters (SoT section 35.6, PERD 64.2). The glossary is in [SoT Appendix A](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements

Tasks are per sub-area (see each README). Plan rows quoted from tasks.csv:

- PLT-01 – noema skeleton – Done; PLT-06 – Postgres migrations and roles – Done; PLT-07 – clock – Done; PLT-08 – outbox – Done; STM-01 – Investigation projection and composition – Done; STM-04 – the core's Temporal worker – In progress, blocked=true
- EDG-01 – Core edge – In progress, blocked=true; TRU-02 – Gate order – Done; EXE-01 to EXE-04 – Done; OUT-01 – Outcome Verifier – Done; REC-01 – Record append – Done
- Module: `github.com/Noemai-org/noema/services/core`, `go 1.24`, toolchain pinned in `go.mod`.
- SoT: INV-01 (no model in Trust, Execution or the verdict), INV-12, INV-14, INV-29, INV-30.

## What is done

| Sub-area | One line | README |
|---|---|---|
| adapters | enterprise adapter interfaces, the case adapter and read ports, an end-to-end outcome test, a synthetic test-environment client | [adapters](adapters/) |
| cmd | the main binary and the set-up, check and bench commands | [cmd](cmd/) |
| edge | session verification, role gate, events stream | [edge](edge/) |
| evidence | the read-only Evidence Layer | [evidence](evidence/) |
| execution | planner, registry, controller, recovery, kill-switch control plane | [execution](execution/) |
| explanation | template explanations and claim validator | [explanation](explanation/) |
| inputgateway | records customer input before any model sees it | [inputgateway](inputgateway/) |
| internal | generated contract types, predicate language, test-only helpers | [internal](internal/) |
| migrations | forward-only SQL, applied by `platform/db` | [migrations](migrations/) |
| orchestrator | investigation state machine and ports | [orchestrator](orchestrator/) |
| outcome | verifier, watch, receipt checks, callbacks (empty) | [outcome](outcome/) |
| platform | shared helpers: clock, ids, crypto, db, redaction, pack loading | [platform](platform/) |
| record | the append-only hash-chained Record | [record](record/) |
| trust | the Trust engine | [trust](trust/) |
| understanding | the core side of the model-service boundary | [understanding](understanding/) |
| workflows | Temporal workflows and activities | [workflows](workflows/) |

Data-only folders with no README of their own: `migrations/testdata/` and `understanding/testdata/` (fixtures; described in their parent READMEs).

## What is not done

- `cmd/core` serves `/readyz` as 200 only when every required component is configured; unbuilt Trust adapters are named in the response (`cmd/core/compose.go`). The earlier statement that only `/healthz` and a never-ready `/readyz` exist is out of date.
- Outcome callbacks (OUT-05), the outbox scheduler and durable outcome watches (OUT-03) are not built; see [platform/outbox](platform/outbox/) and [outcome](outcome/).
- `platform/config` is an empty boundary.
- The earlier line "boundaries exist as empty, buildable packages" and "the rules arrive with PLT-03" no longer hold: PLT-03 (`tools/lint`) is Done in tasks.csv.

## Blockers and constraints

- Imports: `trust`, `execution` and `outcome` do not import each other's internals; no provider SDK or model client in the core; packs are data (SoT section 51, INV-14, INV-29). Checked by `make arch-lint` (`tools/lint`).
- Protected in `.github/CODEOWNERS` (both founders; Tier 1): `trust/`, `execution/`, `outcome/`, `record/`, `evidence/`, and `cmd/record-verify`, `cmd/policypublish`, `cmd/policypublisher`, `cmd/tenantinit`, `cmd/ops`.
- Postgres is the only authoritative store; Temporal never is (INV-30). The Record comes first (PERD 32.4).
- Build context is this folder only (DEC-2026-10-13 R2): `docker build services/core`.

## What it needs

PostgreSQL (with pgsodium for Record tests), the pack directory and manifest, the model service, Temporal, signing and session settings, and Compose wiring from IL. Founders' decisions on provisional values (GOV-06).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Model service | the other deployable; the core calls `understanding:compile` | [services/model](../model/) |
| Index of services | both deployables | [services](../) |
| Contracts and packs | schemas and data the core reads | [contracts](../../contracts/), [packs](../../packs/) |
| Compose stack | runs the image | [deploy/compose](../../deploy/compose/) |
| Image | build recipe | [Dockerfile](Dockerfile) |
| CI | core tests, lint boundaries, chain verifier | [core.yml](../../.github/workflows/core.yml), [arch-lint.yml](../../.github/workflows/arch-lint.yml), [record-verify-nightly.yml](../../.github/workflows/record-verify-nightly.yml) |

## How to run its tests

`cd services/core && go test ./...` (this is `make test`'s first line). CI runs sharded `go test -race` plus `gofmt`, `go vet ./...` and `go build ./...` (`core.yml`). `make lint` runs `gofmt -l` and `go vet`; the old README's `make test-core` target does not exist in the Makefile.

## Sources and gaps

Read: the old README, Makefile, `core.yml`, `Dockerfile`, `.github/CODEOWNERS`, each sub-area's first lines, tasks.csv. Sub-area READMEs are being written in parallel by other sessions; one-line summaries here are from the code and their headers at the time of writing.
