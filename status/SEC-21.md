# SEC-21 (P2 slice 3: the remaining signers) · IO, 24 Dec 2026

Task: SEC-21, the remaining signers: confirmations and approval tokens, receipts, verdicts, Record-event signers; then Record anchoring (SEC-14, SEC-16: read-only here). Tier 1 (keys, signatures; `trust`, `execution`, `outcome`, `record`). REQ-SEC-005, REQ-AUD-006, REQ-EXE-001, REQ-VER-001, REQ-TRU-008; SoT §47.4 (v1.18, F-5, Interim until its record merges). Rulings A1894, A1897 and A1898 are Interim until the Steward commits them (AGENTS §2.3).

One slice, three stacked pull requests, built in this order:

| PR | Branch | Stacked on | What |
|---|---|---|---|
| SEC-21-1 | `feat/SEC-21-1-confirmations` | #1625 (`feat/SEC-20-ed25519-grants`) | Trust signs and verifies a confirmation request through the existing `Signer` and `Verifier` |
| SEC-21-2 | `feat/SEC-21-2-receipts-verdicts` | SEC-21-1 | one signing interface for every power (`platform/signer`); an identity signs only the kinds it owns; the v6 Record event kind in the verifier; the rotation drill as a test |
| SEC-21-3 | `feat/SEC-21-3-record-signers-custody` | SEC-21-2 | each power opens only its own private keys: lint rule `signing-ring-load`, import-graph test, wiring tests; the as-built key doc |

## 3a audit (what `main` and #1625 already satisfy)

Written after I read the code and before I built; it is committed with the last PR of the chain because the three branches were cut in order.

| Scope item (SEC-21 `done_when`: "signer and verifier matrix evidenced; rotation, revocation and compromise procedures written; rotation test passes; DEBT-01 closure evidence") | Already satisfied (file:line at the base `ecf7aa02c`) | Missing, and where it is built |
|---|---|---|
| Trust signs grants and Decision Records with Ed25519 | #1625: `trust/grants/trustkey/trustkey.go`, `trust/custody/custody.go`, `trust/grants/ed25519.go` (`Verifier`), `platform/sigverify/sigverify.go` | nothing |
| Trust signs confirmations | the kind `ConfirmationRequestV1` exists in `sigverify` (`sigverify.go:204` at this head, Trust identity pin) and the label in `platform/crypto/crypto.go:269`; **no code signs or verifies one** (the confirmation store keeps no signature: `confirmation_request` has no `sig` column; `CONFIRMATION_REQUESTED` carries the binding hash, `trust/recorder/confirmrequest.go:114`) | `grants.SignConfirmationRequest`, `Verifier.VerifyConfirmationRequest` (SEC-21-1). Storing the signature needs a migration or an event field: not done, see Decisions |
| Approval tokens | TRU-15's approval-evidence token is an identity provider's ES256 token verified with the provider's keys; Noema issues no token of its own to sign. `status/SEC-20.md` says the same | nothing: an enterprise IdP's algorithm is not changed. (The operator token of TRU-22, noema#1628, is not merged; if it is Noema-issued and signed, it is SEC-24 or that slice's, not this one) |
| Execution signs receipts under `execution.ed25519.N` | **already Ed25519** since EXE-07 (DEC-2026-11-01-receipt-and-record-signing): `execution/signing/signing.go` (`Ring`, `SignReceipt`), identity `core-execution`, `cmd/core/execution.go:66`; verified in the database (migration 0013) and by `record/verify/signatures.go:63` | one interface and an ownership rule (SEC-21-2). The key IDs stay `core-execution.ed25519.N`: see CONFLICT 1 |
| Outcome signs verdicts under `outcome.ed25519.N` | **already Ed25519**: `signing.OutcomeVerdictTag`, `cmd/core/compose_verifier.go:281` (`verdictSigner`), identity `core-outcome` | the same |
| Each emitter signs its Record events | **already per emitter**: `record/chain/chain.go:73,128,144` (`Signers` per emitter, no signer means no append), K1 identity-equals-emitter in `record/verify/signatures.go:61` and in the database | `RecordEventV6` kind in `sigverify` (the verifier had no kind for the v6 label of A1680) and the custody boundary (SEC-21-2, SEC-21-3) |
| Verifier pins the algorithm per key ID; one signing key, several verifying keys; retired-key archive; private keys never in PostgreSQL | `platform/sigverify` (`Registry`, `keydir`, archive) and `trust/custody`, #1625 | nothing |
| Execution and Outcome hold only Trust's public key | #1625: `cmd/core/execution_no_signer_test.go`, `trust/custody/boundary_test.go`, lint `signing-key-import` | nothing |
| Each power loads only its own private key: a CI rule and a test | Trust only (above). For the other powers `signing.LoadRing(identity, dir)` is called from `cmd/core` (and `cmd/ops`, `cmd/policypublish`, `cmd/tenantinit`) for each identity and nothing stops a service package calling it, and `Ring` signed any tag for any identity | the lint rule `signing-ring-load`, `execution/signing/ring_load_boundary_test.go`, `cmd/core/own_key_only_test.go`, and the ownership rule in `signing.SignWith` (SEC-21-2, SEC-21-3) |
| In-database verification of receipts and Record events (migration 0013, pgsodium) | exists | **kept exactly as it is, no new use** (safer reading of the open Founder question) |
| Rotation test (SEC-09 as a test) | `trust/grants/rotation_drill_test.go` for grants | `TestTheRotationDrillRejectsNoValidReceiptAndAcceptsNoForgery` for receipts, SEC-21-2: 0 valid rejected, 0 forged or not-allowed accepted in four states (overlap, older retired for authorise, older retired for replay, older revoked) |
| Rotation, revocation and compromise procedures written | `docs/security/key-management.md` for Trust's keys | the as-built table of the other signers is added (SEC-21-3); the written rotation and revocation steps for the file-ring identities (`core-*`, registered through `key_register`, migration 0013) are **not** written: see Not done |
| DEBT-01 closure evidence (SEC-13: EL closes after EXE-08) | not mine | **not done**; needs EL and EXE-08 |
| Record anchoring SEC-14, SEC-16 (report only) | SEC-14 Done (`tasks.csv` on docs#418: "Recommendation presented"). SEC-16 is `Unassessed`: its `done_when` needs a Founder to restore the six `ANCHOR_*` values and the weekly `anchor-aws` check to be read green at a named run id; I cannot see that environment, so the state is "unknown, not pass" | nothing here, by the brief |
| Qualification record signing (`qualsig`, A1024) | HMAC ring in `execution/connector/qualsig` | **not converted** (A1786: the Architect rules when I propose). Proposal below |

## 3b overlap check (REST file lists of every open PR, read at the end of the work)

| PR | Paths in common with mine | Handling |
|---|---|---|
| #1625 (SEC-20) | the base: `platform/sigverify/sigverify.go`, `docs/security/key-management.md`, `execution/signing/sigverify_pins_test.go` | stacked on it; merge it into mine when it moves (no rebase) |
| #1639 (SEC-18b) | `platform/sigverify/sigverify.go` (`NewRegistry`, duplicate key refusal) | different lines from mine (the kind table); either merges first |
| #1664 | `tools/lint/golint/imports.go`, `rules.go` | not `subpackages.go`, where my rule is |
| #1588, #1584 | `execution/controller/ports.go` | I do not edit that file in the end (a mutant touched it and was dropped) |
| #1609 | `trust/grants/signer.go` (SEC-19) | in #1625's base already; my edit replaces the interface by an alias |

New behaviour is in new files (`trust/grants/confirmation_request.go`, `platform/signer/signer.go`, the three test files, the canary tree). Edits to existing non-test files: `execution/signing/signing.go` (SignWith and the ownership rule), `platform/sigverify/sigverify.go` (the v6 kind: two lines), `trust/grants/signer.go` (the interface becomes an alias), `tools/lint/golint/subpackages.go` (the rule), `docs/security/key-management.md`. One existing test is edited: see Existing test changed.

## CONFLICT DETECTED

- **CONFLICT 1: key-ID naming.**
  - Affected: the brief and SoT §47.4 name the keys `execution.ed25519.N` and `outcome.ed25519.N`; the keys in service, in `signing_key` (migration 0013) and in every stored Record event and receipt are `core-execution.ed25519.N`, `core-outcome.ed25519.N` and `core-<emitter>.ed25519.N` (DEC-2026-11-01 D4; `cmd/core/execution.go:29`, `compose_verifier.go`).
  - Evidence: `execution/signing/signing.go` `keyIDRe`; `platform/sigverify/sigverify.go:204-210` pins `core-execution` and `core-outcome`.
  - Safer reading applied: keep the stored names. A rename would orphan every stored signature and the database check that joins `sig_key_id` to `signing_key`.
  - Blast radius: none now. If the Founder wants the short names, it is a migration of `signing_key` and a re-keying, not a code edit.
  - Decision required: the Architect or the Founder: confirm that the `core-` identities are the signing identities named in §47.4.
- **CONFLICT 2 (carried from SEC-20, unchanged):** whether the in-database verification of migration 0013 stays. Kept; no new use added.

## Decisions needed (not taken here)

1. Where a confirmation request's signature is kept (needs a migration or a Record event field; Tier 1; independent read). Until then `SignConfirmationRequest` is used by no live path: it is the tested, ready primitive.
2. Whether `qualsig` converts to Ed25519 (proposal: yes, as `qualification.ed25519.N`, signed by `cmd/ops` through `signing.SignWith`, which already accepts any identity for a Record-event-style tag; it needs its own tag in `signing.Tag` and a `sigverify` kind. I did not build it, A1786).
3. The key IDs (CONFLICT 1).
4. Whether Outcome should receive Execution's public keys as a plain map rather than the `*signing.Ring` that `cmd/core/compose_verifier.go:173` (`receiptKeys(in.Parts.Receipts)`) takes and reduces to public keys. It is the composition root and the ring is never stored, but it is a private-key handle in Outcome's wiring. Not changed (it is a behaviour-neutral wiring change in a file other PRs touch).

## Red first

| PR | Red commit | What failed |
|---|---|---|
| SEC-21-1 | `e38ebcf03` | `go vet ./trust/grants`: `undefined: grants.SignConfirmationRequest` (a test that does not compile). Local only: CI did not run it |
| SEC-21-2 | `35b42c1fc` | `go vet ./execution/signing`: `no required module provides package .../platform/signer` (and `signing.SignWith`, `sigverify.RecordEventV6` undefined) |
| SEC-21-3 | `b1fefb4be` | `python3 -I tools/lint/run.py --canaries`: `[FAIL] canary 'signing-ring-load': rules fired none`. The wiring tests of `cmd/core/own_key_only_test.go` were also run against the SEC-20 head and failed there: `TestAnExecutionRingHandedToOutcomeSignsNoVerdict` ("an Execution key signed a verdict") and `TestAnOutcomeRingHandedToExecutionSignsNoReceipt` ("an Outcome key signed a receipt"); the third test passed there (a type-level fact) |

Red not observed in CI: no CI run exists for a local red. Each red is its own commit.

## Tests added (each names its REQ or INV)

- `trust/grants/confirmation_request_test.go` (REQ-SEC-005, REQ-TRU-008, INV-03, INV-12): round trip; every member covered (12 members); only Trust's Ed25519 signer signs; a failing signer signs nothing; another kind's signature never stands in; retired, revoked, wrong and unknown key; rotation overlap.
- `trust/grants/one_signer_interface_test.go` (REQ-SEC-005; A1897): `grants.Signer` is `platform/signer.Signer`.
- `execution/signing/signer_seam_test.go` (REQ-SEC-005, REQ-AUD-006, INV-03): ownership by identity; a key-service-shaped Signer through the same path; ten ways a signer is wrong or fails (down, an error with a valid-looking value, empty, short, upper case, not hex, HMAC, a key ID of another form, a leading zero, no identity, nil), each signs nothing; the receipt rotation drill; the v6 kind; no HMAC key authorises a Record event.
- `execution/signing/ring_load_boundary_test.go` (REQ-SEC-005, INV-29): no package outside `cmd/` and `execution/signing` calls `signing.LoadRing`; the walk finds a seeded violation.
- `cmd/core/own_key_only_test.go` (REQ-SEC-005, INV-29): an Execution ring handed to Outcome signs no verdict; an Outcome ring handed to Execution signs no receipt; the Controller's signing port has one method.
- `tools/lint/canaries/signing-ring-load` (the canary of the new rule).
- Record events asserted: none of these paths append a Record event; the unchanged Record-signing tests (`execution/signing/record_label_test.go`, `record/chain`, `record/verify`) run through the new path and pass (see Test evidence).

## Existing test changed (disclosed)

`execution/signing/signing_test.go` `TestAVerdictSignatureVerifiesOnlyUnderTheVerdictTag` signed a verdict with a **core-execution** ring (the identity was incidental to what it tests, the domain tag). SEC-21-2 deliberately forbids that, so the test now builds a `core-outcome` ring (`ringOf`) and reads its public key. Every assertion is the same; none was weakened.

## Test evidence (what I ran; Go 1.24.13 gofmt first on PATH)

Toolchain: `GOTOOLCHAIN=go1.24.13`, `PATH=/root/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.24.13.linux-amd64/bin:$PATH`.

- `go test -race -count=1 ./trust/grants` after SEC-21-1: ok.
- `go test -count=1 ./execution/signing ./platform/sigverify/... ./trust/grants/...` after SEC-21-2: ok (after the one test change above).
- With the pgsodium shim applied temporarily (never committed): `go test -count=1 ./execution/... ./outcome/... ./record/... ./platform/... ./trust/... ./adapters/...` and `./cmd/... ./orchestrator/... ./edge/... ./inputgateway/... ./internal/... ./understanding/...` on the SEC-21-3 head. Failing: `execution/e2e` 1 test, `record/chain` 4, `record/keyannounce` 2, `trust/policystore` 1, `platform/db` 6, `cmd/policypublish` 2. The same packages run on the SEC-20 head `ecf7aa02c` with the same shim fail with **the identical test names** (the shim makes every signature verify, and the sandbox has no pgsodium). Nothing else failed.
- GW1 replay: **not run** (no Docker; it calls providers; the real replay is EL's). The closest deterministic run, `go test -count=1 -v ./execution/e2e ./adapters/outcome_e2e ./execution/ledger` (real PostgreSQL crash matrix, shim applied), on the SEC-20 head and on my head: 330 result lines each, **identical per test** (one failure on both: `TestAReceiptTheDatabaseRefusesIsNeverWrittenAndTheSweeperTakesTheAttemptOver`, the shim's known failure).
- `python3 -I tools/lint/run.py --canaries`: clean tree 0 violations, every canary passes, including `signing-ring-load`.

## Hand mutants

SEC-21-1 (`trust/grants`, `platform/sigverify`): 14 rows, 13 killed, 1 equivalent (survived). Two first-try rows are not counted: the "bare JCS" mutant did not compile and the registry mutant had a setup error (a command mistake); both were rerun and are the last rows of the table.

| Mutant | Exact edit | Killed by | Result |
|---|---|---|---|
| sign: no Trust key-ID check | `trust/grants/confirmation_request.go`: `if s == nil \|\| !IsTrustKeyID(s.KeyID()) \|\| s.Algorithm() != AlgorithmEd25519 {` -> `if s == nil \|\| s.Algorithm() != AlgorithmEd25519 {` | TestOnlyTrustsEd25519SignerSignsAConfirmationRequest | KILLED |
| sign: no algorithm check | `trust/grants/confirmation_request.go`: `if s == nil \|\| !IsTrustKeyID(s.KeyID()) \|\| s.Algorithm() != AlgorithmEd25519 {` -> `if s == nil \|\| !IsTrustKeyID(s.KeyID()) {` | TestOnlyTrustsEd25519SignerSignsAConfirmationRequest | KILLED |
| sign: grant label | `trust/grants/confirmation_request.go`: `s.Sign(crypto.ConfirmationRequestSigningMessage(canon))` -> `s.Sign(crypto.GrantSigningMessage(canon))` | TestAConfirmationRequestIsSignedByTrustAndVerifies | KILLED |
| verify: grant kind | `trust/grants/confirmation_request.go`: `sigverify.ConfirmationRequestV1, string` -> `sigverify.GrantV1, string` | TestAConfirmationRequestIsSignedByTrustAndVerifies | KILLED |
| verify: tenant not the body's | `trust/grants/confirmation_request.go`: `string(r.TenantId), r.Sig` -> `"ten_zz", r.Sig` | TestAConfirmationRequestIsSignedByTrustAndVerifies | KILLED |
| verify: any error is nil | `trust/grants/confirmation_request.go`: `return v.authorise(sigverify.ConfirmationRequestV1, string(r.TenantId), r.Sig, canon)` -> `_ = v.authorise(sigverify.ConfirmationRequestV1, string(r.TenantId), r.Sig, canon) return` | TestEveryMemberOfAConfirmationRequestIsCoveredByTheSignature | KILLED |
| sign: signer error swallowed | `trust/grants/confirmation_request.go`: `if err != nil { return contracts.CommonV1Sig{}, fmt.Errorf("grants: sign confirmation re` -> `if err != nil { sig = "" }` | TestASignerThatFailsSignsNoConfirmationRequest | KILLED |
| sign: key ID fixed to the newest | `trust/grants/confirmation_request.go`: `KeyId: s.KeyID(), Value: sig}, nil }  // VerifyConfirmationRequest` -> `KeyId: "trust.ed25519.2", Value: sig}, nil }  // VerifyConfirmationRequest` | TestAConfirmationRequestSurvivesTheRotationOverlapAndNotTheRetirement | KILLED |
| canon: display left out | `trust/grants/confirmation_request.go`: `canon, err := canonicalOf(r) if err != nil { return contracts.CommonV1Sig{}` -> `r.Display = contracts.ConfirmationRequestV1Display{} canon, err := canonicalOf(r) if err` | TestAConfirmationRequestIsSignedByTrustAndVerifies | KILLED |
| verify: canon of a request with expiry zeroed | `trust/grants/confirmation_request.go`: `func (v *Verifier) VerifyConfirmationRequest(r contracts.ConfirmationRequestV1) error { c` -> `func (v *Verifier) VerifyConfirmationRequest(r contracts.ConfirmationRequestV1) error { r` | TestAConfirmationRequestIsSignedByTrustAndVerifies | KILLED |
| verify: canon error accepted | `trust/grants/confirmation_request.go`: `canon, err := canonicalOf(r) if err != nil { return ErrSignature }` -> `canon, _ := canonicalOf(r)` |  | SURVIVED |
| sign: bare JCS, no label | `trust/grants/confirmation_request.go`: `s.Sign(crypto.ConfirmationRequestSigningMessage(canon))` -> `s.Sign(append(crypto.ConfirmationRequestSigningMessage(nil)[:0], canon...))` | TestAConfirmationRequestIsSignedByTrustAndVerifies | KILLED |
| verify: key ID not checked against the signed identity (authorise bypass for unknown key) | `trust/grants/ed25519.go`: `if err := v.auth.Authorise(sigverify.Signed{Kind: kind, Tenant: tenant, KeyID: sig.KeyId, ` -> `if err := v.auth.Authorise(sigverify.Signed{Kind: kind, Tenant: tenant, KeyID: sig.KeyId, ` | TestEveryMemberOfAConfirmationRequestIsCoveredByTheSignature | KILLED |
| registry: Trust identity pin off for confirmation requests | `platform/sigverify/sigverify.go`: `ConfirmationRequestV1: {message: labelled(crypto.ConfirmationRequestLabel), algs: both, do` -> `ConfirmationRequestV1: {message: labelled(crypto.ConfirmationRequestLabel), algs: both, do` | TestAGrantKindSignedByAnotherIdentityIsRefused | KILLED |

The survivor `canon error accepted` is equivalent: `canonicalOf` cannot fail for a contract struct that has already been built, so ignoring its error changes nothing.

SEC-21-2 (`execution/signing`, `platform/sigverify`, `trust/grants`): 17 rows. The first run left two survivors (`signer error swallowed`, `v6 kind allows HMAC`); I added the two tests that kill them (commit `0f5e622bc`) and reran them (the last two rows). 15 killed in the first run, 2 survived, 17 killed after the tests.

| Mutant | Exact edit | Killed by | Result |
|---|---|---|---|
| receipt owner removed | `execution/signing/signing.go`: `var tagOwners = map[Tag]string{ReceiptTag: "core-execution", OutcomeVerdictTag: "core-outc` -> `var tagOwners = map[Tag]string{OutcomeVerdictTag: "core-outcome"}` | TestAnIdentitySignsOnlyTheKindsItOwns | KILLED |
| verdict owned by core-execution | `execution/signing/signing.go`: `OutcomeVerdictTag: "core-outcome"}` -> `OutcomeVerdictTag: "core-execution"}` | TestAnIdentitySignsOnlyTheKindsItOwns | KILLED |
| ownership check off | `execution/signing/signing.go`: `if owner, owned := tagOwners[tag]; owned && m[groupIdentity] != owner {` -> `if owner, owned := tagOwners[tag]; false && owned && m[groupIdentity] != owner {` | TestAnIdentitySignsOnlyTheKindsItOwns | KILLED |
| algorithm check off | `execution/signing/signing.go`: `if m == nil \|\| s.Algorithm() != "ed25519" {` -> `if m == nil {` | TestASignerThatFailsOrIsWrongSignsNothing | KILLED |
| leading zero in key ID accepted | `execution/signing/signing.go`: ``^([a-z][a-z-]*)\.ed25519\.([1-9][0-9]{0,5})$`` -> ``^([a-z][a-z-]*)\.ed25519\.([0-9]{1,6})$`` | TestASignerThatFailsOrIsWrongSignsNothing | KILLED |
| signature format check off | `execution/signing/signing.go`: `if !sigRe.MatchString(sig) { return Signed{}, errors.New(errPrefix + "the signer returne` -> (deleted) | TestASignerThatFailsOrIsWrongSignsNothing | KILLED |
| signer error swallowed | `execution/signing/signing.go`: `if err != nil { return Signed{}, fmt.Errorf("%sthe signer gave no signature: %w", errPre` -> `_ = err` |  | SURVIVED |
| nil signer not refused | `execution/signing/signing.go`: `if s == nil { return Signed{}, errors.New(errPrefix + "no signer: nothing may sign witho` -> (deleted) | TestASignerThatFailsOrIsWrongSignsNothing | KILLED |
| signed message is the bare JCS | `execution/signing/signing.go`: `sig, err := s.Sign(message(tag, canon))` -> `sig, err := s.Sign(canon)` | TestAV6RecordEventIsSignedUnderItsOwnLabel | KILLED |
| Key reports a non-Ed25519 algorithm | `execution/signing/signing.go`: `func (k Key) Algorithm() string { return "ed25519" }` -> `func (k Key) Algorithm() string { return "hmac-sha256" }` | TestAV6RecordEventIsSignedUnderItsOwnLabel | KILLED |
| v6 kind signed under the v1 tag | `platform/sigverify/sigverify.go`: `RecordEventV6:         {message: tagged("noema/record-event/v6\n"), algs: edOnly},` -> `RecordEventV6:         {message: tagged("noema/record-event/v1\n"), algs: edOnly},` | TestAVersion6RecordEventVerifiesThroughTheRegistryUnderItsOwnKind | KILLED |
| v6 kind allows HMAC | `platform/sigverify/sigverify.go`: `RecordEventV6:         {message: tagged("noema/record-event/v6\n"), algs: edOnly},` -> `RecordEventV6:         {message: tagged("noema/record-event/v6\n"), algs: both},` |  | SURVIVED |
| document carrying sig signed | `execution/signing/signing.go`: `func SignWith(s signer.Signer, tag Tag, doc map[string]any) (Signed, error) { if _, has :` -> `func SignWith(s signer.Signer, tag Tag, doc map[string]any) (Signed, error) { if _, has :` | TestASignerThatFailsOrIsWrongSignsNothing | KILLED |
| ring signs under the oldest key | `execution/signing/signing.go`: `func (r *Ring) sign(tag Tag, canon []byte) (Signed, error) { return signCanon(r.Newest(), ` -> `func (r *Ring) sign(tag Tag, canon []byte) (Signed, error) { return signCanon(r.keys[0], t` | TestTheSignerUsesTheNewestKeyAndAtMostTwoAreActive | KILLED |
| grants.Signer is a copy of the interface | `trust/grants/signer.go`: `type Signer = signer.Signer` -> `type Signer interface { KeyID() string Algorithm() string Sign(msg []byte) (string, err` | TestGrantsSignerIsThePlatformSigner | KILLED |
| signer error swallowed | `execution/signing/signing.go`: `if err != nil { return Signed{}, fmt.Errorf("%sthe signer gave no signature: %w", errPre` -> `_ = err` | TestASignerThatFailsOrIsWrongSignsNothing | KILLED |
| v6 kind allows HMAC | `platform/sigverify/sigverify.go`: `RecordEventV6:         {message: tagged("noema/record-event/v6\n"), algs: edOnly},` -> `RecordEventV6:         {message: tagged("noema/record-event/v6\n"), algs: both},` | TestNoHMACKeyAuthorisesAVersion6RecordEvent | KILLED |

SEC-21-3: Go side

| Mutant | Exact edit | Killed by | Result |
|---|---|---|---|
| boundary test: test files not skipped | `execution/signing/ring_load_boundary_test.go`: `\|\| strings.HasSuffix(p, "_test.go") {` -> `{` | TestTheLoadRingWalkFindsASeededCallAndAllowsACompositionRoot | KILLED |
| boundary test: selector name mutated | `execution/signing/ring_load_boundary_test.go`: `sel.Sel.Name == "LoadRing"` -> `sel.Sel.Name == "LoadRingX"` | TestTheLoadRingWalkFindsASeededCallAndAllowsACompositionRoot | KILLED |
| boundary test: cmd exemption widened to everything | `execution/signing/ring_load_boundary_test.go`: `if dir == "cmd" \|\|` -> `if true \|\| dir == "cmd" \|\|` | TestTheLoadRingWalkFindsASeededCallAndAllowsACompositionRoot | KILLED |
| boundary test: tests flagged only if a _test.go is skipped wrongly (suffix match changed) | `execution/signing/ring_load_boundary_test.go`: `strings.HasSuffix(p, "_test.go")` -> `strings.HasSuffix(p, "_tes.go")` | TestTheLoadRingWalkFindsASeededCallAndAllowsACompositionRoot | KILLED |
| ownership check off (cmd/core wiring tests) | `execution/signing/signing.go`: `owned && m[groupIdentity] != owner` -> `false && owned && ...` | `TestAnExecutionRingHandedToOutcomeSignsNoVerdict`, `TestAnOutcomeRingHandedToExecutionSignsNoReceipt` (cmd/core) | KILLED |
| verdict owner widened to core-execution (cmd/core wiring test) | `execution/signing/signing.go`: `OutcomeVerdictTag: "core-outcome"` -> `"core-execution"` | `TestAnExecutionRingHandedToOutcomeSignsNoVerdict` (cmd/core) | KILLED |

SEC-21-3: the lint rule (`tools/lint/run.py --canaries`)

| Mutant | Exact edit | Killed by | Result |
|---|---|---|---|
| exempt `cmd` removed | `tools/lint/golint/subpackages.go`: `underDir(dir, "cmd") \|\| ` deleted | `run.py --canaries`: clean tree 12 violations | KILLED |
| selector name changed | `identName(sel.X) == "signing"` -> `"signingx"` | canary `signing-ring-load` fired none | KILLED |
| rule never runs on non-test files | `if !f.test {` -> `if f.test {` | canary fired none | KILLED |
| loader name changed | `"LoadRing"` -> `"LoadRings"` | canary fired none | KILLED |
| import check inverted | `if !imported {` -> `if imported {` | canary fired none | KILLED |

First try of the three boundary-test mutants survived (the test passed on a clean tree whatever its walk did): I added `TestTheLoadRingWalkFindsASeededCallAndAllowsACompositionRoot` and they are killed (rows above).

## Adversarial QA checklist

- Hand mutants: above, with the edit and the killing test for each.
- Boundary and faults: a signer that is down, errors with a valid-looking value, returns empty, short, upper-case, non-hex, HMAC-named, a key ID with a leading zero or no identity, nil (SEC-21-2 test); a wrong, unknown, retired and revoked key; two active keys (rotation overlap); a wrong tenant (the tenant member is covered by the signature and the registry binds the caller's tenant: `TestEveryMemberOfAConfirmationRequestIsCoveredByTheSignature`, `tenant_id` row); replay (a retired key replays and authorises nothing); a forged receipt under another key at the same key ID; an identity signing another's kind. Not run: a crash at each step of a signing (signing writes nothing; the Record append and the dispatch are unchanged and covered by the e2e comparison above), a concurrent signer (`Key.Sign` holds no state), a huge document (`crypto.CanonicalJSON`'s limits are unchanged).
- Try to break it: (a) algorithm confusion: an HMAC-named signer or key ID is refused before signing, an HMAC key cannot authorise any Record event kind; (b) cross-kind: a grant, Decision Record or bare-JCS signature never verifies as a confirmation request, and a verdict signature never verifies as a receipt (`TestAVerdictSignatureVerifiesOnlyUnderTheVerdictTag`); (c) a key service that answers late or wrongly: the Signer returns an error or a malformed value and nothing is signed, so there is no receipt, verdict or Record event (the caller's context deadline is the Signer implementation's, which is SEC-24's); a key service that answers with a well-formed but wrong signature is not caught at signing (the signer cannot know the public key); it is caught by the verifier and by migration 0013's check before anything is stored; (d) a service package that opens a key file: the lint rule and the import-graph test; (e) clock skew: no clock is read by these paths.
- `git diff --stat` inside the allowlist: see the PR bodies (paths: `services/core/trust/grants/*`, `services/core/platform/signer/*`, `services/core/platform/sigverify/sigverify.go`, `services/core/execution/signing/*`, `services/core/cmd/core/own_key_only_test.go`, `tools/lint/*`, `docs/security/key-management.md`, `status/SEC-21.md`). `tools/lint` and `docs/security` are outside the three modules of the task row: flagged for the reviewer; the lint rule is the "CI rule" the brief asks for.
- gitleaks, trace check, `check_pr_trace`: see each PR body.

## Not done

- A confirmation request's signature is not stored or used by any live path (Decision 1).
- `qualsig` is not converted (Decision 2).
- Rotation, revocation and compromise procedures for the file-ring `core-*` identities are not written (the as-built table is; the Trust procedures in `docs/security/key-management.md` stand). Not written because the registration step is `key_register` of migration 0013 driven by `cmd/tenantinit`, which I did not run or change; I will not write commands I have not run.
- DEBT-01 closure evidence (SEC-13: EL, after EXE-08).
- The real GW1 replay (no Docker).
- SEC-16 (a Founder restores the `ANCHOR_*` values; "unknown, not pass").

## Index rows to add (for the IO's one change)

- `docs/architecture.md`: `platform/signer` (the one signing interface; REQ-SEC-005; SoT §47.4); `trust/grants/confirmation_request.go` (confirmation request signing; REQ-SEC-005); `execution/signing` `SignWith` (the one signing path; ownership by identity); `tools/lint` rule `signing-ring-load`.
- `services/core/platform/README.md`: `signer` (interface only; imports nothing).
- `services/core/README.md`: nothing new.

## Pre-work for the next agent (SEC-24)

- Exact next step: implement a managed-key-service `signer.Signer` (key ID, `ed25519`, `Sign(msg)` with the context deadline and a bound on latency; an error or a malformed value means no signature) and hand it to `execution/signing.SignWith` for receipts, verdicts and Record events, and to `grants.NewIssuer` for Trust. Use `execution/signing/signer_seam_test.go` (`fixedSigner`, `keyOf`) as the harness: it already proves a Signer that fails, is wrong or is slow signs nothing.
- Open questions: Decisions 1 to 4 above (Founder or Architect).
- Files to read first: `platform/signer/signer.go`, `execution/signing/signing.go` (`SignWith`, `signCanon`, `tagOwners`), `trust/custody/custody.go`, `docs/security/key-management.md`.
- Do not touch: migration 0013's verification; `qualsig` until the Architect rules.

# Session 2026-12-28 · SEC-21 (IO, review findings on #1691 and #1692)

## Session summary
- What changed: #1691 `09acf609f`: `signing.Key` no longer has an exported `Sign` over raw bytes; the ring signs through an unexported `ringSigner`, so a holder of `Ring.Newest()` can sign nothing outside `signCanon`'s tag and owner checks (EL P2, SR2 condition 2). The `tagOwners` comment now says that a Record event has no owner there and that "signer is the emitter" rests on `record/verify` (K1) and the database (EL P3). #1692: the `signing-ring-load` rule and the import-graph test resolve the import path, so an import alias, a dot import and a function value are found (EL P2, SR2 condition 2; canaries `signing-ring-load__alias`, `__dot`, `__value`).
- Tests: `TestAKeyTheRingHandsOutCannotSignARawMessage` (red `4e6968d7f`, fails at `signer_seam_test.go:257`), `TestTheLoadRingWalkResolvesAnAliasADotImportAndAFunctionValue` and the three canaries (red `3e4c00b1c`; first failing `ring_load_boundary_test.go:82`, "alias: a use of the ring loader was not found"). Both reds were run locally; CI did not run them (A770: red not observed in CI: queue).
- Not fixable here: the CI result of the three original reds (`e38ebcf03`, `35b42c1fc`, `b1fefb4be`) is IL's or the Steward's to post; CONFLICT 1 (key-ID names) waits for the Founder or Architect; the rotation and revocation procedures for the file-ring identities and the DEBT-01 evidence stay in "Not done" above; `trustkey.Load` is Trust-only and is held by `trust/custody/boundary_test.go`, not by this rule.
- Debt entries: none.
