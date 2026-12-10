# services/model/noema_model/platform/mtls

Date: 2026-12-06 · Status: built client side of the mutual-TLS link to the core

## What this is for

`client_ssl_context` builds the TLS context the model service uses when it calls the core: TLS 1.2 or later, server verified against the given CA with its hostname checked, and a client certificate presented. The listener side (requiring a client certificate) is set in the image, not here.

## Tasks and requirements

No task ID found in tasks.csv, status/ or the code.

- PERD REQs: REQ-SEC-002, REQ-API-005.
- SoT IDs cited by the code: INV-29.

## What is done

`__init__.py`: `client_ssl_context`, used by the evidence transport (`understanding/compiler/wiring.py`). The listener is tested in `tests/test_mtls_listener.py`.

## What is not done

No test aimed only at `client_ssl_context` was found by name; `tests/test_compile_wiring.py` and `tests/test_evidence_client.py` use it. Not recorded: a run against the real core certificates.

## Blockers and constraints

Must hold no core-database, Temporal or grant credential and never fall back to a shared bearer token (PERD §36.1).

## What it needs

Certificate files mounted at `/run/tls` (see `deploy/compose`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Evidence transport | caller | [services/model/noema_model/evidence/transport.py](../../evidence/transport.py) |
| Compose | mounts the certificates | [deploy/compose/docker-compose.yml](../../../../../deploy/compose/docker-compose.yml) |
| Platform (parent) | shared plumbing overview | [services/model/noema_model/platform/README.md](../README.md) |

## How to run its tests

From `services/model/`: `python -m pytest tests/test_mtls_listener.py tests/test_evidence_client.py`. The full suite is `python -m pytest`; CI runs it in `.github/workflows/model.yml`.

## Sources and gaps

Read: `__init__.py`, grep for callers.
