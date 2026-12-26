# REC-07: the correction anchor, recovery from a well-formed but wrong anchor (A2241, approved as A2243)

## State
Design written first; red tests, then the build. Local only (not pushed). Stacked on `feat/REC-07-malformed-error-and-result-writer` (the A2240 slice, noema PR 1): it uses its migration 0200, the `anchor_malformed` count and `anchorstatus`. The [OPEN] entry is OD-P-328 in the `docs` repository (branch `docs/OD-record-correction-anchor`, commit `c4e7274`); the Founder approved A2241 as A2243 (Interim, not committed until the Steward commits it).

## The rule (A2241, as ruled)
Recovery from a well-formed but wrong anchor in a write-once store. Nothing is deleted. The operator, signed in with step-up, appends a **correction anchor** that names the wrong one, gives a reason and is signed with the Record key. A Record event records it. The verifier treats a corrected anchor as void, and only once the correction itself verifies. The tenant stays halted until then.

## Design

### The document (`record/anchor/correction.go`, version 1)
```
{"version":1,"tenant_id":"ten_...","wrong_key":"anchors/v1/<tenant>/<name>.json","wrong_version_id":"<store version id>",
 "reason":"<plain text>","corrected_at":"2026-12-26T10:00:00Z","key_id":"core-record.ed25519.N","sig":"<128 hex>"}
```
- **Names the wrong anchor by key and version id** (a write-once store keeps every version of a key, so the key alone is not enough). The key must lie under the tenant's own prefix `anchors/v1/<tenant>/`; a correction of another tenant's anchor is refused at the document level.
- **The reason** is plain text of 1 to 500 characters with no control character, and passes the digit-run rule (`record/payloadguard.Check`, the one rule the Record's payloads are held to, run on the reason alone). It is never an enumeration, so the operator's words reach the audit.
- **corrected_at** is a UTC time to the second, as `anchored_at`.
- **key_id and sig**: the Record key is the newest key of the identity `core-record` (`signing_key`, PERD 41.1). The signature is Ed25519 over the domain tag `noema/anchor-correction/v1\n` (a tag of its own, `execution/signing.AnchorCorrectionTag`: a signature over a correction can never be replayed as an event, a receipt or a verdict, D6) followed by the RFC 8785 bytes of the document without `sig`. The stored bytes are exactly the canonical form of the document with `sig` (as `ParseDocument` demands of an anchor).
- **Its key in the store**: `anchors/v1/<tenant>/correction-<first 32 hex of SHA-256(wrong_key 0x00 wrong_version_id)>.json`: the same prefix, so the verifier's read-only identity and the writer's put-only identity (whose bucket policy is the anchors prefix, SEC-14) need no new right. A second correction of the same version lands as a second version of the same key (harmless, the store keeps both).

### What the checker does (`record/anchor`)
A listed object whose key has the correction shape is parsed as a correction, not as an anchor. A correction is not counted in `Result.Anchors` and never becomes `Newest`. One that does not parse (not canonical, unknown member, wrong tenant, wrong shape, a key that is not its own) is a malformed object like any other (a finding, an ERROR, A2240). The checker verifies no signature: it has no keys. It returns the parsed corrections (`Result.Corrections`, with the key and version id they were found at) and every finding as before.

### What the verifier does (`record/verify`)
After the anchor check, in the same snapshot, for each parsed correction: it **verifies** the correction (the form was checked by the checker; here the signature and the key): `key_id` is registered in `signing_key`; the key's identity is `core-record`; the key is not revoked at or before `corrected_at` with `compromised_since` (the rule of `UNTRUSTED_KEY` for events); the signature verifies under the tag over the canonical bytes. A verified correction **voids** exactly the finding(s) whose `Key` and `VersionID` equal the ones it names, and nothing else: not another anchor, not a finding of the chain. A valid correction produces no finding, so a correction that names another correction voids nothing; a malformed object of any name, a correction-shaped one included, is a finding and can be named (otherwise anyone who can write to the store could plant an object that no correction could ever void). A correction that does not verify changes nothing, and it is itself a finding (a malformed object: an ERROR, never a halt), so a forged correction is alerted. The voided anchor is still read (it counts in `Anchors`) but it is no longer a finding and cannot be `Newest`. The tenant's kill switch is not cleared by a correction (clearing is its own audited action, REQ-OPS-002): the correction removes the cause, and the verifier's next run stores a result with no finding.
- *Only once the correction verifies*: until then the wrong anchor is still a finding, and the tenant stays halted.
- *A correction cannot hide a truncation by voiding a true anchor*: the signature is the Record key's, which the store's writer does not hold; a forged or unsigned correction is refused. The stronger cross-check (a correction is honoured only if the Record holds the event that recorded it) needs the event type below, and is the first thing to add when that is ruled.

### The operator action (`record/anchorcorrect`): the backend function and its test seam, no console
`Corrector.Correct(ctx, actor, req)` where `actor` is what the verified operator session gives (`PrincipalID`, `TenantID`, `Permissions`, `Assurance`): the tenant comes from the actor only (INV-12), never from the request. The function:
1. refuses unless the actor holds the permission `anchor.correct` and the assurance is `STEP_UP` (the console's A2023 mechanism; the token verifier is not built, so this is the seam: `Actor` is plain data that the route's adapter fills from the verified token);
2. validates the request (the wrong key under the actor's tenant prefix, the version id's shape, the reason);
3. reads the wrong anchor from the store (`anchor.Reader.Get`): a correction of an object that is not there is refused (a typo is not a correction);
4. builds the document and signs it with the Record key (`Signer`, a `*signing.Ring` of `core-record` in production);
5. **records it first** (`Recorder.RecordCorrection`; the Record comes first, PERD 32.4: if the append fails nothing is stored);
6. puts the document (`anchor.Putter`, the put-only writer).
A failure after step 5 returns an error that says the correction was recorded but not stored; calling again is safe (same key, a new version). Nothing is deleted anywhere.

### What is NOT built, and needs a ruling
- **The Record event type.** No existing event type or `SecurityKind` fits (`record/chain/types.go`: the kinds are INJECTION_DETECTED ... FIELD_TRUNCATED). A correction is recorded as a new `SecurityKind` (`ANCHOR_CORRECTED`) of record-event.v6 or a new event type. Either is a contract change (AGENT-15: a version or a minor, a migration note, regenerated models, a fixture) and a change to what the Record may hold, which is the Architect's. I built `Recorder` as the seam and **no adapter and no contract change**; a test double asserts the order (record, then put) and the refusal on a failed append. **Stopped here for a ruling** (Q1).
- **The operator token and the step-up check**, and the console screen (A2023): not in this PR by the brief.
- **The production composition** (a route in `cmd/ops`): needs the event type and the token verifier.

### Questions for the Architect
- Q1: the Record event: `SECURITY_EVENT` with a new kind `ANCHOR_CORRECTED`, or a new event type? Payload proposed: `{wrong_key, wrong_version_id, correction_key, reason}` (the reason passes the digit-run rule already).
- Q2: may a correction name a **malformed** object (a key and a version id and nothing to read)? Today it can: the verifier voids "the finding of that key and version", whatever kind. The safer reading would restrict it to well-formed wrong anchors (A2241 as ruled); the A2240 consequence is that a malformed object keeps a tenant non-CURRENT for ever otherwise. Built as: **allowed**, because the finding is named by identifiers only; say if it should not be.
- Q3: the permission name (`anchor.correct`) and the role. `operator-role.md` names `mode.change`; this one is new.
- Q4: should the correction be honoured only when the Record holds its event (cross-check)? Recommended; needs Q1.
