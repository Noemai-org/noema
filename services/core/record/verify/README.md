# services/core/record/verify

Date: 2026-12-06 · Status: built and tested library, the chain verification job; run by `cmd/record-verify` in CI and nightly

## What this is for

It checks that every tenant's Record chain is intact: no hash, signature, payload or head row has been altered, and no newest events have been dropped. On a break it counts the break, turns that tenant's kill switch on (so no write is dispatched) and raises an alert. `cmd/record-verify` calls it on every merge and nightly; an on-demand endpoint is planned.

## Tasks and requirements

- REC-05 – Chain verification: nightly job and on-demand endpoint – In progress, blocked=true (tasks.csv)
- REC-06 – Chain verifier run in CI on every merge and nightly – Ready
- REC-08 – Authenticated Record writers (signature check lives here) – Done
- REC-07 – anchoring (checked here when an anchor checker is configured; run by `cmd/record-anchor`)
- EDG-01 – Core edge (the endpoint would be wired there) – In progress, blocked=true
- PERD REQs: REQ-AUD-005, REQ-AUD-001, REQ-AUD-006. SoT: INV-10, INV-11. DEBT-04 is a debt entry.

## What is done

- With `Verifier.Anchors` set (REC-07), each tenant's chain, read in the same snapshot, is also compared with every stored anchor: `ANCHOR_MISMATCH` and `ANCHOR_TRUNCATED` are breaks like the others (counted, tenant stopped, alerted); `ANCHOR_MALFORMED` is an ERROR, not a halt (A2240): it is alerted, counted and stored as malformed, and does not stop the tenant (the store is write-once, so the object can never be removed, and a halt on it would let anyone who can write to the store shut a tenant down); the status reads it as UNKNOWN, never CURRENT. A store that cannot be read is `ERROR`, never a pass.
- With `Verifier.Results` set, one row per tenant per run is appended to `record_verification_result` (the chain outcome alone, the anchor outcome, the counts, the newest matching anchor); a result that cannot be stored is an error and the tenant is not reported clean. The rows are written through `PGResultStore{DB}` over the connection of a separate login, `record_verify_result` (INSERT on that table and nothing else, migration 0228, A2240); the verifier's own `record_verify` connection reads and holds no INSERT. Both fields are nil in `cmd/record-verify`, which behaves as before.

- `Verifier.Run(ctx)` verifies every tenant that has a tenant row, a chain head or an event; `RunTenant(ctx, id)` verifies one.
- Per tenant, in one read-only REPEATABLE READ snapshot: `chain.Verify`; every event's Ed25519 signature (`signatures.go`, in Go with the public keys of `signing_key`; a retired key still verifies what it signed; a revoked key's events at or after `compromised_since` are `UNTRUSTED_KEY`); and the head row against the newest event (`HEAD_MISMATCH`).
- A break in one tenant does not stop the others. An unreadable tenant is `ERROR`, never clean. A context with no deadline is refused. It never repairs a chain.
- Tests (`verify_test.go`, `signatures_test.go`) tamper past the immutability trigger: eight kinds of tampering and seven signature faults are each detected, alerted and counted.

## What is not done

- The on-demand HTTP endpoint (`doc.go`: "EDG-01 wires it"); no endpoint is wired.
- Replay of each decision from recorded inputs (REQ-AUD-005, later slice).

## Blockers and constraints

- Protected path (`/services/core/record/` in CODEOWNERS), Tier 1.
- Must never repair or rewrite a chain, keep a checkpoint only inside Postgres, or ignore a break (`doc.go`).
- A false break would stop a tenant's writes, so a failed read is `ERROR`, not a break.

## What it needs

The `record_verify` login (created in `deploy/compose/postgres/init.sh`, checked by migration 0006) with read access to the Record tables, `signing_key` and `tenant`, and `UPDATE (kill_switch)` on `tenant`; REC-07 for anchors; EDG-01 for an endpoint.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | `Verify` and `ReadChain` do the hash work | [../chain](../chain/README.md) |
| `cmd/record-verify` | the job that runs it | [../../cmd/record-verify](../../cmd/record-verify/README.md) |
| `record/anchor` | supplies the anchor check | [../anchor](../anchor/README.md) |
| `record/anchorstatus` | reads the stored results | [../anchorstatus](../anchorstatus/README.md) |
| `cmd/record-anchor` | runs the anchor check and stores the result | [../../cmd/record-anchor](../../cmd/record-anchor/README.md) |
| `record/keyannounce` | its tests import this package | [../keyannounce](../keyannounce/README.md) |
| CI | core job and nightly | [core.yml](../../../../.github/workflows/core.yml), [record-verify-nightly.yml](../../../../.github/workflows/record-verify-nightly.yml) |

## How to run its tests

`cd services/core && go test -race -count=1 ./record/verify`. Needs PostgreSQL (binaries or `NOEMA_TEST_DATABASE_URL`). The CI job form is `go test -run '^TestRecordVerifyCI' ./cmd/record-verify`.

## Sources and gaps

Read: old README, `doc.go`, `verify.go` (grep for anchors), `cmd/record-verify/README.md`, `status/REC-05.md`, migration 0006 header, tasks.csv. The old note that the database role "does not exist yet" is stale (role and migration 0006 exist). Not recorded: whether a nightly run has passed.

## What this does not do yet, and what an operator must do (REC-07, #1881)

- **A malformed anchor keeps the tenant UNKNOWN until #1882 lands.** A stored anchor object that cannot be read as an anchor (malformed) is told apart from a mismatch or a truncation: it halts no tenant, it is stored as malformed, and the tenant's anchoring status reads UNKNOWN with the reason `ANCHOR_MALFORMED`, never CURRENT. The object cannot be removed, because the anchor store is write-once, so the tenant stays UNKNOWN until a correction voids it. That correction is #1882's (not merged), so until it lands the status stays UNKNOWN for that tenant.
- **Nothing consumes the status yet, so this PR does not by itself make acting alone stop.** `anchorstatus.PostureOf` (`record/anchorstatus/posture.go`) allows acting alone only for CURRENT, but it has no non-test caller on `main`: Trust's anchoring check (SEC-24) and the mode gate read it later. Until one does, a bad anchor stops no write. The PR makes the status honest and the result writer restricted; it does not wire the gate.
- **An existing database needs the writer's role and login created by hand.** `deploy/compose/postgres/init.sh` runs only on a fresh volume, and a migration never creates a role, so migration 0228 grants to `record_verify_result` and fails to find it on a database that was initialised before this change. Create them first, as the superuser, with the statements `init.sh` runs (lines 89 and 90 and the CONNECT grant of line 101), the password being the content of the secret file `noema_verify_result_password`, which must differ from every other login's secret:
  `CREATE ROLE record_verify_result NOLOGIN;`
  `CREATE ROLE noema_verify_result LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'verify_result_pw' IN ROLE record_verify_result;`
  `GRANT CONNECT ON DATABASE noema TO record_verify_result;`
  (run with `psql -v verify_result_pw="$(cat <secret file>)"` so the password never appears in a command line or a log). Then run the migration. `deploy/compose/postgres/assert_roles.sql` checks the result; not run against an existing volume by any test (the fresh-volume path is `test_init.sh`).

## The correction key is pinned outside the database (REC-07; SR on #1882; AGENT-16)

A correction voids a wrong anchor only when it is signed by a key pinned in the verifier's own configuration (`Verifier.PinnedCorrectionKeys`, the command's `NOEMA_RECORD_ANCHOR_CORRECTION_PINNED_KEYS_FILE`), the `signing_key` row holds the same public key, and the Record holds the event of the correction (`RecordEvidence`: emitter `admin`, an operator actor, the same tenant, the correction's `object_ref`). The signature is checked against the PINNED key, never against the database's row. With no key pinned, no correction is honoured. Why: the Record the anchor defends lives in the database, so a key only a `signing_key` row vouches for is not a root of trust; someone who could rewrite the database and held the store's put credential could otherwise register a key of their own, plant the event and void a truncation. What the pin does not do: an attacker who also controls the host that holds the pinned file, or the signing key itself, is out of scope; the deployment of the file (a compose secret mount) is not wired here.

The `ANCHOR_CORRECTED` event omits the wrong key, the wrong version and the reason on purpose: its `object_ref` is `cor_` and 32 hex characters, its body is empty, and those three stay in the signed correction document (AGENT-13: no free text reaches the Record).
