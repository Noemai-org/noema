# Session 2026-12-26 · SEC-21-1b · A2276: Trust's confirmation signature becomes live

## Session summary
- What changed (PR link: the pull request that carries this file; stacked on noema#1690): Trust signs a confirmation request's body when it makes the request; the signature is kept in the row; the answer and the grant path refuse a request whose signature does not verify, and the refusal is recorded.
  - `trust/grants/confirmation_request_body.go` (new): `ConfirmationRequestBody` (tenant, request id, binding hash, approval packet hash, capability, approver requirement, expiry), `SignConfirmationRequestBody`, `Verifier.VerifyConfirmationRequestBody`, `RequestExpiry` (UTC, six fractional digits). Same Signer, same Verifier and same domain label as noema#1690's primitive; the body carries a `kind` member no other signed document has.
  - `migrations/0229_confirmation_request_signature.sql` (new): `signature`, `sig_key_id` on `confirmation_request`, nullable, both set or both null, form checked. The row is immutable (0032), so the pair is written by the one INSERT.
  - `trust/recorder/confirmrequest.go`: the Writer reads the expiry from the same expression the INSERT used (`now()` is the transaction's one instant), signs, and INSERTs the row with that expiry and the signature. A failing signer writes no request.
  - `orchestrator/portadapters/trustpg2/requests.go`: `Requests.Verifier` (nil refuses: fail closed), `ErrRequestSignature`. `Answer` rebuilds the body from the row it read, verifies, and on failure rolls its transaction back, records `CONFIRMATION_REFUSED` (reason `CONFIRMATION_BINDING_MISMATCH`) in its own transaction through `NoteRefusal` (once for each principal and request), and returns `ErrRequestSignature`. `Latest` returns `Signed`.
  - `orchestrator/portadapters/trust/confirmations.go`: `StoredRequest.Signed`; an ACCEPT of a request that is not `Signed` is `ConfirmationRefused` with no reason (the A897 binding mismatch), so the Recorder closes the decision as a REJECT and appends `CONFIRMATION_REFUSED`. That is the grant path.
  - `cmd/core/compose_requestverifier.go` (new), `compose_confirmations.go`, `wire_decisions.go`, `wire_decisions_confirmations.go`: the stores get a verifier over Trust's public key directory (`NOEMA_GRANT_PUBLIC_KEY_DIR`, `NOEMA_GRANT_KEY_MAX_ACTIVE`), read at first use and never cached on failure; without the two settings the confirmation route is a named gap.
- Why: A2276 (the Architect, interim): SoT §47.4 (F-5) already decides that Trust signs confirmations; noema#1690 shipped the primitive and left it unused.
- Risks, and how they are contained: (1) every existing path that created or seeded a request without a signature now refuses: the Writer signs, and the tests that seeded raw rows now sign (`request_signature_support_test.go`); rows written before the migration have no signature and are refused (the ruling asks for it). (2) the expiry in the signature must equal the stored one: both come from the one `now() + ttl` expression of the transaction, and the body uses `RequestExpiry`, the microsecond the database keeps. (3) rotation: the key ID is stored, and the directory verifier holds every active key (overlap 1 to 999), so a request still verifies while its key is active.
- Tests added (REQ-SEC-005, REQ-TRU-008, REQ-TRU-009; INV-03, INV-12, INV-25): `trust/grants` 4 (every member covered; missing, wrong and unknown key; only Trust's Ed25519 signer), `trust/recorder` 4 (the row is signed and verifies from the row alone, every changed member and a wrong key fail, a request with no packet, a request with a packet), `platform/db` 2 (form, both-or-neither, immutable), `trustpg2` 4 (signed answer stored; unsigned, 7 forged bodies, wrong key and no verifier refused, recorded once for each principal; a Record that cannot take the refusal; `Latest.Signed`), `orchestrator/portadapters/trust` 1 (the grant path), `cmd/core` 5 (the verifier loader, the route and the stores hold it, the gap without the settings).
- Regression cases added: all of the above; the existing rigs that answer requests (`approval_n13`, `confirmations_concurrency`, `us18`, `approval_packs`) now seed signed rows.
- Debt entries: none. Conflicts raised: none.

## Decisions (A2223, for the Architect to confirm)
1. The recorded reason of a refusal for a bad signature is the existing `CONFIRMATION_BINDING_MISMATCH`. A reason of its own (for example `CONFIRMATION_REQUEST_UNSIGNED`) would need `errors.v6` and a Record event minor (AGENT-15); say so if you want it as a separate contract change.
2. The signed body is not a document of `/contracts` (the store keeps a signature, nothing travels as a document). It is a Go type with a `kind` member, signed under the request's existing label.
3. A store with no verifier refuses every answer (the TRU-24 rule: no source, no approval), so the composition builds the route only when the two key settings are present.
4. The request's `display` members of confirmation-request.v1 are not in the stored row and so not in the signed body; the binding hash covers what the approver acts on.

## Audit (AGENTS §3a) and overlap (§3b)
| Item of A2276 | Before | Now |
|---|---|---|
| Two columns, written by Trust at creation | none | migration 0229 (renumbered from 0218 at merge, then from 0220: main took 0220 to 0227 and #1881 holds 0228, A2304); Writer INSERT |
| Sign tenant, request id, packet hash, capability, requirement, expiry | primitive over the contract object (noema#1690), used by nothing | `ConfirmationRequestBody`, used by the Writer |
| Verify at the answer; missing or invalid refused and recorded | no check | `Requests.Answer`; recorded through `NoteRefusal` |
| Verify on the grant path | no check | `ConfirmationPath.Status` via `StoredRequest.Signed` |
| Key id stored | n/a | `sig_key_id`; the directory verifier holds the active keys |
| Rows from before the migration | n/a | no signature, refused |

Overlap with open pull requests: `cmd/core/compose_confirmations.go` (noema#1839, #1836), `cmd/core/wire_decisions.go` (#1887, #1836, #1794, #1766), `migrations/README.md` (#1881, #1839, #1817, #1769, #1761). My edits in those files are a few lines each plus the new `compose_requestverifier.go`; whichever merges second resolves the textual conflict. The migration number is a claim (0217 is #1881's).

## Hand mutants (each a one-line edit, the named test run, the file restored)
| # | Mutant | Killed by |
|---|---|---|
| M1 | `Answer` ignores the signature | `TestAnAnswerToARequestWithNoValidSignature…` |
| M2 | a nil verifier accepts | the same |
| M3 | a missing signature accepted | the same |
| M4 | packet hash left out of the rebuilt body | `TestN13AnOldApprovalCannotBeReplayed` (a row with a packet) |
| M5 | the Writer signs another expiry | `TestAConfirmationRequestIsStoredWithTrustsSignature…` |
| M6 | the Writer signs no packet hash | `TestAConfirmationRequestMadeWithAPacketSignsThePacketHash` |
| M7 | the grant path does not refuse an unsigned request | `TestAnAcceptOfARequestWhoseSignatureDidNotVerify…` |
| M8 | `Latest` says every request is signed | `TestLatestSaysWhetherTheRequestSignatureVerified` |
| M9 | the refusal is not recorded | `TestAnAnswerToARequestWithNoValidSignature…`, `TestARefusalThatTheRecordCannotTake…` |
| M10 | the decisions' stores get no verifier | `TestEachTenantsStoreGets…` |
| M11 | the route's stores get no verifier | `TestTheConfirmationRouteIsBuilt…` |
| M12 | the request id is not covered | `TestEveryMemberOfAConfirmationRequestBody…` |
| M13 | the signer's key is not checked | `TestOnlyTrustsEd25519SignerSignsAConfirmationRequestBody` (one test added after it survived) |

## Not done
- A reason code of its own for the refusal (decision 1).
- The index rows (`docs/architecture.md`: `trust/grants` request body, `cmd/core` request verifier; `docs/db_schema.md`: the two columns) go in IO's as-built PR after the merge (A2227).
- Real-provider checks: none apply. The `platform/db`, `record/chain`, `record/keyannounce`, `trust/policystore` and `cmd/policypublish` tests that need the real pgsodium were run with the local shim and fail only in the known signature tests; CI is the evidence for them.

## Pre-work for the next agent
- Exact next step: C1 reads migration 0229 (renumbered from 0218 at merge, then from 0220: main took 0220 to 0227 and #1881 holds 0228, A2304); SR reads the verification wiring (`requests.go` Answer, `confirmations.go` Status, the composition). After the merge, renumber 0218 above `main`'s highest if noema#1881 merged first.
- Do not touch: the signed body's members and `kind` (they are what verifies).

# Session 2026-12-26 · SEC-21-1b · SR's conditions on noema#1896 (head `acb5838f5`)

## Session summary
- What changed (commits on `io/sec1b`, on top of `acb5838f5`; IO pushes):
  - `35cf3bfca` tests for SR M5 and M8 (they pass at the head; each is killed by its mutant, below).
  - `c0b5274a6` red, `1f3d5b11a` green: SR condition 1. `grants.ConfirmationRequestBody` and its JCS form now carry `principal_id`, `requester_id` and `intent_id` (all three required); `trust/recorder/confirmrequest.go` signs them from `NewConfirmationRequest.PrincipalID`, `RequesterID` and `Request.IntentID`; `Requests.Answer` reads `principal_id` and `intent_id` from the row it already reads and rebuilds the body; `Requests.Latest` rebuilds it from the row and its own `intent_id` filter; `signatureOK` now takes the body. Members and `kind` of the body are otherwise unchanged (`RequestExpiry` as before).
  - `f6366c741` red, `6c8d22652` green: SR condition 6. `Components.ConfirmationsUnbuilt`; `buildConfirmationRoute` sets it (fixed names, no value) when the route is not built; `/readyz` says `confirmation route: NOEMA_GRANT_PUBLIC_KEY_DIR missing` and/or `confirmation route: NOEMA_GRANT_KEY_MAX_ACTIVE missing`. No runbook in `docs/runbooks` mentions the confirmation route (`failure-modes.md` is the write path), so no runbook lines were added; the readiness text is the named gap.
- Why: SR's READY WITH CONDITIONS on noema#1896 (conditions 1, 2, 3, 4, 6; M5, M8).
- Not changed on purpose: no migration SQL (0218 untouched), no contract, no pack, no threshold.

## SR M8 (nil `*requestVerifier`)
At the head `VerifyConfirmationRequestBody` already returns `grants.ErrSignature` for a nil receiver (`compose_requestverifier.go` `if r == nil { return grants.ErrSignature }`); SR's mutant was the one-line change to `return nil`. So no code change was needed: the missing piece was the test. `TestANilRequestVerifierRefusesEveryRequestBody` pins it (a test written after the code cannot be seen red against the head; the red is the mutant, below).

## Questions for the Architect
1. **What does "on the grant path" mean in A2276?** The signature is checked at the answer (`Requests.Answer`) and at intake T11 (`ConfirmationPath.Status`, which refuses an ACCEPT of a request that is not `Signed`). The Recorder's `confirmation_resolution` INSERT at the spend (`trust/recorder/recorder.go`, about lines 283 to 296) does not check the signature again. I did not add a check there (SR condition 2 asks only for the question). Please confirm that the T11 check is what "on the grant path" means. The cost of a second check at the spend: the Recorder's Writer needs a verifier and a way to read the request row's signature members in the spend transaction (it holds a signer, not a verifier, today); every Recorder test that seeds a request or a resolution must seed a signed row; and one more refusal path to record. The benefit is that a row altered between T11 and the spend (by a role that can UPDATE; the row is immutable by 0032, so this needs a superuser) is still refused.

## Audit delta (AGENTS §3a)
| SR item | State | Evidence |
|---|---|---|
| M8 nil verifier accepts | already refused at the head; test added | `TestANilRequestVerifierRefusesEveryRequestBody`; mutant M8 |
| M5 `kind` not pinned | test added | `TestTheKindMemberOfAConfirmationRequestBodyIsSigned`; mutants K1, K2 |
| Condition 1 principal, requester, intent | built | `confirmation_request_body.go`, `confirmrequest.go`, `requests.go`; tests below |
| Condition 2 spend re-check | question to the Architect | above |
| Condition 4 A1737 reds | recorded | below |
| Condition 6 named gap | built | `TestReadyzNamesTheKeySettingsTheConfirmationRouteIsMissing` |

## Red commits (A1737: the reds were never run in CI; each was checked out in a clean worktree and its test run, with the local pgsodium shim, never committed)
| Commit | Test | First failing assertion or error (observed) |
|---|---|---|
| `0b067c093` | `TestAConfirmationRequestBodyIsSignedByTrustAndVerifies` and the 3 others of `trust/grants/confirmation_request_body_test.go` | build failed: `confirmation_request_body_test.go:18:27: undefined: grants.ConfirmationRequestBody` (also `grants.RequestExpiry`, `grants.SignConfirmationRequestBody`) |
| `d5b9b1021` | `TestAConfirmationRequestIsStoredWithTrustsSignatureOverItsBody` (and `...RefusesAChangedBodyAndAWrongKey`, `...MadeWithNoPacketIsStillSigned`) in `trust/recorder` | `confirmrequest_signature_test.go:58: ERROR: column "signature" does not exist (SQLSTATE 42703)` |
| `65ce0b96b` | `TestAnAnswerToASignedRequestIsStored`, `TestAnAnswerToARequestWithNoValidSignatureIsRefusedRecordedAndStoresNothing`, `TestARefusalThatTheRecordCannotTakeStillRefusesTheAnswer`, `TestLatestSaysWhetherTheRequestSignatureVerified` in `trustpg2` | build failed: `requests_signature_test.go:30:6: w.a.Verifier undefined (type trustpg2.Requests has no field or method Verifier)`. This commit also holds migration 0229 (renumbered from 0218 at merge, then from 0220: main took 0220 to 0227 and #1881 holds 0228, A2304) and the Writer's signing, so its two `platform/db` tests (`TestAConfirmationRequestHoldsItsSignatureInTwoColumnsThatAreBothSetOrBothNull`, `TestAStoredConfirmationRequestSignatureCannotBeAddedChangedOrRemoved`) pass there: the commit is a red only for `trustpg2`, not a pure red commit |
| `00bf9521c` | `TestTheRequestVerifierReadsTrustsPublicKeyDirectoryAndVerifiesWhatTrustSigned` (and 2 others) in `cmd/core`; `TestAnAcceptOfARequestWhoseSignatureDidNotVerifyIsRefusedNeverGiven` in `orchestrator/portadapters/trust` | build failed: `compose_requestverifier_test.go:41:12: undefined: newRequestVerifier`; `confirmations_signature_test.go:19:7: req.Signed undefined (type trustport.StoredRequest has no field or method Signed)` |
| `c0b5274a6` (mine) | the forged-body, rebuild and seed tests of `trust/grants`, `trust/recorder`, `trustpg2`, `cmd/core` | build failed: `unknown field PrincipalID in struct literal of type grants.ConfirmationRequestBody` (`confirmation_request_body_test.go:24:21`; `export_test.go:68:64`; `compose_requestverifier_test.go:39:60`); `confirmrequest_signature_test.go:33:34: s.body.PrincipalID undefined` |
| `f6366c741` (mine) | `TestReadyzNamesTheKeySettingsTheConfirmationRouteIsMissing` | build failed: `compose_confirmations_test.go:114:21: c.ConfirmationsUnbuilt undefined (type Components has no field or method ConfirmationsUnbuilt)` |
| `35cf3bfca` (mine) | `TestTheKindMemberOf...IsSigned`, `TestANilRequestVerifierRefusesEveryRequestBody` | not a red: they pass at the head. Their red is the mutants K1, K2 and M8 |

Each red failed on a build or a missing column, never on an assertion: the first failing line is the compiler's or the database's. CI never ran any of them (A1737 applies; this record is the substitute).

## Hand mutants of this session (each a one-line edit, the named tests run, the file restored by `git checkout`)
| # | Edit | Killed by (observed) |
|---|---|---|
| M8 | `compose_requestverifier.go`: a nil receiver returns `nil` | `TestANilRequestVerifierRefusesEveryRequestBody`: `a nil verifier: <nil>, want ErrSignature` |
| K1 | `canonical()` drops the `Kind` | `TestTheKindMemberOfAConfirmationRequestBodyIsSigned`: `the hand-made canonical form with the kind: grants: the signature does not verify` |
| K2 | the kind constant is `.../v2` | same test: `a signature over the body with another kind: <nil>, want ErrSignature` |
| P1 | `canonical()` drops `PrincipalID` | `TestEveryMemberOfAConfirmationRequestBodyIsCoveredByTheSignature`, `TestTheKindMember...` |
| P2 | `canonical()` drops `RequesterID` | same two |
| P3 | `canonical()` drops `IntentID` | same two |
| W1 | the Writer signs `RequesterID: "prn_x"` | `TestAConfirmationRequestIsStoredWithTrustsSignatureOverItsBody`, `...MadeWithNoPacketIsStillSigned`, `...MadeWithAPacketSignsThePacketHash` |
| W2 | the Writer signs `IntentID: "int_x"` | same three |
| A1 | `Answer` rebuilds without the requester | `TestTheRequesterCannotAnswerTheirOwnNonSelfRequestAndNothingIsRecorded`, `TestTheRequesterAnswersTheirOwnSelfRequest`, `TestManyApproversAtOnceStoreOneAnswerAndTheRequesterNeverWins` |
| A2 | `Answer` rebuilds with the approver as the principal | `TestTheRequesterCannotAnswerTheirOwnNonSelfRequestAndNothingIsRecorded`, `TestManyApproversAtOnceStoreOneAnswerAndTheRequesterNeverWins`, `TestTheSameApproversAcceptsAtOnceAreOneAnswerAndOneEvent` |
| A3 | `Answer` rebuilds with another intent | the same family |
| L1 | `Latest` rebuilds without the intent | `TestLatestSaysWhetherTheRequestSignatureVerified` |
| R1 | `/readyz` does not append the missing settings | `TestReadyzNamesTheKeySettingsTheConfirmationRouteIsMissing`: `neither: /readyz says "not configured: ... confirmation route, ...", want it to name NOEMA_GRANT_PUBLIC_KEY_DIR` |

## Adversarial QA (what was run)
- Forged bodies at every level: grants (a changed principal, requester or intent, each refused), the Writer's row rebuilt from the database, the store's `Answer` (new cases: another principal, another requester, another intent) and `Latest`.
- Incomplete bodies: a body with no principal, no requester or no intent is not signed (`TestOnlyTrustsEd25519SignerSignsAConfirmationRequestBody`).
- Wrong tenant, replay, concurrency: the existing `trustpg2` and `cmd/core` tests (concurrent answers, N13 replay) now run over rows signed with the new members and pass.
- Try-to-break: an attacker who can change `requester_id` in the row (to dodge the INV-25 self-approval rule) now fails the signature; the row is immutable by 0032 already, so this closes the case of a role that can bypass the trigger.
- Pre-existing rows: still refused (no signature); the new members change what an old signature covers, so any request signed by an earlier head of this branch is refused too. No such row exists outside tests (the branch is unmerged).

## Index rows to add
Unchanged from the first section, plus: `docs/architecture.md`, `cmd/core`: `Components.ConfirmationsUnbuilt` (readiness text of the confirmation route).

## Pre-work for the next agent
- Exact next step: IO pushes `io/sec1b`; SR re-reads (a non-test push on a key and identity path: `confirmation_request_body.go`, `confirmrequest.go`, `requests.go`, `compose.go`, `compose_confirmations.go`); C1 reads migration 0229 (renumbered from 0218 at merge, then from 0220: main took 0220 to 0227 and #1881 holds 0228, A2304) (unchanged).
- Open questions: the Architect's answer on "on the grant path" (above).
- Do not touch: the signed body's members and `kind`.

# Session 2026-12-28 · SEC-21-1b · wave 3 pass (IO)

## Session summary
- What changed: merged `main` (dd9480c1f); the migration is now `0229_confirmation_request_signature.sql` (main took 0220 to 0227 and #1881 holds 0228; the first to merge keeps its number, A2304); `trustpg2/requests.go` keeps main's approval-binding check after the signature check (`a.Approval.BindingHash` against the stored binding), the signature check reads the body from the row exactly as before; `cmd/core/confirmations_concurrency_test.go` now signs the request over its FINAL binding and packet hash (main's rig adds the packet after the request, so the earlier signature no longer matched: the answer was refused, 503; the test is fixed, not weakened: it still proves one approval is recorded, the retry is the same stored answer and nothing else is written); `cmd/core/README.md` says key revocation or rotation needs a core restart (SR, non-blocking item 4; the keys are held for the process life).
- Conflicts resolved: `us18_rig_test.go` (main's rig with the request verifier and one Trust signer shared by the Writer and the store), `approval_n13_test.go` (one `keys` field), `wire_readiness_test.go` (main's list plus `ConfirmationsUnbuilt`), `requests_test.go` (both fields), `migrations/README.md`.
- Tests run locally with a real database (the pgsodium shim, reverted): `orchestrator/portadapters/trustpg2`, the PLT-11 guards in `platform/db`, `cmd/core` (see the pull request). Not run: CI.
- Risks: a request signed before migration 0229 has no signature and is refused for an answer (fails closed, A2276); a deployment with such requests open must let them expire.
- Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's counting read (Tier 1: key and identity paths changed by the merge: `requests.go`); C1's independent read of migration 0229 (it was 0218 and 0220 when SR looked at it; the SQL did not change).
- Do not touch: the signed body's members (`trust/grants/confirmation_request_body.go`).
