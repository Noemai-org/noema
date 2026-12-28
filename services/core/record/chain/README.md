# services/core/record/chain

Date: 2026-12-06 · Status: built and tested library, the writer and the verifier of the per-tenant hash chain

## What this is for

This package appends one event to a tenant's chain inside the caller's database transaction, and verifies a chain from its first event. Every other part of the core that writes a Record event (Trust, Execution, Outcome, the orchestrator, the explainer, the input gateway) goes through `Appender`. The verifier, the reconstruction, the export and the bundle all call `VerifyRows` before they trust a row.

## Tasks and requirements

- REC-01 – Record append: canonical JSON (JCS), hash chain per tenant – Done (tasks.csv)
- REC-08 – Authenticated Record writers (each power signs each event) – Done
- REC-05, REC-06 – chain verification, nightly and in CI (this package's `Verify` is what they run) – In progress / Ready
- REC-07 – anchoring (closes the tail-truncation gap noted below) – Backlog, blocked=true
- PERD REQs cited in code: REQ-AUD-001 (primary), REQ-AUD-006. SoT: INV-10, INV-11, DEBT-03 and DEBT-04 (debt entries, not tasks).
- A787 (core-explainer emitter) is a ruling, not a task ID.

## What is done

- `Appender.Append(ctx, tx, Event)` locks the tenant's chain head (`record_lock_head_t`), computes `hash = SHA-256(prev_hash || JCS(event without hash))` and inserts through `record_insert_t`. Neither function has a tenant argument: the database takes the tenant from the login (migration 0004, DEBT-04).
- The first event's `prev_hash` is `SHA-256("noema:genesis:" || tenant_id)`.
- Events follow `contracts/schemas/record-event.v3.json` or `record-event.v4.json` (REC-16, A1090). `version.go`: an event of a v3 type is written as "3.0" (its hashed bytes are unchanged), an event of a type only v4 has as "4.0", and a caller that owns a later minor names it in `Event.SchemaVersion` (4.2 for a find_effect VERIFICATION_READ). The verifier takes the rules of an event from the `schema_version` inside the signed body and requires the column to equal it (A1089); v5 is not written or verified until the chain moves to it. Closed sets (event types, security kinds, grant-void reasons) live in `types.go`; a test requires them to equal the schema enums.
- `actors.json` (embedded) is the one table of emitters and principal kinds: 18 emitters (17 `RUNTIME`, plus the benchmark runner, which the core refuses to append as), 2 non-emitter services and 6 principal kinds. It includes `core-explainer` (A787); migration 0046 provisions it.
- `principal_kind.go` (PCK-07, A1072): `KindEndUser` (`end_user`) is the core's name for an end user; `StoredKind` and `KindOfStored` are the one mapping to and from the name a v1..v4 event stores (`actors.json` and record-event.v3 still list it). Writers of an actor and readers that compare one go through it; a record-event v5 follow-up retires it.
- `Verify` and `VerifyRows` recompute every hash from genesis, check the projection columns, the schema version, the emitter and principal sets and the stored payload hash. `ReadChain` reads through `record_read_chain_t`; `ReadFreezes` reads one target's freeze rows through `record_read_freezes_t` (RES-02, DEBT-60).
- A payload holds integers only (up to 2^53-1); fractions and exponents are refused and no hash is computed.
- Tests: rapid property tests (tampering of nine kinds is found), golden vectors from `contracts/fixtures/golden_vectors.json`, concurrent writers, tenant isolation, signed events, payload guard.

## What is not done

- Tail truncation is not detected by the chain alone (`TestTruncatingTheTailIsNotDetectedByTheChainAlone`); only anchoring ([../anchor](../anchor/)) closes it, and the anchor is not yet run by any command.
- REC-10 (the append guard refusing long digit runs) is Backlog in tasks.csv; the code already calls `payloadguard` from this package, and `status/REC-01-append-guard.md` exists. See section 10.

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS, both founders), Tier 1.
- INV-11: a chain that does not verify must be refused by every reader. EC-E16: an append failure fails the enclosing transaction.
- `record-event.v1` and `v2` are not edited and not written. Contract changes follow AGENT-15.
- Imports limited to `platform/*`, `internal/contracts` (`../doc.go`).

## What it needs

PostgreSQL with the pgsodium-backed migrations for the database tests; a per-tenant login for the caller's pool.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/verify`, `reconstruct`, `export`, `bundle`, `admission`, `keyannounce`, `anchor` | read or append through this package | [../](../README.md) |
| `trust/recorder`, `execution/*`, `outcome/store`, `inputgateway`, `explanation/recorder` | append events | [../../trust/recorder](../../trust/recorder/) |
| Migrations | functions and roles | [../../migrations](../../migrations/README.md) |
| Contracts | record event schema, golden vectors | [../../../../contracts](../../../../contracts/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./record/chain/...`. More property cases: `go test ./record/chain -rapid.checks=1000`. Needs PostgreSQL binaries or `NOEMA_TEST_DATABASE_URL`.

## Sources and gaps

Read: old README, `chain.go`, `actors.json`, `doc.go`, migration 0046 header, status REC-01, tasks.csv. The old README said migration for `core-explainer` was "not in this PR"; migration 0046 now exists, so that note is removed. The old note on provisioning names (key file, DSN directory, `NOEMA_EXPLAINER_*` settings) is dropped here; see `status/` and `cmd/core`. Not recorded: whether REC-10 is Done.
