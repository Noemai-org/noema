# Session 2026-12-23 · SEC-18b

## 3a audit

| Item | `main` | Missing |
|---|---|---|
| `NewRegistry` refuses a repeated key ID | `sigverify.go` `NewRegistry` ("key %s is repeated"); `TestARepeatedKeyIDIsRefused` | none |
| `NewRegistry` refuses one Ed25519 public key under two IDs | nothing: it checks IDs only. `keydir.Load` (SEC-20, #1625, open) refuses it in its own package | `registry_duplicates.go` and its tests |
| Good cases still load (distinct keys, rotation overlap, HMAC replay keys) | existing `sigverify_test.go` | new tests pin them |

## 3b overlap check (REST file lists of all open PRs, 2026-12-23)

Only #1625 touches `services/core/platform/sigverify/`, including `sigverify.go`. The new behaviour is in the new file `registry_duplicates.go`; `sigverify.go` gets a 3-line call-site edit in `NewRegistry` (`refuseDuplicatePublicKeys`), so the merge with #1625 is trivial.

## Session summary

- What changed: `ErrDuplicatePublicKey` (wraps `ErrRegistry`), `refuseDuplicatePublicKeys`, 5 tests.
- Why: QA finding on #1625: a revoked key's holder could keep a valid ACTIVE ID if the same public key is listed under two IDs. REQ-SEC-005, SoT §47.4, INV-03.
- Risks: refuses more sets than before (only sets with equal Ed25519 public bytes under two IDs, a configuration that was never valid). HMAC keys not compared (replay material, read-only; existing fixtures share one secret under two IDs).
- Tests added: `registry_duplicates_test.go` (REQ-SEC-005). Regression cases: the revoked-A/active-B case.
- Debt: none. Conflicts: none.

## Red first

Commit `57fa99bb` is the red: a stub refusing nothing, 3 tests failing on assertions (`registry_duplicates_test.go:27: ACTIVE then ACTIVE: got <nil>, want ErrDuplicatePublicKey wrapping ErrRegistry`; `:40`; `:54`). Red not observed in CI (A770): recorded here.

## Hand mutants (each: one edit to `registry_duplicates.go`, `go test -race ./platform/sigverify/`)

| # | Mutant | Killed by / observed |
|---|---|---|
| M1 | check removed (`&& false`) | `TestTheSamePublicKeyUnderTwoIDsIsRefusedForEveryStanding` `:27 got <nil>` |
| M2 | compares IDs not bytes | same `:27 got <nil>` |
| M3 | skips non-active | `...EveryStanding` `:27 ACTIVE then RETIRED: got <nil>` |
| M4 | skips revoked | `...EveryStanding` `:27 ACTIVE then REVOKED: got <nil>`; `TestARevokedKeyCannotKeepAnActiveID` `:40` |
| M5 | refuses any two keys | `TestDistinctKeysAndARotationOverlapStillLoad` `:76 distinct keys: ... refused` |
| M6 | error leaks key hex | `TestTheDuplicateError...` `:65 leaks key material` |
| M7 | pair not in sorted order | same test `:58 does not name the two IDs in sorted order` |
| M8 | also compares HMAC keys | `TestHMACReplayKeysAreNotAffected` `:88`, `TestAnOldHMACSignedGrantReplays` |
| M9 | not wrapping ErrRegistry | `...EveryStanding` `:27` |

9 of 9 killed.

## Adversarial QA checklist

- Boundary: empty set and one key unaffected; all 9 standing pairs; either order of the pair; three keys with only two equal (message names only those two); compromised_since set.
- Try to break: an attacker listing a revoked key's public bytes under a fresh ACTIVE ID is refused at load; the message is deterministic (sorted) and carries no key bytes. Not covered: the same key presented under two IDs across two separate registries (out of scope of one registry).

# Session 2026-12-24 · SEC-18b (IO, slice 3a of A2003)

## Session summary
- State found: #1639 is a draft with CI green at `629f0ad13` (30 of 30 completed, success) and no reviewer comment or condition posted (checked with `gh api` on `issues/1639/comments`, `pulls/1639/reviews`, `pulls/1639/comments`: all empty).
- Done: merged `origin/main` (60 commits, none touching `platform/sigverify`; merge without conflict) and re-ran `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./platform/sigverify/...`: ok; gofmt clean.
- A1981 re-run of the red `57fa99bb` (24 Dec 2026, local): `go test ./platform/sigverify/` FAIL, 3 tests; first failing assertion `registry_duplicates_test.go:27: ACTIVE then ACTIVE: got <nil>, want ErrDuplicatePublicKey wrapping ErrRegistry`.
- IO re-run of mutants: Y1 call removed from `NewRegistry` (3 tests fail), Y2 comparison restricted to no key (3 tests fail), Y3 inner loop skips the last ID (`TestTheSamePublicKeyUnderTwoIDsIsRefusedForEveryStanding` fails). All killed.
- Overlap with SEC-20 (#1625): the same refusal may exist in `keydir`; both are fail-closed, so keeping both is defence in depth.
