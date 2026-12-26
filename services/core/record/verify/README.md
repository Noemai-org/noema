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

- With `Verifier.Anchors` set (REC-07), each tenant's chain, read in the same snapshot, is also compared with every stored anchor: `ANCHOR_MISMATCH` and `ANCHOR_TRUNCATED` are breaks like the others (counted, tenant stopped, alerted); `ANCHOR_MALFORMED` is an ERROR, not a halt (A2240): it is alerted, counted and stored as malformed, and does not stop the tenant (the store is write-once, so the object can never be removed, and a halt on it would let anyone who can write to the store shut a tenant down); the status reads it as UNKNOWN, never CURRENT. A store that cannot be read is `ERROR`, never a pass. A correction anchor (A2241, `corrections.go`) that verifies (registered key of `core-record`, not revoked at or before the time the verifier reads it (its own clock, never the document's `corrected_at`), signature over its own domain tag) voids exactly the finding it names by key and version ID, but only when `Verifier.Corrections` (the `CorrectionEvidence` port) says the Record holds the correction's event; with no port wired, or when the Record does not hold it, nothing is voided (fail closed: the Record event is not built yet, so no adapter exists), and a port that cannot answer is an ERROR; one that does not verify voids nothing and is a malformed finding; the kill switch is never cleared by it.
- With `Verifier.Results` set, one row per tenant per run is appended to `record_verification_result` (the chain outcome alone, the anchor outcome, the counts, the newest matching anchor); a result that cannot be stored is an error and the tenant is not reported clean. The rows are written through `PGResultStore{DB}` over the connection of a separate login, `record_verify_result` (INSERT on that table and nothing else, migration 0219, A2240); the verifier's own `record_verify` connection reads and holds no INSERT. Both fields are nil in `cmd/record-verify`, which behaves as before.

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
