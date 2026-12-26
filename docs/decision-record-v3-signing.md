# Decision Record v3: the signed bytes

> **Updated 22 Dec 2026 (SEC-20; SoT §47.4, F-5).** Trust now signs a Decision Record v3 with **Ed25519** under its key `trust.ed25519.<N>`, over the same bytes described below (`label || 0x00 || JCS`, with `sig.key_id` kept). The HMAC-SHA-256 text and the vector in this note describe the records of earlier builds: they are replay material. A record signed under an old HMAC key verifies read-only through `platform/sigverify` with `PurposeReplay`, and never to authorise (`grants.SignedRecordV3` builds what the verifier is given). The vector's Go test is now `TestTheV3SignedBytesMatchTheIndependentVectorAndTheOldSignatureOnlyReplays`. Key handling: [`security/key-management.md`](security/key-management.md).

**Updated 6 Dec 2026 (Core Engineer 2).** As-built documentation: it describes what the code does and defines nothing. The authority is the contract `contracts/schemas/decision-record.v3.json`, ruling A889 (the label), ruling A942 (the signing code), and `services/core/trust/grants/record_v3.go`. If this file and those differ, they win. Version 2 is described in [`decision-record-signing.md`](decision-record-signing.md) and is unchanged. Everything here is SYNTHETIC; the key is a test key and is not a secret.

## The rule

A Decision Record v3 is signed with **HMAC-SHA-256 under a grant key**, over exactly:

```
label || 0x00 || JCS(record with sig.value removed and sig.key_id kept)
```

- `label` is the ASCII string `noema/decision-record/v3` (24 bytes). Each signed version has its own label, in the form of the one before: v2 signs under `noema/decision-record/v2`, and v1 never had a signature rule.
- `0x00` is one zero byte. `JCS(...)` is the RFC 8785 form as UTF-8. `sig.key_id` stays in the bytes, so the key that signed is part of what is signed.
- The nine optional members (`actor_kind`, `delegation_ref`, `assurance`, `effect_state`, `finality`, `slot_key`, `slot_epoch`, `connector_tier`, `approval_packet_hash`) are bound when present, because the whole record is under the canonical form. A member added or removed after signing breaks the signature.

**Code.** `Keys.SignRecordV3`, `Keys.VerifyRecordV3` and `Keys.VerifyRecordV3At(record, now)` (the last also refuses the record before `issued_at` and from `expires_at` on, on the clock the caller supplies). Only `schema_version` major 3 is signed (`ErrRecordVersion`). A record missing `intent_id`, `correlation_id`, a valid `policy_version` (null only for an outcome reached before a policy was evaluated, never for ALLOW or CONFIRM), or the key, or whose `expires_at` is not after `issued_at`, is not signed (`ErrRecordIncomplete`). Any verify failure is `ErrSignature`.

**Domain separation across versions.** The same record document signed under the v1, v2 and v3 labels gives three different signatures, and each verifies under its own label only, in both directions. A v2 signature moved onto v3 content does not verify as v3; a v3 signature moved onto v2 content does not verify as v2; `SignRecord` refuses major 3 and `SignRecordV3` refuses major 1 and 2 (tests: `record_v3_test.go`).

**Not built.** No producer writes v3 yet: Trust's issuer and the Record writer stay on v2 until a task moves them.

## Test vector

Computed by `tools/decision_record_vector.py` with the Python JCS reference (`tools/jcs_ref.py`), independently of the Go code; the Go test `TestTheV3SignatureMatchesTheIndependentVector` requires the same bytes, and `tools/contracts/test_decision_record_v3_signing.py` fails if the vector file is not current. Record: `valid/decision-record.v3/allow_all_nine_members.json` (all nine members). Key id `k2`, key (test only) `0202020202020202020202020202020202020202020202020202020202020202`. The file is `contracts/fixtures/decision_record_v3_signing_vector.json`.

JCS of the record (sig reduced to its key_id):

```
{"actor_kind":"HUMAN","approval_packet_hash":"sha256:abababababababababababababababababababababababababababababababab","assurance":"STEP_UP","authority":{"business":"PASS","policy":"PASS","technical":"PASS"},"connector_tier":"B","correlation_id":"corr_4c21f9","decision_id":"dec_8R4","delegation_ref":"dlg_01HZZZZZZZZZZZZZZZZZZZZZZZ","effect_state":"EFFECT_ABSENT_CONFIRMED","evaluated_at":"2026-10-01T09:47:04.210Z","evidence_freshness":[{"age_seconds":42,"effective_limit_seconds":300,"limit_set_by":"TRUST_PROFILE","source":"fin.src.settlement"}],"evidence_snapshot_id":"evs_51A","expires_at":"2026-10-01T09:57:04.210Z","finality":"REVOCABLE_WITHIN","intent_hash":"sha256:9999999999999999999999999999999999999999999999999999999999999999","intent_id":"int_01J9X3","issued_at":"2026-10-01T09:47:04.210Z","outcome":"ALLOW","pack_version":"fintech@1.0.0","policy_version":"fin.pol@3.2","reason_codes":[],"schema_version":"3.0","sig":{"key_id":"k2"},"slot_epoch":1,"slot_key":"ORIG:tx-123","tenant_id":"ten_demo"}
```

Signed bytes (hex): the label, `00`, then the JCS bytes above.

```
6e6f656d612f6465636973696f6e2d7265636f72642f7633007b226163746f725f6b696e64223a2248554d414e222c22617070726f76616c5f7061636b65745f68617368223a227368613235363a61626162616261626162616261626162616261626162616261626162616261626162616261626162616261626162616261626162616261626162616261626162222c226173737572616e6365223a22535445505f5550222c22617574686f72697479223a7b22627573696e657373223a2250415353222c22706f6c696379223a2250415353222c22746563686e6963616c223a2250415353227d2c22636f6e6e6563746f725f74696572223a2242222c22636f7272656c6174696f6e5f6964223a22636f72725f346332316639222c226465636973696f6e5f6964223a226465635f385234222c2264656c65676174696f6e5f726566223a22646c675f3031485a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a222c226566666563745f7374617465223a224546464543545f414253454e545f434f4e4649524d4544222c226576616c75617465645f6174223a22323032362d31302d30315430393a34373a30342e3231305a222c2265766964656e63655f66726573686e657373223a5b7b226167655f7365636f6e6473223a34322c226566666563746976655f6c696d69745f7365636f6e6473223a3330302c226c696d69745f7365745f6279223a2254525553545f50524f46494c45222c22736f75726365223a2266696e2e7372632e736574746c656d656e74227d5d2c2265766964656e63655f736e617073686f745f6964223a226576735f353141222c22657870697265735f6174223a22323032362d31302d30315430393a35373a30342e3231305a222c2266696e616c697479223a225245564f4341424c455f57495448494e222c22696e74656e745f68617368223a227368613235363a39393939393939393939393939393939393939393939393939393939393939393939393939393939393939393939393939393939393939393939393939393939222c22696e74656e745f6964223a22696e745f30314a395833222c226973737565645f6174223a22323032362d31302d30315430393a34373a30342e3231305a222c226f7574636f6d65223a22414c4c4f57222c227061636b5f76657273696f6e223a2266696e7465636840312e302e30222c22706f6c6963795f76657273696f6e223a2266696e2e706f6c40332e32222c22726561736f6e5f636f646573223a5b5d2c22736368656d615f76657273696f6e223a22332e30222c22736967223a7b226b65795f6964223a226b32227d2c22736c6f745f65706f6368223a312c22736c6f745f6b6579223a224f5249473a74782d313233222c2274656e616e745f6964223a2274656e5f64656d6f227d
```

Signature (HMAC-SHA-256, hex):

```
e1f11e88706bbcc4986e3eb131a60b888097b76c809fc571e3875d8fda0574a2
```

To check it without the repository code:

```python
import hmac, hashlib, json
v = json.load(open("contracts/fixtures/decision_record_v3_signing_vector.json"))
signed = bytes.fromhex(v["signed_bytes_hex"])
assert signed.startswith(b"noema/decision-record/v3\x00")
assert hmac.new(bytes.fromhex(v["test_key_hex"]), signed, hashlib.sha256).hexdigest() == v["signature_hex"]
```
