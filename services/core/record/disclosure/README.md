# record/disclosure

Date: 2026-12-08 · Task: REC-15 (N12; REQ-AUD-004; INV-21, INV-11, INV-12, AGENT-13) · Owner: EL, co-author C2 (A1021) · Status: draft, PR noema#1167. Values and fixtures are SYNTHETIC.

## What it does

Cuts one tenant's exported Record bundle (REC-12) down to a stretch an incident disclosure needs, and shows only what an **allowlist** names (ruling A1025). It does no I/O.

- `SelectRange(b, from, to)`: exactly `to-from+1` events, the first is `from`, the last is `to`, none missing at the ends or between (`ErrShort`), and they chain (`ErrBreak`). `ErrRange` for an empty, inverted or outside range.
- `Disclose(b)`: a `Document` (`noema/record-disclosure/v1`). An event keeps only `seq`, `event_id`, `prev_hash`, `hash`, `event_type`, `written_by`, `payload_hash`, the allowed payload members and `redacted`. The hashed body, the principal (`actor`), `object_ref`, `correlation_id`, `schema_version` and the signature are removed. A payload member is shown only if `Allowlist()` lists it for the event type; every other member is removed entirely. **No pattern matching, no digit rule**: nothing about a removed value is inspected, so no value can get through by its shape, and a listed value is shown as stored, never masked.
- `Cut(bundleJSON, keysJSON, from, to)`: verifies the whole bundle first with the REC-12 verifier (a bundle that does not verify yields no disclosure), then `SelectRange`, then `Disclose`.
- `Verify(docJSON)`: the offline verifier of a disclosure. It checks the format (no member it does not define), the hash shapes, consecutive sequence numbers, that each `prev_hash` is the hash of the event before it (the genesis hash for sequence 1), that a payload that is not redacted matches its `payload_hash`, and the head. A redacted payload is reported as `redacted: hash carried, content not verifiable`. The result carries `Attestation: NOT_CHECKED`.

The original event and payload hashes are carried unchanged. A redacted payload keeps its original `payload_hash` and shows no content (or only the allowed members, with `redacted: true`); it is never edited into a value that no longer matches its hash.

## What it proves, and what it does not

- Proves: the carried hashes form one unbroken stretch of a chain, and every payload not marked redacted is what its hash covers.
- Does not prove: that the hashes match the events' content (the body is not carried; this is the cost of removing the principal and the references), that the chain was valid before redaction (the signed attestation of `core-record` that A1025 asks for has no contract yet; the result says `NOT_CHECKED`), or that a redacted payload's content is what the original held.
- **A range that starts after sequence 1** is cut and verified over its links, but `bundle.Verify` (REC-12) wants a chain from sequence 1, and nothing offline ties the start of such a range to the tenant's genesis (`Result.FromGenesis` is false). Only a range from sequence 1 is anchored to genesis.

## The allowlist

`allowlist.go`, `payloadMembers`, is data and the smallest default (AGENT-02): `DECISION_MADE` (`decision_id`, `decision_outcome`, `policy_version`, `reason_codes`) and `VERDICT` (`verdict`, `verdict_id`), members whose values are an enum or a typed ID. The payloads of Record events are not fixed by a contract (PERD 32.2), so widening it is a decision for the Architect; `TestTheAllowlistIsDataAndIsTheSmallestDefault` pins it.

`Redact` (the earlier digit-run mask) is deprecated: it is pattern matching and it let identifiers through. Nothing calls it. It and its three tests are kept until the Architect confirms their removal.

## Tests

```bash
cd services/core && go test ./record/disclosure/    # no database needed
```
