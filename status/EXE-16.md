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
