# services/model/noema_model/providers

Date: 2026-12-06 · Status: container for the two provider families; llm adapters built, speech adapters partly built

## What this is for

This is the only place in the model service that talks to a model, speech or text-to-speech vendor, behind neutral interfaces (BD-16; PERD §36.1). Vendor SDKs and credentials live here and nowhere else (INV-29). Two child folders hold the code: `llm/` for text and decision models and `speech/` for speech in and out. Only the harness may import `llm/`; the voice package may import only `speech/` (ruling A9).

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UND-03 – Provider adapters for GPT, Gemini and Claude – tasks.csv says In progress, blocked: true
- UND-15 – Recorded-replay Understanding provider under providers/ – tasks.csv says Backlog, blocked: true
- VOI-01 – SpeechProvider interface (audio in – tasks.csv says In progress, blocked: true
- VOI-04 – TTS options per provider for all five locales – tasks.csv says In progress, blocked: true
- VOI-18 – Modular voice pipeline guard – tasks.csv says Done, blocked: false

- PERD REQs: REQ-INT-002, REQ-BEN-005, REQ-VOI-002, REQ-VOI-003, REQ-VOI-006.
- SoT IDs cited by the code: INV-29, BD-16, AGENT-05, AGENT-28.

## What is done

- `llm/`: text-model and decision-model adapters, transport, replay and profile switch. See [llm/README.md](llm/README.md).
- `speech/`: neutral streaming speech types, capability matrix, guard, Intron speech-to-text and text-to-speech adapters. See [speech/README.md](speech/README.md).
- `__init__.py` states the import rules and prohibitions.

## What is not done

No live vendor call has been made for any adapter in this folder; all contract tests use synthetic fixtures. See the child READMEs for per-adapter gaps.

## Blockers and constraints

INV-29: no credential for the core database, Temporal, adapters or grant keys. BD-16: no single-provider dependence. Only `harness/` imports `providers/llm`; `voice/` imports only `providers/speech` (tools/lint/pyrules.py).

## What it needs

Provider keys, dated model snapshots and data-terms review (PERD R-18), all founder or Architect decisions.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| llm | text and decision adapters | [services/model/noema_model/providers/llm/README.md](llm/README.md) |
| speech | speech adapters | [services/model/noema_model/providers/speech/README.md](speech/README.md) |
| Harness | the only importer of `llm/` | [services/model/noema_model/harness/README.md](../harness/README.md) |
| Voice | the only importer of `speech/` besides the harness | [services/model/noema_model/voice/README.md](../voice/README.md) |
| Import rules | the lint rules that bind this package | [tools/lint/pyrules.py](../../../../tools/lint/pyrules.py) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../../../.github/workflows/model.yml) |
| CI `arch-lint` | enforces the import boundaries of this service (`tools/lint/pyrules.py`) | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |

## How to run its tests

From `services/model/`: `python -m pytest` and `python -m mypy` (the `model` job in `.github/workflows/model.yml` runs both with the hash-locked `requirements-dev.lock`; `make test` and `make lint` at the repository root run them in a `.venv`).

## Sources and gaps

Read: the old README (its llm sections moved to `llm/README.md`), the `__init__.py` docstrings, the child folders. The old README said `speech/` had only refusing scaffolds; the Intron adapters now exist, see `speech/README.md`.
