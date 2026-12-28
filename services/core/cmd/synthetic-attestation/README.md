# services/core/cmd/synthetic-attestation

Date: 2026-12-25 · Status: built, test and benchmark equipment only (not in the core image). **SYNTHETIC.**

## What this is for

It stands in for an enterprise's attestation service: the service that tells Noema who is present when a shared agent acts (design v4.3 §5.2). The enterprise provides the real service, and Noema is never one (A1945, A2105). This stand-in exists so that tests and the benchmark can carry an attestation pass. It is never in the product.

- `synthetic-attestation keygen -dir DIR` writes the service's Ed25519 key pair. `private.pem` is mode 0600; a key is never replaced in place, and `issue` refuses a key file that group or others can read (mode must be 0600 or 0400).
- `synthetic-attestation issue …` writes one signed pass (`contracts/schemas/attestation-pass.v1.json`) for one synthetic principal in one interaction. It prints the pass as the value of the `Noema-Attestation-Pass` header (A2213), and a SYNTHETIC notice on standard error.

## The pass

- **Synthetic principals only.** The issuer, tenant, principal, interaction and sign-in issuer must each contain `SYNTHETIC`. The pass ID is `atp_SYNTHETIC…`.
- **Every input is required.** There are no defaults (A2101). The expiry is the caller's `-ttl`; the stand-in sets no ceiling of its own, because limits on passes are the door's.
- **The signature:** Ed25519 over `noema/attestation-pass/v1`, a 0x00 byte, and the RFC 8785 form of the pass with `sig.value` removed and `sig.key_id` kept. The value is lower-case hex, and the key ID is `<identity>.ed25519.<N>`. This is the form of Noema's own signed objects (`platform/crypto.SigningMessage`, `platform/sigverify`).
- **The header value** is the unpadded base64url form of the pass's RFC 8785 bytes.
- The signature and the header form are the safer reading of a question that no contract answers yet (docs#441). The open-decision entry that records it is not cited by number: OD-P-329 on docs `main` is another entry, and no other number resolves yet. The pass contract's `sig` says "HMAC-SHA-256 in the POC", which cannot apply to a key held by a third party.

## Tasks and requirements

- ING-01 (Step 0), A2105, A2213, A2219 step 5.
- PERD: REQ-SEC-011. SoT: INV-12, AGENT-25.

## Works with

| Folder or component | Relationship |
|---|---|
| `contracts/schemas/attestation-pass.v1.json` | the pass it writes |
| `cmd/synthetic-idp` | the stand-in for the enterprise login, beside it |
| The door | will verify passes against the registered service key; not built yet |

## How to run its tests
```bash
cd services/core && go test ./cmd/synthetic-attestation/
```
