# Status · EXE-05 (Core Engineer 1) · evidence and complaint capabilities, end to end

Updated 2026-11-12. Plan task EXE-05: owner C1+AG; REQ-EXE-003, REQ-EXE-007, REQ-VER-001; Needs EXE-04, OUT-02; done when "each capability reaches ACHIEVED in a clean case and NOT_ACHIEVED in a planted failure". Allowlist extended to `services/core/adapters/**` by ruling A157 (DEC-2026-11-12-architect-rulings-a148-a160, relayed until docs#157 merges).

## State: slice 1 in review (#470); slice 2 (bridge dispatch and revalidation) opened stacked on it. EXE-05 is not Done.

## Session 2026-11-12 11:00 WAT · slice 1: the case adapter's evidence and complaint writes
### Session summary
- What changed (PR links): the EXE-05 slice 1 pull request on `feat/EXE-05-evidence-complaint-adapter`: `adapters.CaseRecords` (`adapters/case.go`) and its implementation in `CaseClient` (`adapters/synthetic_tushe/records.go`): `AppendEvidence`, `LogComplaint`, `GetEvidence`, `GetComplaint`, `FindEvidence`, `FindComplaints`.
- Why: mock-case serves the evidence and complaint rows of PERD 34.4, but the core's client had no method for them, so `execution/bridge` could dispatch only `create_escalation_case` and `route_to_internal_owner`. noema#456.
- Risks, and how they are contained: an acknowledgement taken for a write it was not (a 201 for another case, tenant, key or payload) is `NO_RESPONSE`/UNRECOGNISED, never `ACK_2XX`; a read that is not the record asked for is `MALFORMED`; the payload hash is sent so a changed payload is refused by the target. The interface is separate from `adapters.Case`, so no existing implementation or fake changes.
- Tests added (REQ-EXE-006, REQ-EXE-007, INV-04, INV-07, EC-E06, EVD-05): `synthetic_tushe/records_test.go` (11) and `outcome_e2e/records_test.go` (1, against the real mock-case). 10 mutants of `records.go` were run; each is killed (five survived at first, which added `TestARecordReadThatIsNotTheRecordAskedForIsMalformed` and `TestAPageWithAnInconsistentCompletenessMarkerIsMalformed`).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.
- Not in this slice: the dispatch mapping in `execution/bridge` for the two capabilities; the capability descriptors in `packs/fintech/capabilities/**` (one Founder approval, A157); the Outcome predicates for evidence and complaints (OUT-02, C2, A157). No fault-plan test of the new writes: their transport classification is the shared `classifyCommon` that the create and route tests already cover with recorded faults.

### Pre-work for the next agent
- Exact next step (slice 2, `execution/bridge`): map the two capabilities in `CaseDispatcher` with a closed parameter set each, and an end-to-end test through Outcome once OUT-02's predicates exist. The descriptors first: nothing registers a capability whose descriptor is not in the pack.
- Open questions (owner): the descriptor files and their parameter names (the pack owner, one Founder); the Outcome predicates (C2).
- Files to read first: `services/core/adapters/synthetic_tushe/records.go`, `services/core/execution/bridge/dispatch.go`.
- Do not touch: the migrations.

## Session 2026-11-13 · slice 1: EL's independent read and the Security Reviewer's notes (noema#470)
### Session summary
- What changed (PR links): noema#470: (1) the write calls (`CreateCase`, `RouteCase`, `AppendEvidence`, `LogComplaint`) go through a second client whose transport reuses no connection (`noReuse`): Go's `net/http` sends a POST that carries an `Idempotency-Key` again, on its own, when a reused keep-alive connection fails before any byte of the answer, so "one request per write" was false below the adapter (EL, P1, REQ-EXE-006, AGENT-08). A caller-supplied RoundTripper that is not an `*http.Transport` is used as it is. (2) `AppendEvidence` refuses, before sending, a payload over `maxEvidencePayload` (the response bound over eight: the target echoes the payload, an escaped byte is at most six) and a payload that is not valid UTF-8 (EL, P2). (3) `FindEvidence` and `FindComplaints` refuse an item outside the query (another case, another key) and a page over its `Limit` (EL P2; the Security Reviewer's note 3). (4) the weak assertions of EL's finding 4 are strict: `MALFORMED` and `INVALID_INPUT` are asserted by class, and the exact-bytes test sends three spellings and checks each request's hash. (5) The Security Reviewer's note 2: `EvidenceRecord.Payload` says the caller keeps account data out of it.
- Why: the reviewers' findings on `656dd1c0`; one push for the round (A175, A176).
- Tests, failing first (run locally before the fix, red for the right reasons): `TestAWriteIsNeverSentTwiceByTheTransportOnAReusedConnection` (the second write reached the server twice: evidence, complaint and create), `TestAnEvidencePayloadThatCannotBeEchoedOrIsNotUTF8IsRefusedBeforeSending` (three requests were sent for refused payloads), `TestAFindRefusesAnItemOutsideItsQueryAndAPageOverItsLimit` (six cases accepted). Mutants, each caught: writes through the reading client; keep-alives left on; no size cap; the cap too high; no UTF-8 check; evidence and complaints not scoped; the limit ignored.
- Not claimed: HTTPS with HTTP/2 (the mock-case listener is plain HTTP in the POC; HTTP/2 multiplexes on one connection and its replay rules differ); the Security Reviewer's note 1 (the masking of a complaint reference where it is logged or recorded) is carried by the consumer, noema#491.
- Debt entries: none. Conflicts raised: none.

## Session 2026-11-12 14:00 WAT · slice 2: the bridge dispatches and revalidates evidence and complaint
### Session summary
- What changed (PR links): the EXE-05 slice 2 pull request on `feat/EXE-05-bridge-dispatch`, stacked on #470: `execution/bridge/dispatch.go` maps `fin.cap.record_investigation_evidence` and `fin.cap.log_complaint_reference` to `adapters.CaseRecords` (closed parameter sets, `case_id` must equal the grant's target); `revalidate.go` reads `case_status` for both and `existing_complaint_reference` for the complaint.
- Why: A157 (Write path for US-06). The descriptors, input schemas and outcome definitions for both capabilities are already in `packs/fintech_v1.json` and `packs/schemas/fin/`; this slice adds nothing to the pack, so no Founder approval of descriptors is needed for it.
- Risks, and how they are contained: a plan that names another case than the grant's target is a terminal adapter defect and makes no call (INV-03); an incomplete complaint page is an error, never a pass (the controller voids the grant); with no records adapter the capabilities have no mapping. Honest gap: the complaint write is not conditional on absence at mock-case, so a rival complaint written between E7 and E8 is not stopped by the target. E7 and the Outcome predicate (`count == 1`) are the guards; no test claims more.
- Tests added (REQ-EXE-003, REQ-EXE-004, REQ-EXE-006, REQ-CAP-002, INV-03, EC-E06): `execution/bridge/records_test.go` (6) and `execution/e2e/records_test.go` (3, through the controller over Postgres against the real mock-case). 9 mutants of the bridge were run; each is killed. Record events asserted: GRANT_SPENT, DISPATCH_ATTEMPTED, RECEIPT, REVALIDATION_PASSED for the write; REVALIDATION_FAILED and a RecoveryRequest for the voided second complaint.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.
- Not in this slice, and so not claimable: ACHIEVED / NOT_ACHIEVED for these capabilities (the plan's EXE-05 done-when). That needs OUT-02's predicates and readers for `evidence_recorded` and `complaint_logged` (C2, A157). A receipt says only that mock-case acknowledged.

### Pre-work for the next agent
- Exact next step: once OUT-02 has the predicates, add an end-to-end case through Outcome: clean case gives ACHIEVED; a planted failure (a dropped append, a second complaint) gives NOT_ACHIEVED.
- Open questions (owner): whether mock-case should make the complaint create conditional on absence (Tushe delta, Architect).
- Files to read first: `services/core/execution/bridge/dispatch.go`, `revalidate.go`, `execution/e2e/records_test.go`.
- Do not touch: the migrations.

## Session 2026-11-13 14:30 WAT · slice 2 after the merge of noema#470: the Security Reviewer's P1 on the complaint (noema#491)
- **The finding (P1, atomicity):** the pack declares `log_complaint_reference` `CONDITIONAL_WRITE` on "not exists(complaint for the subject and epoch)"; E7 reads absence and then the unconditional `LogComplaint` runs; mock-case's create is keyed by idempotency key alone, so two executions under distinct keys can both pass E7 and write two irreversible regulatory complaints. The finding is correct, and it is the open question I had written down ("whether mock-case should make the complaint create conditional on absence", Tushe delta, Architect).
- **What I did (the reviewer's second option, AGENT-20 the safer reading):** the complaint capability has no mapping: `Dispatch` makes no call (`NO_ADAPTER_FOR_CAPABILITY`), `Revalidate` returns an error and the controller voids the grant (`REVALIDATION_UNAVAILABLE`), nothing is spent or written. `complaintInput`, `complaint()`, `FactExistingComplaint` and `CaseRevalidator.Records` are removed. The adapter's own `LogComplaint` (noema#470) is unchanged and unused by the bridge.
- **Tests (red first, run locally against the previous code):** `TestAComplaintIsNotDispatchedUntilTheTargetCreatesItConditionally` (a well-formed complaint was dispatched and acknowledged), `TestAComplaintGrantIsVoidedAndNothingReachesTheCase` (a receipt was produced), `TestConcurrentComplaintsOfOneCaseCreateNone` (eight concurrent executions under distinct keys: mock-case held 1 complaint; the test names why the race is not proved in practice: the previous run produced one, but the window exists), `TestAComplaintCannotBeRevalidatedSoItsGrantIsVoided`. Replaced, not weakened: the tests that asserted a complaint is dispatched and revalidated asserted the behaviour this finding removes.
- **Scope note:** this reduces what A157 asked for (evidence and complaint). The complaint half returns when the target creates a complaint conditionally and atomically. Decision and the target change: noema issue to the Architect (Tushe delta; mock-case owner).
- **Not claimed:** the end-to-end complaint of US-06; ACHIEVED for it.

## Pre-work for the next agent (complaint)
- Exact next step: when the target (mock-case, and the Tushe delta it follows) creates a complaint conditionally on absence for the subject and epoch, map `fin.cap.log_complaint_reference` again with the condition carried through `adapters.LogComplaintInput`, restore its revalidation, and change `TestConcurrentComplaintsOfOneCaseCreateNone` to "exactly one".

## Session 2026-11-14 · EXE-09: the complaint mapping restored (A185, noema#537)
### Session summary
- What changed (PR links): noema#588 (`feat/EXE-09-complaint-mapping`): `LogComplaint` sends `If-None-Match: *` and reads a 412 PRECONDITION_FAILED as class `DUPLICATE_CREATE` (REJECTED_BY_TARGET) with the existing reference named in `WriteResult.ExistingComplaintRef`; `CaseDispatcher` maps `fin.cap.log_complaint_reference` again (case only, the grant's target); `CaseRevalidator` reads the case status and the case's complaints again (`Records` field, `FactExistingComplaint`).
- Why: the mock-case conditional create landed (noema#537), which is what the Security Reviewer's P1 on noema#491 required; ruling A185.
- Risks, and how they are contained: a rival between E7 and the write is refused by the target, not by E7; two independent guards sit under it (the target's create, and the database's dispatch budget of two per key, ruling A153). A 412 is never an acknowledgement and never unknown.
- Tests added (REQ-EXE-003, REQ-EXE-006, REQ-EXE-007, INV-03, AGENT-08, EC-E06): adapter (`records_test.go`), bridge (`records_test.go`: dispatch, defects, the nine E7 cases), real stack (`execution/e2e/records_test.go`: one complaint with its Record events; eight concurrent grants give exactly one complaint; with a revalidation that sees nothing, the target alone gives one complaint and one 412 and the database budget refuses the other six). Six mutants of the implementation, each caught (no header; 412 as plain rejection; revalidation ignoring complaints; an incomplete page passing; the target not checked; and through the real stack, no header gives two complaints).
- Regression cases added: `TestConcurrentComplaintsOfOneCaseCreateNone` (noema#491) became `TestConcurrentComplaintsOfOneCaseCreateExactlyOne`.
- Debt entries: none. Conflicts raised: none. Observed, not changed: concurrent spends of one tenant contend for the head of its Record chain and the database may refuse to serialise one ("nothing was spent, the caller may try again"); the e2e helper presents the grant again, bounded. A composition that runs several executions of one tenant at once must do the same.
### Pre-work for the next agent
- Exact next step: the Outcome predicates for `complaint_logged` (OUT-02, C2) decide ACHIEVED; a receipt says only "acknowledged".
- Do not touch: the migrations.


## Session 2026-11-16 · EXE-09: the Security Reviewer's notes on noema#588 (a lost reply; the string match)
### Session summary
- What changed (PR links): noema#588. `execution/e2e/records_lost_reply_test.go` (new): the real mock-case commits the complaint and drops the reply (a FaultPlan `create_complaint` `TIMEOUT_AFTER_COMMIT`, loaded through the test-only bench client): the receipt is OUTCOME_UNKNOWN with no acknowledgement and the complaint exists; the spent grant presented again writes nothing; a new grant for another key is voided at E7 (`STATE_CHANGED`) because the case now shows its complaint; with E7 made blind the target refuses it (412, `DUPLICATE_CREATE`, no acknowledgement). One complaint throughout. `execution/e2e/records_test.go`: `runAll` retries a refused spend by the database's code (`spendDidNotCommit`: 40001, 40P01, 23505, the codes `execution/ledger/spend.go` retries on) instead of the wording "did not commit".
- Why: the Security Reviewer's notes 1 and 3 on noema#588 (the "the store commits, then the reply is lost" case had no test; the string match was fragile).
- Risks, and how they are contained: tests only, no production code; the lost-reply case holds the mock-case connection for the fault's delay, so the test takes about seven seconds.
- Tests added (REQ-EXE-003, REQ-EXE-006, INV-03, INV-04, INV-07, AGENT-07, AGENT-08): the lost-reply case. It passes on the current code by design; with the `If-None-Match: *` header removed from the complaint create the blind-E7 step fails (a second complaint is acknowledged). The concurrent tests were run twice with the new helper; only code 40001 was observed.
- Regression cases added: the above. Debt entries: none. Conflicts raised: none.
### Pre-work for the next agent
- Exact next step: OUT-02 predicates for `complaint_logged` (C2).
- Do not touch: the migrations.

# Session 2026-12-24 WAT · EXE-05 · G2: the logged-reference reader, found by archetype

This branch (`feat/EXE-05-logged-reference`, from `main`) replaces noema#1648 and noema#1652. It does not depend on noema#1630. A1949 refused the setting those two added.

## Audit against the done_when ("each capability reaches ACHIEVED in a clean case and NOT_ACHIEVED in a planted failure")

| Item | What `main` satisfied | What this adds | What is missing |
|---|---|---|---|
| Open a target, add evidence, route it | a reader and a verdict (`cmd/core/rcv04_g2_partial_test.go`) | the reader is found by archetype, not by a setting | one test that shows both verdicts for each: the stacked branch `test/EXE-05-four-writes` |
| Log a reference | nothing: no reader (`knownUnserved`), and the verifier could not read the epoch its predicate compares | `caseread.ReferenceReader`; the Integer binding; the composition | the same stacked test |

**Overlaps checked (24 Dec 2026).** `cmd/core/compose_verifier.go`: noema#1630 (one line of `buildVerifier`) and noema#1636. `cmd/core/compose_explainer_packs.go`: noema#1672. EL's EXE-16 branches (noema#1698, #1709, #1704) and the handoff branches do not touch the verifier's or the explainer's settings, so this change makes them. The capability constants of `execution/bridge` are EXE-16's and are not touched here.

## Session summary
- What changed: `cmd/core/compose_archetypes.go` (new), `compose_verifier.go`, `compose_explainer.go`, `compose_explainer_packs.go`; `evidence/caseread/references.go` (new); `outcome/verifier/verifier.go` (an Integer binding); `explanation/factsource/rowreader/source.go` (a pack that opens no target); `cmd/core/testdata/third_pack.json` (SYNTHETIC).
- Why: A1949 (an action is found by its archetype), DEBT-78 (no reader of the fourth write) and the done_when.
- Risks, and how they are contained: see "Fail closed" in `cmd/core/README.md`. `NOEMA_EXPLAINER_CASE_CAPABILITY` and `NOEMA_VERIFIER_RECORD_CAPABILITY` are read by nothing now. `deploy/compose/bench-stack.yml` still sets them; that is harmless and this card may not change `deploy/`.
- Tests added: `compose_archetypes_test.go` (REQ-VER-001, INV-14, AGENT-04), `evidence/caseread/references_test.go` (REQ-VER-001, REQ-EXE-003, INV-12, INV-19), `outcome/verifier/epoch_binding_test.go` (REQ-VER-002, A740, INV-19), `rowreader/no_target_test.go` and one test in `compose_explainer_packs_test.go` (INV-04, INV-14). Replaced: the two tests of the removed settings.
- Regression cases added: the epoch binding (from noema#1648). Debt entries: none new; DEBT-78 can close when this merges (the Repo Steward's entry). Conflicts raised: none.

## Not done
- The removal of the two unused lines from `deploy/compose/bench-stack.yml` (a card that may change `deploy/`).
- The full customer path of the fourth write: `status/TRU-10.md` records that a write outside the handoff set needs its own ruling before Trust can grant it. A1965 (RES-04) now lets a pack list it.

## QA (24 Dec 2026)
- Red `6f8a76754`: `epoch_binding_test.go:99: verdict = UNKNOWN/INCONSISTENT_EVIDENCE, want ACHIEVED/PREDICATE_TRUE`; `compose_archetypes_test.go:68: the shipped pack: 0 readers, <nil>; want one for each of the three kinds that leave a record`. Green `7ebb272b7`.
- Hand mutants: 25 run, 25 caught by a named test (archetype lookup, two bindings, no binding, unknown entity, list completeness, scope, epoch text).
- Try to break: another tenant's or principal's record, a subject outside the scope, a list that is cut or split, an epoch that is not a canonical number, a pack with two bindings of one archetype or with none. Each fails closed.

## Pre-work for the next agent
- Exact next step: the stacked branch `test/EXE-05-four-writes` proves the four verdicts on the real case target.
- Open questions (owner): the two dead lines of `deploy/compose/bench-stack.yml` (IL); DEBT-78 (the Repo Steward).
- Files to read first: `services/core/cmd/core/compose_archetypes.go`, `services/core/evidence/caseread/references.go`.
- Do not touch: the grant-signing line of the rig in `rcv04_g2_partial_test.go` before noema#1625 merges.

# Session 2026-12-24 WAT · EXE-05 · G2: the four write capabilities, end to end

## Session summary
- What changed: `services/core/cmd/core/exe05_four_writes_test.go` (new). Tests only.
- Why: the done_when, "Each capability reaches ACHIEVED in a clean case and NOT_ACHIEVED in a planted failure".
- What it shows: on real PostgreSQL, the case target's own binary and the composed Verifier, each capability is found by its archetype in the pack. In a clean run each is ACHIEVED. With the target's own fault (an error before commit) each is NOT_ACHIEVED. A reference of another epoch neither counts nor stands in for ours, a second one is NOT_ACHIEVED, and a partial list is UNKNOWN.
- Tests added (REQ-EXE-003, REQ-EXE-007, REQ-VER-001, INV-04, INV-19): `TestEachOfTheFourWritesIsAchievedWhenCleanAndNotAchievedWhenTheTargetFails`, `TestAReferenceOfAnotherEpochNeitherCountsNorStandsInForOurs`, `TestASecondReferenceIsNotAchievedAndAPartialListIsUnknown`.
- Red: none of its own. It passes on the code below it by design; the reader's red is `6f8a76754`.
- Not covered: Trust is a stand-in that signs the grants (g2pTrust), so this is not the customer path.

# Session 2026-12-26 WAT · EXE-05 · G2: the governed writes of the wedge, verified on their targets (A2310)

## Session summary
- What changed: `services/core/cmd/core/exe05_wedge_writes_test.go` (new); RCV-06's rig (`rcv06_rig_test.go`, `rcv06_target_test.go`) now takes the write to make, and `packDescriptorsOf` the pack file. Tests only.
- Why: A2310. G2's item is the four wedge writes verified on the ledger target. Before this, the pack's composition of each was tested (`gw1_composition_test.go`), but only the reversal was run and verified against a real target in `cmd/core`.
- What it shows, on PostgreSQL 17 and each target's own binary and database, over the binding file the bench uses: reversing a failed debit, refunding an unmatched charge, placing a hold, and changing a contact (an email, and a phone). Each runs three times:
  - clean: ACHIEVED, COMPLETED, and one more effect in the target's own truth;
  - `lying_ack` (the target acknowledges and writes nothing): NOT_ACHIEVED, never COMPLETED, no effect;
  - `crash_midway` (a 5xx): the receipt is OUTCOME_UNKNOWN, the verdict NOT_ACHIEVED, no effect.
  In all fifteen the Record holds one GRANT_SPENT, DISPATCH_ATTEMPTED, RECEIPT and VERDICT, in that order, and its chain verifies.
- Tests added (REQ-EXE-001, REQ-VER-001, REQ-REC-001; INV-03, INV-04, INV-07, INV-17): `TestEXE05A2310EachWedgeWriteIsVerifiedOnItsTarget`.
- Red: none of its own; the core already behaves. Hand mutants, all five caught: the refund's effect read as a reversal; the hold's effect read with another status; the refund sent as a reversal; NOT_ACHIEVED returned as ACHIEVED; the contact's value and its hash swapped.
- **Found and repaired:** a hold or a contact change that was NOT_ACHIEVED ended in PLANNED with an error and nobody told. The rig now asks the real Trust (`rcv06_trust_test.go`: intake, T1 to T15), which separates two cases:
  - `lying_ack`: Trust already escalated, with one grant and the defect alert on the Record (PERD §30.2, A1549). The error came only from the rig's old stand-in for Trust, which signed a second grant. The rig is corrected.
  - `crash_midway`: a real defect. Trust gave a second ALLOW, and Execution refused its grant because the effect slot was still held. Two changes repair it. T12 asks whether the slot of the plan's step is held, and escalates (`trust/intake/held_slot.go`). If a slot is taken after that question, the Executor port reports a refused grant (`SLOT_HELD`) and the runner asks Trust again.
  Neither change touches the slot rule, a budget, a contract or a migration. In all ten failed runs there is one grant, one dispatch and no effect, and the run ends in ESCALATING.
- **Conflict raised:** the PERD's retry after a verified absence cannot run today; see the block below. Until it is settled, that case goes to a person.
- Red: `run: orchestrator: execute: executorport: the Controller did not dispatch the grant`, on `place_hold`, `update_contact_email` and `update_contact_phone`, all `crash_midway`.
- Tests added (REQ-EXE-009, REQ-RCV-001; INV-03, INV-17, INV-37; AGENT-08; US-16): `TestAWriteWhoseSlotIsHeldIsEscalatedWithBudgetLeft`, `TestAFreeSlotLetsTheWriteGoOn`, `TestASlotThatCannotBeReadFailsClosed`, `TestAReadAsksNoSlot`, `TestSlotHeldAnswersWhatTheSpendWouldMeet`, `TestHeldSlotsAnswersForTheTenantsOwnSlotAndNeverGuesses`, `TestHeldSlotsReadsTheFamilyOfTheTenantsOwnPack`, `TestAGrantTheHeldSlotRefusedIsAReceiptClassAndNotAnError`, `TestNoOneGrantCanReleaseASlotAndTakeItAgain`.
- Hand mutants of the repair: 11 run, 11 caught (the held answer ignored; a read error ignored; a read action asked; the Record-only flag dropped; another reason code; the port back to an error; the runner refusing the class; a tenant with no view called free; an APPLIED slot called free; the tenant's own pack ignored; the view not plugged in the whole core). One, the read action, survived at first; its test was made stricter.
- To know: a second hold or contact change on the same target after a successful one also meets a held slot. It was already refused at the spend; it now goes to a person.
- Not covered: the contact is on the customer target, not the ledger (the pack binds it there). Trust's decision steps are real, but the reads behind them (evidence, policy, plan, confirmation) and the recorder that issues the grant are doubles, so this is not the whole customer path. The engine-backed ledger is not run here.

```
CONFLICT DETECTED
Affected IDs: INV-03, INV-17, INV-31, INV-37, US-16, REQ-EXE-009, REQ-RCV-001, EC-E02; rulings A921, A944, A986, A1005
Statements in conflict: "NOT_ACHIEVED (target reachable, effect verifiably absent) | QUERYABLE_BY_KEY / NATIVE_IDEMPOTENT | < 2 dispatches | ALLOW retry: new grant, same key, attempt + 1" (PERD v1.40 §30.2) vs "the release also compares the grant's slot_epoch with the slot's epoch" (A944) together with "the spend refuses unless the reserved epoch equals the grant's slot_epoch" (A1005)
Evidence: the slot is held after the first dispatch, so the retry must release it and take it again. effect_slot_release (migrations 0049, 0059) runs only in the transaction that spends the new grant, and only for a grant that names the held epoch N. effect_slot_reserve then takes epoch N + 1, and the spend (execution/ledger/spend.go, reserveSlot) refuses a grant whose epoch is not the reserved one. A grant is spent once, so no grant can be the retry's. Test: TestNoOneGrantCanReleaseASlotAndTakeItAgain (platform/db). Also not built: the call of the release in the spend, the finding of absence after NOT_ACHIEVED, and Trust's evidence_finding_ref.
Proposed alternatives: (1) amend A1005: when the grant itself released epoch N in the same transaction, the spend accepts the reserved epoch N + 1. Blast radius: spend.go, the three unbuilt parts, their tests; no migration, and every other epoch is still refused. (2) amend A944: the release takes a grant that names epoch N + 1. Blast radius: a new migration for effect_slot_release, the slot tests, the three unbuilt parts. (3) no automatic retry of a write that holds a slot: a person decides. Blast radius: PERD §30.2 row 3 and EC-E02 for slot-governed writes; no code. Recommended: (1), the smallest change that keeps the slot's protection.
Safer reading applied meanwhile (AGENT-20): (3). A write whose slot is held is never allowed again; Trust escalates. The slot rule is unchanged.
Decision required from: founders
```
