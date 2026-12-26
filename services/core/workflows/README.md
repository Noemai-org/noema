# services/core/workflows

Date: 2026-12-06 · Status: escalate workflow built and registered; clarification timer built and registered

## What this is for

Temporal workflows and activities of the core. Workflow code does no I/O and reads no clock; every effect is an activity (INV-30). Postgres is authoritative; a workflow result is only a convenience. Today: `EscalateCase` (create the case, read it back by key, ask Trust for a route grant, route it) and `ClarificationLapse` (the clarification timer of AMB-05). The core worker in `cmd/core` runs them.

## Tasks and requirements

- OUT-03 – Temporal workflows: outcome watch, confirmation expiry, recovery, callback delivery – Backlog per tasks.csv.
- STM-04 – The core's Temporal worker – In progress (blocked=true) per tasks.csv.
- AMB-05 – Clarification timeout, abandonment and resume – Backlog (blocked=true) per tasks.csv (`lapse.go`).
- TRU-10 – Disposition linkage – In progress per tasks.csv (`escalate_disposition_test.go`). OUT-01 – Done per tasks.csv. TEN-05 appears in `ten05_test.go` (simulated clock with Temporal test time; not looked up in tasks.csv).
- REQ-VER-004, REQ-EXE-006, REQ-OPS-003, REQ-AMB-006; INV-30.

## What is done

- `retry.go` (table of which activity retries how; a scanner test holds every `MaximumAttempts` to it), `options.go`, `escalate.go` and `activities.go` (the `EscalateCase` workflow and `GrantExecutor`, `CaseReader`, `RouteGrantIssuer` ports), `lapse.go` (`ClarificationLapse`, `ReadLapseDue`, `ApplyLapse`), `doc.go`.
- `redecide.go` (TRU-05, US-08, US-20): when Execution voids a grant before it is spent because the policy changed, the grant expired, a fact changed or the facts could not be read, `EscalateCase` asks Trust to decide the same step again and presents the new grant. For example: the grant was made under policy 3.1, 3.2 was published, the grant is void, Trust decides under 3.2. One step presents at most `MaxDispatchesPerKey` grants (the budget of an ordinary write, in the workflow's input). Any other void, a spent grant, a receipt or a refusal by Trust stops the case as before; a case started without the budget behaves as before.
- Tests use the Temporal SDK in-process test environment: `escalate_test.go`, `escalate_disposition_test.go`, `lapse_test.go`, `retry_test.go`, `register_test.go`, `ten05_test.go`. `replay_test.go` runs `EscalateCase` through the SDK's history replayer: it proves determinism, not a live restart.
- `cmd/core/worker.go` registers `EscalateCase`; `cmd/core/wire_worker.go` wires its ports. `cmd/core/compose_lapses.go` registers `ClarificationLapse` on the same worker and starts it (AMB-05).
- Tests use the Temporal SDK in-process test environment: `escalate_test.go`, `escalate_disposition_test.go`, `lapse_test.go`, `retry_test.go`, `register_test.go`, `ten05_test.go`.
- `cmd/core/worker.go` registers `EscalateCase`; `cmd/core/wire_worker.go` wires its ports. `cmd/core/compose_lapses.go` registers `ClarificationLapse` on the same worker and starts it (AMB-05).
- Tests use the Temporal SDK in-process test environment: `escalate_test.go`, `escalate_disposition_test.go`, `lapse_test.go`, `retry_test.go`, `register_test.go`, `ten05_test.go`. `replay_test.go` runs `EscalateCase` through the SDK's history replayer: it proves determinism, not a live restart.
- `cmd/core/worker.go` registers `EscalateCase`; `cmd/core/wire_worker.go` wires its ports.

## What is not done

- Outcome watches, confirmation expiry, recovery and callback delivery workflows (OUT-03, Backlog).
- A run against the Temporal server of the Compose stack is not recorded here.

## Blockers and constraints

- Workflow code does no I/O, reads no wall clock, holds no authoritative state, imports no model or provider client (INV-30; `doc.go`). A write activity runs once: Temporal never retries a write (REQ-EXE-006, D8). Its end state is AWAITING_VERIFICATION, never "succeeded": that word belongs to Outcome.
- The Temporal SDK is approved (DEC-2026-10-25, AGENT-14); no new dependency without an [OPEN] entry. Timeouts come from configuration with no default (REQ-OPS-003, AGENT-16). No CODEOWNERS line for this folder.

## What it needs

- A Temporal server (self-hosted; `deploy/compose`); configuration `NOEMA_TEMPORAL_*`; the Trust grant issuer adapter.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| cmd/core worker | registers and runs the workflows | [services/core/cmd/core/worker.go](../cmd/core/worker.go) |
| execution/bridge | `GrantExecutor` and `CaseReadBack` | [services/core/execution/bridge](../execution/bridge) |
| lapse | pure rule used by the timer | [services/core/orchestrator/lapse](../orchestrator/lapse) |
| lapse/pgread | Postgres read behind `LapseReader` | [services/core/orchestrator/lapse/pgread](../orchestrator/lapse/pgread) |
| deploy/compose | Temporal in the Compose stack | [deploy/compose](../../../deploy/compose) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./workflows/...`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`. CI also runs `go test -count=1 -run ^TestTEN0[25] ./outcome/verifier/ ./trust/decide/ ./workflows/` (a step in `core.yml`).

## Sources and gaps

- Read: old README, file headers, `cmd/core/worker.go`.
- Contradiction: the old README said the worker is not built; it is built. The old claim that `RouteGrantIssuer` has no Trust implementation was not re-checked.

## Earlier notes (kept from earlier sessions)

**What it does.** Temporal workflows and activities. Workflow code does no I/O and reads no clock; every effect is an activity (INV-30). Postgres is authoritative; a workflow's result is a convenience.

**REQs.** REQ-VER-004 (Temporal for durable work), REQ-EXE-006 (a write activity runs once).

**Built.**
- `retry.go`: the table of activities and how each retries (write: one attempt; read: bounded attempts with backoff), and `options.go`, which turns it into Temporal options. A scanner test holds every `MaximumAttempts` in the core to the rule.
- `escalate.go` and `activities.go`: the workflow `EscalateCase` for the graph `fin.graph.escalate` (create the case, read it back by the receipt's idempotency key, ask Trust for a route grant bound to the version token read back, route). It stops at the first write that is not acknowledged; nothing further is written and Temporal never retries a write. Its end state is `AWAITING_VERIFICATION`, never "succeeded": that word belongs to Outcome.
- The activities call three ports: `GrantExecutor` (implemented over the controller by `execution/bridge.GrantExecutor`), `CaseReader` (over the case adapter, `execution/bridge.CaseReadBack`) and `RouteGrantIssuer` (Trust: not built; tests supply a stand-in that signs with a synthetic key).

**Not built.** Outcome watches, confirmation expiry, recovery and callback delivery workflows (OUT-03); running against the Temporal server of the Compose stack (the worker and the registration of `EscalateCase` now exist in `cmd/core/worker.go`, and the clarification timer in `cmd/core/compose_lapses.go`). The tests use the Temporal SDK's in-process test environment.

**Tests.** `go test ./workflows/...` from `services/core/`: order of calls, stop on every kind of non-acknowledged write, no Temporal retry of a write, bounded read retries, refusal of incomplete input, options equal to the declared policy, and a static check that the workflow file imports nothing that does I/O.
