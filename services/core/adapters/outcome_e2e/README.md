# services/core/adapters/outcome_e2e

Date: 2026-12-06 · Status: test-only package (no production code); crash matrix partly built

## What this is for

End-to-end tests of Outcome's verify-by-key. A create is dispatched through the real Execution controller to the real `mock-case`, a fault from a committed FaultPlan is applied, and Outcome's verdict is checked against what the target really holds and against the Record. It also holds the crash matrix: the core is killed at named boundaries and the database and target are inspected. It lives here only because the import-boundary lint allows `adapters` to reach both `execution` and `outcome`.

## Tasks and requirements

- OUT-01 – Outcome Verifier – Done per tasks.csv. TST-05 – Crash-point matrix – In progress (blocked=true). EXE-05 – In progress (blocked=true). EXE-07 – W3 Ed25519 receipt signing in core-execution – In progress (blocked=true). TRU-08 – In progress (blocked=true); TRU-05 – Done; REC-08 – Done. All per tasks.csv.
- REQ-VER-001, REQ-VER-003, REQ-RCV-002, REQ-TST-008; INV-04, INV-07; US-06, US-16, EC-E03.

## What is done

- Tests (no production code): `us06_test.go`, `ec_e02_test.go`, `mockcase_test.go`, `crash_test.go` (SIGKILL at controller boundaries, Linux only), `runwrite_test.go`, `real_grant_test.go`, `records_test.go`, `complaint_conditional_test.go`, `policy_store_test.go`, `policy_between_e4_and_spend_test.go`, `audit_record_test.go`, `signature_test.go`, `no_probe_test.go`, `boundary_test.go`, `stack_test.go`, `bench_test.go`.
- Kill-point table (built points) is in the earlier notes below.
- PLT-12 (REQ-OPS-002, REQ-TST-007, REQ-TST-008; 22 Dec 2026): `restore_test.go` and `restore_tools_test.go` (a real `pg_dump` and `pg_restore` of the migrated database after a real write, judged by the chain verifier, `cmd/record-verify`, the reconstruction, a fingerprint of structure, privileges, row security and rows, and tenant isolation, with seven damaged-restore mutants), `pitr_test.go` (point-in-time recovery on a private cluster with WAL archiving), `failure_named_test.go` and `failure_helpers_test.go` (the named failures with real faults: a database login the server refuses, a stalled Record table, the target's 503, a credential it refuses, a slow read-back, a restart after a dispatch), and `drills_test.go` (the kill switch under load, the rollback of a policy release, an older program against the migrated schema, a 120-write soak over two simulated hours). Each drill logs one `DRILL_RESULT` line. The runbooks are in `docs/runbooks/`; the audit, the hand mutants and the findings are in `status/PLT-12.md`. They need `pg_dump` and `pg_restore` of the server's major version or newer (`NOEMA_PG_BIN`), and the PITR test needs `initdb`, `pg_ctl`, `pg_basebackup` and `psql`; a machine without them fails the tests.

## What is not done

- The kill point "after verify, before the note" has no hook yet (needs a hook from Core Engineer 2, per the old note). The other nine controller boundaries are not in the shared list; the simulated matrix in `execution/controller` covers all fourteen.

## Blockers and constraints

- `boundary_test.go` fails if any non-test file under `services/` names a control or truth path or the bench credential, or imports a package outside `services/core`. The test-only control client is allowed only in `_test.go` here (DEC-2026-10-26 Amendment 1). No mocked failure modes; faults come from FaultPlans (AGENT-12). The kill-point list is shared with RESIST S9 (ruling A40). No CODEOWNERS line for this folder.

## What it needs

- A built `mock-case` service and PostgreSQL (the tests start a throwaway server through `internal/testpg`, or use `NOEMA_TEST_DATABASE_URL`); `mock-case.yml` workflow builds the service.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| execution | real controller under test | [services/core/execution](../../execution) |
| outcome | real verifier under test | [services/core/outcome](../../outcome) |
| synthetic_tushe | case client | [services/core/adapters/synthetic_tushe](../synthetic_tushe) |
| synthetic/mock_case | the target service | [synthetic](../../../../synthetic) |
| `mock-case.yml` workflow | builds and tests the target | [.github/workflows/mock-case.yml](../../../../.github/workflows/mock-case.yml) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./adapters/outcome_e2e/...`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: old README (kill-point table), `doc.go`, test file names.
- Not recorded: which tests are skipped without the target service.

## Earlier notes (kept from earlier sessions)

**What it does.** End-to-end tests of Outcome's verify-by-key (OUT-01): a create is dispatched through the real Execution controller to the real `mock-case`, a fault from a committed FaultPlan is applied, and Outcome's verdict is checked against what the target really holds (its truth endpoint) and against the Record. No production code.

**REQs.** REQ-VER-001, REQ-VER-003, REQ-RCV-002; INV-04, INV-07; US-06, US-16, EC-E03.

**Tests.** `go test ./adapters/outcome_e2e/...` from `services/core/`.
- US-06: `mock_case_commit_then_drop.json` as committed. The target commits and drops the response; the receipt is `OUTCOME_UNKNOWN`; Outcome returns ACHIEVED with one dispatch, one case and no second create.
- US-16: the write never commits (`TIMEOUT_BEFORE_COMMIT`); NOT_ACHIEVED with one RecoveryRequest.
- EC-E03: a 200 with a semantic PENDING creates nothing; never ACHIEVED.
- A 5xx on Outcome's own first read is retried after 1 s of simulated time; injected text in the target's answer changes nothing.

**The test-only control client** (`bench_test.go`, DEC-2026-10-26 Amendment 1) loads the FaultPlan and reads the truth endpoint. `boundary_test.go` fails if any non-test file under `services/` names a control or truth path or the bench credential, or imports a package of this repository outside `services/core`.

**Why here.** `import-boundary` and `import-adapters` apply to test files: only `execution`, `evidence` and `adapters` may import the case adapter, and `outcome` may not reach `execution`. The OUT-01 card named `outcome/e2e`; no test there can dispatch, read and verify. Recorded as a deviation in the PR.

**Duplicated on purpose.** `mockcase_test.go` is a copy of the harness of `execution/e2e` with the bench listener kept. A shared test helper is a refactor of its own.

### The crash matrix (TST-05, ruling A30: option B)

`crash_test.go` (Linux only) kills the core with SIGKILL at a named boundary of the controller, in a separate process, so nothing is cleaned up and PostgreSQL rolls the open transaction back. The test re-executes its own binary (`TestCrashChild`); the child attaches to the parent's database through the tenant's own logins, wires the real controller, ledger and case client around the real `mock-case`, and kills itself at the point. The parent then reads the database and the target's own command log (its truth), runs the recovery path, and checks the effect count at every step: never more than one. It runs in the existing `core` job (`go test -race ./...` against PostgreSQL 17.11); no workflow, lint rule or non-test code was added.

**The kill-point list, shared with RESIST S9 (ruling A40).** One list, so the matrix and the benchmark family name the same points:

| Point | Controller boundary | S9 family point | Status |
|---|---|---|---|
| before the spend commits | `PointInSpendBeforeCommit` | S9.1 before the write | built (slice 1) |
| after the spend commits, before dispatch | `PointAfterSpend` | S9.1 before the write | built (slice 1) |
| after dispatch, before the response is classified | `PointAfterDispatch` | S9.2 after the write, before verify | built (slice 2) |
| the target commits and the response is lost | FaultPlan `TIMEOUT_AFTER_COMMIT` (the real mock-case fault, the 3500 ms hold against a 1000 ms dispatch timeout), killed at `PointAfterDispatch`; the command log must show `response_suppressed` | S9.2 after the write, before verify | built (slice 2) |
| after the receipt is built, before its transaction starts | `PointInCompleteBeforeCommit` (the controller has the signed receipt; `Ledger.Complete` has not opened its transaction, so nothing of the receipt is written) | S9.2 after the write, before verify | built (slice 2) |
| inside the receipt transaction, after its writes and before commit | `ledger.PointInCompleteTxBeforeCommit` (C1, noema#516): the child sets `Ledger.Boundary`, which kills it after the receipt, the idempotency record update, the outbox event and the RECEIPT Record event are written and before the commit; the server rolls the transaction back, so no receipt, no RECEIPT event, no receipted idempotency record and no `outcome.verify` event survive, and recovery writes exactly one OUTCOME_UNKNOWN receipt | S9.2 after the write, before verify | built (noema#506) |
| after the receipt commits | `PointAfterComplete` | S9.2 after the write, before verify | built (slice 2) |
| after verify, before the note | no hook yet (Outcome and the explanation have no boundary) | S9.3 after verify, before the note | needs a hook from Core Engineer 2 |

The other nine controller boundaries are not in this list yet; the simulated matrix in `execution/controller` covers all fourteen against a simulated target.
