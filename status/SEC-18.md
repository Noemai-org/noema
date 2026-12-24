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

# IO QA re-run (A1794), 2026-12-23

Head tested: `5085c3984` (base `main`). Toolchain: `GOTOOLCHAIN=go1.24.13 go version` printed `go version go1.24.13 linux/amd64`; CI gofmt first on PATH. Package `platform/sigverify` needs no DB and no pgsodium shim. Baseline (unmutated head): `go test -race -count=1 ./platform/sigverify/` printed `ok`. Each mutant was one exact text replacement in `sigverify.go`, run with `go test -race -count=1 ./platform/sigverify/`, then reverted (`git status --short` clean).

| # | Mutant | Exact edit (old -> new) | Killing test observed | Result |
|---|---|---|---|---|
| 1 | HMAC authorises | `p == PurposeAuthorise && k.Algorithm == HMACSHA256` -> `false && ...` | `TestHMACMaterialNeverAuthorises` | KILLED |
| 2 | no kind/algorithm matrix | `!rl.algs[k.Algorithm]` -> `false` | `TestKindsAndAlgorithmsAreMatched` | KILLED |
| 3 | no tenant check | delete the `boundTenant` call in `Verify` | `TestTheTenantIsBound`, `TestARecordEventSignedByTheSignerVerifies` | KILLED |
| 4 | retired key authorises | `if p == PurposeAuthorise {` (retired branch) -> `if false {` | `TestARetiredKeyVerifiesOldMaterialButNeverAuthorises` | KILLED |
| 5 | revoked key, no time (`At` zero) passes | remove `|| at.IsZero()` in `allows` | `TestARevokedKeyIsUntrustedFromTheCompromise` | KILLED |
| 5x | extra: remove `k.CompromisedSince.IsZero() ||` | same function | none fails | SURVIVED, EQUIVALENT: with `CompromisedSince` zero, `!at.Before(zero)` is true for every real `At`, so the refusal is unchanged; not a finding |
| 6 | revoked at the compromise instant passes | `!at.Before(k.CompromisedSince)` -> `at.After(k.CompromisedSince)` | `TestARevokedKeyIsUntrustedFromTheCompromise` | KILLED |
| 7 | no repeated-member check | delete the `noRepeatedMembers` call in `VerifyDocument` | `TestARepeatedMemberIsRefused` | KILLED |
| 8 | small-order key accepted | `!crypto.UsableEd25519PublicKey(k.Public)` -> `len(k.Public) != ed25519.PublicKeySize` | `TestASmallOrderPublicKeyIsRefused` | KILLED |
| 9 | wrong record-event tag | `"noema/record-event/v1\n"` -> `"noema/record-event/v0\n"` | `TestTheTagsAreThoseTheSignersUse`, `TestARecordEventSignedByTheSignerVerifies` | KILLED |
| 10 | no hex-shape check | `!edSigRe.MatchString(s.Value)` -> `false` | `TestUnknownThingsAreRefused` | KILLED |
| 11 | key-ID algorithm token not pinned | `string(k.Algorithm) != algorithmOfToken(m[2])` -> `false` | `TestTheAlgorithmIsPinnedPerKeyID` | KILLED |
| 12 | short HMAC secret accepted | `len(k.Secret) < hmacMinSecret ||` -> `false ||` | `TestAShortHMACSecretIsRefused` | KILLED |

12 of 12 listed mutants killed (one extra equivalent mutant survived, 5x).

## Red commit (A1737)

`1924417c2` checked out detached: its tests with the stub. `go test -race -count=1 ./platform/sigverify/` FAILED with 16 failing tests, for example `TestHMACMaterialNeverAuthorises` `sigverify_test.go:78: got <nil>, want ErrPurpose` and `TestTheTenantIsBound` `sigverify_test.go:94: got <nil>, want ErrTenant`. It is a real red on assertions, not a build failure. (It compiles; the stub returns nil.)

## Toolchain checks at `5085c3984`

- `gofmt -l .` (services/core, CI gofmt): empty.
- `go vet ./...` (services/core, go1.24.13): no output.
- `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./platform/sigverify/`: ok.
- `generate.py --check`: not run; the PR changes no contract file.
- Only package changed with Go code is `platform/sigverify`; no other package to test.

Findings: none. Not run: CI itself (read separately after the push).
