# services/model

Date: 2026-12-06 · Status: the Python model service (Understanding built, voice library built, Explanation empty)

## What this is for

This is the second deployable of Noema: the Python service that reads a customer's words with a model and proposes what they mean. It is the only place in the system that holds a model or speech provider SDK or credential (INV-29). The Go core calls it over mutual TLS and treats everything it returns as untrusted data until the core's own schema gate has checked it. It has three packages of work: Understanding (read the request), Explanation (put verified facts into words) and Voice (speech in and out). See the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md) (Appendix A) for terms.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- PLT-01 – Create the noema skeleton per DEC-2026-10-13 R1 and PERD v1.5 §64.2 – tasks.csv says Done, blocked: false
- UND-01 – Model service skeleton (FastAPI) – tasks.csv says In progress, blocked: false
- UND-05 – Intent Compiler on the pack – tasks.csv says In progress, blocked: true
- UND-14 – The compile route (the intent route of noema#484) – tasks.csv says In progress, blocked: false
- UND-16 – The live compile acceptance run (A198) – tasks.csv says In review, blocked: true
- UND-13 – Model-drift canary – tasks.csv says In progress, blocked: true
- UND-12 – Async-safety check of the provider transport – tasks.csv says Done, blocked: false
- CON-03 – Codegen to Go and Pydantic – tasks.csv says Done, blocked: false
- VOI-16 – Voice latency in isolation – tasks.csv says In progress, blocked: true

- PERD REQs: REQ-INT-001, REQ-INT-002, REQ-INT-005, REQ-API-005, REQ-SEC-002, REQ-NFR-007, REQ-TST-010 (each sub-folder lists its own).
- SoT IDs cited by the code: INV-01, INV-02, INV-12, INV-21, INV-29, AGENT-13, AGENT-16, AGENT-28; SoT §35.6; PERD §64.2.

## What is done

- `noema_model/main.py` builds the FastAPI app: `/healthz` (alive), `/readyz` (200 only when the harness was built from `NOEMA_MODEL_HARNESS_CONFIG`; otherwise 503 with a reason that never carries a value) and the mounted compile route `POST /internal/v1/understanding:compile` (answers 503 `DEPENDENCY_UNAVAILABLE` unless `NOEMA_MODEL_COMPILE_CONFIG` names a configuration and the listener requires a client certificate).
- `Dockerfile`: Python 3.13 slim image, uvicorn started with `UVICORN_SSL_*` settings that require a client certificate (`CERT_REQUIRED`); files under `/run/tls` are mounted at run time. `tests/test_mtls_listener.py` starts the real service with those settings.
- `pyproject.toml`, `requirements.lock`, `requirements-dev.lock`: dependencies pinned with `==` and hashes (`pip install --require-hashes`); regenerate with `make lock-model`. Runtime dependencies are FastAPI, uvicorn, Pydantic, the OpenTelemetry API and `websockets` (the Intron client, approved under AGENT-14 by A249).
- The packages under `noema_model/`: `harness`, `providers`, `understanding` (gateway, gate, pipeline, resolution, compiler), `qualification`, `evidence`, `voice`, `platform`, `contracts` (generated). Each has its own README.
- `bench/`: settings and proposed manifests for the live voice baseline run. `tests/`: the pytest suite (see its README).
- Why the package is `noema_model/` and not the PERD §64.2 layout directly under `services/model/`: a top-level package called `platform` would shadow the standard library module of that name.

## What is not done

- No request path other than the compile route exists. The voice and explanation features have no route (`explanation/` is an empty boundary package; `voice/` is a library with no endpoint).
- UND-01's session introspection call to the core was not found in the code (no module under `noema_model/` calls a session endpoint). The mutual-TLS listener and the evidence client exist.
- No harness configuration is mounted by `deploy/compose/docker-compose.yml` (its `model` service sets only `NOEMA_MODEL_ADDR`, `NOEMA_MODEL_LLM_POOL_SIZE` and `NOEMA_MODEL_PROVIDER_PROFILE`), so a plain `make up` leaves `/readyz` at 503 with the reason. The values (providers, pins, routes, rates) are founder decisions (AGENT-16).
- `NOEMA_MODEL_EVIDENCE_POOL_SIZE` is a comment only in compose; `understanding/compiler/wiring.py` reads it when a compile configuration is given, so nothing sets it yet.
- No live provider run has happened: the provider adapters are tested against synthetic fixtures (`tests/fixtures/providers/README.md`, kept as written by the session that created it).
- `make model-bench-up` (compose override `deploy/compose/bench-model.yml`) was only checked with `docker compose config` by the earlier README author; whether the bind mount and uid mapping work end to end is not recorded here.

## Blockers and constraints

- INV-29 and PERD §41.1: no core database driver, Temporal client or grant key here; checked by the `manifest-model-db` and `py-cross-service` rules of `tools/lint/pyrules.py`. Only `harness/` may import `providers/` (rule `harness-only-providers`).
- INV-14 and AGENT-04: no industry or country terms in this service; packs are data.
- AGENT-16 and AGENT-28: no threshold, margin, TTL, retry budget or provider default is set here. A model version must be pinned and recorded.
- Bench cost files are not written by this service (Architect ruling A55 as recorded in the earlier README): `build_telemetry()` takes no environment; `benchmark/model_cost` supplies a cost-file telemetry from outside under `make model-bench-up`.
- A request with no usable time window is neither refused nor given a default window (A535, interim); the time slot stays unresolved so Trust can ask. A counterparty filter that is empty or over 64 characters is refused as `INPUT_INVALID`, never truncated.
- The OpenAI Decisions adapter is for synthetic data only: it has no dated snapshot (pinned-version rule unmet) and its data terms are not reviewed (PERD R-18).
- Blocking HTTP calls run on bounded worker pools (`NOEMA_MODEL_LLM_POOL_SIZE`, `NOEMA_MODEL_EVIDENCE_POOL_SIZE`); a missing or invalid value refuses to start (UND-12).
- `.github/CODEOWNERS` lists no path under `services/model/`; the protected paths it does list (`/contracts/`, `/packs/`, `/benchmark/qualification/records/`, `/.github/`) are inputs to this service, not part of it.

## What it needs

- Founders: a dated snapshot or accepted alias for the Decisions API, `native_yes_threshold`, any choice-confidence threshold, the harness configuration and provider selection.
- Provider data-terms review (PERD R-18) before any non-synthetic data reaches a provider; a live provider key to record real responses.
- The core's side of the schema gate and the compile client (`services/core/understanding`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Core service | the other deployable; it calls this service over mutual TLS | [services/core](../core) |
| deploy/compose | runs the `model` service and the bench overrides | [deploy/compose/docker-compose.yml](../../deploy/compose/docker-compose.yml) |
| benchmark/model_cost | cost-file telemetry handed to `create_app` under `make model-bench-up` | [benchmark/model_cost](../../benchmark/model_cost) |
| Contracts | the JSON Schemas the generated models in this service are built from | [contracts/README.md](../../contracts/README.md) |
| Packs | data the service reads (never imports as code) | [packs/README.md](../../packs/README.md) |
| Qualification records | model qualification records the gate reads | [benchmark/qualification](../../benchmark/qualification) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../.github/workflows/model.yml) |
| CI `arch-lint` | enforces the import boundaries of this service (`tools/lint/pyrules.py`) | [.github/workflows/arch-lint.yml](../../.github/workflows/arch-lint.yml) |
| Import rules | the lint rules that bind this package | [tools/lint/pyrules.py](../../tools/lint/pyrules.py) |
| CI `bench-model-up` | brings the model up for bench runs | [.github/workflows/bench-model-up.yml](../../.github/workflows/bench-model-up.yml) |
| UI | the customer page is served separately and talks to the core, never to this service | [ui](../../ui) |

## How to run its tests

From `services/model/`: `python -m pytest` and `python -m mypy` (the `model` job in `.github/workflows/model.yml` runs both with the hash-locked `requirements-dev.lock`; `make test` and `make lint` at the repository root run them in a `.venv`). Provider contract tests read synthetic fixtures; no live provider run exists.

## Sources and gaps

Read: the old README, `main.py`, `Dockerfile`, `pyproject.toml`, `deploy/compose/docker-compose.yml` (model service), `.github/workflows/model.yml`, `tools/lint/pyrules.py`, tasks.csv rows, `git log`. The old README's "Status (T5 and T6.3)" paragraph said the schema gate, lexicon, voice and the compile route were not built; the code shows them built, so it was replaced. tasks.csv says UND-12 and CON-03 are Done and UND-01 In progress; the code has no session introspection. Not recorded: whether `make model-bench-up` works end to end; whether any live provider was ever called.
