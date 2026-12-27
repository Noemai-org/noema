# TRU-RELEASE-2 · modes and approvals, one release (RELEASE 2a of the IO assignment of 24 Dec 2026)

State: built, draft PR stacked on noema#1625 (the signing release). SYNTHETIC data throughout. CI: read after the final push (see the PR). Nothing here is merged or approved.

# Session 2026-12-24 · TRU-RELEASE-2

## Session summary
- What changed: the six unmerged slices below were merged, in this order and with real merges (no rebase), into a branch cut from `origin/feat/SEC-20-ed25519-grants` (`45a725393`): #1612 (TRU-20 operator-role design, `b03349c1b`), #1622 (TRU-21 mode data model, `1374e9dc0`), #1628 (TRU-22 mode operability, `b0448182b`), #1610 (TRU-15 approval wiring, `0e7fa795b`; it carries the TRU-15 approval token branch `feat/TRU-15-approval-token`, which #1625 did not contain), #1629 (TRU-23 approval invariants, `ac208f28c`), #1637 (TRU-24 standing fails closed, `99f2754a5`). On top: one principal id format (migration `0102`, `platform/principalid`), the fail-closed tables, the typed principal-form refusal, and the test rigs of `main` that the merged branches require.
- Why: A2003 RELEASE 2; REQ-TRU-017, REQ-TRU-009, REQ-SEC-004, REQ-AUD-001; INV-12, INV-17, INV-03; A1787, A1833 (TRU-23 is a gate only when merged with TRU-24), A2008, A2023 to A2029.
- Risks, and how they are contained: see "Hostile read" and "Conflicts resolved".
- Conflicts raised: none (CONFLICT DETECTED not needed). Two flags below ("founder_waiver", the colon rule of A1836).

## Audit table (AGENTS §3a)

| done_when (A2003 RELEASE 2) | What the branches and `main` already satisfy | Built here |
|---|---|---|
| the six PRs together, overlaps with #1625 resolved in composition, worker ports, trust recorder | #1625 holds the Ed25519 signing; each slice is green alone on its own base | merges; 4 conflicts + `registry_gen.go` regenerated; see below |
| standing fails closed in the same merge as the approval invariants | #1629 (invariants, standing optional), #1637 (fail-closed route, grant path, start-up check) | `cmd/core/release2_failclosed_test.go` and `orchestrator/portadapters/trust/release2_failclosed_test.go`: no, failing, panicking, typed-nil, empty-valued and unknown-valued sources refuse every approval on the route and the grant path; the existing `TestAStartUpRefusalOrADoubtStopsTheCore` and `TestTheCoreDoesNotStartWithARealTenantInAssistedAndNoRealSource` are the start-up half |
| C2's notes: one principal id format across 0032, 0100, 0101 | each migration had its own (0032 and 0100: colon, `@`, 128; 0101: `@`, no colon, 128) | `platform/principalid` (the Record actor's id grammar), 0100 and 0101 edited in place (unmerged placeholders), new `0102` for 0032's tables, store and suspension entries use it; `principal_format_test.go` feeds 18 forms through every table and both store entries |
| C2's notes: the suspend function takes person and time from the session and the database, not its caller | TRU-25 (A1836) already made `principal_suspend_t(p_principal)` take the login (`session_user`) and `now()`; the verified operator is in the Record event | nothing to build; pinned by `TestTheRowTakesTheLoginAndTheDatabaseTimeNotTheCallers`, `TestTheSuspendFunctionTakesOnlyThePrincipal`, `TestOnlyTheTenantsAdminLoginMaySuspend` (the person in the row is the login, the operator is in the event; no route calls `Suspend` yet) |
| A2017 wiring (key and anchoring check at grant issuance) | `trust/keycustody` exists only on `feat/SEC-24-managed-key-service` (#1777, stacked on #1692, #1691, #1690) | NOT built, by instruction. TODO below |
| GOVERNED refusal for key custody only in the existing mode check | `modes.CheckGoverned` / `GovernedBasis` | NOT built (depends on the above). Rule recorded: it goes in `CheckGoverned` / `GovernedBasis` only, no second check |

## Overlap check (AGENTS §3b, 24 Dec 2026)
- Open PRs whose files overlap this release: #1625 (base, `cmd/core/compose.go`, `platform/crypto/crypto.go`, `trust/recorder/recorder.go`, `orchestrator/portadapters/trust/recorder.go`, `trust/intake/gates_t13_t15.go`, `deploy/compose/bench-stack.yml`, `deploy/compose/netcheck/profiles.py`); #1762 (`feat/TRU-15-approval-signed`, stacked on the TRU-15 wiring branch: the signed approval token; not merged here, it is the next slice on this base); the TRU-25 and EXE-18 stacks (HO's handoff, on `feat/TRU-22-mode-operability` through `docs/UI-08-handoff-view-shape` #1685): not touched, they stack on #1628's branch, which this release contains, so they follow this release; #1690, #1691, #1692, #1777 (the key-service stack on #1625): not merged, no overlap in code beyond composition.
- `git diff --stat` against the base `45a725393`: 317 files; none under `.github/`, `CODEOWNERS`, `docs/`, `tasks.csv`. `deploy/compose` files come from #1628. `packs/schemas/approval_evidence.v1.json` comes from #1610 (a pack schema is a contract schema, not a pack: `core_frozen_diff.py scope` says ok).

## Conflicts resolved (the semantics of each side kept)
- `cmd/core/execution_side.go` (#1625 and #1622): the Controller literal keeps #1625's `Metrics: side.Metrics` and #1622's `Modes: modeGate`.
- `cmd/core/wire_worker_ports.go` (same): the worker's Controller keeps the verifier `Keys: keys` of the signing release (a public-key verifier; #1622's HMAC wrapper `grantKeyVerifier` is not needed and is gone), `Metrics: &controller.Metrics{}` (A1734) and `Modes: d.Modes`.
- `orchestrator/portadapters/trust/recorder.go` (same): `Signer: c.Signer` (Ed25519) and `Modes: c.Modes`.
- `internal/contracts/registry_gen.go`: regenerated with `python3 -I tools/codegen/generate.py --write` under Go 1.24.13 gofmt; `--check` ok. Never hand-edited.
- `cmd/core/compose.go` (#1625 and #1637): `composeDeps` keeps `StandingStart`, `LoadKeys` and `LoadVerifier`.
- The merges of #1612, #1628, #1610 and #1629 were conflict-free.
- Test rigs of `main` and #1625 that the merged branches make fail closed (they passed on the base only because the standing source and the mode binding were optional): `approval_n13_test.go`, `us18_rig_test.go` (compose `Standing: inForce{}`), `approval_packs_test.go` (the start-up check stand-in, as `compose_full_test.go`), `rcv04_g2_partial_test.go` and `exe10_switch_no_restart_test.go` (a synthetic GOVERNED setting for each capability and a `grant_mode_binding` for each grant, as TRU-21 did for `rcv06_rig_test.go`). No assertion was changed, weakened or removed. One assertion of TRU-25 changed meaning, see the flag below.

## Flags for the Architect
1. **The colon rule (A1836 against the one format).** TRU-25 made a principal id with a colon a valid suspension (`TestAPrincipalWithAColonIsSuspendedAsItselfAndNothingElse`). The brief asks for ONE format across 0032, 0100 and 0101, and the Record can carry a principal only as `<kind>:<id>` with no colon (record-event principal pattern; A761), so the one format is the Record's id grammar `^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$` (no colon, no `@`, at most 64). That test is renamed and now asserts the explicit refusal (`modes.CodeInvalid`, nothing stored, no event); the two-column key, tenant isolation and synthetic-source assertions are kept. If the Architect wants colon ids suspendable, the format changes in one place (`platform/principalid`) and three migrations.
2. **`founder_waiver` is still handled** (`trust/modes/evidence.go`: a record that carries a waiver is refused on a real tenant, A1792 (d); the contract field remains). A1895 says there is no waiver route, but no ruling orders the field removed, so it stays; removing it is a contract change.
3. **A1787 start-up check is skipped when the confirmation route is not built** (the confirmation timeout setting unset, or no Trust logins): there is no route and no grant ground then, so every approval is refused (tested), but the check "a real tenant in ASSISTED or GOVERNED and no real source stops the core" does not run. The safer reading would run it whenever Trust logins exist, which needs a bound the unset setting does not give; not invented.

## TODO (not done, named)
- **A2017**: the key and anchoring check at grant issuance (lapse: GOVERNED treated as ASSISTED, plus an alert) needs `trust/keycustody` from #1777 (`feat/SEC-24-managed-key-service`, stacked on #1692, #1691, #1690 on #1625). Not merged here. Wire it in RELEASE 4: the check goes in the grant issuance path in `trust/recorder` next to `authorizeSteps`, and the GOVERNED refusal in `modes.CheckGoverned` / `GovernedBasis` only.
- A2026 (DECISION_MADE records mode and whether a write was needed; SHADOW records the would-have decision) and A2029 (the real OIDC adapter behind `session.Authenticator` and `standing.Authority`) are the next slices of RELEASE 2; not in this PR. `realStandingSource` still returns nil, so a real tenant cannot be raised to ASSISTED or GOVERNED and the core refuses to start with one that is.
- Open SR conditions on #1628 (23 Dec): `modeinit` has no profile check or provisioning marker and takes the actor from `--operator`; the source is read before the transaction; a refused change is unrecorded; the evidence dir is trusted. Open SR/C1 notes on #1629 and #1637: the Record event of a suspension has no contract (EL request, `status/TRU-24.md` finding 1); `tenant_class` rows are immutable (a runbook line); 0084 has no direct test.
- The IO's re-run of the other owners' red commits (A1737/A1981) is not part of this release.

## Migrations, in order (placeholder numbers; the next free number is taken at merge time, A2008)
`0077_confirmation_answer_approval_jti` (#1610), `0080_capability_mode_config`, `0081_grant_mode_binding` (#1622), `0082_operator_token_spent`, `0083_tenant_class_and_control_plane_tier`, `0084_control_plane_pack_count` (#1628, 0084 revised on it by TRU-24), `0100_principal_suspension`, `0101_confirmation_refusal_noted` (#1637, both edited here to the one principal format), `0102_principal_id_one_format` (new here). Base migrations 0072 and 0073 are #1625's. Strictly ascending; `Migrate` accepts the gaps.

## Red-first evidence
| Red | SHA | Green | First failing line |
|---|---|---|---|
| one principal id format | `c135104f2` | `f0533fce3` | `principal_format_test.go:81: 0032 confirmation_request.requester_id: a colon ("a:b") was not refused by a CHECK: <nil>` (and the same for 0100 and 0101, and `TestTheStoreEntriesTakeThePrincipalFormat`: answer and note accepted `a@b.example`) |
| typed principal-form refusal | `42a310e07` (does not build: `undefined: trustpg2.ErrPrincipalForm`) | `6a2d93e00` | |
| the fail-closed tables | none: they pin behaviour #1637 built; each is killed by a mutant (M10 to M13) | `522b82be1` | |

## What was run (Go 1.24.13 first on PATH; the sandbox pgsodium shim applied locally and never staged)
- `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./...` in `services/core` at head `522b82be1`: 179 packages ok; 16 tests fail in 6 packages (`cmd/policypublish`, `execution/e2e`, `platform/db`, `record/chain`, `record/keyannounce`, `trust/policystore`). The same 6 packages on the base `45a725393` with the same shim fail the same 16 tests: sorted lists identical (the shim accepts every signature or lacks `pgsodium`, as the brief says). Before the rig fixes, `cmd/core` failed 10 tests that pass on the base (listed under "Conflicts resolved"); after, none.
- After that run: `trustpg2`, `standing`, `cmd/core` (selected) re-run for the later commits; the final sweep is in the PR body.
- `gofmt -l .` empty, `python3 -I tools/codegen/generate.py --check` ok, `python3 tools/lint/run.py` ok, `python3 tools/ci/neutrality_guard.py` exit 0, `core_frozen_diff.py scope` ok, `check_no_rapid_files.py` ok.

## Hand mutants (each applied by one edit, targeted tests, reverted; IO will re-run)
| ID | File | Edit | Killing test | Observed |
|---|---|---|---|---|
| M1 | `platform/principalid/principalid.go` | the class `[A-Za-z0-9_.-]` -> `[A-Za-z0-9_.:-]` | `TestOnePrincipalIDFormatAcrossTheThreeMigrations` | killed: `a colon ("a:b"): principalid.Valid = true, want false` |
| M2 | `migrations/0102…sql` | comment out the `requester_id` CHECK | same | killed: `0032 confirmation_request.requester_id: a colon ("a:b") was not refused by a CHECK` |
| M3 | `migrations/0101…sql` | back to `^[A-Za-z0-9_.@-]{1,128}$` | same | killed: `0101 confirmation_refusal_noted: an at sign` |
| M4 | `migrations/0100…sql` | back to `{0,127}` with colon and `@` | same | killed: `0100 principal_suspension: a colon` |
| M5 | `migrations/0102…sql` | comment out the `approver_id` CHECK | same | killed: `0032 confirmation_answer.approver_id: a colon` |
| M6 | `trustpg2/requests.go` | `Answer` uses `safeRe` for the approver (the precheck stays) | none | equivalent: the precheck refuses first |
| M6b | same | remove the typed precheck | `TestTheStoreEntriesTakeTheSamePrincipalFormat` | killed: `want ErrPrincipalForm from both` |
| M7 | `standing/suspend.go` | the suspender accepts any principal | `TestAPrincipalWithAColonIsRefusedByTheOneFormatAndNothingIsStored` | first survived (the database CHECK refused, a defence in depth); the test now asserts the refusal is the `INVALID_CONFIG` one before the database; killed: `want the INVALID_CONFIG refusal before the database and no event` |
| M8 | `trustpg2/requests.go` | `ErrPrincipalColon` no longer an `ErrPrincipalForm` | `TestTheStoreEntriesTakeTheSamePrincipalFormat` | killed |
| M9 | `cmd/core/compose_confirmations.go` | map only `ErrPrincipalColon` | `TestAPrincipalOutsideTheOneFormatIsTheRoutesPrincipalFormRefusalNotAnOutage` | killed |
| M10 | `trust/confirm/standing.go` | remove the `recover` | `TestEveryApprovalIsRefusedWhenNoStandingSourceCanAnswer` | killed: the panicking source crashes the test |
| M11 | `cmd/core/confirmations_route.go` | a nil source passes | same | killed: `none composed, SELF ACCEPT: 202 … an approval stood with no source able to answer` |
| M12 | `trust/confirmations_standing.go` | a nil source is not a refusal | `TestNoStandingSourceThatCannotAnswerEverGivesAGrantGround` | killed: `an approval was Given with no source able to show the authority in force` |
| M13 | same | an unavailable source is a refusal, not an error | `TestASourceThatCannotAnswerIsAnErrorAndNeverGiven` (existing) | killed (the new table does not tell an error from a refusal; it asserts only "never Given") |
| M14 | `cmd/core/compose_confirmations.go` | the start-up check result ignored | `TestAStartUpRefusalOrADoubtStopsTheCore` | killed: `a refusal to start: <nil>` |

## Hostile read of the combined diff from `main` (wrong tenant, wrong role, self-approval, replay, concurrency, crash at each step, lying standing source, clock jump)
- Wrong tenant: the standing question carries the session's tenant (`TestAStandingSourceForAnotherTenantRefuses`, `TestAStandingSourceForAnotherTenantNeverGives`); every table is FORCE row security bound to the login's tenant; the suspension function takes the tenant from the login. Not changed.
- Wrong role / self-approval: `principal.suspend` is its own exact permission; MAKER_CHECKER and ROLE refuse the requester, the store refuses it again (`ErrSelfApproval`). Not changed.
- Replay and concurrency: one answer per request (unique key), one approval token once (`confirmation_answer.approval_jti`, 0077), one refusal line per principal and request (0101 mark); the concurrent floods are tested on the branches. The new `0102` CHECKs change no key.
- Crash at each step: the answer, the refusal mark and the suspension commit with their Record event or not at all (tests on the branches).
- Lying standing source: a nil, typed-nil, failing, panicking, slow, wrong-tenant, empty-valued or unknown-valued source never lets an approval stand on the route or the grant path (the two new tables, mutants M10 to M13). A real tenant never gets the synthetic source: the router has no fallback, and the class is the migrating role's (`tenant_class`, 0083).
- Clock jump: the confirmation expiry and the suspension time are the database's clock (`now()`), not Go's; the mode window is read with Execution's injected clock as before. Not changed.
- **Finding 1 (fixed, failing test first):** after the principal format change a principal id that is not a colon but outside the format (`@`, 65 characters) reached the route as a plain `ErrRequestForm`, which the route reports as 503 `DEPENDENCY_UNAVAILABLE` (an outage that is not one). It is now the typed `trustpg2.ErrPrincipalForm` (`ErrPrincipalColon` is one) mapped to the route's explicit 403 principal-form refusal (red `42a310e07`, green `6a2d93e00`; M9).
- **Finding 2 (fixed, test strengthened):** M7 survived: the suspender's own format check was covered only by the database CHECK. The test now requires the refusal before the database.
- **Finding 3 (fixed in the rigs):** ten tests of `main` passed on the base only because the standing source and the mode binding were optional; they failed on the merge with `APPROVER_NOT_ELIGIBLE` and `BINDING_MISMATCH`, which is the fail-closed behaviour working. The rigs now compose both; no assertion changed.
- Not fixed, recorded: flags 1 to 3 above.

## Adversarial QA checklist
- Hand mutants: table above. Boundary and fault cases: empty, 64 and 65 and 128 characters, colon, `@`, leading `_`, `.`, `-`, space, leading and trailing newline, non-ASCII, wrong tenant (suspension in B), replay (second suspension, second refusal), concurrent (branch tests), crash (failed append suspends nobody). Try to break it: (1) an approver id that the Record cannot carry is refused before a row is written; (2) a principal that was valid under 0032 and is not under the new format cannot be created, and an old row is untouched (NOT VALID); (3) a fail-closed standing source cannot be bypassed by a typed nil or a panic.
- `git diff --stat` inside the allowlist (core and contracts only); gitleaks, `check_pr_trace` and golint: see the PR body.

## Index rows to add (for the IO; the shared indexes are not edited here)
- `docs/architecture.md`: `platform/principalid` (REQ-TRU-017, REQ-SEC-004; A761): the one principal id format; deviation: none.
- `services/core/platform/README.md`: `principalid`: `Pattern`, `Valid`; used by `orchestrator/portadapters/standing` and `trustpg2`; the migrations 0100 to 0102 write the same pattern.
- `services/core/migrations/README.md` (edited here): the 0102 row. Rows for 0080 to 0084, 0100 and 0101 are still missing from the ledger.

## Pre-work for the next agent
- Exact next step: after #1625 merges, retarget this PR to `main`, take the next free migration numbers (A2008) for 0077, 0080 to 0084 and 0100 to 0102 (renumber in order, and the CHECK comments that name `0100`/`0101`/`0102`), and re-run `go test ./platform/db`. Then RELEASE 2b (A2026, A2029) and RELEASE 4's A2017.
- Files to read first: `status/TRU-24.md`, `docs/design/operator-role.md`, `orchestrator/portadapters/standing/README.md`, `platform/principalid/principalid.go`.
- Do not touch: other agents' branches.

# Session 2026-12-25 · TRU-RELEASE-2 · PLT-11 guards on the Release 2 chain (slice agent under IO)

Base `d9a388f31`. Two commits: the guard entries (`cfe615a5e`) and the readiness test stand-in (`5c19696e0`). The red is the existing red of `tests (0)` at `d9a388f31`, reproduced locally (pgsodium shim applied, never committed).

## Failing tests and the answer to each
| Test | Cause | Answer |
|---|---|---|
| `TestEveryTenantTableHasOnlyTheReviewedGrants` | 6 new tables unreviewed; `connector_qualification` `record_append` holds `SI` (0083 adds `GRANT SELECT` for `capability_mode_tier_t`) | entries below |
| `TestEverySecurityDefinerFunctionThatTakesATenantArgumentHasBeenReviewed` | `tenant_class_set(p_tenant, p_class)` | listed, executors `""`: `GRANT EXECUTE ... TO CURRENT_USER` (the migrating login), no runtime role; `tenant_class_test.go` proves a second set fails |
| `TestEveryFunctionThatTouchesARegistryTableHasBeenReviewed` | `capability_mode_pack_count_t` (reads `tenant_pack_set`) | listed `login_tenant` (`admin_login_tenant()`), executable by `record_emitter`; it is owned by the migrating role, no grant on the table (0084) |
| `TestEveryCoreStatementOverATenantTableIsInAReviewedFile` | `modegate/{executiongate,packcaps,trustgate}.go`; `trustpg2/requests.go` gained `approval_packet` and `confirmation_refusal_noted` | inventory entries with the pool named in a comment (below) |
| `...RefusesCrossTenantAccess.../NonSuperuserMigrated` | `tenant_class`: the migration login saw and changed every tenant's row | decision (a), below |
| `TestTheWholeCoreFollowsItsDependenciesThroughReadyz` | the new standing check at start reads `tenant_class` on lazy pools | `d.StandingStart = noStandingStart` in that test only, as `compose_full_test.go`; production keeps nil = the real check (`compose.go:535`) and `compose_standing_test.go` tests it against a database |

NOT done here, by IO's instruction: `outcome_receipt_refusal` (reviewedGrants) and `outcome/store/receipt_refusal.go` (inventory) belong to migration 0102 already on `main`; IO fixes them in a separate PR to `main`. Those two guard failures stay red on this branch until that PR is merged in.

## Decision: `tenant_class` is a registry table (a), not a tenant table that failed to close
Evidence: 0083's header says it is "a registry like tenant_pack_set (A920): no row security, because the migrating role is NOT a superuser in the deployment and a forced policy that admits a provisioning write for any tenant cannot be bound to a login's tenant". It must be a thing the operator cannot set: written by `tenant_class_set()` only, executable by the migrating login only; no runtime role holds any privilege except `record_append` SELECT (owner of the two readers); UPDATE, DELETE and TRUNCATE are refused by trigger for every role. Both readers (`capability_mode_tenant_class_t`, `tenant_class_of_login`) take no tenant argument and read the connecting login's own tenant (`admin_login_tenant()` / `decision_login_tenant()`); a login with no mapping is refused 42501. `tenant_pack_set` is held the same way. The migration login's access is the provisioning role by design, so it goes in `ownerRegistry` with the reason. No hole found; the migration is unchanged. I also made the registry-touch guard scan for `tenant_class` (its regex was `tenant_login|exposure_envelope|tenant_pack_set`): this strengthens the guard, and without it the three class functions would have been outside the guard (the review of every function that touches a registry).

## Grant review (each privilege read against its migration and the code that uses it)
| Table | Entry | Why each privilege is needed |
|---|---|---|
| `capability_mode_config` | trust_rw S, execution_rw S, record_append SI | Trust (grant issuance) and Execution (dispatch) read their tenant (policy `decision_login_tenant()`); record_append owns `capability_mode_lock_t`/`_apply_t` (INSERT, new version row; SELECT, version check, and 0100's count policy); policies bind it to the admin login's tenant. No U, D, T: trigger forbids. |
| `grant_mode_binding` | trust_rw SI, execution_rw S | Trust inserts the binding at issuance (`TrustGate.Bind`), Execution reads it at dispatch; no update. |
| `operator_token_spent` | record_append SI | owner of `operator_token_spend_t`, the one writer; policies bind to the admin login's tenant. |
| `principal_suspension` | record_append SI | owner of `principal_suspend_t` and `principal_suspended_of_login`; no runtime login holds a privilege. |
| `confirmation_refusal_noted` | trust_rw SI | `trustpg2.NoteRefusal` inserts `ON CONFLICT DO NOTHING` (needs SELECT for the conflict check); no update. |
| `tenant_class` | record_append S | owner of the two readers; no other role. |
| `connector_qualification` | record_append S added (now SI) | `capability_mode_tier_t` reads the admin login's own tenant's newest row; policy `connector_qualification_control_plane_read` is bound to `admin_login_tenant()`. S is the minimum for that read; `I` is the existing grant. |
Nothing was narrowed: no grant is wider than its code needs (checked against the migrations' GRANT lines and the functions above).

## Reviewed SQL files and their pool
- `modegate/executiongate.go`: the tenant's own Execution pool (`cmd/core/execution_side.go:160-172`, `parts.ExecutionPools[t]`). No unfiltered statement.
- `modegate/trustgate.go`, `modegate/packcaps.go`: run on the `tx` the Trust recorder opens on the tenant's own Trust login (`trustBegin(in.Pools)`); neither opens a pool; the control plane's tier read is `capability_mode_tier_t`, not this file.
- `trustpg2/requests.go`: each tenant's own Trust login (`buildConfirmations`); now also `approval_packet` (read) and `confirmation_refusal_noted` (insert).
Unfiltered statement counts are 0 for all (every statement names `tenant_id`).

## Hand mutants (run, each killed; the file restored after each)
1. remove `tenant_class` from `ownerRegistry`: `TestEveryTenantTableRefusesCrossTenant...` fails ("migration-login on tenant_class: sees rows ... must fail closed").
2. delete the `grant_mode_binding` grants entry: `TestEveryTenantTableHasOnlyTheReviewedGrants`: "grant_mode_binding holds a tenant_id and has no reviewed grants".
3. entry `operator_token_spent` S instead of SI: same test: `holds "SI", reviewed "S"`.
4. widen 0082 to `GRANT SELECT, INSERT, UPDATE ... TO record_append`: same test: `holds "SIU", reviewed "SI"`.
5. delete the `tenant_class_of_login` registry review: `TestEveryFunctionThatTouchesARegistryTable...`: "tenant_class_of_login() reads or writes a registry table and has not been reviewed".
6. delete the `modegate/trustgate.go` inventory line: `TestEveryCoreStatementOverATenantTable...`: "runs SQL over tenant tables ... and is not reviewed".
7. take `tenant_class` out of the registry-touch regex: the same test fails ("reviewedRegistryTouches names tenant_class_of_login, which no longer touches a registry table", and two more).

## 2026-12-25 · IO: one guard the agent's run missed (`TestPoolsAreOpenedOnlyInTheReviewedFiles`)
- CI at `2c3b941c9` (`tests (0)`): `cmd/modeinit/main.go opens a database connection (1 calls) and is not reviewed`. The agent saw this test fail locally and put it down to the pgsodium shim; that was wrong (the shim only edits `internal/testpg/testpg.go`, which is itself reviewed). The test passes without the shim once the entry exists. My mistake in accepting the report without comparing against CI.
- Review: `cmd/modeinit` opens one pool from the tenant's admin emitter login DSN file (a regular file the process owns, mode 0400, read by the checked secret reader; `oneTenant` hands out that one login and no other tenant's), never an admin or migration pool; the same authority as `cmd/ops`. Added to `reviewedPoolOpeners` with that reason. Red: the CI failure above.

## 2026-12-26 · IO: migration number collision with `main` (A2008, A2220)
- `main` took `0102_outcome_receipt_refusal` (OBS-06b) and the placeholder `0199_record_verification_result` (REC-07, #1793, merged as 0199). This chain's `0102_principal_id_one_format` collided with the first. A placeholder is renumbered to the next free number at merge, so it is now `0103_principal_id_one_format.sql` (file, README row, the comments and the comment on the 0032 tables that name it). Its content is unchanged; no merged migration was edited. The other numbers of this chain (0077, 0080 to 0084, 0100, 0101) are free on `main`.
- Open for the Steward: `0199_record_verification_result` merged under its placeholder number (the merge did not renumber it); migrations are never edited after merge, so the ledger must record it as 0199 or a new rule is needed. The runner orders by file name, so 0103 applies before 0199.
- Evidence: the migration tests of `platform/db` and the tenant-isolation guards run on the renamed file (below).

## 2026-12-26 · IO: the sweeper's whole-core tests (#1748, now on `main`) beside this chain's start-up class read
- CI at `46305a175` (`tests (2)`): `TestTheWholeCoreStartsTheExecutionSweeperWhenBothSettingsAreGiven` and `TestTheWholeCoreWithoutASweeperSettingIsNotReadyAndNamesIt` stopped with "standing: the class of tenant ten_alpha could not be read" (the start-up class read, TRU-22, needs a database). They compose the whole core with `productionDeps` and were written on `main` before this check existed there; the combination of the two is what fails (the PR is tested merged with `main`).
- Fix: `d.StandingStart = noStandingStart` in their shared helper, with the reason in a comment, as `compose_full_test.go`, `approval_packs_test.go` and `readiness_dependencies_test.go` do. The real check stays covered by `compose_standing_test.go`; production is untouched. Red: that CI run. Whole `./cmd/core` passes locally with the shim (66 s).

## 2026-12-26 · IO: the chain takes the numbers above `main`'s highest (A2237)
- Ruling: 0199 stays as merged (a merged migration is never edited); every new migration takes the next number above the highest on `main` (0200 today), so a database upgraded with 0199 applied before this chain's migrations ends in the same order as a fresh one. The 0103 placeholder was wrong for that reason.
- Renamed, order kept: `0077_confirmation_answer_approval_jti` -> `0200`, `0080_capability_mode_config` -> `0201`, `0081_grant_mode_binding` -> `0202`, `0082_operator_token_spent` -> `0203`, `0083_tenant_class_and_control_plane_tier` -> `0204`, `0084_control_plane_pack_count` -> `0205`, `0100_principal_suspension` -> `0206`, `0101_confirmation_refusal_noted` -> `0207`, `0103_principal_id_one_format` -> `0208`. Each file's first line says what it was; no other SQL changed. Live references (README ledger row, code and test comments, test names, bench Compose and provisioning script comments, the tenant-class runbook, the SQL inventory comment) follow the new numbers; the `status/` files of earlier sessions keep the numbers they were written with (they are a record of what was said then).
- Not changed on purpose: the "0080 to 0089" and "0100 and up" block wording inside the migrations' own header comments (it describes why the placeholders had those numbers, as history).
- Local: `go vet` clean; `platform/db` migration, tenant-isolation and class tests pass with the pgsodium shim except `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled` (its own message: "pgsodium installs no event trigger in this cluster", the shim) and the three `record_verification_result` guards that #1876 fixes on `main` (merge `main` after #1876).
- C1: the independent migration read now covers these nine files under their new numbers.

## Session 2026-12-26 · merge of main after noema#1787 (the release EXE-18) took migrations 0200 to 0211
- main now holds, under the numbers 0200 to 0204, the five migrations this branch had renumbered to 0201 to 0205 (`capability_mode_config`, `grant_mode_binding`, `operator_token_spent`, `tenant_class_and_control_plane_tier`, `control_plane_pack_count`): same SQL, only the comment numbers differ. This branch takes main's files (a merged migration is never edited) and drops its own copies.
- The four migrations main does not have follow main's highest, 0211, in their old order: `0213_confirmation_answer_approval_jti`, `0214_principal_suspension`, `0215_confirmation_refusal_noted`, `0216_principal_id_one_format`. 0212 is claimed by the result-writer migration of noema#1881; whichever of the two merges second renumbers (A2237).
- Both gates stand in `modes.Context` and `modestore.Store`: `RealStanding` (TRU-24, A1787) from this branch and `AssistedOpen` (EXE-18, A2126) from main; each only refuses more, and the test composers set both.
- Where main and this branch changed the same test rigs (`bindGrantToMode`, `modesource` packs set of A2116), main's version stands.
