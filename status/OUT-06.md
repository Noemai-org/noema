# Status · OUT-06 · verification of a governed write by the read credential, slice 1: the verdict from find_effect (Core Engineer 2)

Updated 2026-12-05. All data is SYNTHETIC. State: slice 1 red head pushed; green built (`Decide`, README), pushed 20 minutes or more after the red. Slices 2 and 3 (below) not started.

# Session 2026-12-05 05:00 WAT · OUT-06

## Session summary
- What changed: new package `outcome/effectverify` (pure decision from a find_effect answer to a verdict) and its tests. PR link: in the PR body (`feat/OUT-06-effect-verification`).
- Why: plan v1.36 OUT-06 (REQ-VER-006, REQ-VER-007), REQ-VER-008; INV-04, INV-37, INV-38, INV-19; faults `lying_ack` and `status_lag`; A859, A860. It adds no verdict, no reason and no enum value: it reuses the verifier's.
- Risks, and how they are contained: a P0 path (Outcome). The decision has no receipt, acknowledgement or write-response input (a reflection test) and imports no execution, trust, adapter or database package (a test). NOT_YET_KNOWN is never absence (a property test).
- Tests added (REQ-VER-006, REQ-VER-008, INV-37, INV-38): `outcome/effectverify/decide_test.go`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step (slice 2): the read port for `find_effect` on the integration contract (`integration-contract.v2`, #1162), run by the verifier under the read credential, with the VERIFICATION_READ records; the verdict uses `Decide`. Slice 3: the post-remedy watch, late original success, incident and exposure release (REQ-VER-007; needs the new Record event types of `record-event.v4`, CON-10, and TRU-17).
- Open questions (owner): the reason for NOT_YET_KNOWN at the deadline is INCOMPLETE_READ (an existing reason); a dedicated reason would be a new enum value (Architect; needs the docs registry first).
- Files to read first: `outcome/effectverify/decide.go`, `outcome/verifier/types.go`.
- Do not touch: the verifier's existing verdict tests.

# Session 2026-12-05 21:10 WAT · OUT-06 (order on noema#1186)

## Session summary
- What changed (PR links): noema#1186. (1) A missing settle time is no verdict: `Decide` returns `ErrNoSettleTime` and an empty decision (fail closed). (2) A FOUND or ABSENT_AUTHORITATIVE read from before the end of the settle window is treated as NOT_YET_KNOWN: PENDING_EXTERNAL until the watch deadline, UNKNOWN after it or with no usable deadline; it never gives ACHIEVED, NOT_ACHIEVED or a proven absence (it was UNKNOWN/INCOMPLETE_READ before). (3) A classified read failure keeps its cause: `ReadMalformed` is MALFORMED_READ, `ReadRefused` is READ_REFUSED, unavailable or unclassified is READS_EXHAUSTED; all UNKNOWN.
- Why: the Architect's order on noema#1186 (items "missing settle time means no verdict; evidence older than the settle window gives NOT_YET_KNOWN") and Codex's two P2s (4808642524, 4811893572).
- Risks, and how they are contained: two existing test cases changed their expected result because the order changes the behaviour (the pre-settle read was UNKNOWN, now NOT_YET_KNOWN); they moved to a new test, not deleted. Freshness (`MaxAge`) is unchanged.
- Tests added (REQ-VER-006, INV-04, INV-28, INV-37, INV-38): `TestEvidenceFromBeforeTheSettleWindowIsNotYetKnown`, `TestAMissingSettleTimeGivesNoVerdict`, `TestAClassifiedReadFailureKeepsItsCause`.
- Regression cases added: the three above. Debt entries: none. Conflicts raised: none. The "red core job": at the head `0ade644f` every `core` job was green; the red `core` job was the red head's, as intended.

## Pre-work for the next agent
- Exact next step: slice 2 reads the settle time from the pack's settle window and the dispatch time and passes it; a zero settle time returns `ErrNoSettleTime`, which the caller treats as a fault, never as a default.
- Do not touch: `verifier` (not changed here).


# Session 2026-12-07 · OUT-06 · A1013: the A945 horizon before an absence (Core Engineer 2)

## Session summary
- What changed (PR links): noema#1186. `effectverify.Input` gains `InFlightUntil` (the dispatch time plus the connector's `absence_conditions.in_flight_horizon_seconds`, computed by the caller as `SettleUntil` is) and `Decide` proves an absence only by a read strictly after it; at or before it the read is NOT_YET_KNOWN (PENDING_EXTERNAL until the watch deadline, UNKNOWN after). An absence with no horizon is `ErrNoInFlightHorizon`, no verdict (fail closed). FOUND and NOT_YET_KNOWN are unchanged.
- Why: A1013 (A945 sharpens A923): "The A945 horizon is checked by Outcome before it records an absence. C2 adds a test in #1186." The code did not check it: `Decide` compared the read only with the pack's settle window, and the package had no horizon input. So the horizon check had to be built, with its tests first (red head, then green).
- Tests added (A945, A1013; INV-37; REQ-VER-006): `TestAnAbsenceIsProvenOnlyByAReadStrictlyAfterTheInFlightHorizon`, `TestTheInFlightHorizonBoundsAnAbsenceOnly`, `TestAnAbsenceWithNoInFlightHorizonGivesNoVerdict`. The red head carries the field and the error as stubs so the tests compile and fail on behaviour.
- Regression cases added: the three above. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: slice 2 computes `InFlightUntil` from the dispatch time and the connector's qualification record (`connector-qualification-record.absence_conditions.in_flight_horizon_seconds`, on noema#1182) and passes it. A zero value for an absence is a fault, never a default.
- Open questions: the contrary-finding condition of A945 (no contrary finding between the absence and dispatch, inclusive) is a rule of the finding store and of the slot release (0059), not of `Decide`; not built here.
- Do not touch: `verifier`; any limit.
