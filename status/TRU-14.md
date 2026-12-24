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
| a later step refused at T4 to T6, T8, by the rate, or by a policy with no rule at all | its basis is null, and an early decision is keyed by a person's turn, which a later step has not | yes: the caller is told (`Stopped`) and no grant exists |
The second needs a key for an early decision of a step (a migration of the early key, for example the disposition and the capability). It is not decided, so it is not built (AGENT-02).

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
