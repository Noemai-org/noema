# Status · TRU-06 (clocks and SLA evaluation)

## Session 2026-11-04 · slice 1: EVALUATE_SLA_STATUS
## Session summary
- What changed: `services/core/trust/clocks/clocks.go` (new), `clocks_test.go` (new), package doc. `Evaluate(clock, anchor, now, atRisk)` returns started_at, deadline_at, elapsed, remaining and the phase (NOT_STARTED, RUNNING, AT_RISK, BREACHED) of PERD §23.5.
- Why: TRU-06 (REQ-TRU-006, P1); Needs TRU-03 (merged, noema#121) and PLT-07 (Done). Started because every G1 item I own was blocked (TRU-05 on REC-01), so it delays no G1 item.
- Risks, and how they are contained: (1) The at-risk fraction (25%, PERD §23.5 [REC]) is not held in this package: it is an input (`Ratio`), because decision code holds no threshold literal (REQ-OPS-003) and I do not set thresholds. The caller reads it from configuration; wiring and the config key arrive with the decision path. (2) Inputs that cannot be evaluated (an anchor after now, a non-positive duration, an unknown label, a bad fraction, an overflow) are `ErrInvalid`, which the caller must turn into UNKNOWN (INV-16).
- Tests added (REQ-TRU-006, INV-21): missing anchor is NOT_STARTED with nothing assumed; phase boundaries (exactly 25% remaining is RUNNING, one second less is AT_RISK, the deadline is BREACHED); the label is carried and an unknown label is refused; seven kinds of invalid input; a seeded property (5,000 anchors × 24 instants): the phase never moves backwards, remaining never grows, elapsed + remaining = duration before the deadline. Seen failing first (did not compile). Mutation: 4 of 4 mutants caught (< to <=, <= to <, the future-anchor check, elapsed).
- Regression cases added: none (no bug fixed).
- Debt entries: none. Conflicts raised: none.

## Not built (named, not hidden)
- The routing priority derived from the phase (pack routing rules; priority raised, never lowered; the "no downgrade" acceptance) needs pack data and the decision path.
- The `SLA_EVALUATED` Record event (all fields) needs TRU-05.
- EC-T05 and the Temporal time-skip test (TRU-06's "Done when") need the decision path and the workflow; they are not claimed here. TRU-06 is therefore not Done.

## Pre-work for the next agent
- Exact next step: after TRU-05, call `Evaluate` from the T12 step with the anchor read from evidence, record `SLA_EVALUATED`, map the phase to priority through the pack's routing rules.
- Do not touch: `noema#94`, `noema#90`.

# Session 2026-11-25 12:00 WAT · TRU-06 · slice 2: the priority routing and SLA_EVALUATED (A632, A640, A666)

## Task card (PERD §61.4)
- Task: TRU-06 (REQ-TRU-006, P1). SoT: INV-01, INV-14, INV-16, INV-21, AGENT-16, AGENT-25. Rulings (interim, relayed, not yet committed): A632, A640, A644, A666.
- Allowlist: `services/core/trust/clocks/` (new `routing.go` and its test), `services/core/trust/recorder/` (new `sla_event.go` and its test, the package doc), this file.
- Acceptance: (1) routing priority derives from the phase through a consumer-side `PriorityLookup`, raised and never lowered; a phase with no entry is NORMAL with no queue; an empty queue is no re-route. (2) `SLA_EVALUATED` is appended once per clock evaluation in the caller's transaction, by the emitter's identity, with every field as its payload. (3) No clock read, no number or name in code.
- Tests first: `trust/clocks/routing_test.go` (examples, a rapid property, a source scan) and `trust/recorder/sla_event_test.go` (real database and hash chain).
- Faults exercised: a failed Record append (the write fails and nothing remains), a rolled-back transaction, a request naming another tenant, an invalid request.
- Record events asserted: `SLA_EVALUATED` with `written_by` and `actor` core-trust and `object_ref` the correlation.

## Session summary (2026-11-25 slice 2)
- What changed (PR noema#977): `trust/clocks/routing.go` (`Prioritise`, `PriorityLookup`, `Entry`, `Evaluation`, `EventPayload`), `trust/recorder/sla_event.go` (`Writer.AppendSLAEvaluated`), the two package docs.
- Why: A632/A666: C1 builds the evaluator and `SLA_EVALUATED` against `Lookup(phase)`; EL's PCK-09 table is not on main, so the lookup is a consumer-side interface and EL wires the adapter.
- Risks, and how they are contained: a table that returns an unknown priority or a queue of another shape is refused, not coerced; the payload names are pinned by a Go test only (no contract schema, see the PR's [OPEN] 1).
- Tests added (REQ-TRU-006, REQ-AUD-001, INV-16, INV-21, REQ-SEC-004): examples, one rapid property, a source scan, and five real-database tests of the event. Four hand mutants killed (the `>=` floor, the raised flag, the floor branch, the queue shape check).
- Regression cases added: none (no bug fixed). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the T12 call site (anchors, `Prioritise`, `AppendSLAEvaluated`) once EL's `priorityrouting.Table` adapter and a production `Anchors` exist; EC-T05 and the time-skip test then close TRU-06.
- Open questions (Architect): the SLA_EVALUATED payload schema; where the case's current priority lives.
- Files to read first: `services/core/trust/clocks/routing.go`, `trust/recorder/sla_event.go`.
- Do not touch: noema#965 (EL's table).

# Session 2026-11-25 · TRU-06 (C1, SR's two findings on noema#977; A694, A660, A700)

## Session summary
- What changed: (1) `clocks.Prioritise` refuses a phase the routing does not list (`ErrInvalid`, the zero Evaluation) instead of answering NORMAL with no queue (A660: packcheck requires an entry for every SLA phase, so a gap means a table that cannot be trusted; A694). (2) `Writer.AppendSLAEvaluated` re-checks the evaluation before it appends: the owner queue is of the pack's shape, elapsed and remaining are not negative, a raise never ends at the lowest priority, and the times follow the payload schema's conditional rule (a clock not started names no start, deadline or remaining; any other phase names all three). Each is `ErrRequest`, before any write. `reroute` is derived from the queue by `Evaluation.Reroute()`, so it cannot disagree with it.
- Premises changed, not weakened: the clocks tests that said an unlisted phase is NORMAL now say it is refused (`TestAPhaseWithNoEntryIsRefusedAndNeverDefaultsToNormal`, the rapid property `TestRoutingIsDeterministicAndNeverLowersForAnyInputs`), and the not-started payload test lists its phase in the table.
- Tests added (REQ-TRU-006, INV-16): the refusal cases in `TestARequestThatIsNotAnEvaluationIsRefusedBeforeAnythingIsWritten` and `TestAnOwnerQueueOutsideThePacksShapeIsRefusedBeforeAnythingIsWritten`. Red `118811db` failed locally on all of them.
- Not done: no call site. noema#984 (the payload schema) must be on `main` before any call site is added (A700).

## Pre-work for the next agent
- Exact next step: after #984 merges, the T12 call site reads the generated payload type; EL's table adapter must list every phase (packcheck guarantees it).

# Session 2026-12-23 · TRU-06 · G2

## Audit (what `main` satisfied, what this adds)

| Item | On `main` before | Added here | Missing |
|---|---|---|---|
| Every clock is labelled SYNTHETIC | the clock contract's label; `trust/clocks` refuses any other | every recorded event is checked to carry the label | nothing |
| T12 evaluates the pack's clocks | `trust/intake/steps_t10_t12.go` | the routing of each clock, from the pack's priority routing | nothing |
| `SLA_EVALUATED` in the Record (REQ-TRU-006, REQ-AUD-001) | the payload contract and `Writer.AppendSLAEvaluated`, with no production caller | the caller: the clocks travel on the record request and are appended with the decision | nothing |
| The priority is raised, never lowered | `clocks.Prioritise` | the priority is threaded from clock to clock in one decision | the priority a case already has: no port and no evidence mapping gives it |
| The evaluated priority reaches the case | nothing | nothing | the pack's plan graph has no priority parameter; it needs a decision |
| EC-T05 benchmark case passes | no run | the behaviour, tested on a real database | the benchmark runner's driver, a separate pull request |

## Overlaps
- Stacked on noema#1658 (TRU-08), which wrote the place in `recorder.go` where the new call sits.
- `orchestrator/portadapters/trust/recorder.go`, `trust/intake/ports_t13_t15.go` and `trust/recorder/recorder.go` are also changed by noema#1583, #1586, #1588 to #1597, #1609, #1622, #1625, #1628, #1629 and #1637 (each touches one or more of them). `trust/intake/steps_t10_t12.go`: #1590, #1591.  noema#1657 (RES-02) touches the recorder, the adapter and four intake files. The edits here are one field or one call in each; the behaviour is in new files.

## Session summary
- What changed: T12 derives the priority and owner queue of each clock from the pack's own priority routing (`trust/intake/sla_evaluations.go`); the decision carries them to the Recorder; the Recorder appends one `SLA_EVALUATED` for each clock, after `POLICY_EVALUATED` and before `DECISION_MADE`, in the decision's transaction (`trust/recorder/sla_decision.go`). `cmd/core/compose_slapriorities.go` reads the routing from the pinned bytes.
- Why: REQ-TRU-006, REQ-AUD-001, PERD 23.5; A640, A660, A694, A1290, A1300. The payload is v1, unchanged.
- Risks, and how they are contained: a pack that declares a clock and pins no priority routing no longer gets a Clocks input (a named gap), and a routing that cannot route a phase ends the evaluation in UNKNOWN. Both fail closed (INV-16). The one pack that declares a clock pins a routing with all four phases.
- Tests added (REQ-TRU-006, REQ-AUD-001, EC-T05, EC-E16, INV-12, INV-16, INV-21): `trust/recorder/sla_decision_test.go`, `orchestrator/portadapters/trust/sla_evaluations_test.go` (both on a real database), `trust/intake/sla_evaluations_test.go`, `cmd/core/compose_slapriorities_test.go`.
- Regression cases added: none (no bug fixed). Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants: 19, each caught by a named test and restored. Recorder: the check removed, the append's error swallowed, the tenant, correlation, form and repeated-clock checks removed one at a time, only the first clock appended. Intake: the priority not threaded, a failed routing ignored, the evaluations not carried. Adapter: the evaluations dropped on each of its two paths. Composition: the routing not given to the adapter or to the clock set, the gap removed, the gap made to cover a pack with no clock, an unusable routing ignored, a pack left with the process's routing, the member not read from the set. Two of them survived at first; the refusal test now fails any append, and a test for a pack with no clock was added.
- Empty: no clock writes no event and needs no routing. Huge: not run; the number of clocks is the pack's, and the pack loader bounds the pack. Concurrent: four writers of one decision leave one event for each clock. Replayed: a retry writes none. A crash at each append (policy, each clock, the decision) leaves nothing.
- Wrong tenant or correlation: refused before any append. Wrong identity: the event is written by the Trust identity only; the principal is not in the payload.
- Try to break it: a clock crossing its boundary between a decision and its retry writes no second event, because the stored decision answers; a routing that lists fewer phases, another priority or a malformed queue ends in UNKNOWN and no routing is asked; a pack of a tenant's set never takes another pack's routing.
- Not run: CI at the head (no push from here), the EC-T05 benchmark case.

## Pre-work for the next agent
- Exact next step: the benchmark driver that moves a clock across its boundary, then the EC-T05 run.
- Open questions: (Architect) how the priority reaches the case, and where the priority a case already has is read; (Architect) confirm that within one decision a later clock's event carries the higher priority reached before it; (Steward) OD-P-116 can be closed, its contract file has merged; (Founder) OD-P-218 is undecided, so v1 is kept.
- Files to read first: `trust/intake/sla_evaluations.go`, `trust/recorder/sla_decision.go`.
- Do not touch: the payload contract, the pack's clocks and its routing table.

# Session 2026-12-24 13:00 WAT · TRU-06 · G2: SLA_EVALUATED without the queue and the priority (A1862, A1887)

## Session summary
- What changed: noema#1674 now writes `sla-evaluated-payload.v2` at record-event 4.12 and nothing else. The contract and the writer are in noema#1688, merged into this branch; the decision path here is unchanged. This section replaces what the section of 23 December says about payload v1 and OD-P-218: that decision is made (A1862).
- Why: a Record event is permanent, and the queue and the priority are the pack's routing. They leave the payload before the first event is written.
- Risks, and how they are contained: the routing could reach the Record by another event of the same decision. The new test reads every event the write appends, for an ALLOW and for an ESCALATE, and finds neither queue.
- Tests added (REQ-TRU-006, REQ-AUD-001): `TestNothingADecisionRecordsHoldsTheRoutingOfItsClocks`; the two tests that compared the payload with version 1 now compare it with version 2.
- Regression cases added: that test. Debt entries: none. Conflicts raised: none.
- Not changed: T12 still derives each clock's priority and queue from the pack and still ends in UNKNOWN when the pack cannot route a phase (A640, A660). Nothing downstream reads that result now: it is not recorded, and the pack's plan graph has no priority parameter.

## Adversarial QA
- Hand mutants, each caught: the event payload given the priority again; the writer at 4.11; a clock dropped from the write.
- Retry, four concurrent writers, a crash at each append, another tenant's or correlation's clock: the tests of 23 December run unchanged on the new payload.

## Pre-work for the next agent
- Exact next step: SR2 reads the final green head (A1887). noema#1658 and noema#1688 merge first.
- Open questions (Architect): with the routing no longer recorded, does T12 keep deriving it, or does that wait for the change that carries a priority to the case? It is kept meanwhile (the safer reading: it fails closed and changes no behaviour).
- Files to read first: `trust/recorder/sla_event.go`, `trust/clocks/routing.go`.
- Do not touch: `sla-evaluated-payload.v1.json`.

# Session 2026-12-24 15:00 WAT · TRU-06 · G2: the priority and the queue leave Trust (A1975)

## Session summary
- What changed: T12 keeps each clock with its phase and derives nothing else. `trust/clocks/routing.go` (Prioritise, PriorityLookup, Entry, Evaluation), `trust/intake/sla_evaluations.go`, `cmd/core/compose_slapriorities.go`, `compose_escalationqueue.go` and `compose_slaphase.go` are gone; the last two were never wired. The Recorder takes a `clocks.Status`. A pack with clocks no longer needs a priority routing member.
- This replaces what the two sections above say about priorities. The question they leave open for the Architect is answered by A1975.
- Why: who takes a matter, and how fast, is the enterprise's business (A1854).
- Risks, and how they are contained: a pack that pins no routing now gets a Clocks input where it had a named gap. That is wanted: a phase needs no queue. A clock that cannot be used still ends the evaluation in UNKNOWN before the pack is asked anything.
- Kept on purpose: `cmd/core/compose_escalation.go` and `platform/priorityrouting`. They are the old escalation path, which plans a route write and needs a queue. A1893 says that path waits for EXE-18 and its parity tests; removing the queue here would stop every escalation in the core before the handoff replaces it. EXE-18 removes both.
- Tests added (REQ-TRU-006, REQ-AUD-001, EC-T05, INV-14, INV-16): `trust/intake/clock_phase_only_test.go`, `cmd/core/compose_clocks_phase_test.go`, `trust/clocks/event_test.go`.
- Tests removed with the code they tested: the routing table, the priority threading and the two unwired queue readers. The payload tests moved to `event_test.go`.
- Regression cases added: `TestTrustHoldsNoQueueAndNoPriority` reads every Go file under `trust/`. Debt entries: none. Conflicts raised: the build list also names `cmd/core`; A1893 holds the part above.

## done_when
| Item | Shown by | Missing |
|---|---|---|
| EC-T05: a clock crosses its boundary | `TestTheBoundPacksClockCrossesItsBoundaryAtItsOwnDeadline` (the pack's own clock, limits and anchor), `TestAClockIsEvaluatedAndItsPhaseRoutedWithNoQueueOrPriority`, `TestEachEvaluatedClockIsOneSLAEvaluatedOfTheDecisionInTheContractsForm` (real PostgreSQL) | the benchmark run of `pol_sla_boundary` (BEN-33) |
| Every clock is labelled SYNTHETIC | `TestEveryClockOfTheBoundPackIsLabelledSynthetic`; the Recorder refuses a clock with no label | nothing |

## Adversarial QA
- Hand mutants, each caught and restored: the clocks not kept for the Record; an unusable clock skipped; a priority back in the payload; the deadline off by one second; the label not checked by the Recorder; a routing member needed again. A seventh (an anchor before 1970 accepted) survived at first; `TestAnAnchorBeforeTheEpochIsNoAnchor` now catches it.
- Clock jump back: an anchor after now is refused. Replay, four writers, a crash at each append, another tenant: the tests of 23 December run on the new type.

## Pre-work for the next agent
- Exact next step: when EXE-18 retires the old escalation path, delete `platform/priorityrouting` and `escalationQueues` with it.
- Open questions (owner): none.
- Files to read first: `trust/intake/steps_t10_t12.go`.
- Do not touch: `sla-evaluated-payload.v1.json`.
