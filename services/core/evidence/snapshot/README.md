# services/core/evidence/snapshot

Date: 2026-12-24 · Status: built and tested; sealer and nightly recompute exist, the job schedule and alert do not

## What this is for

A sealed context snapshot is an immutable set of evidence IDs plus a hash over their (evidence ID, payload hash) pairs. Trust decides over a snapshot, and a grant is never issued over an empty set (INV-17). This package computes the hashes, seals a snapshot with its Record event in one transaction, and recomputes every stored hash as a read-only check. The confirmation binding also takes its evidence component from here.

## Tasks and requirements

- EVD-03 – Sealed context snapshots and evidence_set_hash – Done (tasks.csv)
- TRU-07 – Confirmation contract (the content hash and facts digest serve its binding) – In progress, blocked=true
- REC-08 – Authenticated Record writers (cited in code) – Done
- PERD REQs: REQ-CTX-004 (primary), REQ-AUD-001, REQ-SEC-004, REQ-TRU-009. SoT: INV-17, INV-11, INV-21, INV-25. Decisions: DEC-2026-10-16 C1 (the hash), D9 (the nightly recompute login).

## What is done

| File | What |
|---|---|
| `hash.go` | `SetHash`: sort by UTF-8 bytes of evidence ID, length-prefixed pairs, SHA-256, `sha256:` prefix; checked against `contracts/fixtures/golden_vectors.json` |
| `content_hash.go` | `ContentHash` (A365, A435): hash of the sorted, distinct (source, source record ID, facts digest, status) entries under a domain tag; what a confirmation binds as its evidence component |
| `facts_digest.go` | `FactsDigest` (A365): typed, canonical facts per entity; no float, no second spelling |
| `seal.go` | `Sealer.Seal(ctx, tx, Input)`: appends `CONTEXT_SNAPSHOT_SEALED` (written by `core-trust`) and stores the row in the caller's transaction, as `context-snapshot.v2` (NEU-10); `ErrEmptySet` for no evidence |
| `document.go` | `ParseSealed`: reads a stored payload under the version it names, 1 or 2; any other version, and a class outside the closed twelve, is `ErrDocument`. The sealer passes its own document through it before the append |
| `recompute.go` | `Recompute(ctx, pool)`: must log in as `evidence_verify` (else `ErrWrongLogin`); returns `OK`, `MISMATCH` or `MISSING_EVIDENCE` per snapshot |

The database recomputes the hash on every insert (migration 0020: `evidence_set_hash_of`, the insert-only `context_snapshot` table, a `SECURITY DEFINER` guard trigger and the `evidence_verify` grants); `Recompute` catches later tampering the database cannot see at insert. Tests: `db_test.go` (grants), `seal_test.go`, vector tests; mutation checks in `status/EVD-03.md`.

## What is not done

- The job's schedule and the operator alert (OPS), the event for a failed recompute.

## Blockers and constraints

- Protected path (CODEOWNERS), Tier 1. A MISMATCH is a finding for the operator; this package changes nothing and stops no tenant.
- The contract field `evidence_set_hash` is, in the confirmation binding, the content digest here (`ConfirmationBindingEvidenceHash`), not `SetHash`.

## What it needs

OPS for a schedule and alert; the `evidence_verify` login created in `deploy/compose/postgres/init.sh`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `evidence/readseal`, `reconciler` | use the seal and `FactsDigest` | [../readseal](../readseal/README.md) |
| `trust/recorder`, `orchestrator/portadapters/trust` | call sites | [../../trust/recorder](../../trust/recorder/) |
| `record/chain` | event append | [../../record/chain](../../record/chain/README.md) |
| Migrations | 0020 | [../../migrations](../../migrations/README.md) |
| Golden vectors | shared fixture | [../../../../contracts/fixtures/golden_vectors.json](../../../../contracts/fixtures/golden_vectors.json) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./evidence/snapshot/`. Needs PostgreSQL for `db_test.go` and `seal_test.go`.

## Sources and gaps

Read: old README, file headers, `status/EVD-03.md` (name only), tasks.csv. Not recorded: schedule of the nightly recompute.
