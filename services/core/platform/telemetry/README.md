# services/core/platform/telemetry

Date: 2026-12-06 · Status: slice 1 built (trace context and correlation chain); not fully mounted

## What this is for

Carries the "correlation chain" of one request: a W3C trace context minted at the edge (a caller's `traceparent` is never adopted), the correlation ID in the context, a logger bound to that ID, and the two headers on an outgoing call to the model service (`Noema-Correlation-Id` and a child `traceparent`). It uses the standard library only.

## Tasks and requirements

- REC-02 – Correlation chain in headers, traceparent, logs and spans; OpenTelemetry in both services – Ready (tasks.csv; this is slice 1)
- PERD: REQ-AUD-004, REQ-OBS-002, REQ-SEC-003.

## What is done

`trace.go`: `Tracer`, `NewTracer`, `Root`, `Child`, `ParseTraceparent`. `chain.go`: `WithTrace`, `WithCorrelation`, `CorrelationFrom`, `TraceFrom`, `Logger`, `Inject`, `Tracer.Middleware`. Used by `edge/session` (puts the correlation ID in the chain), `understanding/client.go` (`Inject`) and `cmd/core/compose_injection.go`. Tests: `chain_test.go`, `trace_test.go`.

## What is not done

- No non-test caller of `NewTracer` or `Tracer.Middleware` was found in `cmd/core`, so a trace context is not minted in production.
- The OpenTelemetry SDK and exporter, metrics, the log linter, and the Temporal memo and search attributes (`status/REC-02.md` open points 5 and 7).
- The trace identifier is deliberately not a log field (the redactor masks long hex digit runs).

## Blockers and constraints

Standard library only. Intended mount: `Tracer.Middleware()` outside `edge/session.Middleware` (composition is EL's, `cmd/core`). The correlation ID is data, not identity (INV-12).

## What it needs

Composition in `cmd/core` (EL); the OpenTelemetry decision (`status/REC-02.md`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `edge/session` | puts the correlation ID in the chain | [session](../../edge/session/) |
| `understanding` | sends the chain to the model service | [understanding](../../understanding/) |
| `platform/redaction` | log and attribute masking | [redaction](../redaction/) |
| Model service | receives the headers | [model](../../../model/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./platform/telemetry/...`.

## Sources and gaps

Read: old README, function lists, import and call grep. Not run: tests.
