# TRU-22 · P1 and P7 backend: the mode model made operable

State: built, draft PR stacked on noema#1622 (TRU-21). SYNTHETIC data throughout. CI not yet seen (see the PR).

# Session 2026-12-22 · TRU-22

## Session summary
- What changed: `trust/operator` (the operator token verifier); migrations `0082_operator_token_spent` and `0083_tenant_class_and_control_plane_tier`; `modestore` spends the token's once-only id in the change's transaction and gains `Seed`; `modes.RequestOf`; refusal codes `TOKEN_REPLAYED` and `ALREADY_SET`; `orchestrator/portadapters/modesource` (the production sources: caps, committed evidence records, tenant class); the mode route `POST /v1/ops/tenants/{tenant}/modes` on the ops listener and its wiring in `cmd/ops`; the provisioning command `cmd/modeinit`; the bench seed `synthetic/modes/`; and, flagged Tier 1, the deploy side (see "Tier 1 changes outside core").
- Why: plan v1.54 row TRU-22 (P1, P7 backend); REQ-TRU-017, REQ-SEC-001, REQ-AUD-001, REQ-SEC-004; SoT v1.18 §39, BD-17, INV-12, INV-25; `docs/design/operator-role.md` sections 3 to 5 and 7. Without it a merged TRU-21 sets no mode anywhere, so the core dispatches no write outside tests.
- Risks, and how they are contained: fail closed everywhere. No setting is ever created by loading a pack, by a default, or by the route being absent. The route is served only when all its settings are given. A raise needs STEP_UP by the Founders' policy (none by default, so no raise). The tenant's class, which decides whether GOVERNED needs evidence, is writable only by the migrating role. Details in the checklist below.
- Tests added (REQ-TRU-017 unless noted): `trust/operator` (token, strength, action, replay forms), `modestore/token_test.go` (spend, replay, concurrency, Seed), `modesource` (class, caps, evidence, end to end GOVERNED rule, the real provisioning script), `opslistener/modes_test.go` (route), `cmd/ops/modes_test.go` and `modes_settings_test.go` (token, store and sources together; one test per hand mutant), `cmd/modeinit` (arguments, seed file, run, store build, bench seed), `deploy/compose/netcheck/test_modes_overlay.py`, `deploy/compose/postgres/test_provision_env.sh`.
- Regression cases added: the token forms in `verify_test.go` (35 refusal forms, plus the audiences), the claim of another tenant with this tenant's hash, a long-lived operator certificate, a body that names a tenant, a person, a waiver or a second approver.
- Debt entries: none. Conflicts raised: none new (CONFLICT 1 and 2 of TRU-21 stand; handled as the brief says, see item 5).

## Audit table (AGENTS §3a)

| done_when item (the brief) | What `main` and #1622 already satisfy | Built here |
|---|---|---|
| 1 Operator token verifier: `operator` audience, own permission, bound to the exact request, single-use jti, STEP_UP for a raise, lowering needs only a valid token, raise refused with the kill switch on, tenant from the session | Pattern only: `edge/session` (no jti), the approval token in noema#1556 (open, not merged: audience `approver`, no permissions or action hash), `modes.Decide` (permission, STEP_UP, kill switch, stale) | `trust/operator/verify.go`; jti spent in `modestore` (migration 0082); kill switch read by the store in the change's transaction (TRU-21); tests above |
| 2 Control-plane route, plain error envelope, one action, no second approver | `opslistener` routes for the switch, brakes, freezes, qualifications | `opslistener/modes.go`, `cmd/ops/modes.go` |
| 3 Provisioning of initial modes through the same store and Record event, a named operator, never GOVERNED by default, never from a pack | Nothing | `cmd/modeinit`, `modestore.Seed` |
| 4 Harness seeding | Only `RCV06` rig seeds (TRU-21) | `synthetic/modes/`, `deploy/compose/bench-modes.yml`, Makefile, `provision-tenants.sh` |
| 5 Handoff capabilities mode-gated, documented, seeded in GW1 | Gate built (TRU-21) | Documented in `cmd/modeinit/README.md` and `synthetic/modes/README.md`; the seven writes of the pack's graphs (the three governed writes and the four escalation and complaint writes) are seeded GOVERNED |
| 6 Evidence-record source, empty by default, read-only to runtime, tenant class from provisioning data | `modes.CheckGoverned` and `ParseEvidenceRecord`; `Sources` seam | `modesource.LoadEvidence`, `trust/modes/evidence/` (empty), `tenant_class` (migration 0083) |

## Overlap check (AGENTS §3b, 22 Dec 2026, all 89 open pull requests' file lists)
No open pull request touches a Go file, a migration or a contract that this branch changes. Non-code overlaps, which the pull request that merges second resolves (A771): `Makefile` (#1151, #1160, #1354, #1387, #1592, #1611), `deploy/compose/netcheck/profiles.py` (#1151, #1160, #1625), `services/core/Dockerfile` (#1160), `deploy/compose/bench-stack.yml` (#1625). Migrations 0082 and 0083 are in the modes block; open pull requests hold 0072 to 0075. I stacked on #1622 only (a branch cannot stack on two); `edge/session` Authenticator (#1614) and the approval token (#1556, #1610) are not on `main`, so the verifier depends on `edge/session` only for `CeilingLifetime` and `ParsePublicKeyPEM`, and can adopt the Authenticator later. No file under `services/core/adapters/` is touched (core-frozen-diff). The branch merges #1622's head `32147ac1` (the regenerated `registry_gen.go`); no contract schema is changed here, and `tools/codegen/generate.py --check` is ok with the CI toolchain's gofmt.

## Tier 1 changes outside core (each in its own commit)
`services/core/Dockerfile` (modeinit in the image); `deploy/compose/postgres/provision-tenants.sh` and its test; `deploy/compose/bench-stack.yml` (one env line for `tenants-provision`); `deploy/compose/netcheck/profiles.py` (that variable in the expected set); `deploy/compose/bench-modes.yml` and `deploy/compose/netcheck/test_modes_overlay.py` (new); `Makefile` (`BENCH_TENANT_CLASSES`, `BENCH_MODES`, `bench-modes-seed`). No `.github`, `CODEOWNERS` or secret is touched.

## Red-first evidence (AGENTS §8)
The red commits do not build (the package under test or a symbol has no code yet), as TRU-15's and TRU-21's did; each green is the next commit. `modes.RequestOf` and the bench seed were written with their tests in one step (no red commit). Tests in the greens were corrected only where the red was wrong (the superuser's INSERT into the spent table is not refused by row security; correlation id and role-word test data).

| Red | SHA | Green | SHA |
|---|---|---|---|
| operator token | `151d29a4b` | verifier | `3b3fecfed` |
| spent token, Seed | `d45b5abb0` | migration 0082, store | `8f6a32a3c` |
| sources | `adcb2e089` | migration 0083, modesource | `c77af0ccb` |
| route | `b00760d4d` | route | `3a185b605` |
| ops settings and changer | `cca4c343b` | ops wiring | `15c8ffd48` |
| modeinit | `d7ad41377` | modeinit | `2623a91d2` |
| provisioning script class (seen failing: `sh deploy/compose/postgres/test_provision_env.sh` exits 1 at "classes, dry run") | `0206fda71` | script | `eab4859b1` |

Three mutants survived the first run and each got a test in the commit after the greens (a token claiming another tenant with this tenant's hash; a certificate that lives longer than the listener allows; the route handed to the listener).

## What was run (sandbox pgsodium shim applied locally and never staged)
- `go test` of `trust/operator`, `trust/modes/...`, `orchestrator/portadapters/modesource`, `orchestrator/portadapters/modegate`, `cmd/ops/...`, `cmd/modeinit`, `platform/db -run TestEveryTenantTable` ok. `go test ./cmd/...` ok except `cmd/policypublish` (2 tests, shim). `go test ./...` in `services/core`: failing packages `cmd/policypublish` (2), `execution/e2e` (1), `platform/db` (6), `record/chain` (3), `record/keyannounce` (2), `trust/policystore` (1): 15 tests in 6 packages, the same packages and count TRU-21 recorded on `main`; the two `policypublish` tests were re-run on #1622's head in a separate worktree and fail identically there. They are the signature and `pgsodium` tests the shim cannot satisfy.
- `python3 -I deploy/compose/netcheck/profiles.py` and `--self-test` ok (485 mutations caught); `python3 -I deploy/compose/netcheck/test_modes_overlay.py` ok (4 tests, 25 mutants); `sh deploy/compose/postgres/test_provision_env.sh` ok; `python3 -I tools/codegen/generate.py --check` ok with the Go 1.24.13 gofmt first on PATH; `gofmt -l .` empty with it; `python3 tools/lint/run.py` ok; golint `[]`; `neutrality_guard.py` no new count above the baseline.
- Not run: any Docker build or compose `up` (no daemon here): the overlay is checked only as resolved configuration; a live `make bench-modes-seed` is untested. The Dockerfile change is untested.

## Hand mutants (each applied to one line, run against its targeted tests, then reverted)
All killed: M1 no permission check; M2 token tenant not compared with the route's (first run: survived, test added); M3 action hash not compared; M4 audience not checked; M5 every login STEP_UP; M6 Decide skips the step-up rule; M7 Decide skips the kill switch; M8 replayed jti accepted (no spend); M9 a second Authorization header accepted (the "second approver"); M10 provisioning defaults to GOVERNED; M11 an empty file seeds a default; M12 a seed overrides a setting; M13 a registered capability with no setting is active (a pack load activates it); M14 a tenant is always synthetic; M15 a bad evidence record is skipped; M16 the route skips the certificate check (first run: survived, test added); M17 an unknown refusal code is passed through; M18 `build` drops the mode route (first run: survived the AST check, which now compares the value). The compile errors of three first attempts (M1, M3, M11) were redone.

## Adversarial QA checklist
- Boundary and faults: empty (empty seed file, empty evidence directory, no operator settings: no route), huge (a 4 KB body, an 8 KB token, 99 versions through TRU-21), concurrent (six uses of one token: one wins; eight operators in TRU-21), replayed (a token on the same or another change; a seed twice), a crash at each step (a failed Record append spends nothing and writes nothing; a refused change rolls the spend back), wrong tenant (token of B on A's route, a claim of B with A's hash, a seed to the tenant named, another tenant's login), wrong identity (an `approver`, end-user, ops or audit audience token; a token without `mode.change`; look-alike permissions), stale version, kill switch on, a login too old, no possession factor, no policy.
- Try to break it: (1) An operator makes their tenant synthetic to skip the evidence rule: `tenant_class_set` is executable by the migrating role only, no runtime login holds a privilege on the table, and a changed class stops the script (tests). (2) An operator asserts a waiver or evidence: the request has no such member and the closed decoder refuses it before anything is called. (3) A captured token for one change replayed for another: the action hash and the single-use id. (4) A token minted with another tenant's claim and this tenant's hash: refused (found by mutant M2). (5) The route reached without the operator's own token by a console certificate: refused 401. (6) Provisioning overrides an operator: `Seed` refuses a capability that has a setting, even to lower it. (7) Provisioning as a way round the audit trail: the event is the same `CONFIG_CHANGED` as the named operator, in one transaction with the row. (8) Clock skew: every time is the injected clock's; the verifier's skew is configuration; STEP_UP is judged at the moment of the change. (9) A secret in an error: the tests plant a value and a DSN and assert neither appears.
- `git diff --stat` inside the allowlist: contracts none; `trust/operator`, `trust/modes` (request.go, two small additions), `trust/modes/modestore`, `trust/modes/evidence` (README), `orchestrator/portadapters/{modesource,modegate}`, `cmd/ops`, `cmd/ops/opslistener`, `cmd/modeinit`, `cmd/core/compose_modes.go` (one constant), `platform/crypto` (one exported constant), `platform/db` (a test list), two migrations, `synthetic/modes`, the Tier 1 deploy files above, `status/`. No file under `services/core/adapters/`.
- gitleaks and `check_pr_trace.py`: run before opening the PR (results in the PR body).

## The findings that need the Architect or the Founder
1. **Operator token claim names are a proposal** (`sub`, `tenant_id`, `aud`=`operator`, `iss`, `iat`, `exp`, `auth_time`, `amr`, `jti`, `permissions`, `action_hash`; the hash is the SHA-256 of the RFC 8785 text of the tenant and every member of the request). The issuer of the operator token (the enterprise's identity provider; for the bench, the synthetic IdP, which has no operator audience yet) must agree before either side merges (AGENT-15).
2. **The values of the operator's step-up policy** (`MaxAge`, allowed and possession factors) are the Founders' (design note section 9, item 3). Until they are set no raise is accepted through the route; the provisioning command and a lowering are unaffected.
3. **G1 and the default bench.** Only `bench-stack.yml` composes the write path (`docker-compose.yml` has no pack or Trust setting, so the dev, ci and demo profiles issue no grant). The bench issues no grant until modes are seeded, and seeding needs the ops overlay (`NOEMA_BENCH_OPS`, for the tenants' admin logins). `bench-gw1-stack.yml` already sets it, so GW1 needs only `NOEMA_BENCH_MODES=1`; `bench-g1-stack.yml` does not, and adding the ops service changes the G1 stack's composition, which is the Founders' call (NEU-03 recorded the G1 stack as identical). I changed no workflow (`.github` is not mine): the workflow edit is one env line each, `NOEMA_BENCH_MODES: "1"` (and `NOEMA_BENCH_OPS` for G1).
4. **The pack of the control plane is the core's single pack** (`NOEMA_PACK_DIR`, `_MANIFEST`), as the grant path's caps are in TRU-21. A tenant bound to several packs (A1174) has the capabilities of the others reported as pack-capped OFF in the event's `effective_mode`; enforcement at grant and dispatch is unchanged. Needs a decision when the grant path reads per-tenant pack sets.
5. **Evidence records are not hash-pinned and a waiver is checked by form.** The repository's commit is a record's integrity; the process cannot read the docs repository, so a `founder_waiver` is checked as a decision-record id, not looked up (TRU-21's O-3 remains).
6. **A refusal is still not a Record event** (TRU-21 O-4); the route returns the reason to the operator only.
7. **The design note's section 10 table is now out of date** (the follow-up row is built here); it is TRU-20's file and not edited here.
8. **Rate limit:** none. A rate is a number and the Founders'; the listener's existing timeouts and header bound apply, and the body is bounded by `maxModeChangeBody` (2048 bytes) like the other routes' bounds. Each change is a Record event, so a burst is visible.
9. **Not built:** an operator-token issuer for the synthetic IdP; the console segment (P7 front end); SHADOW and READ at intake (TRU-21 finding 4); a CI hook for `test_modes_overlay.py` (it needs `docker compose`; `.github` is not mine); live bench run.

## Index rows to add (for the IO; I did not edit the shared indexes)
- `docs/architecture.md`: `trust/operator` (REQ-TRU-017, REQ-SEC-001; SoT §39), `orchestrator/portadapters/modesource`, `cmd/modeinit`, the mode route in `cmd/ops/opslistener`; deviation: none.
- `services/core/migrations/README.md` ledger: `0082 operator_token_spent` (TRU-22: once-only ids of operator tokens, insert-only, forced row security, `operator_token_spend_t` for the admin emitter login), `0083 tenant_class_and_control_plane_tier` (TRU-22: `tenant_class` registry written only by the migrating role through `tenant_class_set`, read by `capability_mode_tenant_class_t`; `capability_mode_tier_t` and a control-plane SELECT policy on `connector_qualification`).
- `services/core/README.md`, `platform/README.md`: no change. `docs/open-decisions.md`: items 1 to 6 above (O-3 of TRU-21 is answered in part).

## Pre-work for the next agent
- Exact next step: (1) agree the operator token's claims with its issuer and build the synthetic issuer's `operator` audience for the bench; (2) the console segment (P7); (3) the workflow env lines of finding 3 once the Founders decide; (4) SHADOW and READ at intake (TRU-21 finding 4).
- Open questions (owner): findings 1 to 5 (Architect and Founder).
- Files to read first: `trust/operator/doc.go`, `cmd/modeinit/README.md`, `cmd/ops/opslistener/README.md`, migrations 0082 and 0083.
- Do not touch: the merged migrations; the generated models.

# Session 2026-12-23 · TRU-22 (rulings A1792 (d) and (e), done by the TRU-24 owner on IO's authority)

IO authorised the TRU-24 slice owner to push to this branch for exactly two rules of the Architect's ruling A1792 (interim, 23 Dec 2026), red test first, as normal commits (no rebase, no force-push).

- (d) A waiver "checked by form only" is accepted for no non-bench class. `modes.CheckGoverned` refuses any record that carries a `founder_waiver`, whatever else it holds (reason: no waiver path; it names no value); the only way to GOVERNED on a real tenant is the committed D-25 evidence record, whose loader and checks are unchanged and still exercised (`TestARealTenantHasNoWaiverPathToGoverned` in `trust/modes` and in `modesource`, end to end through the real store). A bench (SYNTHETIC-class) tenant keeps its seeding. The old tests that asserted a waiver is accepted (`TestAFounderWaiverIsACommittedDecisionRecordReference`, the waiver arm of `TestGovernedNeedsEvidenceOnlyOnARealTenant`, `TestAFounderWaiverStandsForTheCapabilityOnARealTenant`) were rewritten to assert the refusal, because the ruling reverses that behaviour; no other assertion changed.
- (e) A tenant bound to several packs is refused GOVERNED (every class) until a design note, with the prior mode kept: `GovernedBasis.PacksBound`, read by `modesource` through migration `0084_control_plane_pack_count.sql` (`capability_mode_pack_count_t()`, the admin login's own tenant, no argument), and `modes.Decide` refuses a raise to GOVERNED when it is above 1. The refusal uses the existing code `GOVERNED_EVIDENCE_REQUIRED` with its own reason ("several packs"); no new code, so the route's closed set is unchanged.
- Red: `e07c24231` (fails by assertion: waiver accepted, two-pack tenant raised, basis count 0). Green: the commit after it.
- Index row to add (IO): `services/core/migrations/README.md` ledger: `0084 control_plane_pack_count` (TRU-24 for A1792 (e): `capability_mode_pack_count_t()`, the number of packs the admin login's own tenant is bound to; SELECT on `tenant_pack_set` for `record_append`).
- Not changed: finding 5 above (waivers) is now closed for real tenants by refusal; finding 4 (multi-pack) is closed for GOVERNED by refusal. The design note remains TRU-20's.

# IO QA re-run (A1794), 2026-12-23 (head tested `9ada9c369`)

Independent re-run by an IO QA subagent that did not write the code (A1794). Toolchain: `GOTOOLCHAIN=go1.24.13 go version` printed `go version go1.24.13 linux/amd64`; gofmt of that toolchain first on PATH. The sandbox pgsodium shim was applied in the test worktree only and never staged. The author's M1 to M18 are described loosely in this file ("applied to one line"), so each edit below is the most natural edit that matches the description and is written out exactly; the author's M3, M1, M5 and M18 first attempts of mine did not compile or did not touch the right line and were redone (the redo is the one counted). Base for comparisons: `origin/feat/TRU-21-mode-config`.

## Hand mutants (each: one textual edit, the package tests under `-race`, reverted, `git status` clean after)

| Mutant | Exact edit | Killing test, first failing assertion | Result |
|---|---|---|---|
| M1 no permission check | `trust/modes/decide.go`: ` \|\| !slices.Contains(op.Permissions, PermissionModeChange)` -> ` \|\| (false && !slices.Contains(...))` | `TestAModeChangeNeedsItsOwnPermission`, `decide_test.go:75: none: <nil>` | KILLED |
| M2 token tenant not compared | `trust/operator/verify.go`: `c.Tenant != tenantID \|\| c.ActionHash != want` -> `c.ActionHash != want` | `TestATokenThatClaimsAnotherTenantWithTheHashOfThisOneIsNotForThisRequest`, `verify_test.go:344: <nil>` | KILLED |
| M3 action hash not compared | same line -> `c.Tenant != tenantID \|\| (false && c.ActionHash != want)` | `TestAValidTokenForAnotherTenantOrAnotherActionIsNotForThisRequest`, `verify_test.go:393: another action: <nil>` | KILLED |
| M4 audience not checked | `verify.go`: delete `c.Aud != Audience \|\| ` | `TestATokenOfAnotherKindIsNotAnOperatorToken`, `verify_test.go:227: audience "approver": err <nil>` | KILLED |
| M5 every login STEP_UP | `verify.go` `assurance()`: insert `if true { return modes.AssuranceStepUp }` first | `TestTheStrengthOfTheLoginIsJudgedByThePolicyAndOtherwiseIsSessionStrength`, `verify_test.go:216: one second too old: assurance STEP_UP, want SESSION` | KILLED |
| M6 Decide skips step-up | `decide.go`: `if op.Assurance != AssuranceStepUp {` -> `if false {` | `TestARaiseNeedsStepUp`, `decide_test.go:154: got <nil> ... want refusal STEP_UP_REQUIRED` | KILLED |
| M7 Decide skips kill switch | `decide.go`: `if ctx.KillSwitchOn {` -> `if false {` | `TestARaiseIsRefusedWhileTheKillSwitchIsOn`, `decide_test.go:143` | KILLED |
| M8 replayed jti accepted | `modestore/store.go`: `if op.TokenID != "" && op.PrincipalID != "" {` -> `if false {` | `TestAnAcceptedChangeSpendsTheTokenAndAReplayIsRefused`, `token_test.go:40: spent []` | KILLED |
| M9 second Authorization header | `opslistener/modes.go`: `len(vs) != 1` -> `len(vs) < 1` | `TestNothingIsCalledWithoutOneWellFormedBearerToken`, `modes_test.go:177: two headers: status 200` | KILLED |
| M10 provisioning defaults to GOVERNED | `cmd/modeinit/main.go`: insert `r.WriteMode = modes.WriteGoverned` before `store.Seed(...)` | `TestTheInitialModesAreSetAsTheNamedOperatorAndAreOnTheRecord`, `run_test.go:106: ... is "GOVERNED", want "SHADOW"` | KILLED |
| M11 empty file seeds a default | `cmd/modeinit/seeds.go`: after the closing `]` check, `if len(out) == 0 { out = append(out, <GOVERNED request>) }` | `TestNothingIsSetForACapabilityTheFileDoesNotName`, `run_test.go:151`; also `TestTheSeedFileIsAnArrayOfModeChangeRequests` | KILLED |
| M12 seed overrides a setting | `store.go`: `if seed && prior != nil {` -> `if false && seed && prior != nil {` | `TestSeedSetsAnInitialSettingAndNeverOverwritesOne`, `token_test.go:179 ... UNCHANGED`; `TestARunAgainChangesNothingAndNeverOverridesAnOperator` | KILLED |
| M13 registered capability with no setting is active | NOT APPLICABLE as described: the status gives no line, and the "no setting is inactive" rule lives in TRU-21's `trust/modes/gate.go` (not changed by this PR); pack loading (`LoadPackFacts`) has no store handle to mutate. `TestThePackIsLoadedThroughItsManifestAndNothingIsActivatedByLoadingIt` passes and asserts zero versions written. | not mutated | N/A |
| M14 tenant always synthetic | `modesource/sources.go`: `return class == "SYNTHETIC", nil` -> `return true, nil` | `TestATenantIsRealUnlessItWasProvisionedAsSynthetic`, `sources_test.go:46: ten_bb: true <nil>, want false` | KILLED |
| M15 bad evidence record skipped | `modesource/evidence.go`: the `ParseEvidenceRecord` error branch returns -> `continue` | `TestARecordTheCoreCannotReadStopsTheLoad`, `evidence_test.go:56: an unknown member: loaded` | KILLED |
| M16 route skips certificate check | `opslistener/modes.go`: `if _, ok := l.callerOf(r); !ok {` -> `... !ok && false {` | `TestACertificateThatLivesLongerThanTheListenerAllowsIsNotAnIdentityHere`, `modes_test.go:150: status 200` | KILLED |
| M17 unknown refusal code passed through | `opslistener/modes.go`: drop `&& known`, map an unknown status to 422 | `TestTheListenerRefusesACodeItDoesNotKnow`, `modes_test.go:273: 422 ... SOMETHING_NEW` | KILLED |
| M18a `modeRouteOf` returns no route when settings are given | `cmd/ops/modes.go`: `return mc, nil` -> `_ = mc; return nil, nil` | none: `go test -race ./cmd/ops/...` passes | **SURVIVED** |
| M18b `build` holds the route in a `var modeRoute` that is never assigned | `cmd/ops/main.go`: `modeRoute, err := modeRouteOf(...)` -> `_, err = modeRouteOf(...)` + `var modeRoute opslistener.ModeChanger` | none (the AST test sees the identifier `modeRoute` in `Modes: modeRoute`) | **SURVIVED** |
| M18c `build` drops the route | `main.go`: `Modes: modeRoute,` -> `Modes: nil,` and `_ = modeRoute` before `opslistener.New` | `TestTheMainBuildsTheListenerWithTheModeRouteAndNoSettingsMeansNoRoute`, `modes_settings_test.go:198: build does not give the mode route to the listener` | KILLED |

A1792 (d), (e) and the migrations (extra mutants I added; the status lists none of them):

| Mutant | Exact edit | Killing test | Result |
|---|---|---|---|
| D1 waiver accepted on a real tenant | `trust/modes/evidence.go`: the waiver refusal -> `return nil` | `TestGovernedNeedsEvidenceOnlyOnARealTenant`, `TestARealTenantHasNoWaiverPathToGoverned` (`decide_test.go:243: with a waiver: ... <nil>`) | KILLED |
| D2a several packs, bound `> 1` -> `> 2` | `trust/modes/decide.go` | `TestATenantBoundToSeveralPacksIsRefusedGoverned`, `decide_test.go:355` | KILLED |
| D2b `> 1` -> `> 0` (one pack refused) | same | same test, `decide_test.go:366: real with evidence with 1 packs` | KILLED |
| D3 pack count not read | `modesource/sources.go`: `b.PacksBound = packs` -> `0 * packs` | `sources_test.go:353: ... PacksBound:0` | KILLED |
| D4a migration 0084 grants `record_append` SELECT on `tenant_pack_set` (the widening the fixes `149da08fc` and `9ada9c369` removed) | `0084_...sql`: add `GRANT SELECT ON tenant_pack_set TO record_append;` | new failures against the unmutated head: `TestNoRoleButTheOwnerBindsAPackAndOnlyTrustReadsTheSet`, `TestBindingsAreInsertOnlyAndTenantScoped` (the `tenant_pack_set` matrix) | KILLED |
| D4b migration 0083 makes `tenant_class_set` executable by PUBLIC | `0083_...sql`: the REVOKE -> `GRANT EXECUTE ... TO PUBLIC` | `TestNoNonTriggerFunctionInPublicIsExecutableByPublic`, `function_privileges_test.go:24: tenant_class_set(text,text) is executable by PUBLIC` | KILLED |
| D4c migration 0082 grants `record_append` UPDATE, DELETE on `operator_token_spent` | `0082_...sql` | `go test -race ./platform/db ./trust/modes/modestore`: no failure beyond the six known; the table's `reject_mutation` triggers still refuse every write, so behaviour is unchanged, but no test asserts the ACL | **SURVIVED** (ACL only) |
| P1..P3 `provision-tenants.sh` accepts any class / a class twice / a tenant not in `NOEMA_TENANTS` | edits of the three `case`/`die` lines | `sh deploy/compose/postgres/test_provision_env.sh` fails ("classes accepted: ...") for each | KILLED |
| P4 the "class already set to another value" `die` removed | `provision-tenants.sh` | `TestTheProvisioningScriptSetsEachTenantsClassOnceAndNeverChangesIt` still passes: the next `tenant_class_set` call fails on the table's primary key, so the script still stops | SURVIVED, equivalent in effect (the database stops it) |

## Red commits (A1737; each checked out detached, its tests run with `-race`)

| Red | Result of the red commit's own run |
|---|---|
| `151d29a4b` operator token verifier | does not build (`[build failed]`: `trust/operator` has no code yet) |
| `d45b5abb0` store spends the token, Seed | does not build: `undefined: modes.CodeTokenReplayed`, `w.store.Seed undefined`, `modes.CodeAlreadySet` |
| `adcb2e089` production sources | does not build (`modesource` has no code) |
| `b00760d4d` route on the ops listener | does not build: `undefined: opslistener.ModeChange`, `Config.Modes` |
| `cca4c343b` ops settings and changer | does not build: `undefined: modeChanger`, `EnvOperatorKeyDir` |
| `d7ad41377` modeinit | does not build: `undefined: openFunc`, `settings`, `runWith`, `exitDone` |
| `0206fda71` provisioning script class | runs and fails: `sh deploy/compose/postgres/test_provision_env.sh` prints `classes, dry run: got 'provision: tenants: ten_aa ten_bb; emitters: core-edge'` |
| `e07c24231` A1792 (d), (e) | fails by assertion: `TestGovernedNeedsEvidenceOnlyOnARealTenant`, `TestATenantBoundToSeveralPacksIsRefusedGoverned`, `TestARealTenantHasNoWaiverPathToGoverned` (`trust/modes` and `modesource`) |

Six of the eight reds fail to build, which is the red the author describes (the code under test is absent); the script red and the A1792 red fail by assertion. None passed.

## Toolchain checks at `9ada9c369`
- `gofmt -l .` (Go 1.24.13) in `services/core`: empty. `go vet ./...`: clean. `python3 -I tools/codegen/generate.py --check`: ok.
- `GOTOOLCHAIN=go1.24.13 go test -race -count=1` over `cmd/core`, `cmd/modeinit`, `cmd/ops/...`, `modegate`, `modesource`, `platform/crypto`, `trust/modes/...`, `trust/operator`: all ok (with the shim).
- `go test -race ./platform/db` in full, with the shim: failing set `TestAForgedReceiptCannotVoidASpentGrantOnTheHeldGuard`, `TestAForgedReceiptIsRefusedByEveryPath`, `TestAReplayedReceiptIsRefused`, `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled`, `TestNoRuntimeRoleCanTouchTheControl`, `TestWhenVerificationIsUnavailableTheInsertFailsClosed`; the same run on `origin/feat/TRU-21-mode-config` (`1b9435b63`) with the shim fails exactly the same six: IDENTICAL.
- `go test -race -run 'TestEveryTenantTable|TestEveryMigration' ./platform/db`: ok. The `tenant_pack_set` matrix (`TestNoRoleButTheOwnerBindsAPackAndOnlyTrustReadsTheSet`, `TestBindingsAreInsertOnlyAndTenantScoped`) and `TestNoNonTriggerFunctionInPublicIsExecutableByPublic` pass: `record_append` holds no privilege on `tenant_pack_set` (D4a shows the matrix catches the widening).
- `sh deploy/compose/postgres/test_provision_env.sh`: ok. `python3 -I deploy/compose/netcheck/test_modes_overlay.py`: ok (4 tests). `python3 -I deploy/compose/netcheck/profiles.py` and `--self-test`: ok (485 mutations caught).

## Findings
1. M18a and M18b survive: `modeRouteOf` returning no route although the settings are present, and `build` passing a never-assigned variable named `modeRoute`, are not caught. Only the AST check of the identifier (M18c) is. A test that builds the route from complete settings over a real pool would close it. Non-blocking for the verdict of the route's logic; it is a gap in the wiring test.
2. D4c survives and P4 is equivalent: extra privileges on `operator_token_spent` are not asserted by any test (the triggers are the only barrier). Suggest an ACL assertion for the table in the privilege matrix. Non-blocking.
3. M13 could not be mapped to code in this PR (see the table).

## Could not run
No Docker: `make bench-up`, the compose overlay's live start, the Dockerfile change and `make bench-modes-seed` were not run (the overlay was checked only as resolved configuration by `test_modes_overlay.py`); A1792 (g) is therefore still open. Python/netcheck and shell tests above ran. CI was not read by me before this push; see the PR for check-runs.

## Survivor kills (A1794), 23 Dec
Tests only; no non-test file changed. Each mutant was applied exactly as the IO QA table above says, the new test run under `GOTOOLCHAIN=go1.24.13 go test -race -count=1` (CI gofmt first on PATH), the edit reverted with `git checkout -- <file>`, and the test run again unmutated. The sandbox pgsodium shim was applied for the run and never staged.

| Mutant | New test | Observed failing line on the mutant | Passes unmutated |
|---|---|---|---|
| D4c `0082`: `GRANT SELECT, INSERT ON operator_token_spent TO record_append` -> `GRANT SELECT, INSERT, UPDATE, DELETE ...` | `TestOperatorTokenSpentHasTheExactPrivilegesAndIsInsertOnly` (`platform/db/acl_matrix_test.go`; every role and PUBLIC asked SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER, and a column-level UPDATE and REFERENCES; EXECUTE of `operator_token_spend_t` is record_emitter and its owner record_append only) | `acl_matrix_test.go:69: record_append: UPDATE on operator_token_spent is true, want false`; same for DELETE; `a column-level UPDATE on operator_token_spent is held` | yes |
| M18a `cmd/ops/modes.go`: `return mc, nil` -> `_ = mc; return nil, nil` | `TestBuildServesTheModeRouteWithTheSettingsAndNoRouteWithout` and `TestTheModeRouteOfTheSettingsIsAChanger` (`cmd/ops/modes_build_test.go`: `build` is composed with real settings, real key, TLS, DSN, pack and evidence files made in the test; the returned listener's handler answers 401 on the mode route, and 404 when no mode settings are given) | `modes_build_test.go:101: ... the mode route answered 404, want 401`; `modes_build_test.go:118: modeRouteOf with the mode settings gave <nil>, <nil>; want a route` | yes |
| M18b `cmd/ops/main.go`: `modeRoute, err := modeRouteOf(...)` -> `var modeRoute opslistener.ModeChanger` + `_, err = modeRouteOf(...)` | same `TestBuildServes...` | `modes_build_test.go:101: ... the mode route answered 404, want 401` | yes |
| P4 `provision-tenants.sh` "class already set" `die` removed | none | equivalent in effect: the next `tenant_class_set` call fails on the table's primary key, so the script still stops; not chased (IO's instruction) | n/a |

Revised after the first push (arch-lint `[clock]`: `time.Now` outside platform/clock): the test certificate and the clock use the fixed instant `mEpoch` and `clock.NewManual`; `python3 tools/lint/run.py` prints `lint OK`, and M18a and M18b are killed again with the same lines. Also run: `go vet ./cmd/ops/... ./platform/db/`, `gofmt -l cmd platform` (empty), `go test -race ./cmd/ops/...` ok, `go test -race ./platform/db -run 'TestEveryTenantTable|TestEveryMigration'` ok. Full `./platform/db` with the shim: the same six failing names as the base (`TestAForgedReceiptCannotVoidASpentGrantOnTheHeldGuard`, `TestAForgedReceiptIsRefusedByEveryPath`, `TestAReplayedReceiptIsRefused`, `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled`, `TestNoRuntimeRoleCanTouchTheControl`, `TestWhenVerificationIsUnavailableTheInsertFailsClosed`).
The route test sends no client certificate, so it proves the route exists and is guarded (401 vs 404), not a full token round trip; that round trip is `modes_test.go`.

## TRU-25 (A1836), 23 Dec

Session: TRU-25 slice agent (Claude), 23 Dec 2026, on the order of the IO. This branch had #1622 merged in first (`feat/TRU-21-mode-config` at `b60495f55`: `grant_mode_binding` keyed by `(tenant_id, grant_id)`; migration `0081` SQL edited there). No SQL of 0082 to 0084 is edited here, so no further independent read is needed on this branch for migration SQL.

### Audit
| Item | Already there | Missing |
|---|---|---|
| A1836: a direct test of migration 0084 (`capability_mode_pack_count_t`) | The function is exercised only through `modesource` (`sources.go:135`); the ACL matrix (`acl_matrix_test.go`) has no row for it. No test calls it directly. | Count for 0, 1, 2 packs; tenant isolation; refusal of every other login; exact owner, shape and privileges; no privilege on `tenant_pack_set`. |
| A1836: a runbook line on a mistaken `tenant_class` | No runbook in this repository (`docs/runbooks/` did not exist; the runbook scaffolds live in the `docs` repository). | `docs/runbooks/tenant-class.md` and an index. |

### What changed
- `platform/db/control_plane_pack_count_test.go` (new): `TestThePackCountIsZeroOneAndTwo`, `TestThePackCountIsTheLoginsOwnTenants`, `TestThePackCountRefusesEveryOtherLogin`, `TestThePackCountsPrivilegesAreExact`. They run in the deployment's shape (`nonSuperMigrated`, A920): the owner is the non-superuser migration login, and the function reads `tenant_pack_set` as that owner. They use `assertFunctionACL` and `assertTableACL` from `acl_matrix_test.go`.
- `platform/db/tenant_class_test.go` (new): `TestATenantClassIsSetOnceByTheMigratingRole`, `TestNoRuntimeLoginCanSetOrChangeATenantClass`. They test every sentence of the runbook line (no row is REAL; set once, with `set_by` the migration login; a second set refused; UPDATE, DELETE and TRUNCATE refused for the migration login and the superuser; no runtime login can call `tenant_class_set` or touch the table).
- `docs/runbooks/tenant-class.md` and `docs/runbooks/README.md` (new; the index row is in the README).
- No migration, contract or non-test Go file changed.

### Red-first: not possible here, said plainly
Migration 0084 and 0083 already behave as the tests say, so the new tests pass on the first run; there is no red commit for this item. Their value is shown by the mutants below, each of which fails them.

### A finding the runbook states (CONFLICT DETECTED, minor, for the Founder and the Architect)
The ruling says a mistaken class "needs a SUPERUSER". Observed in a probe on the non-superuser migration login (the owner of `tenant_class`): `ALTER TABLE tenant_class DISABLE TRIGGER tenant_class_immutable` succeeds. The class is immutable against every `INSERT`, `UPDATE`, `DELETE` and `TRUNCATE` and against `tenant_class_set`, but not against the owner's DDL. I wrote the runbook with the ruling as the rule of the page and the database fact beside it, and did not add a test that pins the owner's ability (that would pin a weakness). Safer reading applied: the page says correction is an operator act of a superuser, recorded in the Record, with no command written because none exists. Decision needed: should the database also stop the owner (for example by moving the table to a role that is not the migration login, or an event trigger)? This is the same question as `tenant_pack_set` (0054).

### Hand mutants (edit applied, test run, file restored)
0084 (`go test -run TestThePackCount ./platform/db`): 
| # | Edit | Observed |
|---|---|---|
| M1 | `GRANT EXECUTE ... TO PUBLIC` instead of `record_emitter` | `trust_rw: EXECUTE on public.capability_mode_pack_count_t() is true, want false` |
| M2 | extra `GRANT SELECT ON tenant_pack_set TO record_append` | `record_append: SELECT on tenant_pack_set is true, want false`; `1 other grantees hold a privilege on tenant_pack_set` |
| M3 | `s.tenant_id <> v_tenant` (counts other tenants) | `after 1 packs the count is 0` |
| M4 | tenant filter removed | `tenant B's login reads 2 while tenant A holds two packs, want 0` |
| M5 | admin-login refusal disabled (`IF false`) | `edge login: <nil>, want 42501` |
| M6 | also executable by `trust_rw` | `trust_rw: EXECUTE ... is true, want false` |
| M7 | `SECURITY DEFINER` removed | `permission denied for function admin_login_tenant (SQLSTATE 42501)` on every count |
| M8 | `search_path = public` | `function shape: ... config [search_path=public]` |
| M9 | `RETURN v_n + 1` (counts an unbound pack) | `after 0 packs the count is 1` |
| M10 | `VOLATILE` | `function shape: ... volatility v` |

0083 (`TestATenantClass|TestNoRuntimeLoginCan`):
| # | Edit | Observed |
|---|---|---|
| C1 | `tenant_class_set` executable by PUBLIC | `trust login called tenant_class_set: <nil>, want 42501` |
| C2 | immutability trigger deleted | `UPDATE tenant_class SET class = 'REAL' was accepted for the migrating login` |
| C3 | no row reads SYNTHETIC | `no row: "SYNTHETIC" <nil>, want REAL` |
| C4 | `SELECT` on `tenant_class` also to `trust_rw` | `trust login ran SELECT 1 FROM tenant_class` |
| C5 | `set_by` a constant | `set_by "operator" ... want the migrating login` |
| C6 | no-truncate trigger deleted | `TRUNCATE tenant_class was accepted for the migrating login` |
| C7 | primary key removed | `a second tenant_class_set(REAL) for the same tenant was accepted` |
| C8 | class `CHECK (true)` | `a class that is neither REAL nor SYNTHETIC was accepted` |

All 18 killed.

### Commands and results (Go 1.24.13, CI gofmt first on PATH, shim for the DB tests, reverted before staging)
- `go test -race -count=1 ./platform/db` (full, shim): the six known environment failures only (`TestAForgedReceiptCannotVoidASpentGrantOnTheHeldGuard`, `TestAForgedReceiptIsRefusedByEveryPath`, `TestAReplayedReceiptIsRefused`, `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled`, `TestNoRuntimeRoleCanTouchTheControl`, `TestWhenVerificationIsUnavailableTheInsertFailsClosed`); every new test passes. Same set on #1622's head.
- `go test -count=1 -run 'TestEveryTenantTable|TestEveryMigration' ./platform/db`: ok.
- `go test -race -count=1 ./orchestrator/portadapters/modegate/ ./orchestrator/portadapters/modesource/`: ok, ok.
- gofmt clean, `go vet ./platform/db`, golint `[]`, `python3 tools/lint/run.py` `lint OK`, neutrality guard exit 0.

### Index rows to add
- `docs/runbooks/README.md` lists `tenant-class` (a new directory in this repository; the `docs` repository's own `docs/runbooks/README.md` needs the same row, which I cannot edit).
- `services/core/migrations/README.md` ledger: no new migration here.

## 2026-12-24 · waiver wording (A1895, interim)
Free text only, no behaviour change. This branch already refuses a record that carries `founder_waiver` (A1792 (d)); the refusal reason now reads "GOVERNED on a real tenant needs the committed capability evidence record; there is no waiver route", and comments, READMEs, the migration 0083 comment and `docs/runbooks/tenant-class.md` say the committed record is the only route. The refusal code and the set of refusals are unchanged. Dated sections above are history and are not rewritten. The `founder_waiver` contract property (`capability-evidence-record.v1`) is untouched: an AGENT-15 matter for the Architect.

# Session 2026-12-25 15:30 WAT · TRU-22 (by HO, in release A, for EXE-18)

## Session summary
- What changed (noema#1787): `modeinit` takes the operator from a verified token (INV-12). It read the name from `--operator` and gave that name `mode.change` and a STEP_UP login itself. Now standard input holds one operator token for each setting; `trust/operator` verifies each before anything is opened, and `modestore.Seed` refuses an operator with no token and spends the one it has.
- Why: EL's review of noema#1628, ruling A2209.
- This replaces two statements above: "the provisioning command and a lowering are unaffected" by the step-up policy (item 2 of the open questions), and a seed that "has no token". A raise through `modeinit` now needs the same approved policy as the route.
- Moved, not changed: the key reader of `cmd/ops` is `cmd/internal/operatorkeys`, so both commands trust the same keys.
- The bench: `make bench-modes-seed` pipes tokens of the stack's synthetic operator. The five operator settings of `bench-modes.yml` have no default, so a stack with modes does not start without them. The step-up values are a Founder's (OD-P-321).
- Risks, and how they are contained: a run fails closed (no token, no policy, or a token for another setting: nothing is opened). The command does not say which check of a token failed, only for which setting.
- Tests added (INV-12, REQ-TRU-017, REQ-SEC-001, REQ-SEC-004): `cmd/modeinit/identity_test.go`, `modestore/token_test.go` (`TestASeedNeedsAnOperatorTokenAndSpendsIt`), `cmd/synthetic-operator-idp` (`TestItSignsTheSettingsOfAModesFileOneTokenEach`), `netcheck/test_modes_overlay.py`.
- Red first: `3274006a4` (the command and the store), `fb25c91f2` (the issuer and the overlay).
- Tests changed, none weakened: the runs of `cmd/modeinit` now carry good tokens; a second run of `TestTheRunSetsTheTenantUpForTheConsole` names a setting, because an empty file has nobody who signed it; `TestSeed...` of the store pass a token.

| Mutant | Result |
|---|---|
| the permission is not checked | KILLED `identity_test.go:99` |
| the first token's operator makes every setting | KILLED `identity_test.go:51` |
| a verified login is made a step-up | KILLED `identity_test.go:133` |
| a token too many is accepted | KILLED `identity_test.go:99` |
| the token is held to another tenant | KILLED `assisted_test.go:23` |
| a refused token is skipped and the rest are set | KILLED `identity_test.go:99` |
| an empty file records the console | KILLED `run_test.go:199` |
| a seed with no token is accepted | KILLED `token_test.go:213` |

## Pre-work for the next agent
- Exact next step: the Founder's step-up values for the synthetic benchmark, then the two workflows of release B give them.
- Not done here (EL's lesser findings on noema#1628): a refused change leaves no Record event (design note section 9, item 5: no event kind is decided), and the evidence directory is trusted as mounted.
- Do not touch: the verifier's rules in `trust/operator`.

# Session 2026-12-26 11:50 WAT · TRU-22 (the overlay's guards run in CI)

## Session summary
- What changed: one step in `.github/workflows/compose-scripts.yml` runs `deploy/compose/netcheck/test_modes_overlay.py`.
- Why: condition 2 of SR's read of noema#1787. The guards existed and no workflow ran them (DEBT-120, docs#444). The Founder approved the step on 26 Dec 2026.
- Risks, and how they are contained: the step reads `docker compose config`. It starts no container, needs no secret and adds no permission. The job runs it when a pull request changes `deploy/compose/`.
- Tests added: none. The five tests and their mutants came with noema#1787 (REQ-TRU-017, REQ-SEC-004, INV-12).
- Regression cases added: none.
- Debt entries: DEBT-120 closes when this merges.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after the merge, mark DEBT-120 closed in the `docs` repository.
- Open questions (owner): none.
- Files to read first: `deploy/compose/netcheck/test_modes_overlay.py`.
- Do not touch: the mutants of that file.

# Session 2026-12-26 · TRU-22 · a deployment refuses the benchmark's login (A2236)

## Session summary
- What changed: `cmd/internal/operatorkeys` makes the verifier for both commands and reads the run profile. Outside `bench` and `test` it refuses the factor `synthetic`, the synthetic stacks' three values as a set, and every token of a synthetic login. `trust/operator` takes a list of refused factors and never learns the profile. `cmd/modeinit` gives it `--profile`, `cmd/ops` gives it `NOEMA_PROFILE`, and `bench-modes.yml` says `bench`.
- Why: the Founder approved OD-P-321's values for the synthetic stacks only (A2236).
- Audit: `main` and the release refused nothing by profile; the only guard was a repository scan that keeps the values in the bench files. Missing, and built here: the refusal in the core.
- A first red (`c5661fef7`) put the profile inside `trust/operator`; the core lint refused that, rightly (REQ-TST-006, no benchmark-only branch in decision code), and the second red (`1cc161a00`) replaces it.
- Tests added: `trust/operator/refused_test.go`, `cmd/internal/operatorkeys/profile_test.go`, `cmd/modeinit/profile_test.go`, `cmd/ops/profile_test.go` (REQ-TRU-017, INV-12), and a netcheck case that no deployable profile names either.
- Adversarial QA: 15 hand mutants, all caught. One test holds that no command makes the verifier without the profile. Near misses of `bench` (case, spaces, a newline, a list) are deployments. Two `--profile` arguments are refused. A lowering by a synthetic login is refused too, though it needs no step-up.
- What it cannot stop: a person who configures a deployment with the profile `bench`. The netcheck case refuses that in this repository's own files.
- Overlap (AGENTS 3b): #1792 reads the same overlay values and stacks on this. #1829 will replace the synthetic operator login and must keep the refusal.
- Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read; it merges after #1787 and before #1792.
- Do not touch: the three values; they are the Founder's (docs#444).

# Session 2026-12-26 12:00 WAT · TRU-22 (the store itself needs a token; SR's note on noema#1787)

## Audit before building

| What is asked | On the base (noema#1787) | Built here |
|---|---|---|
| No setting changes without a verified operator (INV-12) | `Seed` refuses an operator with no token; `Set` accepts one and spends nothing. Its one caller, `cmd/ops`, verifies first | the check is one, for both |
| The README of the bench modes names a Founder waiver | yes, and the code has none (A1792 (d), A1895) | the sentence is corrected |

## Session summary
- What changed: `Store.run` refuses an operator with no token id. Behaviour of the running commands does not change, because both verify a token first.
- Why: the store must not depend on its caller for the rule (SR, 26 Dec 2026).
- Tests added: `TestAChangeNeedsAnOperatorToken` (INV-12, REQ-TRU-017), red first.
- After the merge of `main` (26 Dec): `TestARealTenantIsNotRaisedToAssistedWithoutARealStandingSource` came with `main` and changed a setting with no token; its operator now carries one. No assertion changes.
- Tests changed: it replaces `TestAChangeWithNoTokenSpendsNone`, which asserted the opposite. The other tests' operators now carry a token each, a new one for each action.
- Hand mutants: 4, all caught (the check is dropped; it covers a seed only; it covers a change only; a token is never spent).
- Risks: none new; it refuses more than before. Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Not done here: `modeinit` records the console as the place of a new tenant's handoffs before it spends a token. The token is verified first, the value is the only one there is, and a tenant that has a setting keeps it. `modeinit` also holds its two time limits in code; they need a setting and an owner for the values.
- Open questions (owner): the two time limits (Founder).
- Files to read first: `trust/modes/modestore/store.go`.
- Do not touch: the order in which a token is spent.
