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

# Session 2026-12-23 · EXE-05 · G2

Branch `feat/EXE-05-complaint-reader`, stacked on noema#1630 (base head `d774dadc1`).

## Audit against the done_when ("each capability reaches ACHIEVED in a clean case and NOT_ACHIEVED in a planted failure")

| Write | What `main` satisfied | What this adds (`services/core/adapters/outcome_e2e/four_writes_verdict_test.go`) | What is missing |
|---|---|---|---|
| Create case | both, `adapters/outcome_e2e/runwrite_test.go` and `us06_test.go` | both again, through one matrix | nothing |
| Record evidence | ACHIEVED (`cmd/core/rcv04_g2_partial_test.go` on `main`); NOT_ACHIEVED only for a write that was never sent | NOT_ACHIEVED for a planted 503 before commit; ACHIEVED clean | nothing |
| Route | NOT_ACHIEVED (the same file); ACHIEVED only after a lost reply | ACHIEVED clean; NOT_ACHIEVED for a planted 503 | nothing |
| Log complaint reference | nothing: no reader for its entity (`knownUnserved`), and the verifier could not read the epoch its predicate compares | the reader, the epoch, the wiring; ACHIEVED clean and after a lost reply; NOT_ACHIEVED for a 503 before commit and for a 200 PENDING | the deploy setting; the full customer path (below) |

**Overlaps checked.** `cmd/core/compose_verifier.go`: noema#1630 (stacked on it) and noema#1636 (other lines of `buildVerifier`). `cmd/core/README.md`: noema#1589, #1592, #1594 to #1597 (other sections). `adapters/outcome_e2e/stack_test.go`: noema#1464 and #1625 edit it, so this branch does not. noema#1625 (Ed25519 grants) changes the stand-in's key ring; `writes.issue` in the new test signs with that ring as `issueCreateAt` does and needs the same change if noema#1625 merges first.

## Session summary
- What changed: `evidence/caseread/complaints.go` (`ComplaintReader`); `outcome/verifier/verifier.go` (a binding whose variable the pack types Integer is read in its canonical decimal form); `cmd/core/compose_verifier_complaint.go` and a few lines of `compose_verifier.go` (the setting `NOEMA_VERIFIER_COMPLAINT_CAPABILITY`); `knownUnserved` is empty.
- Why: DEBT-78 (DEBT-UND-15-1) and the done_when. The epoch gap was not in the audit: the request binds the epoch as text (A740), the pack types it Integer, and the verifier typed only references, strings and enums, so a complaint verdict would have stayed UNKNOWN even with a reader.
- Risks, and how they are contained: a complaint row names no principal, subject or epoch, so they are read from its case (A185: a case is the subject and epoch) and a mismatch is refused. An incomplete list is never absence. The setting is optional because no deploy file sets it and this card may not change `deploy/`; unset, the start logs one warning and the verification is refused, as before.
- Tests added: `evidence/caseread/complaints_test.go` (REQ-VER-001, REQ-EXE-003, INV-12, INV-19); `outcome/verifier/epoch_binding_test.go` (REQ-VER-002, A740, INV-19); `cmd/core/compose_verifier_complaint_test.go` and the chain test (REQ-VER-001, INV-14); `adapters/outcome_e2e/four_writes_verdict_test.go` (REQ-EXE-003, REQ-EXE-007, REQ-VER-001, REQ-RCV-002, INV-04, INV-07; the Record events after the receipt are asserted).
- Red first (`a14f2d4c4`, seen locally): `create_complaint/clean`: "verdict UNKNOWN/READ_REFUSED; want ACHIEVED/PREDICATE_TRUE"; `epoch_binding_test.go`: "verdict = UNKNOWN/INCONSISTENT_EVIDENCE, want ACHIEVED/PREDICATE_TRUE". The create, evidence and route rows passed at the red: they were missing tests, not defects.
- Regression cases added: the epoch binding. Debt entries: none new. Conflicts raised: none.

## QA
- Hand mutants: 28 of the change. 26 were killed at first. Two survived (a case that names no subject on a read by key; the cursor of a read by key), and the two checks added in `67e5754c9` kill them. Reader 17 (page and case markers, one case's incomplete list, its cursor, principal, subject, both tenants, the complaint's case, empty principal and subject, epoch, a subject with no principal, the echoed hint, both cursors, a failed read as an empty page); verifier 4 (canonical form, bound, sign, a parse error taken as a number); composition 7 (a reader replaced, an unbound capability accepted, no warning, the given map changed, the wrong reader, not wired, setting not checked).
- Empty: no case, no complaint, no query. Huge: an epoch over the language's bound; a list the target splits is UNKNOWN (its own PAGINATE fault). Wrong tenant and wrong identity: refused, in the reader's tests with a double. Replayed and concurrent writes: `execution/e2e/records_test.go` and `complaint_conditional_test.go`, unchanged; the reader holds no state. A crash at each step: not applicable, the change only reads; the crash matrix covers the verdict store.
- Try to break: a second complaint by another client gives NOT_ACHIEVED; a complaint of another epoch is not counted and does not stand in for ours; a 200 PENDING is not an outcome; epoch text such as `01`, `+1` or `1.0` is never a number.
- Run: the 15 packages that import the verifier or `evidence/caseread`, all ok; `gofmt`, `go vet`, `tools/lint/run.py`, the hard-coded id guard, and the pinned gitleaks over the branch's commits, clean. CI has not run.

## Not done
- **The full customer path of the complaint graph.** `status/TRU-10.md` records that a write outside the escalation set needs its own ruling before grants can be recorded for it. A stand-in plays Trust here.
- **The deploy setting.** `deploy/compose/bench-stack.yml` needs `NOEMA_VERIFIER_COMPLAINT_CAPABILITY`. Until then the bench core still refuses to verify a complaint.
- **A verdict through `completeVerifierSeam` for a real complaint.** The rig that runs the composed verifier on the real case target (`rcv04_g2_partial_test.go`) is on `main` and not on this base. What is proven: the composition registers the reader, and the same reader and verifier decide on the real target.

## Pre-work for the next agent
- Exact next step: add the deploy setting (a card that may change `deploy/`), then decide whether the setting becomes required like the other two.
- Open questions: the ruling for grants of a complaint write (Architect); whether DEBT-78 closes with the reader or with the deploy setting (Repo Steward, owner EL).
- Files to read first: `evidence/caseread/complaints.go`, `cmd/core/compose_verifier_complaint.go`.
- Do not touch: the migrations.

### Split in two (23 Dec 2026)
- CI job `core-frozen-diff` failed: one pull request may not change the core and `adapters/outcome_e2e/` together (A1053, A1169; that folder holds a `doc.go`, so the check counts it as a connector).
- The pull request on `feat/EXE-05-complaint-reader` keeps the reader, the verifier and the composition with their own tests. The test of all four writes' verdicts (`four_writes_verdict_test.go`) is on `test/EXE-05-four-writes-verdict`, stacked on it.
- Until both merge, `main` does not hold the proof that all four writes are decided.
