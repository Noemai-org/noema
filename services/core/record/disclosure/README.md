# record/disclosure

Date: 2026-12-08, updated 2026-12-25 (A1753) · Task: REC-15 (N12; REQ-AUD-004; INV-21, INV-11, INV-12, AGENT-13) · Owner: EL, co-author C2 (A1021) · Status: draft, PR noema#1167 (the DB export, `dbexport`, added 2026-12-09). Values and fixtures are SYNTHETIC.

## What it does

Cuts one tenant's exported Record bundle (REC-12) down to a stretch an incident disclosure needs, and shows only what an **allowlist** names (ruling A1025). It does no I/O; the one read of the database is in the subpackage `dbexport` (below), so the offline verifier imports no database (a test checks it).

- `SelectRange(b, from, to)`: exactly `to-from+1` events, the first is `from`, the last is `to`, none missing at the ends or between (`ErrShort`), and they chain (`ErrBreak`). `ErrRange` for an empty, inverted or outside range.
- `Disclose(b)`: a `Document` (`noema/record-disclosure/v1`). An event keeps only `seq`, `event_id`, `prev_hash`, `hash`, `event_type`, `written_by`, `payload_hash`, the allowed payload members and `redacted`. The hashed body, the principal (`actor`), `object_ref`, `correlation_id`, `schema_version` and the signature are removed. A payload member is shown only if `Allowlist()` lists it for the event type; every other member is removed entirely. **No pattern matching, no digit rule**: nothing about a removed value is inspected, so no value can get through by its shape, and a listed value is shown as stored, never masked.
- `Cut(bundleJSON, keysJSON, from, to)`: verifies the whole bundle first with the REC-12 verifier (a bundle that does not verify yields no disclosure), then `SelectRange`, then `Disclose`.
- `Verify(docJSON)`: the offline verifier of a disclosure. It checks the format (no member it does not define), the hash shapes, consecutive sequence numbers, that each `prev_hash` is the hash of the event before it (the genesis hash for sequence 1), that a payload that is not redacted matches its `payload_hash`, and the head. A redacted payload is reported as `redacted: hash carried, content not verifiable`. The document must say `signatures: NOT_CHECKED` (a document that is silent, or says anything else, is refused), and the result carries `Signatures: NOT_CHECKED` and `Attestation: NOT_CHECKED`.

The original event and payload hashes are carried unchanged. A redacted payload keeps its original `payload_hash` and shows no content (or only the allowed members, with `redacted: true`); it is never edited into a value that no longer matches its hash.

## The database export (`dbexport`)

`dbexport.Range(ctx, db, Session{TenantID}, from, to)` returns the `Document` and its JSON for events `from` to `to` of the session tenant's Record. It is a library function, not a route: who may request a disclosure, and how, is not decided (OD-P-159), and no endpoint is added.

- Read path (ruling A20): one read-only REPEATABLE READ transaction, `chain.ReadChain` over `record_read_chain_t()` with no argument; the database takes the tenant from the `record_read` login, and the first event's tenant must equal the session's (`ErrTenantMismatch`). A nil connection, a missing session tenant and a context with no deadline are refused before the Record is touched.
- Order (A1025): the whole chain is verified from genesis (`chain.VerifyRows`) before anything is cut (`ErrIntegrity`, nothing returned), then `SelectRange` (the exact range, `ErrRange`, `ErrShort`, `ErrBreak`), then `Disclose` (the allowlist). The document is checked once more with `Verify` before it is returned.
- Writes nothing. No `DISCLOSURE_BUNDLE_EXPORTED` event: `record-event` defines no such type, and a new type is a contract change (AGENT-15, both Founders).
- **This path checks the chain only, not the event signatures** (ruling A1753, 22 Dec 2026): `record_read_chain_t` does not return them, and no migration or `record_verify` read is added for them. The document itself says so, in its `signatures` member. `Cut`, which works from a REC-12 bundle with its key set, does check them before it cuts; its document says `NOT_CHECKED` too, because it carries no signature and so shows a reader nothing about them. The signed attestation stays `NOT_CHECKED`. A Founder-named export route or a trace requirement would change this (A1753).

## What it proves, and what it does not

- Proves: the carried hashes form one unbroken stretch of a chain, and every payload not marked redacted is what its hash covers.
- Does not prove: that the hashes match the events' content (the body is not carried; this is the cost of removing the principal and the references), that the chain was valid before redaction (the signed attestation of `core-record` that A1025 asks for has no contract yet; the result says `NOT_CHECKED`), or that a redacted payload's content is what the original held.
- **A range that starts after sequence 1** is cut and verified over its links, but `bundle.Verify` (REC-12) wants a chain from sequence 1, and nothing offline ties the start of such a range to the tenant's genesis (`Result.FromGenesis` is false). Only a range from sequence 1 is anchored to genesis.

## The default it is built on (ruling A1753, 22 Dec 2026)

- **No Record event and no export route** (OD-P-180's default, A1161): nothing appends `DISCLOSURE_BUNDLE_EXPORTED`, and `dbexport.Range` is a library function that nothing serves. Who may request a disclosure stays open (OD-P-159).
- **The allowlist stays `DECISION_MADE` and `VERDICT`.** The failed controls a disclosure shows are the `decision_outcome` and `reason_codes` of `DECISION_MADE` and the `verdict` of `VERDICT`; the version in force it shows is `policy_version` of `DECISION_MADE`. No other control list is derived, and no pack, provider, model or prompt version leaves.
- **The database path checks the chain only, not signatures** (above).

- **`noema/record-disclosure/v1` was changed in place**: the required member `signatures` was added by A1753 with no new version. No route or command serves a disclosure and none is stored, so no document without the member exists. Once something serves one, a change of the format is a new version (AGENT-15).

A Founder-named route or a trace requirement would change this default.

## The allowlist

`allowlist.go`, `payloadMembers`, is data and the smallest default (AGENT-02): `DECISION_MADE` (`decision_id`, `decision_outcome`, `policy_version`, `reason_codes`) and `VERDICT` (`verdict`, `verdict_id`), members whose values are an enum or a typed ID. The payloads of Record events are not fixed by a contract (PERD 32.2), so widening it is a decision for the Architect; `TestTheAllowlistIsDataAndIsTheSmallestDefault` pins it.

The earlier digit-run mask, `Redact`, is removed with its three tests (A1040: pattern redaction is retired, so deleting the tests of deleted code is allowed). Redaction is the allowlist alone.

## Tests

```bash
cd services/core && go test ./record/disclosure/    # no database needed
cd services/core && go test ./record/disclosure/dbexport/    # the in-memory tests need no database; db_test.go needs PostgreSQL with pgsodium (CI)
```
