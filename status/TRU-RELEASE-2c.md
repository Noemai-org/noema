# TRU-RELEASE-2c · the Architect's rulings A2134, A2135, A2136, A2137 and A2138 (4)

State: Draft PR stacked on #1797 (`feat/TRU-RELEASE-2b-decision-members-oidc`), which is stacked on #1790 and #1625. SYNTHETIC data throughout. Core and contracts only (no pack, no connector, no `.github`, no `deploy`, no `docs`). CI: read once after the push (see the PR). Nothing here is merged or approved.

# Session 2026-12-25 · TRU-RELEASE-2c

## Session summary
- What changed: five rulings of the Architect's interim list of 25 Dec 2026, each built red first as its own commit and then green: A2134 (the `founder_waiver` field is refused, then removed by a version bump), A2135 (a principal id with a colon cannot sign in or act, and the refusal is a Record event), A2136 (start-up: the confirmation route is required for a real tenant), A2137 (a SHADOW case ends in a defined state) and A2138 (4) (identity-provider tokens may carry either ES256 signature form; replay is keyed on the token id).
- Why: A2134 to A2138 as written in the assignment; REQ-TRU-017, REQ-TRU-009, REQ-SEC-001, REQ-AUD-001, REQ-STM-001; INV-03, INV-12, INV-16; AGENT-15, AGENT-16.
- Risks, and how they are contained: see "Hostile read" and "Flags".
- Tests added: see the table. Regression cases: each red test.
- Debt entries: none written (the Steward writes the debt register).
- Conflicts raised: none needed. Two flags for the Architect (SHADOWED is not in the PERD text; the colon rule reaches the console's sign-in only through `session.WithPrincipalRefusals`).

## Audit table (AGENTS §3a)

| Item | What the base (`7b4e629c0`, #1797) already satisfies | Built here |
|---|---|---|
| A2134 refuse any `founder_waiver` value, then remove the field | `CheckGoverned` refused a waiver on a real tenant only (`trust/modes/evidence.go`, A1792 (d)); a SYNTHETIC tenant returned before it looked, and `modesource.TestARealTenantHasNoWaiverPathToGoverned` expected a waiver record to LOAD and be accepted on a synthetic tenant; the field was in `capability-evidence-record.v1` | reader and check refuse any value on every class with `modes.ErrWaiverField`; `capability-evidence-record.v2` without the member; v1 unchanged and legacy, still read (null waiver) or refused (any value) |
| A2135 colon principals cannot sign in or act; refusal recorded | the OIDC adapter and `trustpg2`/`standing` already refused a colon id, with no reason and no Record event; the synthetic session verifier and the approval verifier accepted one | typed `PrincipalFormError`, `session.WithPrincipalRefusals`, `SECURITY_EVENT PRINCIPAL_REFUSED` (record-event.v4 minor 4.17), refusal in `ValidatePrincipal`, the session, OIDC and approval verifiers |
| A2136 start-up | the A1787 check ran only when the confirmation route was built | with Trust's logins and no route the core refuses to start when a tenant is real or its class cannot be read; a write that needs a confirmation is refused when no route can answer it |
| A2137 SHADOW ending | `Port.Decide` handed a SHADOW decision on as `UNKNOWN`, so the case ended `BLOCKED_UNKNOWN` (re-evaluates twice, then a handoff) | state `SHADOWED`, one arrow in, none out; read and write runners; port mark; migration 0105 |
| A2138 (4) low-S | `edge/session`, `trust/operator` and `trust/approval` accepted only low-S; `edge/oidcidp` accepted both | the three verifiers accept both for a provider token; agent token and proposal signature stay strict |

## Overlap check (AGENTS §3b, 25 Dec 2026)
- Open pull requests scanned by file list (224 open): record-event minors: #1745/#1830 (4.8 to 4.14, already in this stack), #1797 (4.15, this branch's base); nothing else defines a minor above 4.14. **The next free minor is 4.17 (A2135)**; A2137 needs none. If another open PR lands a minor first, renumber (the number is in the schema description, `record-event-versions.json`, the fixtures, two test pins and the contracts README).
- Migrations: placeholders in use by open PRs are 0090 to 0096, 0100 to 0104 and 0199 (#1793). This slice's migration is **0105** (placeholder; renumber at merge, A2008). `0103` (#1828 `console_capabilities`, #1830 `principal_id_one_format`) and `0104` (#1817, #1823, #1830) are taken.
- Files shared with open PRs: `edge/session/session.go`, `edge/edge.go`/`load.go` (#1774, #1828, #1829 console slices call `session` and `edge`; they hold no change to these files at the time of the scan), `cmd/core/compose.go`. Not touched: `cmd/console`, `cmd/ops`.

## Done / not done

| Item | State | Evidence |
|---|---|---|
| A2134 step 1: any `founder_waiver` value refused (real and synthetic), typed reason | done | `trust/modes/waiver_refused_test.go`, `orchestrator/portadapters/modesource/waiver_refused_test.go`; red `0fa45c059`, green `0a58f44a2` |
| A2134 step 2: field removed, version bump (AGENT-15) | done | `contracts/schemas/capability-evidence-record.v2.json`, fixtures `{valid,invalid}/capability-evidence-record.v2/`, README section with the migration note, `legacy-versions.json`, `LEGACY.md`, `INVENTORY.md`, regenerated Go and Python models, `shape_refusals.json`; red `a6b2dd205` (contract), `a349fdf55` (reader), green `42e59c8e9`; v1 unchanged byte for byte (pinned) |
| A2134: every code path that accepted a waiver id removed | done | the `waiverRe` pattern check is gone; `grep -rn waiver` on non-test, non-generated code shows only the refusal (`ErrWaiverField`, `hasWaiverValue`), comments and the legacy v1 reader |
| A2135 half 1: a colon principal cannot sign in or act | done | `edge/session/principalform_test.go` (`TestAColonPrincipalCannotSignIn`, `...CannotAct`), `edge/principal_refused_test.go` (through the real edge: 401, handler not run), `edge/oidcidp/colon_refused_test.go`, `trust/approval/colon_test.go`, `cmd/core/confirmations_principal_form_test.go` (a colon principal never reaches the route) |
| A2135 half 2: the refusal is recorded (reason and Record event) | done | `trustpg2/principal_refused_test.go` (real appender and chain: SECURITY_EVENT, kind PRINCIPAL_REFUSED, actor `core-trust`, payload `reason` and `principal_id_digest` only; wrong tenant refused; malformed forms refused; no appender, nothing written), `session` wrapper tests (once for each session, concurrent, retry after a refused record, a failing sink never lets anyone in), `cmd/core/compose_principal_refusals_test.go` (the refused tenant's own store) |
| A2135 Record-event minor | done, **4.17** | `contracts/README.md` section; `tools/contracts/test_tru_release2c_principal_refused.py`; `record/chain/minor_417_test.go`; fixtures `valid/record-event.v{4,5,6}/security_event_principal_refused.json`; pins updated in four existing contract tests (each names the minor) |
| `TestAPrincipalWithAColonIsRefusedByTheOneFormat...` stays | done | untouched, passes (`orchestrator/portadapters/standing`) |
| A2135 console sign-in (`console/oidc`) | **not here** | `cmd/console` is not on this base (#1774, #1828, #1829). Its sign-in must be an `edge`-built Authenticator (then `Options.Refusals` covers it) or wrap its Authenticator in `session.WithPrincipalRefusals`; and `trust/operator`'s token verifier refuses a colon subject (`subRe`) as `ErrInvalid` with no Record event, because an operator token is not a sign-in through the Authenticator seam. See Flags |
| A2136 start-up: real tenant, route required, core refuses to start without it | done | `cmd/core/confirmation_route_required.go`, `...test.go`; the route's bound has no default: with neither `NOEMA_CONFIRMATION_TIMEOUT_MS` nor `NOEMA_TRUST_DB_TIMEOUT_MS` the core refuses and names the first; red `ac27c1889`, green `4b0bc968e` |
| A2136 synthetic tenant: a write that needs a confirmation is refused | done | `routeGuardedConfirmations` (the decision path's Confirmations): a `Pending` answer (a request to open, or one to wait on) is `ErrConfirmationRouteNotBuilt`, which Trust ends as UNKNOWN; wired in `decisionConfirmations`; `TestTheDecisionWiringGuardsConfirmationsByTheRoutesSettings` |
| A2137 SHADOW ending | done | `SHADOWED`: `orchestrator/transitions.yaml`, `conversation.go`, `runwrite.go`, `ports.go` (`Decision.Shadow`, `validShadow`), `portadapters/trust/port.go`, `publicstage`, migration `0105_investigation_shadowed_end.sql`; tests `orchestrator/shadow_end_test.go` (ends in SHADOWED not BLOCKED_UNKNOWN; replay; crash at each of the three appends; write path executes nothing; after an UNKNOWN verdict never an end; an invalid mark is `ErrBadPortAnswer`), `investigations/shadowed_test.go` (real DB, wrong tenant), `portadapters/trust/shadow_mark_test.go`, `record/completeness/shadow_test.go` (complete), `test_transitions.py`; red `a64b1d6c7`, green `603987a88` |
| A2137 "the customer gets nothing" | done for what the core sends: no explanation, no handoff, no answer text | the public stage of SHADOWED is `unavailable`, the stage `BLOCKED_UNKNOWN` had; a stage with no text of its own needs a public contract change and the frontend's string (see Flags) |
| A2138 (4) provider tokens: either signature form | done | `edge/session/provider_highs_test.go`, `trust/operator/provider_highs_test.go`, `trust/approval/provider_highs_test.go`, `edge/oidcidp/both_spellings_test.go`; red `0e81a5fad`, green `0e62ceb07` |
| A2138 (4) replay keyed on the token id, never on signature bytes | done | both spellings verify to the same value with the same `jti` (`reflect.DeepEqual` of the operator's and the approval's verified value); `TestTheOperatorTheStoreSpendsCarriesNoSignatureBytes` pins `modes.Operator` to its five members; the store spends `jti` only (0082, 0077; existing tests); the session reference is a hash of kid, sub and iat |
| A2138 (4) agent proposal signatures stay strict | done | `edge/proposalsig` untouched; `TestOnlyTheLowSFormIsAccepted` passes; the agent TOKEN (`VerifyAgent`) also stays strict (see Flags) |
| A2017 key custody wiring | NOT done | needs #1777 (A2131) |

## Existing tests changed (none weakened: each is reversed by a ruling, extended by the one ruled addition, or only given a stand-in)

| Test file | Change | Why |
|---|---|---|
| `orchestrator/portadapters/modesource/sources_test.go` `TestARealTenantHasNoWaiverPathToGoverned` | the waiver record no longer loads (A2134 reverses "a synthetic tenant accepts it"); the rest of the test (real tenant refused without a record, the good record passes, a record for another capability does not load) is kept | A2134 |
| `trust/modes/evidence_test.go`, `decide_test.go`, `modestore/store_test.go` | the record type is `CapabilityEvidenceRecordV2`; `waiverBasis` is `movedBasis` (the same shape without the waiver); the real-tenant waiver test moves to the reader tests (`waiver_refused_test.go`, `evidence_v2_test.go`); "unknown schema version" is "3.0" ("2.0" is the version now) | A2134 step 2 |
| `edge/session/session_test.go`, `trust/operator/verify_test.go`, `trust/approval/token_test.go` | the test that asserted the refusal of the high-S twin of a VALID token now asserts that a changed token is refused under both forms | A2138 (4) |
| `cmd/core/confirmations_principal_form_test.go` | the two route tests use `prn@apr` (outside the one format, passes the edge) instead of `prn:apr` (cannot sign in); one new test | A2135 |
| `cmd/core/approval_packs_test.go`, `compose_full_test.go`, `compose_trust_wiring_test.go`, `main_compose_trust_test.go`, `main_compose_worker_test.go` | `withNoRouteStart`: a stand-in of the A2136 start-up check for compositions whose pools are lazy (as `noStandingStart` is for A1787) | A2136 |
| `orchestrator/machine_test.go` | EVALUATING has 9 exits (the 8 of PERD §28.2 and SHADOWED) | A2137 |
| `orchestrator/publicstage/publicstage_test.go` | the agreed map names SHADOWED | A2137 |
| `orchestrator/test_transitions.py` | one ruled state and one ruled arrow, named exactly; anything else not in the PERD still fails; the terminal states gain SHADOWED | A2137 |
| `record/completeness/shadow_test.go` | one test added | A2137 |
| `tools/contracts/test_ben39_p1d.py`, `test_con10_record_event_v41.py`, `test_g2_record_event_v414.py`, `test_rec18_record_event_versions.py` | the pins that list the additive minors name 4.17 | A2135 |
| `tools/contracts/test_public_api.py` | 21 internal states becomes 22 (SHADOWED) | A2137 |

## The verifier change SR reads (A2138 (4))

`edge/session/session.go` (`checkSigned(token, strictLowS bool)`; `Verify` passes false, `VerifyAgent` true), `trust/operator/verify.go` and `trust/approval/token.go` (`signatureValid`: the `s > N/2` refusal is removed). Nothing else in a verifier changed: the key, `kid`, header members, claims, times and the signature itself are checked as before (a changed claim under either form is refused: `TestAHighSRespellingOfAChangedTokenIsRefused`, `TestAHighSpellingOfAChangedTokenIsRefused`, `TestATamperedOrTruncatedTokenIsRefused`). Three existing tests asserted that a high-S twin of a VALID token is refused; A2138 (4) reverses exactly that, so each now asserts the other half of its old intent (a changed token is refused under both forms) and the new tests assert the accepted twin. `edge/proposalsig` and the agent token path are not relaxed.

## Hostile read (wrong tenant, wrong role, wrong identity, replay, concurrency, crash at each step, clock jump)

- Wrong tenant: the refusal event is written through the refused token's own tenant store only (`tenantRefusals`; an unknown tenant is an error, never another tenant's chain; tenant A's login cannot write tenant B's chain: `TestAPrincipalRefusalOfAnotherTenantIsNeverWritten`); the SHADOWED row cannot be moved by another tenant's login.
- Wrong identity: a token that does not verify records nothing (an unauthenticated caller cannot write to the Record); a colon subject under a forged signature is `nobody` (`TestOnlyAVerifiedColonPrincipalIsRecorded`).
- Replay: a refused session is recorded once until its token expires; two spellings of one token are one session (same `AuthnRef`, same `jti`); a replayed SHADOW case ends the same way.
- Concurrency: 32 concurrent sign-ins of one refused session make one event (`-race`); the once-only mark is taken before the call and released if the Record did not take it.
- Crash at each step: the A2135 event is appended in its own transaction by the real appender (a failed append leaves nothing and the sign-in is refused all the same); the three appends of a SHADOW case: a failure at any leaves the last recorded state and the run again ends in SHADOWED.
- Clock jump: the once-for-each-session memory is cleared by the injected clock, from the token's own expiry (no number of its own); a backwards clock never makes a refusal permanent (an entry past its end is dropped on the next call).
- Wrong role: no role is created or widened.
- Try to break it: (1) a flood of validly signed colon tokens by distinct sessions makes one event for each session: bounded by the identity provider's own issuing, not by this code (flag 4). (2) A principal id such as `a:b` that the identity provider mints is a real person who cannot use Noema: A2135 says exactly this, and the refusal is recorded so an operator can see it. (3) The SHADOWED end is only reached from a decision the port marked, and the mark is checked (`validShadow`): an ALLOW, a CONFIRM, an ESCALATE, a grant beside it or no decision id are `ErrBadPortAnswer`.

## Flags for the Architect

1. **SHADOWED is not in PERD §28.2 or in the docs' state registry.** A2137 asks for it as an additive change owned by IO; the machine reads `transitions.yaml`, which `test_transitions.py` checks against the vendored PERD text, so the test now names exactly one ruled state and one ruled arrow (anything else that is not in the PERD still fails). The docs original of PERD §28.2 and `docs/engineering/state-registry.md` need the state and the arrow; I do not edit `docs`. Until then the contracts README section says so. The public stage of SHADOWED is `unavailable` (what `BLOCKED_UNKNOWN` showed): "the customer gets nothing" is true of what the core SENDS (no explanation, no handoff, no answer text), but the overlay shows its `unavailable` string if it reads the stage. A quieter stage is a change of the public contract `investigation-response.v1` and a frontend string: needs a ruling.
2. **The agent TOKEN stays strict low-S, not only the agent's proposal signature.** The ruling says "agent proposal signatures stay strict". The agent token is issued by the identity provider too, but its exact bytes are hashed into the proposal signature (`token_sha256`, `edge/proposalsig`), and a token with two spellings would be two bearer strings under one signature. I kept it strict (the safer reading); relaxing it is a one-line change if the Architect wants it.
3. **`CheckGoverned` no longer sees a waiver.** With the field gone from the version-2 type there is nothing for the check to look at; the refusal is at the reader (the only way a record reaches the check, `modesource.LoadEvidence`, which stops the core from starting). A caller that built a record struct by hand cannot set a waiver on the version-2 type.
4. **The colon refusal is recorded once for each session, and a Record write per distinct refused session is possible.** Bounded by the identity provider's issuing and the token's expiry; no rate limit is invented here (AGENT-16). If the Architect wants a per-principal bound it needs a number.
5. **A2136 reads the class with the route's bound, or the Trust database bound if that is unset, or refuses.** A synthetic-only deployment that leaves `NOEMA_CONFIRMATION_TIMEOUT_MS` unset, and also has no `NOEMA_TRUST_DB_TIMEOUT_MS`, no longer starts with Trust's logins. Every composition test whose pools are lazy uses a stand-in (`withNoRouteStart`), as `noStandingStart` does for A1787.
6. **Operator tokens and the console's own sign-in are not wrapped** (Done/not done table).
7. Two existing tests of the confirmation route that reached it with a colon principal now use an id the edge lets through (`@`), because a colon principal can no longer sign in; a new test shows it never reaches the route.

## Red-first evidence

| Red | SHA | Green | First failing line observed (re-run at the SHA, post-hoc) |
|---|---|---|---|
| A2134 any waiver value refused | `0fa45c059` | `0a58f44a2` | `waiver_refused_test.go:37: a well-formed decision id: want ErrWaiverField, got <nil>` |
| A2134 v2 contract | `a6b2dd205` | `42e59c8e9` | `FileNotFoundError: ... capability-evidence-record.v2/synthetic_committed.json` (6 errors) |
| A2134 v2 reader | `a349fdf55` | `42e59c8e9` | does not build: `undefined: contracts.CapabilityEvidenceRecordV2SchemaVersion20` |
| A2138 (4) | `0e81a5fad` | `0e62ceb07` | `the high-S twin of a provider token was refused: session: invalid token: signature` (and the same for operator and approval) |
| A2135 colon | `d2ca2ee37` | `ddaa53d9b` | does not build (`undefined: principalid.Check`, `session.PrincipalFormError`, ...); contract test: 3 failures and 1 error (kind absent) |
| A2135 approval | `4300bc91d` | `231569e4e` | `colon_test.go:22: "apr:1": {... SubjectID:apr:1 ...} <nil>` (it verified) |
| A2136 | `ac27c1889` | `4b0bc968e` | does not build (`undefined: requireRouteForRealTenants`). **Defect of the red commit:** it also declared `fakeConfirmations`, which `wire_trust_test.go` already declares, so it did not build for a second reason; the green commit renames it. |
| A2137 | `a64b1d6c7` | `603987a88` | `states [INTERPRETING EVALUATING BLOCKED_UNKNOWN] ... want [... SHADOWED]`; `EVALUATING to SHADOWED is not an arrow`; `violates check constraint "investigation_state_check"` |

The red re-runs at their SHAs are posted as a comment on the PR.

## Hand mutants (each applied by one edit with a script, the named tests run, then reverted; the edit is in the table so IO can re-run it by hand)

| ID | File | Edit | Killed by | Result |
|---|---|---|---|---|
| W1 | `trust/modes/evidence.go` | `hasWaiverValue` returns false | `TestTheReaderRefusesAnyValueOfTheWaiverField` | killed |
| W2 | same | only a string value counts | same | killed |
| W3 | same | an unknown schema version is decoded as version 2 | none | equivalent: the generated decoder refuses a `schema_version` outside its enum |
| W4 | `modesource/evidence.go` | the loader drops `ErrWaiverField` from its error | `TestARecordDirectoryWithAnyWaiverValueDoesNotLoad` | killed |
| W5 | `trust/modes/evidence.go` | the check ignores the schema version | `TestEveryShortfallOfARecordIsRefused` | killed |
| S1 | `edge/session/session.go` | `Verify` strict | `TestBothSpellingsOfAProviderTokenAreTheSameSession` | killed |
| S2 | `edge/session/agent.go` | `VerifyAgent` relaxed | `TestAnAgentTokenStaysStrictLowS` | killed |
| S3 | same | a high-S signature is accepted without verifying | `TestAHighSRespellingOfAChangedTokenIsRefused` | killed |
| S4, S5 | `trust/operator/verify.go`, `trust/approval/token.go` | the low-S refusal restored | the two `...Spellings...` tests | killed |
| S6 | `trust/operator/verify.go` | the signature check returns true | `TestAHighSTwinOfAnAlteredOperatorTokenIsStillRefused` | killed |
| C1 | `edge/session/session.go` | the verifier does not refuse a colon subject | `TestAColonPrincipalCannotSignIn` | killed |
| C2 | `edge/session/authenticator.go` | `ValidatePrincipal` does not refuse a colon | `TestAColonPrincipalCannotAct` | killed |
| C3 | `edge/session/principalform.go` | no once-for-each-session memory | `TestTheRefusalOfAColonPrincipalIsRecordedOncePerSession`, `TestConcurrentRefusalsOfOneSessionAreOneEvent` | killed |
| C4 | same | a refused record stays marked as recorded | `TestAHostileAuthenticatorAndAFailingSinkNeverLetAColonPrincipalIn` | killed (first SURVIVED: the retry was untested; test added) |
| C5 | same | the digest is the id | same | killed (first SURVIVED: digest unasserted on that path; added) |
| C6 | `edge/oidcidp/verify.go` | the reason is always "form" | `TestAColonSubjectIsRefusedWithTheTypedReason` | killed |
| C7 | `trustpg2/principal_refused.go` | the payload carries a principal id | `TestAPrincipalRefusalIsRecordedInTheTenantsChain` | killed |
| C8 | `cmd/core/compose_principal_refusals.go` | any tenant's store | `TestTheRefusalIsWrittenThroughTheRefusedTenantsStoreOnly` | killed |
| C9 | `record/chain/types.go` | the chain lacks the kind | `TestTheKindAndReasonSetsOfVersion4AreTheSchemas` | killed |
| C10 | `trust/approval/token.go` | no colon check | `TestAnApprovalTokenForAColonSubjectIsRefused` | killed |
| C11 | `edge/edge.go` | the wrapper is not applied | `TestAColonPrincipalIsRefusedAtTheEdgeAndRecorded` | killed |
| R1, R2 | `cmd/core/confirmation_route_required.go` | a real tenant, or a doubt, passes | `TestARealTenantNeedsTheConfirmationRoute` | killed |
| R3 | same | no bound set returns nil | `TestWithNoBoundTheRouteIsRequiredAndTheSettingIsNamed` | killed |
| R4 | `cmd/core/compose_confirmations.go` | the check is not asked when the route is not built | `TestARouteThatIsNotBuiltIsAskedAboutAtStartAndItsRefusalStopsTheCore` | killed |
| R5, R6 | `confirmation_route_required.go` | the guard lets a Pending answer through; the guard ignores `routeBuildable` | `TestWithoutTheRouteAWriteThatNeedsAConfirmationIsRefused` | killed |
| R7 | `wire_decisions_confirmations.go` | `routeBuildable: true` | `TestTheDecisionWiringGuardsConfirmationsByTheRoutesSettings` | killed (first SURVIVED: no wiring test; added) |
| H1 | `orchestrator/conversation.go` | no shadow branch (the case ends BLOCKED_UNKNOWN: the unknown-outcome mutant) | `TestAShadowCaseEndsInShadowedAndNotInAnUnknownOutcome` | killed |
| H2 | same | the shadow branch ends in BLOCKED_UNKNOWN | same | killed |
| H3 | `orchestrator/ports.go` | `validShadow` always true | `TestAShadowMarkOnADecisionThatActsIsRefused` | killed |
| H4 | `orchestrator/runwrite.go` | shadow ends a hold after an UNKNOWN verdict | `TestAShadowMarkAfterAnUnknownVerdictIsNeverAnEnd` | killed |
| H5, H6 | `transitions.yaml` | a second way in; a way out | `TestTheTableHasTheShadowEndAndNothingLeavesIt` | killed |
| H7 | `portadapters/trust/port.go` | the mark is not set | `TestAShadowDecisionCarriesTheMarkAndAnOrdinaryOneNever` | killed |
| H8 | `publicstage/publicstage.go` | SHADOWED has no stage | `TestEveryInternalStateHasAPublicStage` | killed |
| H9 | `migrations/0236` | SHADOWED not in the check | `TestAnInvestigationEndsInShadowedAndTheRecordSaysSo` | not applied as a mutant: the red at `a64b1d6c7` (no migration yet) showed `violates check constraint "investigation_state_check"`, which is the same defect |

## What was run (Go 1.24.13 first on PATH; the sandbox pgsodium shim applied locally and never staged)

- `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./...` in `services/core` (the shim applied locally) at the head before the last comment-only commit: 16 failing tests in 6 packages (`cmd/policypublish`, `execution/e2e`, `platform/db`, `record/chain`, `record/keyannounce`, `trust/policystore`). The same 6 packages on the base `7b4e629c0` (#1797) with the same shim fail the same 16 tests: the sorted lists are IDENTICAL (`TestAForgedEventIsRefusedBySignatureCheck`, `TestTheDatabaseRefusesAnEventSignedAsAnotherVersion`, ...: they need the real `pgsodium` extension, which CI has).
- After the branch was rewritten once (a literal `ses_` reference in three tests read as a key by gitleaks; unpublished, only those three lines differ: `git diff backup-before-rewrite-2c HEAD` was 3 lines) and the last commits: `go test -race -count=1` over `./trust/... ./edge/... ./orchestrator/... ./record/completeness/... ./platform/principalid/... ./cmd/core/... ./internal/contracts/... ./cmd/modeinit/... ./cmd/ops/...`: 69 packages ok, one failure, `trust/policystore` `TestEveryErrorOfPublishHasAFixedPublicTextAndKeepsItsCause`, which is in the base's 16.
- Contracts: `python3 tools/contracts/validate.py` ok; 993 contract tests ok; `python3 -I tools/codegen/generate.py --check` ok; `python3 -I -m unittest discover -s tools/codegen` ok; `python3 -I -m unittest discover -s services/core/orchestrator -p 'test_*.py'` ok; `python3 tools/lint/run.py` ok.
- `gofmt -l .` empty; `go vet ./...` ok; `go build ./...` ok; golint `[]`; `python3 tools/ci/neutrality_guard.py` exit 0 (it failed first on the word "customer" in three new comments: reworded); `python3 tools/ci/core_frozen_diff.py scope --base origin/feat/TRU-RELEASE-2b-decision-members-oidc`: scope ok (115 files); `check_no_rapid_files` ok; gitleaks over the range: no leaks (it found 3 first: `AuthnRef: "ses_..."` literals in three tests; fixed in every commit, see above); `check_pr_trace` ok.
- Not run here: a Docker-based job (none is available), the model service's own tests (the generated Python is checked by `generate.py --check` only), the CI bench jobs.

## Adversarial QA checklist
- Hand mutants: table above. Boundary and fault cases: empty, huge (`principalid` 64 and 65 characters), concurrent (32 sign-ins), replayed (same session, same token in two spellings), a crash at each append, wrong tenant, wrong identity (forged signature, unverified token), clock jump (the memory clears by the clock). Try to break it: above.
- `git diff --stat` inside the allowlist (core and contracts only), gitleaks, `check_pr_trace`, golint, neutrality, core-frozen scope: see the PR body.

## Index rows to add (for the IO; the shared indexes are not edited here)
- `docs/architecture.md`: `platform/principalid` (A2135: `Check`, `Digest`); `edge/session` `principalform.go` (A2135); `trustpg2` `principal_refused.go`; `cmd/core` `confirmation_route_required.go`, `compose_principal_refusals.go`; `orchestrator` state `SHADOWED` (A2137).
- `services/core/platform/README.md`: `principalid`: `Check`, `Digest`, `ErrColon`, `ErrForm`.
- `services/core/migrations/README.md` (edited here): the 0236 row.

## Pre-work for the next agent
- Exact next step: after #1797 merges, retarget this PR to `main`, renumber migration 0105 and take the record-event minor after any that landed meanwhile (A2008), re-run `generate.py --write` and `shape_refusals.py --write`.
- Docs (not editable here): PERD §28.2 and `docs/engineering/state-registry.md` need `SHADOWED`; a decision for the public stage of a SHADOW case.
- Console: the sign-in of `cmd/console` must use `edge.Protected` with `Options.Refusals` or wrap its Authenticator in `session.WithPrincipalRefusals` (A2135).
- Do not touch: other agents' branches.

# Session 2026-12-28 · TRU-RELEASE-2c · merge of #1797's head (944f9fcb5, with main a18216d30)

## Session summary
- What changed: merged `feat/TRU-RELEASE-2b-decision-members-oidc` (944f9fcb5) into this branch. Under the first-to-merge rule (Architect, Interim) everything main and #1797 define was taken from them: the record-event minor 4.14 definitions (main) and DecisionMadePayload at minor 4.15 (#1797). Kept from this branch: minor 4.17 (SecurityKind PRINCIPAL_REFUSED; still the next free minor, so no renumber), `capability-evidence-record.v2` (founder_waiver removed), the SHADOWED state with `Decision.Shadow` and `validShadow` (orchestrator/ports.go now carries both main's ReasonCodes, WaitUntil, Contradicted and this branch's Shadow), the colon refusal in `trust/approval/token.go` kept next to main's `jtiForm` check, hasWaiverValue next to CheckDeclaring in `trust/modes/evidence.go`. Tests adapted to the merged API (the evidence tests use the v2 record with Declaring, HandoffDeclared, HandoffDestination; `AssistedOpen: true` in the modesource store test).
- Migrations: this branch's `0105_investigation_shadowed_end.sql` keeps its number (no file of main or another branch holds 0105; `Migrate` accepts the gap). No other migration changed.
- Tests run: 1070 contract tests; codegen, shape-refusal checks; go vet ./...; with the pgsodium shim (not committed) trust/modes (and modestore), trust/approval, orchestrator, trust/recorder, trust/intake, internal/contracts, record/reconstruct, edge/..., modesource. gitleaks clean.
- Open: the neutrality guard reports `contracts/schemas/capability-evidence-record.v2.json: workflow_term:case 4 > baseline 0` (the member `independent_case_count`, restated from the published v1, which holds the same 4 under its baseline). The exemption of PR #1954 covers a non-test Go or Python file only, not a contract file, so this is a decision for the Architect, not mine.

# Session 2026-12-28 12:20 WAT · TRU-RELEASE-2c (IO: the findings of EL, SR, SR2 and the merge of #1797's new head)

## Session summary
- What changed: merged #1797's pushed head `195908aad` (which holds main `c80375ec6`, the G2 wave) into #1839. Main now holds record-event minor 4.15 and #1797's `DecisionMadePayload` is 4.16, so this branch's `PRINCIPAL_REFUSED` (A2135) moved from 4.16 to **4.17** everywhere (the three schemas by a JSON-level re-application of this branch's two changes on #1797's files: the new SecurityKind value and the description sentence; the versions table, `drift.py`, the pins, the README notes, the test names, `record/chain/minor_417_test.go`, the generated Go and Python by the generators). The migration is renumbered from the placeholder 0105 to **0236** (above main's 0227, the anchors group's 0228 and 0229 and the console's 0230 to 0235; A2304); `Migrate` accepts the order.
- Findings fixed (EL, SR, SR2 on #1839):
  - EL P2 1 (the high-S twin): `TestTheHighSTwinOfASpentOperatorTokenIsRefusedAsAReplay` (`trust/modes/modestore/token_twin_test.go`, the real operator verifier and the real store on a real database: both spellings give the one once-only id; the second is refused with `CodeTokenReplayed` and writes no version and no event) and `TestTheHighSTwinOfASpentApprovalTokenOnAnotherRequestIsRefusedAsAReplay` (`orchestrator/portadapters/trustpg2/approval_twin_test.go`, the real approval verifier and the real store: `ErrApprovalReplayed`, one answer). Both pass on the unchanged code (the behaviour held; the tests pin it). Hand mutants: refusing the high-S spelling in `trust/operator` or in `trust/approval` fails the matching test at the verify step (killed). A mutant that keys the single-use check on the signature bytes would have to change the database function and the unique index; the existing tests on those (`TestAnAcceptedChangeSpendsTheTokenAndAReplayIsRefused`, `TestAnApprovalTokensOnceOnlyIDApprovesOneRequest`) are the other half of the pin.
  - EL P2 2 (the refusal sink): `TestTheComposedCoreHasARefusalSinkWhereTheConfirmationRouteIsBuilt` (`cmd/core/compose_principal_refusals_test.go`) builds the core on the healthy path (every Trust adapter built, the confirmation route standing) and requires `principalRefusalSink` to be non-nil. Mutant: the sink function returns nil: killed.
  - EL P2 3 (SHADOWED is not in PERD §28.2): the PERD change request is owed and is the Steward's to track (a new PERD version and a CR); nothing is built here.
  - SR (the conflict in `modestore/store_test.go` with the base, and the `0105` collision with #1835's placeholder): resolved by the merges; the migration is 0236 and no open branch claims it.
- Open points, not mine: the neutrality guard counts `workflow_term:case 4` in `capability-evidence-record.v2.json` (the contract restates `independent_case_count` of the published v1; A2134 makes v2 "v1 with one change", so the member cannot be renamed). It waits for the Architect's ruling on extending PR #1954's exemption (`exempt_restated_members`) to a new major of a published contract; I did not build it. A2135, A2137 and A2138 are Interim and not committed (AGENTS 2.3).
- Tests run (shim, never committed): `trust/approval`, `trust/operator`, `edge/...`, `orchestrator`, `orchestrator/investigations`, `orchestrator/publicstage`, `orchestrator/portadapters/{modesource,trust,trustpg2 (the new test)}`, `platform/principalid`, `internal/contracts`, `record/chain` (the minor and kind tests), the PLT-11 guards of `platform/db` (all pass; `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled` fails only under the shim, as on main), 1088 contract tests, `generate.py --check`, `shape_refusals.py --check`, `validate.py`, gitleaks. The whole of `cmd/core` and `record/chain` are CI's.

## Pre-work for the next agent
- Exact next step: #1841 merges this head; SR re-reads (identity paths, A1224).
- Do not touch: the 4.14 to 4.16 definitions (main's and #1797's).

## Session 2026-12-28 · TRU-RELEASE-2c · the count member renamed (A2309; the Architect's ruling of 28 Dec 2026, Interim)

- Closed the open neutrality point above: `capability-evidence-record.v2` names the count `independent_scenario_count` (v1 keeps `independent_case_count`, unchanged byte for byte) and its descriptions use "scenarios". No guard exemption was needed, and #1954 is not waited on.
- Red `88f7bdfa4` (tests and fixtures only), green is the next commit. Red evidence (not observed in CI: queue): `tools/contracts/test_tru_release2c_scenario_member.py` `test_both_blocks_of_version_two_name_the_scenario_count` (first assertion: v2 properties lack `independent_scenario_count`); Go `evidence_test.go:26:67: unknown field IndependentScenarioCount`.
- Readers moved (grep over the tree for `independent_case_count` / `IndependentCaseCount`): `trust/modes/evidence.go` (`CheckGoverned`; v1 to v2 carry-over now field by field, since the structs differ), `evidence_test.go`, `evidence_v2_test.go`, `modestore/store_test.go`, the v2 valid/invalid fixtures, generated v2 Go/Python. Left on the old name on purpose: v1 schema, v1 generated types, v1 documents in `modesource/sources_test.go` and `waiver_refused_test.go`.
- `test_version_two_is_version_one_without_the_member` was adapted, not weakened: it normalises exactly the count member name and member descriptions, then compares the rest.

# Session 2026-12-28 · TRU-RELEASE-2c · folded
- [#1839](https://github.com/Noemai-org/noema/pull/1839) (head `3afeebac0`) was merged, with a merge commit and no rebase, into [#1797](https://github.com/Noemai-org/noema/pull/1797)'s branch `feat/TRU-RELEASE-2b-decision-members-oidc` on the Founder's order of 28 Dec 2026 (Release bundle). Further work on this task goes on that branch. Its checks and attack notes are in the 28 Dec section of `status/TRU-RELEASE-2b.md`.
