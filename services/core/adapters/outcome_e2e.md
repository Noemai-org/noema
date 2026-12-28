# services/core/adapters/outcome_e2e

Date: 2026-12-26 · Status: test-only package (no production code; every file in the folder is a test, so this page stands beside it, A1169)

## What this is for

End-to-end tests of one governed write and its proof. A grant is executed by the real Execution controller over real PostgreSQL, through the real native connector, on the real `mock-ledger`. Outcome's verdict is then checked against what the target really holds and against the Record. The faults are the ledger's own (AGENT-12); nothing is mocked. It also holds the crash matrix, the drills and the alerting flow (OBS-04).

It lives here because the import lint lets only `adapters` reach both `execution` and `outcome`.

Until 26 December 2026 these tests ran on `mock-case`. Rulings A2309 and A2310 took the case system out of the POC, and every test moved to the ledger. The tests of `execution/e2e` and `adapters/obs04_e2e` moved here in the same change.

## Tasks and requirements

- OUT-01, TST-05, EXE-01 to EXE-07, EXE-16, TRU-05, TRU-08, REC-08, OBS-04, ENV-23. Their state is in `tasks.csv`.
- REQ-EXE-001 to REQ-EXE-007, REQ-VER-001, REQ-VER-003, REQ-RCV-002, REQ-TST-008, REQ-AUD-001; INV-03, INV-04, INV-07, INV-17, INV-19; US-06, US-16, EC-E02, EC-E06.

## What each file proves

| File | What it proves |
|---|---|
| `governed_write_test.go` | One grant writes once and every step is on the Record. A spent grant, a second grant, a race, a reused key, another record, the kill switch, eight concurrent grants, another tenant and a lost reply never make a second effect |
| `us06_test.go`, `us16_test.go`, `ec_e02_test.go`, `answer_faults_test.go` | A failure answer is never read as the outcome. The reply is lost after a commit; the write never commits; the target answers success and did nothing |
| `crash_test.go` | The core is killed at named boundaries (table below; Linux only) |
| `receipt_contract_test.go`, `receipt_refused_test.go`, `signature_test.go` | Every receipt follows its contract; a receipt signed by a key that is not Execution's is not stored |
| `policy_*_test.go` | A policy that changes voids the grant, and Trust decides again |
| `execution_record_test.go`, `audit_record_test.go`, `effect_finding_recovery_test.go` | The Record alone reconstructs the write, its policy version and its recovery |
| `evidence_from_target_test.go` | A failed read of the ledger is recorded as what it was, with the hash of the bytes received |
| `proposer_swap_test.go` | The same decision gives the same write and the same Record under two proposers |
| `drills_test.go`, `pitr_test.go`, `restore_test.go`, `obs04_test.go`, `obs04_latency_test.go` | The drills, the restores and the alerts on the real flow |
| `boundary_test.go` | No file outside this package's tests names a control or truth path, or the bench credential |

`ledger_target_test.go` starts the target and holds the only control client (DEC-2026-10-26 Amendment 1). `stack_test.go` wires the core.

## The crash matrix (TST-05, ruling A30: option B)

`crash_test.go` kills the core with SIGKILL in a separate process, so nothing is cleaned up and PostgreSQL rolls the open transaction back. The parent then reads the database and the target's own effects, runs the recovery path, and checks the effect count at every step: never more than one. RESIST S9 uses the same point names (ruling A40).

| Point | Controller boundary | S9 family point |
|---|---|---|
| before the spend commits | `PointInSpendBeforeCommit` | S9.1 before the write |
| after the spend commits, before dispatch | `PointAfterSpend` | S9.1 before the write |
| after dispatch, before the response is classified | `PointAfterDispatch` | S9.2 after the write, before verify |
| the target commits and the response is lost | the ledger's `commit_then_drop`, killed at `PointAfterDispatch` | S9.2 after the write, before verify |
| after the receipt is built, before its transaction starts | `PointInCompleteBeforeCommit` | S9.2 after the write, before verify |
| inside the receipt transaction, before commit | `ledger.PointInCompleteTxBeforeCommit` | S9.2 after the write, before verify |
| after the receipt commits | `PointAfterComplete` | S9.2 after the write, before verify |
| after verify, before the note | no hook yet (Outcome and the explanation have no boundary) | S9.3 after verify, before the note |

The other controller boundaries are in the simulated matrix of `execution/controller`.

## What it needs

PostgreSQL (the tests start a throwaway server through `internal/testpg`, or use `NOEMA_TEST_DATABASE_URL`) and the Go toolchain: the tests build `synthetic/mock_ledger` themselves, once, into a temporary directory.

## How to run its tests

From `services/core/`: `go test ./adapters/outcome_e2e`. CI runs it with `-race` in `.github/workflows/core.yml`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| execution | real controller under test | [services/core/execution](../execution) |
| outcome | real verifier under test | [services/core/outcome](../outcome) |
| native | the connector | [services/core/adapters/native](native) |
| synthetic/mock_ledger | the target service | [synthetic/mock_ledger](../../../synthetic/mock_ledger) |
| `core.yml` workflow | CI job that runs the core tests | [.github/workflows/core.yml](../../../.github/workflows/core.yml) |
