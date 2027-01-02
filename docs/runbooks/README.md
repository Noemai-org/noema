# Runbooks of the `noema` repository

Date: 2026-12-22 · Owner: EL (plan task OPS-06) · Task: PLT-12 · Status: written against code that exists; tested in the sandbox only, never on real infrastructure

## What these are

Operator procedures for the behaviour of this repository that a test exercises. Every command in them was run, by the test named beside it, and its result was seen. A step that no test ran is not here, and a
procedure for code that does not exist is not here. Where a thing is not covered, the runbook says so under "Not covered".

They sit beside the code because they quote it. The `docs` repository holds the scaffolds of the POC runbooks (`docs/runbooks/` there: local-setup, kill-switch-and-rollback, key-rotation and the others) with no steps yet; where a
scaffold and a runbook here cover the same subject, the scaffold's owner decides which is kept (an open question in `status/PLT-12.md`).

| Runbook | Covers | Tested by |
|---|---|---|
| [backup-and-restore](backup-and-restore.md) | A logical backup of the Noema database with `pg_dump`, a restore with `pg_restore`, the one step after it, and how to prove the Record came back whole. | `TestARestoredBackupGivesTheRecordBackWholeAndAcceptsNewSignedEvents`, `TestTheRestoreJudgeCatchesADamagedRestore` |
| [point-in-time-recovery](point-in-time-recovery.md) | Recovery of the cluster to a chosen time from a base backup and an archive of write-ahead log. | `TestPointInTimeRecoveryReturnsTheMigratedSchemaAsItWasAtTheTargetTime` |
| [failure-modes](failure-modes.md) | What the operator sees and does for each named failure of the write path. | the tests listed in it |
| [drills](drills.md) | The OPS-03 drills: how to run each, and what each measured. | the drill tests listed in it |
| [tenant-class](tenant-class.md) | What a tenant's class (REAL or SYNTHETIC) is, who can set it, and what to do about a mistaken one. | `platform/db/tenant_class_test.go` |
| [kms-real-provider-drill](kms-real-provider-drill.md) | The AWS KMS sign-and-verify check in a throwaway account (A2402): the account's requirements, the inputs, what it cannot prove. NOT RUN: no account. | `TestRealProviderSignVerify` (tag `realprovider`; refuses without its inputs) |
| [g3-hidden-seed](g3-hidden-seed.md) | The fingerprint of the G3 hidden seed, printed without showing the seed, and the dispatch of `g3-hidden` from `main`. | `tools/ci/test_seed_fingerprint.py` |
| [signing-records](signing-records.md) | The exact bytes of a connector qualification record, and the commands that prepare, sign and verify it (the Founder signs). | `tools/qualsign/qualsign_test.go`, `tools/qualsign/test_prepare.py` |

Not covered here: creating the verification-result writer's role and login on a database that was initialised before migration 0228 (REC-07). The statements, and why they are by hand, are in `services/core/record/verify/README.md`; no test runs them on an existing volume.

## Recovery objectives

- **RPO:** zero loss of acknowledged Record events across a process crash and restart now; zero loss against host or storage failure holds only with synchronous multi-zone durability. The first half is what the crash matrix shows
  (`TestCrashMatrix`: a core killed by SIGKILL at each boundary leaves every committed Record event). The second half is a property of the infrastructure that these tests do not reach: a single host with an asynchronous archive
  can lose what has not reached the archive.
- **RTO:** open. The Founder has not set it (D-19). The runbooks report what each drill measured in the sandbox, on a synthetic dataset of a few dozen rows on one machine. Those times are not an RTO and not a forecast for a real dataset.

## How to run all of it

`cd services/core && go test -count=1 -run 'TestARestoredBackup|TestTheRestoreJudge|TestPointInTime|TestADatabaseFailure|TestARecordStore|TestAConnector|TestARevoked|TestATarget|TestAReadBack|TestARestartedRelease|TestTheKillSwitchOnAndOff|TestARolledBack|TestAnOlderProgram|TestAShortSoak' -v ./adapters/outcome_e2e/`.
It needs PostgreSQL server programs (`initdb`, `pg_ctl`, `pg_basebackup`, `psql`, and `pg_dump` and `pg_restore` of the server's major version or newer). A machine without them fails the tests; it does not skip them. `NOEMA_PG_BIN` names a
directory that holds `pg_dump` and `pg_restore` when the machine's own are older than the server. Each drill prints one `DRILL_RESULT` line.
