# services/model/noema_model/platform/blocking

Date: 2026-12-06 · Status: built bounded pool for blocking calls

## What this is for

The standard library's HTTP client blocks. This package gives each transport its own small pool of worker threads so a blocking call never runs on the event loop or on the shared default executor. A call that finds every worker busy is refused at once and not sent.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UND-12 – Async-safety check of the provider transport – tasks.csv says Done, blocked: false

- PERD REQs: REQ-TST-010, REQ-NFR-002.
- SoT IDs cited by the code: INV-16.

## What is done

`__init__.py`: `BoundedBlockingPool`. A slot stays taken until its thread returns. Tested through `tests/test_transport_async_safety.py`.

## What is not done

Nothing recorded as missing here. The pool sizes are configuration the service must be given (`NOEMA_MODEL_LLM_POOL_SIZE`, `NOEMA_MODEL_EVIDENCE_POOL_SIZE`); the code holds no default.

## Blockers and constraints

AGENT-16: no default size. A full pool is a refusal, not a queue.

## What it needs

A pool size from configuration for each transport.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| LLM transport | uses a pool | [services/model/noema_model/providers/llm/transport.py](../../providers/llm/transport.py) |
| Evidence transport | uses a pool | [services/model/noema_model/evidence/transport.py](../../evidence/transport.py) |
| Platform (parent) | shared plumbing overview | [services/model/noema_model/platform/README.md](../README.md) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../../../../.github/workflows/model.yml) |

## How to run its tests

From `services/model/`: `python -m pytest tests/test_transport_async_safety.py tests/test_transport.py`. The full suite is `python -m pytest`; CI runs it in `.github/workflows/model.yml`.

## Sources and gaps

Read: `__init__.py`, tasks.csv UND-12 (Done). Not recorded: measured load.
