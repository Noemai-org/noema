# services/core/execution/e2e

Date: 2026-12-06 · Status: built: end-to-end tests only (no non-test Go code)

## What this is for

These are the first end-to-end tests: a whole escalation path (the pack's escalate graph) through the core adapter, against the real mock-case binary and a real PostgreSQL. No test double stands in for the case system, the database or the controller. Trust's grant issuing is the one stand-in, because the Trust service was not wired here.

## Tasks and requirements

- ENV-03 – Go adapter interfaces for the nine logical services – tasks.csv says In progress (blocked: true)
- ENV-08 – Build mock-case per REQ-ENV-008, with its fault hooks and truth endpoint, plus the core's case ... – tasks.csv says Done
- EXE-02 – Execution Controller E1 to E11: grant checks – tasks.csv says Done
- EXE-04 – Conditional writes with expected version – tasks.csv says Done
- EXE-05 – ROUTE_TO_INTERNAL_OWNER, RECORD_INVESTIGATION_EVIDENCE and LOG_COMPLAINT_REFERENCE end to end, each ... – tasks.csv says In progress (blocked: true)
- EXE-09 – EXE-05 complaint follow-up: restore the log_complaint_reference mapping with the condition carried ... – tasks.csv says In progress (blocked: true)
- TRU-13 – Basis binding: the Decision's basis (policy rule versions, evidence snapshot, freshness) is built by ... – tasks.csv says Done
- PERD REQs in the tests: REQ-EXE-001, REQ-EXE-003, REQ-EXE-004, REQ-EXE-006, REQ-EXE-007; US-19 and EC-E11 are named in the earlier README.

## What is done

- The harness builds `synthetic/mock_case`, creates its database and roles on a throwaway server (`internal/testpg`), starts it and waits for health (`main_test.go`, `mockcase_test.go`).
- `g2_test.go` and `stack_test.go`: create, read back by key, route with the version token, eight Record events, chain verified, two receipts and two outbox events.
- Refusal paths: a spent grant executed again writes nothing; a stale token is refused and the grant voided (`records_*`, `receipt_refused_test.go`); kill switch on writes nothing.
- `proposer_swap_test.go`: the execution half of the proposer swap test (`status/ENV-08.md`).
- Also `roles_test.go`, `audit_record_test.go`, `receipt_contract_test.go`, `evidence_faults_test.go`.

## What is not done

- A fault between revalidation and dispatch is not covered here: it needs the fault-plan client, which belongs to the benchmark runner (the adapter's contract tests replay recordings made with real FaultPlans).

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- No FaultPlan is applied here; faults come from Tushe FaultPlans or the hostility proxy, never mocked (AGENT-12).
- Synthetic data only (AGENTS.md section 10).
- The tests build a binary with `go build`; the lessons in AGENTS.md section 15 say never leave a built binary in the tree.

## What it needs

- Docker or a PostgreSQL server for `internal/testpg`; a Go toolchain to build mock-case.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| execution/controller | code under test | [services/core/execution/controller/README.md](../controller/README.md) |
| execution/ledger | code under test | [services/core/execution/ledger/README.md](../ledger/README.md) |
| execution/bridge | code under test | [services/core/execution/bridge/README.md](../bridge/README.md) |
| synthetic/mock_case | the real case target | [synthetic/mock_case](../../../../synthetic/mock_case) |
| .github/workflows/mock-case.yml | builds mock-case | [.github/workflows/mock-case.yml](../../../../.github/workflows/mock-case.yml) |
| workflows | Temporal test environment | [services/core/workflows](../../workflows) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./execution/e2e/...` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). Tests that need PostgreSQL build a throwaway database through `internal/testpg`; they need a reachable PostgreSQL server. 

## Sources and gaps

- Read: earlier README, test file list, importers.
- Not recorded: whether this suite runs in a shard of `core.yml` or only locally.
