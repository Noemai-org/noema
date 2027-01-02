# TRU-RELEASE-2b · A2026 (DECISION_MADE members, SHADOW would-have decision) and A2029 (OIDC adapter)

State: Draft PR stacked on #1790 (and carries the merge of #1745's branch, `feat/G2-record-event-414`, record-event minors 4.8 to 4.14, so 4.16 is the next free minor). SYNTHETIC data. CI: read once after push (see the PR).

# Session 2026-12-24 · TRU-RELEASE-2b

## Done / not done
| Item | State | Evidence |
|---|---|---|
| A2026 contract: record-event.v4 minor 4.16, `DecisionMadePayload` (`write_needed`, `mode`) in v4/v5/v6, versions table, fixtures valid+invalid, regenerated Go/Python | done | `tools/contracts/test_tru_record_event_v416.py`; 983 contract tests OK; `generate.py --check` OK |
| Signed decision record untouched | done | sha256 pins of decision-record v1/v2/v3 in the contract test; `TestTheSignedDecisionRecordCarriesNeitherMember...` |
| Writer records `mode` (lowest of the steps) and `write_needed`; unknown never false | done | `trust/recorder/decision_mode_test.go` |
| SHADOW: decision recorded, no grant/reservation/binding/confirmation request; replay idempotent; downgrade replay refused; wrong tenant; crash; concurrency | done | same file; `cmd/core/shadow_composed_test.go` (real DB, target binary: no command reaches the target) |
| SHADOW is not a read at the orchestrator (Port maps it to UNKNOWN with the decision id) | done | `orchestrator/portadapters/trust/port_test.go` (red showed `Read:true`) |
| Completeness does not flag a SHADOW ALLOW as a lost write | done | `record/completeness/shadow_test.go` |
| Reconstruction view serves the DECISION_MADE payload | done | allow-list, binding, goldens regenerated; 4 existing tests edited to the new fact that DECISION_MADE has a payload (no assertion weakened) |
| A2029 adapter `edge/oidcidp` (ES256/RS256, mapping+directory behind interfaces, required `MaxAnswerAge` no default, fail closed) + bench provider `idptest` | done | `go test -race ./edge/oidcidp/...` incl. authtest conformance both algs |
| Composition: `realStandingSource` reads `NOEMA_IDP_*` (all twelve required, none defaulted; some = the core does not start; none = as before, a real tenant has no real source) and mounts the adapter; SYNTHETIC tenants keep the synthetic source | done | `cmd/core/compose_idp.go`, `idp_compose_test.go` (each setting missing, bad durations, bad files, synthetic settings beside) |
| Adapter as the edge session Authenticator | done | `edge.LoadWith`, `buildAPI`; `TestTheProviderIsTheSessionAuthenticatorOfTheEdge` (provider token passes authentication, forged is 401) |
| Route- and grant-path tests with the adapter-backed source | done | route: `TestTheApprovalRouteAsksTheProviderAndFailsClosed`, `TestAnApproverWhoLeftCannotReplay...` (inactive, unknown, other tenant, provider 500/junk/lying: 403 or 503, nothing recorded); grant: `orchestrator/portadapters/trust/idp_grant_test.go` (inactive between approval and grant, initiating principal left, provider down/silent/redirect, other tenant) |
| CONFIRM with no ModeReader / decisions with no capability record no mode | by design | mode only when a capability was asked about |
| A2017 key custody wiring (needs #1777) | NOT done | write in RELEASE 4: grant issuance next to `authorizeSteps`; GOVERNED refusal only in `modes.CheckGoverned` |
| Customer-facing silence in SHADOW (orchestrator has no "shadow" end; UNKNOWN today) | NOT done | needs an orchestrator slice; flag to Architect |

## Overlap
#1745 stack (4.8 to 4.14) merged in; no open PR defines a DECISION_MADE payload. G2/HO also edit record-event versions: the next minor after theirs must renumber if they land another.

## Hand mutants (killed unless noted)
A1 steps issued in SHADOW; A2 highest mode recorded; A4 CONFIRM in SHADOW still makes request; A5 unknown becomes false; A6 lying refusal code is shadow; A7 replay after downgrade returns grants; A8 spent confirmation behind SHADOW goes on; A10 step with write_needed false accepted; A11 completeness exempts any mode; A12 port hands shadow as read; A13/A14 intake grant/shadow checks; A15 gate ignores caps; A16 adapter drops flag. A9 equivalent (mode is only computed when a write was needed). 

OIDC adapter mutants (each by one edit, named test kills it): B1 wrong alg accepted; B3 ES256 signature unchecked; B4 header members open; B5 expiry ignored; B6 audience unchecked; B7 issuer unchecked; B8 answer reused past MaxAnswerAge; B9 backwards clock makes an answer young; B10 provider fault treated as active; B11 redirect followed (first SURVIVED: the bench redirect went to an unresolvable host; added `FaultRedirectToOpen`, now killed); B12 answer about someone else; B13 inactive answer cached; B14 unserved tenant asked; B15 two roles allowed; B16 http non-loopback; B17 lifetime over max; B18 key of other kind loaded (first SURVIVED: the declared alg caught it; added a test with no alg member). B19 alg=none and B20 HS256 accepted by the header check alone: equivalent, the signature check still refuses (conformance cases alg_none and key_confusion pass). Composition mutants C1 to C6 killed (C3 and C6 first passed vacuously because the test passed no clock; fixed and re-killed); C7 equivalent (LoadLimits refuses the empty file).

## Settings question for the Architect
NOEMA_IDP_* are not added to `deploy/compose` or `netcheck` profiles: no ruling names a SYNTHETIC bench placeholder for them, and values (issuer, directory URL, MaxAnswerAge, AnswerTimeout) are the enterprise's. Question: may the bench stack set them, and to what?

## Index rows to add
`edge/oidcidp` (REQ-SEC-001, REQ-TRU-017; A2029); `edge/oidcidp/idptest` (test helper); contracts README/INVENTORY rows are in this PR.

## Pre-work for next agent
Mount the adapter in `edge.Load`/`realStandingSource` behind all-or-none `NOEMA_IDP_*` (issuer, audience, alg, tenants, keys file, directory URL, credential file, claim names, group-role file, answer timeout, max answer age REQUIRED). Do not touch other agents' branches.

## Full run (item 3)
`go test -race -count=1 ./...` in `services/core` with the pgsodium shim (never committed): 179 packages ok, 7 failed packages, 17 failing tests. The base (`origin/feat/TRU-RELEASE-2-modes-approvals`, the same six packages with the same shim) fails 16 tests; the sorted lists are IDENTICAL. The 17th, `cmd/core` `TestTheServedBodyIsReconstructionV3...`, was mine: the audit read serves the DECISION_MADE payload now, so the body has a `payloads` member and the test decoded it as reconstruction.v3. It now decodes it as reconstruction.v4 (v3 plus payloads); re-run alone: ok. The rest of `cmd/core` passed in the full run before that edit.

## Gates re-run
gofmt, go vet, golint `[]`, neutrality guard, gitleaks (before the last commits), `check_pr_trace`, `core_frozen_diff.py scope` ok, `generate.py --check` ok.

# Session 2026-12-25 · TRU-RELEASE-2b (IO: the bench values, A2128, A2147, A2118 as corrected)

## Outcome: the NOEMA_IDP_* settings are NOT added to the bench setup (the exact gap); no value was invented
The Founder approved the values (A2147). Putting them in `deploy/compose/bench-stack.yml` today would break the bench stack, so nothing was changed in `deploy/` (the safer reading, AGENT-20; the brief says not to invent a service):
1. **No synthetic login service exists in the bench stack.** `grep -i "idp|directory" deploy/compose/*.yml deploy/compose/services/*.yml` finds only the runner's synthetic token issuer (the public key at `/run/idp/public.pem`, `NOEMA_SESSION_*`, the pack's `session_limits.json` with `clock_skew_s: 60`). The only provider-shaped server is `edge/oidcidp/idptest`, an in-process Go test helper on a loopback port; it is no container and no production code imports it.
2. **The two sources cannot stand together.** `buildIDP` refuses to start when any `NOEMA_SESSION_*` verifier setting (`syntheticSessionEnv`) is set beside `NOEMA_IDP_*`; the bench core sets them (bench-stack.yml lines 101 to 107), and the G1 and GW1 runs depend on that issuer.
3. **All twelve are all-or-none.** Setting only the two numbers (`NOEMA_IDP_ANSWER_TIMEOUT`, `NOEMA_IDP_MAX_ANSWER_AGE`) makes the core refuse to start ("the identity provider configuration is incomplete"); the other ten need an issuer URL, a JWKS file, a directory URL that answers, a service credential file and a group-to-role file, none of which the bench stack has.
What is needed first (a decision and a slice, not mine): a synthetic login service container in the bench stack (it serves the JWKS and the directory answer), its files mounted read-only (SYNTHETIC key set, credential, group-roles), and a ruling on how the bench moves off `NOEMA_SESSION_*` (one source only) without breaking G1 and GW1.
Values ready for that slice (all labelled SYNTHETIC, bench setup files only; a real tenant has none and the core refuses to start without all twelve, tests in `services/core/cmd/core/idp_compose_test.go`): `NOEMA_IDP_ANSWER_TIMEOUT=2s`, `NOEMA_IDP_MAX_ANSWER_AGE=5s` (IO's proposal, A2147: both reuse existing bench numbers). Not settings of #1797, so not set here: the operator token life (300 s), clock difference (60 s) and timeout (10 s) of A2118 as corrected belong to `NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS`, `NOEMA_OPS_OPERATOR_SKEW_SECONDS` and the ops settings of the G1 mode-setting setup (HO's list, A2149); the session clock skew is the pack's `clock_skew_s` (60), unchanged.

# Session 2026-12-28 03:30 WAT · TRU-RELEASE-2b (IO fork: merge of main a18216d30)

## Session summary
- What changed: merged `origin/main` (a18216d30; #1895 and #1830/G2 are on it) into #1797. Main already defines record-event minor 4.14 (PLAN_CREATED, CONFIRMATION_RECEIVED, EXPLANATION_RENDERED, GRANT_VOIDED CIRCUIT_OPEN, TRUST_REFUSED, POLICY_NO_RULE_MATCHED, TRIPWIRE_RULES_REFUSED), so every 4.14 definition of this PR was dropped for main's (the first to merge keeps its number and its definitions; A2304 by analogy, ruling of 27 Dec 2026, Interim). What this PR keeps is the one thing main lacks: `DecisionMadePayload` for DECISION_MADE, as minor **4.16** (the highest free minor), plus the Shadow result, the CONFIRM fail-closed branch of the recorder, and the OIDC `nbf` check. This PR's own two minors (4.14 and 4.16) reduce to one: 4.16.
- Resolved by hand: the three `record-event.v4|v5|v6.json` are main's files plus `DecisionMadePayload` after `ExplanationRenderedPayload` and the Minor 4.16 sentence of the description; `reconstruction.v4.json` carries the DECISION_MADE entry LAST (an insert in the middle moved every index the v1 pin names); the goldens `governed_body.v4.json` and `payloads_served.json` are regenerated with `-update`; the generated code is regenerated, never edited. The recorder keeps main's SLAEvaluations, Freeze and plan-created writer and this PR's WriteNeeded and Shadow; `shadow_composed_test.go` follows main's rig (`bindGrantToMode`, `RateLimits: &rateLimitsStub{}`).
- Pins updated to main's current bytes, with the reason: `test_tru_record_event_v416.py` (event type count 76 to 77 because POLICY_NO_RULE_MATCHED joined at 4.14; the sha256 of decision-record v2 and v3, which main changed and this PR still does not touch: `git diff origin/main` on both is empty). No assertion was weakened.
- Neutrality: `record/reconstruct/payload_allow_414.go` still exists (it is main's file now) and the guard reports nothing new against main's baseline, so the restated-member exemption of #1954 is not needed by this PR.
- Tests: contracts (1059, all pass), codegen and shape-refusal checks, `go vet ./...`, and with the pgsodium shim (not committed): record/reconstruct, internal/contracts, trust/intake, trust/recorder, trust/modes, record/completeness, orchestrator/portadapters/trust and modegate, record/payloadguard, edge, edge/oidcidp, record/chain (filtered), execution/ledger (filtered), cmd/core shadow tests. Not run: the whole of cmd/core and record/chain (long, DB).
- Risks: Tier 1 paths (contracts, trust/recorder, trust/intake). The schema merge is mechanical; SR reads again (A1224: non-test logic in trust and contracts).

## Pre-work for the next agent
- Exact next step: #1839, #1841 and #1865 merge this head (no rebase) and take the same rule for anything they carry of 4.14.
- Do not touch: the 4.14 definitions (main's).

# Session 2026-12-28 11:45 WAT · TRU-RELEASE-2b (IO: the reviewers' findings and the second merge of main)

## Session summary
- What changed: merged `origin/main` (`c80375ec6`: the whole G2 wave, #1895, #1934, #1945) into #1797. Main now holds record-event minor **4.15** (G2-answers: `TrustRefusedNoIntentPayload`, `TrustRefusedSummaryPayload`, `TrustRefusedServedPayload`, `ExplanationNoClaimPayload`, `ExplanationRenderedServedPayload`), so by the rule that the first to merge keeps its number, `DecisionMadePayload` moved from 4.15 to **4.16** everywhere (schemas v4, v5, v6, the versions table, `drift.py`, the pins, the README notes, the fixtures, the generated Go and Python, the test `test_tru_record_event_v416.py`, the status file). The three schema files are main's plus `DecisionMadePayload` after `ExplanationRenderedPayload` and the Minor 4.16 sentence of the description; the invalid-fixture expectations are the union of main's and #1797's.
- Re-fitted to main: the escalation step is gone on main (#1942, ruling 3 of 27 Dec: a handoff carries no grant and no step), so `gates.go` keeps main's T3 and only adds `writeAsked`; the Recorder adapter's two `RecordRequest` literals keep main's members plus `WriteNeeded`; `TestDecidePassesTheGovernedMarkOfAnEscalateOn` was deleted by main and is not restored; `decision_mode_test.go` no longer excludes seeded dispositions (main no longer seeds them); `shadow_composed_test.go` follows main's `swtWorld` (`rcvRig`: `w.clk`, `w.pools["trust_rw"]`, `w.keys`, `rcvCtx`, `rcvTenant`, `w.ctl.Execute`) and keeps every assertion.
- Reviewer findings fixed: SR2 nit, the bare `{ }` block near `trust/recorder/recorder.go:357` is flattened (no logic change; the recorder tests pass). SR: the body is refreshed (the PR comment). SR point 1 (`contracts` red from an old copy of #1745's contract commits) and point 2 (the neutrality ratchet on `case_ref_masked`) no longer reproduce at this head: the `contracts` and `checks` runs were green at `944f9fcb5`, and the neutrality guard reports nothing new at this head.
- A1737: the local result of every red commit of this PR is in the PR comment (file `a1737_chain.md`).

## Open points for the Architect (not mine to settle)
- **A752, the regenerated goldens add content, not identifiers only.** `record/reconstruct/testdata/governed_body.v4.json` against main: one payload is added (the DECISION_MADE payload: `decision_id`, `decision_outcome`, `mode`, `policy_id`, `policy_version`, `reason_codes`, `sig_key_id`, `write_needed`), the DECISION fact of section 7 gains `facts.reason_codes` and `facts.mode`, and the DECISION_MADE event reads schema_version 4.16 instead of 3.0, so its hash and the chain head hash change. That is the intended effect of defining the payload (A2026), so the golden is regenerated with `-update`; it needs the ruling A752 asks for. Also `payload_415_test.go` (main's) now expects two served payloads, because the decision's payload is served from 4.16: the assertion changed meaning (not weakened): the decision's payload is first, the explanation's second.
- A2303 and A2026 and A1828 are Interim and not committed (AGENTS 2.3).
- `capability-evidence-record.v2.json` hits of the neutrality guard belong to #1839 (waits for the ruling on PR #1954's exemption).

## Pre-work for the next agent
- Exact next step: SR re-reads (non-test logic in `trust` and `contracts` changed by the merge); #1839, #1841 and #1865 merge this head.
- Do not touch: the goldens by hand (regenerate with `-update`).

# Session 2026-12-28 · TRU-RELEASE-2b · Release bundle fold (IO, Founder's order of 28 Dec 2026)

## Session summary
- What changed: [#1797](https://github.com/Noemai-org/noema/pull/1797) now carries the whole Release bundle. Merge commits, bottom-up, no rebase: `origin/main` (a27d88f95), then [#1839](https://github.com/Noemai-org/noema/pull/1839) (head `3afeebac0`), [#1841](https://github.com/Noemai-org/noema/pull/1841) (head `1f662782a`), [#1865](https://github.com/Noemai-org/noema/pull/1865) (head `e60c30725`). No conflicts. Each base PR was open when its member was folded (A941). Claims kept: migration 0236 (#1839), 0237 (#1841), record-event minors 4.16 / 4.17 / 4.18; main's highest migration is 0229 and main defines no later minor.
- SR's one note on this PR (`record-event-versions.json` listed no `also_written_as: ["3.0"]` for DECISION_MADE): fixed. Red `3ea799930` (`tools/contracts/test_tru_release_decision_made_also_written.py`: `None != ['3.0']`, red not observed in CI: queue, A770), green `82129fa14` (table plus regenerated `event_minor_gen.go` and `event_minor.py`), pin `b43748d71` (`ALSO` in `test_rec18_record_event_versions.py` gains DECISION_MADE: an entry added, no assertion weakened; CONFIRMATION_RECEIVED is the precedent).
- Rulings applied (27 to 28 Dec, Interim, relayed; AGENTS 2.3 says they bind only once committed): A2303 (`POLICY_NO_RULE_MATCHED` is on main at 4.14 and kept; `minItems: 1` stays in `record-event.v4.json`); `record_verify` keeps the kill-switch UPDATE (not touched by this fold); A2304 (first to merge keeps its number).
- Not fixable by IO: Codex at each head says "not ready" in general terms (broad change; link the regression result; owner, security and migration approval for the exact SHA). The regression results are this section and the CI at the new head; the approvals are the Founder's, the independent migration read for 0236 and 0237 was posted by C1 on the earlier heads (A2221) and a renumber check is at merge (A2237).
- Unrecorded-tracker gap (SEC-24): NOT built here. Composing `outage.Tracker` in `cmd/core` needs (1) `Tracker.Timeout`, a call timeout that has no default (AGENT-16), so it needs the Founder's value, and (2) a login per tenant for the emitter, which is a credential and deployment decision. Both are values or decisions, so no wiring was written. Exact next step once the value exists: a new file in `cmd/core` that builds the tracker, a failing test first (a writer with `Outage == nil` in the shipped core), and one small wiring commit.

## Checks run (shim applied locally, never committed)
`go vet ./...` clean; `gofmt -l` empty; `python3 -I tools/codegen/generate.py --check` OK; `python3 tools/contracts/validate.py` PASS; `neutrality_guard.py --base-baseline <main's>` exit 0; 1107 contract tests OK after the pin; Go packages with a database: `edge/...`, `cmd/synthetic-idp`, `cmd/core`, `trust/{recorder,grants,intake,approval,operator,modes/...}`, `execution/controller`, `record/{export,reconstruct,completeness,outage}`, `orchestrator/...`, `platform/{db TestEveryTenantTable and the tenant guards,signoutage,principalid}` ok. Shim-only failures (the database signature check is `true` under the shim; real pgsodium is in CI): `record/outage` `TestAFailedAppendLosesNothingAndIsRetried/lie`, `record/chain` cross-version signature tests, six `platform/db` pgsodium tests.

## Attack (what I tried)
- Mutant: remove `"3.0"` from DECISION_MADE's `also_written_as`: the red test fails. Mutant: put `"4.16"` there (repeating the version): `drift.py` reports "also_written_as repeats the schema_version" (checked by reading the rule, not run). Mutant: a type that is not in `v3` listed with `3.0`: `drift.py` refuses.
- Merge-order and replay: merged the three members in the base order; a member merged out of order would conflict on the migration ledger and the minors table; none did. Re-checked that migration numbers 0236 and 0237 appear once each and nothing above 0229 comes from main.
- Wrong tenant / wrong identity / replay are held by the members' own tests, which all ran green (OIDC `nbf`, SHADOW no grant, colon principals refused, outage tenant bound to the login, the synthetic IdP refused outside bench profiles).
- Clock skew: the `nbf` skew test and the tracker's end-before-start refusal ran green. Generated files: edited only by `generate.py --write`.
- Not attacked here: anything needing real pgsodium, Docker or the bench stack (CI only).

# Session 2026-12-29 · TRU-RELEASE-2b · migration 0237, the summary function (A2390a; IO)

## Session summary
- What changed: migration `0237_signing_outage.sql` is unmerged and owned by this PR, so it is edited in place. `signing_outage_summarised_t` is now `(p_outage, p_event)`: (a) the event must EXIST in the tenant's Record, be a `SIGNING_OUTAGE_RECOVERED` and be about that outage (`object_ref`); anything else is refused with `no_data_found` (P0002) and the row stays unsummarised; (b) the tenant is `record_login_tenant('write')`, there is no tenant argument (`record/outage/tracker.go` calls it with two); (c) EXECUTE on all five `signing_outage_*_t` functions goes to `orchestrator_rw` alone (before: trust, execution, outcome, evidence, orchestrator and record_emitter). INV-29 check: `deploy/compose/postgres/init.sh` creates no login for the model service (the groups with per-tenant logins are trust, execution, outcome, evidence, orchestrator, record_read; emitters are `record_emitter__*` logins of the core's edge and the policy publisher); a test pins that no role named for a model exists. The four other functions keep their checked `p_tenant` argument (refused with 42501 when it is not the login's).
- Consequence: the tracker's pool is now the orchestrator login (emitter `core-workflows`), not an execution login. The sweeper that calls `Settle` must hold that login: SEC-24's composition (the follow-up PR stacked on this one) takes it.
- Red `5593783a8` (local, "red not observed in CI: queue", A770): `TestSummarisedTakesNoTenantArgument` "has 3 arguments, want 2"; `TestOnlyTheOrchestratorLoginMayCallTheOutageFunctions` "trust_rw: ... want permission denied (42501), got <nil>" (also execution_rw and outcome_rw could count a refusal). Green: the next commit.
- PLT-11 guards: `reviewedTenantArgDefiners` in `platform/db/tenant_matrix_spec_test.go` loses `signing_outage_summarised_t` (no tenant argument now) and the other four list executors `orchestrator_rw,record_append`; `TestEveryTenantTable|TestTenantReach|Reviewed|TestEveryTenant|TestTenant|TestEverySecurity` pass.
- Tests (REQ-AUD-001, REQ-SEC-004; INV-07, INV-12, INV-29): `record/outage/summarised_test.go`: missing event; event of another type, another outage, another tenant's Record; no tenant argument (and the old three-argument call does not resolve, 42883); the other powers, the emitter login and a reader are refused (42501) on all five functions; the catalogue lists no other grantee and not PUBLIC; no model-service role.

## Attack
| Mutant (SQL, each reverted) | Result |
|---|---|
| no existence check | killed: `TestSummarisedRefusesAnEventThatIsNotInTheRecord`, "taken as the summary: <nil>" |
| object_ref not matched | killed: `...EachOnItsOwn`, "the right type, about another outage" |
| event type not matched | killed: `...EachOnItsOwn`, "another type, about this outage" |
| EXECUTE also to `execution_rw` | killed: `TestOnlyTheOrchestratorLoginMayCallTheOutageFunctions` |
| EXECUTE also to `record_emitter` | killed: same test |
| event lookup without `tenant_id = v_tenant` | SURVIVES, and is equivalent: FORCE row security on `record_event` (migration 0018) already hides another tenant's events from the owner role; the explicit filter stays as a second guard. The cross-tenant case is still asserted. |
| update without `tenant_id = v_tenant` | SURVIVES for the same reason (FORCE policy on `signing_outage`). |
Also tried: a login of tenant B naming A's outage with B's genuine event (refused, P0002); the replay of a genuine summary (the row guard refuses a second change); the old three-argument call (no such function). Not attacked: real pgsodium (CI only; `TestAFailedAppendLosesNothingAndIsRetried/lie` fails locally under the shim, as before).

## Pre-work for the next agent
- Exact next step: [#1797](https://github.com/Noemai-org/noema/pull/1797) carries the SQL; SEC-24's composition (feat/SEC-24-tracker-compose) uses an orchestrator login per tenant.
- Do not touch: the other `signing_outage` SQL that is unchanged.

# Session 2026-12-30 · TRU-RELEASE-2b (IO, red cleared: contracts check)

- Red at head `0b8099a50`: `contracts` job, `test_ben39_p11.Ben39P11.test_v4_is_not_edited` and `test_v5_is_v4_with_only_the_mode2_changes` (main pins the bytes of `reconstruction.v4.json` since BEN-39 P11; this branch had edited them for DECISION_MADE and SIGNING_OUTAGE_RECOVERED).
- Fix (AGENT-15, v4 not edited): `reconstruction.v4.json` is back to main's bytes; the same two payload bindings are in `reconstruction.v5.json` (record-event.v6 definitions); the generated Go and Python types of v4 and v5 are regenerated; the v1 public-surface pin records the additive differences that reach v4 through its record-event.v4 reference (`v1_compat.py --write`).
- Tests: `test_ben39_p11.add_decision_events` states the two additions v5 has beyond v4's moved text; `test_rec19_reconstruction_v4` keeps v4's bound set at main's and validates the two golden payloads under v5 (and shows v4 refuses them); `test_a1440_reconstruction_sections` reads the governed body under v4 without those two payloads. The invalid v5 fixture `payload_entry_event_type_without_a_payload` names INTENT_ADMITTED (as the v4 one does): DECISION_MADE is now a bound type.
- For the reader (Tier 1, contracts): the alternative is to re-pin `V4_SHA256`; that was not done because it weakens the freeze.

# Session 2026-12-30 · TRU-RELEASE-2b (IO, A2382: the two payload bindings are reconstruction.v7)

- Instruction (Architect, A2382, relayed 30 Dec 2026): v4 and v5 are shipped and are not edited in place; the two new events go in a new major, reconstruction.v7, stacked on [noema#1958](https://github.com/Noemai-org/noema/pull/1958) (v6).
- Done: `reconstruction.v4.json` and `reconstruction.v5.json` are main's bytes again (and their generated Go and Python); `reconstruction.v7.json` is v6 plus the two `PayloadEntry` bindings and the major 7; fixtures, INVENTORY row, legacy-versions notes, README migration note, regenerated types and shape refusals, and `v1-public-surface.json` re-recorded (three additive differences that come from record-event.v4's minor 4.17 and 4.18).
- Red: before the schema file existed, `test_tru_release_2b_reconstruction_v7` errored on every v7 test (schema absent). Then green: 7 tests pass; the full `tools/contracts` suite passes (1129 tests), `validate.py`, codegen `--check` and shape refusals `--check` are clean.
- Hand mutant: dropping the SIGNING_OUTAGE_RECOVERED binding from v7 fails `test_v7_binds_each_type_...` and `test_v7_admits_both_payloads`.
- Not done, named: the reader still declares envelope "1.0"; moving it to serve major 7 is a core change for a later PR (Tier 1: record). Until then the golden is read against v7 by test only.

## Pre-work for the next agent
- Exact next step: [noema#1797](https://github.com/Noemai-org/noema/pull/1797) is stacked on [noema#1958](https://github.com/Noemai-org/noema/pull/1958); merge the base first.
- Do not touch: reconstruction.v4 to v6.

# Session 2027-01-02 · TRU-RELEASE-2b · R36: the view writes the major that carries all its events
- `reconstruct.SchemaVersion` is `7.0` (was `5.0`). reconstruction.v7 binds DECISION_MADE and SIGNING_OUTAGE_RECOVERED to their payloads, which the view already served; a body that says 5.0 while it carries them names a major that does not bind them. Events are never dropped to keep 5.0: that would lose evidence (R36 of 2 Jan 2027).
- Red first: `TestTheViewWritesTheMajorThatCarriesAllItsEvents` (seen failing: the view wrote "5.0"). Then the goldens were regenerated (`-update`), the Go major test now expects major 7, `tools/contracts/test_ben39_p11_goldens.py` validates the goldens against reconstruction.v7, and the compatibility matrix (`test_ben39_p11_matrix.py`) has the v7 row and column: no older body is accepted as v7 (each names its own major), and v7's two bodies are accepted by no older major.
- Local note: the core's test database failed ("not yet accepting connections") because the disk was full; clearing the Go build cache freed it. Nothing in the code was changed for that.
