# services/core/platform/sigverify

Date: 2026-12-22 · Status: built and tested; since SEC-20 the live path uses it (Execution's E1 through `Authorise`; Trust's verifier; the public key directory in `keydir`)

## What this is for

One place that decides whether a signature on a grant, a confirmation request, a receipt, a verdict or a Record event is good, for the algorithm and the object version the key ID names. It exists so that the move from HMAC to per-power Ed25519 signing (SoT §47.4, v1.18) cannot change what an old signature means, and so that HMAC-signed history can still be replayed after the live HMAC path is removed.

## Tasks and requirements

- SEC-18 (P4). SEC-19 to SEC-21 build on it.
- PERD: REQ-SEC-005, REQ-AUD-006. SoT: §47.4, INV-03, BD-17 context; AGENT-14 (standard library only, no new dependency).

## What is done

- SEC-20 additions: `Authorise` and the `Authoriser` interface (what the live path holds: it cannot replay and cannot sign); the identity pin per kind (`ErrIdentity`: only `trust` signs grants, confirmation requests and Decision Records, only `core-execution` receipts, only `core-outcome` verdicts); the kinds `DecisionRecordV2` and `DecisionRecordV3`; `keydir` (the public key directory) and `sigtest` (synthetic keys for tests).

- `Registry` of verifying keys, built once and not changed. A key is HMAC (secret of at least 32 bytes) or Ed25519 (a usable public key, small-order keys refused). It has no signing function and no private-key path.
- The algorithm is pinned per key ID. A key ID `<identity>.<alg>.<N>` must be registered under that algorithm; an older free-form ID needs `LegacyID` and is pinned by its registration. The caller supplies a key ID and a signature, never an algorithm.
- A kind (`GrantV1`, `GrantV2`, `ConfirmationRequestV1`, `ApprovalEvidenceV1` (TRU-15: the evidence of an approval in CONFIRMATION_RECEIVED; Ed25519 of Trust only), `ReceiptV1`, `RecordEventV1`, `OutcomeVerdictV1`) fixes the domain-separated message (`SigningMessage`) and which algorithms may sign it. A test pins the labels and tags to the ones `crypto` and `execution/signing` use.
- `PurposeReplay` verifies old HMAC material read-only. `PurposeAuthorise` refuses it (`ErrPurpose`). This is SoT §47.4: HMAC never authorises or dispatches. The package is deleted of its HMAC half when no HMAC material remains outside synthetic CI fixtures.
- Retired keys stay in the registry and verify old material in replay only. A revoked key is untrusted from `CompromisedSince`; an object with no time is not given the benefit of the doubt.
- The signed body must name the tenant the caller expects. A document that repeats a member name is refused.
- CI test: `TestAnOldHMACSignedGrantReplays` verifies two frozen, SYNTHETIC grants in `testdata/` (one legacy key ID, one `grant.hmac.1`) that were signed with an independent Python implementation (`tools/jcs_ref.py` plus `hmac`), so the Go verifier is checked against material it did not produce.

## What is not done

- It is not called by the Record verifier (SEC-21). Since SEC-20 Execution's E1 and Trust's `Verifier` call it, and the HMAC signing path is removed.
- Ed25519 grants sign `crypto.SigningMessage(label, canon)` (label, a 0x00 byte, the JCS bytes). SEC-20 confirmed that form (no reason found to change it: the label separates object type and version, and the algorithm is pinned per key ID).
- No contract changes were needed: `sig` already carries `key_id` and `value`.

## Blockers and constraints

- Standard library and `platform/crypto` only. No new dependency.
- Do not add a signing function here. Signing belongs to the `trust`, `execution` and `outcome` packages (SoT §47.4).

## What it needs

- Nothing to run its tests: `cd services/core && go test ./platform/sigverify`.
