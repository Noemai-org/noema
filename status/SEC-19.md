# Session 2026-12-22 19:00 WAT · SEC-19

STACKED ON noema#1586 (BEN-39 P5b, branch `claude/ben-39-p5b-trustactor`), because #1586 edits `trust/grants/grants.go` and `issue_v2.go`, the files this slice edits (AGENTS §3b). The plan row lists SEC-18 (noema#1604) as an input, but this slice does not import `platform/sigverify`, so it does not stack on it.

## 3a audit (done_when from plan v1.54: Signer and Verifier interface with key IDs in `trust/grants`; HMAC the only implementation, under key ID `grant.hmac.N`; no behaviour change)

| done_when item | `main` | Missing |
|---|---|---|
| A Signer interface | None. `Issuer` held a concrete `*Keys` and called `ring.SignWith` | `Signer` in `trust/grants/signer.go`; `Keys` implements it; `Issuer` and `IssueV2` sign through it |
| A Verifier interface | `Keys.VerifyBytes` exists, no interface | `Verifier` (the one method), `Keys` implements it |
| HMAC the only implementation, under `grant.hmac.N` | `keyfiles.IDPrefix = "grant.hmac."` already makes every mounted key `grant.hmac.<N>` (`keyfiles.go:25`, `Parse`); `NewKeys` accepts any ID | `NewKeys` refuses a key ID that names another algorithm; `IsHMACKeyID`; the issuer refuses a non-HMAC Signer |
| No behaviour change | `TestTheSignatureMatchesTheIndependentVector` and the grant, record and rotation tests freeze the bytes | Those tests are unchanged in this diff (no assertion edited) |

## 3b overlap check

REST file lists of every open noema PR, filtered to `services/core/trust/grants/`: only **#1586** lists files there (`README.md`, `grants.go`, `issue_agent_test.go`, `issue_v2.go`). So this branch is cut from #1586's head `2f2b38df1`, not from `main`, and my edits to `grants.go` and `issue_v2.go` are the small substitutions of `i.keys` by `i.signer`, in new lines apart from #1586's. If #1586 moves, merge its branch into this one (no rebase). SEC-20 also waits for #1556 and #1584.

## Session summary

- What changed: `signer.go` (new), `grants.go` and `issue_v2.go` (the `Issuer` signs through a `Signer`; `NewKeys` refuses Ed25519-form IDs), `signer_test.go` (new), `README.md`.
- Why: SEC-19, P2 slice 1, SoT §47.4.
- Risks, and how they are contained: `NewIssuer`'s first parameter is now an interface, so a caller passing a typed nil `*Keys` is refused by the key-ID check instead of panicking later. Every other caller passes a real ring and is unaffected (the packages that use it build and their tests are compared with `main` in the PR body). The old free-form key IDs (`k1`, `grant.k1`) still work.
- Tests added (REQ-SEC-005): 8 in `signer_test.go`.
- Regression cases added: the independent-vector test is the standing guard on the signed bytes.
- Debt entries: none. Conflicts raised: none.

## Red first

Commit `9013b997` is the red: a stub with a `Signer` type and methods that return nothing useful. 5 tests fail on assertions. Two tests (a nil ring signs nothing, a signer with no key ID or another algorithm) pass against the stub, because the stub returns an empty ID and an error. Red not observed in CI (A770).

## Adversarial QA checklist

- Hand mutants, each caught: the issuer accepts another algorithm; it accepts no key ID or a nil signer; `NewKeys` accepts an Ed25519-form ID; the grant carries a fixed key ID; the signer is not used; a nil ring's `Sign` is not guarded; `IsHMACKeyID` accepts a leading zero. One mutant survived at first (`IsHMACKeyID` with the start anchor removed); four cases (`xgrant.hmac.1`, a leading space, a trailing `x`, a trailing newline) were added and the mutant is now killed.
- Boundary and fault cases: nil ring, nil interface, typed-nil ring, empty key ID, Ed25519 signer, a signer whose `Sign` fails (no grant is returned), key IDs of every form.
- Try to break it: a caller cannot make an HMAC ring look like an Ed25519 key by naming it so (refused); a signer that fails cannot produce a half-signed grant; the ring never hands out its secret (the interface has no accessor for it).
- `git diff --stat` inside the allowlist: see the PR. gitleaks: run over the range. `check_pr_trace.py`: run on the PR body.
- A generated `services/core/trust/recorder/testdata/rapid` directory appeared in the working tree from a failed database test run; it was deleted before the commit (AGENTS §15, 2026-11-15).

## Pre-work for the next agent

- Exact next step: SEC-20, the Ed25519 grant signer and Execution's public-key verification, HMAC removed completely. It starts only after noema#1556, #1584 and #1586 have merged, then re-runs the GW1 replay and reports IDENTICAL or the diff.
- Open questions: none new. The Ed25519 grant message form is recorded in `platform/sigverify/README.md`.
- Files to read first: `trust/grants/signer.go`, `platform/sigverify/README.md`.
- Do not touch: the BEN-39 stack.

# IO QA re-run (A1794), 2026-12-23

Head tested: `e215a5df6` (base `claude/ben-39-p5b-trustactor`). `GOTOOLCHAIN=go1.24.13 go version` printed `go version go1.24.13 linux/amd64`; CI gofmt first on PATH. Package `trust/grants` ran without the pgsodium shim: baseline `go test -race -count=1 ./trust/grants/` printed `ok` (37 s). Each mutant is one exact text replacement, run as `go test -race -count=1 ./trust/grants/` (whole package), then reverted (`git status --short` clean).

| # | Mutant | Exact edit (old -> new) | Killing test observed | Result |
|---|---|---|---|---|
| 1 | issuer accepts another algorithm | `grants.go` `signer.Algorithm() != AlgorithmHMACSHA256 \|\|` -> `` | `TestASignerWithNoKeyIDOrAnotherAlgorithmDoesNotStartAnIssuer` | KILLED |
| 2a | issuer accepts no key ID | `signer == nil \|\| signer.KeyID() == "" \|\|` -> `signer == nil \|\|` | `TestANilRingSignsNothing`, `TestASignerWithNoKeyIDOrAnotherAlgorithmDoesNotStartAnIssuer` | KILLED |
| 2b | issuer accepts a nil signer | same -> `signer.KeyID() == "" \|\|` | `TestKeysRefuseWhatCannotBeUsedSafely` (an older test; nil interface panics) | KILLED |
| 3 | `NewKeys` accepts an Ed25519-form ID | `strings.Contains(k.ID, ".ed25519.")` -> `false` | `TestAnHMACKeyNeverCarriesAnEd25519KeyID` | KILLED |
| 4 | grant carries a fixed key ID | v1 `KeyId: i.signer.KeyID()` -> `KeyId: "grant.hmac.1"` | `TestAnAllowDecisionGivesAGrantThatBindsEveryField`, `TestAnyChangeToAGrantBreaksItsSignature`, `TestRotationAcceptsBothKeysThenRejectsTheRetiredOne`, `TestTheSignatureIsOverTheCanonicalJSON` | KILLED |
| 5 | the signer is not used (v1) | `i.signer.Sign(crypto.GrantSigningMessage(canon))` -> `crypto.Sign([]byte("0123456789abcdef0123456789abcdef"), crypto.GrantSigningMessage(canon))` | same four tests as #4 | KILLED |
| 5v2 | the signer is not used (v2) | same edit in `issue_v2.go` | `TestAnAgentGrantSignsTheActorKindTheDelegationAndTheSessionAssurance`, `TestAGovernedAgentGrantCarriesItsSlotAndItsActor`, `TestAGovernedGrantCarriesTheSlotKeyTheDerivationGivesAndTheEpoch` | KILLED |
| 6 | nil ring `Sign` not guarded | `signer.go` delete the `k == nil \|\| k.ring == nil` guard | `TestANilRingSignsNothing` | KILLED |
| 7 | `IsHMACKeyID` accepts a leading zero | `[1-9][0-9]{0,5}$` -> `[0-9]{1,6}$` | `TestIsHMACKeyID` | KILLED |
| 8 | `IsHMACKeyID` without the start anchor (the one that survived at first) | `` `^grant\.hmac`` -> `` `grant\.hmac`` | `TestIsHMACKeyID` | KILLED |
| 9 | extra: `IsHMACKeyID` without the end anchor | `{0,5}$` -> `{0,5}` | `TestIsHMACKeyID` | KILLED |

All listed mutants killed (11 edits run, 0 survived). A first attempt at #5 (replace the call with a constant) did not compile (`declared and not used: canon`) and was discarded; the edit above is the one counted.

## Red commit (A1737)

The status file names `9013b997` (full `9013b997a`). It exists but is not an ancestor of this head (the branch was later merged with #1586's history; the head carries the same red as `e803244e7`). Both were checked out detached and run with `go test -race -count=1 -run 'Signer|KeyRing|NilRing|HMACKey|IsHMAC|Loader' ./trust/grants/`:
- `9013b997a`: FAIL, 5 tests, first lines `TestTheKeyRingIsASignerWithTheNewestKeysID signer_test.go:32: signer "", algorithm ""`; `TestTheIssuerSignsThroughASigner signer_test.go:84: grants: an issuer needs keys, ...`; `TestAnHMACKeyNeverCarriesAnEd25519KeyID signer_test.go:134: "trust.ed25519.1": got <nil>, want ErrKeys`; `TestIsHMACKeyID signer_test.go:150: "grant.hmac.01": got true, want false`; `TestASignerThatFailsIssuesNoGrant`.
- `e803244e7` (the red on this head's history): FAIL, the same 5 tests.
Both are real rereds on assertions. Note for SR: the SHA in the status file is the pre-merge one.

## Toolchain checks at `e215a5df6`

- `gofmt -l .` (services/core, CI gofmt): empty.
- `go vet ./...` and `go build ./...` (go1.24.13): no output.
- `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./trust/grants/`: ok.
- `generate.py --check`: not run; no contract file changed (`git diff --name-only <base>...HEAD | grep -c contracts` = 0).
- Packages that call `NewIssuer` (the dependents) were not re-run here; `go build ./...` and `go vet ./...` pass, so they compile. Their tests are compared with `main` in the PR body, not re-run by this QA.

Findings: one note only, the red SHA above. Not run: CI itself.
