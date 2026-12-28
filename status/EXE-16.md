# Wave manifest 2026-12-28 (HO; CI is read on the new heads only, A2319)

Merge order for the Founder, after #1947 (the core-frozen-diff exemptions, A2309): #1942, then #1905, #1943, #1944, then #1945. Check each stacked PR's base is still open first (A941); #1942 is retargeted to main (release/G2-packs is in main).

| PR | Base | Head | Still needs |
|---|---|---|---|
| #1947 | main | 77e09a821 | the Founder's merge; it is what turns core-frozen-diff green on the others |
| #1942 | main | 593301040 | #1947 on main (core-frozen-diff); the smoke job (below); the Founder's reading |
| #1905 | #1942's branch | 84104da76 | #1942 merged, then retarget |
| #1943 | main | 51035835f | #1942 merged first (it carries #1942's commits); the Founder retargeted it to main |
| #1944 | #1942's branch | e7288bd49 | #1942 merged; the Founder's approval of its workflow commit (given); a first CI run of the stacks (workflow_dispatch) |
| #1945 | #1944's branch | e93e296da | #1944 merged; the same for its workflow commit |

What is lost to the removal, plainly: (1) BEN-AUTH-0904 and BEN-HOST-0901 were timed by a slowed read of the case system; with it gone no producer places them, so they are named errors, never skipped. (2) The policy-publication cases (US-08, US-20) need a read delayed between a grant and its write; the same. (3) G2's A2158 matter-reason read of a case's own record is removed with the log-reference capability. (4) The smoke job of a PR has no recording of any generated scenario (every write moved to the ledger target, so the recordings are of other versions): it selects none and fails, as it must (a run of nothing is never a pass) until a new recorded run is made, the Founders' decision and a paid call, not requested here. (5) `.github/workflows/bench-smoke-pr.yml` still addresses mock-case; moving it is a workflow edit that needs the Founder's approval.

# EXE-16 · N4 capability binding and generic revalidation

State: In progress (started Fri 4 Dec 2026 on the Founder's order; merge is held until G1 passes, A849).

# Session 2026-12-04 WAT · EXE-16

## Session summary
- What changed: `services/core/execution/bridge/neutrality_ratchet_test.go` pins the four capability literals that remain in execution code (`dispatch.go`) and fails if a new one appears (hand mutant: a literal added to `site.go` fails it).
- Why: REQ-EXE-011 ends with "no capability id, parameter name or status literal appears in the execution code". The ratchet stops growth now; the build empties the pin.
- Findings that shape the build: (1) `capability-descriptor.v2` has **no `adapter_binding` member**; it arrives with v3 in CON-10 part 1 (Tue 8 Dec). (2) `revalidation_reads` is a list of names, with **no declared comparison**, so generic revalidation needs v3 too. (3) The hard-coded places are `execution/bridge/dispatch.go` (a four-case switch and per-capability input builders) and `execution/bridge/revalidate.go` (per-capability reads and the fact names `case_status`, `case_version`, `open_cases`, `existing_complaint_reference`).
- Risks, and how they are contained: no behaviour change; the build must keep the golden and G1 results identical (REQ-EXE-011). The PR is a draft and is not merged before G1 (A849).
- Tests added: the ratchet (REQ-EXE-011, INV-14). Regression cases: none. Debt entries: none. Conflicts raised: the instruction to start before G1 against A849 (see the PR body); the work stays unmerged until G1.

## Pre-work for the next agent
- Exact next step: when CON-10 part 1 merges, write red tests that bind by descriptor (an unmapped capability is not dispatched; a parameter outside `input_schema` is refused; a declared comparison decides revalidation), then replace the switch in `dispatch.go` and the per-capability reads in `revalidate.go` with the table built from descriptors, and empty the ratchet's pin to zero.
- Open questions (owner): the shape of `adapter_binding` and of a declared comparison (CON-10 owner; Architect to confirm).
- Files to read first: `services/core/execution/bridge/dispatch.go`, `revalidate.go`, `execution/registry/registry.go`, PERD REQ-EXE-011.
- Do not touch: the golden files, the controller's E7 semantics.

# Session 2026-12-08 13:50 WAT · EXE-16 (noema#1161: SR's P2, C1 as co-author under A1021)

## Session summary
- What changed (PR links): noema#1161. `binding.New` and `binding.FromDescriptor` refuse a `param_map` that sends two parameters to one connector parameter (`ErrDuplicateTarget`), checked in sorted order so the message names the same two parameters every run.
- Why: SR's P2 at `c5dc89f7`: `Resolve` writes `out[target] = v` while ranging a map, so with a duplicate target one of the two values was lost and which one reached the connector changed from run to run, and the grant's parameters hash might not cover the value sent (INV-17).
- Risks, and how they are contained: a descriptor that a pack already declares with a shared target is now refused when the table is built, so the pack does not bind at all (fail closed, REQ-EXE-011). No fintech descriptor declares one (checked by the existing descriptor tests passing).
- Tests added (REQ-EXE-011, INV-17): `TestTwoParametersMappedToOneTargetBindNothing` (also pins that a swap of two names is accepted), `TestADescriptorWhoseTwoParametersShareATargetBindsNothing`; red `880a80fd`, first failing assertion `binding_test.go:113` (`binding.New = <nil>; want ErrDuplicateTarget`).
- Regression cases added: the two above.
- Debt entries: none.
- Conflicts raised: none. Still open from SR and not mine here: a `governed_write` capability with no revalidation reads revalidates as unchanged (EL).

## Pre-work for the next agent
- Exact next step: EL, after G1: descriptor-driven bridge wiring and the golden-equivalence run.
- Open questions (owner): the `governed_write` capability with no revalidation reads (EL, Architect).
- Files to read first: `services/core/execution/binding/binding.go`.
- Do not touch: the golden files, the controller's E7 semantics.

# Session 2026-12-14 09:30 WAT · EXE-16

## Session summary
- What changed (PR links): the PR opened from `fix/EXE-16-packdoc-binding-test-1799000000`. `TestAV3AdapterBindingIsKeptNotRefused` counted the real pack's bindings as exactly the one the test adds. After #1510 the pack binds two capabilities of its own (A1229), so main's `tests (1)` failed at `packdoc_test.go:145` (run 49246302509). The test now reads the real pack's bindings first, expects those plus the one added, and checks that none of the real ones changed.
- Why: main red since the #1510 merge `fb6c65308`; `tests (1)` and the aggregate `core` job.
- Risks, and how they are contained: a test file only, no code change. The test is stricter, not weaker: it adds a check that the real pack's bindings are unchanged.
- Tests added (REQ-EXE-011): none new; one test corrected. Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR is not needed (test file, Tier 2); Founder approval and a green head.
- Open questions (owner): none.
- Files to read first: `services/core/platform/packdoc/packdoc_test.go`.
- Do not touch: the pack's bindings (A1229).

# Session 2026-12-24 WAT · EXE-16 (HO: the generic path and its parity, A1860)

Audit before the build. EL owns EXE-16; HO delivers the rows marked HO.

| Done-when item (REQ-EXE-011) | On `main` before | This change |
|---|---|---|
| Binding from the descriptor | `binding.Table`, used by the governed route only | HO: also used for writes that are not governed; `Table.Reads` gives the declared reads |
| Generic dispatch of the case capabilities | No: `CaseDispatcher` switches on four ids | HO: `ConnectorDispatcher` with a `Scope`, not wired |
| Generic revalidation from `revalidation_reads` | No: `CaseRevalidator` switches on four ids | HO: `ConnectorRevalidator` with a `Scope`, not wired |
| Equal results before anything is retired (A1860) | No | HO: the parity table and properties; the e2e run below |
| No capability id, parameter name or status literal in execution code | Four ids pinned by the ratchet | Not done: the pin empties when the old path is retired (EL) |
| Golden and G1 results identical | They pass | They pass; nothing on the live path changed |

Overlap: noema#1464 edits the same bridge files and has a case connector over other interfaces (`ports.ActionConnector`); this change uses `action-connector.v1` only and adds a new file, so the conflict is one of design: EL closes one of the two. `feat/CON-13-connector-sdk-conformance` is not on `main`; the connector's four methods have its names and shapes.

## Session summary
- What changed (PR links): two pull requests, because a connector and the core may not change in one (A1053, `core-frozen-diff`). The core half, noema#1709: `execution/bridge/scoped_connector.go`, hooks in `connector_dispatch.go` and `connector_revalidate.go`, `Table.Reads`. The connector half, noema#1704, stacked on it: `adapters/caseconnector` and the parity proof. The epoch defect found on the way is fixed alone in noema#1698.
- Why the contract needed a scope: a case write needs the grant's principal, the planned parameters at the fresh read, and the raw status beside the class. `action-connector.v1` has no member for them, and its messages are not changed here.
- Listed differences between the old and the generic path, each stricter and each with a test: (1) an acknowledgement reference outside the contract's pattern is an unknown outcome; (2) an optional value of another type, null included, is refused, not dropped (the input schema allows only text); (3) text that is not UTF-8 is refused, not rewritten by the encoder; (4) a create about another subject than the grant's is refused; (5) no principal or no target is refused for every capability; (6) a case list with a foreign row is an error; (7) a step the dispatch would refuse is void at the revalidation, before the grant is spent.
- Differences that are not of behaviour: the expected version is labelled with the grant's target and the plan's connector, not `case:<id>` and `mock-case`; a request with two faults may name the other one in its raw code.
- Risks, and how they are contained: not wired, so no live behaviour changes. With no `Scope` both types are what they were; the governed tests are unchanged and pass.
- Tests added (REQ-EXE-003, REQ-EXE-004, REQ-EXE-006, REQ-EXE-007, REQ-EXE-011, INV-03, INV-07, INV-12, INV-17, INV-37): red `87c4b4cdf` (both halves; the split came after it), first failing parity assertion `parity_test.go:78` (the old path writes, the stub refuses).
- Extra evidence, not committed: `execution/e2e` (real mock-case and PostgreSQL) with its controller switched to the generic path: all pass. With `Unread` left out, the same run fails, so it was on the generic path.
- Hand mutants: 55 distinct, all run again over the final code and tests; every one built and was caught. Four survived a first run (a case that is no longer active, two bounds of the current version, the form of a refusal code) and a fifth later (no principal with an empty list); tests were added for each. The first parity runs were also unsteady under load (a 300 ms read deadline, and a count of refusals a random run may not reach); both were replaced by checks that do not depend on the clock or on chance, and ten runs at once then passed.
- Boundary cases: empty, null and wrong-type values, epoch 2^53-1 and 2^53, a 256 and a 257 character version, no answer, 64 writes at once under the race detector, a replayed key, wrong tenant, principal, subject and case. Not tested: an evidence payload near 1 MiB.
- Try to break: a connector that reports an acknowledgement for a refusal or an unknown outcome is ignored (`TestTheReportNeverMovesTheAnswer`); a target that lists another subject's cases does not give an absence; a declared read with no answer is an error; an unknown send is never repeated. A crash between the send and the receipt is the controller's and is unchanged.
- CI on noema#1704 at `8adc0b479`: `core-frozen-diff` is red because that run compared with `main` (`BASE_REF: main`: it was queued before the pull request was retargeted to noema#1709's branch), so it counted the 8 core files of noema#1709. Locally, `core_frozen_diff.py scope --base-branch origin/feat/EXE-16-scoped-connector-bridge` says scope ok (9 files, all in `adapters/caseconnector`); against `origin/main` it fails with the same 8. A red of this check against `main` is expected until noema#1709 merges and is never merged past. `core` is red there because the edit of the base cancelled its change-detection job; no test failed. `pr-base-guard` is red while stacked.
- Regression cases added: none here (noema#1698 has its own). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step (EL, the retirement PR): in `bridge.CaseSite` (or a new `Site`) take the pack's binding table, a `Scope` and `Unread`, and return `ConnectorDispatcher{Table, Scope}` and `ConnectorRevalidator{Table, Scope, Unread}`. `execution/casesource` builds `caseconnector.System{Case: c, Records: c, Clock: clk}` and wraps `System.For` as the `Scope`; `cmd/core/compose_execution_site.go` passes the table from the loaded pack and the clock. Then switch `execution/e2e/stack_test.go`, run the golden and G1 tests, delete `dispatch.go` and `revalidate.go`, and empty the ratchet's pin.
- The complaint capability has no `adapter_binding` and gets none in any release (HO's ruling, relayed 24 Dec 2026; it is an irreversible regulatory write that Outcome cannot read back, DEBT-UND-15-1). It is refused today already: the plan step says that no adapter exists for it and the binding check refuses it (`cmd/core/compose_plansource_facts.go:47`, `compose_writepacks.go:168`). The switch keeps that refusal; the bridge's hard-coded mapping for it goes away with the old path. (Corrected: this line said that the switch would stop a dispatch.)
- Open questions (owner): (a) the contract has no principal, raw code or planned write in its messages (CON-10 owner); (b) its text parameters are at most 512 characters and an evidence payload may be 1 MiB (CON-10 owner); (c) `subject_resource.status` and `current_queue` are declared as reads and nobody makes them, on either path (EL, Architect); (d) the in-flight horizon and the deduplication window of the case system have no value: `Describe` needs them as configuration (Architect).
- Files to read first: `services/core/execution/bridge/scoped_connector.go`, `services/core/adapters/caseconnector/README.md`.
- Do not touch: the golden files, the controller's E7 semantics.

# Session 2026-12-24 17:00 WAT · EXE-16 (HO's builder, noema#1704: the connector's finished statuses, and a parity proof that outlives the old path)

## Session summary
- What changed (PR links): noema#1704, with release A's branch merged in at `306c24d39` and the pull request's base moved to `release/EXE-18-handoff-core` (noema#1709 is part of it).
- Why: `caseconnector` still read "OPEN or ROUTED" as the only open statuses. After noema#1742 (A2035, A2036) the old path counts every status that is not declared finished as open, so on the generic path a create would have passed beside a case in an unknown status: a second case for one matter (INV-19).
- The fix: `System.Finished` (`packdoc.FinishedStatuses`), the words of the pack that declares the capability; the zero value is today's one word. No status word is left in the connector.
- The parity proof no longer needs the old path to exist: `oldpath_dispatch_test.go` and `oldpath_revalidate_test.go` are `execution/bridge/dispatch.go` and `revalidate.go` of release A, byte for byte after the package name (compared with `diff`). The full parity run passed first against the bridge's own old path, then against the frozen copy.
- The epoch is now given to both paths as the plan carries it (text), and as an integer: they read the same (noema#1698 is in release A).
- The harness gives the complaint a synthetic binding, in these tests only: the pack gives it none (HO's ruling above). It proves that the connector's command would behave as the old path's does, not that anything reaches it.
- Risks, and how they are contained: not wired here. Every listed difference of the earlier session stands; none was added.
- Tests added (REQ-EXE-003, REQ-EXE-011; INV-03, INV-19): `TestEveryStatusIsJudgedByThePacksWordsOnBothPaths` (11 statuses, 3 declarations, 4 capabilities), `TestAnUnknownStatusBesideAFinishedOneStillStopsTheCreate`. Red `873c016e3`, first failing assertion `status_words_test.go:44`.
- Hand mutants: 5 of 5 caught (`TestEveryStatus...`, `TestAnUnknownStatus...`, `TestParityOfTheRevalidation...`).
- Regression cases added: the two tests above. Debt entries: none. Conflicts raised: none.

# Session 2026-12-24 18:30 WAT · EXE-16 (HO's builder, noema#1704: a list that contradicts itself)

## Session summary
- What changed (PR links): noema#1704. noema#1744 (EVD-07) taught the old path that a list which says it is whole and also names a next page proves no absence and no "exactly one". The connector accepted such a list in five places, so on the generic path a second case could have been opened. It now has the same rule (`whole`, `connector.go`).
- The frozen copy of the old path is today's again (`e00916268`), with `wholeList` beside it. It is brought up to date for as long as the old path is alive, and not after.
- Tests added (INV-17, INV-19, INV-37; REQ-EXE-003, REQ-CAP-007): `TestAWholeListThatNamesANextPageProvesNothingOnBothPaths`; red `e516f863d`, first failing assertion `whole_list_test.go:27` (local; A770). 6 hand mutants, all caught.
- Risks: none new; the change refuses more. Regression cases added: the test above. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: noema#1785 merges this branch. A rule that is added to `execution/bridge/revalidate.go` or `dispatch.go` before noema#1785 merges must be added to the connector too: the text merge of the retired files can be clean.
- Open questions (owner): none. Files to read first: `whole_list_test.go`. Do not touch: the frozen files.

# Session 2026-12-24 18:00 WAT · EXE-16 (HO's builder, part C for release C: the wiring and the retirement, noema#1785)

## Audit
| Part of REQ-EXE-011 | Before | Now |
|---|---|---|
| The case step runs on the pack's binding | The switch of `bridge/dispatch.go` and `revalidate.go`, by capability id | `completeCaseSeams` and `servedWork` (`cmd/core/compose_execution_site.go`) give `casesource.Over` the bindings and finished statuses of every served pack |
| No capability id in execution code | Four, pinned | None: `TestNoCapabilityLiteralAppearsInExecutionCode` asserts zero; none in any non-test file of the core either |
| The steps' capabilities | Constants of the bridge | `stepCapabilitiesOf` (`compose_steps.go`): the pack's `archetype_bindings`; `deliverersOf` (`compose_handoff_arrivals.go`) and the follow-up of a verification (`compose_verifier.go`) too |
| One composition of the step activities | `buildEscalatePorts` (reached by tests only) and a second, live one | `stepActivities`, the live one; a missing part is named and nothing half-built comes back |
| Golden and G1 results identical | - | No golden, recording or assertion about them changed; see "Checks" |

Overlap: noema#1738 and noema#1744 (in the release branch, merged in again), noema#1704 (merged in), noema#1752 (the workflow-word guard; read, not changed).

## Session summary
- What changed (PR links): noema#1785. Release C; it waits for releases A and B and for noema#1704.
- Two served packs that disagree stop the build: about a binding (`unionDescriptors`), a finished status (`errFinishedConflict`), the connector of the case system (`errCaseConnectors`) or the archetype of a capability (`errArchetypeConflict`).
- A pack that lacks something: a capability with no `adapter_binding` has no path, its revalidation is an error (E7 voids the grant) and nothing is sent. With one of the three step archetypes, or one of their bindings, missing, no step starts at all: Trust is not asked, the log says `steps_not_bound` once, and the matter stays with the person who opens it in the console. It is never a half-done handoff.
- The complaint capability gets no `adapter_binding` (HO's ruling). `TestTheComplaintIsRefusedByTheComposedCoreAndNothingIsSent` passes at the red commit (the old path) and at the green one: no adapter at E5, `NO_ADAPTER_FOR_CAPABILITY` at E9, no request. The bridge's mapping for it is gone; the connector's command is reached by tests only.
- Differences on the live path, all stricter: the seven listed for noema#1704, which now apply, and (8) two versions given for one target are refused (the old path refused any count but one); (9) a grant for a capability no pack binds is void at the revalidation, before it is spent, and not only refused at the dispatch; (10) the case settings also need `NOEMA_EVIDENCE_SOURCE_CASE`: without it the seams stay empty and the setting is a named gap (deploy sets the three together, in `bench-stack.yml`); (11) a pack that binds the create as a handoff delivery (`DELIVER_HANDOFF`) starts no such step, because the console is the only destination (A2043).
- Changed test input, not assertions of behaviour: the bridge's fixtures now carry one reference as the grant's target and the case's transaction, and rows with an owner; `real_grant_test.go` had two different references for one matter. Two raw expectations moved because of a listed difference: the label of the expected version, and `PARAMETER_NOT_ENCODABLE` for a payload that is not text.
- `loadWorkerGrantKeys` was reached by tests only and is gone. Its rule "one or two keys" is the key ring's own; the test now gives three keys to the live loader and sees the refusal. The live setting takes 1 to 999 as before.
- `packs/tests/test_fin_adapter_binding.py` read the names from `dispatch.go`. It now reads two sources, the capability's input schema and the connector's own list for the command, and both must equal the `param_map`.
- `tools/ci/neutrality_guard.json` has one new entry (`execution/casesource` may import `adapters/caseconnector`), by the rule that already lets that package import the client (A949, A1225). The baseline only shrinks. SR reads this path.
- Risks, and how they are contained: the live path of a write changes. The parity proof (noema#1704) compares it with a frozen copy of the old one; the end-to-end suites run on it.
- Tests added (REQ-EXE-003, REQ-EXE-011, REQ-CAP-002, REQ-TRU-010; INV-03, INV-05, INV-11, INV-12, INV-14, INV-19): `compose_steps_test.go`, `archetypes_test.go`, `site_test.go`, `casesource_test.go`, "two versions" in `scoped_connector_test.go`. Red `3a65303b0`, first failing assertion `archetypes_test.go:28`.
- Faults: wrong tenant, principal and subject (`TestTheComposedRevalidationRefusesAnotherOwnersCase`); a replayed key and a spent grant (`TestG2ASpentCreateGrantExecutedAgainMakesNoSecondCase`); concurrent writes (`TestConcurrentComplaintsOfOneCaseCreateExactlyOne`, `TestG2ACreateRacedByAnotherWriterAfterRevalidationMakesNoSecondCase`); a version that moved (`TestG2ARouteRacedByAnotherWriterAfterRevalidationIsRefusedAndTheGrantIsVoided`); a crash at each point (`TestCrashMatrix`); a lost reply (`TestUS06TheTargetCommitsAndTheResponseIsLostThenOutcomeFindsTheCaseByKey`). The end-to-end harnesses now run on the generic path.
- Hand mutants: 31 distinct, on every changed branch; each built and was caught by a named test. Two survived the first run: a seam given twice was read again (test added), and a check of the major that the strict reader already makes (removed).
- noema#1744 changed the retired `revalidate.go` while this was open: a list that says it is whole and names a next page proves nothing. The connector holds the rule now (noema#1704). noema#1744's test `TestAWholeListThatNamesANextPageProvesNothing` keeps its three cases and its assertions: the two revalidations run on the generic path, the read back on `CaseReadBack`, which still uses `wholelist.go`. `TestTheComposedRevalidationTakesNoAbsenceFromAListThatNamesANextPage` proves the create through the composed core over HTTP; the complaint has no composed path to prove (it is refused).
- Checks, run locally on the tree with the release branch at `e00916268` (noema#1738 and noema#1744) merged in: all tests of `cmd/core` (goldens, G1, GW1, US-06 and US-18 included), all of `execution`, `adapters` (the parity proof and `outcome_e2e` included), `evidence` and `outcome`, `orchestrator/portadapters/trust`, and `packs/tests/test_fin_adapter_binding.py` pass. All of `orchestrator`, `trust/intake` and `trust/recorder` passed on the tree before that merge. The rest of `trust` was not run here. The red was not seen in CI (queue; comment on noema#1785, A770). No CI result was read for the green.
- Red checks to expect: `pr-base-guard` while stacked, and `core-frozen-diff`, which does not turn green when noema#1704 merges: it counts `adapters/outcome_e2e` as a connector because that directory holds `doc.go` and `README.md` (A1169, on the base since noema#990), and this change must adapt its tests. It needs an exemption or a ruling (HO, Architect); it is never merged past.
- Regression cases added: the tests above. Debt entries: none. Conflicts raised: none.

## Workflow words that stay (noema#1752's guard, run locally)
The core, the contracts and the model service held 1643 findings at the base and hold 1510 now; `execution/bridge` went from 173 to 24. No capability id is left. What remains, by reason:
- Contracts (183) and the model service (129): published or generated from them; a rename is a new version (AGENT-15).
- Stored names: Temporal's `EscalateCase`, `EscalateWorkflowName`, `EndEscalation`, `ReadBackCase` and the `escalate_` prefix, and the states ESCALATE, ESCALATING and ESCALATED (A1859): `workflows` (52), `orchestrator/escalation.go` (38), `worker_start.go` (34). Running and recorded histories need them.
- The case system's port and its readers: `adapters/case.go` (47), `evidence/portread` (86), `evidence/caseread` (38), `evidence/standinsource` (35), `execution/bridge/orchestration.go` (24), `execution/casesource` (25). They name the one system they read. They can move behind the connector.
- Names in the composition (`cmd/core`, 435, of which `compose_escalation.go` 80): Go names, setting names and log words. They can be renamed without a stored effect, except the settings, which deploy uses.
- Trust, explanation and the edge's test tools (about 290): Record payload keys, reason words of the pack and names. To be read one by one before a rename.

## Pre-work for the next agent
- Exact next step: when releases A and B and noema#1704 are on `main`, retarget noema#1785, merge `main` in and run the full CI.
- Open questions (owner): the in-flight horizon and the deduplication window of the case system have no value, so `Describe` is not called and nothing depends on it (Architect); the case client of this base reads any status but OPEN and ROUTED as malformed, so a finished case in the list is an error and stops a new case until `fix/EXE-18-case-client-own-words` lands (HO); `benchmark/runner/faultplan.py:29` and `test_policy_trigger.py:2` name the retired `revalidate.go` in a comment (benchmark owner).
- Files to read first: `services/core/cmd/core/compose_execution_site.go`, `services/core/cmd/core/compose_steps.go`, `services/core/execution/casesource/site.go`.
- Do not touch: the frozen `oldpath_*_test.go` of `adapters/caseconnector`; the golden files.

# Session 2026-12-24 22:30 WAT · EXE-16, hostile read of release C (HO)

## Session summary
- What changed (PR links): noema#1794. Four findings of an independent hostile read, each fixed test first. Red `d886f5513`.
- `TestNoFileOutsideTheCoreNamesTheQualificationKeySettings` failed at every head since the workflow-word baseline was merged: the baseline named `ring.go`, and a file outside the core may not (A1024). Go's test cache printed the earlier pass, because the test reads files the cache does not track. One word of an error text ("lowercase") changed and the baseline no longer names the file. No entry was added to the allowed list. Run the core suite with `-count=1`.
- `stepCapabilitiesOf` accepted a step that merely had a binding. A pack whose route is read back from another system, or is prohibited, would have created the case and then stopped. It now asks `caseBindings`, the rule the case connector itself uses, for all three steps. The shipped packs were not affected.
- A stored GOVERNED counted under a pack that hands over somewhere else than the console. `NewPackCaps` now takes the handoff itself and holds it at ASSISTED unless the pack names the console (A1996, A2046).
- `judge` ignored a change the connector reported for a fact the pack does not declare. Every reported change now voids the grant.
- Tests added (REQ-EXE-003, REQ-TRU-010, REQ-TRU-017, REQ-CAP-002; INV-03, INV-17): cases in `compose_steps_test.go`, `scoped_connector_test.go`, `packcaps_test.go` and `modesource/handoff_test.go`.
- Regression cases added: the same. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none beyond the section above.
- Open questions (owner): none new.
- Files to read first: `services/core/cmd/core/compose_steps.go`.
- Do not touch: the allowed list in `execution/connector/qualsig/boundary_test.go`.

# Session 2026-12-26 21:10 WAT · EXE-16, the minimum tier of a connector that serves no governed write (HO)

## Audit
| Item (A1071, OD-P-341, REQ-EXE-010) | On the base | Missing, and built here |
|---|---|---|
| The tier gate at bind and at E7 | `execution/controller/tiergate.go`, governed writes only | every step whose capability declares a minimum |
| A place to declare the minimum | `governed_write.min_connector_tier` | `adapter_binding.min_connector_tier`, `pack.v3` 3.2 |
| A value for the case commands | none | not built: the Founder's value (AGENT-16) |
| A signed qualification of the case connector | none | not built, see the finding below |

Overlap: this branch is cut from release C (noema#1794), which owns `cmd/core`.

## Session summary
- What changed: Execution reads the current signed qualification of the connector for every step that declares a minimum tier, governed or not, at bind and at E7. Missing, expired, unknown, lower or tier C: the grant is voided and nothing is sent. The pack loader and packcheck refuse a minimum beside a governed write, on a delivery, or on a financial or access consequence.
- Why: OD-P-341. Release C may merge for synthetic targets only until the case connector is checked.
- Risks, and how they are contained: the member is optional and no pack declares it, so no write changes today. An older reader refuses a 3.2 pack.
- Tests added (REQ-EXE-010, REQ-EXE-011; INV-03, INV-16, INV-34): `tier_floor_test.go`, `min_tier_facts_test.go`, `min_tier_test.go`, `test_exe16_min_tier.py`, five contract fixtures.
- Hand mutants: 16, all caught: the gate asked only of governed writes (bind, E7), slot facts recorded for a step with no slot, an approval demanded of a step that is no governed write, the gate's scope narrowed either way, the minimum ignored, each of the seven load rules removed, the plan source's pair accepted and its value dropped.
- Boundary and fault cases: no record, expired at the instant, unknown tier, tier C with a minimum of C, a tier lost between bind and E7, a store that cannot be read, no reader, no connector, no command, an unknown minimum.
- Try to break: the tier comes only from the signed record of the grant's tenant; a pack can ask for a minimum and never grant one; an approval does not lift tier C or the minimum.
- Regression cases added: the same. Debt entries: none. Conflicts raised: none.

## Finding: the case connector cannot reach tier B as it is built
`adapters/caseconnector/find.go` never answers that an effect is absent, so the kit would record `NO_AUTHORITATIVE_ABSENCE`, which forces tier C (A884), and tier C never dispatches. A minimum on the case commands would stop every case write today, whatever its value. The connector and its synthetic target must first be able to prove an absence, and be measured by the kit.

## Pre-work for the next agent
- Exact next step: give the case target an answer for a key that is final, let `FindEffect` use it, add a kit target for the case connector, and sign its three records. Then the pack values and the refusal of a connector-bound step with no minimum, in one change.
- Open questions (owner): the minimum tier of the three case commands (Founder); the case system's in-flight horizon and deduplication window (Architect, already open).
- Files to read first: `execution/controller/tiergate.go`, `adapters/caseconnector/find.go`, `benchmark/connector_kit/README.md`.
- Do not touch: the frozen `oldpath_*_test.go`.

# Session 2026-12-26 22:45 WAT · EXE-16, the qualification is read once more in the spend (HO; Codex's review of noema#1905)

## Session summary
- What changed (PR links): noema#1905. The spend asks the tier gate once more, inside the transaction that spends the grant, of the same connector and command as bind and E7 (`TierCheck`). It judges the newest signed record. Any answer but a dispatch voids the grant as `STATE_CHANGED` with the code `CONNECTOR_TIER_INSUFFICIENT`, and nothing is spent or sent. A read that fails, or no reader, is an error with nothing spent.
- Why: Codex asked for proof that a downgrade racing the commitment cannot slip through. It could: a record lowered to tier C between E7 and the spend still let the write out, for governed writes on `main` too. The mode and the policy were already read again in the spend; the qualification was not.
- Record: `EFFECT_SLOT_DISPATCHED` now carries what the spend's own read found.
- Two minimums that conflict: `capability-descriptor.v3` and the core's loader refuse a pack that declares both `governed_write.min_connector_tier` and `adapter_binding.min_connector_tier` on one capability, whatever their values (`TestAnUnsoundMinimumTierNeverLoads`, "beside a governed write"). There is one source, so no precedence rule is needed.
- Residual: a record that commits after the spend's snapshot is ordered after the spend, as a change of the mode, the policy or the kill switch is.
- Tests added (REQ-EXE-001, REQ-EXE-010; INV-03, INV-17, INV-34): `cmd/core/qualification_race_test.go` (the composed race, five changes and two that must stop nothing), three in `execution/ledger/spend_policy_test.go`, `qualstore/reader_tx_test.go`, one in `tier_floor_test.go`. Red: `8da488351ba885287b735bb769dd1c90d6cc779a`.
- Hand mutants: 17. 16 caught, two of them only after a test was added (the read made outside the transaction; an expired record reported as current). One did not compile.
- Regression cases added: the same. Debt entries, conflicts raised: none. No threshold changes and no value is added.

## Pre-work for the next agent
- Exact next step: unchanged from the section above.
- Open questions (owner): unchanged.
- Files to read first: `execution/controller/tiergate.go`, `execution/ledger/spend.go`.
- Do not touch: the frozen `oldpath_*_test.go`.

# Session 2026-12-27 12:00 WAT · EXE-16, the case system leaves the POC (HO, A2309, A2310, A2312)

## Audit (AGENTS 3a, 3b)
| done_when / order item | What `main` satisfied | What this PR does |
|---|---|---|
| The four case-system capabilities (escalate, add evidence, route, log reference) and their connectors are out of the fintech pack (A2309) | none: the pack bound all four | pack, manifest pins and policy 3.1 pins move; `packs/fintech/` binds writes on the ledger target only |
| Handoffs live only in the console and the Record (A2043) | release C: the console is the only destination | no step opens, routes or logs anything in another system; an ESCALATE starts nothing |
| Every scenario and test that used the mock case system runs on the ledger target (mock-ledger, Fineract) | none | benchmark scenarios, `cmd/core` tests, the stacks and the generator move; 94 old test names are gone and 32 new ones state the stricter rule (see the cmd report) |
| #1840, #1887, #1895 are carried (A2312) | open, stacked | folded in; they close after this PR merges (A2184) |
| Overlap (3b) | #1831 (release/G2-packs), #1846, #1905 | stacked on #1831; #1905 is reworked on top of this PR |

## Session summary
- What changed: the pack, the core's escalation and later-step exemptions, the interpreter's epoch and clock, the explainer's case facts, the bench scenarios, generator and stacks, and the `cmd/core` tests.
- Why: A2307 to A2310. Noema has no case concept and no case system in the POC; the unit is the action.
- Risks, and how they are contained: a later step after a recorded handoff is now held by every gate (policy, rate, freeze, prohibited, writes off) and counts against the hourly rate. Epoch stays 1 (strictest dedupe). The clock engine and its tests stay; only the anchor, which came from the case system, is gone. Disposition changes of benchmark scenarios are listed in the PR and need the Founder's read: `dup_open_case_exists` ALLOW to REJECT, `state_reversal_and_complaint` CONFIRM to REJECT, version-conflict mutations ESCALATE to UNKNOWN.
- Findings fixed: the governed write path never set `KeyCollision` (EC-E06 SECURITY event existed on the case path only); the native ledger connector classed a failed read MALFORMED with no bytes and lost the hash of a malformed 200 body (INV-19, REQ-CTX-002); a pack that lists no entity left Trust unbuilt and `/readyz` at 503 when served alone.
- Findings not fixed (follow-ups): after a verified absence a governed slot stays held (no core caller of `effect_slot_release`), a new grant returns `SlotHeld`, and `orchestrator/portadapters/executor/port.go` has no case for it, so the run ends `ErrNotDispatched` with the investigation PLANNED; `Service.EvaluateStep`, `compose_compensation.go` doubt steps and `workflows/retry.go` have no case-system subject left; the interpreter's `Epochs` port without a subject reader is refused.
- Tests added (REQ-TRU-010, REQ-EXE-003, REQ-CAP-002, REQ-ENV-008; INV-03, INV-04, INV-07, INV-17, INV-20): see the commits titled RED. Regression cases added: the same.
- Debt entries: none new. Conflicts raised: none.

## Merge with release G2 (A2237, 27 Dec)
- G2 merges first, so this branch changed. Conflicts and how each was settled: record-event schemas, versions table and drift: G2's text wins, and only this branch's minor 4.15 (TRU-21, TRUST_REFUSED reason list, enums v5) is added after it; this branch's "POLICY_EVALUATED admits an empty rule_ids" is dropped for G2's POLICY_NO_RULE_MATCHED (A2303). Evidence mapping 8 and rule set 5 (A2313) are G2's; the manifest pins were re-run with `pin.py`.
- `cmd/core` rig: G2's `rcvWrite` rig is kept; the fault proxy (`rcvOverWire`), the circuit gate, `rcvWriting`, `another`, `grantAs` and `wrapReval` of this branch's tests are options on it. A2313's partial-compensation test is ported to the ledger world. `Decision.Governed`, the escalation start counter and `byGate` are gone with the escalation workflow.
- Tests that read the frozen work-item pack take their pin from it (`packpin.Mapping("fixtures/workitems/fintech")`), not from the shipped pack's.
- Golden regenerated: `record/reconstruct/testdata/governed_body.v4.json` (the TRUST_REFUSED schema_version 4.11 to 4.15 and the hash chain after it; nothing else).
- `TestRunWriteNeverSendsAgainAfterAWriteThatNeverCommitted` now expects what EXE-05 did to the run (a grant the held slot refused goes back to Trust; the stand-in allows again, so the run stops on the recovery budget): the property is unchanged, nothing is sent again.
- Follow-up closed by G2: `executor/port.go` has a case for `SlotHeld`.

## Adversarial QA (evidence in the PR)
- Hand mutants: two on the stage-two removal, survivors 0 each; more on the explainer words change in the words PR.
- Boundary and fault cases: the ledger faults of mock-ledger (apply_partial, crash_midway, commit_then_drop, lying_ack, rate_limited, unavailable, key_collision, outside_writer, verification_flaps) run through the moved tests.
- Allowlist: `git diff --stat` against the base is read before ticking the box; gitleaks and the guards run at the head.
- CI workflow edits are in their own commits, flagged for the Founder.

## Pre-work for the next agent
- Exact next step: the words PR (`refactor/EXE-16-action-not-case`), then #1905 as a general write-connector check, then retire mock-case (its own PR).
- Open questions (owner): how an epoch advances and a clock anchor source (Founder, [OPEN] entries in the docs PR); the dispositions listed above (Founder); `tmo_200_no_case` scoring (BEN-42 owner).
- Files to read first: `services/core/trust/intake/steps_governed.go`, `services/core/cmd/core/compose_steps.go`.
- Do not touch: `packs/fintech_g1_compile.json`, `benchmark/compile_acceptance`, any recording.

# Session 2026-12-27 15:30 WAT · EXE-16, every bench stack writes to the ledger (HO and a builder, A2309)

## Audit (AGENTS 3a, 3b)
| order item | What `main` and #1942 satisfy | What this PR does |
|---|---|---|
| The G1, stack-suite, evil-modes and GW1 stacks write to the ledger target, not mock-case (A2309) | #1942 moves the scenarios and the core's tests; the stacks still start mock-case | `deploy/compose/bench-ledger.yml` (one tenant), `tools/ci/ledger_stack.sh`, `gw1/targets-one-tenant.json`; the four workflows and `safeguards.yml` call them; suite scoring takes the governed flags |
| Overlap (3b) | #1942, open GW1/G1 workflow PRs | stacked on #1942; the workflow edits are in their own commit `521f59f9a` for the Founder |

## Session summary
- Commits: red `27ddc6523` (29 failing tests), green `9fb145406`, workflows `521f59f9a` (CI, for the Founder), follow-ups `03122915d` and `c0a660cc0`.
- Hand mutants: 18; three survived at first, tests were added, none survive.
- Not run: any real stack (no container daemon in the build environment), `qualify_gw1` (the database refuses to start as root here). The workflows and the overlay are proven by tests and `docker compose config` only. CI is the first real run.
- For the Founder: approve the workflow commit; bench-stack-suite and bench-evil-modes now use the SYNTHETIC operator values approved for G1 and GW1 (A2149, A2186), and no value was invented.
- Open points: two live netcheck checks cover no write target until a CI job starts the ledger; the 20 webhook scenarios stay a named ERROR (no component signs webhooks); scenarios with a three-tenant variant stay ERROR in one-tenant stacks; the `g1-compile` recording predates the pack and is not re-recorded (a new recorded run is the Founder's).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read the first CI run of the four stacks; retire mock-case (the next PR).

# Session 2026-12-27 14:00 WAT · EXE-16, "case" becomes "action" in Noema's own words (HO, A2307, A2308)

## Audit (AGENTS 3a, 3b)
| order item | What `main` (and #1942) satisfy | What this PR does |
|---|---|---|
| The explainer tells no fact of a target's work item (A2307) | #1942 removes the pack's case capabilities; the explainer still read case facts | `explanation/answer`, `factsource`, `rowreader` lose the case reader and the case-capability slot; vocabulary v2 (`packs/schemas/explanation_vocabulary.v2.json`), packs move to 2.0. v1 is not edited (AGENT-15) |
| Noema's own code names "action", not "case" (A2308) | not done | comments and names in the composition, outcome request, telemetry, priority routing, plan graphs, intake sources |
| Pack words in core tests are data (INV-14) | the neutrality baseline listed them | `cmd/core` tests read pack words from `testdata`; the baseline shrinks |
| Overlap (3b) | #1942 (this stacks on it), #1904 (IO, console names), docs#454 | none of the console files are touched |

## Session summary
- What changed: see the commits (RED `333287784`, GREEN `05927e2cd`, then `a57b48400`, `685a1be61`, `c7e003a3f`, merges of #1942's branch).
- Why: A2307 and A2308: Noema has no case concept of its own; "case" stays only where it names an enterprise's own case system.
- Risks: the explainer's pack vocabulary is a new version (2.0); packs on 1.x are refused by the loader of this code (the only packs are in this repository and move together).
- Left as they are, on purpose: `case_id` as the wire field of the policy publisher (it carries a scenario id), the `CASE` column label of the export table, and existing contracts and migrations (never edited, AGENT-15). Console names are IO's (#1904).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when #1942 merges, retarget this PR to `main`.
- Do not touch: recordings, `packs/fintech_g1_compile.json`, `benchmark/compile_acceptance`.

# Session 2026-12-27 16:00 WAT · EXE-16, mock-case is retired (HO and a builder, A2309)

## Audit (AGENTS 3a, 3b)
| order item | Satisfied before this PR | What this PR does |
|---|---|---|
| Move every scenario and test that used mock-case to the ledger target, then retire mock-case in its own PR | scenarios and core tests moved in #1942; stacks in the bench-stacks PR | the safety tests of mock-case move into `synthetic/mock_ledger` first (`e4e8673b1`), then the synthetic case system, its workflow and its recordings go |
| No safety test is deleted, only moved | n/a | the table in the PR body maps each retired test to the test that proves the property now |

## Session summary
- Commits: moved tests `e4e8673b1` (no red: the properties already held; nine hand mutants of the ledger were run against the moved files alone, none survived), red `d17822593` (nothing that runs may name the case system), retirement `acf73c691`, workflows `246e97f2f` (`mock-case.yml` deleted, `mock-race.yml` extended; CI, for the Founder), a wording fix `cfb9fdeec`.
- `mock-race.yml` now also prints and checks TEN-03 and TEN-04 and runs on `main` when a mock changes; TEN-04's line says `seed=none` (it used to carry a number).
- Not run: any real stack; see the bench-stacks PR.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after this merges, a hostile read from `main`.
- Do not touch: recordings, `packs/fintech_g1_compile.json`, `benchmark/compile_acceptance`.

# Session 2026-12-27 · EXE-16 (P2, the general write-connector check, #1905)

## Session summary
- What changed: #1905 is reworked (A2312): the tier gate no longer belongs to the case system. Every write goes through it at bind (E5), at E7 and inside the spend (`TierCheck.Judge`, `ledger.Quals`, `tierIn`). A step with no connector, command or named minimum is refused, never defaulted (AGENT-16). The case-system tier (part 2) is dropped. No contract changes.
- Why: A2312 keeps the safety check only as a general qualification of any write connector before it can write.
- Risks, and how they are contained: it asks for a qualification read in the spend's transaction, so a lost or lapsed qualification between E7 and the spend voids the grant (tested). The tripwire world's tests failed first (BINDING_MISMATCH); they now give their step a SYNTHETIC connector and a tier A qualification.
- Tests added: tier gate for every step; spend refuses without a reader; unknown minimum is a work order (INV-03, INV-34, REQ-EXE-010).
- Hand mutants: spend refusal removed, missing-reader refusal removed, tier comparison inverted, unbound check removed, controller refusal branch removed: all caught. One survived (unknown minimum in `Judge`); a test now kills it, and it had no red (the behaviour already held).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: merge #1942 into this branch when it moves; the Founder merges #1942 first.
- Do not touch: the minimum tier of any capability (AGENT-16); no pack names one yet.

# Session 2026-12-27 17:00 WAT · TRU-21 on EXE-16, SR2's defect on #1895 (HO, A2320)

## Session summary
- Defect: a missing mode setting pre-empted T12's hand-over. With a breached clock (or a spent dispatch budget) and no setting, the answer was REJECT CAPABILITY_MODE_NOT_SET at T11, where ESCALATE at T12 was the answer; a REJECT raises nothing, so nobody was told (A225, A2121).
- Red `275e37a20`: breached clock, no setting, must go on to T12 and escalate; it failed (T11 terminal, the setting asked about).
- Fix: `trust/intake/steps_t10_t12.go` asks the setting only when T12 would not hand the matter over. A T12 that fails closed does not count as a hand-over (the refusal at T11 stays), so the existing refusals are unchanged. T12 is run early only when the limit or the setting needs its answer.
- Also tested: a spent dispatch budget with no setting (no red of its own; it covers the same fix).
- Hand mutants: dropping the hand-over test, dropping the fail-closed check and dropping the over-rate branch were all caught.
- Conflicts raised: none; PERD 23.3 lets T12 hand over, so no conflict between A2285 and A225/A2121 remains.

# Session 2026-12-27 18:00 WAT · EXE-16, mock-case retirement: the old-test-to-new-test mapping (HO, Codex review on #1945)

## Session summary
- What changed: `status/EXE-16-retired-tests.csv`, one row for each of the 165 top-level test functions deleted from `synthetic/mock_case/` and `benchmark/hostility_proxy/internal/proxy/record_test.go` (columns: old_file, old_test, disposition, receivers, reason). 116 are MOVED (each names one or more receiving tests, `ML:` in `synthetic/mock_ledger`, `PX:` in `benchmark/hostility_proxy`); 49 are GONE, each with its reason (the case system's own route, payload, capability, scoping or webhook sender, A2309). The five lincheck tests moved as a package (`internal/lincheck`) and are not in the deleted list.
- Check, run on this head: every receiver exists as a `func Test...` in its tree (48 ML, 20 PX, none missing), and every receiver reports PASS in a verbose run (`mock_ledger`: `sh scripts/test.sh -race -count=1 -v ./...` against a throwaway PostgreSQL; hostility proxy: `go test -count=1 -v ./...`). One receiver, `TestTheBenchListenerRefusesToStartWithoutASetting`, fails in this container (`a host that has no net: it started on 192.0.2.2`: this container has a network address the test expects absent) and passes in CI.
- Not shown here: the receiving tests running inside a real ledger stack in CI (no Docker daemon here; the workflow run needs the Founder's approval of the workflow commits).
- The mapping is by property and name, written by hand from the old and new test sources. It does not prove two assertions equal, and a reviewer who disagrees with a row says which.

## Pre-work for the next agent
- Exact next step: when CI runs on this head, read the `race (mock_ledger)` and hostility-proxy jobs and confirm every receiver passes there.
- Files to read first: `status/EXE-16-retired-tests.csv`.

# Session 2026-12-27 15:30 WAT · EXE-16, #1942: the per-test mapping Codex asked for (HO)

## Session summary
- What changed: `status/EXE-16-no-case-system-tests.csv`, one row for every top-level core, benchmark and pack test function that #1942 removes or rewrites against its base (`release/G2-packs`): 1,100 rows. 586 REMOVED, 10 MOVED (the same name now sits in another file), 470 REWRITTEN, 34 REWRITTEN_FEWER_ASSERTIONS. Go `Test...` functions and Python `test_...` functions only; UI node tests are not in it (the two UI edits are described in the session of 27 Dec 15:00 above).
- How it was made (so it can be re-run): `git diff -M` of the base against the head for test files, the functions parsed from both sides, names matched, a body compared after whitespace is removed. A REMOVED row names the commit that last touched its file (the evidence) and, as its receiver, the tests that same commit added in the same directory. A REWRITTEN row says how many assertion calls (`t.Fatal*`, `t.Error*`, `require.`, `assert`) its body had before and after.
- What it does not prove: a receiver named for a REMOVED row is where to look, not a proof that it holds the same property; the assertion count is a counter, not a review. The 586 REMOVED rows are tests of the case system's own capabilities, connector, readers and workflows (removed with them, A2309), or of the exemption of a step after a handoff (replaced by the rule that no decision rests on a handoff). I have not read each of the 586.
- The 34 REWRITTEN_FEWER_ASSERTIONS rows were read at the level of the removed assertion lines. Most remove a check of a case-system field (`creates_case`, `mock_case`, `CREATE_WORK_ITEM` binding, the create-escalation-case dispatch). Four are not that and need a reviewer's eye before anyone says no safety check was lost: `trust/intake/tru14_later_step_test.go` (a step of another prior decision must not get the first step's record), `trust/intake/held_slot_test.go` and `governed_budget_test.go` (the Record-only marking of a handoff, A1436), `trust/policy/policy_test.go` (the shipped policy becomes a table; its old default-deny, no-write-on-unresolved-subject and prohibited-capability checks must each be a row of the table). I did not confirm those four; this is a flag, not a finding.

## Pre-work for the next agent
- Exact next step: read the four named tests against the table of their new form, record the verdict here, and then answer Codex on #1942 with the file link.
- Files to read first: `status/EXE-16-no-case-system-tests.csv`.
- Do not touch: the old test names (they are the keys).

# Session 2026-12-27 15:00 WAT · EXE-16, core-frozen-diff exemptions (HO)

## Session summary
- What changed: `tools/ci/core_frozen_exemptions.json` gains entries for #1942, #1943 and #1945 (the Founder approved them on 27 Dec 2026; A2309, with A2307 and A2308 for #1943); `tools/ci/test_core_frozen_diff.py` pins the committed list, so its expected set gains the same three.
- Why: the checker reads exemptions from the base branch only (A1169), never from a pull request's own head. These three fail `core-frozen-diff` because they touch the core together with a pack or a connector (A1053). The core binary is not claimed byte-identical here; the scope rule is what fails.
- Checked against each PR's file list (`gh api .../pulls/<n>/files`): #1942 removes the case connector (`adapters/caseconnector`) with the pack capabilities and the core composition and tests that load them; #1943 renames and adds vocabulary v2 across the core, the pack and `contracts/LEGACY.md` and `legacy-versions.json`; #1945 edits test files and test data under the core (`adapters`, `cmd/core`, `execution`, `orchestrator`, `outcome`, `platform`, `trust`).
- Left out, on purpose: #1944 touches no `services/` or `contracts/` file and #1905's `core-frozen-diff` is green on its present base, so neither needs an entry. Each can be added in a later one-file pull request if it fails after it retargets to `main`.
- Tests: `python3 -m unittest tools.ci.test_core_frozen_diff` (43 pass); the JSON loads.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after this merges, each of the three pull requests re-runs `core-frozen-diff` against its base; one that still fails after retargeting to `main` is read again, not exempted by guess.
- Do not touch: entries of other pull requests.
