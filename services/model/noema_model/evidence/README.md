# services/model/noema_model/evidence

Date: 2026-12-06 · Status: built client of the core's candidate-read API

## What this is for

When the model service needs the customer's own past records (for example, which of their recent transfers a request could mean), it asks the core, never the database. This package is that client: one request, one response, over mutual TLS. The understanding pipeline is handed it as a `CandidateSource` and never imports HTTP itself.

## Tasks and requirements

No task ID found in tasks.csv, status/ or the code.

- PERD REQs: REQ-CTX-006, REQ-AMB-002, REQ-SEC-002.
- SoT IDs cited by the code: INV-29, INV-12; written to `candidates-request.v1` and `candidates-response.v1`.

## What is done

- `client.py` (`EvidenceClient`): sends exactly the contract's request fields and refuses the whole response on any unknown or missing field, wrong type, too many candidates or duplicate.
- `transport.py` (`EvidenceTransport`): one HTTPS POST with a client certificate, a hard deadline, no redirects and a response size cap; plain HTTP only to a loopback host when a test builds it so. Runs on its own bounded worker pool (`noema_model/platform/blocking`); a busy pool raises `CandidateSourceError` at once.
- Tests: `tests/test_evidence_client.py`.

## What is not done

`NOEMA_MODEL_EVIDENCE_POOL_SIZE` is read by `evidence_pool_size` when the compile wiring builds the transport; compose does not set it, so a compile configuration needs it added. The core has `services/core/evidence/candidates_api/reader.go`; whether its HTTP route is mounted in the running core was not established. No live core was called by these tests (not recorded as run).

## Blockers and constraints

Must not be imported by the pipeline, nor import providers or the harness (package docstring). Sends no field the contract does not define. The evidence pool size has no default (AGENT-16).

## What it needs

The core's candidate-read route and the mTLS certificates (`deploy/compose`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Pipeline | receives this client as its `CandidateSource` | [services/model/noema_model/understanding/pipeline/README.md](../understanding/pipeline/README.md) |
| Compiler wiring | builds the transport and client | [services/model/noema_model/understanding/compiler/README.md](../understanding/compiler/README.md) |
| Platform blocking pool | bounded worker threads | [services/model/noema_model/platform/blocking/__init__.py](../platform/blocking/__init__.py) |
| Contracts | candidate request and response schemas | [contracts/README.md](../../../../contracts/README.md) |
| Core service | the other deployable; it calls this service over mutual TLS | [services/core](../../../core) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../../../.github/workflows/model.yml) |

## How to run its tests

From `services/model/`: `python -m pytest tests/test_evidence_client.py`. The full suite is `python -m pytest`; CI runs it in `.github/workflows/model.yml`.

## Sources and gaps

Read: the three module docstrings, `git log`, tasks.csv. No task ID names this client in tasks.csv; UND-05 and UND-12 are the nearest cited ones (code comments).
