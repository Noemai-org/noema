# TRU-14 · the TRUST_REFUSED Record event

State: in progress. Two changes: the contract (record-event minor 4.11), then the writer, stacked on it. The files `status/TRU-14-*.md` carry this ID for other work (the plan evaluation and the hand-offs), not for this event.

# Session 2026-12-23 · TRU-14 · G2 (the contract, record-event.v4 minor 4.11)

## Session summary
- What changed: the event type `TRUST_REFUSED` and `TrustRefusedPayload` (`decision_id`, `reason_codes`) in `record-event.v4`, byte for byte in v5 and carried into v6; the version table gives the type 4.11; the chain writer admits it; the reconstruction serves its payload to the audit principal; the export gives it the step `DECIDE`; generated Go and Python types; the migration note in `contracts/README.md`. Stacked on noema#1668 (minor 4.10).
- Why: A205 (Q4) approves the event; the plan row asks for the contract with the version bump and the migration note of AGENT-15.
- Risks, and how they are contained: additive, no event of the type exists. A reader that checks a body without payloads against `reconstruction.v3` refuses the type, as it does every type only v4 has. If an earlier minor is dropped, 4.11 is renumbered.
- Tests added (REQ-TRU-001, REQ-TRU-002, REQ-AUD-001, REQ-AUD-003, AGENT-15): `tools/contracts/test_tru14_record_event_v411.py`, `record/chain/trust_refused_test.go`, `record/export/trust_refused_test.go`, `record/reconstruct/payload_refused_test.go`, nine fixtures in v4 and the same in v6.
- Tests changed: the pins that count the types (74 to 75) or list the definitions; two goldens gain the one event. No check was removed.
- Regression cases added: none (no defect).
- Debt entries: none.
- Conflicts raised: the plan row against A680 and REQ-TRU-001; the block is in the writer's pull request.

### Audit
| done_when item | What `main` satisfies | What this adds | What is missing |
|---|---|---|---|
| a refusal appends one `TRUST_REFUSED` with its reason code | nothing: a REJECT writes `DECISION_MADE` only | nothing | the writer's own change |
| and nothing else | a REJECT has no plan, no grant and no dispatch | nothing | the Architect's reading (the conflict) |
| the event type is in the contract with a migration note | no | minor 4.11, the note in `contracts/README.md` | the PERD 32.2 table (a docs change, the Steward) |
| regenerated models | no | Go and Python, by `tools/codegen/generate.py` | nothing |

### Overlap
- No open pull request adds the type or claims 4.11 (checked over all 105 open pull requests on 23 December 2026).
- noema#1668 is the base. noema#1570, noema#1568 and noema#1548 edit the same lists: the version table, the three schemas, `drift.py`, the pins in `tools/contracts/`, `payload_allow.go`, its tests and the two goldens. A merge keeps both sides' entries, counts the types again and regenerates the types and the goldens.

### Adversarial QA (AGENTS §12)
- Red: `'TRUST_REFUSED' not found in` the event types of `record-event.v4`; `the writer refuses a Trust refusal (field "event_type"): record: event_type "TRUST_REFUSED" is not a Record event type (PERD 32.2)`. Seen locally; nothing was pushed.
- Hand mutants, sixteen, each caught: `minItems` or `uniqueItems` dropped; either member optional; the object opened; v5 without the type; v6 without the definition; the table at 4.10; the view bound to another definition; the chain without the type, or with one the schema has not; the export row gone, or at another step; the view's reasons optional; the view without the row; the event projected as a second decision.
- Boundary: no reason, a reason twice, text as a reason, a null, another kind of ID, a member the contract does not name: refused or omitted as the tests say.
- Huge: no limit on the list, as for minor 4.10 (AGENT-16); not run.
- Concurrent, replayed, a crash at each step, wrong tenant, wrong identity: not applicable, nothing here writes, and the payload names no principal and no tenant.
- Try to break: the export refuses a whole case that holds a type with no row, so a writer without this change would have made every refused case unexportable; the row is here, before the writer. The schema cannot check that the decision named is a REJECT: the writer does.

## Pre-work for the next agent
- Exact next step: the writer's branch merges this one and writes 4.11.
- Open questions (owner): whether the payload needs the gate step or another member (Architect).
- Files to read first: `contracts/README.md` (minor 4.11), `tools/contracts/test_tru14_record_event_v411.py`.
- Do not touch: `V5_SHA256`; the 4.9 and 4.10 entries.

# Session 2026-12-23 · TRU-14 · G2 (the writer)

## Session summary
- What changed: `trust/recorder/trust_refused.go` appends one `TRUST_REFUSED` for each decision whose outcome is REJECT, by one call in `Write`. Stacked on the clocks change (TRU-06); the contract branch is merged in.
- Why: the plan row: "a refusal appends one TRUST_REFUSED event with its reason code"; A205 (Q4).
- Order: the step events, `POLICY_EVALUATED`, `SLA_EVALUATED`, `DECISION_MADE`, the `SECURITY_EVENT` of a refused ACCEPT, then `TRUST_REFUSED`. It names the decision, so it follows it, as `CLARIFICATION_REQUESTED` and `GRANT_ISSUED` do; all are in one transaction (PERD 32.4, EC-E16, A1290). The `SECURITY_EVENT` keeps its place right after the decision.
- Which refusals: every recorded REJECT. That is T1, T2, T4, T5 and T6 in the null-basis form, a policy refusal (T11), a decline and a refused ACCEPT (T13). REJECT is the one outcome PERD 23.1 defines as "not permitted".
- Left out, with the reason:
  - UNKNOWN (for example writes disabled at T3), ESCALATE, CLARIFY, CONFIRM, WAIT: PERD 23.1 gives each its own meaning, none "not permitted". An early UNKNOWN is not recorded at all today (`ErrNoEvaluatedBasis`).
  - An error of the writer itself (a bad request, the kill switch at the write): the whole write fails, so there is no decision to name.
  - A refusal before Trust (`INTENT_REJECTED_AT_GATE`, `MODE_NOT_ENABLED`): not written by this package.
- Risks, and how they are contained: one more append for each refusal; its latency is not measured. If it fails, the refusal is not recorded and the caller gets an error: no grant exists either way.
- Tests added (REQ-TRU-001, REQ-TRU-002, REQ-AUD-001, REQ-SEC-004, INV-03, EC-E16): `trust_refused_test.go`, `trust_refused_contract_test.go`.
- Tests changed openly, each an exact event list or count that includes a REJECT, each now exact with one event more: `TestAnEarlyRejectIsRecordedWithTheBasisNullAndNoGrant` (now names both events), `TestPUS06ADecisionWithNoStepStillRecordsWhileTheSwitchIsOn`, `TestADecisionOverTwoPolicyVersionsRecordsEachVersionWithItsOwnRules`, `TestARetryWritesNoSecondPolicyEvaluated`, `TestConcurrentWritersOfOneInputRecordItsPolicyOnce`, `TestOnlyAnAllowIssuesGrants`, `TestEachEvaluatedClockIsOneSLAEvaluatedOfTheDecisionInTheContractsForm`, `TestREQTRU009DeclineNamingTheRequestTheConfirmMintedIsAcceptedAndReferencesIt`, `TestRecordOfANonAllowWritesTheDecisionAndItsEventOnly`.
- Regression cases added: none (no defect).
- Debt entries: none.
- Conflicts raised: the plan row's "and nothing else" against A680, A745 and REQ-TRU-001, which record a refusal with `DECISION_MADE`. Safer reading applied: both events, and "nothing else" means no grant, no plan and no dispatch. The block is in the pull request.

### Audit
| done_when item | What `main` satisfies | What this adds | What is missing |
|---|---|---|---|
| a refusal appends one `TRUST_REFUSED` with its reason code | nothing | the event for every recorded REJECT, `trust_refused_test.go` | nothing |
| and nothing else | a REJECT has no grant, plan or dispatch | the test counts the rows of five tables and the whole event list | the Architect's reading |
| the event type is in the contract with a migration note | no | the contract change, on which this is stacked | the PERD 32.2 table (a docs change, the Steward) |
| regenerated models | no | the contract change | nothing |

### Overlap
- `trust/recorder/recorder.go`: noema#1622, #1625, #1629, #1637 and #1590, and the TRU-06 and TRU-08 changes below this one. This adds one call (three lines) and one phrase of a comment.
- The changed tests are also in the TRU-06 and TRU-08 changes, which are merged in here. `confirmrow_e2e_test.go` and `recorder_test.go` are also in noema#1590 and #1625.

### Adversarial QA (AGENTS §12)
- Red: `trust_refused_test.go:97: T4, a prohibited one: 0 TRUST_REFUSED events, want one`; `append 9: got <nil>, want the failure of TRUST_REFUSED`. Seen locally; nothing was pushed.
- Hand mutants, sixteen, each caught by a test: never called; also for UNKNOWN, ESCALATE or CLARIFY; not for a turn-keyed refusal; not for a decline; before `DECISION_MADE`; before the `SECURITY_EVENT`; the error swallowed in the caller, or in the append; version 4.10, or none; a step added to the payload; the first reason only; the intent as the object; written twice.
- Crash at each step: a failed append at each of the nine events leaves no record, no grant and no event. A rollback leaves nothing.
- Replayed and concurrent: four writers of one refusal and a later replay leave one `DECISION_MADE` and one `TRUST_REFUSED`, for an early refusal and for a policy one.
- Wrong tenant: a refusal that names another tenant is refused by the database and leaves nothing. Wrong identity: the event names no person; its actor is always `core-trust`.
- Empty: a REJECT with no reason cannot be built (`trust/decide`). Huge: no limit on the reasons, as for 4.10 (AGENT-16); not run.
- Try to break: a reason that is free text is not a `ReasonCode`, so it cannot reach the payload; the caller of `Write` cannot ask for the event or stop it, because it follows the outcome only.

## Pre-work for the next agent
- Exact next step: the Architect rules on the conflict; the Steward adds the type to the PERD 32.2 table through a docs change.
- Open questions (owner): whether "refusal" also means UNKNOWN `WRITES_DISABLED` (Architect); whether the payload needs the gate step, which `decide.Decision` does not carry (Architect).
- Files to read first: `trust/recorder/trust_refused.go`, `contracts/README.md` (minor 4.11).
- Do not touch: the order of the events in `Write`.

# Session 2026-12-24 16:00 WAT · TRU-14 · G2 (every REJECT, A1955)

## Session summary
- What changed: `trust/intake` records two kinds of REJECT it returned with no record. (1) A REJECT reached after the policy was read (T11) in a request that names no turn: every step a worker asks for after a handoff. Such a decision is keyed by its evidence and policy and needs no turn, but the turn was asked for first. (2) T1, when a newer version replaced the intent: the stored intent is now verified first, so the REJECT can name it.
- Why: A1955: every Trust REJECT writes one `TRUST_REFUSED` beside `DECISION_MADE`. With no record there was neither.
- The conflict of the last session is decided by A1955: both events. "Nothing else" means no grant, no plan and no dispatch.
- The kill switch: T3 ends UNKNOWN `WRITES_DISABLED`, and PERD 23.3 fixes that outcome. It is not relabelled, so it writes no `TRUST_REFUSED`. No code gives a REJECT for the switch today; if one is added, it goes through the same path and has the event. A stop by Execution keeps its own event (`GRANT_VOIDED`).
- Risks, and how they are contained: a REJECT that cannot be recorded is now UNKNOWN in these two cases too, as in every other. No grant exists either way. T1 calls `Verify` for a replaced intent, one more check in memory.
- Tests added (REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; INV-16, INV-25, EC-E16): `trust/intake/every_reject_recorded_test.go` (15 cases, each recorded once and each UNKNOWN when the Record fails; the kill switch; a source scan of the places that build a REJECT). Three rows in `trust/recorder/trust_refused_test.go` on PostgreSQL (T8, over the rate, no rule at all).
- Tests changed openly: five pinned that such a REJECT is not recorded. `TestContinuationIsRefusedByThePolicyOfThatStepAlone` and `TestT11AGraphCapabilityDeniedByPolicyWhileTheRootIsPermittedIsNotAllowed` now ask for one record (stricter). `TestT11PolicyParamsAreKeptOnlyForAMatchedPermitWithParams` gives its Recorder a decision with no grant. `TestA534ARejectIsNotRecordedByTheEscalateRule` and `TestT15RecordIsNotCalledWhenAnEarlierStepStopped` keep their assertion and now use the basis a T5 refusal really has (none).
- Regression cases added: the same table. Debt entries: none. Conflicts raised: none.

### Audit
| done_when item | What the branch had | What this adds | What is missing |
|---|---|---|---|
| a refusal appends one `TRUST_REFUSED` with its reason code | for every recorded REJECT | the two kinds above are recorded | a REJECT with nothing to key it (below) |
| and nothing else | five tables counted after each refusal | the same for T8, the rate and no rule | nothing |
| in the contract, migration note, regenerated models | yes, minor 4.11 | nothing | the PERD 32.2 row (docs) |

### What has no record, and why
| REJECT | Why | Reached in the composition |
|---|---|---|
| T1: a malformed reference, an unknown intent, another tenant's, one that no longer verifies, another correlation | there is no verified intent to name; a decision record needs its hash | the port reads the intent first and gives an error, except one that no longer verifies |
The second kind named here before, a later step refused before the policy, is recorded since the session below.

### Adversarial QA
- Red: `a policy rule refuses, with no turn: recorded 0 times, decision "", grants []; want one record, its ID and no grant`.
- Hand mutants, each killed: the turn asked for first; the recording skipped; a replaced intent let through; an UNKNOWN recorded as a refusal.
- Replayed, two at once, a failed append at each event, wrong tenant: `trust_refused_test.go`, unchanged.
- Overlap: `trust/intake/gates_t13_t15.go` is also changed by the BEN-39 branches, in `t13Declined`, `newRequest`, `t15` and `planWhy`; none of them changes `recordRefusal`.

## Pre-work for the next agent
- Exact next step: a ruling on the key of a later step's early refusal.
- Open questions (owner): that key (Architect).
- Files to read first: `trust/intake/gates_t13_t15.go` (`recordRefusal`), `trust/intake/every_reject_recorded_test.go`.
- Do not touch: the outcome of T3.

# Session 2026-12-24 18:00 WAT · TRU-14 · G2 (a later step refused before the policy)

## Session summary
- What changed: a REJECT that a later step reaches at T1, T2, T4 to T6, T8, the rate, or a policy with no rule is recorded once, with its `TRUST_REFUSED`, before it is returned (`trust/intake/early_key.go`).
- Why: A1955 says every Trust REJECT. Such a refusal has a null basis, and a null-basis decision is keyed by a person's turn (A581), which a step has not.
- The key: the SHA-256 of the tenant, the verified principal, the correlation, the intent and its version, the step's capability, its facts and the ESCALATE decision it follows, written in the turn's column as a UUID version 8. The evidence is left out: a retry reads fresh evidence and is the same step. No migration, no contract change, and number 0103 is not used.
- Example: one step refused five times gives one decision. The same step after another ESCALATE decision, or for another target, gives another.
- Risks, and how they are contained: the turn's column now also holds values that no client sent; the version (8) tells them apart. One step refused again for another reason is UNKNOWN, never the first record and never a second one (A581's rule for a turn). A REJECT that cannot be recorded is UNKNOWN. No grant exists in any of these.
- Tests added (REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; INV-12, INV-25, EC-E16): in `every_reject_recorded_test.go`, every early case again for a later step, `TestALaterStepRefusedBeforeThePolicyIsRecordedUnderAKeyOfItsOwn`, `TestATurnsIDIsTheKeyOfItsFirstEvaluationAndOfNoStep`, `TestARefusalWithNoAdmittedIntentIsNotRecorded`; on PostgreSQL, `cmd/core/tru14_later_step_test.go`.
- Tests changed: none that existed before this branch.
- Regression cases added: the same table. Debt entries: none. Conflicts raised: none. The key and the refusal with no intent go to the [OPEN] register (draft text with G2).

### What still has no record
- A refusal with no admitted intent (the first row of the table above).
- A first evaluation that names no well-formed turn and is refused before the policy: A680 keeps it unrecorded. Every caller of the composition names the turn of the admitted input.

### Adversarial QA
- Red, commit `403444fef`: `a later step ...: recorded 0 times, decision ""; want one record and its ID`; `tru14_later_step_test.go:61: <nil> REJECT "" []; want a recorded REJECT with no grant`. Seen locally; nothing was pushed. One name in the red, "no turn at all", tested a first evaluation with no turn; it became the later step's case in the green, because A680 pins the other.
- Hand mutants, twelve, each killed by a named test: a step keyed by its turn; the tenant, the principal, the correlation, the intent, the version, the capability, the facts or the prior decision left out of the key; the evidence ID or the evidence packet put into it; a step's refusal returned with no record.
- Concurrent, replayed: several callers of one step at once and a later retry leave one `DECISION_MADE` and one `TRUST_REFUSED`. Wrong tenant: another tenant's session is given no record and leaves none, and the tenant is in the key.
- Try to break: a client that knew every input of a step, the ESCALATE decision's ID among them, could send its key as a request ID on the same intent. The result is UNKNOWN or the record of an equal refusal of the same person, never a grant.

## Pre-work for the next agent
- Exact next step: the Architect rules on the [OPEN] entry.
- Open questions (owner): a column of its own for the key, or this form (Architect).
- Files to read first: `trust/intake/early_key.go`, `recordRefusal` in `trust/intake/gates_t13_t15.go`.
- Do not touch: the members of the key: a change of them records a refused step twice.

# Session 2026-12-25 09:30 WAT · TRU-14 · G2 (a refusal with no intent; the kill switch's UNKNOWN)

## Session summary
- What changed: a refusal at T1 with no admitted intent leaves one `TRUST_REFUSED` (A2156). An UNKNOWN that the kill switch made leaves one `DECISION_MADE` that names it (A2161). The contract is minor 4.15 (`status/CON-10.md`).
- Why: until now neither left anything on the Record.
- **Two migrations, each its own commit, each needs the independent migration read (A685): `0128_refusal_limit.sql` and `0129_decision_early_key_kill_switch.sql`.**
- Example (A2156): a session of `ten_aa` names an intent of another tenant. The answer is the one for an intent that does not exist. The Record of `ten_aa` holds the code, the session's principal, the asking investigation and the SHA-256 of the raw reference; it does not say that the intent exists.
- Example (A2161): a write asked twice in one turn while the switch is on is one decision, UNKNOWN for `WRITES_DISABLED`, with no grant and no `TRUST_REFUSED`. The same turn asked after the switch is off is another decision.
- Risks, and how they are contained: if the Record fails, the intake answers UNKNOWN `INTERNAL_ERROR` and the Trust port returns the refusal joined with `ErrRefusalNotRecorded`; both are logged. Nothing is ever accepted.
- Debt entries: none. Regression cases added: none (no defect). Conflicts raised: none.

### Where each kind of T1 refusal is recorded
| Refusal | Recorded by |
|---|---|
| A malformed reference; an intent the store does not hold; a stored intent with no correlation | `Port.Decide` (`port.go`), before the intake is asked; it returns the same error as before |
| The same, for a caller that asks the intake directly or for a later step; an intent of another investigation; one whose signature or hash does not verify | the intake (`trust/intake/refusal.go`) |
| A replaced version of a verified intent | unchanged: a Decision Record and its `TRUST_REFUSED` (A1955) |

### My readings of A2156 (readings, not decided text)
- **The limit** is a new setting of the tenant (`refusal_limit_setting`): a count and a period in seconds. No existing mechanism fits: the capability's hourly rate counts decisions of a capability, the tripwire engages a brake, the finality limits belong to a pack. There is no default and no seed. With neither value, or only one, every refusal is written.
- **The period** starts with the principal's first refusal, not with the clock. It ends after the set seconds, or when the setting changes, whichever is first. It is judged by the setting in force at its start.
- **When the summary is written:** in the transaction of the principal's next refusal after the end, or by the Outcome watch's maintenance round (its cadence, deadline and page), whichever comes first. No scheduler is added.
- **A last period that no later refusal closes** is closed by that round. **If the Outcome watch is not composed, or does not serve the tenant, the summary waits for the principal's next refusal and can stay unwritten for ever. The count is then in `refusal_window`, and not on the Record.** A process that runs with a limit set must run the Outcome watch.
- **A replay** of a refusal that has its event is one event, and takes no place of the limit. A replay of a refusal that was only counted is counted again: the row may hold no hash, so nothing can tell it from a new one. The summary can therefore be higher than the number of different requests, never lower than the number of refusals.
- **If the count fails**, the refusal is written on its own without the limit, and the failure is logged. If only the answer to the commit is lost, nothing more is written, because the refusal may be counted already.
- **The summary's correlation** is a new one: its refusals can belong to many investigations.

### My readings of A2161
- The key of the decision is made from the turn and the reason, not the turn itself. The Record holds one decision for each key, and the turn must be decided again when the switch is off.
- If the switch goes on between T3 and the write of an ALLOW, the answer stays UNKNOWN `INTERNAL_ERROR` and is not recorded, as before.

### Tests
- A2156: `platform/db/refusal_limit_test.go`, `orchestrator/portadapters/trust/refusals_db_test.go`, `trust/intake/refusal_test.go`, `cmd/core/compose_refusals_test.go`, `platform/ids/name_id_test.go`.
- A2161: `orchestrator/portadapters/trust/kill_switch_recorded_db_test.go`, and new cases in `trust/recorder/early_reject_test.go`, `trust/intake/every_reject_recorded_test.go` and `platform/db/decision_early_key_test.go`.
- Upgrade: `TestA2151ADatabaseAt0104UpgradedEqualsANewOne`.
- **Tests changed because the ruling changes what they state:** `TestTheKillSwitchIsUnknownAndIsNeverRecordedAsAReject` held that nothing is recorded; it now holds that one UNKNOWN is, never a REJECT. `TestAnEarlyUnknownWithATurnIsStillRefused` used the kill switch as its example; it now uses a failed step.

### Adversarial QA
- Red, seen locally only (nothing is pushed): `86a124351`, 23 of 25 tests fail over stubs; `87f969748`, the A2161 tests fail ("recorded 0 times"; the CHECK refuses the row).
- Hand mutants, 31, each killed by a named test. In 0128: no lock, the limit or the rest off by one, a late end of the period, half a setting that limits, a replay counted, a setting change ignored, the sweep closing an open period, Trust reading the table, PUBLIC execute. In 0129: every UNKNOWN allowed. In the adapter: the summary dropped, no fallback, a second write after a lost commit, a silent fallback, a sweep past its page. In the intake and the port: the reference hashed as text, each place not recording, a step keyed by its turn, a silent failure, a store error taken for a refusal. In the writer: a random event ID, one without the turn, any early UNKNOWN written, a `TRUST_REFUSED` for the kill switch. In the composition: the port left out, the round left out. The kill switch's decision not recorded, or keyed by the turn.
- Faults tried on PostgreSQL: a failed append, a failed count, a lost commit answer, a new process in the middle of a period, 24 counts at once at a limit of 5, 8 copies of one request at once, 8 refusals at once after a period ended, an empty, malformed, non-text and 1 MiB reference, another tenant's login, an open period in the sweep.

### Not done
- No console route and no operator command sets the limit: `refusal_limit_set_t` exists and only a tenant's admin emitter login may call it. A change of the setting writes no Record event, because no contract form names it.
- `buildTrust`, the other way to compose Trust, sets no `Refusals`: production does not reach it, because its adapters always name what is unbuilt.
- A session with no tenant or no principal leaves no event: there is no Record to write to. A session whose principal is not of the contract's form (`usr_<id>`) cannot be recorded; its refusal is answered as UNKNOWN, or as the refusal with `ErrRefusalNotRecorded`.
- A read run asks Evidence before Trust, so an unknown intent can end there and Trust refuses nothing.
- A first evaluation that names no well-formed turn stays unrecorded when the kill switch stops it (A680's rule).

## Pre-work for the next agent
- Exact next step: the independent read of 0128 and 0129, then SR.
- Open questions (owner): the readings above (Architect); who sets the limit, and how a change of it is recorded (Architect).
- Files to read first: `migrations/0128_refusal_limit.sql`, `orchestrator/portadapters/trust/refusals.go`, `trust/intake/kill_switch.go`.
- Do not touch: the members of a refusal's event ID (`trust/recorder/refusal.go`): a change of them writes a replayed refusal twice.

# Session 2026-12-25 14:34 WAT · TRU-14 (EL's review of noema#1846)

## Session summary
- What changed: a refusal period whose tenant has no setting in force is now refused by the database; the count and the sweep both stop with an error. Before, the period stayed open without a word, so a summary could be lost.
- Why: EL's finding on noema#1846. The limit's setting is never deleted, so this state should not exist; it is refused, not guessed at.
- Also: the release of HO's work (0103 to 0116) is merged in. The comment of `0128_refusal_limit.sql` names the file's new neighbour, 0119. `0129` now says why the principal of a recorded refusal keeps the `usr_` form: Trust's writer has the same form, and an existing test holds that another form is refused.
- Risks, and how they are contained: a refusal is still answered, and written without the limit when the count fails, as before.
- Tests added: `TestA2156APeriodWithNoSettingIsRefused` (REQ-TRU-001, REQ-AUD-001), for the count and for the sweep.
- Regression cases added: the same test.
- Debt entries: none.
- Conflicts raised: none.
- Red: `802f300a7`, seen failing locally only; green: `71f513728`.

## Pre-work for the next agent
- Exact next step: the independent read of 0128 and 0129; their SQL changed after the last read.
- Open questions (owner): as in the section above.
- Files to read first: `migrations/0128_refusal_limit.sql`, `migrations/0129_decision_early_key_kill_switch.sql`.
- Do not touch: the members of a refusal's event ID.

# Session 2026-12-26 13:00 WAT · TRU-14 · G2 · T11 asks only about what can run now (A363, A2252)

## Session summary
- What was wrong: a person asked for a second case. T11 asked the policy about every step of the action graph, also the one that needs the case nobody had made yet. That rule had no value to read, so the whole evaluation failed and the person was handed over. The pack's one-case rule (EC-E05) was never the reason.
- What changed (noema#1830): in a first evaluation of a write, T11 asks about the steps that can run now and the intent's own capability (`trust/intake/policy_runnable.go`). T14 plans from the same set, so no step is planned that the policy was not asked about.
- Risks, and how they are contained: a later step, a read, and a service that cannot say what runs ask about everything, as before. An error from the port is an error, never a guess.
- Tests added (A363; REQ-TRU-004, EC-E05, INV-03, INV-16): the seven `TestA363...` of `policy_runnable_test.go`. The red was its own commit, seen failing first, locally.
- Regression cases added: BEN-DUP-0008 and BEN-DUP-0016 (noema#1832). Debt entries: none.
- Conflicts raised: none. Open: OD-P-338 (docs#442), what a person is told who asks for a case when nothing is wrong. The recorder refuses it (INV-25), nothing is written, and the answer is an internal error.

### Adversarial QA
- Hand mutants, five, each killed: ask about everything; leave out the intent's own capability; go on after the port's error; treat a later step as a first one; ask about nothing when nothing can run. The second and the fourth survived at first and got a test each.
- Try to break: the set comes from the snapshot and the authorised capabilities, never from the message, so a sender cannot shorten the question to skip a refusal.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Open questions (owner): OD-P-338 (the Architect).
- Files to read first: `trust/intake/policy_runnable.go`, `firstCapabilities` in `trust/intake/gates_t13_t15.go`.
- Do not touch: the order of T11 and T14; both read one set.

# Session 2026-12-27 22:00 WAT · TRU-14

## Session summary
- What changed (PR links): noema#1846, the finding of C1 and SR that migration 0226 reads the database's clock. Red `5767b376b`, green in the commit after it.
- Why (verified): `refusal_count_t`, `refusal_window_close_t` and `refusal_limit_set_t` called `clock_timestamp()`, and the Go side passed no time. A period's start and end then came from the database's own clock, so a replay or a test with the process's clock (`clock.Manual`) could not end a period; the tests ended one by rewriting `window_start` and `set_at` in the table (with the immutability trigger disabled), which is not what a run does (INV-21).
- Change: each of the three functions takes the caller's time as its last argument (`p_now`; NULL is refused) and reads no database clock. The tenant and the login are still the database's (INV-12). `trust/recorder/refusal.go` passes `Appender.Clock.Now()`. `0226` is not merged and its independent read (A685) has not happened, so the change is within the one read. The header of the file says why the time is now an argument.
- Risks, and how they are contained: a caller that passes a time far in the past keeps a period open, so more refusals are counted into a summary instead of written; one that passes a time in the future closes periods early, so more refusals are written. Neither loses a refusal: each has an event of its own or a place in one summary (the tests of that rule pass). The caller is Trust's own process. A setting is dated `greatest(p_now, last + 1 microsecond)`, so a clock that goes back cannot put a setting before an open period.
- Tests added (REQ, INV, US or EC IDs): `TestA2156APeriodEndsByTheTimeTheCallerGivesAndNotByTheDatabasesClock` (REQ-TRU-001; INV-21, INV-12). The helpers of `refusal_limit_test.go` pass a SYNTHETIC world clock and `age` moves it on; no test rewrites a row to end a period in that file now. `refusals_db_test.go` passes its manual clock's epoch to the setting call.
- Regression cases added: the same test. Mutant: reading `clock_timestamp()` again in `refusal_count_t` fails it.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the independent read of 0226 and 0227 (A685, SR2's condition on #1846).
- Open questions (owner): none.
- Files to read first: `services/core/migrations/0226_refusal_limit.sql`, `services/core/trust/recorder/refusal.go`.
- Do not touch: the signatures of the three functions without a new read.

# Session 2026-12-31 15:30 WAT · TRU-14 (the hold ceiling)

## Session summary
- What changed: new package `services/core/trust/hold`: `Limits` (per tenant, per principal, maximum age), `Admit` (refuses with `hold_ceiling_full`, naming the tenant first), `Expired` (void at the maximum age, and a hold dated after now is void). No default in code: a zero or negative limit fails `Validate` with `ErrLimitNotSet` and `Admit` then admits nothing. The Founder-approved values (100, 10, 60 minutes) appear only in the tests, which inject them.
- Tests (REQ-TRU-010, REQ-STM-001): 8 tests, red first (build failed: no package), green after. Hand mutants run, each fails a test: tenant off-by-one, principal off-by-one, future hold kept, age boundary, unset tenant limit accepted.
- Not done: the held-event cap (not approved; a one-line proposal is below), the wiring of the ceiling into the hold route (no hold route exists on main), the contract word `hold_ceiling_full` in a reason list (it comes with the enums version for SECURITY_SIGNAL; until then it is a package constant, not a contract word).
- Proposal, held-event cap (Founder's value, one line): a per-hold cap on the number of events a hold may append before it is void, as a config field `max_events_per_hold` with no default in code; tests inject. I propose no number.

## Pre-work for the next agent
- Next: SECURITY_SIGNAL in a new enums version; the OPERATOR_STOP hold; wire `hold.Admit` where a hold is created.

## Hold reason word, settled (Founder ruling 12, 31 Dec 2026)
- The overflow reason is `hold_ceiling_full`. The earlier word held the banned term "queue" and tripped the neutrality guard (INV-14, A1051). The approved numbers (100 per tenant, 10 per principal, 60 minutes) do not change. No `tools/ci` exemption is needed.

# Session 2027-01-01 08:00 WAT · TRU-14 (held-event cap)

## Session summary
- Built `services/core/trust/hold/eventcap.go`: `EventLimits{MaxEventsPerHold}`, `Validate()` (not positive → `ErrLimitNotSet`), `AdmitEvent(l, held)` (fails closed on an unset cap or a negative count; reason `hold_event_cap_full`). Not wired into any route; no default in code. Test first (`eventcap_test.go`, build failed before the code); 3 hand mutants run, each fails a test: the boundary `>=` made `>`, the validity check `<= 0` made `< 0`, the negative-count guard removed.
- Proposal for the Founder (one line, a PROPOSAL, not a value in code; the numbers come from your approved ceiling of 100 holds per tenant, and the count of events is my estimate):

| Field | Proposed | Why | What would change it |
|---|---|---|---|
| `max_events_per_hold` | 50 | A hold normally carries a handful of events (created, a clarification and its answer, a confirmation request and its answer, a release or an expiry). 50 is about five times that, so no honest hold meets it, and it bounds a repeated-answer flood to 50 × 100 = 5,000 held events per tenant at the approved ceiling. | A benchmark hold that legitimately needs more, or a measured storage cost at 5,000 events per tenant. |

## Pre-work for the next agent
- The cap is wired nowhere: the route that creates a hold does not exist on `main` yet.
||||||| 0fc857d85

# Session 2026-12-31 17:00 WAT · TRU-14 (enums.v7: CAPABILITY_NOT_ENABLED and SECURITY_SIGNAL)

## Session summary
- What changed: new `contracts/schemas/enums.v7.json`, enums.v6 plus two core reason codes at the end of `CoreReasonCode`: `CAPABILITY_NOT_ENABLED` (the HANDOFF reason, A2410) and `SECURITY_SIGNAL` (A2381; proven REFUSE, unresolved HOLD). Fixtures, inventory row and migration note, `state-registry.md` (the enum-drift check), `legacy-versions.json` and `LEGACY.md` (v6 is excused, not legacy), regenerated Go and Python models and the shape-refusal table. The two older "newest enums" assertions (`test_a2285`, `test_a2315`) now name v7: the same check, moved to the new newest; no assertion was removed.
- Why: Founder ruling 14 (31 Dec 2026): CAPABILITY_NOT_ENABLED is read from the tenant's existing capability-mode record, so there is no `capability-descriptor.v4` and no `pack.v4`.
- Tests: `tools/contracts/test_enums_v7.py` (REQ-TRU-010, REQ-TRU-001): v7 is v6 plus exactly the two words, v6 pinned by hash, v6 refuses them, v7 refuses other words, inventory note. Red first (5 failures before the schema), green after. Hand mutants run, each fails: a renamed word; an extra value in another list. The whole `tools/contracts` suite passes (1199 tests, 1 skipped), `validate.py` clean, codegen `--check` clean.
- Not done: no contract reads v7. `decision-record.v5` (so Trust can write the two words) is the next PR, then the Trust change that reads the tenant's capability-mode record (an OFF or not-enabled mode becomes ESCALATE with CAPABILITY_NOT_ENABLED; existing tests that assert REJECT for that case change deliberately, test first). The "at most one value added to the tenant mode" is not needed yet: the existing OFF mode is read; I add a value only if a test shows OFF cannot say "not enabled".

## Pre-work for the next agent
- Next: decision-record.v5 reading enums.v7 (copy the pattern of d3a778e64); then the Trust gate.
- Do not touch: enums.v1 to v6 (pinned).

# Session 2026-12-31 18:00 WAT · TRU-14 (decision-record.v5)

## Session summary
- What changed: new `decision-record.v5.json` = v4 with the major 5 and every enums reference on `enums.v7.json`, so a record may carry CAPABILITY_NOT_ENABLED (ESCALATE) and SECURITY_SIGNAL. Fixtures (v4's, moved to 5.x, plus one for the new reason and a major-4 refusal), inventory row and note, `decision-record.v4` excused in `legacy-versions.json` and `LEGACY.md`, regenerated models, shape-refusal table. Stacked on the enums.v7 PR.
- Tests: `tools/contracts/test_decision_record_v5.py` (REQ-TRU-001, REQ-TRU-010): v4 pinned by hash, v5 is v4 plus the major and the enums version only, v5 accepts the two reasons and v4 refuses them, v5 refuses a 4.x record and an unknown word. Red first (5 failures), green after. Hand mutants run, both fail: the version pattern left at 4; one enums reference left at v6. Whole `tools/contracts` suite passes (1204, 1 skipped).
- Not done: the signing label of a v5 record (`grants/record_v4.go` signs v4 under its own label; a v5 label is the next PR), the Trust change that records the two reasons.

## Pre-work for the next agent
- Next: sign and verify a v5 record (a new label, as v4 had), then the Trust gate for CAPABILITY_NOT_ENABLED (the tenant's capability-mode record).

# Session 2027-01-01 07:00 WAT · TRU-14 (the signing label for a v5 record)
## Session summary
- What changed: `crypto.DecisionRecordLabelV5` (`noema/decision-record/v5`), `sigverify.DecisionRecordV5`, `grants.SignRecordV5` and `Verifier.VerifyRecordV5` and `VerifyRecordV5At`, the `granttest` wrappers. Same Trust Ed25519 key, own label; a v2, v3 or v4 label never verifies as v5.
- Tests (REQ-TRU-001, REQ-SEC-005, AGENT-15): `trust/grants/record_v5_test.go` (6), red first (the build failed with `SignRecordV5` undefined). Hand mutants run, each fails a test: signing under the v4 label; accepting major 4 in place of 5.
- Not done, with the reason: the recorder still writes `decision-record.v2` only. Writing a v5 record with CAPABILITY_NOT_ENABLED also needs `record-event.v7`, because the DECISION_MADE payload of `record-event.v6` lists its reason codes inline (`CAPABILITY_MODE_NOT_SET` is there, `CAPABILITY_NOT_ENABLED` is not), and a reader for v5 in the stored-decision replay path (`trust/recorder/inputkey.go` reads v2 only). That is one more contract major, so it is a Founder decision, not a side edit (AGENTS §14).

# Session 2026-12-31 14:30 WAT · TRU-14 (contract first: the HOLD reasons)

## Session summary
- What changed: a new `contracts/schemas/hold-reason.v1.json`, the closed list of the ten reasons a held action carries (the Founder's list, A2381), with fixtures, an inventory row and a migration note, and regenerated Go and Python models. No existing contract is edited; none reads the list yet.
- Why: the Founder's order of 31 Dec to ship contract versions first so Trust, the console and the benchmark can build on one list.
- Risks: a consumer must adopt it by its own new version (the decision record and the console contracts). None does here, so there is no behaviour change.
- Tests added: `tools/contracts/test_hold_reason_v1.py` (REQ-TRU-010, REQ-STM-001): the exact ten words in order, a word outside is refused, no overlap with `enums.v6` core reasons, inventory note present. Red seen locally (18 errors before the schema existed), green after. Red not observed in CI (written and run locally first).
- Mutant tried: renaming one word fails the exact-list test; adding `EVALUATION_FAILED` fails the overlap test.
- Not done here: the capability-status field (pack contract), SECURITY_SIGNAL input, the hold ceiling pack field, and every Trust change that uses the list.

## Pre-work for the next agent
- Next: the capability-status field for CAPABILITY_NOT_ENABLED (pack contract bump); then the enums version for SECURITY_SIGNAL.
- Do not touch: merged contract versions.

# Session 2027-01-01 · TRU-14 (build fix: the v5 signer takes a context)
## Session summary
- What changed: `grants.SignRecordV5(ctx, s, r)` takes the caller's context first and passes it to `s.Sign`, as `SignRecordV4` does; the `granttest` wrapper passes `context.Background()`, as its V4 wrapper does. No other caller exists (`grep SignRecordV5(`).
- Why: `main` did not compile. `trust/grants/record_v5.go:56:21: not enough arguments in call to s.Sign (have ([]byte), want (context.Context, []byte))`. [noema#2090](https://github.com/Noemai-org/noema/pull/2090) added the v5 signer with the old signature; [noema#1691](https://github.com/Noemai-org/noema/pull/1691) (SEC-21-2) changed `Signer.Sign` to take a context. Neither built against the other.
- Tests: `TestSignRecordV5TakesTheCallersContextFirst` (REQ-TRU-001, REQ-SEC-005); red first (the package did not build). Mutant: passing `context.Background()` instead of ctx fails it. `go build ./...`, `go vet ./...`, and `go test` of `trust/...`, `record/...`, `platform/sigverify`, `platform/crypto` pass.
- Risks: none beyond the signature; the signing bytes are unchanged.

# Session 2027-01-01 21:00 WAT · TRU-14 (record-event.v7 and the v5-aware recorder, ruling 6 of 1 Jan 2027)

## Session summary
- What changed: `contracts/schemas/record-event.v7.json` (record-event.v6 with major 7; every core reason code is read from enums.v7, which adds CAPABILITY_NOT_ENABLED and SECURITY_SIGNAL), its fixtures (valid: a SECURITY_SIGNAL refusal and a v6 reason; invalid: an unknown reason), its INVENTORY row, the `legacy-versions.json` excuse for v6 (v6 stays what the chain writes), regenerated Go and Python models and the shape-refusal table. The recorder (`trust/recorder/recorder.go`) now writes decision-record.v5 (signed with `grants.SignRecordV5`, label `noema/decision-record/v5`) for a decision that names CAPABILITY_NOT_ENABLED or SECURITY_SIGNAL, and decision-record.v2 for every other decision, unchanged. `Result` gains `RecordV5` and `DecisionID()`. `decide.Core` accepts the two codes; its closed list is pinned to enums.v7 (27 codes).
- Why: ruling 6 (record-event.v7 and a v5-aware recorder: go ahead); A2381 and A2410.
- Risks: a record that names neither code is built and signed by the same code as before (the existing A2285 tests pass unchanged). The chain does not admit major 7 yet, so no writer puts 7.0 on an event: the contract exists and is tested, the writer change (typesOf, signing label, migration) is a separate, larger change. DECISION_MADE has no payload definition in any version; it carries the same reason_codes as the v5 record.
- Tests added: `trust/recorder/capability_not_enabled_test.go` (REQ-TRU-001, REQ-TRU-017, REQ-AUD-001, INV-03, INV-25): the v5 record is stored, verifies under its label, carries the one reason, has no grant; a replay returns the stored decision. `decide/reason_enum_test.go` moved to enums.v7 (27 codes). Contract fixtures as above.
- Regression cases added: the two recorder tests.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the chain writer admitting major 7 (`record/chain/version.go` `typesOf`, a signing label, a migration above main's highest) needs an [OPEN] entry in docs/open-decisions.md (not yet written: docs repository); the capability-mode Trust gate (OFF or not enabled to ESCALATE with CAPABILITY_NOT_ENABLED) uses `recordIsV5`.
- Do not touch: merged contract versions.

# Session 2027-01-01 22:00 WAT · TRU-14 (the capability-mode Trust gate, A2410)

## Session summary
- What changed: `intake/steps_modes.go` `modeGate`: a write whose plan has a capability with no mode setting in the tenant's own capability-mode record is now an ESCALATE (a HANDOFF, A2043) with CAPABILITY_NOT_ENABLED at T11 (which accepts ESCALATE, PERD 23.3), recorded as a decision-record.v5 before anything is returned (EC-E16). It was a REJECT with CAPABILITY_MODE_NOT_SET (A2285); that code stays in the closed list for records already written. `orchestrator/portadapters/trust/recorder.go` reads the decision ID through `Result.DecisionID()` (it read the v2 record only).
- Deliberate changes of existing tests (they encoded the opposite behaviour; recorded, none weakened): `intake/mode_not_set_test.go` (three assertions: outcome ESCALATE, reason CAPABILITY_NOT_ENABLED), `intake/every_reject_recorded_test.go` (two rows and the `modeGate` entry leave the REJECT table; the recorded ESCALATE is asserted in `mode_not_set_test.go`), `cmd/core/mode_not_set_test.go` (the whole turn ends ESCALATING with a 5.0 record, a DECISION_MADE naming the reason, no confirmation, nothing written, the chain verifies). New row in `intake/handoff_matter_test.go` (every ESCALATE place has a row; the target is confirmed).
- Tests: REQ-TRU-017, REQ-TRU-010, INV-03, INV-25. Go suites `./trust/... ./orchestrator/... ./cmd/...` pass locally.
- Risks: a consumer that treated this refusal as a REJECT sees a handoff instead (the console shows it, A2043); the Recorder's mode gate at T15 is unchanged and still refuses a grant for a capability with no setting.

# Session 2027-01-01 08:00 WAT · TRU-14 (a refusal outranks the kill switch)
## Session summary
- What changed: `services/core/trust/intake/gates.go` (T3 no longer stops at once when the switch is on: it asks the questions of T4, T5 and T6, passes when one would refuse, and stops with WRITES_DISABLED when none would or when a question cannot be read), `intake.go` (`killSwitchTrace`), new test file `precedence_a2381_test.go` (5 tests, the red copy from `scratchpad/g2/precedence_a2381_test.go.keep` plus two), and the DB test fixture `orchestrator/portadapters/trust/kill_switch_recorded_db_test.go` (deliberate change, below).
- Why: Founder ruling of 29 Dec 2026 (A2381): REFUSE outranks HOLD. The kill switch is a HOLD; a prohibited capability, an out-of-scope node and a role the node does not allow are refusals.
- Tests (REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; INV-03, INV-16, EC-E16): red first (3 cases failed with UNKNOWN WRITES_DISABLED where REJECT was wanted). Hand mutants, each fails a test: T3 never asks (always stops); an unreadable question counted as a refusal; the T6 belt removed (`switchOff`). Not one existing test was weakened. `go test ./trust/... ./orchestrator/... ./cmd/... ./record/... ./platform/...` pass against a local PostgreSQL 16.
- Deliberate change to an existing test, not a weakening: `TestA2161AWriteUnderTheKillSwitch...` prohibited the capability always and expected UNKNOWN under the switch, which is the opposite of A2381. Its fixture now prohibits the capability only while the switch is off (so the turn is still decided differently once it is off), and answers T5 and T6 with yes, because the intake now asks them with the switch on. A new DB test, `TestA2381AProhibitedCapabilityIsRefusedAndRecordedAsARejectUnderTheKillSwitch`, shows the always-prohibited case is now one recorded REJECT (DECISION_MADE and TRUST_REFUSED, PROHIBITED_CAPABILITY, no grant).
- Trace: the switch's stop is still reported at T3, as the existing tests require; a refusal found while the switch is on ends at T4, T5 or T6 as it does without the switch.
- Risks: an unwired T4 to T6 port now answers "no refusal" and the switch holds (a hold, never a write). A panicking port still ends as INTERNAL_ERROR at T3, a failure that writes nothing.
- Not done: the same order for the other holds (OPERATOR_STOP, SECURITY_SIGNAL) has no code to attach to yet.

# Session 2027-01-01 23:00 WAT · TRU-14 (SECURITY_SIGNAL and the operator stop, A2411, A2507)

## Session summary
- What changed: a typed input `intake.SecuritySignals` (deterministic detectors only, INV-01; optional on `Service.Signals`; nil asks nothing, so with no detector named no code path raises a signal, the smallest safe default of OD-P-424). Asked once at T3, with the session's own tenant and principal. PROVEN: T3 (which accepts only UNKNOWN) continues and T4, the first gate that may refuse, gives `decide.RefuseOnSecuritySignal` (REJECT SECURITY_SIGNAL), recorded as any refusal is, a decision-record.v5, and it outranks the kill switch (refusal-first, A2507). UNRESOLVED: a hold (`decide.HoldOnSecuritySignal`, UNKNOWN SECURITY_SIGNAL at T3), unless T4 to T6 would refuse (a refusal outranks a hold, the same `refusalApplies` check as the kill switch); T6 stops it when nothing did, so it never lets a request through; the hold is recorded once, like the kill switch's (A2161), under its own key (`stopped_by` security_signal). A detector that errors fails the evaluation closed; a state outside the three is `ErrSignalState`, never "none". Migration `0240_decision_early_key_security_signal.sql` widens the one CHECK (0227) to admit that UNKNOWN (the number is a claim, C1 renumbers at merge).
- OPERATOR_STOP: A2409 says it sits outside the four outcomes and is no decision about an action (PERD v1.47 row K-01); who may operate it, its scope and its release were not relayed. Trust already holds and records the tenant's stop (the kill switch, UNKNOWN WRITES_DISABLED), and A2507 gives it the refusal-first check, built in the refusal-outranks-kill-switch change. Nothing more is built for it here: needs Founder: the OPERATOR_STOP scope, who may operate it and its release condition.
- Tests (REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; INV-01, INV-03): `decide/security_signal_test.go`, `intake/security_signal_test.go` (9), `orchestrator/portadapters/trust/security_signal_db_test.go` (real Postgres and the chain: one REJECT or UNKNOWN record at 5.0, DECISION_MADE and TRUST_REFUSED as they apply, no grant, with the switch on and off). Hand mutants run and caught: T6 hold belt removed; proven signal not refused at T4; unresolved signal ignoring refusal-first.
- Risks: a deployable composition sets no detector, so nothing changes until one is named (OD-P-424 stays open). A hold recorded as UNKNOWN shares the early-key CHECK with the kill switch's.

## Pre-work for the next agent
- Exact next step: a named detector (Architect, OD-P-424); the chain admitting major 7 for TRUST_REFUSED events that carry SECURITY_SIGNAL (the writer still puts 4.x on a refusal event; the reconstruction reader's reason list is record-event v4/v6's).

## Duplicate answers (same session, 23:40 WAT)
- `TestA2411TheSameHoldAskedTwiceAndAtOnceIsOneDecision` (real PostgreSQL; O4, A2161; REQ-TRU-001, INV-03, INV-21): the same held request asked twice, and asked by eight callers at once, is one decision and one hold record, no grant. Hand mutant run and caught: a per-call nonce in the hold's key makes it fail (file restored from a backup copy).

# Session 2027-01-02 01:00 WAT · TRU-14 (the chain admits major 7, R17; stacked on noema#2138)

## Session summary
- What changed: the chain writes and verifies record-event.v7 (the v6 set, core reason codes of enums.v7) under its own label `noema/record-event/v7` (`record/chain/version.go`, `execution/signing`, `internal/recordsig`, `platform/sigverify`; migration `0242_record_event_v7_signing_label.sql`, the number a claim, C1 renumbers at merge, EL reads it). Trust writes a TRUST_REFUSED whose reason is CAPABILITY_NOT_ENABLED or SECURITY_SIGNAL at 7.0 and every other refusal at 4.14 as before. The reconstruction reader serves an event of major 7 from its own refusal form (`record/reconstruct/payload_allow_v7.go`), which lists the codes of enums.v7: before, the payload of such a refusal was omitted and a member dropped (red seen).
- Deliberate, recorded changes of existing tests (each encoded "major 7 is refused", which R17 reverses; none weakened, the refusal stays covered at major 9): `chain/v6_internal_test.go`, `chain/v6_test.go`, `chain/v8_test.go`, `signing/record_label_v8_test.go`. `writer_versions_test.go` lists the one disagreement with record-event-versions.v2 (whose entries admit 4.x and 6.0 only): a table of major 3 is its own change request, owner G2, OD-P-425.
- Tests (REQ-AUD-001, REQ-AUD-003, REQ-AUD-006; INV-10, INV-11): `chain/v7_test.go`, `chain/signing_label_v7_db_test.go`, `signing/record_label_v7_test.go`, `reconstruct/payload_allow_v7_test.go`, and `portadapters/trust/security_signal_db_test.go` (writes 7.0, the reconstruction states the reason).
- Also: the stray `|||||||` lines of `status/TRU-14.md` removed; `gofmt` of `every_reject_recorded_test.go`.
- For BO2: a TRUST_REFUSED that names SECURITY_SIGNAL is now major 7; the four v8 hold events are untouched.

## Pre-work for the next agent
- Exact next step: `hold.Admit` (R16, R20), the operator stop (R21), NO_AUTHORITY_ROUTE (R18), the O9 override (R19).

# Session 2027-01-02 03:00 WAT · TRU-14 (hold.Admit over the Record, R16 and R20; stacked on noema#2140)

## Session summary
- What changed: `orchestrator/portadapters/trust/holds` (package `holds`): `Admit` writes ACTION_HELD (major 8, actor `end_user:<principal>`, written by `core-trust`) Record-first in the same transaction as the ceiling check, under a per-tenant advisory lock, so simultaneous asks never exceed a ceiling; the counts are read from the Record (R20: an open hold is an ACTION_HELD with no HOLD_RELEASED, HOLD_REFUSED or HOLD_EXPIRED that names it); `ExpireDue` writes HOLD_EXPIRED once per hold; `List` is the operator's page of open holds with a cursor. The ceilings (`trust/hold.Limits`) and the page size are `Config` fields: `New` refuses a missing one, no default exists in code. Migration `0243_record_read_open_holds.sql` (the number a claim; EL reads it): two tenant-bound read functions and two partial indexes, EXECUTE for `record_read` only; `platform/db/record_paths_test.go` lists them.
- A proposal is held once: the event ID comes from tenant and proposal, so a second ask returns the same hold and writes nothing (O4). A later hold of the same proposal after it closed is therefore a new proposal.
- Tests (REQ-TRU-010, REQ-STM-001, REQ-AUD-001; INV-03, INV-11, INV-21; EC-E16; real PostgreSQL): `holds/holds_test.go`, `holds/reasons_test.go` (the words are the contract's own). Hand mutants run and caught: no lock (simultaneous test fails), counts forced to zero, expiry always true.
- For BO2: the ACTION_HELD actor is `end_user:usr_...` and its object_ref is the proposal; HOLD_EXPIRED is written by `core-trust` with actor `core-trust`. IO's release writes HOLD_RELEASED and HOLD_REFUSED with `held_event_id` of the ACTION_HELD; the counts and the list treat any of the three as closing.
- Not built, with cause: the HTTP route that serves `List` (needs a response contract and a path in the authorization matrix, and a public area is an Architect decision, `edge.publicAreas`); wiring `Admit` into the intake's HOLD outcomes (needs that route's decision for the over-ceiling reason, `hold_ceiling_full`, which is not a core reason code); OPERATOR_STOP scopes (R21), NO_AUTHORITY_ROUTE (R18) and the O9 override on the Trust side (R19): each adds a core reason code or a contract major (enums.v8, decision-record.v6, record-event.v9) or a permission, and none was started.

## Pre-work for the next agent
- Exact next step: `enums.v8` with NO_AUTHORITY_ROUTE and OPERATOR_STOP, then decision-record.v6, then the O5 guard.

# Session 2027-01-02 04:00 WAT · TRU-14 (held-event cap with terminal-event exemption, refuse at the cap; Founder configuration decision of 2 Jan 2027)

## Session summary
- Mapped my row ("held-event cap with terminal-event exemption and refuse-at-cap") onto `trust/hold` and `holds.Store`. No value is set or defaulted: `hold.EventLimits.MaxEventsPerHold` stays a config field (`holds.Config.Events`); the decision's table, which I was not given in full, names no number for it, so the field stays unset in code and tests inject a SYNTHETIC 3.
- `hold.Terminal` (HOLD_RELEASED, HOLD_REFUSED, HOLD_EXPIRED) and `hold.AdmitEventOf`: a terminal event is admitted at and over the cap and with no cap set; any other event is refused at the cap (`hold_event_cap_full`), and for want of a cap. A negative count admits nothing.
- `holds.Store.CheckEvent(ctx, proposalID, eventType)`: the count is read from the Record (every event whose object is the proposal, ACTION_HELD included); returns `*EventCapFullError` at the cap, `ErrConfig` while the cap is unset, nil for a terminal event. The expiry sweep needs no check, and a test shows a hold at its cap is still closed.
- Tests (REQ-TRU-010, REQ-AUD-001; INV-21): `trust/hold/eventcap_test.go`, `holds/events_test.go`. Hand mutants run and caught: exemption removed, cap off by one, count forced to zero, config check removed.
- Named gaps: (1) which events count toward the cap is my reading (every event on the proposal's object_ref); the Founder's table row should confirm it. (2) No route or writer calls `CheckEvent` yet: the only writers of non-terminal events on a hold are BO2's and IO's, and wiring it is their one-line call. (3) The cap's number is the Founder's.

## Pre-work for the next agent
- Exact next step: the writer of each non-terminal hold event calls `Store.CheckEvent` before its append.

# Session 2027-01-02 07:00 WAT · TRU-14 (R27 to R37: enums.v8, hold caps, O5 guard, operator stop, O9 override; stacked on noema#2140)

## Session summary
- (1) `enums.v8.json` (AGENT-15): v7 plus NO_AUTHORITY_ROUTE, OPERATOR_STOP, HOLD_CEILING_FULL, HOLD_EVENT_CAP_FULL; fixtures, INVENTORY row and migration note, LEGACY and legacy-versions excuse for v7, state-registry row, shape_refusals, regenerated models; `tools/contracts/test_enums_v8.py` (red first). Two older tests that named the newest enums now name v8, deliberately (`test_a2285_enums_v5.py`, `test_a2315_enums_v6.py`). The lower-case hold words are replaced by the codes (`trust/hold`), and a test holds them to the file. No contract carries the four codes yet: `decision-record.v6` and a record-event major that lists them are the next change, so Trust's writable list (`trust/decide/reason.go`) is still the 27 of v7; that is a named gap, not built here.
- (2) `trust/handoffroute` (R29): Check returns REFUSE with NO_AUTHORITY_ROUTE when the pack names no role or no active principal holds it; a directory fault is an error, never a guess. Gap: no pack field names a role for a handoff today (the pack.v4 change request, R43, is another agent's), and the directory port has no adapter; the recorder does not call it yet.
- (3) `trust/operatorstop` (R21, R30): permission `operator.stop`; release needs a sign-in inside a configured age (no default); never expires; tenant scope is the kill switch's brake kind, operation scope is the CAPABILITY brake kind (my mapping of "operation"; please confirm), deployment scope has no EXE-12 brake: `ErrNoBrakeForScope`, a named gap. Refusal-first `Evaluate` returns OPERATOR_STOP. Not wired into the intake for the same reason as (2).
- (4) `hold.Admit` reports HOLD_CEILING_FULL over a ceiling, and `holds.Store.Admit` also checks both event caps with ACTION_HELD counted (R35).
- (5) The paged store read for open holds is `holds.Store.List` (no route; IO's `GET /console/v1/holds` is the only one, R31). Migration 0243 is edited in place (unmerged) to add `record_count_hold_events_t`.
- (6) `trust/holdoverride` (R19, R33): permission, exact binding of the approval, maker is not the checker, re-authentication age and reason cap from config (no default), masked reason plus hash of the typed words, and `Next`: after UNKNOWN only read-only verification, a second write needs a verified not-applied result and a new grant.
- (7) `holds/structure_test.go`: a Go AST test fails when a function builds a non-terminal hold event with no `CheckEvent` before it (mutant caught). The caps are `Config.Events`, required by `New`; tests inject the Founder's 50 and 5000 as SYNTHETIC test values.
- SR conditions on 2140: the stale `version.go` comment is fixed on that branch; the two 0240 files stay for C1 to renumber.
- Hand mutants caught: caps (exemption, off by one, count zero), stop (future sign-in, stale age, capability mapping, empty key), override (maker, age, operator binding, same grant, applied proof, hash), route (holder count, empty role), structural (CheckEvent removed from Admit).

## Pre-work for the next agent
- Exact next step: `decision-record.v6` and a record-event major that carry enums.v8, then the recorder writes the refusals of (2) and (3); the pack field for a handoff's role (pack.v4, R43).

# Session 2027-01-02 17:30 WAT · TRU-14 (decision-record.v6)

## Session summary
- What changed: `decision-record.v6` (v5 with enums.v8 and major 6; fixtures, INVENTORY row and migration note, LEGACY excuse, legacy-versions entry, codegen, shape refusals, `tools/contracts/test_decision_record_v6.py` red first) and its signing under `noema/decision-record/v6` (`trust/grants/record_v6.go`, sigverify kind, crypto label). Stacked on noema#2142 (PR link in the body).
- Why: R28, R50 (G2 owns enums.v8 and decision-record.v6).
- Risks, and how they are contained: additive; v5 is pinned by digest and not edited; nothing writes v6 yet.
- Tests added: REQ-TRU-001, REQ-TRU-010, INV-10 (`test_decision_record_v6.py`, `record_v6_test.go`).
- Debt / named gaps: (1) the recorder does not yet write v6 and `decide` still closes reasons at enums.v7, so the four new codes are not yet producible by Trust; (2) the `record-event-versions` table (majors 3 and 8) and the removal of the `knownDisagreements` entries; (3) the O5 guard, operator stop and O9 override are pure rules, not yet called by the recorder; (4) `hold.Admit` is not yet called by the intake and the expiry path does not yet take the tenant lock. Each is a later PR in the stack.

## Pre-work for the next agent
- Exact next step: recorder path for v6 (`recordIsV6`), then `decide` reasons to enums.v8, then the table.
- Files to read first: `trust/recorder/recorder.go` (recordIsV5), `trust/grants/record_v6.go`.
- Do not touch: `decision-record.v5.json`.
