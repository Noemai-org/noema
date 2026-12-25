# services/core/execution/connector/qualsig

Date: 2026-12-25 · Status: built: the signature of a connector qualification record, Ed25519 (EXE-15; A1024; SEC-21 qualsig, A2010)

## What this is for

A connector qualification record places one connector command in tier A, B or C. The tier gate may act on a record only if its signature verifies, so the caller verifies it before `connector.FromRecord` reads the tier (`connector.FromSigned` does both). Since A2010 the signature is **Ed25519**, not HMAC: the identity `qualification` signs, under key IDs `qualification.ed25519.<N>`, through `execution/signing.SignWith` and the one `platform/signer.Signer` interface; the core holds the **public** keys only.

The signed bytes are the tag `noema/connector-qualification/v2\n` (`signing.QualificationTag`, its own label; the verifier's kind is `sigverify.ConnectorQualificationV2`) and the RFC 8785 form of the record **without its `sig` member and with `tenant_id`**, the tenant the record is stored for (`Canonical`). The tenant is signed and not stored, so the stored bytes (`Seal`, which include `sig`, A1040) verify for that tenant and no other. The contract does not change: `sig` is still `{key_id, value}`; the algorithm belongs to the key ID (the registry pins it), as it does for grants.

## Tasks and requirements

- EXE-15 – connector runtime and tier gate; SEC-21 qualsig (A2010). tasks.csv is the Steward's.
- PERD: REQ-EXE-010, REQ-OPS-006, REQ-SEC-005. SoT: INV-33, INV-34, INV-29, §47.4. Rulings A953, A1024, A2010, A2011, A2012, A2013, A2014.

## What is done

- `qualsig` (this package, the core's half): `Load`, `FromEnv`, `NewVerifier`, `Verifier.Verify(tenant, record)`, `Canonical`. It holds public keys, can verify and cannot sign; no file of it imports `execution/signing` or `platform/signer` (a test pins that).
- `qualsig/sign` (the ops half; only `cmd/ops` may import it, `boundary_test.go` pins it): `New(signer, publicKey)`, `Signer.Sign`, `Signer.Seal`. Each signature is checked against the key's own public half before it is returned, so a signer that errors, is slow past the caller's deadline or lies gives no record.
- `Replayer` (`LoadReplay`, `NewReplayer`, `Replay`): read-only, for replay and audit. It verifies an Ed25519 record under any key of the identity (a retired one too) and an old HMAC record (`qualification.hmac.<N>`, label `noema/connector-qualification/v1`) under the old ring. It has no `Verify` method, so it cannot stand where the gate's verifier stands, and it returns no tier. **An HMAC-signed record authorises nothing**: the live `Verifier` refuses it whatever keys it holds; the command has no qualification until the kit's record is posted again and sealed with Ed25519.
- `qualsig/internal/ring`: reads the old HMAC key files (`qualification.hmac.<version>.key`, 64 lower-case hex, mode 0400, owned by the process user, not a link) for the Replayer only. It has no signing function.
- Settings, none with a default: the core reads `NOEMA_QUALIFICATION_PUBLIC_KEY_DIR` (`qualification.ed25519.<N>.pub` files and `archive.jsonl`, as `platform/sigverify/keydir` reads them) and `NOEMA_QUALIFICATION_KEY_MAX_ACTIVE`; the ops process reads `NOEMA_QUALIFICATION_KEY_DIR` (the seeds, `qualification.ed25519.<N>.key`) and the same overlap. The core refuses to start if it is given `NOEMA_QUALIFICATION_KEY_DIR`.
- The database stores the sealed bytes and their hash and ties its columns to them (migration 0050). It holds no key and verifies no signature of this record; migration 0013 is for receipts and Record events and is unchanged (A2014).

## What is not done

- No digest form: the file-key signer has no size limit. The managed key service refuses an oversize message until A2130's slice gives each signed type a fixed-size form; whether a qualification record can exceed the service's limit is that slice's question (the ops route accepts a body of up to 8192 bytes).
- The bench deploy files (`deploy/compose/…`) still name the old HMAC ring: they need the change described in `status/SEC-21-qualsig.md`.

## How a record is re-posted

The table is insert-only and the newest row (by `qualified_at`) is read. An old HMAC row stays; it is no qualification. Run the kit again and post the new record through `POST /v1/ops/tenants/{tenant}/connector-qualifications`: the new record must carry a `qualified_at` later than the old row's (the same `qualified_at` is refused as already stored).

## How to run its tests

`cd services/core && go test -race ./execution/connector/... ./platform/sigverify/... ./execution/signing/...`
