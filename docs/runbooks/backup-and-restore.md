# Runbook: Backup and restore

Date: 2026-12-22 · Owner: EL (plan task OPS-06) · Task: PLT-12 (REQ-OPS-002, REQ-TST-007) · Last tested: 2026-12-22 by `TestARestoredBackupGivesTheRecordBackWholeAndAcceptsNewSignedEvents` (sandbox: PostgreSQL 16 client and server, a synthetic Record of 12 events in 2 tenants; the CI database is PostgreSQL 17.11 with pgsodium and has not run it yet)

## Purpose

Give the Noema database back whole from a logical backup: every table and row, the owners, privileges, row security (enabled and forced), policies, functions with their search paths and triggers, and a Record that verifies. A backup is a `pg_dump` of the one authoritative store (Postgres; INV-30). It is not a backup of Temporal's own database, which Noema never reads.

## When to use

- The database was lost or damaged and the most recent backup is acceptable (zero loss needs the write-ahead log too: [point-in-time-recovery](point-in-time-recovery.md)).
- A drill (OPS-03, [drills](drills.md)).
- A copy of production data is wanted elsewhere: this runbook is for synthetic data only in the POC (AGENTS section 10).

## Preconditions

- `pg_dump` and `pg_restore` of the server's major version or newer. An older client is refused by `pg_dump` itself.
- A new, empty database on a cluster that `deploy/compose/postgres/init.sh` has provisioned: the group roles (`trust_rw`, `execution_rw`, `outcome_rw`, `evidence_rw`, `orchestrator_rw`, `record_append`, `record_read`, `record_verify`, `record_emitter`, `noema_migrator`) and the logins, the database, and the `pgsodium` bootstrap (extension created, its event triggers disabled, `pgsodium.enable_event_trigger = 'off'` on the database, the verifier granted to `noema_migrator`). A dump carries none of these (see "Not covered"). The test stands in for this step with `testpg.NewDatabase`, which makes the extension and the settings the same way; `init.sh` itself is tested by `deploy/compose/postgres/test_init.sh` (workflow `compose-scripts`).
- The login that restores is the database's superuser or its owner, who can set ownership.

## Steps

1. **Back up**, from any host that reaches the database, with a login that can read every table:

   ```
   pg_dump --format=custom --file=noema.dump --dbname='postgres://<login>@<host>:<port>/<database>'
   ```

   `pg_dump` reads in one snapshot, so the file is consistent as of one moment. It holds every tenant's Record and the signing public keys: keep it as secure as the database. Where it is stored and how it is encrypted is not decided here.

2. **Provision** the target cluster and the empty database, as the preconditions say.

3. **Make the restore list**, leaving out what the bootstrap already made (the `pgsodium` extension, its schema, functions and privileges):

   ```
   pg_restore --list noema.dump > restore.list
   ```

   Put a `;` at the start of every line of `restore.list` that contains `pgsodium`. The test does exactly this.

4. **Restore**, in one transaction that stops at the first error:

   ```
   pg_restore --exit-on-error --single-transaction --use-list=restore.list --dbname='postgres://<login>@<host>:<port>/<new database>' noema.dump
   ```

   If it fails, nothing is restored (one transaction). Drop the database, make it again from step 2, and find the error first. A dump with a table's rows removed from the list is refused this way when other tables refer to it (seen in the test: `execution_receipt`, `decision_grant`, `grant_spend`).

5. **Revoke the bootstrap's grant**, once, after the restore (it is a revoke, so it is safe to run twice):

   ```
   psql --dbname='postgres://<login>@<host>:<port>/<new database>' -c 'REVOKE CREATE ON SCHEMA public FROM record_append'
   ```

   Why: `init.sh` grants `CREATE` on schema `public` to `record_append` because migration 0001 needs it, and migration 0010 (DEBT-05) revokes it for good. A dump records a schema's privileges relative to a fresh database and cannot say that a grant the bootstrap made is gone, so a restore into a bootstrapped database leaves `record_append` able to create objects in the schema. The test found this (red commit `a11ca049e`) and a hand mutant that forgets the step is reported by its judge.

6. **Verify** (next section) before any service is pointed at the database.

## Verification

1. The operator's command, as the restricted verification login (a member of `record_verify`, not a superuser, no write privilege on the Record; it refuses any other login):

   ```
   NOEMA_RECORD_VERIFY_DATABASE_URL='postgres://noema_verify@<host>:<port>/<new database>' record-verify
   ```

   Exit 0 and a line like `{"msg":"RECORD_VERIFY_RESULT","result":"clean",...,"tenants":2,"events":12,"breaks":0,...}` mean that every tenant's hashes, signatures (against the restored `signing_key`) and chain head verify. Exit 1 is a chain break (the job turns that tenant's kill switch on); exit 2 is "could not verify", which is never a pass. Compare `tenants` and `events` with the source: `SELECT tenant_id, count(*) FROM record_event GROUP BY 1` on both.
2. The test also checks, and an operator who wants the same proof can: the reconstruction of a write is byte for byte the source's; the table, column and function privileges, the policies, the row-security flags (`relrowsecurity` and `relforcerowsecurity`) and a hash of every table's rows are the source's; a tenant's own login, connecting by the role name it had, reads its own chain and sees no other tenant's `tenant` row; the restored Record accepts a new event signed by the same keys and the chain verifies again.
3. The kill switch stays as it was in the dump (the `tenant` table is restored with its rows). Whether a restored environment must start with every switch on until a person has verified it is not built.

## Rollback or recovery

A restore changes only the new database; the source is untouched. To start again, drop the new database and begin at step 2. Do not edit a restored Record to make it verify: a break is a finding (the verifier never repairs a chain).

## Not covered

- **What a dump does not carry**, and the step that re-creates it: roles, their memberships and passwords (`init.sh`); the per-tenant login roles (`init.sh`, `provision-tenants.sh`; the `tenant_login` rows that map a login to a tenant and a power are data and are restored, the test connects by the old role names to prove it); the database's owner and its `CONNECT` grants (`init.sh`; not checked by the test); the database-level setting `pgsodium.enable_event_trigger` and the extension (the bootstrap).
- Writes while a dump runs, a dump of a large database, timing on real storage, encrypted or off-site storage of the dump, a restore into a cluster of another major version, and the Temporal database.
- Anything on the real infrastructure: the test ran on one machine's disk.

## Measured (not an RTO)

One run in the sandbox, 12 events in 2 tenants on the 11 MB migrated schema: backup 306 ms, restore 365 ms, verification and comparison 207 ms, so 573 ms from the start of the restore to a verified database. See [drills](drills.md). RTO is open (D-19); RPO wording is in the [README](README.md).

## Source

`services/core/adapters/outcome_e2e/restore_test.go`, `restore_tools_test.go`; `services/core/cmd/record-verify/README.md`; `deploy/compose/postgres/init.sh`; migrations 0001 and 0010; PERD REQ-OPS-002, REQ-TST-007, REQ-AUD-001; plan task PLT-12.
