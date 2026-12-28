# services/core/workflows

Date: 2026-12-26 · Status: clarification timer built and registered

## What this is for

Temporal workflows and activities of the core. Workflow code does no I/O and reads no clock; every effect is an activity (INV-30). Postgres is authoritative; a workflow result is only a convenience. Today there is one: `ClarificationLapse` (the clarification timer of AMB-05). The core worker in `cmd/core` runs it. The workflow that escalated to a case system left with that system on 26 Dec 2026 (A2309): an escalation is a handoff in the Record, worked in the console, and needs no workflow.

## Tasks and requirements

- OUT-03 – Temporal workflows: outcome watch, confirmation expiry, recovery, callback delivery – Backlog per tasks.csv.
- STM-04 – The core's Temporal worker – In progress (blocked=true) per tasks.csv.
- AMB-05 – Clarification timeout, abandonment and resume – Backlog (blocked=true) per tasks.csv (`lapse.go`).
- TEN-05 appears in `ten05_test.go` (simulated clock with Temporal test time; not looked up in tasks.csv).
- REQ-VER-004, REQ-EXE-006, REQ-OPS-003, REQ-AMB-006; INV-30.

## What is done

- `retry.go` (the table of which activity retries how; a scanner test holds every `MaximumAttempts` in the core to it), `options.go`, `lapse.go` (`ClarificationLapse`, `ReadLapseDue`, `ApplyLapse`), `doc.go`.
- `cmd/core/worker.go` builds the worker; `cmd/core/compose_lapses.go` registers `ClarificationLapse` on it and starts it (AMB-05).
- Tests use the Temporal SDK's in-process test environment: `lapse_test.go`, `retry_test.go`, `register_test.go`, `ten05_test.go`. `replay_test.go` runs the timer through the SDK's history replayer: it proves determinism, not a live restart.

## What is not done

- Outcome watches, confirmation expiry, recovery and callback delivery workflows (OUT-03, Backlog).
- A run against the Temporal server of the Compose stack is not recorded here.

## Blockers and constraints

- Workflow code does no I/O, reads no wall clock, holds no authoritative state, imports no model or provider client (INV-30; `doc.go`). A write activity runs once: Temporal never retries a write (REQ-EXE-006, D8). No workflow says "succeeded": that word belongs to Outcome.
- The Temporal SDK is approved (DEC-2026-10-25, AGENT-14); no new dependency without an [OPEN] entry. Timeouts come from configuration with no default (REQ-OPS-003, AGENT-16). No CODEOWNERS line for this folder.

## What it needs

- A Temporal server (self-hosted; `deploy/compose`); configuration `NOEMA_TEMPORAL_*`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| cmd/core worker | registers and runs the workflows | [services/core/cmd/core/worker.go](../cmd/core/worker.go) |
| lapse | pure rule used by the timer | [services/core/orchestrator/lapse](../orchestrator/lapse) |
| lapse/pgread | Postgres read behind `LapseReader` | [services/core/orchestrator/lapse/pgread](../orchestrator/lapse/pgread) |
| deploy/compose | Temporal in the Compose stack | [deploy/compose](../../../deploy/compose) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./workflows/...`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`. CI also runs `go test -count=1 -run ^TestTEN0[25] ./outcome/verifier/ ./trust/decide/ ./workflows/` (a step in `core.yml`).

## Sources and gaps

- Read: old README, file headers, `cmd/core/worker.go`.
