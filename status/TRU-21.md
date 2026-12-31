# TRU-21 · P1 mode data model and enforcement in Trust and Execution

State: built, draft PR stacked on noema#1612 (TRU-20). SYNTHETIC data throughout. CI not yet seen (see the PR).

# Session 2026-12-22 · TRU-21

## Session summary
- What changed: contracts `mode-config.v1`, `mode-change-request.v1`, `mode-changed-payload.v1`, `capability-evidence-record.v1` (new files, generated models, inventory rows, fixtures); `services/core/trust/modes` (pure model, caps, change rules, evidence check, `AuthorizeStep`, `RevalidateDispatch`); `trust/modes/modestore` (a change and its `CONFIG_CHANGED` Record event in one transaction); migrations `0080_capability_mode_config.sql` and `0081_grant_mode_binding.sql`; E6b in `execution/controller` (`ModeGate`, `Controller.Modes`); `trust/recorder.ModeGate` and `Writer.Modes`; `orchestrator/portadapters/modegate` (TrustGate, ExecutionGate, PackCaps); one wiring commit in `cmd/core`.
- Why: plan v1.54 row TRU-21; REQ-TRU-017, REQ-TRU-009, REQ-EXE-008; SoT v1.18 §39, PLAT-FR-18, BD-17.
- Risks, and how they are contained: fail closed. A capability with no setting is inactive, so the real composition dispatches nothing until an operator sets one (the RCV06 rig seeds a SYNTHETIC one). The gates are optional fields of `Writer` and `Controller` so that tests of other rules need none; the production composition always sets them and two composition tests fail if either is dropped (mutants M21, M22).
- Tests added (REQ-TRU-017 unless noted): `trust/modes` (5 files of tests, coverage 98.8 percent, four rapid properties), `modestore` (18 database tests), `controller/mode_gate_test.go`, `recorder/mode_gate_test.go`, `modegate` (gates, ASSISTED, caps, boundary), `cmd/core/compose_modes_test.go`, `understanding/pack_version_bound_test.go` (REQ-TRU-009).
- Regression cases added: the invalid contract fixtures (shadow without reads, write mode READ, version 0, upper-case segment, author not an operator, a request that names a tenant or a principal or a waiver, an evidence count of 0, a free-text waiver).
- Debt entries: none. Conflicts raised: CONFLICT 1 and 2 below.

## Audit table (AGENTS §3a)

| done_when item | What `main` already satisfied | Built here |
|---|---|---|
| Mode data model, two fields, versioned, fail closed | Nothing: `grep` of `services/core` for `write_mode`, `read_enabled`, `config_version` finds nothing on `main`. | `trust/modes/mode.go`, migration 0080, contract `mode-config.v1`. |
| Caps: pack, tier, policy | The tier gate `execution/connector/tier.go:50-72` (A autonomous, B after approval, C never). No pack or policy ceiling exists. | `trust/modes/caps.go` (`TierCap` follows the tier gate), `modegate/packcaps.go`. |
| GOVERNED refused without evidence or waiver, prior mode kept | Nothing. | `modes.CheckGoverned`, `Decide`; `modestore` test `TestGovernedWithoutEvidenceLeavesThePriorSettingAndWritesNothing`. |
| One operator action, own permission, Record event with who, before, after, version | The kill switch pattern, `execution/controlplane/switch.go:60-165` (admin emitter login, event in the same transaction). | `modestore/store.go`, `CONFIG_CHANGED` (`record/chain` types, PERD §32.2, control plane group). |
| Version bound into authorisation, revalidated at dispatch | `controller.go` E6 (kill switch). Nothing for modes. | `trust/recorder/mode_gate.go` + `grant_mode_binding`; `execution/controller/mode_gate.go` (E6b); `modegate`. |
| Downgrade: pending approvals and unspent grants refuse; dispatched writes complete recovery | `controller.Recover` never dispatches (`recover.go:8-12`). | `TestADowngradeNeverStrandsADispatchedWrite`, `modegate/boundary_test.go`. |
| READ and SHADOW perform zero writes | Nothing. | `modes.BehaviourOf`, `AuthorizeStep` (no grant below ASSISTED). The intake half is NOT built (below). |
| ASSISTED: named approver; initiator never approves own action; one grant | `trust/confirm/evidence.go` `CheckEvidence` (ErrEvidenceSelf), `confirm.eligible` (MAKER_CHECKER excludes the requester), `confirmation_answer_request_key` (first answer wins). | `modegate.SQLConfirmations`: `SELF` is not an approval. Self-approval of `ROLE:<role>` is NOT closed by `confirm.Resolve` on `main` (below, finding 3). |
| `pack_version` bound in the confirmation binding hash | Not named in `confirmation-request.v1`. | Resolved as bound through `intent_hash` (below, finding 1). |

## Overlap check (AGENTS §3b, 22 Dec 2026, the 74 open pull requests' file lists)
Non-test paths I edit that an open pull request also touches: `execution/controller/controller.go` (#1548, #1584, #1588), `trust/recorder/recorder.go` (#1541), `orchestrator/portadapters/trust/recorder.go` (#1586, #1590), `cmd/core/execution_side.go` (#1548, #1584, #1588), `cmd/core/wire_worker_ports.go` (#1464, #1584, #1588), `cmd/core/wire_decisions.go` (#1590), and the shared lists `contracts/INVENTORY.md` and `tools/codegen/shape_refusals.json` (#1078 and others). I did not stack on BEN-39 (#1575 to #1597): the brief makes this PR stack on TRU-20, a branch cannot stack on two, and my hunks in those files are one added field and one added call each, in new files wherever behaviour is new. The pull request that merges first wins and the later one changes (A771); merge `main` into this branch when one moves. No file under `services/core/adapters/` is touched (core-frozen-diff).

## The findings that need the Architect or the Founder
1. **`pack_version` in the binding hash: bound, no contract change.** `confirmation-request.v1` binds `intent_hash`; the intent hash is the SHA-256 of the canonical Intent Object (`understanding/intentstore/verify.go:43`), whose required member `pack.pack_version` is part of it. `understanding/pack_version_bound_test.go` pins the chain. So the IO's finding is resolved without an AGENT-15 change. Residual: the policy version in the binding is the composite of the decision's policy versions, not the pack's; that is unchanged.
2. **CONFLICT 1: escalation capabilities and modes.** Every write step is gated, including the escalation plan's capabilities (route a case, create an escalation case). With no setting for them nothing is written, so a case is not handed off, the same as with the kill switch (`ErrWritesDisabled`). SoT §39 says GOVERNED outside its caps hands off and "never holds the case", and READ performs zero writes to any target. The two cannot both hold for a handoff write. Safer reading applied: the handoff capabilities are enabled like any other, per tenant. Decision needed: does a handoff capability have a standing mode?
3. **Self-approval of a `ROLE:<role>` requirement.** `confirm.eligible` (`trust/confirm/confirm.go:154-165`) lets the requester approve a `ROLE:<role>` request if they hold the role; only SELF-evidence (`CheckEvidence`, `ErrEvidenceSelf`, merged in noema#1175 but not wired into `Resolve`, per `trust/approval/README.md` on noema#1556) refuses it. SoT §39 invariant (a) says no initiator approves their own action. Not changed here (`trust/confirm` is also edited by #1610 and #1583). Next step: wire `CheckEvidence` into the confirmation route (TRU-15's later slice) or add the requester exclusion to `eligible` with a red test.
4. **SHADOW and READ at the decision level are not built.** `modes.BehaviourOf` and `AuthorizeStep` give zero writes (no grant is issued below ASSISTED), but "READ produces no Trust decision" and "SHADOW records the decision it would have made and that an approval would have been required, and prompts nobody" are behaviour of the intake and the recorder, and the record of "would have" needs a member `decision-record.v3` does not have. Today a write step in SHADOW or READ is refused with `ErrModeRefused` and no decision is recorded. Needs: an [OPEN] contract proposal (a `shadow` member of the decision record or a minor of record-event.v4), then the intake path.

## OPEN entries (AGENT-02; for `docs/open-decisions.md`, which I may not edit)
- **O-1 Pack and policy caps.** No pack field or policy field gives a per-capability mode ceiling. `PackCaps` caps the pack at "registered and not prohibited: GOVERNED" and the composition passes GOVERNED as the policy cap (`cmd/core/compose_modes.go`). Smallest safe default: as built. Invalidated by: the Founder wanting a pack to cap a capability at ASSISTED. Then a pack field is needed.
- **O-2 Segments.** The model resolves nothing by segment; the store and the database refuse any non-empty segment (`capability_mode_config_default_segment_only`), because no source of an action's segment exists in Trust and a segment setting that nothing enforces would be a false assurance. A time window is built as an absolute interval; a recurring schedule is not.
- **O-3 Where a tenant's class (real or synthetic) and the committed evidence records live.** `modestore.Sources` is the seam. Nothing production implements `SyntheticTenant` or `Governed` yet, so the composition cannot yet set GOVERNED on a real tenant (fail closed). Smallest safe default: a tenant is real unless provisioned as synthetic. Proposal: evidence records as plain data files committed in this repository, hash-pinned like a pack.
- **O-4 The Record event for a refused change.** `CONFIG_CHANGED` records a change. A refusal has no existing kind (`SECURITY_EVENT` kinds are a closed list without a mode kind), so a refusal is returned to the operator and not recorded. Smallest additive proposal (AGENT-15): a `SECURITY_EVENT` kind `MODE_CHANGE_REFUSED` and a payload minor of record-event.v4. This corrects section 7 of `docs/design/operator-role.md`, which said refusals are recorded.
- **O-5 The payload of `CONFIG_CHANGED` as a minor of record-event.v4.** Written as a 3.0 event (`record-event-versions.json` lists no payload for it); `mode-changed-payload.v1` defines it. A minor is the rule of AGENT-15 for a payload; open record-event.v4 minors are claimed by #1568, #1570, #1607, so it is left for after they merge.
- **O-6 The operator token verifier and the `ops` route** (TRU-20 section 10). `modestore.Set` takes a verified `modes.Operator`; nothing builds one from a token yet. No HTTP route calls the store.
- **O-7 Execution E7 tier gate against the mode.** The tier cap at issuance reads the stored qualification column unverified (documented in `PackCaps`); Execution's signature-verified tier gate remains the authority at dispatch.
- **O-8 Guarantee class.** E6b reads the setting before the spend, in its own statement, like E6 reads the kill switch. A change that commits between E6b and the spend's commit is ordered after the spend and the write completes recovery. It is the same guarantee as the kill switch's E6, not a stronger one. **Superseded on 26 Dec 2026 (see the session of that date):** the kill switch is also read inside the spend, so this was weaker. The spend now reads the setting too.

## Red-first evidence (AGENTS §8)
The red commits do not build (the package under test has no non-test file), as TRU-15's did; the greens follow as their own commits. Contracts and fixtures were committed together (`6b4599b5b`), validated by `tools/contracts/validate.py`: not red-first. The pack-version pin test is a characterisation of existing behaviour and passed on first run.

| Red | SHA | Green | SHA |
|---|---|---|---|
| trust/modes | `cf6ea8f57` | trust/modes | `1dc3cf21e` |
| modestore | `b245befca` | migrations 0080, 0081 and modestore | `1c15e49ab` |
| E6b controller | `432a7ba25` | E6b | `e07eea051` |
| recorder gate | `e16d9ab48` | recorder gate | `a8f510ad1` |
| modegate adapters | `3cccc3685` | modegate adapters | `00c5b027c` |

Test corrections made in the greens (stated in each commit message, none weakens an assertion): a multi-value call in a helper; a SYNTHETIC tenant in the direction test (the evidence rule has its own tests); the tenant in the binding; the concurrency test races raises over disjoint windows because a lowering is judged against the current setting and is accepted from a stale view; the re-presented spent grant answers a void outcome, as every check before the spend does, and the test asserts no dispatch, no second receipt and no second effect; the no-binding test rolls back on error as the Writer's caller does.

## What was run (all with the sandbox pgsodium shim applied locally and never staged)
- `go test ./trust/modes/...` ok (modes 98.8 percent; modestore 20 s); `go test ./execution/controller` ok, and `-race -run 'Sim|Prop|Crash'` ok (253 s); `go test ./trust/recorder` ok (98.9 s); `go test ./orchestrator/portadapters/modegate` ok; `go test ./cmd/core -run TestRCV06` ok; the two composition tests ok.
- `go test ./...` in `services/core`: 6 packages fail, 15 tests; the same 6 packages and 15 tests fail on `origin/main` at `f60475688` with the same shim (diff of the sorted lists: identical). They are the signature and `pgsodium` tests the shim cannot satisfy. `TestEveryTenantTable` passes.
- `python3 tools/contracts/validate.py` all PASS; `python3 -I tools/codegen/generate.py --check` OK; `python3 -m unittest discover -s tools/contracts` 770 tests OK; `-s tools/codegen` 52 OK (`generate.py --check` rerun after the last contract edit: OK).
- `golint` prints `[]`; `go vet` and `gofmt -l` clean on every package touched; `python3 tools/ci/neutrality_guard.py` exit 0.

## Hand mutants (each applied to one line, run against its targeted tests, then reverted)
All 24 killed: M1 no permission check; M2 effective is max; M3 evidence nil passes; M4 no step-up; M5 a wider window is not a raise; M6 dispatch ignores the version; M7 ASSISTED needs no approver; M8 no stale check; M9 the Record append error is swallowed; M10 the Writer skips Authorize; M11 the Writer skips Bind; M12 the controller skips E6b; M13 tier B is GOVERNED; M14 a grant with no binding is in force; M15 every confirmation is the named approver's; M16 a raise passes with the kill switch on; M17 a lowering needs step-up; M18 the kill switch is not read; M19 a changed setting answers in force; M20 the binding's tenant is not checked; M21 the execution composition drops the gate; M22 the Trust composition drops the gate; M23 no foreign key on the binding; M24 no version-chain trigger; M25 no immutability trigger. (Three first attempts were compile errors, not kills, and were redone: M1, M8, M21.)

## Adversarial QA checklist
- Boundary and faults: empty (no setting), huge (version 99, 8 racers), concurrent (eight operators, one winner, one row, one event), replayed (a second binding, a replayed grant), a crash at each step (failed Record append leaves no row; a crash after the spend leaves recovery to write the receipt), wrong tenant (the other tenant's login sees no row, a binding naming another tenant's version is refused, a tenant with no login is a fault), wrong identity (operator without the permission, an approver, `ops`, look-alike permission strings, a principal that is not `operator:<id>`), forged config version (a number nobody wrote is refused by the foreign key and the chain trigger even to the owner), stale expected version, window closed, kill switch on.
- Try to break it: (1) an operator asserts a waiver or evidence: the request has no such member and the contract rejects it. (2) A stale tab raises over a newer lowering: refused as stale. (3) A downgrade then a re-raise to the same words: another version, in-flight grants void. (4) Clock skew: every time is the injected clock's (`Now` is passed in), the window is judged at that reading and again at dispatch. (5) A grant issued before the table existed: no binding, refused. (6) A direct SQL insert as the owner, `trust_rw` or `execution_rw`: refused (no privilege, forced row security). (7) Self-confirmation of intent in ASSISTED: `SELF` is not an approval. (8) A lowering used as a denial of service against the customer's own automation is the safer side by design (design note section 8).
- `git diff --stat` inside the allowlist: the diff lists contracts, `trust/modes`, `execution/controller` (two files), `trust/recorder` (two files), `orchestrator/portadapters/{modegate,trust}`, `cmd/core` (wiring), two migrations, `understanding` (one test), `status/` and the generated models. No file under `services/core/adapters/`. The allowlist beyond the brief's: the brief names the wiring files; `understanding/` carries one pin test of finding 1.
- gitleaks and `check_pr_trace.py`: run before opening the PR (results in the PR body).

## Index rows to add (for the IO; I did not edit the shared indexes)
- `docs/architecture.md`: `trust/modes` (REQ-TRU-017; SoT §39), `trust/modes/modestore`, `orchestrator/portadapters/modegate`, `execution/controller` E6b; deviation: none.
- `services/core/README.md` and `services/core/platform/README.md`: no platform change.
- `services/core/migrations/README.md` ledger: `0080 capability_mode_config` (TRU-21: insert-only versions of a capability's mode setting, forced row security, lock/apply/kill-switch definer functions for the admin emitter login), `0081 grant_mode_binding` (TRU-21: the setting version a grant is bound to).
- `contracts/INVENTORY.md` rows are in this PR.
- `docs/open-decisions.md`: O-1 to O-8 above.

## Pre-work for the next agent
- Exact next step: (1) the `operator` token verifier and the `ops` route that builds a `modes.Operator` and calls `modestore.Set` (design note, section 10); (2) production `Sources` for `modestore` (caps from `PackCaps`, evidence records, tenant class: O-3); (3) the intake and recorder path for SHADOW and READ (finding 4); (4) decide finding 3.
- Open questions (owner): findings 2 to 4, O-1 to O-8 (Architect and Founder).
- Files to read first: `services/core/trust/modes/doc.go`, `orchestrator/portadapters/modegate/doc.go`, migrations 0080 and 0081.
- Do not touch: the generated models; the merged migrations.

## IO QA re-run (A1794), 2026-12-23
Independent re-run by an IO QA subagent at head `32147ac1535167b29eaac2c54a2f3f117155aa25`. Toolchain: `GOTOOLCHAIN=go1.24.13 go version` prints `go version go1.24.13 linux/amd64`; the Go 1.24.13 `gofmt` was first on PATH. Every mutant was one textual edit (a python exact-string replacement that asserts the old text occurs once), run against the named tests with `go test -race -count=1`, then reverted with `git checkout -- <file>`. The sandbox pgsodium shim was applied for the DB tests and never committed (so tests that expect a forged signature are judged by logic). Baseline on the unmutated head with the shim, `-race`: `trust/modes`, `trust/modes/modestore`, `orchestrator/portadapters/modegate`, `execution/controller`, `trust/recorder`, `understanding/...` all `ok`.

The status file lists mutants only by a phrase; the edit column is the edit I made to match it. 25 mutants listed (the text says 24; M1 to M25 are 25 names): 25 KILLED, 0 SURVIVED. M21 first failed to compile (`modeGate` declared and not used), as the author also found; redone as `Modes: func() controller.ModeGate { _ = modeGate; return nil }()` and then killed.

| # | Mutant | Exact edit (file) | Killing test, first failing line observed | Result |
|---|---|---|---|---|
| M1 | no permission check | `trust/modes/decide.go`: `\|\| !slices.Contains(op.Permissions, PermissionModeChange)` becomes `\|\| (false && !slices.Contains(...))` | `TestAModeChangeNeedsItsOwnPermission` decide_test.go:74 `case: <nil>`; `TestWithoutThePermissionNothingChanges` store_test.go:181 | KILLED |
| M2 | effective is max of caps | `trust/modes/caps.go`: `got = min(got, m)` to `got = max(got, m)` | `TestTheFirstSettingIsVersionOne` decide_test.go:57; `TestLoweringIsImmediate` decide_test.go:131 (and 3 more) | KILLED |
| M3 | evidence nil passes | `trust/modes/evidence.go`: the `case r == nil:` refusal returns `nil` | `TestGovernedWithoutEvidenceIsRefusedAndTheOldModeStays` decide_test.go:217 `got <nil>, want refusal GOVERNED_EVIDENCE_REQUIRED`; the rapid property and the modestore test fail too | KILLED |
| M4 | no step-up | `decide.go`: `if op.Assurance != AssuranceStepUp {` to `if false && ...` | `TestARaiseNeedsStepUp` decide_test.go:153 `want refusal STEP_UP_REQUIRED` | KILLED |
| M5 | a wider window is not a raise | `decide.go`: `case nm > Off && !next.Window.within(prior.Window):` to `case false && ...` | `TestWhatCountsAsARaise` decide_test.go:183 `widened end: SIDEWAYS, want RAISE` | KILLED |
| M6 | dispatch ignores the version | `trust/modes/gate.go`: `\|\| cfg.Version != b.ConfigVersion {` to ` {` | `TestADispatchRevalidatesTheVersion` gate_test.go:96 `want refusal CONFIG_CHANGED`; `TestDispatchIsAllowedOnlyForTheBoundVersion` (rapid), `TestAChangeAfterTheGrantRefusesTheDispatch` | KILLED |
| M7 | ASSISTED needs no approver | `gate.go`: `RequiresApproval && !(p.Confirmed && p.NamedApprover)` prefixed `false &&` | `TestAssistedNeedsTheNamedApprover` gate_test.go:44 `want refusal APPROVAL_REQUIRED`; modegate `TestAssistedIssuesOnlyAfterTheNamedApprover` | KILLED |
| M8 | no stale check | `decide.go`: `if req.ExpectedVersion != current {` to `if false && ...` | `TestAStaleOrForgedVersionIsRefused` decide_test.go:106; `TestConcurrentChangesResolveToOne` store_test.go:149 `won 8, stale 0` | KILLED |
| M9 | Record append error swallowed | `modestore/store.go`: the `Append(...)` `err != nil {` becomes `err != nil && false {` | `TestARecordThatCannotTakeTheEventFailsTheChange` store_test.go:80 `expected a fault, got <nil>` | KILLED |
| M10 | the Writer skips Authorize | `trust/recorder/recorder.go`: `if len(r.Steps) > 0 && w.Modes != nil {` prefixed `false &&` (this also skips the bind, because no binding is built) | `TestEachIssuedGrantIsBoundToTheSettingTheGateAnswered` mode_gate_test.go:90 `asked []`; `TestARefusedStepLeavesNothingBehind` :109 | KILLED |
| M11 | the Writer skips Bind | `recorder.go`: `if bindings != nil {` to `if false && bindings != nil {` | `TestEachIssuedGrantIsBoundToTheSettingTheGateAnswered`: fails by `panic: index out of range [0] with length 0` (a panic, not an assertion line: the test indexes the recorded bindings without a length check; weak but real) | KILLED |
| M12 | the controller skips E6b | `execution/controller/controller.go`: `if c.Modes != nil {` to `if false && ...` | `TestAGrantWhoseSettingStandsIsExecuted` mode_gate_test.go:51 `asked []`; `TestAChangeBetweenGrantAndDispatchRefusesIt` :77 `void "" err <nil>, want "BINDING_MISMATCH"` | KILLED |
| M13 | tier B is GOVERNED | `caps.go`: `case "B": return Assisted` to `return Governed` | `TestTheTierCapFollowsTheTierGate` effective_test.go:106 `tier "B" current=true: GOVERNED, want ASSISTED`; modegate `TestAGovernedWriteIsCappedByItsConnectorsTier` packcaps_test.go:102 | KILLED |
| M14 | a grant with no binding is in force | `modegate/executiongate.go`: the no-binding `return controller.ModeChanged` to `ModeInForce` | `TestAGrantWithNoBindingOrAnotherCapabilityIsRefused` gate_test.go:126 `unbound: IN_FORCE`; `TestWrongTenant` :149 | KILLED |
| M15 | every confirmation is the named approver's | `modegate/trustgate.go`: `NamedApprover: requirement != "SELF"` to `NamedApprover: true` | `TestTheSQLReadsHowAStepWasConfirmed` assisted_test.go:119 `want {Confirmed:true NamedApprover:false}` | KILLED |
| M16 | a raise passes with the kill switch on | `decide.go`: `if ctx.KillSwitchOn {` to `if false && ...` | `TestARaiseIsRefusedWhileTheKillSwitchIsOn` decide_test.go:142 `want refusal KILL_SWITCH_ON`; `TestTheKillSwitchIsReadInTheTransaction` store_test.go:247 | KILLED |
| M17 | a lowering needs step-up | `decide.go`: `if dir == DirectionRaise {` (before `checkRaise`) to `if dir != DirectionSideways {` | `TestLoweringIsImmediate` decide_test.go:131; `TestARaiseIsRefusedWhileTheKillSwitchIsOn` :144 `lowering with the switch on: STEP_UP_REQUIRED`; `TestALoweringIsImmediate` | KILLED |
| M18 | the kill switch is not read | `store.go`: `killed = false` inserted before `now := s.Clock.Now()` | `TestTheKillSwitchIsReadInTheTransaction` store_test.go:247 `a raise with the switch on: <nil>` | KILLED |
| M19 | a changed setting answers in force | `executiongate.go`: the final `return controller.ModeChanged, nil` to `ModeInForce` | `TestAChangeAfterTheGrantRefusesTheDispatch` gate_test.go:89 `after the downgrade: IN_FORCE`; `TestADowngradeRefusesPendingGrantsAndNewOnes` :112 | KILLED |
| M20 | the binding's tenant is not checked | `trustgate.go`: `if b.TenantID != tenantID {` to `if false && ...` | `TestWrongTenant` gate_test.go:160 `a binding naming tenant B's setting was stored under tenant A's login` | KILLED |
| M21 | execution composition drops the gate | `cmd/core/execution_side.go`: `Modes: modeGate,` to `Modes: func() controller.ModeGate { _ = modeGate; return nil }(),` (first try `Modes: nil` did not compile) | `TestEveryControllerOfTheWritePathCarriesTheModeGate` compose_modes_test.go:35 `the controller of ten_aa has no mode gate` | KILLED |
| M22 | Trust composition drops the gate | `cmd/core/wire_decisions.go`: `if cfg.Modes, err = modeGateOf(...)` to `if _, err = modeGateOf(...)` | `TestTheRecordersConfigurationCarriesTheModeGate` compose_modes_test.go:17 | KILLED |
| M23 | no foreign key on the binding | `migrations/0081`: the `grant_mode_binding_config_fkey` constraint replaced by `CHECK (true)` | `TestAForgedVersionCannotBeBound` gate_test.go:176 `version 0 was bound`, `version 2 was bound` | KILLED |
| M24 | no version-chain trigger | `migrations/0080`: the `CREATE TRIGGER capability_mode_config_chain ...` line deleted | `TestTheDatabaseRefusesAForgedVersion` db_test.go:26 `version 3 was inserted directly` | KILLED |
| M25 | no immutability trigger | `migrations/0080`: the `CREATE TRIGGER capability_mode_config_immutable ...` line deleted | `TestAVersionIsNeverEditedOrDeleted` db_test.go:54 `UPDATE ... was accepted` | KILLED |

### Red commits (A1737)
Each commit checked out detached; `go test -race -count=1 <pkg>`.

| Red | Package | Observed |
|---|---|---|
| `cf6ea8f57` | `trust/modes` | `no non-test Go files ... [build failed]` FAIL |
| `b245befca` | `trust/modes/modestore` | `no non-test Go files ... [build failed]` FAIL |
| `432a7ba25` | `execution/controller` | `mode_gate_test.go:19:20: undefined: controller.ModeAnswer` (and `ModeInForce`) FAIL |
| `e16d9ab48` | `trust/recorder` | `mode_gate_test.go:25:22: undefined: recorder.ModeStep`; `w.w.Modes undefined` FAIL |
| `3cccc3685` | `orchestrator/portadapters/modegate` | `no non-test Go files ... [build failed]` FAIL |

All five fail to build because the code under test is absent, as the author describes; none passes. The contracts commit `6b4599b5b` is not claimed red.

### Toolchain checks at the head (Go 1.24.13)
- `gofmt -l services/core`: prints nothing.
- `go vet ./...` (services/core): no output.
- `python3 -I tools/codegen/generate.py --check`: `codegen OK: the committed types are exactly what contracts/schemas generate`.
- `go test -race -count=1` with the shim, all `ok`: `trust/modes` 1.2 s, `trust/modes/modestore` 26.7 s, `orchestrator/portadapters/modegate` 28.2 s, `execution/controller` 143.5 s, `trust/recorder` 107.6 s, `understanding`, `understanding/intentstore`, `understanding/interpreter`, `understanding/resume`, `orchestrator/portadapters/trust` 164.1 s, `internal/contracts` 17.3 s, `cmd/core` (whole package) 380.9 s. No failure, so no comparison against the base was needed.

### Findings
1. No survivor. 2. M11 is killed by an index-out-of-range panic, not an assertion (`trust/recorder/mode_gate_test.go`, `TestEachIssuedGrantIsBoundToTheSettingTheGateAnswered`); non-blocking, a length check would make the failure message readable. 3. The text says 24 mutants and lists 25 (M1 to M25).

### Not run
- Without the pgsodium shim (not available in the sandbox): tests that append signed Record events were run with the shim only. CI has the extension. No Docker; `make bench-up` not run.
- The tests of the 5 red commits were not run past the build failure (there is nothing to run).

## TRU-25 (A1836), 23 Dec

Session: TRU-25 slice agent (Claude), 23 Dec 2026, on the order of the IO. Migration `0081` is a PLACEHOLDER number (A1811); its SQL is edited here, so it needs one more independent read.

### Audit
| Item | `main`/branch already has | Missing |
|---|---|---|
| A1836: composite `(tenant_id, grant_id)` key for `grant_mode_binding` | The primary key was already `(tenant_id, grant_id)` (`0081`). The foreign key to `decision_grant` was `grant_id` alone (`REFERENCES decision_grant (grant_id)`) and `decision_grant` has only `grant_id` as its key (`0001:43`). | The foreign key on the pair, and the unique key on `decision_grant (tenant_id, grant_id)` it needs. |

Overlap check (AGENTS §3b): open PRs touching `0081` or `decision_grant`: none other than the stack (#1628, #1637 contain this branch).

### What changed
- `migrations/0081_grant_mode_binding.sql`: `ALTER TABLE decision_grant ADD CONSTRAINT decision_grant_tenant_grant_key UNIQUE (tenant_id, grant_id)` (no row changes, no write path; `grant_id` stays the primary key); `grant_mode_binding.grant_fkey` is `FOREIGN KEY (tenant_id, grant_id) REFERENCES decision_grant (tenant_id, grant_id)`; the separate single-column `tenant` and `grant_id` foreign keys are gone (the pair covers both, and `decision_grant.tenant_id` references `tenant`). The primary key, the `config_fkey` and the lookup index were already on `tenant_id` first.
- A bug the old shape had: tenant A's trust login could store a binding row of tenant A that named tenant B's grant (a foreign-key check reads the referenced table outside row security). Now refused.
- `orchestrator/portadapters/modegate/binding_key_test.go` (new): `TestABindingCannotNameAnotherTenantsGrant`, `TestTheBindingKeyAndForeignKeyAreTenantAndGrant` (catalogue: exact key, foreign keys, lookup index columns, the unique key on `decision_grant`), `TestEachTenantsLookupSeesOnlyItsOwnBinding`, `TestATenantLoginCannotInsertAnotherTenantsBinding`. Single use (same tenant binds the same grant twice refused) is the existing `TestABindingIsImmutableAndSingle`.

### Reading of the order
The order asks for a test where "two tenants with the same grant_id both bind". `decision_grant.grant_id` is globally unique (`0001`, primary key, ids are minted ULIDs), so two tenants cannot hold the same grant id and that case cannot exist; I did not weaken `decision_grant`'s key to make it. The test I wrote instead is the cross-tenant naming case above, which is the real hole.

### Red
Commit `22f93c040`: `go test ./orchestrator/portadapters/modegate/` (shim) FAIL: `binding_key_test.go:24: tenant A's login stored a binding that names tenant B's grant`; `grant_mode_binding_grant_fkey: got "" want "f|tenant_id,grant_id|decision_grant|tenant_id,grant_id"`; `decision_grant unique (tenant_id, grant_id): 0`.

### Hand mutants (each edit applied to `0081`, tests run, file restored)
| # | Edit | Killed by | Observed |
|---|---|---|---|
| 1 | `PRIMARY KEY (tenant_id, grant_id)` to `(grant_id)` | `TestTheBindingKeyAndForeignKeyAreTenantAndGrant` | `grant_mode_binding_pkey: got "p\|grant_id\|\|"` |
| 2 | grant FK back to `(grant_id) REFERENCES decision_grant (grant_id)` | `TestABindingCannotNameAnotherTenantsGrant` and the catalogue test | `tenant A's login stored a binding that names tenant B's grant` |
| 3 | lookup index without `tenant_id` | catalogue test | `config_idx columns: "capability_id,segment,config_version"` |
| 4 | `config_fkey` without `tenant_id` | the migration itself | `apply 0081: ... no unique constraint matching given keys for referenced table "capability_mode_config"` (every test in the package) |
| 5 | read policy `USING (true)` | `TestEachTenantsLookupSeesOnlyItsOwnBinding`, `TestWrongTenant` | `ten_aa reading grt_GC: 1 rows, visible want false` |
| 6 | insert policy `WITH CHECK (true)` | `TestATenantLoginCannotInsertAnotherTenantsBinding` (new; the first run of the suite did NOT kill it, so the test was added) | `tenant A's login stored a binding row of tenant B` |
| 7 | unique key as `(grant_id, tenant_id)` | catalogue test | `decision_grant unique (tenant_id, grant_id): 0` |

### Commands and results (Go 1.24.13, shim applied for the DB tests, reverted before staging)
- `go test -race -count=1 ./orchestrator/portadapters/modegate/`: ok.
- `go test -count=1 -run 'TestEveryTenantTable|TestEveryMigration' ./platform/db`: ok.
- `go test -count=1 ./platform/db` (full, shim): 6 failures: `TestAForgedReceiptCannotVoidASpentGrantOnTheHeldGuard`, `TestAForgedReceiptIsRefusedByEveryPath`, `TestAReplayedReceiptIsRefused`, `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled`, `TestNoRuntimeRoleCanTouchTheControl`, `TestWhenVerificationIsUnavailableTheInsertFailsClosed`: the known six environment failures (shim accepts forged signatures; no extension event trigger). Not compared to a separate base run; the six are the known set named in the order.
- gofmt (CI toolchain) clean, `go vet`, golint `[]`, `tools/lint/run.py` OK, neutrality guard exit 0.

## 2026-12-24 · waiver wording (A1895, interim)
Free text only, no behaviour change: refusal messages, comments, README, migration 0080 comment and `docs/design/operator-role.md` now say the committed capability evidence record is the only route to GOVERNED on a real tenant. Left as they are: the `founder_waiver` contract property and generated models, and the `CheckGoverned` branch that still accepts a record with `founder_waiver` set. A1895 says the route is removed "as the code"; the code still honours it. Architect to rule (contract bump under AGENT-15 plus a behaviour change).

## 2026-12-25 · EL finding: a founder_waiver value no longer admits GOVERNED (A2209, A2134)
- Finding: a string that only looks like a decision-record id admitted GOVERNED (`evidence.go` waiver branch). A1895 and A2134 remove the waiver as a route.
- Red first: `TestAFounderWaiverValueIsRefusedWhateverItSays` (well-formed id, free text, empty; with and without full evidence) and `TestGovernedNeedsEvidenceOnlyOnARealTenant` failed on `trust/modes` (red commit before the fix).
- Fix: `CheckGoverned` refuses any non-null `founder_waiver` with `CodeGovernedEvidence`; the branch that returned nil is gone. `ParseEvidenceRecord` still enforces the contract's pattern (the field is still in the v1 contract).
- Not done: removing the `founder_waiver` property is a contract version bump (AGENT-15, A2134); the Architect/Steward schedule it. The valid fixture `waiver_only.json` stays valid at the contract level and is refused by the check.
- Local: `go test ./trust/modes` ok; `modestore` needs pgsodium (not run locally; CI runs it).

# Session 2026-12-26 14:40 WAT · TRU-21 (HO)

## Session summary
- What changed: the spend (E8) reads the grant's mode setting in its own serializable transaction (`ledger.ModeReader`, `ExecutionGate.CheckIn`) and voids the grant when it no longer stands.
- Why: a hostile read of `main` after release A. E6b read the setting before the target was read (E7). A capability turned OFF in between still dispatched its write: one effect at the target, after the operator was told that the change applied (INV-17, REQ-TRU-017).
- Risks, and how they are contained: one more read in the spend transaction, by the same rules as E6b. It can only refuse. A change that commits after the spend has taken its snapshot is ordered after the spend, as for the kill switch and the policy.
- Tests added: `cmd/core/mode_during_revalidation_test.go` (the composed side and a real target, three moments), `execution/ledger/spend_policy_test.go`, `modegate/gate_test.go` (both questions answer alike in every case; the read is in the spend's transaction).
- Regression cases added: `cmd/core/mode_during_revalidation_test.go`. Red `eecf4b082`: a receipt and one effect in each of the three.
- Hand mutants: 10, all caught: the read dropped, its error swallowed, either reason lost, the refusal reported as a replay, either read made on the pool, no check for a missing transaction, the composition without the gate, an unknown answer let through.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read, then the Founder's merge.
- Open questions (owner): none.
- Files to read first: `execution/ledger/spend.go`, `execution/controller/mode_gate.go`.
- Do not touch: nothing held.

# Session 2026-12-26 17:40 WAT · TRU-21 · the reason of a capability with no mode set (A2285)

## Audit table (AGENTS §3a)

| Item of A2285 | What the base already had | Built here |
|---|---|---|
| A capability with no mode set is refused with a recorded reason | It was refused: the mode gate at T15 (`NO_CONFIG`). The evaluation ended UNKNOWN, no decision was recorded, and only a log line said why. The user had already been asked to confirm. | `trust/intake/steps_modes.go`: the last question of T11. REJECT, recorded before it is returned, with no confirmation asked. |
| A closed code, never free text | `modes.CodeNoConfig` is internal. `MODE_NOT_ENABLED` is about the deployment mode (REQ-TRU-011). | `CAPABILITY_MODE_NOT_SET` in `CoreReasonCode`. |
| Additive contract change with the AGENT-15 steps | `enums.v1` to `v4` are pinned. | `enums.v5`; minors 2.1, 3.1 and 4.15; the notes in `INVENTORY.md` and `README.md`; the models regenerated. |
| Failing test first | | Red commit `000842ea0`, pull request noema#1895. |

## Session summary
- What changed (PR links): noema#1895.
- Why: ruling A2285; REQ-TRU-017 ("A capability is inactive until the customer explicitly enables it").
- Why T11: PERD 23.3 lets T15 end only in ALLOW, and T12 to T14 have their own outcomes. T11 is the last step that may refuse a write as not permitted. The question comes after the policy and the finality gate, so their own answers are unchanged.
- Risks, and how they are contained: the question permits nothing. The Recorder's gate still reads the setting in the transaction that issues the grant, so a setting that appears or goes between the two is judged there. A setting that cannot be read ends in UNKNOWN, never "not set". The tenant is the session's; a tenant with no login is an error.
- Tests added (REQ-TRU-017, REQ-TRU-001, REQ-AUD-001, REQ-SEC-004; INV-03, INV-25): `trust/intake/mode_not_set_test.go`, `trust/recorder/mode_not_set_test.go`, `modegate/settings_test.go`, `cmd/core/mode_not_set_test.go` (the whole turn over real PostgreSQL, and its control), `tools/contracts/test_a2285_enums_v5.py`.
- Regression cases added: the same.
- Tests changed, none weakened: the pins that name the newest list, the minor of `TRUST_REFUSED` (4.11 to 4.15), the hash of `decision-record.v2`, and the golden `governed_body.v4.json` (the version of one event and the hashes that follow from it).
- Not done here: a write refused because the mode is OFF, READ or SHADOW, or because an ASSISTED step has no named approver, still leaves a log line only (A2285 names the missing mode alone). `errors.v5` maps no class to the code, so an agent is shown `UNDETERMINED`; the class is the Founder's (A1717).
- The registry of the docs repository gets the same line in docs#449.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants, 20, each caught (one needed a stricter test: a read must not even ask for its plan): the question skipped, asked of a read, asked of another tenant, a failed read taken as set and as not set, the answer inverted, only the first step asked, another code, another authority, the refusal not stopping the step, the call removed from T11; the reader with no time limit, with no name, for another capability, with an error dropped, with OFF taken as not set, with everything set; the record always at 2.0 and always at 2.1; the composition without the reader.
- Boundary and fault cases: no setting, OFF, a tenant with no login, an empty name, an ended context, a plan of two steps in both orders, a plan that is not valid (left to T14), a read whose planner fails, no reader, the Record failing (UNKNOWN, no ID).
- Try to break it: a client cannot name the tenant or the capability asked about (the session's and the plan's). A setting made between T11 and T15 lets the next turn go on; one removed does not exist, settings are only added. A replay of the turn evaluates again and records again, as every refusal does.

## Pre-work for the next agent
- Exact next step: SR reads noema#1895 after release C (noema#1794) has merged.
- Open questions (owner): the agent class of the code (the Founder); whether the other mode refusals get reasons of their own (the Founder).
- Files to read first: `trust/intake/steps_modes.go`, `contracts/README.md` (enums.v5).
- Do not touch: `trust/recorder/mode_gate.go`; it stays the gate that authorises.

# Session 2026-12-27 14:00 WAT · TRU-21, SR2's finding on 963cf2cf2 (HO, at the Steward's request)

## Session summary
- What changed (PR links): https://github.com/Noemai-org/noema/pull/1895 retargeted to `main` (release C, noema#1794, has merged) and `main` merged in (no conflicts, no rebase). T11 no longer asks for a capability's mode setting before T12's hand-over: for a write whose capability the mode ledger covers, T12 is asked first (it only reads), and when it hands the matter to a person (a breached clock, a spent dispatch budget) the setting is not asked about; a T12 that fails closed is not a hand-over, so the refusal stands. `decide.StepResult.GoesOn()` is added (the same two lines as in noema#1942, so the two merge without a conflict).
- Why: SR2 on `963cf2cf2` (NOT READY): with a breached clock and no mode set the outcome was REJECT, which raises no handoff (A225, A2121). A2285 keeps the refusal narrow: an absent mode only; OFF, READ, SHADOW and a missing approver are not recorded by this reason.
- Risks, and how they are contained: T12 now runs a second time for such a write (once in T11, once at step 12). T12 only reads (clocks, routing, the handoff-routed check, the dispatch count) and sets `slaPhase` to the same value, so the second run answers the same.
- Tests added: `TestA2320ABreachedClockIsHandedOverEvenWhenTheCapabilityHasNoModeSetting` (red first: T11 terminal, setting asked, seen failing before the fix) and `TestA2320ASpentDispatchBudgetIsHandedOverEvenWhenTheCapabilityHasNoModeSetting`; REQ-TRU-012, REQ-TRU-014, A2285, A2320.
- Mutants, all caught by the intake tests: hand-over never recognised; a failing T12 counted as a hand-over; always a hand-over; T12 asked with no mode reader.
- Regression cases added: the two tests above.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads the new head; the Founder approves; when this merges, noema#1942 (which carries the same fix) takes this version of `steps_t10_t12.go` on its next merge of `main`.
- Do not touch: `trust/recorder/mode_gate.go`.
