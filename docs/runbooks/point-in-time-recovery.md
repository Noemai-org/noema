# Runbook: Point-in-time recovery

Date: 2026-12-22 · Owner: EL (plan task OPS-06) · Task: PLT-12 (REQ-OPS-002) · Last tested: 2026-12-22 by `TestPointInTimeRecoveryReturnsTheMigratedSchemaAsItWasAtTheTargetTime` (sandbox: a private PostgreSQL 16 cluster on a Unix socket, a local directory as the archive; not run on real infrastructure)

## Purpose

Bring the cluster back to a chosen moment: the state the database had just before a destructive change, with everything committed before that moment and nothing after it. It is the answer to "the last backup is too old" and to a mistake that was committed (a deleted row, a bad migration). It is physical: it replays write-ahead log (WAL) over a base backup, so it gives back the roles and every database of the cluster. It complements the logical backup of [backup-and-restore](backup-and-restore.md); it does not replace it.

## When to use

- A committed change must be undone, and the time just before it is known.
- A host or its disk was lost and the archive survives: recover to the end of the archive.

Zero loss of acknowledged Record events across a host or storage failure holds only with synchronous multi-zone durability. An archive on the same host, or one that copies a segment only when it is full, can lose the events of the open segment. The test archives to a local directory and forces a segment switch before it stops the cluster; a real archive's durability is not exercised.

## Preconditions

- The cluster ran with `wal_level = replica`, `archive_mode = on` and an `archive_command` that copies each segment to the archive and refuses to overwrite one, since before the base backup was taken. The test's setting:

  ```
  wal_level = replica
  archive_mode = on
  archive_command = 'test ! -f <archive>/%f && cp %p <archive>/%f'
  max_wal_senders = 4
  ```

  Changing `archive_mode` needs a restart of the cluster.
- A base backup taken from the running cluster (step 1) and every WAL segment since, in the archive. A gap in the archive ends the recovery at the gap.
- The target time, as a wall-clock timestamp with a time zone, taken from a source you trust (the Record's own `at` times are Noema's; the target is PostgreSQL's commit time). The test takes it from the source database with `SELECT to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS.US') || '+00'`.

## Steps

1. **Base backup**, from the running cluster, with the WAL streamed into the backup:

   ```
   pg_basebackup -h <host or socket directory> -p <port> -U postgres -D <base>/data -Fp -X stream -c fast
   ```

2. **Keep the archive** growing. Before stopping a cluster that is to be recovered from, close the open segment so that the archive holds everything committed (`SELECT pg_switch_wal()`), and wait until `pg_stat_archiver` shows the last segment archived and no failure.

3. **Stop** the damaged cluster, and recover into a new data directory made of the base backup (never into the damaged one).

4. **Tell the recovery where to stop.** In the new data directory create an empty `recovery.signal` and append to `postgresql.auto.conf`:

   ```
   restore_command = 'cp <archive>/%f %p'
   recovery_target_time = '<target>'
   recovery_target_action = 'promote'
   archive_mode = off
   ```

   `archive_mode = off` keeps the recovered cluster from writing into the archive it is reading.

5. **Start** the new cluster: `pg_ctl -D <base>/data -o '-p <port> -k <socket directory>' -w start`. `pg_ctl` returns as soon as the server accepts read-only connections, which it does during the replay. Wait until `SELECT pg_is_in_recovery()` is false: that is the promotion at the target.

## Verification

- The data is the source's at the target time: in the test, a tenant written after the base backup and before the target is present, a tenant deleted and another written after the target are not, and a fingerprint of the structure, privileges, row security and every row equals the one taken from the source just before the target time was read.
- The migrated schema is there with its row security forced on its tables.
- On a recovered database that holds the Record, run `record-verify` ([backup-and-restore](backup-and-restore.md), Verification). The test does not do this (see below).

## Rollback or recovery

Recovery changes nothing in the damaged cluster or the archive. If the target was wrong, repeat from step 3 with another target: the base backup directory is consumed by the recovery, so copy it first if it may be needed again (the test does not).

## Not covered

- **The signed Record is not in this test.** The private cluster has no `pgsodium`, so a Record event cannot be appended there; the markers are rows of `tenant`. WAL replay does not look at what the rows are, and the signed chain surviving a logical restore is shown by the restore test, but a recovery of a database that holds a signed chain has not been run.
- The archive is a local directory. Object storage, a remote host, retention, encryption and monitoring of the archiver are not exercised.
- A recovery across a failed-over timeline, a standby, a base backup that is older than the archive's first segment, and a target that lies in the future of the archive.
- Roles, in the sense that a physical recovery restores the cluster's roles with it; the test creates the roles in the source cluster and does not check them in the recovered one.
- The time the replay takes for a day of real traffic.

## Measured (not an RTO)

One run in the sandbox: a base backup of the migrated, empty-of-traffic cluster took 553 ms; recovery from the start of the new cluster to promotion took 987 ms, replaying 4 archived segments. See [drills](drills.md). RTO is open (D-19); the RPO wording is in the [README](README.md).

## Source

`services/core/adapters/outcome_e2e/pitr_test.go`; PostgreSQL's own documentation of continuous archiving; PERD REQ-OPS-002; plan task PLT-12.
