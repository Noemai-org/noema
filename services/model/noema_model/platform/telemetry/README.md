# services/model/noema_model/platform/telemetry

Date: 2026-12-06 · Status: built telemetry interface and trace context

## What this is for

The harness and pipeline report what happened through a narrow `Telemetry` interface (null, in-memory and OpenTelemetry-span implementations), and structured logs go through the redactor. `tracecontext.py` continues the trace the core sends on the internal link. A log line is diagnostic, never proof of an outcome.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- REC-02 – Correlation chain in headers, traceparent, logs and spans – tasks.csv says Ready, blocked: false
- PLT-05 – Secrets – tasks.csv says In progress, blocked: true

- PERD REQs: REQ-OBS-001, REQ-OBS-002, REQ-AUD-004, REQ-SEC-003.
- SoT IDs cited by the code: AGENT-21.

## What is done

`__init__.py`: the `Telemetry` interface and its implementations; `tracecontext.py`: parsing of the trace context the core sends. Tests: `tests/test_main_telemetry.py`, `tests/test_trace_continuation.py`.

## What is not done

The Prometheus exporter and log shipping are not here (per the old README: left to REC-02 and PLT-05; tasks.csv: REC-02 Ready, PLT-05 In progress blocked).

## Blockers and constraints

Must log nothing the redactor has not seen. The trace header is never trusted for identity; the route that reads it is mounted only on a listener that requires a client certificate.

## What it needs

REC-02's correlation-chain conventions and PLT-05's secrets decision.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/model_cost | supplies cost-file telemetry from outside | [benchmark/model_cost](../../../../../benchmark/model_cost) |
| Redaction | run before any log | [services/model/noema_model/platform/redaction/README.md](../redaction/README.md) |
| Platform (parent) | shared plumbing overview | [services/model/noema_model/platform/README.md](../README.md) |

## How to run its tests

From `services/model/`: `python -m pytest tests/test_main_telemetry.py tests/test_trace_continuation.py`. The full suite is `python -m pytest`; CI runs it in `.github/workflows/model.yml`.

## Sources and gaps

Read: both module docstrings and the test names.
