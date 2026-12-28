# services/model/noema_model

Date: 2026-12-06 · Status: the service package: entry point plus eight feature packages

## What this is for

This is the importable Python package of the model service. `main.py` is the web app; every other folder is a package with one job (talk to providers, run the model harness, understand a request, rank candidates, qualify models, speak and listen, share plumbing, hold generated contract types). It is called by uvicorn (`noema_model.main:app`) and by the tests.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- PLT-01 – Create the noema skeleton per DEC-2026-10-13 R1 and PERD v1.5 §64.2 – tasks.csv says Done, blocked: false
- UND-05 – Intent Compiler on the pack – tasks.csv says In progress, blocked: true

- PERD REQs: REQ-INT-001, REQ-INT-002 (see the child folders for the rest).
- SoT IDs cited by the code: INV-29, AGENT-05; SoT §35.6; PERD §64.2.

## What is done

- `main.py`: `create_app` builds the app, the telemetry and the harness, mounts the compile route and answers `/healthz` and `/readyz`.
- Child folders, one README each: [contracts](contracts/README.md), [evidence](evidence/README.md), [explanation](explanation/README.md), [harness](harness/README.md), [platform](platform/README.md), [providers](providers/README.md), [qualification](qualification/README.md), [understanding](understanding/README.md), [voice](voice/README.md).

## What is not done

`explanation/` is an empty boundary package. `main.py` has no voice or explanation endpoint. See each child README for its own gaps.

## Blockers and constraints

- The import graph is fixed (INV-29, AGENT-05, ruling A9): only `harness/` imports `providers/`; `voice/` may import only `providers/speech`; `understanding/` and `explanation/` reach models only through the harness; `platform/` imports no feature package. Enforced by `tools/lint/pyrules.py` in the `arch-lint` workflow.
- No industry or country terms (INV-14, AGENT-04).

## What it needs

Nothing beyond what the children list.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| services/model | the deployable that contains this package | [services/model/README.md](../README.md) |
| Import rules | the lint rules that bind this package | [tools/lint/pyrules.py](../../../tools/lint/pyrules.py) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../../.github/workflows/model.yml) |
| CI `arch-lint` | enforces the import boundaries of this service (`tools/lint/pyrules.py`) | [.github/workflows/arch-lint.yml](../../../.github/workflows/arch-lint.yml) |
| Contracts | the JSON Schemas the generated models in this service are built from | [contracts/README.md](../../../contracts/README.md) |

## How to run its tests

From `services/model/`: `python -m pytest` and `python -m mypy` (the `model` job in `.github/workflows/model.yml` runs both with the hash-locked `requirements-dev.lock`; `make test` and `make lint` at the repository root run them in a `.venv`).

## Sources and gaps

Read: `main.py`, the `__init__.py` docstrings of each child, the old READMEs of the children. No README existed here before. No task ID is specific to this folder; PLT-01 created the empty skeleton (per the child docstrings).
