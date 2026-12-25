# Status · TRU-23 · the approval invariants

Updated 2026-12-22. Task TRU-23 (Tier 1). REQ-TRU-017, REQ-TRU-009, REQ-AUD-001; SoT §39 and §43.2a (v1.18, Interim), INV-03, INV-12, INV-17, INV-25, AGENT-16.
STACKED ON noema#1610 (`feat/TRU-15-approval-wiring`, itself stacked on #1556). #1583 (BEN-39 P8) is NOT merged in: its base chain is the whole BEN-39 stack; its parts are cited below.

# Session 2026-12-22 · TRU-23

## Session summary
- What changed: see the table "What this PR does". No threshold, TTL, budget or contract changes. No migration. No new dependency.
- Why: the Founder's approval invariants (a) to (d).
- Risks, and how they are contained: `Request.AlsoInitiatedBy` and the two `Standing` ports are optional; with none composed behaviour is as before (named under "Not done"). `eligible` is stricter for ROLE requests (a requester holding the role was eligible before; two older oracles that encoded that were corrected, not weakened).
- Tests added: ~40 across `trust/confirm`, `trust/intake`, `trust/recorder`, `orchestrator/portadapters/trust`, `.../trustpg2`, `cmd/core` (REQ-TRU-017, REQ-TRU-009; INV-12, INV-17, INV-25).
- Regression cases: the red tests are the regression cases.
- Debt entries: none written (not my file); proposed in "Not done".
- Conflicts raised: none (the safer reading was applied where a source is silent, listed below).

## Audit (AGENTS §3a). `main` plus #1610/#1556 before this PR, #1583 for the agent rule
| Invariant | Enforced where (before this PR) | Test before | Gap |
|---|---|---|---|
| (a) no initiator approves own action: MAKER_CHECKER | `trust/confirm/confirm.go` `eligible` (requester != approver); `evidence.go` `CheckEvidence` | `maker_checker_role_test.go` | the delegation chain was not read |
| (a) ROLE:<role> | `eligible`: `holds(roles, role)` only | the old cross-product oracle *expected* the requester to be eligible | **GAP (TRU-21 finding 3)**: requester holding the role approved their own request, in `Resolve` (route and fresh evaluation) |
| (a) agent SELF-confirm | not on base. #1583 `trust/confirm/actor.go` (`ResolveFor`, `CheckEvidenceFor`) refuses SELF/ROLE for an agent requester | #1583 `actor_test.go` | not built here (needs the requester kind, which #1583 wires from `AdmittedIntent.Agent`); my change is compatible: `ResolveFor` calls `Resolve` |
| (a) store second line | none (store "does not re-check eligibility") | none | added |
| (b) approver authority re-verified at submission | the session token is verified per request (`edge/session`), no revocation list, no standing check | none | **GAP**: no port, no check |
| (c) duplicate/concurrent approvals | `trustpg2` `Answer` unique `(tenant, request)` first-answer-wins; migration 0028 `confirmation_spend` unique per confirmation event and per decision; 0075 unique token jti | `TestTwoConcurrentAnswersStoreOne`, `TestTwoApproversAnsweringAtOnceStoreTheFirstOnly`, `TestTwoDecisionsRacingForOneConfirmationLeaveExactlyOneAllow` | met by construction; added 12-way and 8-way real-parallel cases and the route over the real store |
| (d) re-read state, policy, mode, kill switch after approval | the fresh evaluation reruns T1..T15; T3 `trust/intake/gates.go` (kill switch) precedes T13; mode re-evaluation is TRU-21 (#1622, not merged) | none for "approved then kill switch" | pinned (test only) |
| (d) approver and initiator revocation before the grant | none | none | **GAP**: added (`ConfirmationPath.standing`) |
| (d) grant bound to the approved action hash and state precondition | `Status` rebuilds the binding with the fresh evidence hash, policy version and plan hash; DB trigger `confirmation_spend_requires_confirmation` (0028) compares the eight(nine) values | `TestStatusBindingChanged...`, `TestAConfirmationThatDoesNotExistIs...` | met; added the three fresh-side cases next to the standing check |
| (d) why a refusal happened, in the Record | `CONFIRMATION_REFUSED` hard-coded `CONFIRMATION_BINDING_MISMATCH` | one reason test | **GAP**: a revoked approver would have been recorded as a binding mismatch; `RefusalReason` added (closed set of two contract error codes) |

Overlap (AGENTS §3b): open PRs touching my non-test paths: #1589 (`cmd/core/confirmations_route.go`, `compose_confirmations.go`, `portadapters/trust/confirmations.go`: the requester kind and STEP_UP) and #1583 (README of `trust/confirm`). Hunks are separate lines; whichever merges second resolves a small textual conflict. Not edited: any other branch.

## What this PR does
1. `trust/confirm`: `initiators.go` (`isInitiator`, `mayApprove`), `Request.AlsoInitiatedBy`, `eligible` and `CheckEvidence` use it for MAKER_CHECKER and ROLE (a). `standing.go` (`StandingSource`, `CheckStanding`, fail closed, deadline required, `ErrStandingUnavailable` told apart) (b, d). `refusal.go` (two reasons, compared with the contract).
2. `trustpg2.Requests.Answer`: `ErrSelfApproval` for a non-SELF request answered by its requester, in the answer's own transaction (a). `cmd/core` maps it to 403 APPROVER_NOT_ELIGIBLE.
3. `cmd/core` route: optional `Standing`; asked after eligibility and evidence, before the store, for every answer including a replay; revoked or unknown: the one 403; source down: 503 (b).
4. `ConfirmationPath.Status`: optional `Standing`; for a confirmation that would be Given, shows the approver and the initiator in force; revoked: `Refused` with `RefusalReason` APPROVER_NOT_ELIGIBLE; source down: error (UNKNOWN) (d).
5. `intake` (`RefusalReason`, validated), trustport Recorder adapter and `trust/recorder` (`Request.RefusalReason`, payload `refusal_reason`, empty = old value byte for byte).

## Red then green (each red is its own commit; local reds only, "red not observed in CI: queue")
| Piece | Red | Green |
|---|---|---|
| (a) pure layer | `9d0fc92be` (8 tests fail: Resolve let the ROLE requester approve; standing a stub) | `770a559e1` |
| (a) store | `ad2a17596` (a non-SELF request answered by its requester is stored) | `276436030` |
| (b) route | `4179fd009` (ACCEPT by a revoked approver is 202 and recorded; also `ErrStandingUnavailable` stub) | `c10e8ee32` |
| (d) grant stage and Record reason | `88ef9bfa2` (Given for a revoked approver; reason dropped) | `6427ec188` |
| store refusal mapping | `96d8341bb` (503) | `187e9b5cb` |

## Adversarial QA (what I ran)
- Hand mutants, each killed (script kept in the session scratchpad): M1a self-approval check removed from MAKER_CHECKER and ROLE (9 tests); M1b the old ROLE behaviour (6); M1c delegation chain ignored (2); M1d `CheckEvidence` requester-only (1); M1e store self-approval removed (2); M2a route standing removed (5); M2b route standing never consulted (5); M2c grant-stage standing removed (4); M2d grant stage asks the approver only (2); M2e anything but REVOKED passes (1); M2f source failure passes (2); M2g reason dropped before the Record (1); M2h writer always writes the mismatch (1); M3 second approval accepted (first-answer check removed; 4); M4 evidence hash not bound (4); M4b plan not bound (2); M5 kill switch T3 neutered (4, including the new pin); M6 `confirmation_spend_event_key` unique removed in migration 0028 (2, existing tests).
- Boundary and fault cases: empty or missing requester, empty principal, empty tenant, no source, odd value (`active`), a source that fails, a cancelled context, no deadline, 12 parallel identical accepts, 8 parallel different approvers with the requester among them, 10 parallel callers at the route over the real database and a real tenant login, accept racing decline (5 rounds), Record refusing the append (nothing stored), crash between approval and continuation (approval stored, no decision/grant/resolution/spend; the retry stores nothing and restarts the continuation), approver revoked between request and submission and between approval and grant, initiator revoked between approval and grant, a principal behind the requester (delegation chain), same person as agent and person.
- Try to break: an approver who is revoked cannot replay an old ACCEPT into a new continuation (route asks every time); an unknown principal is not "in force"; a source outage never reads as approval; the cause of a refusal is never sent or logged (fixed text, one log line); standing is not asked for answers that fail eligibility (no oracle on who is revoked).
- `git diff --stat origin/feat/TRU-15-approval-wiring..HEAD`: only `services/core/{trust,orchestrator/portadapters,cmd/core}`, module READMEs and this file. The pgsodium shim is not committed.

## Index rows to add (IO)
- `services/core/trust/README.md` or `docs/architecture.md`: `trust/confirm` · `initiators.go`, `standing.go`, `refusal.go` · REQ-TRU-017 (a), (b), (d) · SoT §39, §43.2a.
- `services/core/platform/README.md`: nothing.

## Not done, and why
- **No production `StandingSource`.** Nothing in the repository records an approver's or an agent key's revocation for a human principal (sessions are stateless tokens; the agent key list is BEN-39 P4, #1584, not merged). I built the port, both enforcement points and the Record reason; a composed source needs a data source and a writer (the identity provider's revocation feed or an operator action) and perhaps a migration: a decision, not a guess (AGENT-02). Proposed default: the source reads the agent key list for agents and the IdP's revocation record for people; evidence that would invalidate it: the IdP cannot give a revocation read inside the approval latency budget. Until composed, `Standing` nil means "not asked", which is **fail open for this check only**: the route and `ConfirmationPath` behave as before. Needs an [OPEN] entry in docs (I may not edit docs).
- **Nothing fills `AlsoInitiatedBy`.** `delegation_ref` is an opaque id and `confirmation_request` stores no chain. The check and tests exist; the adapter must supply the chain once a store holds it.
- **Agent SELF-confirm** is #1583's. Merge order: #1583 stack first or after, either works.
- Refusals at submission (self, revoked) are logged, not written to the Record (as A341 built: "a refused reply is not recorded"; an unbounded SECURITY_EVENT per refusal would let any approver session flood the Record). Refusals at the grant stage ARE recorded (CONFIRMATION_REFUSED with the reason). Question for the Founder.
- A duplicate identical ACCEPT (202) calls `Continue` again: deliberate, it is how a crashed continuation restarts; the single spend (0028) makes a second grant impossible (M6).
- Mode change between approval and grant: TRU-21 (#1622). OD-19 (approver window): not built. Confirmation TTL unchanged.
- CI: not read yet (see PR).
- Wide `go test ./...` here (with the shim): 171 packages; failing: `cmd/policypublish`, `execution/e2e`, `platform/db`, `record/chain`, `record/keyannounce`, `trust/policystore`, all tests of forged signatures or the extension trigger, in packages this PR does not touch; I did not run the base for comparison.

## Pre-work for the next agent
- Exact next step: the composition (a `StandingSource`, `AlsoInitiatedBy` from the delegation store), after the [OPEN] entry is decided.
- Files to read first: `trust/confirm/standing.go`, `cmd/core/confirmations_route.go`, `orchestrator/portadapters/trust/confirmations_standing.go`.
- Do not touch: the branches of #1610, #1556, #1583, #1589.

## IO QA re-run (A1794), 2026-12-23
Independent re-run by an IO QA subagent at head `4a335df07c167f54eb00be60d3436a4b46aa2ca1`. `GOTOOLCHAIN=go1.24.13 go version` prints `go version go1.24.13 linux/amd64`; the Go 1.24.13 `gofmt` was first on PATH. The status file names the mutants by phrase only, so the edit column is the edit I made to match each phrase. Each mutant was one exact-string replacement (asserted to occur the stated number of times), run with `go test -race -count=1` over the named tests, then reverted with `git checkout -- <file>`. The sandbox pgsodium shim was applied for the DB tests and never committed. The 18 groups in the author's list (M1a to M1e, M2a to M2h, M3, M4, M4b, M5, M6) are all run: 18 KILLED, 0 SURVIVED.

| # | Mutant | Exact edit | Killing test, first failing line observed | Result |
|---|---|---|---|---|
| M1a | self-approval check removed from MAKER_CHECKER and ROLE | `trust/confirm/confirm.go`: both `mayApprove(req, ev.ApproverID) && holds(` become `true && holds(` | `TestARequesterWhoHoldsTheRolesCannotApproveTheirOwnRoleRequest` approval_invariants_test.go:26 `the requester answered their own ROLE request: PROCEED_TO_FRESH_EVALUATION, want APPROVER_NOT_ELIGIBLE` | KILLED |
| M1b | the old ROLE behaviour | `confirm.go`: the ROLE branch `return mayApprove(...) && holds(...TrimPrefix(` becomes `return holds(...TrimPrefix(` | same test, same line 26 (and `TestTheInitiatorCannotDeclineTheirOwnRoleOrMakerCheckerRequestEither` :39) | KILLED |
| M1c | delegation chain ignored | `trust/confirm/initiators.go`: `range req.AlsoInitiatedBy` becomes `range []string(nil)` | `TestAPersonBehindAnAgentCannotApproveWhatTheAgentProposed` approval_invariants_test.go:72; `TestEvidenceOfAPrincipalBehindTheRequesterIsASelfApproval` :86 | KILLED |
| M1d | `CheckEvidence` requester-only | `trust/confirm/evidence.go`: `} else if !mayApprove(req, exp.ApproverID) {` becomes the old `req.RequesterID == "" \|\| exp.ApproverID == req.RequesterID` | `TestEvidenceOfAPrincipalBehindTheRequesterIsASelfApproval` approval_invariants_test.go:86 `MAKER_CHECKER: err = <nil>, want ErrEvidenceSelf` | KILLED |
| M1e | store self-approval removed | `orchestrator/portadapters/trustpg2/requests.go`: the `if requirement != "SELF" && (...) {` guard prefixed `false &&` | `TestTheRequesterCannotAnswerTheirOwnNonSelfRequestAndNothingIsRecorded` approval_invariants_test.go:40 `err = <nil>, want ErrSelfApproval`; `TestManyApproversAtOnceStoreOneAnswerAndTheRequesterNeverWins` :100 `self 0` | KILLED |
| M2a | route standing removed | `cmd/core/confirmations_route.go`: `if serr := c.checkStanding(ctx, p.Tenant, p.ID); serr != nil {` becomes `if serr := error(nil); serr != nil {` | `TestAnApproverRevokedWhileTheRequestWaitedIsRefused` confirmations_standing_test.go:116 `ACCEPT by a revoked approver: 202`; `TestARevokedApproverIsRefusedOverTheRealStore...` confirmations_concurrency_test.go:209 | KILLED |
| M2b | route standing never consulted | `confirmations_route.go`: in `checkStanding`, `if c.Standing == nil {` becomes `if true {` | same two tests, same lines | KILLED |
| M2c | grant-stage standing removed | `orchestrator/portadapters/trust/confirmations.go`: the `c.standing(...)` condition becomes `false, error(nil)` | `TestAGivenConfirmationNeedsTheApproverAndTheInitiatorInForce` confirmations_standing_test.go:63 `asked [], want the approver and the initiating principal`; `TestAnApproverOrInitiatorRevokedBetweenApprovalAndGrantMeansNoGrant` :80 | KILLED |
| M2d | grant stage asks the approver only | `confirmations_standing.go`: `if req.RequesterID != approverID {` becomes `if false {` | `TestAGivenConfirmationNeedsTheApproverAndTheInitiatorInForce` :63 `asked [ten_1/prn_2]`; `...RevokedBetweenApprovalAndGrant...` :80 `the initiator is not known` | KILLED |
| M2e | anything but REVOKED passes | `trust/confirm/standing.go`: `if s != StandingActive {` becomes `if s == StandingRevoked {` | `TestStandingIsInForceOnlyWhenEveryPrincipalIsActive` approval_invariants_test.go:153 `unknown principal: err = <nil>, want ErrStanding` | KILLED |
| M2f | source failure passes | `standing.go`: the `return fmt.Errorf("%w: %w", ErrStanding, ErrStandingUnavailable)` becomes `_ = fmt.Sprint(); continue` | `TestStandingIsInForceOnlyWhenEveryPrincipalIsActive` :153 `the source failed: err = <nil>`; `TestAFailedSourceIsUnavailableAndARevokedPrincipalIsNot` :176 | KILLED |
| M2g | reason dropped before the Record | `trust/intake/gates_t13_t15.go`: `, RefusalReason: c.RefusalReason})` removed from the recorded request | `TestARefusedAnswerCarriesItsReasonToTheRecord` refusal_reason_test.go:23 `reason "CONFIRMATION_BINDING_MISMATCH": recorded {...}` | KILLED |
| M2h | writer always writes the mismatch | `trust/recorder/recorder.go`: `"refusal_reason": refusalReason(r.RefusalReason)` becomes `confirm.RefusalBindingMismatch` | `TestTheRefusalEventNamesTheReasonItWasRefusedFor` refusal_reason_test.go:52 `reason "APPROVER_NOT_ELIGIBLE": SECURITY_EVENT events ...` | KILLED |
| M3 | second approval accepted | `trustpg2/requests.go`: `if approver != a.ApproverID \|\| response != string(a.Response) {` becomes `if false {` | `TestManyApproversAtOnceStoreOneAnswerAndTheRequesterNeverWins` :100 `won 7, conflicts 0`; `TestAnAcceptAndADeclineAtOnceStoreExactlyOne` :153 `want exactly one winner` | KILLED |
| M4 | evidence hash not bound | `confirm.go`: `{"evidence_set_hash", in.EvidenceSetHash}` becomes `{"evidence_set_hash", "x"}` | `TestBindingHashGolden` confirm_test.go:21; `TestOnlyAFullMatchProceeds` :123 `proceeded without a full match` | KILLED |
| M4b | plan not bound | `confirm.go`: `{"plan_hash", in.PlanHash}` becomes `{"plan_hash", "x"}` | `TestBindingHashGolden` confirm_test.go:21; `TestResolveTable/binding_changed` :87 `want BINDING_CHANGED, got PROCEED_TO_FRESH_EVALUATION` | KILLED |
| M5 | kill switch T3 neutered | `trust/intake/gates.go`: `if !enabled {` (before `T3WritesEnabled`) becomes `if false && !enabled {` | `TestAnApprovedRequestStillMeetsTheKillSwitchBeforeAnyGrant` approval_not_permission_test.go:39 `an approval after the kill switch was set: ALLOW` | KILLED |
| M6 | `confirmation_spend_event_key` unique removed | `migrations/0028_confirmation_spend.sql`: the `CONSTRAINT confirmation_spend_event_key UNIQUE (...)` line deleted (existing tests) | `TestASecondDecisionThatNamesTheSameConfirmationIsRefusedAndLeavesNothing` confirmation_spend_test.go:265 `err <nil>, want ErrConfirmationSpent`; `TestTwoDecisionsRacingForOneConfirmationLeaveExactlyOneAllow` :323 | KILLED |

### Red commits (A1737)
Each commit checked out detached (the shim applied for the DB ones); `go test -race -count=1 -run <test> <pkg>`.

| Red | Package and test | First failing line observed |
|---|---|---|
| `9d0fc92be` | `trust/confirm` `TestARequesterWhoHoldsTheRolesCannotApproveTheirOwnRoleRequest` (8 tests fail) | approval_invariants_test.go:26 `the requester answered their own ROLE request: PROCEED_TO_FRESH_EVALUATION, want APPROVER_NOT_ELIGIBLE` |
| `ad2a17596` | `trustpg2` `TestTheRequesterCannotAnswerTheirOwnNonSelfRequestAndNothingIsRecorded` | approval_invariants_test.go:40 `MAKER_CHECKER ACCEPT by the requester: err = <nil>, want ErrSelfApproval` |
| `4179fd009` | `cmd/core` `TestAnApproverRevokedWhileTheRequestWaitedIsRefused` (3 tests fail) | confirmations_standing_test.go:116 `ACCEPT by a revoked approver: 202` |
| `88ef9bfa2` | `orchestrator/portadapters/trust` `TestAGivenConfirmationNeedsTheApproverAndTheInitiatorInForce` (2 fail) | confirmations_standing_test.go:63 `asked [], want the approver and the initiating principal` |
| `96d8341bb` | `cmd/core` `TestTheStoresSelfApprovalRefusalIsMappedToTheRoutesError` (2 fail) | confirmations_selfapproval_test.go:17 `mapped to trustpg2: the requester cannot answer their own request` |

All five are assertion failures on code that compiles (stubs), not build errors. None passes.

### Toolchain checks at the head (Go 1.24.13)
- `gofmt -l services/core`: prints nothing. `go vet ./trust/... ./orchestrator/... ./cmd/...`: no output. `python3 -I tools/codegen/generate.py --check`: `codegen OK` (no contract file changed in this PR).
- `go test -race -count=1`, with the shim, all `ok`: `trust/confirm` 1.4 s, `trust/intake` 1.1 s, `trust/recorder` 68.9 s, `orchestrator/portadapters/trustpg2` 43.5 s, `orchestrator/portadapters/trust` 129.4 s, `cmd/core` (whole package) 340.5 s. Nothing failed, so no comparison with the base was needed.

### Findings
1. No survivor. 2. The standing check is optional (`Standing == nil` means "not asked", i.e. fail open) in the route and in `ConfirmationPath`, as the file's "Not done" section says. This contradicts the Architect's ruling A1787 (interim): a nil source is a refusal, never a skip, and the core refuses to start with a non-bench tenant at ASSISTED or GOVERNED unless a real source is composed. No test of this PR pins the nil case as a refusal; `TestWithNoSourceComposedTheConfirmationIsJudgedAsBefore` pins the opposite. Not changed here (QA does not fix code); IO and the author to decide under A1787. 3. M1e and M3 are both killed by the same two store tests; each mutation is independently caught.

### Not run
- Without the pgsodium shim (not in the sandbox); tests that append signed Record events ran with the shim only. No Docker.

## TRU-23b, 23 Dec (merge of the new TRU-15 base; owner: IO subagent, authorised by IO)

**What changed in the base.** `feat/TRU-15-approval-wiring` moved from `0750fdbc6` to `fa484fe7d` (red `db4f23551`, green `fa484fe7d`, A1810): an ACCEPT of a request that needs an approver (requirement not SELF) is now judged by the approver's separate approval token whether or not a gate is composed; with `Evidence == nil` no approver approval is accepted. TRU-15's own route tests got `confGate(rq)` (a SYNTHETIC gate whose verifier accepts `sub:<approver>`) and `confPost` sends that token.

**Merge.** `git merge origin/feat/TRU-15-approval-wiring` into this branch (no rebase, no force): clean, no conflicts. TRU-15's code is untouched.

**Red (the merge itself).** `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./cmd/core` with the shim, at the merge commit: 9 failures, exactly the ones CI showed: `TestParallelAnswersAtTheRouteRecordOneAndNeverTheRequesters`, `TestAnApprovalWhoseContinuationNeverRanLeavesNoGrantAndTheRetryContinues`, `TestARevokedApproverIsRefusedOverTheRealStoreAndAnotherApproverThenAnswers`, `TestTheRequesterOfARoleRequestCannotAnswerItOverTheRealStore` (confirmations_concurrency_test.go) and `TestAnApproverRevokedWhileTheRequestWaitedIsRefused`, `TestAnActiveApproverIsAskedAboutOnceAndRecorded`, `TestAnApproverNotShownInForceIsRefusedAndASourceFailureIsUnavailable`, `TestARevokedApproverCannotReplayAnEarlierAcceptIntoAContinuation`, `TestARequesterHoldingTheRoleIsRefusedWithoutALookup` (confirmations_standing_test.go).

**Root cause.** These two rigs composed `confirmationRouteConfig` with no `Evidence`, so after A1810 every approver ACCEPT was refused at the evidence step (403, outcome `evidence`) before the standing, self-approval, concurrency and continuation steps they exercise. Not a defect in the gate or in TRU-23.

**Fix (tests only; no assertion changed, none skipped).**
- `confirmations_standing_test.go`: `newStRig` passes `Evidence: confGate(r.rq)`, TRU-15's own helper.
- `confirmations_concurrency_test.go`: `newDBRig` passes `Evidence: gate` and reads requests through `dbEvidenceGate` (new file `confirmations_dbgate_test.go`). The rigs run over the real store, which `confGate` (built for the fake store) cannot serve. The helper's verifier accepts `sub:<approver>` (what `confPost` sends) and returns the approval that is right for the request the real store holds (binding hash, decision id from the stored packet, packet hash read from the real `approval_packet` row). `confirm.CheckEvidence` runs unchanged. The helper overrides only `RequestedAt` (to a fixed time before the test login, because the database clock is real and the route clock is the manual one) and fills the binding's packet hash from `approval_packet` (these rigs insert the request with no bound packet hash).

**Green.** Go 1.24.13, CI gofmt first on PATH, shim applied (reverted before staging): `gofmt -l services/core` empty; `go vet ./cmd/core ./trust/... ./orchestrator/...` clean; `go test -race -count=1 ./cmd/core ./trust/... ./orchestrator/...`: every package `ok` (cmd/core 226 s) except `trust/policystore` `TestEveryErrorOfPublishHasAFixedPublicTextAndKeepsItsCause/append:_the_database_refuses_the_signature` ("no error, want one"). That package is unchanged against the TRU-15 base (`git diff origin/feat/TRU-15-approval-wiring -- trust/policystore` is empty) and the test expects a forged signature to be refused, which the shim accepts: a known environment failure, not a change of this merge (CI has pgsodium). I did not re-run that test on the TRU-15 base head separately.

**Not done.** No separate hand-mutant run for this change (tests-only wiring of an existing gate; the mutants of the 4a335df0 section stand). No Docker.
