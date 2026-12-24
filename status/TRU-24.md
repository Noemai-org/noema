# TRU-24 · standing fails closed; a real standing source; A1787, A1788, A1789, A1792 (d) and (e)

State: built, draft PR stacked on noema#1629 (TRU-23), carrying #1628 (TRU-22, with TRU-21) and #1614 (SEC-22). SYNTHETIC data throughout. CI: see the PR (read after the final push). OPEN: #1629 is being fixed by TRU-23b for the TRU-15 evidence gate; this branch must merge it when it lands and re-run `cmd/core` (see "Pre-work").

# Session 2026-12-23 · TRU-24

## Session summary
- What changed: (1) a nil, failing, slow, panicking or typed-nil standing source is a refusal in `confirm.CheckStanding`, the confirmation route and the grant path (`ConfirmationPath.Status`); (2) the new package `orchestrator/portadapters/standing`: the real source (enterprise identity provider through an `Authority`, an `Authenticator` of the P6 seam, plus Noema's suspensions), the synthetic source (labelled `revocation not tested against a real source`), the class router, `CheckStart`, the operator's `Suspender`, `Pg`; (3) migrations `0084` (A1792 (e), fixed twice, see below), `0100_principal_suspension` and `0101_confirmation_refusal_noted`; (4) `modes.Decide`: a tenant that is not synthetic cannot be raised to ASSISTED or GOVERNED without a real standing source; (5) A1792 (d) and (e) on #1628; (6) the route notes a verified principal's refusal once per principal and request (`trustpg2.NoteRefusal`, SECURITY_EVENT `CONFIRMATION_REFUSED`) and counts every refusal in a metric hook; (7) `CONFIRMATION_RECEIVED` carries `standing_source_label` when the synthetic source answered; (8) the composition (`cmd/core/compose_standing.go`) and the start-up refusal.
- Why: Architect rulings A1787, A1788, A1789, A1792 (d) and (e) of 23 Dec 2026 (interim); REQ-TRU-017, REQ-TRU-009, REQ-SEC-004, REQ-AUD-001; INV-17, INV-03, INV-12; AGENT-16.
- Risks, and how they are contained: see "Try to break it". The production core now composes NO real source (no enterprise adapter exists), so a real tenant in ASSISTED or GOVERNED stops the core from starting and a real tenant cannot be raised to either: this is the ruling's consequence, not a defect.
- Conflicts raised: none. Debt entries: none.

## Audit table (AGENTS §3a)

| Ruling item | What `main` and the open PRs already satisfy | Built here |
|---|---|---|
| A1787 every caller calls CheckStanding always, nil is a refusal | #1629: `CheckStanding` refuses a nil source, but the route (`confirmations_route.go` `checkStanding`) and `ConfirmationPath.standing` skipped it when `Standing == nil`; production composed none | route and grant path refuse with no source; `CheckStanding` recovers from a panicking source; tests `confirmations_failclosed_test.go` (cmd/core, trust/confirm, trustport) |
| A1787 bench/synthetic class may use a synthetic labelled source | `tenant_class` REAL or SYNTHETIC (migration 0083, #1628); there is no BENCH class, bench tenants are SYNTHETIC (`NOEMA_TENANT_CLASSES`) | `standing.Synthetic`, `SyntheticLabel`, label recorded in CONFIRMATION_RECEIVED, `Router` by class |
| A1787 other classes cannot be set ASSISTED or GOVERNED; the core refuses to start unless a real source is composed | nothing | `modes.Decide` + `Store.RealStanding`; `standing.CheckStart`, wired in `buildConfirmationRoute`; migration 0100 readers for the Trust login |
| A1787 real source on the Authenticator interface (P6) | #1614: `session.Authenticator`, `authtest`; no enterprise adapter | `standing.Authority` (an Authenticator that also answers `InForce`), `standing.Real`; `realStandingSource` returns nil: no adapter exists |
| A1787 one operator action that suspends a principal at once, one operator, no second approver, one Record event | #1628's operator verifier is bound to the mode-change request | `standing.Suspender`, table `principal_suspension` (0100), permission `principal.suspend`. **The Record event and the operator route are not built** (EL request, finding 1) |
| A1788 approver revoked after approving is refused for good, request not reopened | #1629: `TestARevokedApproverCannotReplay...`, first answer wins in the store | `TestAnApproverRevokedAfterApprovingIsRefusedForGoodAndTheRequestIsNotReopened` (cmd/core) |
| A1789 no Record line per attempt; once per principal and request; unauthenticated only a metric | the route logged one line per refusal; no Record event | `trustpg2.NoteRefusal` + migration 0101 mark, SECURITY_EVENT `CONFIRMATION_REFUSED` (existing kind), route `noted`, `RefusalMetrics` hook (finding 4) |
| A1792 (d) no waiver path on a real class | #1628 accepted a waiver by form | `modes.CheckGoverned` refuses any record carrying a waiver; the evidence record loader and checks are unchanged and still tested |
| A1792 (e) several packs refused GOVERNED | #1628 reported pack-capped OFF only | `GovernedBasis.PacksBound`, migration 0084, `Decide` refusal (code `GOVERNED_EVIDENCE_REQUIRED`, own reason) |

## Overlap check (AGENTS §3b, 23 Dec 2026, file lists of all 88 open pull requests)
Files of this slice's own commits that another open pull request also changes: `cmd/core/compose.go` (#1548, #1588, #1589, #1621, #1625, #1630), `cmd/core/compose_confirmations.go`, `confirmations_route.go`, `confirmations_route_test.go`, `wire_decisions_confirmations.go` and `orchestrator/portadapters/trust/confirmations.go` (#1589), `compose_full_test.go` and `main_compose_trust_test.go` (#1625), `main_compose_adapters_test.go` (#1590). Whichever merges second merges main in and resolves (A1795); no other agent's branch was edited except the authorised pushes to `feat/TRU-22-mode-operability` (IO's authority, A1792 (d) and (e) only): `e07c24231` red, `bf8506e9c` green, `149da08fc` and `9ada9c369` the migration 0084 fixes. The new wiring is in the new file `compose_standing.go`; the edits in `compose.go` are the two `buildConfirmationRoute` calls and one `composeDeps` field.

## Red-first evidence
Reds marked B do not build (the package or a symbol has no code yet); the others fail by assertion.

| Red | SHA | Green | First failing line of the red |
|---|---|---|---|
| A1792 (d), (e) | `e07c24231` | `bf8506e9c` | `evidence_test.go:96: a waiver was accepted on a real tenant: <nil>`; `decide_test.go:355: ... 2 packs ... <nil>`; `sources_test.go:353 ... PacksBound:0` |
| fail-closed route, grant path, CheckStanding | `392715884` | `057cf9148` | route `202 ... received` with no source; `Given` with no source; the panicking source crashes the package |
| standing sources, suspension, CheckStart (B) | `eb212822d` | `725ff7a3d` | |
| ASSISTED/GOVERNED need a real source | `389c0061a` | `d4b073a39` | `decide_test.go:394: ASSISTED, prior false: ... Effective:ASSISTED ... <nil>`; `sources_test.go:417: a real tenant, ASSISTED: <nil>` |
| NoteRefusal, label in CONFIRMATION_RECEIVED (B) | `50bfb2984` | `7db844abc` | |
| route notes refusals, label (B) | `caa762c34` | `62636fbe9` | |
| composition | none: `compose_standing_test.go` was written with the wiring; it does not build without `compose_standing.go` (seen: `undefined: composeStanding`) and each test is killed by a mutant below | `495c76054` | |

Migration 0084 on #1628 failed CI twice, both mine: (1) the non-superuser migrator could not `ALTER ... OWNER TO record_append` without CREATE on schema public (seen failing locally with `TestEveryMigrationAppliesAsTheNonSuperuserMigrationLogin` before the fix, passing after); (2) the fix for (1) granted `record_append` SELECT on `tenant_pack_set`, which the permanent matrix (`tenant_pack_set_test.go`) forbids. The function is now owned by the migrating role, as `tenant_pack_set_of_login()` is, and no role is granted anything. Proposed lesson for AGENTS §15 (not edited here): before pushing a migration run all of `go test ./platform/db`, not only the two tenant tests.

## What was run
- Sandbox pgsodium shim applied locally and never staged. Go toolchain for gofmt: 1.24.13 first on PATH.
- `gofmt -l .` empty (1.24.13); `python3 -I tools/codegen/generate.py --check` ok after `--write` regenerated `registry_gen.go` (a gofmt-alignment change caused by merging the branches; no schema changed); `go vet` of the touched packages ok; golint `[]`; `python3 tools/lint/run.py` ok; `python3 tools/ci/neutrality_guard.py` exit 0 (the word `customer` was removed from the new files).
- `go test ./platform/db`: 6 failing tests, the six TRU-22 recorded for this environment (`TestAForgedReceiptIsRefusedByEveryPath`, `TestAReplayedReceiptIsRefused`, `TestWhenVerificationIsUnavailableTheInsertFailsClosed`, `TestNoRuntimeRoleCanTouchTheControl`, `TestAForgedReceiptCannotVoidASpentGrantOnTheHeldGuard`, `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled`); I did not re-run `main` to compare, only to the names TRU-22 recorded. `TestEveryTenantTable...`, `TestEveryMigrationAppliesAsTheNonSuperuserMigrationLogin` and the `tenant_pack_set` matrix pass.
- `go test ./cmd/... ./orchestrator/... ./trust/...`: all ok except `cmd/policypublish` (2) and `trust/policystore` (1), the shim's known failures.
- `GOTOOLCHAIN=go1.24.13 go test -race -count=1` over `standing`, `trust/confirm`, `trust/modes/...`, `trustpg2`, `modesource`, `orchestrator/portadapters/trust`, `cmd/core`, `cmd/ops/...`, `cmd/modeinit`, `modegate`: all ok, no race.
- gitleaks over `origin/feat/TRU-23-approval-invariants..HEAD`: no leaks. `check_pr_trace.py` on the PR body: see the PR.

## Hand mutants (each applied by one edit, targeted tests, reverted; IO will re-run)
M6, M11 and M24 first did not compile; they were redone as M6b, M11b, M24b and the first attempts are not counted. 26 counted mutants, all killed, none survived. "Observed" is the first test failure line.

| ID | File | Edit | Killing test | Observed |
|---|---|---|---|---|
| M1 | `cmd/core/confirmations_route.go` | `func (c confirmationRouteConfig) checkStanding(ctx context.Context, tenant, approver strin -> func (c confirmationRouteConfig) checkStanding(ctx context.Context, tenant, approver strin` | TestWithNoStandingSourceNoAnswerIsRecorded, TestASelfAnswerWithNoStandingSourceIsRefused | killed: `confirmations_failclosed_test.go:31: MAKER_CHECKER ACCEPT with no source: 202 {"schema_version":"1.0","state":"received"}` |
| M2 | `orchestrator/portadapters/trust/confirmations_standing.go` | `return true, nil // A1787: no source composed is a refusal, never a skip -> return false, nil` | TestWithNoStandingSourceAnApprovedConfirmationIsRefusedNeverGiven | killed: `confirmations_failclosed_test.go:25: MAKER_CHECKER: got {Status:3 EventID:cfe_1 PlanHash:sha256:dd RequestID:cfr_1 NewRequest:<nil> RefusalReason` |
| M3 | `trust/confirm/standing.go` | `		if recover() != nil {\n			err = ErrStanding\n		} -> 		if false {\n			err = ErrStanding\n		}` | TestASourceThatPanicsIsARefusalNotACrash | killed: `/home/user/noema/.claude/worktrees/agent-af9c5470ee96cd053/services/core/trust/confirm/standing_failclosed_test.go:17` |
| M4 | `trust/confirm/standing.go` | `		if s != StandingActive { -> 		if s == StandingRevoked {` | TestStandingIsInForceOnlyWhenEveryPrincipalIsActive, TestAnApproverNotShownInForceIsRefused | killed: `approval_invariants_test.go:153: an odd value: err = <nil>, want ErrStanding` |
| M5 | `orchestrator/portadapters/standing/sources.go` | `	if suspended {\n		return confirm.StandingRevoked, nil\n	}\n	in, err -> 	if false && suspended {\n		return confirm.StandingRevoked, nil\n	}\n	in, err` | TestASuspendedPrincipalIsNeverInForce | killed: `standing_test.go:123: ACTIVE <nil>` |
| M6 | `orchestrator/portadapters/standing/sources.go` | `	if !in {\n		return confirm.StandingRevoked, nil -> 	if false {\n		return confirm.StandingRevoked, nil` | TestTheRealSourceShowsAPrincipalInForceOnly | compile error: not counted (redone as M6b): `['FAIL\tgithub.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing [build failed]'` |
| M7 | `orchestrator/portadapters/standing/sources.go` | `		return r.real, false, nil // nil when none is composed -> 		if r.real == nil {\n			return r.synthetic, true, nil\n		}\n		return r.real, false, nil` | TestTheRouterPicksTheSourceByTheTenantsClass | killed: `standing_test.go:226: a real tenant with no real source: "ACTIVE" <nil>` |
| M8 | `orchestrator/portadapters/standing/sources.go` | `	return nil, false, nil // not a class: nobody's tenant -> 	return r.real, false, nil` | TestTheRouterPicksTheSourceByTheTenantsClass | killed: `standing_test.go:217: ten_odd: "REVOKED" <nil>` |
| M9 | `orchestrator/portadapters/standing/sources.go` | `if class != ClassSynthetic && n > 0 && !realComposed -> if class == ClassReal && n > 0 && !realComposed` | TestTheCoreRefusesToStart | killed: `standing_test.go:279: an unknown class: <nil>` |
| M10 | `orchestrator/portadapters/standing/sources.go` | `class != ClassSynthetic && n > 0 && -> class != ClassSynthetic && n > 1 &&` | TestTheCoreRefusesToStart | killed: `standing_test.go:263: no real source: <nil>` |
| M11 | `orchestrator/portadapters/standing/suspend.go` | ` \|\| !slices.Contains(op.Permissions, PermissionPrincipalSuspend) { -> ) \|\| false {` | TestASuspensionNeedsItsOwnPermission | compile error: not counted (redone as M11b): `['FAIL\tgithub.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing [build failed]'` |
| M12 | `orchestrator/portadapters/standing/suspend.go` | `	if newly {\n		if err := s.recorder -> 	if false && newly {\n		if err := s.recorder` | TestAnOperatorSuspendsAPrincipalAtOnce | killed: `pg_test.go:115: the Record event: [] (in the transaction: false)` |
| M13 | `orchestrator/portadapters/standing/suspend.go` | `SuspendedEvent{TenantID: op.TenantID, CorrelationID: correlationID, PrincipalID: principal -> SuspendedEvent{TenantID: op.TenantID, CorrelationID: correlationID, PrincipalID: principal` | TestAFailedRecordAppendSuspendsNobody | killed: `pg_test.go:181: suspended without a Record event` |
| M14 | `trust/modes/decide.go` | `next.Requested() >= Assisted && !ctx.SyntheticTenant && !ctx.RealStanding -> next.Requested() >= Assisted && !ctx.SyntheticTenant && false` | TestARealTenantCannotBeRaisedToAssistedOrGoverned | killed: `decide_test.go:394: ASSISTED, prior false: {Direction:RAISE Next:{TenantID:ten_synthetic CapabilityID:tst.cap.example_write Segm` |
| M15 | `trust/modes/modestore/store.go` | `SyntheticTenant: k.synthetic, RealStanding: s.RealStanding, -> SyntheticTenant: k.synthetic, RealStanding: true,` | TestARealTenantIsNotRaisedToAssistedWithoutARealStandingSource | killed: `sources_test.go:417: a real tenant, ASSISTED: <nil>` |
| M16 | `trust/modes/evidence.go` | `		return refuse(CodeGovernedEvidence, "a Founder waiver is not accepted on a real tenant:  -> 		return nil` | TestARealTenantHasNoWaiverPathToGoverned | killed: `evidence_test.go:96: a waiver was accepted on a real tenant: <nil>` |
| M17 | `trust/modes/decide.go` | `ctx.Governed.PacksBound > 1 -> ctx.Governed.PacksBound > 2` | TestATenantBoundToSeveralPacksIsRefusedGoverned | killed: `decide_test.go:355: real with evidence with 2 packs, prior false: {Direction:RAISE Next:{TenantID:ten_synthetic CapabilityID:tst` |
| M18 | `orchestrator/portadapters/modesource/sources.go` | `	b.PacksBound = packs\n -> 	b.PacksBound = 0 * packs\n` | TestATenantBoundToSeveralPacksIsRefusedGoverned | killed: `sources_test.go:353: the basis of the tenant with two packs: {Evidence:<nil> PackVersion:tst@1.0.0 ConnectorID: Tier: PacksBound:` |
| M19 | `orchestrator/portadapters/trustpg2/requests.go` | `	if tag.RowsAffected() == 0 {\n		return false, nil // noted before -> 	if tag.RowsAffected() == 99 {\n		return false, nil // noted before` | TestARefusalIsRecordedOncePerPrincipalAndRequest, TestAConcurrentFlood | killed: `refusal_noted_test.go:28: attempt 1: recorded true, <nil>` |
| M20 | `cmd/core/confirmations_route.go` | `			c.noted(ctx, p, pathID, outcomeStanding, true)\n -> ` | TestARefusalOfAVerifiedPrincipalIsNotedWithTheSessionsOwnValues | killed: `confirmations_refusal_test.go:97: an approver not in force: noted []` |
| M21 | `cmd/core/confirmations_route.go` | `			in.StandingLabel = label\n -> 			_ = label\n` | TestTheSyntheticSourcesLabelReachesTheStore | killed: `confirmations_refusal_test.go:148: [{TenantID:ten_aa RequestID:cfr_01ARZ3NDEKTSV4RRFFQ69G5FAV ApproverID:prn_apr ApproverKind:approver Roles:[a` |
| M22 | `orchestrator/portadapters/standing/pg.go` | `	if err := p.one(ctx, tenantID, 'SELECT principal_suspended_of_login($1)', []any{principal -> 	if err := p.one(ctx, tenantID, 'SELECT principal_suspended_of_login($1)', []any{principal` | TestAnOperatorSuspendsAPrincipalAtOnce | killed: `pg_test.go:120: suspended in A: false <nil>` |
| M23 | `cmd/core/compose_confirmations.go` | `		cfg.Standing, cfg.Labels = router, router -> 		cfg.Labels = router` | TestTheRouteAndTheGrantPathBothGetTheStandingSource | killed: `compose_standing_test.go:40: route: &{Requests:map[ten_aa:{Pool:0x331fa6f615f0 IDs:0x331fa6f7cc00 Events:{Appender:0x331fa6f7cf00}}] Answ` |
| M24 | `cmd/core/compose_confirmations.go` | `		if err := start(ctx, router, pg, logins, cfg.Timeout); err != nil {\n			return err\n		} -> 		_ = start` | TestAStartUpRefusalOrADoubtStopsTheCore | compile error: not counted (redone as M24b): `['FAIL\tgithub.com/Noemai-org/noema/services/core/cmd/core [build failed]', 'FAIL']` |
| M6b | `orchestrator/portadapters/standing/sources.go` | `	if !in {\n		return confirm.StandingRevoked, nil -> 	if !in && false {\n		return confirm.StandingRevoked, nil` | TestTheRealSourceShowsAPrincipalInForceOnly | killed: `standing_test.go:112: unknown to the provider: ACTIVE <nil>` |
| M11b | `orchestrator/portadapters/standing/suspend.go` | `\|\| !slices.Contains(op.Permissions, PermissionPrincipalSuspend) -> \|\| (false && !slices.Contains(op.Permissions, PermissionPrincipalSuspend))` | TestASuspensionNeedsItsOwnPermission | killed: `pg_test.go:161: no permission: suspended` |
| M24b | `cmd/core/compose_confirmations.go` | `if err := start(ctx, router, pg, logins, cfg.Timeout); err != nil { -> if err := start(ctx, router, pg, logins, cfg.Timeout); err != nil && false {` | TestAStartUpRefusalOrADoubtStopsTheCore | killed: `compose_standing_test.go:118: a refusal to start: <nil>` |
| M27 | `cmd/core/confirmations_route.go` | `			if lerr != nil {\n				publicError(w, http.StatusServiceUnavailable -> 			if lerr != nil && false {\n				publicError(w, http.StatusServiceUnavailable` | TestTheSyntheticSourcesLabelReachesTheStore | killed: `confirmations_refusal_test.go:157: 202 (store calls 1)` |
| M28 | `orchestrator/portadapters/standing/pg.go` | `	return Class(c), nil -> 	return ClassSynthetic, nil` | TestPgReadsTheTenantsClass | killed: `pg_test.go:247: no row is REAL: SYNTHETIC <nil>` |

Equivalent, not a mutant: removing the `src == nil` test in `CheckStanding` still refuses, because the call then panics and the recover refuses.

## Adversarial QA checklist
- Boundary and faults: empty and malformed identifiers (empty tenant or principal, a colon, a newline, look-alike permissions), concurrent (20 concurrent refusals of one principal: one event), replay (a second suspension, a replayed answer by a revoked approver, a refusal noted again), a crash at each step (a failed Record append suspends nobody and leaves no refusal mark), wrong tenant (a source for another tenant, a request of another tenant, the same principal id in another tenant), wrong identity (the mode permission, a non-operator, the Trust login calling the suspend function, an admin login calling the Trust reader), source outage (503, never a pass), source slow (cut by the deadline), source revoked, source nil, source panics, typed nil, class unreadable, unknown class (treated as real).
- Try to break it: (1) A real tenant gets the synthetic source: the router never falls back. (2) An operator makes their tenant SYNTHETIC to escape the real source: `tenant_class_set` is the migrating role's alone (0083). (3) An operator suspends an approver after the approval and before the grant: `Status` asks again at the grant and refuses. (4) A flood of refusals to fill the Record: one event for each principal and request; an unknown request is never recorded. (5) A reason or label carrying a value: fixed texts. (6) A panicking or hanging identity provider: a refusal, and the deadline. (7) A principal id of another tenant: the Trust function reads the login's own tenant only.
- `git diff --stat` inside the allowlist: this slice's own commits touch `trust/confirm`, `trust/modes`, `orchestrator/portadapters/{standing,trust,trustpg2,modesource}`, `cmd/core`, `cmd/modeinit` (comments), three migrations, `status/`, and the regenerated `registry_gen.go`. No `.github`, `deploy`, `CODEOWNERS` or contract schema.

## Index rows to add (for the IO; I did not edit the shared indexes)
- `docs/architecture.md`: `orchestrator/portadapters/standing` (REQ-TRU-017, REQ-SEC-004; SoT §39; A1787): the real, synthetic and routed standing sources, the start-up refusal, the operator's suspension; deviation: none.
- `services/core/migrations/README.md` ledger: `0084 control_plane_pack_count` (A1792 (e): `capability_mode_pack_count_t()`, owned by the migrating role, no grant on `tenant_pack_set`); `0100 principal_suspension` (A1787: `principal_suspension`, insert-only, `principal_suspend_t`, `principal_suspended_of_login`, `tenant_class_of_login`, `capability_mode_write_modes_of_login`); `0101 confirmation_refusal_noted` (A1789: the once-only mark of a noted refusal).
- `orchestrator/portadapters/trust/README.md`, `cmd/core/README.md`, `trust/confirm/README.md`: the standing source is required (nil refuses); `trustpg2/README.md`: `NoteRefusal`, `standing_source_label`.
- `docs/open-decisions.md`: the findings below.

## Findings for the Architect, EL and the Founder
1. **EL request (additive minor), not blocking the rest.** The operator's suspension needs a Record event and none exists unchanged: the `SecurityKind` set of `record-event.v5` has no principal suspension, and `CONFIG_CHANGED`'s only payload contract is `mode-changed-payload.v1`. Proposal A: a new `SecurityKind` `PRINCIPAL_SUSPENDED` with payload `{principal_id, suspended_by}`. Proposal B: a second payload contract `principal-suspended-payload.v1` for `CONFIG_CHANGED`. Until EL chooses, `standing.Recorder` has no production implementation and the operator route (a request contract, the verifier for a second action hash and the permission `principal.suspend`; the verifier is bound to the mode-change request today) is not built. `Suspender` is built and tested with a SYNTHETIC recorder.
2. **No enterprise identity provider adapter exists** (`docs/security/authenticator-contract.md`). `realStandingSource` returns nil: the production core has no real source. Needs a decision: the protocol (introspection or a revocation feed), the staleness tolerated (a Founder value) and whether the provider may be asked on the request path (the contract's open question 2). Until then no real tenant runs ASSISTED or GOVERNED. IO files the [OPEN] entry for the source choice (A1787).
3. **Restore of a suspended principal** is not built (the table is insert-only): a restore is its own decision with its own Record event.
4. **Metric.** `RefusalMetrics` is a hook (`not_eligible`, `standing`); the core's metrics package is not on this base, so no `noema_..._total` name is registered or invented. Unauthenticated attempts are refused by the edge before the handler and are not counted by this hook.
5. **`tenant_class` has no BENCH value** (REAL or SYNTHETIC): "bench or synthetic" is read as SYNTHETIC, which is how the bench tenants are provisioned. A BENCH class would be a migration.
6. The new `Decide` refusal ("ASSISTED and GOVERNED need a real standing source") reuses `INVALID_CONFIG` (422), and the multi-pack refusal reuses `GOVERNED_EVIDENCE_REQUIRED`, to keep the route's closed set; EL may prefer dedicated codes (additive).
7. The Founder-only values (step-up policy, observer interval, rate limits, thresholds) are untouched (A1798).

## Pre-work for the next agent
- Exact next step: merge `origin/feat/TRU-23-approval-invariants` when TRU-23b lands (TRU-15 now needs the approval-evidence gate through six all-or-none settings), compose this slice's `cmd/core` route tests with that gate the way TRU-15's tests do, and re-run `go test ./cmd/core` with `-race`. Then EL answers finding 1 (Recorder, request contract, verifier action, ops route). The enterprise adapter (finding 2) plugs into `realStandingSource` only.
- Files to read first: `orchestrator/portadapters/standing/README.md`, `cmd/core/compose_standing.go`, `migrations/0100_principal_suspension.sql`.
- Do not touch: the other agents' branches; `compose.go` beyond the two calls (#1589, #1625 overlap).

# Session 2026-12-23 (later) · TRU-24: merge of TRU-23b (A1810) and a correction

- Merged `origin/feat/TRU-23-approval-invariants` (`ac208f28c`: the new TRU-15 base `fa484fe7d` plus the evidence gate in the route tests) into this branch, after fast-forwarding to IO's `461ce32ef` (registry_gen.go regenerated with the Go 1.24.13 gofmt). Merge commit `4aa5b9ad0`. Three conflicts, all in test rigs where both sides edited the same `confirmationRouteConfig{...}` literal (`confirmation_continue_test.go`, `confirmations_concurrency_test.go`, `confirmations_route_test.go`): each now keeps TRU-23b's `Evidence: confGate(...)` / `dbEvidenceGate` gate AND this slice's `Standing: inForce{}`. My own `confirmations_refusal_test.go` rig now also composes `Evidence: confGate(r.rq)`. No assertion was changed or removed. The merge touched no contract.
- **Correction of my earlier status text.** In the earlier session most of my `gofmt`/`generate.py` runs did NOT have the Go 1.24.13 gofmt first on PATH (the shell variable I used was unset in those calls), so the "regenerated `registry_gen.go`" commit (`4ff73a929`) was produced with the sandbox's Go 1.27 gofmt and was wrong for CI; IO's `461ce32ef` is the correct file and is kept. With the real 1.24.13 toolchain first on PATH (`go version` printed `go1.24.13`): `gofmt -l .` is empty and `python3 -I tools/codegen/generate.py --check` prints `codegen OK`.
- Run (shim applied locally and not staged, Go 1.24.13): `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./cmd/core ./trust/... ./orchestrator/... ./cmd/ops/... ./cmd/modeinit`: every package ok (`cmd/core` 295 s, `standing`, `trustpg2`, `cmd/ops`, `cmd/modeinit` among them) except `trust/policystore` `TestEveryErrorOfPublishHasAFixedPublicTextAndKeepsItsCause`, which fails identically on `origin/feat/TRU-23-approval-invariants` with the same shim (run: FAIL, same test), so it is the sandbox's missing `pgsodium`, not this slice. `go vet ./cmd/core ./orchestrator/portadapters/standing` ok.

# IO QA re-run (A1794), 2026-12-23 (head tested `9b1f7bd75`)

Independent re-run by an IO QA subagent that did not write the code (A1794). Toolchain: `GOTOOLCHAIN=go1.24.13 go version` printed `go version go1.24.13 linux/amd64`; that toolchain's gofmt first on PATH. The sandbox pgsodium shim was applied in the test worktree only and never staged. The mutants below are the 26 counted ones of the table above (M6, M11, M24 not counted; M25 and the equivalent `src == nil` removal not run). I read the author's runner script for the exact edits, checked that each old text occurs exactly once in the file, applied each edit myself, ran only the killing tests the table names (`-race -count=1 -run`), and reverted the file; `git status` showed only the shim after the run. #1628's own mutants are in `status/TRU-22.md` (not repeated).

## Hand mutants of #1637 (all 26 KILLED, 0 survived)

| ID | File | Edit | Killing test(s) | First failing line observed | Result |
|---|---|---|---|---|---|
| M1 | `cmd/core/confirmations_route.go` | insert as the first statement of `checkStanding`: `if c.Standing == nil { return nil }` | TestWithNoStandingSourceNoAnswerIsRecorded, TestASelfAnswerWithNoStandingSourceIsRefused | `confirmations_failclosed_test.go:30: MAKER_CHECKER ACCEPT with no source: 202 {"schema_version":"1.0","state":"received"}` | KILLED |
| M2 | `orchestrator/portadapters/trust/confirmations_standing.go` | `return true, nil // A1787: no source composed is a refusal, never a skip` -> `return false, nil` | TestWithNoStandingSourceAnApprovedConfirmationIsRefusedNeverGiven | `confirmations_failclosed_test.go:25: MAKER_CHECKER: got {Status:3 EventID:cfe_1 PlanHash:sha256:dd RequestID:cfr_1 NewRequest:<nil> RefusalR` | KILLED |
| M3 | `trust/confirm/standing.go` | `if recover() != nil {\nerr = ErrStanding\n}` -> `if false {\nerr = ErrStanding\n}` | TestASourceThatPanicsIsARefusalNotACrash | `trust/confirm/standing_failclosed_test.go:17` | KILLED |
| M4 | `trust/confirm/standing.go` | `if s != StandingActive {` -> `if s == StandingRevoked {` | TestStandingIsInForceOnlyWhenEveryPrincipalIsActive, TestAnApproverNotShownInForceIsRefusedAndASourceFailureIsUnavailable | `approval_invariants_test.go:153: unknown principal: err = <nil>, want ErrStanding` | KILLED |
| M5 | `orchestrator/portadapters/standing/sources.go` | `if suspended {\nreturn confirm.StandingRevoked, nil\n}\nin, err` -> `if false && suspended {\nreturn confirm.StandingRevoked, nil\n}\nin, err` | TestASuspendedPrincipalIsNeverInForceWhateverTheProviderSays | `standing_test.go:123: ACTIVE <nil>` | KILLED |
| M7 | `orchestrator/portadapters/standing/sources.go` | `return r.real, false, nil // nil when none is composed` -> `if r.real == nil {\nreturn r.synthetic, true, nil\n}\nreturn r.real, false, nil` | TestTheRouterPicksTheSourceByTheTenantsClassAndNeverFallsBack | `standing_test.go:225: a real tenant with no real source: "ACTIVE" <nil>` | KILLED |
| M8 | `orchestrator/portadapters/standing/sources.go` | `return nil, false, nil // not a class: nobody's tenant` -> `return r.real, false, nil` | TestTheRouterPicksTheSourceByTheTenantsClassAndNeverFallsBack | `standing_test.go:216: ten_odd: "REVOKED" <nil>` | KILLED |
| M9 | `orchestrator/portadapters/standing/sources.go` | `if class != ClassSynthetic && n > 0 && !realComposed` -> `if class == ClassReal && n > 0 && !realComposed` | TestTheCoreRefusesToStartWithARealTenantInAssistedOrGovernedAndNoRealSource | `standing_test.go:278: an unknown class: <nil>` | KILLED |
| M10 | `orchestrator/portadapters/standing/sources.go` | `class != ClassSynthetic && n > 0 &&` -> `class != ClassSynthetic && n > 1 &&` | TestTheCoreRefusesToStartWithARealTenantInAssistedOrGovernedAndNoRealSource | `standing_test.go:262: no real source: <nil>` | KILLED |
| M12 | `orchestrator/portadapters/standing/suspend.go` | `if newly {\nif err := s.recorder` -> `if false && newly {\nif err := s.recorder` | TestAnOperatorSuspendsAPrincipalAtOnceWithOneRecordEventAndNoSecondApprover | `pg_test.go:115: the Record event: [] (in the transaction: false)` | KILLED |
| M13 | `orchestrator/portadapters/standing/suspend.go` | `SuspendedEvent{TenantID: op.TenantID, CorrelationID: correlationID, PrincipalID: principalID, By: op.PrincipalID, At: at` -> `SuspendedEvent{TenantID: op.TenantID, CorrelationID: correlationID, PrincipalID: principalID, By: op.PrincipalID, At: at}); err != nil && false {` | TestAFailedRecordAppendSuspendsNobody | `pg_test.go:181: suspended without a Record event` | KILLED |
| M14 | `trust/modes/decide.go` | `next.Requested() >= Assisted && !ctx.SyntheticTenant && !ctx.RealStanding` -> `next.Requested() >= Assisted && !ctx.SyntheticTenant && false` | TestARealTenantCannotBeRaisedToAssistedOrGovernedWithoutARealStandingSource | `decide_test.go:394: ASSISTED, prior false: {Direction:RAISE Next:{TenantID:ten_synthetic CapabilityID:tst.cap.example_write Segment: Version` | KILLED |
| M15 | `trust/modes/modestore/store.go` | `SyntheticTenant: k.synthetic, RealStanding: s.RealStanding,` -> `SyntheticTenant: k.synthetic, RealStanding: true,` | TestARealTenantIsNotRaisedToAssistedWithoutARealStandingSource | `sources_test.go:417: a real tenant, ASSISTED: <nil>` | KILLED |
| M16 | `trust/modes/evidence.go` | `return refuse(CodeGovernedEvidence, "a Founder waiver is not accepted on a real tenant: GOVERNED needs the committed cap` -> `return nil` | TestARealTenantHasNoWaiverPathToGoverned, TestARealTenantHasNoWaiverPathToGoverned | `evidence_test.go:96: a waiver was accepted on a real tenant: <nil>` | KILLED |
| M17 | `trust/modes/decide.go` | `ctx.Governed.PacksBound > 1` -> `ctx.Governed.PacksBound > 2` | TestATenantBoundToSeveralPacksIsRefusedGoverned | `decide_test.go:355: real with evidence with 2 packs, prior false: {Direction:RAISE Next:{TenantID:ten_synthetic CapabilityID:tst.cap.example` | KILLED |
| M18 | `orchestrator/portadapters/modesource/sources.go` | `b.PacksBound = packs\n` -> `b.PacksBound = 0 * packs\n` | TestATenantBoundToSeveralPacksIsRefusedGoverned | `sources_test.go:353: the basis of the tenant with two packs: {Evidence:<nil> PackVersion:tst@1.0.0 ConnectorID: Tier: PacksBound:0} <nil>` | KILLED |
| M19 | `orchestrator/portadapters/trustpg2/requests.go` | `if tag.RowsAffected() == 0 {\nreturn false, nil // noted before` -> `if tag.RowsAffected() == 99 {\nreturn false, nil // noted before` | TestARefusalIsRecordedOncePerPrincipalAndRequest, TestAConcurrentFloodOfRefusalsIsOneEvent | `refusal_noted_test.go:28: attempt 1: recorded true, <nil>` | KILLED |
| M20 | `cmd/core/confirmations_route.go` | `c.noted(ctx, p, pathID, outcomeStanding, true)\n` -> `` | TestARefusalOfAVerifiedPrincipalIsNotedWithTheSessionsOwnValues | `confirmations_refusal_test.go:97: an approver with no source composed: noted []` | KILLED |
| M21 | `cmd/core/confirmations_route.go` | `in.StandingLabel = label\n` -> `_ = label\n` | TestTheSyntheticSourcesLabelReachesTheStoreAndAFailedLabelIsUnavailable | `confirmations_refusal_test.go:148: [{TenantID:ten_aa RequestID:cfr_01ARZ3NDEKTSV4RRFFQ69G5FAV ApproverID:prn_apr ApproverKind:approver Roles` | KILLED |
| M22 | `orchestrator/portadapters/standing/pg.go` | `if err := p.one(ctx, tenantID, 'SELECT principal_suspended_of_login($1)', []any{principalID}, &v); err != nil {\nreturn ` -> `if err := p.one(ctx, tenantID, 'SELECT principal_suspended_of_login($1)', []any{principalID}, &v); err != nil {\nreturn false, err\n}\nreturn false, nil` | TestAnOperatorSuspendsAPrincipalAtOnceWithOneRecordEventAndNoSecondApprover | `pg_test.go:120: suspended in A: false <nil>` | KILLED |
| M23 | `cmd/core/compose_confirmations.go` | `cfg.Standing, cfg.Labels = router, router` -> `cfg.Labels = router` | TestTheRouteAndTheGrantPathBothGetTheStandingSource | `compose_standing_test.go:40: route: &{Requests:map[ten_aa:{Pool:0xc000e12b60 IDs:0xc000e00c00 Events:{Appender:0xc000e00f00}}] Answers:map[t` | KILLED |
| M6b | `orchestrator/portadapters/standing/sources.go` | `if !in {\nreturn confirm.StandingRevoked, nil` -> `if !in && false {\nreturn confirm.StandingRevoked, nil` | TestTheRealSourceShowsAPrincipalInForceOnlyWhenTheProviderSaysSo | `standing_test.go:112: unknown to the provider: ACTIVE <nil>` | KILLED |
| M11b | `orchestrator/portadapters/standing/suspend.go` | `\|\| !slices.Contains(op.Permissions, PermissionPrincipalSuspend)` -> `\|\| (false && !slices.Contains(op.Permissions, PermissionPrincipalSuspend))` | TestASuspensionNeedsItsOwnPermissionAndTheOperatorsOwnTenant | `pg_test.go:161: the mode permission: suspended` | KILLED |
| M24b | `cmd/core/compose_confirmations.go` | `if err := start(ctx, router, pg, logins, cfg.Timeout); err != nil {` -> `if err := start(ctx, router, pg, logins, cfg.Timeout); err != nil && false {` | TestAStartUpRefusalOrADoubtStopsTheCore | `compose_standing_test.go:120: a refusal to start: <nil>` | KILLED |
| M27 | `cmd/core/confirmations_route.go` | `if lerr != nil {\npublicError(w, http.StatusServiceUnavailable` -> `if lerr != nil && false {\npublicError(w, http.StatusServiceUnavailable` | TestTheSyntheticSourcesLabelReachesTheStoreAndAFailedLabelIsUnavailable | `confirmations_refusal_test.go:157: 202 (store calls 1)` | KILLED |
| M28 | `orchestrator/portadapters/standing/pg.go` | `return Class(c), nil` -> `return ClassSynthetic, nil` | TestPgReadsTheTenantsClassAndItsWriteModes | `pg_test.go:247: no row is REAL: SYNTHETIC <nil>` | KILLED |

Extra mutants I added on migrations 0100 and 0101 (the table above has none), run over `./orchestrator/portadapters/standing ./orchestrator/portadapters/trustpg2 ./platform/db` and judged by new failures against the unmutated head's six known `platform/db` failures:

| ID | Edit | Killing test | Result |
|---|---|---|---|
| G1 | 0100: `GRANT EXECUTE ON principal_suspend_t ... TO record_emitter, trust_rw` (the Trust login may call the suspend function) | none | SURVIVED (ACL only: the function body still refuses a login that is not a tenant's admin login with 42501) |
| G2 | 0100: `principal_suspended_of_login` executable by PUBLIC | `TestNoLoginExceptTheTenantsOwnAdminLoginCanSuspend` (`pg_test.go:221`), `TestNoNonTriggerFunctionInPublicIsExecutableByPublic` | KILLED |
| G3 | 0100: `GRANT ... UPDATE, DELETE ON principal_suspension TO record_append` | none | SURVIVED (ACL only: the `reject_mutation` triggers still refuse every update and delete) |
| G4 | 0101: `GRANT ... UPDATE, DELETE ON confirmation_refusal_noted TO trust_rw` | none | SURVIVED (ACL only: the same triggers) |
| G5 | 0101: `DISABLE ROW LEVEL SECURITY` | `TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant` | KILLED |

## Red commits (A1737; each checked out detached, run with `-race`)

| Red | Result of the red commit's own run |
|---|---|
| `e07c24231` A1792 (d), (e) | fails by assertion (`TestGovernedNeedsEvidenceOnlyOnARealTenant`, `TestATenantBoundToSeveralPacksIsRefusedGoverned`, `TestARealTenantHasNoWaiverPathToGoverned`) |
| `392715884` fail closed | fails by assertion: `trust/confirm`: `TestASourceThatPanicsIsARefusalNotACrash` panics (`standing_failclosed_test.go:17`); `portadapters/trust`: `confirmations_failclosed_test.go:25 ... want Refused with APPROVER_NOT_ELIGIBLE`; `cmd/core`: `confirmations_failclosed_test.go:24: MAKER_CHECKER ACCEPT with no source: 202` |
| `eb212822d` standing sources | does not build (`standing` has no code) |
| `389c0061a` ASSISTED/GOVERNED need a real source | fails by assertion: `TestARealTenantCannotBeRaisedToAssistedOrGovernedWithoutARealStandingSource`, `decide_test.go:394: ASSISTED, prior false: ... <nil>` |
| `50bfb2984` NoteRefusal | does not build: `undefined: trustpg2.RefusedEvent`, `RefusalInput`, `NoteRefusal` |
| `caa762c34` route notes refusals | does not build: `undefined: ConfirmationRefusal`, `RefusalMetrics`, `StandingLabels` |
| composition (no red commit, as the table says) | not applicable; the 26 mutants include M23, M24b for the composition |

The reds of the merged TRU-15, TRU-23 and SEC-22 commits belong to their own pull requests and were not re-run. None of the six reds passed.

## Toolchain checks at `9b1f7bd75`
- `gofmt -l .` (Go 1.24.13) in `services/core`: empty. `go vet ./...`: clean. `python3 -I tools/codegen/generate.py --check`: ok.
- `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./cmd/core ./cmd/modeinit ./cmd/ops/... ./edge/... ./orchestrator/... ./trust/... ./platform/crypto ./platform/db ./execution/...` (shim applied): 74 packages ok. Three packages fail, all in the known environment set (missing `pgsodium`): `trust/policystore` (`TestEveryErrorOfPublishHasAFixedPublicTextAndKeepsItsCause`), `execution/e2e` (`TestAReceiptTheDatabaseRefusesIsNeverWrittenAndTheSweeperTakesTheAttemptOver`) and `platform/db` (the same six tests that fail on `origin/feat/TRU-21-mode-config` with the shim; see `status/TRU-22.md`). `cmd/core` passed (339 s under `-race`).
- Migrations 0100 and 0101: `TestEveryTenantTable...` and `TestEveryMigrationAppliesAsTheNonSuperuserMigrationLogin` are inside the `platform/db` run and passed; the `tenant_pack_set` matrix (record_append holds no privilege on the table) passes.

## Findings
1. G1, G3, G4 survive: the ACL lines of migrations 0100 and 0101 (and 0082's, see `status/TRU-22.md` D4c) are not asserted; each is backed by a function-body guard or by the immutability triggers, so behaviour is unchanged. Suggest asserting the grants in the privilege matrix. Non-blocking.
2. The killing tests were the author's named ones; I did not run each mutant against the full package, so a mutant could be killed by a second test too; none was found to survive.
3. M3's observed failure is a panic at `standing_failclosed_test.go:17` (the panicking source of the test escapes the recover once the recover is mutated), which is the intended kill.

## Could not run
No Docker: no live `make bench-up` (A1792 (g) stays open). The Go and shell tests above ran; CI was not read by me before this push.

## Survivor kills (A1794), 23 Dec
Tests only; no non-test file changed. Each mutant applied as the QA table says (one `sed` edit of the migration in the worktree, which the harness applies), the new test run under `GOTOOLCHAIN=go1.24.13 go test -race -count=1` with the sandbox shim (never staged), reverted with `git checkout -- <file>`, `git status --short` clean of the migration. The helpers `assertTableACL` and `assertFunctionACL` are in `platform/db/acl_matrix_test.go` (from the TRU-22 branch, merged in here): every role (the group roles, `evidence_verify`, PUBLIC) is asked each of SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER, plus column-level UPDATE and REFERENCES, and EXECUTE on each function.

| Mutant | New test | Observed failing line on the mutant | Passes unmutated |
|---|---|---|---|
| G1 0100: `principal_suspend_t` EXECUTE `TO record_emitter` -> `TO record_emitter, trust_rw` | `TestPrincipalSuspensionHasTheExactPrivilegesAndItsFunctionsTheExactExecutors` | `acl_matrix_test.go:87: trust_rw: EXECUTE on public.principal_suspend_t(text, text, timestamptz) is true, want false` | yes |
| G3 0100: `GRANT SELECT, INSERT ON principal_suspension TO record_append` -> `SELECT, INSERT, UPDATE, DELETE` | same | `acl_matrix_test.go:86: record_append: UPDATE on principal_suspension is true, want false` (and DELETE, and a column-level UPDATE) | yes |
| G4 0101: `GRANT SELECT, INSERT ON confirmation_refusal_noted TO trust_rw` -> `SELECT, INSERT, UPDATE, DELETE` | `TestConfirmationRefusalNotedHasTheExactPrivilegesAndIsInsertOnly` | `acl_matrix_test.go:104: trust_rw: UPDATE on confirmation_refusal_noted is true, want false` (and DELETE, and a column-level UPDATE) | yes |

The new tests also pin EXECUTE of `principal_suspended_of_login(text)`, `tenant_class_of_login()` and `capability_mode_write_modes_of_login()` (Trust's group and the owner record_append only; PUBLIC none) and that an owner's UPDATE, DELETE and TRUNCATE on both tables are refused once a row exists. Not pinned: the SELECT grants 0100 gives `record_append` on `tenant_class` and `capability_mode_config` (tables of earlier migrations, whose full matrices are not in scope here).
Run: `gofmt -l`, `go vet ./platform/db ./cmd/ops/...` clean; `go test -race ./platform/db ./cmd/ops/...` with the shim: `cmd/ops` ok, `platform/db` fails only the same six names as the base (`TestAForgedReceiptCannotVoidASpentGrantOnTheHeldGuard`, `TestAForgedReceiptIsRefusedByEveryPath`, `TestAReplayedReceiptIsRefused`, `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled`, `TestNoRuntimeRoleCanTouchTheControl`, `TestWhenVerificationIsUnavailableTheInsertFailsClosed`).

## TRU-25 (A1836), 23 Dec

Session: TRU-25 slice agent (Claude), 23 Dec 2026, on the order of the IO. This branch had #1628 merged in first (`feat/TRU-22-mode-operability` at `a01d29331`, which carries #1622 at `b60495f55`). **Migration `0100` SQL is edited (the function and one CHECK), so it needs one more independent read.** `0100` and `0101` stay PLACEHOLDER numbers (A1811).

### Audit
| Item | Already there | Missing |
|---|---|---|
| (a) `principal_suspend_t` takes operator and time from the session user and `now()` | `0100`: `principal_suspend_t(p_principal, p_by, p_at)`, the caller passed the operator and the time (`suspend.go`: `at` from the Go clock, `op.PrincipalID`); the CHECK made `suspended_by` an `operator:` string. The kill switch's function (`0042 kill_switch_apply_t`) takes nothing from the caller but the new state. | One argument; `suspended_by` = `session_user`, `suspended_at` = `now()`; the caller reads the time back. |
| (b) no silent refusal for a principal id with `:` | `standing`: the suspension key is two columns (`(tenant_id, principal_id)`), `principalRe` admits `:`, so nothing is skipped or mis-keyed there. `trustpg2` already refused a `:` id with `ErrRequestForm` (`Answer`, `NoteRefusal`, `Received`, `Refused`, A761), with tests. **The route did not tell the caller:** `Answer`'s `ErrRequestForm` fell to the generic branch and answered 503 "dependency unavailable" with no log line and no count; a refusal that `NoteRefusal` could not write for a `:` id was logged only with the generic line and counted as `recorded=false`, which a repeat also gives. | A typed store error, an explicit route refusal with its own log line and counted outcome, and the pin of the unchanged cases. |

Overlap check (AGENTS §3b): `0100` is touched by no other open PR; `cmd/core/confirmations_route.go` and `trustpg2` are #1637's own.

### What changed
(a)
- `migrations/0100_principal_suspension.sql`: `principal_suspend_t(p_principal text) RETURNS TABLE (o_newly boolean, o_at timestamptz)`: `suspended_by = session_user::text`, `suspended_at = now()` inside the function; a login that is not a tenant's admin emitter login is refused inside (42501, as before); `o_at` is the row's time (the first one on a replay). The CHECK on `suspended_by` is now `<> ''` (the login, not an `operator:` string). The verified operator is named in the Record event the caller appends in the same transaction (`SuspendedEvent.By`), not in the row.
- `standing/suspend.go`: `Suspender` calls `SELECT o_newly, o_at FROM principal_suspend_t($1)`; it has **no clock any more** (`NewSuspender(logins, recorder, timeout)`): the time is the database's, as the confirmation rows' times are (A368).
- `platform/db/acl_matrix_test.go`: the signature in the ACL row is `principal_suspend_t(text)`.
- `standing/suspend_derive_test.go` (new) and `pg_test.go` (calls moved to the new signature; `world` keeps its `dsn`).
(b) chosen: **an explicit typed refusal, not a new key.** The key needs no change (two columns). The Record's actor is `<kind>:<id>` (A761), so changing how an id is carried would change the Record format and a contract; refusing explicitly changes neither.
- `trustpg2`: `ErrPrincipalColon` (it wraps `ErrRequestForm`, so every existing `errors.Is(..., ErrRequestForm)` still holds), returned by `Answer`, `NoteRefusal`, `RecordEvents.Received` and `RecordEvents.Refused` for a `:` in the principal or approver id. A `:` in a kind stays the plain form error.
- `cmd/core`: `ErrConfirmationPrincipalForm` (the store adapter maps `ErrPrincipalColon` to it, in `mapConfirmationError` and in `confirmationStores.NoteRefusal`); the route answers 403 `APPROVER_NOT_ELIGIBLE` with the fixed line `confirmation answer refused: principal id form`, counts the outcome `principal_form` (`recorded=false`), notes nothing and continues nothing; a refusal whose note fails for a `:` id is logged `confirmation refusal could not be recorded: principal id form` and counted `<outcome>/recorded=false`. No new metric name or label set: the outcome is one more value of the existing one.
- `standing/README.md`: one sentence for each of the two changes.

### Red-first
- (a) `8d2106e4d`: `go test ./orchestrator/portadapters/standing/` (shim) FAIL, assertions: `suspended_by "operator:op_synthetic_1", want the admin login "record_emitter__ten_aa_..."`; `suspended_at 2020-01-01 ... is not the database's time between 2026-12-23 14:52:38.795879 and ...38.804115`; `signatures [principal_suspend_t(text,text,timestamp with time zone)], want exactly principal_suspend_t(text)`; `function principal_suspend_t(unknown) does not exist`.
- (b) `a8c3011be`: `trustpg2_test` fails to build (`undefined: trustpg2.ErrPrincipalColon`) and `cmd/core` fails to build (`undefined: ErrConfirmationPrincipalForm`). A build failure is the red here because the typed errors do not exist; the behaviour they pin was seen only as the 503 above. Said plainly: this red is not an assertion failure.

### Hand mutants (edit applied, test run, file restored)
(a) `go test ./orchestrator/portadapters/standing/`:
| # | Edit | Observed |
|---|---|---|
| A1 | `suspended_by` from a constant `'operator:op_forged'` | `suspended_by "operator:op_forged", want the admin login` |
| A2 | `now()` replaced by `'2020-01-01'` | `suspended_at 2020-01-01 ... is not the database's time` |
| A3 | the admin-login refusal disabled (`IF false`) | `another emitter: ... new row violates row-level security policy ..., want the function's own refusal` (SURVIVED the first run: row security still refused it with 42501; the test now demands the function's own message) |
| A4 | EXECUTE also to `trust_rw` | `EXECUTE for trust_rw is true (<nil>), want false` |
| A5 | `o_newly` always true | `a replay: new true ...`; `... Newly:true ... with 2 events` |
| A6 | `o_at` is `now()` not the row's | `a replay: new false at ... (first ...)` |
| A7 | CHECK `suspended_by <> ''` removed | `a row with no suspending login was stored` |
| A8 | the event's time left zero | `the result's time ... and the event's [{... 0001-01-01 ...}] are not the row's` |
| A9 | the event appended on a replay too | `Newly:false ... with 2 events` |
| A10 | the time read-back not filtered by tenant | SURVIVED, equivalent: the SELECT policy of `principal_suspension` for the admin login already limits the read to its tenant |
(b) the `Colon|PrincipalForm|...` tests of `trustpg2` and `cmd/core`:
| # | Edit | Observed |
|---|---|---|
| B1 | `Answer`'s colon check removed | `approver "prn:2": <nil>, want ErrPrincipalColon` (the answer was stored) |
| B2 | `NoteRefusal`'s colon check removed | `principal "a:b": recorded false, ... violates check constraint "confirmation_refusal_noted_principal_id_check", want ... ErrPrincipalColon` |
| B3 | `Received`'s check removed | `Received: append CONFIRMATION_RECEIVED: record: actor "approver:prn:2" is neither <kind>:<id> ...` |
| B4 | `Refused`'s check removed | `Refused: ... actor "approver:prn:2" is neither ...` |
| B5 | route case for the principal-form error disabled | `503 ... DEPENDENCY_UNAVAILABLE, want 403 APPROVER_NOT_ELIGIBLE` |
| B6 | route notes the refusal (`note=true`) | `metric [principal_form/recorded]`; `1 notes after a refusal that cannot be recorded` |
| B7 | `mapConfirmationError` case removed | `ErrPrincipalColon -> trustpg2: the request or answer is not in the contract's form ...` |
| B8 | `confirmationStores.NoteRefusal` returns the raw error | `NoteRefusal of a principal with a colon: false trustpg2: ... want the route's principal-form error` |
| B9 | route's `noted` generic line only | `log "...could not be recorded"... want the line that names the reason` |
| B10 | route answers 503 for the principal-form error | `503 ... want 403 APPROVER_NOT_ELIGIBLE` |
| B11 | `ErrPrincipalColon` no longer wraps `ErrRequestForm` | `want ErrPrincipalColon (an ErrRequestForm)` |
`:` key pin (`TestAPrincipalWithAColonIsSuspendedAsItselfAndNothingElse`): S1 `split_part(p_principal, ':', 1)` in the read: `Suspended("grp:prn_apr") = false, want true`; S2 `LIKE s.principal_id || '%'`: `Suspended("grp:prn_apr:x") = true, want false`; S3 `principalRe` without `:`: `the principal is not an identifier`; S4 `split_part` on the write: `cannot scan NULL into *time.Time`; S5 primary key on `principal_id` alone: `no unique or exclusion constraint matching the ON CONFLICT specification`. All killed.

### Commands and results (Go 1.24.13, CI gofmt first on PATH, shim for the DB tests, reverted before staging)
- `go test -race -count=1 ./orchestrator/portadapters/standing/ ./orchestrator/portadapters/trustpg2/`: ok, ok.
- `go test -race -count=1 ./cmd/core/` (whole package): ok (192 s).
- `go test -race -count=1 ./platform/db` (full, shim): the six known environment failures only (the same six names as on #1622 and #1628).
- `go test -count=1 -run 'TestEveryTenantTable|TestEveryMigration' ./platform/db`: ok.
- gofmt clean, `go vet ./cmd/core ./orchestrator/... ./platform/db`, golint `[]`, `tools/lint/run.py` `lint OK`, neutrality guard exit 0.

### What is not done, and what needs a decision
- A refusal of a principal with a `:` is not a Record event: the actor cannot carry it. It is a log line and a counted outcome (`principal_form`). If the Record must show it, the Architect must say how the id is carried (a contract change); I did not invent that.
- The suspension row now names the login, not the person. The person is in the Record event, which is not yet built (the open request for EL in this file). Until it is, a suspension names no operator anywhere durable except the Record event the `Recorder` double stands in for. If the row must name the person, the verified operator would have to be a parameter again, which the ruling forbids; the Architect should confirm this reading.

### Index rows to add
- `services/core/migrations/README.md` ledger: `0100`'s entry now reads: `principal_suspend_t(principal)` takes no operator and no time; `suspended_by` is `session_user`, `suspended_at` is `now()` (TRU-25, A1836).

## 2026-12-24 · waiver wording (A1895, interim)
Free text only, no behaviour change: the merged #1622/#1628 wording changes, plus the evidence-record README, `synthetic/modes/README.md` and the comments of `evidence_test.go` now say the committed capability evidence record is the only route to GOVERNED on a real tenant and there is no waiver. Dated sections above (including the mutant M16 text, which quotes the old refusal message) are history and are not rewritten. The `founder_waiver` contract property is untouched.
