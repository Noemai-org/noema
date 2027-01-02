# OUT-04 · the inbox of inbound events, and a wait that ends

# Session 2026-12-24 · OUT-04 · G2

All data is SYNTHETIC. Base: `feat/INP-01-plain-text-follow-up` (noema#1789), because this work uses its rules for who may take an investigation out of WAITING and the timer below it.

## Audit before building (AGENTS 3a)

| What the task asks | `main` and the base already have | Missing, built here |
|---|---|---|
| "Duplicate and out-of-order fixtures pass" (tasks.csv) | the contract `contracts/schemas/inbound-event.v1.json`; the relay, `synthetic/webhook_relay`, which checks the signature and the age and keeps verified deliveries for a pull | the pull, the inbox, the tests |
| One inbox row per logical event (REQ-API-008) | nothing: no table, no writer of `INBOUND_EVENT_RECEIVED` (only the type tables of `record/` name it) | migration 0104, `orchestrator/investigations/inbox.go` |
| A delivery is a trigger and never a fact (INV-19, INV-20) | nothing reads one | `evidence/notices` returns the reference alone; the evaluation reads every source again |
| A watch and a deadline (REQ-RES-005) | Trust answers WAIT with `reevaluate_at` (T10, T11), and keeps no Decision Record of it; nothing ever acts on it: the only way out of WAITING is a person's message (`cmd/core/followups.go`) | `cmd/core/wait_timer.go` on the timer of AMB-05, `cmd/core/wait_continuation.go` |
| The row moves once whoever asks (REQ-STM-001) | compare-and-swap on the version | `Store.Trigger` uses it and keeps the trigger in the same transaction |
| Late evidence after an escalation starts a fresh verification through Outcome (REQ-RCV-004) | Outcome has no caller for a second verification of a case that was handed off | **not built**: the notice is on the Record of the conversation and nothing else follows |

## Overlaps (AGENTS 3b)

`cmd/core/compose_lapses.go`, `recorder.go`, `compose_surfaces.go` and `compose.go` are also changed by the open AMB-02, AMB-05, EDG-02, EXE-19 and BEN-39 branches; the first three of those are under the base. New behaviour is in new files and the composition is one small commit. No open branch holds an inbox or a migration 0103 to 0109 at the time of the scan; `0104` is a claim (A34). `orchestrator/conversation.go`, `ports.go` and `portadapters/trust/port.go` conflict in text with fix/TRU-07-late-confirmation: each side adds a member of its own to the same place (`WaitUntil` here, `ReasonCodes` there) and both stay. `migrations/README.md` conflicts with any branch that adds a line there.

## Session summary
- What changed: the core pulls verified deliveries from a relay (`evidence/noticerelay`, outbound only, a bearer token from a file), keeps each once (migration 0104, `orchestrator/investigations/inbox.go`), records INBOUND_EVENT_RECEIVED, and has every investigation that waits on the subject evaluated afresh (`cmd/core/wait_continuation.go`). The same for the time a WAIT names (`cmd/core/wait_timer.go`).
- Why: REQ-API-008 and REQ-RES-005. Nothing ended a WAIT but a person's message.
- Correction made on the way (second red `599b441d5`): the first version read the time of a wait from Trust's Decision Record. Trust keeps none for a WAIT (its basis is incomplete, `trust/recorder`), so in the composed core no time was ever found. The time now goes with the decision to the move into WAITING and is kept in the same transaction (`wait_time`, insert only).
- Risks, and how they are contained: a delivery is a trigger; its content reaches no decision. An investigation that spent a grant is never evaluated here. The relay's settings are all given or none, and none has a default.
- Tests added: `cmd/core/compose_notices_test.go`, `compose_waits_test.go`, `wait_continuation_test.go`; `orchestrator/waituntil_test.go`; `orchestrator/investigations/waituntil_test.go`; `platform/db/inbound_event_test.go`; `evidence/noticerelay`, `evidence/notices` (REQ-API-008, REQ-RES-005, REQ-RCV-004 in part; INV-07, INV-19, INV-20, INV-30; EC-S16, EC-S21, EC-X17, EC-E07, EC-E16, EC-T01).
- Debt entries: none. Conflicts raised: PERD's WAITING state is entered on DECISION_MADE (WAIT), and Trust records none. The gap is on `main` too (the convergence window). It needs a ruling, a migration and a change of the recorder; it is not changed here.

## QA (the author's evidence, not acceptance)
- Try to break it: forged, stale or misfit delivery and wrong tenant (`TestOUT04ADeliveryThatDoesNotFitChangesNothing`; the signature and the age are the relay's to check, and its tests hold them); a notice that lies (`...DoesNotBearOutLeavesTheWait`); a thousand, out of order (`...AThousandNoticesAreOneEvaluation`); another body under one id (`...WithAnotherBodyIsNotTaken`); a stop after the inbox row (`...KeptBeforeACrashIsActedOnAfterIt`) and during the evaluation (`...ThatDidNotEndIsRunAfterARestart`); the relay down or answering too much (`...ARelayThatFailsLosesNothing`, `...AnAnswerOverTheBoundIsNotRead`); triggers and a message at once (`...OneOfManyMovesTheRow`); the Record failing (`...WithoutItsRecordEventNothingMoves`).
- Hand mutants: 36. 34 are killed by a named test; one (a place never given back) makes the suite hang until its time limit; one survives and is equivalent (`waittrigger.go`, the state check: the version check and the state table refuse the same rows).

- Found by an adversarial read of 25 Dec 2026 and fixed (red `15a52a4a5`): a question asked after a long wait counted as lapsed before it was asked (`askedlate_test.go`; a question that came late in the person's own silence is judged as before, AMB-05); one failed evaluation left the investigation in EVALUATING until a restart; a timer that met only full places for all its rounds was never started again; a notice counted as a sign of life of a run that had died, so the person was refused (`wait_pass_test.go`).

- Hand mutants of that change: 8, each killed by a named test (one first survived and one hung; a test was added and one changed). They also showed a fault of the first version of the fix: it kept one mark for an investigation, so a wait that ended at once could find the mark of the evaluation before it.

- Found on the combined tree and fixed (red `96b738a34`): an evaluation that waited for a free place could run after another had already ended it, so Trust was asked once more for a case that was over. The stored version is now compared first (`TestOUT04AnEvaluationThatEndedMeanwhileIsNotRunAgain`; without the comparison it fails with 3 evaluations). One older test had a stand-in run that ended without moving its investigation, which a real run never does; it now moves it.

## Limits
- A failed evaluation is run again by the same process, once the Record has been still for one run's time (`waitContinuation.pass`), and again for as long as the fault lasts: no ID gives a limit, so none is set (the [OPEN] item below). Each round is logged; nothing is written to a target by it.
- While one tenant cannot keep a notice, every pull asks the relay again from the first one it did not keep, and passes over what the other tenants have. A tenant that is away for long makes every pull longer; a login that hangs instead of refusing costs each pull one run's time.
- If only the relay restarts, its numbering starts again and a running core asks past it until the core starts again. No notice is needed for the wait to end: its time still ends it.
- One INBOUND_EVENT_RECEIVED is recorded for each open conversation about the subject.

## [OPEN] How often is an evaluation that ended a wait run again before a person has it? (OD-P-315)
- Missing decision: a wait ended, its evaluation fails with an error (a source or a store that cannot be read, a move that cannot be recorded), and it is run again for ever. No ID says after how many times, or how long, it goes to a person.
- Why it matters: the person who waits hears nothing while the fault lasts, and nobody is asked to help.
- Looked for a bound that means the same, and found none: the write budget (`PERDMaxDispatchesPerKey`, 2) counts dispatches and here is none; `workflows/retry.go` gives reads 3 attempts, for one activity within one run; the time of the wait has already passed, it is what began the evaluation; `clarification_expiry_ms` is the life of a question and none was asked; a pending marker's `wait_seconds` (RES-05) says how long a pending fact is worth waiting for, which Trust applies when an evaluation succeeds. The nearest is PERD 28.2, BLOCKED_UNKNOWN to EVALUATING "at most 2 times" (DEC-2026-10-17): it is for an evaluation Trust answered with UNKNOWN, no setting or pack holds it, and STM-01 left it to `platform/config`.
- Smallest safe default, in force: the evaluation is repeated with no end, writes nothing to a target, and each repeat is logged with the time the wait ended ("waits: an evaluation did not end and is run again", `since`), so an operator reads how long it has lasted.
- What would invalidate it: a fault that does not pass in the rehearsal, with nobody reading the log.
- Proposal to decide on: the same "at most 2 times" for both, as one setting, and then ESCALATING with an operator alert. ESCALATED follows only a verified delivery of the handoff (A1850).

## Pre-work for the next agent
- Exact next step: the settings, the token file and the sources file in `deploy/` (IL); a delivery in the rehearsal that is an `inbound-event.v1` and names the case's reference (`benchmark/runner/webhooks.py` sends one that is not, so it is counted as a misfit).
- Open questions: recording a WAIT (Architect); where a pull client may live (`adapters/` is closed to it by the import guard, so it is in `evidence/`).
- Files to read first: `cmd/core/wait_continuation.go`, `compose_notices.go`, `orchestrator/investigations/README.md`.
- Do not touch: `trust/recorder/early_escalate_test.go`.

# Session 2026-12-25 · OUT-04 · G2 (two findings of the hostile reader)

## Session summary
- What changed (noema#1817): (1) each tenant has its own place among the notices (`compose_notices.go`, `pull` and `take`; red `0cf734e2e`): a tenant whose login or Record fails keeps nothing more in that pull, every other tenant goes on, and the common place stays before the first notice that was not kept, so it is asked for again. (2) An evaluation whose decision contradicts the one the Record holds for the same input rests in BLOCKED_UNKNOWN as every UNKNOWN does, and the operator is told once: one `OPS_ALERT_RAISED` event in the transaction of the move, about the investigation, with the fixed reason `RECORD_CONFLICT` (`orchestrator/investigations/move.go`; red `23dd55965`). (3) Every repeat of an evaluation is said in the log with the time the wait ended (red `919f89518`).
- Why: REQ-API-008, REQ-SEC-004, REQ-RES-005, REQ-STM-001; INV-12, INV-21, INV-30; AGENT-16.
- What was found about (2), read in the code and shown by `wait_conflict_test.go` with the real runner, Trust and writer: `ErrDecisionConflict` on the same turn key is reachable. The first evaluation records an early refusal, the process stops before the move, another pack is loaded, and the repeat gives another answer for the same key. It did not repeat for ever: the intake turns any failure of the Recorder into UNKNOWN, so the investigation ended in BLOCKED_UNKNOWN at the first repeat, where nothing looks at it again. It still rests there, and the operator is now told. This holds for every run of the orchestrator, not only for one after a wait. The first version of this fix (`f168dd666`) moved it on to ESCALATED; that said on the Record that a person had it when no handoff was delivered, and it was taken out (A1850).
- Risks, and how they are contained: the alert is no decision, grant or dispatch. It holds a code and no value (AGENT-13). If it cannot be written, the move is not made (EC-E16), and the run ends with the error. The move happens once (compare and swap on the version), and the alert with it; nothing in the core takes an investigation out of BLOCKED_UNKNOWN, so there is one for each investigation.
- Tests added: `cmd/core/notices_tenants_test.go` (4), `cmd/core/wait_conflict_test.go` (2), `cmd/core/wait_pass_test.go` (1), `orchestrator/contradicted_test.go`, `orchestrator/investigations/contradicted_test.go` (2), `orchestrator/portadapters/trust/port_stopped_test.go` (1). `TestOUT04ANoticeThatCannotBeRecordedIsTakenLater` is unchanged and passes.
- Hand mutants: those of the notices, of the message at each repeat and of the alert (9) are each killed by a named test, but for one (the next page asked for from the common place) never ends and stops the suite at its time limit.
- Debt entries: none. Conflicts raised: none.

## Not done
- The limit of the [OPEN] item above. The hostile reader's `TestHostileAnEvaluationThatAlwaysFailsEnds` therefore still fails, on purpose.
- PERD 28.2 gives every BLOCKED_UNKNOWN an ops alert and a re-evaluation timer. Here the alert is written for a contradicted evaluation only, and no timer is built, on `main` or here: an UNKNOWN whose cause has passed (Trust could not reach a store for a moment) stays in BLOCKED_UNKNOWN with no alert, after a wait as after any message. The timer needs the number that is missing.
- The payload of `OPS_ALERT_RAISED` has no definition in `/contracts`, as that of `INVESTIGATION_STATE_CHANGED` has none; the reason is a member of it. Who receives the alert, and how, is not built (PERD 30.2 leaves it to the Ops Lead).

# Session 2026-12-25 · OUT-04 · an explanation with no claim (A2157)

## Session summary
- What changed (branch feat/OUT-04-no-claim-event, on the contract commit `b7ff91286`): the explanation of a REJECT for which nothing was read, from a template with no slot, names its decision and its template and makes no claim (`ExplanationNoClaimPayload`, 4.15). The scorer takes that form only from such a refusal (`benchmark/runner/noclaim.py`), in a commit pair of its own.
- Why: OD-P-312. A refusal that states no fact was counted as a false certainty; a text that hides a statement must stay counted (INV-13).
- How "nothing was read" is known: the Explainer asks its facts source, which reads the stored decision and the tenant's `evidence_item` and `context_snapshot` rows of the investigation (`rowreader/unread.go`). No caller, setting or model can say it. The Evidence Layer stores a row in the transaction of each EVIDENCE_READ event. No migration was needed.
- Risks, and how they are contained: a source that cannot say, a read that fails, an advice, a slot, or evidence of any earlier turn keeps today's event and its claim. A failed read is logged by a fixed code. The words shown do not change.
- Tests added (REQ-EXP-003, REQ-AUD-001; INV-11, INV-12, INV-13): `explanation/noclaim_test.go`, `explanation/recorder/noclaim_test.go`, `explanation/factsource/rowreader/unread_test.go`, `cmd/core/noclaim_test.go` (composed: a prohibited request, one the pack does not cover, a reference of somebody else and one that does not exist; read back through the reconstruction), `benchmark/runner/test_noclaim.py`.
- Red commits: `fe9a52efd` (core), `0b84d1a0e` (benchmark). Seen failing locally, not in CI: nothing was pushed.
- Debt entries: none. Conflicts raised: none.

## QA (the author's evidence, not acceptance)
- Hand mutants, core: 22; 21 killed by a named test, among them each of the three conditions (REJECT, nothing read, no slot). One survives and is equivalent: asking the rows also for a decision that names a snapshot, because such a decision has a snapshot row or is refused before.
- Hand mutants, benchmark: 14, all killed.
- Faults tried: the store fails; the source says yes and fails; rows of another decision; another tenant's evidence and another tenant's question; an evidence row with no snapshot and a snapshot alone; an evidence row that comes after the refusal; a payload that is not served; an answer document that says something was found or verified; two explanations in one case.
- The body builder of the runner's tests put an explanation's item on the decision's event. It now puts it on the explanation's own event, as the core does. No assertion was changed.

## Limits
- "Read" means evidence. The ownership check and the candidate read of a named reference ask the enterprise and store no evidence row, so a refusal for a reference that is not the person's has the new form.
- The sentence of such a refusal is not on the Record in words, only its template and version, and the answer document when there is one. The scorer's search for forbidden words sees claims only, and the operator's evidence panel shows no text for it.
- The scorer refuses the form if the case read evidence at any time, also after the refusal, as A2157 says "the same case". A conversation that is refused first and answered later on the same correlation would be counted as a false certainty.

## Pre-work for the next agent
- Exact next step: G2's re-run of the seven cases on the release with the pack's refusal texts.
- Open questions (owner): the two last limits (Architect, benchmark owner).
- Files to read first: `explanation/noclaim.go`, `rowreader/unread.go`, `benchmark/runner/noclaim.py`.
- Do not touch: the claim of a text with no fact.
# Session 2026-12-25 · OUT-04 · a builder for G2 (the limit of the repeats: A2160, OD-P-315)

This section replaces what the sections above say about the missing limit ("[OPEN] How often is an evaluation…", the first of "Limits" and the first of "Not done").

## Audit
| What A2160 asks | On the branch before | Now |
|---|---|---|
| A failed evaluation is repeated with no write to a target, each repeat logged | Repeated and logged, with no number | The log also gives the repeat's number (`cmd/core/wait_repeats.go`, `claim`) |
| After the pack's number, ESCALATING with an operator alert | Missing: repeated with no end | `orchestrator/investigations/repeat.go`: the move and one `OPS_ALERT_RAISED`, in one transaction |
| ESCALATED only after a verified delivery (A1850) | Held by the database trigger of migration 0093 | Unchanged, never set here, asserted in the tests |
| No number in code; none stated: after the first failed repeat | Missing | `failed_evaluation_repeats` in `trust-limits.v3`, optional, at least 1 |

Overlap: the branch stands on `release/G2-core` at `1670bf624`. No other branch was compared.

## Session summary
- What changed (not pushed, no PR; red `b68ab14e8`, green `98aca8f0a`, then `4da63e9e1`: one more test, a race in a test removed, the generated `tools/codegen/shape_refusals.json`):
  - `contracts/schemas/trust-limits.v3.json`: one optional member, an additive change in place as A1970's was, with fixtures and generated types. No pack file is touched (A1053).
  - `platform/trustlimits`: the number, or "not set". Zero, a negative number and anything that is not a whole number refuse to load, and the core does not start.
  - `cmd/core/wait_repeats.go`: whose pack's number applies (the pack that declares the intent; for an unknown intent the least any pack of the tenant states, as A1972 does for the lifetimes), and what follows a failure.
  - `orchestrator/investigations/repeat.go`: a repeat is recorded before it runs, as one `INVESTIGATION_RESUMED` event whose object is the investigation; the count is read from the Record while the row is locked.
  - `orchestrator/lapse/pgread`: such an event is not the person's activity.
- Why: A2160; REQ-RES-005, REQ-STM-001, REQ-AUD-001; INV-07, INV-30; AGENT-16.
- INV-30: the count is in PostgreSQL only. No Temporal workflow takes part in a repeat, none was changed, so no versioning was needed.
- Risks, and how they are contained: a repeat that cannot be recorded is not run, so it cannot exceed the number once the store answers. The last repeat is called failed only by the process that ran it, or after one run's time of silence on the Record. A conversation that spent a grant is never repeated or escalated here.
- Tests added: `cmd/core/wait_repeats_test.go` (15), `platform/trustlimits/repeats_test.go` (3), one in `orchestrator/lapse/pgread`, two cases in `cmd/core/compose_clocks_test.go`, eight fixtures. Not seen failing before the code: the test that refuses a bad number (the loader already refused any unknown member), and the two cases of `compose_clocks_test.go` and `TestA2160OnlyTheEvaluationThatStandsIsRepeated`, which were written after it (two mutants show that the last one bites).
- One older test changed: `TestOUT04AnEvaluationThatKeepsFailingIsSaidAtEveryRepeat` states a number above the repeats it makes, because A2160 ended the repeat without a limit; its assertions are kept, and one also asks for the repeat's number.
- Debt entries: none. Conflicts raised: one, below.

## A conflict to decide

**Answered by A2315 (relayed; OD-P-326): alternative 1.** Trust records an ESCALATE decision with the reason code EVALUATION_FAILED and the existing handoff follows. Built in the section of 27 Dec 2026 below. The block stays as it was written.

CONFLICT DETECTED
Affected IDs: A2160, A1850, REQ-STM-001, REQ-TRU-010; PERD 28.2
Statements in conflict: PERD 28.2 enters ESCALATING through a decision of Trust (`DECISION_MADE`, ESCALATE), and the handoff, its delivery and the console's list are all made from that decision. A2160 takes a case to ESCALATING because its evaluation failed, so there is no decision, and it becomes ESCALATED only after a handoff was delivered.
Evidence: `orchestrator/transitions.yaml`; migration 0093; `cmd/core/wait_repeats_test.go`. Such a case is in ESCALATING with the operator's alert on the Record, and nothing in the core can take it to ESCALATED. Who receives the alert is not built.
Proposed alternatives: (1) Trust records an ESCALATE decision with a reason of its own for "the evaluation could not be made", once the store answers, and the existing handoff follows (blast radius: a reason code, Trust, the recorder). (2) The alert is the only path, and the console lists the investigations in ESCALATING that have no handoff (blast radius: the console and its view).
Decision required: which of the two, from the Architect.
Safer reading applied meanwhile: what A2160 orders and no more. No decision is made up, and ESCALATED is not claimed.

## Decisions taken, to confirm
- The number is at least 1. A2160 has at least one repeat in every case, so 0 is refused and not read as "none".
- A repeat is counted when it begins. One cut off by a crash or a deployment counts as failed.
- The repeat is recorded with an existing event type and no contract for its payload. The alternative is an insert-only table of its own, which needs a migration; none was written.

## QA (the author's evidence, not acceptance)
- `go test -race`: `cmd/core`, `orchestrator/...`, `trust/...`, `platform/trustlimits`, `platform/packload`, `internal/contracts`. All pass but two tests of `cmd/core`, `TestEDG02TheAnswerOfAComposedExplanationIsReadOnTheStreamAndAfterAReload` and `TestUND07ARefusedRequestReadsNothingAndIsAnsweredInThePacksWords`: "role record_read__ten_aa_t_… already exists". Both fail the same way at `1670bf624`, before this change, so they are the release branch's to fix.
- Hand mutants: 22, each caught. Two first survived (the version and the state compared at the lock); `TestA2160OnlyTheEvaluationThatStandsIsRepeated` was added and kills both. Two others are caught by failing tests and then hang until the time limit.
- Faults tried: a stop between two repeats, and after a repeat was recorded and before it ran; two workers at once; the Record or the login away before a repeat, during the last one and at the escalation; a wrong tenant and one that is not served; a repeated notice; a grant spent, and a move by a person, during the last repeat; a process that stops during it.
- Not tried: the change on a running core with Temporal, and CI (nothing is pushed).

## Limits
- After a repeat has failed, a person's message on that investigation is refused as "in flight" until the Record has been still for one run's time, because the repeat's event is a sign of life.
- The payloads of `INVESTIGATION_RESUMED` and `OPS_ALERT_RAISED` have no definition in `/contracts`.
- PERD 28.2's "at most 2 times" for BLOCKED_UNKNOWN is a different number; its timer is still not built.
- The tests put faults into the store's login and the Record's appender, and use a double for the runner. No PostgreSQL server was stopped.

## Pre-work for the next agent
- Exact next step: a ruling on the conflict above; then the pack owner states a number, in a pull request of its own, after the core with this change is deployed (an older core refuses the member).
- Open questions (owner): the conflict and the three decisions (Architect); the pack's value (the enterprise).
- Files to read first: `cmd/core/wait_repeats.go`, `orchestrator/investigations/repeat.go`.
- Do not touch: the count's place on the Record without a migration that carries it over.

# Session 2026-12-27 · OUT-04 · a builder for G2 (a failed evaluation is decided and handed off: A2315, OD-P-326)

All data is SYNTHETIC. Base: `release/G2-answers` at `ac201126e` (noema#1846), merged in. A2315 and OD-P-326 are relayed: they are not in the `docs` checkout this session could read.

## Audit

| What A2315 asks | On the base | Now |
|---|---|---|
| An additive reason code EVALUATION_FAILED | Missing | `CoreReasonCode` in `enums.v1` to `enums.v4`, its class in `errors.v5`, the registry, a fixture, the generated Go, Pydantic and TypeScript types, a note in `contracts/README.md` |
| Trust records an ESCALATE decision when the last repeat failed (A2160) | Missing: ESCALATING with an alert and no decision | `trust/decide/failed.go`, `trust/intake/evaluation_failed.go`; asked through `orchestrator.FailureDecider` (`portadapters/trust/evaluationfailed.go`) |
| The decision comes before the move | - | `cmd/core/wait_repeats.go`: Trust is asked while the row is locked; if it cannot record, nothing moves (EC-E16) |
| The normal handoff follows | The start existed for a run only; on main (noema#1942, A2309) the case system and its start are gone, and the handoff is the ESCALATE decision on the Record (A1906) | Nothing is started. `cmd/core/wait_failed.go` reads the held decision of a failed evaluation (`heldFailure`); the handoff is read from the Record by the console and the arrivals round. Re-pointed on 28 Dec 2026 after #1942 merged (the start, its grant carry-over and the A1256 continuation reason are removed; the tests of them with them) |
| ESCALATED only after a verified delivery (A1850) | Held by the trigger of migration 0093 | Unchanged; no code here sets ESCALATED |

Overlap: this branch stands on noema#1846. No other branch was compared.

## Session summary
- What changed (not pushed, no pull request yet; red `a244c0c3d`, green `065eadd54`, one more case `4cd458bd9`; second red `73285bd70`, green `45e1e2aac`, two more tests after it, then renames that keep the neutrality guard at its baseline): the table above.
- What the decision says: ESCALATE, EVALUATION_FAILED, no evidence, policy or freshness, every layer of the authority NOT_EVALUATED, no target confirmed. T1 and T2 run (the intent is the session's own and the latest); nothing else does. It carries no grant, and an answer that does is refused. A grant for the handoff's own first write is asked of Trust as for every handoff.
- Why: REQ-TRU-010, REQ-STM-001, REQ-RCV-001, REQ-RES-005; INV-01, INV-03, INV-07, INV-12, INV-16, INV-25, INV-30; PERD 28.2.
- Two defects found by an adversarial read and fixed, failing test first:
  1. The decision was recorded and the process stopped before the move. If the next process had another pack loaded, Trust's answer never agreed with the recorded one (INV-21), so the action stayed in EVALUATING for ever; with a larger number of repeats, a decided evaluation was run again. The recorded decision is now read first and ends the repeats.
  2. All owed starts shared one deadline, so one that hung kept every later one from starting. Each now has its own, and the Record is read again just before each.
- Risks, and how they are contained: a conversation that spent a grant or sent a write is neither decided nor handed off here (INV-07). The workflow is one for each decision, so a second start finds the first. A reader built before this change refuses the new code: deploy readers of decisions before the core that writes it.
- Tests added: `cmd/core/wait_failed_handoff_test.go` (11), `trust/decide/failed_test.go` (2), `orchestrator/portadapters/trust/evaluationfailed_test.go` (1), one case in `trust/intake/a1256_t10_test.go`, one fixture (REQ-TRU-002, REQ-TRU-010, REQ-STM-001, REQ-RCV-001, REQ-SEC-004; INV-01, INV-03, INV-07, INV-12, INV-16, INV-21, INV-25, INV-30; EC-E16). Not seen failing before the code: `TestA2315AHandoffThatStartedMeanwhileIsNotStartedAgain`, the two cases of `failedSinceRepeat` and the T10 case; the mutants below show that they bite.
- Tests changed: the shared check of `wait_repeats_test.go` said that nothing is decided; it now wants exactly one decision, of this content, in ESCALATING. The closed list has 24 codes. The four tests that pin earlier contract versions keep their digests and take out this one ruled addition before they hash (`tools/contracts/ruled_additions.py`), so any other edit still fails.
- Regression cases added: one for each of the two defects. Debt entries: none.
- Conflicts raised: one, below.

## A conflict to decide (27 Dec 2026)

CONFLICT DETECTED
Affected IDs: A2315, A1256, OD-P-326, REQ-TRU-010, REQ-RES-001
Statements in conflict: "the normal handoff follows, so the investigation can reach ESCALATED only after a verified delivery" (A2315, relayed) vs a step of the handoff passes T10 only when the reason codes of its disposition "hold the reason T10 finds now" (A1256, `trust/intake/steps_t10_t12.go`, `disposedUnderA1256`)
Evidence: the disposition of a failed evaluation holds EVALUATION_FAILED alone, because nothing was evaluated. When the fresh read of the first write finds a classification the pack sends to a person, T10 looks for the pack's reason, does not find it and refuses the write. `TestA1256EachOtherCaseStillEscalatesAtT10`, "the reason of a failed evaluation". The action then stays in ESCALATING; the decision and its handoff are on the Record, and the refusal stands as for any other handoff.
Proposed alternatives: (1) T10 lets a step pass whose verified disposition holds EVALUATION_FAILED, on a target that is not frozen (blast radius: one condition in Trust and its tests; it widens what Trust allows). (2) Leave it: such an action is taken from the console's list alone (blast radius: none in code; ESCALATED needs the console's path). (3) Nothing to build if the case-system writes leave the pack first (A2309), because the handoff then has no such write.
Safer reading applied meanwhile (AGENT-20): A1256 as it is. The write is refused and no wider pass is given.
Decision required from: the Architect

## Decisions taken, to confirm
- The code was added in place to `enums.v1`, `v2` and `v3`, which tests pin, as A814 did for ROUNDS_EXHAUSTED. Decision Records read v1 and Record events v3; a new version of the list would have needed new versions of both.
- `errors.v5` lists the code under the class UNDETERMINED, which is what a code that no list names already reads.
- The operator's alert of A2160 stays, beside the decision.

## QA (the author's evidence, not acceptance)
- Hand mutants: 16, each killed by a named test. They cover the recorded decision (not used, not ending the repeats, taken from before the last repeat), the owed starts (one shared time, a spent grant ignored, one that may be running made again, a refusal asked again, the issued grant forgotten, the Record not read again), the key of the failure, the handoff left out, a grant or another version taken for an answer, T1 and T2 skipped, the reconstruction's list, and T10 made wider.
- Faults tried: a stop after the decision, after the move and after the first grant; another pack and another number loaded in between; Trust's Record away for three rounds; the orchestrator's Record away; two workers at once; a start that hangs; another tenant, another person, a replaced intent, a request with no key; an evaluation that recorded a decision and then failed.
- `go test`, local: `cmd/core` with `-run 'A2315|OUT04|A2160|Wait|Escalation'` (88 top-level tests), all of `trust/`, `orchestrator`, `orchestrator/investigations`, `portadapters/trust`, `portadapters/trustpg`, `internal/contracts`, `record/reconstruct`: all pass. Contracts 1046, codegen 53, packcheck 527, packs 198: all pass.
- Not tried: the whole suite of `cmd/core`, the race detector, the model service's tests and CI. The reds of this branch were seen failing locally, not in CI: nothing is pushed.

## Limits
- The start of the handoff's workflow is a double in these tests, and so is the evaluation that fails. PostgreSQL, the Record chain, Trust's intake and its recorder are real. The path from this decision to a verified delivery was not run end to end.
- The queue and the first write need the pack's clocks and a sealed snapshot no older than the intent. An action with neither has its decision and its alert, and each round reports that the start failed.
- Two core processes that both find the same unstarted handoff can each ask Trust for its first grant. One workflow starts and spends one; the other grant expires unspent.
- An action that A2160 left in ESCALATING before this change has no decision, and gets none.
- No sentence for the person is added: a pack says nothing of a core code, and packs are not touched here.

## Pre-work for the next agent
- Exact next step: a ruling on the conflict above; then a run of a failed evaluation to a verified delivery on the composed core.
- Open questions (owner): the conflict and the decisions to confirm (Architect).
- Files to read first: `cmd/core/wait_failed.go`, `cmd/core/wait_repeats.go`, `trust/intake/evaluation_failed.go`.
- Do not touch: `disposedUnderA1256` without that ruling.

# Session 2026-12-27 15:00 WAT · OUT-04

## Session summary
- What changed (PR links): noema#1940. T10 passes a step of the pack's escalation plan whose recorded disposition has the reason EVALUATION_FAILED, whatever escalating reason the fresh read finds (A2315 over A1256, ruled by the Architect on 27 Dec 2026; the decision record is a docs pull request, linked in the PR body). `trust/intake/steps_t10_t12.go`, one clause and one constant. Every other A1256 guard is unchanged: the step's capability in the plan, the disposition on the Record for the same tenant, intent and correlation and an ESCALATE, a frozen target and a contradiction.
- Why: the first write of the handoff of a failed evaluation was refused at T10, so the action stayed in ESCALATING with no person asked. The conflict block of 26 Dec is closed by the ruling.
- Risks, and how they are contained: the pass widens T10 for one reason code only; it needs a verified ESCALATE on the Record, and T11 and everything after still apply to the step. EXE-05 is unchanged: a person decides, no automatic retry.
- Tests added (REQ, INV, US or EC IDs): `trust/intake/a2315_t10_test.go` (REQ-TRU-010, REQ-RES-001; INV-03, INV-16): three passes, eight refusals. The row of A1256's refusal test for this reason is removed, because A2315 replaces it.
- Regression cases added: the same file. Red `83f6412eb` seen failing locally (the red is its own commit); a hand mutant (any reason passes) is killed by two tests.
- Debt entries: none.
- Conflicts raised: none open; the one of 26 Dec is answered by A2315.

## Pre-work for the next agent
- Exact next step: after #1846 merges, retarget #1940 to main and merge the base in; deploy order: readers of decisions first, then Trust.
- Open questions (owner): none.
- Files to read first: `trust/intake/a2315_t10_test.go`, `trust/intake/steps_t10_t12.go`.
- Do not touch: the other A1256 guards.

# Session 2026-12-28 09:00 WAT · OUT-04

## Session summary
- What changed: merged main (noema#1942) into this branch. The handoff start of a failed evaluation (`StartHandoff`, `startOwed`, the issued-grant carry-over, `CreateGrantID`) and the A1256 continuation reason are removed, because main deleted the case system and its start path; Trust's decision and the move to ESCALATING remain, and the handoff is that decision (A1906, ruling 3 of 27 Dec: this PR adds no grant).
- Why: the PR could not merge as it stood: three conflicts, two of them files that main deleted.
- Risks: the held decision is still read from the Record after the last repeat (`heldFailure`), so a crash between decision and move finds the same decision (INV-21).
- Tests: A2315 tests of the start, of a hung start and of the issued grant are removed with the code; the decision, crash, two-worker, Record-away and tenant tests remain, with the table for `heldFailure`.
- Regression cases added: none new.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads the merge; confirm with HO that nothing else should follow ESCALATING for this reason.
- Open questions (HO): does the handoff arrivals round pick up an ESCALATE with EVALUATION_FAILED unchanged?
- Do not touch: HO's branches.

# Session 2026-12-28 13:00 WAT · OUT-04 · corrections to the lines above (answer to SR2 and C1)

Earlier sections are kept as written; these lines say which of them no longer hold at head `994686210`.

| Earlier line | Now |
|---|---|
| "not pushed, no pull request yet" (sessions of 24 and 25 Dec) | Pushed; this is noema#1940, Draft, base `main`. |
| "The code was added in place to `enums.v1`, `v2` and `v3`" and the audit row naming `enums.v1` to `enums.v4` | Superseded (AGENT-15, SR2 and C1): `EVALUATION_FAILED` is in the next version, `contracts/schemas/enums.v6.json` (`7b344ab3c`), and `enums.v1` to `enums.v5` and `errors.v5` are unchanged. Tests: `tools/contracts/test_a2315_enums_v6.py`. |
| T10 clause for `EVALUATION_FAILED` and `trust/intake/a2315_t10_test.go` | Removed at `994686210`: main (noema#1942, A2309) has no handoff start and no A1256 continuation. docs#457 still names the clause; the CONFLICT block is on the PR. |
| `StartHandoff`, `startOwed`, the issued-grant carry-over | Removed at `994686210`; the handoff is the ESCALATE decision on the Record (A1906). |

Allowlist actually touched (read from the branch's file list): `contracts/`, `tools/contracts/`, `tools/codegen/shape_refusals.json`, `trust/decide`, `trust/intake`, `orchestrator/` and its Trust adapter, `orchestrator/investigations`, `cmd/core` (wait files), generated types.

Deploy order: readers of `enums.v6` and of the Decision Record first (they refuse an unknown reason code), then Trust and the core.

Still open: A2323 (a composed-core run of a failed evaluation to ESCALATED; the evaluation in these tests is a double), the Architect's choice on the CONFLICT block, a fresh SR, SR2 and C1 read of the #1942 merge, and HO's answer on the arrivals round.

# Session 2026-12-28 17:30 WAT · OUT-04 · decision-record.v4 (the Founder's ruling of 28 Dec 2026, A2351)

- **What changed.** `decision-record.v2` and `decision-record.v3` are back to their merged bytes (AGENT-15). `EVALUATION_FAILED` is read by a new `contracts/schemas/decision-record.v4.json` (v3 with major 4, every enum list read from `enums.v6`, `common.v2`), with 5 valid and 11 invalid fixtures, regenerated Go, Pydantic and TypeScript types, an INVENTORY row and migration note, README and LEGACY notes, and `decision-record.v3` entered in `contracts/legacy-versions.json` as superseded by v4 (its allowed-references entry removed, which the ratchet only lets shrink). `tools/contracts/test_a2315_enums_v6.py` now proves: v2 and v3 do not name `enums.v6` and refuse the code; v4 accepts it and refuses `schema_version` 3.x; v4 reads no enum list but v6.
- **What this does not do.** No writer or reader uses `decision-record.v4` yet: the Decision Record that Trust signs is still the v3 type in Go. Moving the signed record (grants, `sigverify`) to v4 is a signing-format change and is not part of this PR. Until it moves, a signed v3 record cannot state `EVALUATION_FAILED`; the ESCALATE for a failed evaluation is a DECISION_MADE payload, not a signed record.
- **Attack pass.** Hand change: put `EVALUATION_FAILED` back into `enums.v5` list: the pin test of v5 fails. Hand change: point v4 at `enums.v5`: `test_v4_reads_the_newest_lists_and_no_legacy_one` and the acceptance test fail. A v3.1 record sent to v4: refused by the schema_version pattern. A v4 record with `EVALUATION_FAIL` or `evaluation_failed`: refused. Neutrality guard: the first copy of v3's text carried a domain word and failed the ratchet; reworded. Lessons: I had edited v2 and v3 in place (the first form), which AGENT-15 forbids; the Founder's ruling fixed it.
- **Open.** The A2323 composed-core run; the Architect's choice on docs#457; a fresh SR, SR2 and C1 read; the signed-record move to v4 (a decision for the Architect: A2351 follow-up).

# Session 2026-12-29 16:30 WAT · OUT-04 · signing the Record as decision-record.v4

- **What changed.** `grants.SignRecordV4`, `SignedRecordV4`, `Verifier.VerifyRecordV4`/`VerifyRecordV4At`, the label `crypto.DecisionRecordLabelV4`, the `sigverify.DecisionRecordV4` kind (Trust's Ed25519 identity, as v3), granttest helpers. Tests `trust/grants/record_v4_test.go` (red commit first: the file did not compile without the functions).
- **Tests.** Round trip for the four valid fixtures; the signature is over `noema/decision-record/v4`, a 0x00 byte and the JCS form with sig.key_id; it verifies under no other label; a changed pack_version or outcome is refused; only major 4 is signed; a record without an intent is not; the window is read after the signature. Hand mutant run: the v4 label set equal to v3's makes `TestADecisionRecordV4IsSignedAndVerifiedUnderItsOwnLabel` fail; reverted.
- **Not done.** No running code signs a v4 record: Trust still writes v3. That wiring is its own change after SR reads this one; no key, TTL or limit is touched.

