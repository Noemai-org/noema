# services/core/platform/crypto

Date: 2026-12-06 · Status: built (canonical JSON, hashing, HMAC signing, idempotency key, key ring, Ed25519 key check)

## What this is for

Everything the core needs to turn a document into bytes that always come out the same and to sign them. `CanonicalJSON` produces RFC 8785 (JCS) form and refuses floats and integers over 2^53-1, so no float reaches a hash. `Hash` and `HashOf` give SHA-256 hex. `Sign`, `Verify` and `KeyRing` do HMAC-SHA-256 for grants and confirmations, with domain-separated signing messages. `IdempotencyKey` builds the `idk_v1_` key. It is used by `record/chain`, `trust/grants`, `execution/controller`, `outcome/store`, `platform/db` and `cmd/core`.

## Tasks and requirements

- PLT-08 – outbox (the old README's pointer) – Done; CON-04 – cross-language golden vectors – In progress (tasks.csv)
- EXE-03 – idempotency key exactly as PERD 27.2 – Done
- REC-08 – authenticated Record writers (Ed25519) – Done
- PLT-01 – skeleton – Done
- PERD: REQ-TRU-008, REQ-TRU-009, REQ-EXE-002, REQ-AUD-006, REQ-API-001. SoT: INV-03.

## What is done

- `crypto.go`: `CanonicalJSON`, `Hash`, `HashOf`, `IdempotencyKey(IdempotencyKeyFields)`, `Sign`, `Verify` (constant time), `KeyRing` (`SignWith`, `VerifyWith`), `SigningMessage`, `GrantSigningMessage`, `ConfirmationRequestSigningMessage`.
- `ed25519keys.go`: `UsableEd25519PublicKey` rejects small-order public keys; fails closed if its table does not load.
- Tests here: `ed25519keys_test.go`, `ed25519keys_load_test.go`, `idempotency_property_test.go`. The JCS and key vectors run from `internal/vectors` against `contracts/fixtures/golden_vectors.json`.

## What is not done

- `crypto.go` has no test file of its own in this folder; it is covered by `internal/vectors` and by callers' tests (not separately counted).
- Per-power asymmetric keys for grants are deferred to before Phase 2 (AGENTS section 6).

## Blockers and constraints

Standard library only. Must never hold a key outside the core, log a key, or use a float for money (`doc.go`). Key handling follows SEC-09 (In progress, blocked, tasks.csv).

## What it needs

Nothing outstanding for this folder.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | hashes and canonicalises Record events | [record](../../record/) |
| `trust/grants` | signs and verifies grants | [trust](../../trust/) |
| `execution/controller`, `outcome/store` | idempotency key, hashing | [execution](../../execution/), [outcome](../../outcome/) |
| `internal/vectors` | runs the golden vectors | [vectors](../../internal/vectors/) |
| Python mirror | `services/model` implements the same vectors | [model](../../../model/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./platform/crypto/... ./internal/vectors/...`.

## Sources and gaps

Read: `crypto.go`, `ed25519keys.go`, test names, `doc.go`, import grep. The old README (and `doc.go`) said "empty boundary package"; the code is built. Test counts not run here.
