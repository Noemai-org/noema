# services

Date: 2026-12-06 · Status: container folder of the two deployables, `core` (Go) and `model` (Python)

## What this is for

Noema runs as two programs split at the model boundary. `core` decides, acts and proves: Trust, Execution, Outcome and the Record. `model` understands and explains: it is the only place that holds a model or speech provider SDK or credential (INV-29). They talk over an internal, mutually authenticated link. Each has its own build context (`docker build services/core`, `docker build services/model`).

## Tasks and requirements

- PLT-01 – noema skeleton, per-service layout – Done (tasks.csv)
- Task rows live in each service's README. SoT: INV-01, INV-02, INV-29, SoT section 35.6. PERD 36.1, 64.2, 19.2.

## What is done

| Service | Language | What it holds | README |
|---|---|---|---|
| core | Go (`go 1.24`) | Trust, Execution, Outcome, Record, Evidence, edge, orchestrator, workflows, commands | [core](core/) |
| model | Python 3.13, FastAPI, Pydantic v2 | model harness, provider adapters, understanding pipeline; serves `/healthz` and `/readyz` only (no request endpoint yet, per its README) | [model](model/) |

## What is not done

The model service has no `understanding:compile` request endpoint; explanation and voice are not built there (see its README). Core readiness depends on configuration (see the core README).

## Blockers and constraints

- Provider SDKs and credentials only in the model service; the core holds no model client and the model service holds no database driver, Temporal client or grant keys (INV-29). Checked by CI rules (SoT section 51, `make arch-lint`).
- Generated types are committed inside each service; no shared package is published (CON-03).

## What it needs

Compose wiring, mutual TLS material and settings from `deploy/` (IL); contracts from `contracts/`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| contracts and packs | schemas and data both services read | [contracts](../contracts/), [packs](../packs/) |
| deploy | Compose stack | [deploy/compose](../deploy/compose/) |
| Benchmark | drives the public API | [benchmark](../benchmark/) |
| CI | `core` and model workflows | [core.yml](../.github/workflows/core.yml), [workflows](../.github/workflows/) |

## How to run its tests

`make test` from the repository root runs `go test ./...` in `services/core`, then pytest in `services/model`, then the UI tests. `make lint` runs `gofmt`, `go vet`, `mypy` and the UI type check.

## Sources and gaps

Read: both service READMEs, Makefile. Model-service status taken from its README, not checked against its code.
