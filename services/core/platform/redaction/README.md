# services/core/platform/redaction

Date: 2026-12-06 · Status: built and installed on the core's logger and events route

## What this is for

The mandatory redactor of the core (ruling A154, PERD 44.2). No digit run longer than four may reach a log, trace or event. `MaskAccountNumbers` masks longer runs to asterisks plus the last four, in any Unicode script and across any number of separators (the Record append guard's set). `Handler(inner)` wraps an `slog.Handler` so no message or attribute reaches it unmasked; `FilterAttributes` is the trace attribute filter. A value under a secret-looking key (`token`, `password`, `authorization`, ...) or one it cannot read safely becomes `[REDACTED]`. Strings are also scanned for bearer tokens and `secret = value` pairs.

## Tasks and requirements

- SEC-03 – Masking and redaction on every surface – In review, blocked=true (tasks.csv)
- REC-02 – correlation chain and redaction of logs – Ready (tasks.csv; `telemetry` carries this)
- PERD: REQ-SEC-003, REQ-OBS-002 (AGENT-13, POC-NFR-06). Rulings A154, A259, A289.

## What is done

- `redaction.go`: `New()` (takes no threshold), `MaskAccountNumbers`, `Handler`, `FilterAttributes`, `Exemptions()` (typed ID, RFC 3339 timestamp, and numeric fields ending `_minor`, `_count`, `_bytes`, duration keys). Depth 8 and 4096-member bounds on containers.
- Installed in `cmd/core`: `compose.go` wraps the process logger (`redaction.New().Handler(...)`) and `wire_events.go` passes `MaskAccountNumbers` to the events route. (The old README said it was not installed; the code now does.)
- Tests: `redaction_test.go`, `separators_test.go` (compares every code point with the Record guard). `edge/session/no_echo_test.go` checks a refused request echoes no run of five digits.

## What is not done

- Known limits kept from the old README: a comma ends a run (`20,000,000` stays readable); a bare date is masked; secrets in free text with no key word are not found; a typed ID or timestamp can carry some digits inside its shape (the leak scanner `tools/ci/leakscan.py` is the second wall).
- The trace attribute filter is not mounted in `cmd/core` (no tracer middleware is mounted either).
- The separator class is a copy of the Record guard's, not an import.

## Blockers and constraints

Standard library only (`record/` is a P0 path). The exemption list is an AGENT-16 constant a Founder approves. A log line is diagnostic, never proof (AGENT-21).

## What it needs

SEC-03 review; a single shared digit-run definition (needs a contract change, see `platform/masking`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `cmd/core` | installs the handler | [cmd/core](../../cmd/core/) |
| `platform/telemetry` | uses the filter | [telemetry](../telemetry/) |
| `record/payloadguard` | source of the separator set; oracle in tests | [payloadguard](../../record/payloadguard/) |
| `edge/session` | no-echo test | [session](../../edge/session/) |
| Leak scanner | second wall | [tools/ci](../../../../tools/ci/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./platform/redaction/...`.

## Sources and gaps

Read: old README, headers of `redaction.go`, `compose.go`, `wire_events.go`. The mutation counts in the old README (30 plus 59) were not re-run and are not repeated.
