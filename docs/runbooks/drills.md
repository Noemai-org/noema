# Runbook: The OPS-03 drills

Date: 2026-12-22 · Owner: EL (plan task OPS-06) · Task: PLT-12 (REQ-OPS-002, REQ-TST-007) · Last run: 2026-12-22, sandbox (one machine, PostgreSQL 16, synthetic data), by the tests named below

## Purpose

OPS-03 asks for these drills: the kill switch on and off under load, the rollback of a release, a restore from backup, a restart mid-workflow, a soak, and the incident playbook exercised once. Each is a short, deterministic test on the real stack (the real Execution controller, Outcome verifier, Record and PostgreSQL, against the real `mock-ledger`). Time is the simulated clock; the only real waiting is the target's own injected faults. Each prints one `DRILL_RESULT` line with what it measured.

## When to use

Before a change to the write path, the Record, the migrations or the recovery steps lands, and at each gate that asks for drill records. Run a drill after a restore procedure changes: the restore drill is the one that proved the step in [backup-and-restore](backup-and-restore.md) step 5 was needed.

## Preconditions

PostgreSQL server programs on the machine, `pg_dump` and `pg_restore` of the server's major version or newer (`NOEMA_PG_BIN` names a directory that holds them), the Go toolchain, and nothing else (no Docker). From `services/core`.

## Steps and what each measured

| Drill | Command | What it asserts | Measured in the sandbox (the range of the runs of 22 Dec) |
|---|---|---|---|
| Kill switch on and off under load | `go test -count=1 -v -run TestTheKillSwitchOnAndOff ./adapters/outcome_e2e/` | 24 writes through 6 workers; 6 are held between the kill-switch check of E6 and the spend when an administrator turns the switch on; no `GRANT_SPENT` or `DISPATCH_ATTEMPTED` follows `KILL_SWITCH_CHANGED` in the Record; every write after it is refused (`WRITES_DISABLED`); the verification login's clear is refused and recorded; the administrator's clear writes its two events; six new writes complete; the target's count of effects equals the Record's | switch on: 12 to 59 ms with 6 writes in flight; from the clear to 6 writes complete: 110 to 522 ms; 4 to 6 writes executed before the switch, 0 to 2 database-refused presentations (retried, nothing spent) |
| Release rollback, policy | `go test -count=1 -v -run TestARolledBackPolicyRelease ./adapters/outcome_e2e/` | the version is never moved back (the downgrade is refused); the previous document is published as the next version; the bad release's grant is voided at E4 (`POLICY_SUPERSEDED`); a grant under the rolled-back release writes once | 138 to 408 ms from the rollback publication to the first write |
| Release rollback, program | `go test -count=1 -v -run TestAnOlderProgram ./adapters/outcome_e2e/` | the real migrations minus the newest two are refused by the migration runner against the migrated schema, and the database's fingerprint is unchanged | refused in 1 ms |
| Restore from backup | `go test -count=1 -v -run 'TestARestoredBackup|TestTheRestoreJudge' ./adapters/outcome_e2e/` | see [backup-and-restore](backup-and-restore.md); the second test damages the restore seven ways and the judge reports each | dump 199 to 527 ms; restore 353 to 1238 ms; verification 185 to 419 ms; start of restore to verified: 538 to 1658 ms (12 events, 2 tenants, 11 MB migrated schema) |
| Point-in-time recovery | `go test -count=1 -v -run TestPointInTime ./adapters/outcome_e2e/` | see [point-in-time-recovery](point-in-time-recovery.md) | base backup 511 to 567 ms; start to promoted: 674 to 987 ms; 4 archived segments |
| Restart mid-workflow | `go test -count=1 -v -run 'TestARestartedRelease|TestCrashMatrix' ./adapters/outcome_e2e/` | the new release closes the old release's dispatched attempt without dispatching, verifies the case by key, refuses the waiting grant, and the target holds one case; the matrix does the same for a real SIGKILL at seven points | 58 to 184 ms from the new release starting to the case verified |
| Database lost under execution | `go test -count=1 -v -run TestADatabaseFailure ./adapters/outcome_e2e/` | see [failure-modes](failure-modes.md), entries 1 and 2 | 53 to 218 ms (before the spend), 56 to 277 ms (after the dispatch), from the login restored to the write or the verified verdict |
| Record store stalled | `go test -count=1 -v -run TestARecordStore ./adapters/outcome_e2e/` | failure-modes entry 3 | 61 to 221 ms from the stall ended to the first dispatch's receipt |
| Soak (short) | `go test -count=1 -v -run TestAShortSoak ./adapters/outcome_e2e/` | 120 independent writes, one simulated minute apart (2.0 simulated hours of writes), with a lost reply, a 503, a write that never commits, a dropped response, the kill switch on for 4 writes and one process death and restart: the target never holds two cases for a write; every spend has one attempt and one receipt; every verdict agrees with the target; the chain verifies; the database holds 4 connections after it | 9 to 21 s of real time for the 120 writes and their verifications |
| Incident playbook exercised once | not built | a person following `docs/runbooks/incident-triage.md` of the `docs` repository on a real incident or a staged one | not done: it needs a person |

The measured times are what this sandbox did on a few dozen rows, on a shared machine, and they vary between runs as the ranges show. They are not an RTO and not a forecast; RTO is open (D-19). The real two-hour soak at a held level, the soak with a Temporal worker restart, and any drill on real infrastructure are not run.

## Verification

Each test passes, and its `DRILL_RESULT` line is in the output of `-v`. Hand mutants of every drill (the fault left out, the step skipped) fail the test; they are listed in `status/PLT-12.md`.

## Rollback or recovery

The drills run on throwaway databases they create and remove; they touch no environment.

## Source

`services/core/adapters/outcome_e2e/drills_test.go`, `failure_named_test.go`, `restore_test.go`, `pitr_test.go`, `crash_test.go`; plan task OPS-03 (docs repository, plan v1.54) and PLT-12.
