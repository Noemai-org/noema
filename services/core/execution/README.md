# services/core/execution

Date: 2026-12-06 · Status: container of the Execution packages; the invariant-to-test map for Execution

## What this is for

Execution is the part of the core that carries out exactly what one Decision Grant allows, once. It checks the grant, writes the idempotency key and spends the grant in one transaction, re-reads the target, makes one conditional write and signs a receipt. It never decides what to do and cannot say whether the write worked; Outcome does that. The composition code in `cmd/core` and the workflow executors call it. This README indexes the packages and keeps the invariant-to-test map.

## Tasks and requirements

- EXE-01 – Registry loader – tasks.csv says Done
- EXE-02 – Execution Controller E1 to E11: grant checks – tasks.csv says Done
- EXE-03 – Idempotency key exactly as PERD §27.2: "idk_v1_" + hex(SHA-256(LP(tenant_id) ‖ LP(principal_id) ‖ ... – tasks.csv says Done
- EXE-04 – Conditional writes with expected version – tasks.csv says Done
- EXE-05 – ROUTE_TO_INTERNAL_OWNER, RECORD_INVESTIGATION_EVIDENCE and LOG_COMPLAINT_REFERENCE end to end, each ... – tasks.csv says In progress (blocked: true)
- EXE-06 – Tenant kill switch: no grant issued and no write dispatched while on – tasks.csv says Backlog
- EXE-07 – W3: Ed25519 receipt signing in core-execution: private key outside PostgreSQL from the secret store – tasks.csv says In progress (blocked: true)
- EXE-08 – W4: database-side verification of receipts with the approved extension – tasks.csv says In progress (blocked: true)
- EXE-11 – N4 · Action-bound dispatch – tasks.csv says Unassessed
- PLN-01 – Deterministic Planner and canonical plan hash – tasks.csv says In progress (blocked: true)
- CAP-01 – Per-capability limits, timeouts and circuit breakers from descriptor data – tasks.csv says In progress (blocked: true)
- RCV-01 – Recovery evaluation through Trust (minimum for the slice: UNKNOWN → ESCALATE with ops alert) – tasks.csv says Done
- RCV-02 – Recovery budget (2 dispatches) and escalation when spent – tasks.csv says In progress (blocked: true)
- TST-01 – Property tests INV-03, INV-07, INV-08, INV-05, INV-18 wired into CI – tasks.csv says Done
- TST-05 – Crash-point matrix: kill the core before the spend commits, after it and before dispatch, after ... – tasks.csv says In progress (blocked: true)
- PERD REQs named in `doc.go` and the earlier README: REQ-EXE-002, REQ-EXE-003, REQ-CAP-002. SoT: §13, INV-01, INV-03, INV-05, INV-07, INV-08, INV-18; PERD §24 to §27, §45.2.

## What is done

- The packages in the table below. The controller (`controller`) implements the E1 to E11 protocol of PERD §27.1 over ports; `ledger` is its Postgres side; `bridge` joins it to a connector. End-to-end tests are in `adapters/outcome_e2e`.
- The invariant-to-test map below is current as of the test files read: INV-03, INV-07 and INV-08 have property tests and exhaustive twins in `controller`; INV-05 is covered by `registry/scan_test.go` and `registry/property_test.go`; INV-18 by `planner/property_test.go`.
- The properties use `pgregory.net/rapid` (test-only; the earlier README cites DEC-2026-11-03). Run more cases with `-rapid.checks=1000`.

## What is not done

- **Composed after G1 (A970, 6 Dec 2026):** `execution/recovery` and `execution/limits` have no production caller and none is expected before G1; they are composed afterwards (A970). `/readyz` names "execution: verifier not built" for the write path's verifier, and a `recovery` gap for the orchestrator's recovery slice; no `/readyz` line names `execution/limits`. Details: [recovery](recovery/README.md), [limits](limits/README.md).

- Not wired from non-test code (grep over `services/core`): `execution/recovery` and `execution/limits` have no importer; `execution/breaker` is imported only by `limits`. The recovery and limits behaviour is therefore proven by tests but not yet on the production path.
- tasks.csv rows still open: EXE-05, EXE-07, EXE-08, EXE-09, CAP-01, RCV-02, PLN-01, TST-05 are In progress; EXE-06, EXE-10, CAP-02, CAP-03, PLN-02, PLN-03, RCV-03, RCV-04 are Backlog; EXE-11 to EXE-17 are Unassessed.
- The earlier README said the Postgres ledger and the case adapter were not built and that `planner/`, `registry/` and `recovery/` were empty; all of that is stale and was removed.

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Execution carries out exactly what a grant allows, once. It has no discretion: no retry without a new grant (AGENT-08), a timeout, a 5xx or silence is `OUTCOME_UNKNOWN` (INV-07), an HTTP 200 is not an outcome (INV-04, AGENT-21), and it cannot declare success (Outcome does).
- No write without a valid, unspent, revalidated grant (INV-03, INV-17). No float anywhere in the money path (arch-lint `money-float-area`).
- `/services/core/execution/` is a protected path in `.github/CODEOWNERS` and a Tier 1 path for review (AGENTS.md section 11): SR READY, green CI, a Founder approval.
- INV-14 / AGENT-04: no industry or country term and no hard-coded pack identifier in core code. Limits, budgets and thresholds come from pack data (AGENT-16, REQ-AGT-005).

## What it needs

- Founder or Architect decisions on items still marked interim in the child READMEs.
- Pack data: execution limits, capability descriptors and action graphs (`packs/`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| controller | spend-and-dispatch E1 to E11 | [services/core/execution/controller/README.md](controller/README.md) |
| ledger | Postgres ledger and grant source | [services/core/execution/ledger/README.md](ledger/README.md) |
| bridge | joins the controller to a connector | [services/core/execution/bridge/README.md](bridge/README.md) |
| adapters/outcome_e2e | end-to-end tests, on the ledger target | [services/core/adapters/outcome_e2e.md](../adapters/outcome_e2e.md) |
| registry | capability registry | [services/core/execution/registry/README.md](registry/README.md) |
| planner | deterministic plans and the plan hash | [services/core/execution/planner/README.md](planner/README.md) |
| breaker | per-capability circuit breaker and rate limit | [services/core/execution/breaker/README.md](breaker/README.md) |
| limits | loads limits and budget from pack data | [services/core/execution/limits/README.md](limits/README.md) |
| recovery | recovery after an uncertain write | [services/core/execution/recovery/README.md](recovery/README.md) |
| slotsettle | Execution settles its own effect slot from Outcome's verdict, read as Record events (EXE-14, A1113); not wired into `cmd/core` | [services/core/execution/slotsettle/README.md](slotsettle/README.md) |
| signing | Ed25519 receipt signing | [services/core/execution/signing/README.md](signing/README.md) |
| controlplane | tenant kill switch control plane | [services/core/execution/controlplane/README.md](controlplane/README.md) |
| Trust | issues grants; never imported here | [services/core/trust/README.md](../trust/README.md) |
| Outcome | verifies after Execution | [services/core/outcome/README.md](../outcome/README.md) |
| workflows | Temporal workflows that call executors | [services/core/workflows](../workflows) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./execution/...` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). Replay one simulation seed with `NOEMA_DST_SEED=<seed> go test -run TestDeterministicSimulation ./execution/controller/` (from the earlier README). Tests that need PostgreSQL build a throwaway database through `internal/testpg`; they need a reachable PostgreSQL server. 

## Sources and gaps

- Read: the earlier `execution/README.md` (its invariant table is kept and corrected), `doc.go`, importer greps, tasks.csv.
- Not recorded: which of the Backlog tasks have partial code (the status files hold the detail).
