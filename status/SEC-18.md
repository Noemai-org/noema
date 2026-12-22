# Session 2026-12-22 18:30 WAT · SEC-18

## 3a audit (done_when from plan v1.54 on docs#418)

| done_when item | `main` | Missing |
|---|---|---|
| A verifier that reads the key ID, pins the algorithm per key ID and never trusts a caller-supplied algorithm | `grants.Keys.VerifyBytes` (HMAC, key ID in a ring), `execution/signing.Verify` (Ed25519, one tag), `record/verify` (Ed25519 via the `signing_key` table). No single verifier pins the algorithm per key ID | `platform/sigverify` |
| A CI test that replays an old HMAC-signed fixture | None. The contract fixtures carry placeholder signatures (`"value": "c2ln"`) | Two frozen, independently signed fixtures and `TestAnOldHMACSignedGrantReplays` |
| Contract changes additive or a new major with a migration note | Not needed: `sig` already has `key_id` and `value` | None |
| Old HMAC verified read-only, never to authorise (second addendum) | No such split | `PurposeReplay` and `PurposeAuthorise` |

## 3b overlap check

`platform/sigverify` is a new path. For `services/core/platform/crypto/`, which this change reads and does not edit, no open noema PR lists a file under `platform/crypto` or `platform/sigverify` (checked with the REST file lists of every open PR at 18:20 WAT). It touches `docs/architecture.md`, `services/core/platform/README.md` and this file only outside the new folder.

## Session summary

- What changed: new package `services/core/platform/sigverify`, tests, two frozen fixtures, README, architecture and platform README rows.
- Why: SEC-18 (P4), F-5, SoT §47.4. It is the first slice of the signing migration and changes no live behaviour.
- Risks, and how they are contained: not wired into any live path, so no behaviour change; it can only be wrong in a refusing direction (fail closed on every unknown).
- Tests added (REQ-SEC-005, REQ-AUD-006): 20 tests in `sigverify_test.go`.
- Regression cases added: the replay fixtures are the permanent regression cases for old HMAC material.
- Debt entries: none. Conflicts raised: none.

## Red first

Commit `1924417c` is the red: a stub that returns nil and 16 tests failing on their assertions (`TestAnOldHMACSignedGrantReplays` passes against the stub because the stub returns nil, which is why the mutants below matter). Red not observed in CI (A770, the local red is recorded here). Three tests (repeated member, self-signed kinds, v1 as v2) were added with the implementation, and the first of them was shown to fail with the check removed (mutant 7).

## Adversarial QA checklist

- Hand mutants, each caught: HMAC allowed to authorise; no kind and algorithm matrix; no tenant check; retired key authorises; revoked key with no time passes; revoked at the compromise instant passes; no repeated-member check; small-order key accepted; wrong record-event tag; no hex-shape check; key-ID algorithm token not pinned; short HMAC secret accepted. 12 of 12 killed.
- Boundary and fault cases: empty and nil registry, zero `Signed`, unknown key, unknown kind, no purpose, short and upper-case signature, repeated key ID, wrong tenant, tampered body, a v1 signature presented as v2, an HMAC-length signature under an Ed25519 key ID, small-order key, short secret, document without sig, trailing data.
- Try to break it: a caller cannot choose the algorithm (there is no parameter for it); a retired or revoked key cannot authorise; a downgrade by presenting an HMAC signature under an Ed25519 key ID fails on the signature; a signature over one kind does not verify as another (tags pinned to the signers'); a legacy ID cannot shadow a current-form ID (`LegacyID` on a current-form ID is refused). Not covered: clock skew in `At` (the caller supplies it; the verifier trusts it only for the compromise comparison), and constant-time comparison for Ed25519 (the standard library's).
- `git diff --stat` inside the allowlist: see the PR. gitleaks: run over `origin/main..HEAD`. `check_pr_trace.py`: run on the PR body.

## Pre-work for the next agent

- Exact next step: SEC-19, the Signer and Verifier interface in `trust/grants`, HMAC the only implementation under key ID `grant.hmac.N`, no behaviour change, stacked on this branch.
- Open question (Founder, via Architect): the Ed25519 grant message form (label + 0x00 + JCS, as here) is mine; SEC-20 confirms it.
- Files to read first: `services/core/platform/sigverify/README.md`, `trust/grants/grants.go`.
- Do not touch: the BEN-39 stack's grant-signing code (noema#1556, #1584, #1586) until it merges.
