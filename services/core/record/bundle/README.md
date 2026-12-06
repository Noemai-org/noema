# record/bundle

Date: 2026-12-05 · Task: REC-12 (N8, A830) · Owner: C1 · Status: draft, PR noema#1178. Values and fixtures are SYNTHETIC.

## What it does

An auditor verifies one tenant's Record **offline**, from two files and nothing else: the **bundle** (the chain) and the **key set** (the published public keys). No database, no network, no key of ours.

- `Export(ctx, db, tenantID)` reads the tenant's chain, the head and the keys the events name in one read-only REPEATABLE READ snapshot, under the verification login (the grants `record/verify` has). It runs `Verify` over its own output and returns `ErrIntegrity`, with nothing, for a chain that does not verify (INV-11). It needs no migration (`record_read_chain_t` does not return signatures, so it is not used). The bundle has no export time: two exports of one Record are the same bytes (INV-21).
- `Verify(bundleJSON, keysJSON)` checks, in order, and stops at the first finding: the key set (format, key id shape, 64-hex public key, status, `compromised_since` exactly when REVOKED, no duplicate); the bundle (format, tenant id shape, no member the format does not define); the chain, by `chain.VerifyRows` (sequence, prev hash, hash, columns, schema, stored payload); every signature (the signed bytes are the RFC 8785 form of the stored body, recomputed; the key is in the key set and belongs to the emitter; Ed25519 over `noema/record-event/v1\n` + those bytes); a revoked key's events at or after `compromised_since` are `UNTRUSTED_KEY`; then the head must be the newest event.
- A finding is a `*Error` with a kind, a sequence number and a fixed description. It never carries a signature, a payload or a key.

Implements: REQ-AUD-007 (offline half), REQ-AUD-001, REQ-AUD-006. SoT: INV-11, INV-10, INV-21.

## The formats

`noema/record-bundle/v1`: `{format, tenant_id, head{seq,hash}, events[]}`, each event the stored row (`seq`, `event_id`, `prev_hash`, `hash`, `written_by`, `actor`, `event_type`, `object_ref`, `payload_hash`, `correlation_id`, `schema_version`, `body`, `payload`, `sig_key_id`, `sig_value`). `noema/record-keys/v1`: `{format, keys[{key_id, identity, public_key, status, compromised_since?}]}`. The bundle holds no key and cannot carry one (an unknown member is refused).

## What it does not prove

- **The anchor.** A chain cut at the tail with its head rewritten to match is a shorter chain that verifies (a test says so). Only an anchor outside Postgres closes it (REQ-AUD-007, REC-07). The result says `Anchors: NOT_CHECKED`. REC-12 adds the check when REC-07 merges and before the freeze (A830); the format gains an `anchors` member then. The wording stays "tamper-evident".
- **The key set's own trust.** An auditor must get the key set from the published copy, apart from the bundle and never from our servers (OD-P-155). A key set taken from the same place as the bundle proves less.
- **The exporter refuses a chain with an `UNTRUSTED_KEY` finding too** (it exports only what verifies clean). Whether a bundle should be exportable for review in that case is a question for the Founders; the nightly job already stops that tenant.

## Open

- A command-line wrapper for auditors: the library is the verifier. A `main` is a new deployable path and needs the Founder's word (AGENT-14).
- Restoring the six `ANCHOR_*` values (SEC-16) is a Founder action.

## Tests

```bash
cd services/core && go test ./record/bundle/                       # the offline tests need no database
cd services/core && go test -run 'TestAnExported|TestTwoExports|TestAChain|TestTheKeySet|TestAnExportAltered|TestExportRefuses' ./record/bundle/   # need PostgreSQL with pgsodium (CI)
```
