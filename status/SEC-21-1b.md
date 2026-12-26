# Session 2026-12-26 · SEC-21-1b · A2276: Trust's confirmation signature becomes live

## Session summary
- What changed (PR link: the pull request that carries this file; stacked on noema#1690): Trust signs a confirmation request's body when it makes the request; the signature is kept in the row; the answer and the grant path refuse a request whose signature does not verify, and the refusal is recorded.
  - `trust/grants/confirmation_request_body.go` (new): `ConfirmationRequestBody` (tenant, request id, binding hash, approval packet hash, capability, approver requirement, expiry), `SignConfirmationRequestBody`, `Verifier.VerifyConfirmationRequestBody`, `RequestExpiry` (UTC, six fractional digits). Same Signer, same Verifier and same domain label as noema#1690's primitive; the body carries a `kind` member no other signed document has.
  - `migrations/0218_confirmation_request_signature.sql` (new): `signature`, `sig_key_id` on `confirmation_request`, nullable, both set or both null, form checked. The row is immutable (0032), so the pair is written by the one INSERT.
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
| Two columns, written by Trust at creation | none | migration 0218; Writer INSERT |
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
- Exact next step: C1 reads migration 0218; SR reads the verification wiring (`requests.go` Answer, `confirmations.go` Status, the composition). After the merge, renumber 0218 above `main`'s highest if noema#1881 merged first.
- Do not touch: the signed body's members and `kind` (they are what verifies).
