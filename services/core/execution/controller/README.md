# services/core/execution/controller

Date: 2026-12-06 · Status: built: spend-and-dispatch E1 to E11 over ports, classification, sweeper

## What this is for

The controller is Execution's engine. Given a grant ID it verifies the grant, commits the idempotency key and spends the grant in one transaction, re-reads the target, makes one conditional write, and signs a receipt. Everything outside the process (the store, the grants, the target) is a port, so the same code runs against a simulated world in tests and against Postgres and the case adapter in production. It classifies the transport result but never declares success.

## Tasks and requirements

- EXE-02 – Execution Controller E1 to E11: grant checks – tasks.csv says Done
- EXE-03 – Idempotency key exactly as PERD §27.2: "idk_v1_" + hex(SHA-256(LP(tenant_id) ‖ LP(principal_id) ‖ ... – tasks.csv says Done
- EXE-04 – Conditional writes with expected version – tasks.csv says Done
- EXE-05 – ROUTE_TO_INTERNAL_OWNER, RECORD_INVESTIGATION_EVIDENCE and LOG_COMPLAINT_REFERENCE end to end, each ... – tasks.csv says In progress (blocked: true)
- EXE-06 – Tenant kill switch: no grant issued and no write dispatched while on – tasks.csv says Backlog
- EXE-07 – W3: Ed25519 receipt signing in core-execution: private key outside PostgreSQL from the secret store – tasks.csv says In progress (blocked: true)
- EXE-11 – N4 · Action-bound dispatch – tasks.csv says Unassessed
- TST-01 – Property tests INV-03, INV-07, INV-08, INV-05, INV-18 wired into CI – tasks.csv says Done
- TST-05 – Crash-point matrix: kill the core before the spend commits, after it and before dispatch, after ... – tasks.csv says In progress (blocked: true)
- PERD REQs in `doc.go`: REQ-EXE-001 to REQ-EXE-008. SoT: INV-03, INV-04, INV-07, INV-08, INV-17; PERD §27.1, §27.2 (idempotency key).

## What is done

- `Controller.Execute(ctx, tenantID, grantID)` and `Controller.Recover` (the sweeper for spent attempts with no receipt) in `controller.go` and `recover.go`.
- `Controller.RecoverAged` (`recover_aged.go`) and `RecoveryLoop` (`recover_loop.go`): the caller of the sweeper (A2030). The loop runs every required interval, per tenant, under a required deadline, for the attempts spent at least a required minimum age ago (a live Execute may still hold a younger one); it dispatches nothing. No default for any of the three (AGENT-16); `cmd/core` composes it.
- `Classify` (`classify.go`): transport result to execution state; timeout, 5xx and silence give `OUTCOME_UNKNOWN`.
- `precedence.go`: compensation precedence at E7 (REQ-RES-004). `Precedence` asks a `CompensationReader` before the inner `Revalidator`, for every capability. A compensation voids the grant as `STATE_CHANGED`, a listed capability's too (A1965). A state that cannot be established voids it as `REVALIDATION_UNAVAILABLE`, except for a capability the pack lists (`AllowedInDoubt`, the pack's `allowed_under_freeze`), which goes on to the inner `Revalidator`. `cmd/core/compose_compensation.go` composes it (RES-04).
- `stepparams.go`: step-parameter handling; the params that leave the controller are a copy hashed against the grant's `params_hash` before the spend (EXE-11 commits in `git log`, N4).
- The connector tier gate of a governed write (`tiergate.go`, EXE-15, REQ-EXE-010): at bind (E5), again at E7 and once more inside the spend transaction (`TierCheck.Judge`, asked by the grant store) the Controller asks its `Qualifier` for the current signed qualification of the plan step's connector command and applies `connector.Gate` (a write after a recorded approval, the grant's confirmation, needs tier B or better; any other needs tier A) and the capability's `min_connector_tier`. A shortfall voids the grant (`BINDING_MISMATCH` at bind, `STATE_CHANGED` at E7, with `REVALIDATION_FAILED` naming `connector_tier:<reason>`), puts the verdict in `Outcome.Connector` and never dispatches; a qualification that cannot be read stops the protocol with nothing spent (bind) or voids the grant (E7). A governed step with no connector, command, minimum tier or `Qualifier` is refused at bind.
- Ports in `ports.go` (`GrantSource`, `Qualifier`, `KeyVerifier` (an Authoriser over Trust's public keys: E1 verifies and cannot sign, SEC-20), `ReceiptSigner`, `Binder`, `Revalidator`, `Ledger`, `Dispatcher`, `AgentKeys`).
- The agent key-list answer at the spend (BEN-39 P4, OD-P-228 point 4, S4): `SpendResult.AgentKeysInvalid` returns `Outcome.AgentKeysInvalid` with nothing written, the grant still ISSUED and nothing retried (Q7); `SpendResult.AgentCredentialRevoked` voids the grant as a brake hit does (`WRITES_DISABLED`) and then records `SECURITY_EVENT CREDENTIAL_REVOKED` (record-event.v6) with ids only.
- Tests: property tests for INV-03, INV-07, INV-08 with exhaustive twins, crash-point tests (14 boundaries per the earlier README), a seeded deterministic simulation of 10,000 interleavings (`sim_*_test.go`, `dst_test.go`), and `action_bound_dispatch_test.go`.
- `testdata/` is data only: `regression_seeds.json` (replayed by `TestRegressionSeeds`; `seeds` is empty today) and `testdata/rapid/` (see below).

## What is not done

- Task statuses in tasks.csv: EXE-05 and EXE-07 In progress, EXE-06 Backlog, EXE-11 Unassessed. The `git log` shows EXE-11 red and green commits on this path; whether that task is finished is not recorded here.
- `doc.go` says the Postgres and Temporal implementations wait for the dependency decision; that is stale (`execution/ledger` exists and `cmd/core/execution_side.go` wires it).

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Execution carries out exactly what a grant allows, once. It has no discretion: no retry without a new grant (AGENT-08), a timeout, a 5xx or silence is `OUTCOME_UNKNOWN` (INV-07), an HTTP 200 is not an outcome (INV-04, AGENT-21), and it cannot declare success (Outcome does).
- No write without a valid, unspent, revalidated grant (INV-03, INV-17). No float anywhere in the money path (arch-lint `money-float-area`).
- `/services/core/execution/` is a protected path in `.github/CODEOWNERS` and a Tier 1 path for review (AGENTS.md section 11): SR READY, green CI, a Founder approval.
- INV-14 / AGENT-04: no industry or country term and no hard-coded pack identifier in core code. Limits, budgets and thresholds come from pack data (AGENT-16, REQ-AGT-005).
- Contradiction to flag: the earlier `execution/README.md` says no `rapid` replay file is committed, but `testdata/rapid/` holds two `.fail` files in git. AGENTS.md section 15 (the 2026-11-15 and 2026-11-29 lines) says to commit a `.fail` only for a real defect with its regression test. Whether these two are real is not recorded; this README edit does not remove them.

## What it needs

- The deploy-side setting for `NOEMA_DB_SERIALIZATION_ATTEMPTS` lives in `ledger` (see its README).
- Qualification of the connector tier for any write (EXE-15 is Unassessed).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| execution/ledger | implements Ledger and GrantSource | [services/core/execution/ledger/README.md](../ledger/README.md) |
| execution/bridge | implements Dispatcher and Revalidator | [services/core/execution/bridge/README.md](../bridge/README.md) |
| execution/signing | receipt signing | [services/core/execution/signing/README.md](../signing/README.md) |
| execution/planner | plan hash | [services/core/execution/planner/README.md](../planner/README.md) |
| execution/registry | callable capabilities | [services/core/execution/registry/README.md](../registry/README.md) |
| adapters/outcome_e2e | end-to-end run | [services/core/adapters/outcome_e2e.md](../../adapters/outcome_e2e.md) |
| orchestrator executor adapter | calls Execute | [services/core/orchestrator/portadapters/executor](../../orchestrator/portadapters/executor) |
| cmd/core | composition root | [services/core/cmd/core](../../cmd/core) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./execution/controller/` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). Replay one simulation seed: `NOEMA_DST_SEED=<seed> go test -run TestDeterministicSimulation ./execution/controller/`. Raise property depth with `-rapid.checks=1000`.

## Sources and gaps

- Read: `doc.go`, `controller.go` heads, `ports.go`, test file list, `testdata/`, `git log`, the earlier root README.
- Contradiction: committed `.fail` files vs the README claim and AGENTS.md section 15.
