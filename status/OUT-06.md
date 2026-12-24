# Status · OUT-06 · verification of a governed write by the read credential, slice 1: the verdict from find_effect (Core Engineer 2)

Updated 2026-12-10. All data is SYNTHETIC. State: slice 1 built; slice 2 (the effect-finding writer, A1091) built and pushed, stacked on noema#1476; slice 3 (post-remedy watch, incident, exposure release) not built, blocked on the decisions listed in the 2026-12-10 section.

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


# Session 2026-12-10 · OUT-06 · slice 2 (A1091)

## Session summary
- What changed (PR links): branch `feat/OUT-06-effect-finding-writer`, stacked on noema#1476 (`feat/REC-16-chain-writer-v4`, the chain writer that accepts record-event v4, every minor). The PR is C2's to open. (1) New package `outcome/effectfinding`: `Writer.Record` reads `find_effect` through the `EffectReader` port (no adapter import), runs `effectverify.Decide`, appends one `VERIFICATION_READ` of schema_version 4.2 whose payload is exactly the contract's `EffectFindingPayload`, and records the slot finding in the same transaction; it returns the verdict. (2) `outcome/store.FindingStore`: the Postgres side (event first, then `effect_slot_record_effect_finding` naming the event; one transaction; a duplicate finding id is `ErrAlreadyRecorded`; `Find` reads the verified chain as `record_read`). (3) `effectverify.Decision` gains `Answer` (the answer Outcome believes). (4) `adapters/outcome_e2e/effect_finding_recovery_test.go`: `recovery.RecordFindings.Latest` reads what the writer wrote from a real chain.
- Why: A1091 (the order), A1090, A1047, A888, A945, A1013; REQ-VER-006, REQ-VER-008, REQ-AUD-001; INV-04, INV-07, INV-37, INV-38; EC-E16, PERD 32.4. Recovery must stop escalating when an absence is proven and must still escalate on NOT_YET_KNOWN, FOUND, an early absence, no finding, or a finding about another write.
- Risks, and how they are contained: a P0 path (Outcome, Record). The horizon and the settle window come from the request (the qualification record and the pack) and have no default: a missing one is `ErrNoInFlightHorizon` or `ErrNoSettleTime` before any read. A proven absence is written only for an answer of absence read strictly after the horizon and the settle window (an exhaustive table); an early absence or FOUND is recorded as NOT_YET_KNOWN; a failed, undated, future or stale read writes nothing, so recovery finds no absence. The package has no receipt, acknowledgement, write response or credential field (a reflection test) and imports no power, adapter, provider or database package (a test). The event is appended first; if the append or the slot finding fails, nothing is stored (real-chain tests).
- Tests added (REQ-VER-006, REQ-VER-008, REQ-AUD-001, INV-04, INV-07, INV-37, INV-38, EC-E16): `outcome/effectverify/answer_test.go`; `outcome/effectfinding/writer_test.go` (faults lying_ack, status_lag, timeouts and classified read failures, duplicate delivery, a lost race, a finding that cannot be recorded, a request that is not well formed, zero numbers); `outcome/store/finding_test.go` (every event asserted for type, emitter, actor, schema_version in the column and in the signed body, object_ref, correlation, payload members and hash, order, `chain.Verify`; atomicity both ways; an APPLIED slot; the wrong tenant and the wrong login; no rollback limit); `adapters/outcome_e2e/effect_finding_recovery_test.go`.
- Regression cases added: none for a defect. Two tests of this session were corrected in the green commit because the red setup was wrong, not the behaviour: the settle-window test moved the dispatch instead of running the manual clock backwards, and the payload hash test and the float lint use `json.Number`. Debt entries: none. Conflicts raised: six (below).

## What is not done, and the conflicts that stop it
Nothing below was invented; each item stopped on a decision (AGENTS section 14).

1. **Payloads of POST_REMEDY_WATCH_OPENED, POST_REMEDY_WATCH_CLOSED, INCIDENT_OPENED, EXPOSURE_RELEASED and EXPOSURE_RECORDED are undefined.** `contracts/schemas/record-event.v4.json` defines payloads for EffectSlotReserved, EffectSlotDispatched and EffectFinding only (description, lines 5 and 752 to 808); v5 repeats that (`record-event.v5.json`, `$defs`); `contracts/README.md:466` says "The payload of each event is not decided by A879 and is not defined here". Decision needed: the five payloads (a contract change, AGENT-15).
2. **The emitter of each is not decided.** v4 says "Which service identity writes each is a rule of the writing code and its tests" and A879 gives one writer per event by occasion, not by identity. Decision needed: the identity (`core-outcome` or `core-trust`) for each.
3. **`exposure_release` and `exposure_record_late` are granted to `trust_rw` only** (`migrations/0052_exposure_meter.sql:190, 221`, kept by `0063_exposure_unit.sql:200, 234`). Outcome's login cannot call them. Fixing it is a migration, or the calls belong to Trust. Decision needed: who calls them.
4. **No table holds an incident or a post-remedy watch** (no migration creates one), and OUT-03 (durable watches) is Backlog. The watch and the incident have nowhere to be stored.
5. **A FOUND finding does not settle the slot.** `effect_slot_settle` (UNKNOWN to APPLIED) would write EFFECT_SLOT_APPLIED, whose payload is undefined (item 1). The writer records EFFECT_CONFIRMED and leaves the slot UNKNOWN; a release stays refused (A1026).
6. **The verdict is returned, not stored.** No `VERDICT` event or `outcome_verdict` row is written by the writer: a verdict row needs a receipt and the transaction of `outcome_record_verdict`, which this path does not have. The caller (the verifier or the watch, composed after G1, A970) stores it.

Smaller decisions, taken on the safer reading and open for review: (a) the writer decides `Matches` for a FOUND effect by comparing the found effect's command with `Request.ExpectedCommand`; an empty one is "cannot be evaluated" (UNKNOWN, PREDICATE_UNKNOWN), still FOUND on the Record. (b) A replayed read returns the first delivery's finding and no verdict: the payload does not hold what the verdict rests on. (c) The upper bound of the in-flight horizon is the qualification record's (the contract says "checked where the finding is written"); the writer rejects a negative value and one a Duration cannot hold, and writes no other limit (a number there would be a threshold, AGENT-16). The loader of the qualification record must check its range. (d) A NOT_YET_KNOWN has no slot finding and so no unique key: two simultaneous deliveries of one read could append two such events; harmless, and the only duplicate the store cannot refuse. (e) `FindingStore.Find` reads and verifies the whole chain of the tenant, the same cost as recovery's own read. (f) The writer writes record-event v4 minor 4.2; v5 exists (PCK-07) but the chain writer writes v4 (REC-16).

## Pre-work for the next agent
- Exact next step: decide items 1 to 4 (Architect), then slice 3 can be built: the payloads first (a contract change with its migration note), then the writer of each event, with the watch and incident storage (OUT-03 or a migration). Composition: the writer is composed by nothing; its caller supplies the settle window (the pack), the in-flight horizon (the connector's qualification record), the watch deadline and the slot key and epoch of the write, and must put an `evr_` read id on every delivery of the same read.
- Open questions (owner): items 1 to 6 above (Architect); whether a FOUND should settle the slot and by whom (Architect).
- Files to read first: `outcome/effectfinding/README.md`, `outcome/effectfinding/writer.go`, `outcome/store/finding.go`, `execution/recovery/findings.go`.
- Do not touch: `execution/recovery`, the migrations 0049 to 0063, `record-event.v4.json`.



# Session 2026-12-10 · OUT-06 · slice 3 (A1113 Outcome row)

## Session summary
- What changed (PR links): branch `feat/OUT-06-watch-incident-emitters` (the integration branch `integ/rec18-writer-out06` merged with `feat/OUT-07-watch-incident-tables`, migration 0064). The PR is C2's to open; its base is the integration branch. New package `outcome/postremedy`: `Writer.OpenWatch` appends `POST_REMEDY_WATCH_OPENED` and calls `post_remedy_watch_open` in one transaction; `Writer.CloseWatch` closes with `NO_LATE_SUCCESS` (only at or after `closes_at`, and with no slot finding that says the original exists) or `LATE_SUCCESS` (appends `INCIDENT_OPENED`, calls `incident_open`, appends `POST_REMEDY_WATCH_CLOSED` naming the incident, calls `post_remedy_watch_close`, all in one transaction). All events are written as `core-outcome`, record-event.v4 minor 4.4. The verdict compose-and-store part of the A1113 row already exists (`outcome/store.RecordVerdict`) and is not rebuilt.
- Why: A1113 (Outcome row), A1115, A893; REQ-VER-007, REQ-AUD-001, REQ-SEC-004; INV-37, INV-11, INV-12, INV-38; AGENT-08, AGENT-16; EC-E16, PERD 32.4.
- Risks, and how they are contained: a P0 path (Outcome, Record). The window has no default (a nil or zero window is `ErrNoWindow`). Time is read once from the injected clock per call and pinned into every event and check. A failed append or table call leaves nothing (real-chain tests, a forced append failure at each step). A replay writes nothing twice (an open of the same decision, a close of a closed watch); two simultaneous closers write one close. A late success is proven from the database and the verified Record, never from the caller's word. The package imports no Trust, Execution, adapter, provider, workflow or orchestrator package and writes no table directly (a boundary test). It does not import `trust/exposure` and calls no exposure function.
- Tests added (REQ-VER-007, REQ-AUD-001, INV-37, INV-11, INV-12, INV-38, EC-E16): `outcome/postremedy/open_test.go`, `close_test.go`, `boundary_test.go`, `magnitude_test.go`, on a real migrated database over a real signed chain. 32 hand mutants of the package were run; all were killed.
- Regression cases added: none for a defect. Debt entries: none. Conflicts raised: six (below).

## What is not done, and the conflicts that stop it
1. **What opens a watch is not decided, and nothing is composed.** `OpenWatch` takes the decision, slot key, epoch, grant, `opens_at` and the window from its caller. The likely trigger is a remedy grant dispatched while the original's slot is UNKNOWN. `cmd/core` is not touched. Decision needed (Architect): the trigger, the owner of the window (the pack), and the composition.
2. **What closes an incident has no event** (`status/OUT-07.md`). An incident stays OPEN and its room stays taken. This writer does not close incidents.
3. **No function can write the finding that proves a late success.** With 0049, 0059 and 0062, `effect_slot_record_effect_finding` refuses a finding for a RELEASED epoch, and A1026 refuses a release after any confirmation, so the finding "the original exists" at an epoch below the remedy's cannot be written. Safer reading in `CloseWatch`: it requires a slot finding row (same slot key, epoch below the remedy's, `EFFECT_CONFIRMED`, `read_ref` equal to the event named) and the verified Record's `VERIFICATION_READ` of `core-outcome` with the finding id as `object_ref` and the answer `FOUND`. The tests plant the row as the database owner. Decision needed (Architect): where a late finding is recorded.
4. **Realised exposure above the reserved magnitude.** The incident's unit and magnitude must equal Trust's `EXPOSURE_RESERVED` of the remedy's decision on the verified Record; any other is `ErrNotReserved`. Trust's `exposure_record_late` keeps the reserved magnitude. Decision needed (Architect): what a realised magnitude above the reservation does.
5. **schema_version 4.4 against 4.0.** The events are written as "4.4", the minor that defines their payloads; the chain writer accepts any 4.x. The 4.4 minor is [REC] (OD-P-184).
6. **Binding of the watch id in the event.** `object_ref` is the watch id (`prw_`) or the incident id (`inc_`); Trust reads the payload, not `object_ref`. A replay of `OpenWatch` is found through the verified Record (a full chain read, as `FindingStore.Find` does) because migration 0064 has no by-decision reader. Migration number 0064 is a claim (A34) and may be renumbered by the later PR.

Not built: the sweeper that finds due watches, durable watches (OUT-03), and any Trust hand-off beyond the Record. Not verified: an end-to-end read by Trust's real driver (not imported); only the payload shapes were matched through the generated strict types.

## Pre-work for the next agent
- Exact next step: decide items 1 to 4 (Architect). Then compose the writer (the trigger, the window from the pack, the sweeper for due watches), and read the three events with Trust's `exposure` driver in one end-to-end test.
- Open questions (owner): items 1 to 6 above (Architect).
- Files to read first: `outcome/postremedy/README.md`, `outcome/postremedy/close.go`, `outcome/postremedy/record.go`, `migrations/0064_post_remedy_watch_and_incident.sql`, `status/OUT-07.md`.
- Do not touch: the migrations 0049 to 0064, `record-event.v4.json`, `trust/exposure`.


# Session 2026-12-10 · OUT-06 · slice 3 round 3 (A1129, A1132, A1133, A1134, A1147; Outcome side)

## Session summary
- What changed (PR links): branch `feat/OUT-06-watch-incident-emitters` (merged `integ/rec18-writer-out06` and the final 0064 of `feat/OUT-07-watch-incident-tables`); the PR is C2's to open. `outcome/postremedy`: `OpenIncident` is its own exported operation, run in the transaction that closes the watch with LATE_SUCCESS (A1129); `CloseWatch` NO_LATE_SUCCESS is refused with `ErrIncidentOnWatch` when the verified Record holds an incident, and the database refuses it too (an incident and such a close that race never both commit); the LATE_SUCCESS close writes `evidence_hash`, the `payload_hash` of the verified chain row of the read it rests on, and no slot finding row is written or required (A1133); `ErrNotReserved` and the check against Trust's reservation are gone: the incident records the full realised magnitude (A1134); `OpenIn` writes the watch in the caller's transaction, with a required `FirstRead` (no default): when it finds the original the incident opens at once and the watch closes LATE_SUCCESS in the same transaction (A1147). `outcome/store`: `Store.Watcher` opens the watch after the VERDICT event of an ACHIEVED verdict, never for another verdict (A1132); `FindingStore.Watcher` opens it after a FOUND finding that made the remedy ACHIEVED (A1147, A985 path). `verifier.RemedyWatch`/`OriginalRead` (mirror types: the verifier cannot import postremedy), `effectfinding.Request.RemedyWatch`.
- Why: the rulings above; REQ-VER-006, REQ-VER-007, REQ-AUD-001; INV-37, INV-11, INV-38, INV-14; EC-E16, PERD 32.4.
- Risks, and how they are contained: a P0 path (Outcome, Record). A watch that fails to open fails the verdict or finding that carries it (one transaction; tested at every append and with a refused database call). The store opens a watch for an ACHIEVED verdict only, decided by the store from the verdict, not from the Write alone (every other verdict value is tested). A store asked for a watch with no Watcher stores nothing. No contract, no migration (0049, 0059, 0062, 0064 untouched) and no other power's code is changed. The events take their schema_version from `contracts.EventMinor(type)`; `record/chain/writer_versions_test.go` declares the writer.
- Tests added (REQ-VER-006, REQ-VER-007, REQ-AUD-001, INV-37, INV-38, EC-E16): `postremedy/first_read_test.go`, `incident_test.go`, `close_test.go`, `boundary_test.go`; `store/remedy_watch_test.go`; `verifier/remedy_watch_test.go`; `effectfinding/remedy_watch_test.go`; `record/chain/writer_versions_test.go`.
- Regression cases added: the required A1147 (a) test, `TestTheOriginalsLateSuccessBeforeTheWatchOpensIsCaughtByTheFirstReadAndTheRoomIsNeverReleased` (store) and `TestAFirstReadThatFindsTheOriginalOpensTheIncidentAtOnceAndTheRoomIsNeverReleased` (postremedy). Debt entries: none.
- Conflicts raised: see the report to C2 (below).

## Findings and gaps
1. **Where the remedy's verdict becomes ACHIEVED on the A985 path.** `effectfinding.Writer.Record` (`effectfinding/writer.go`, the `effectverify.Decide` call) computes ACHIEVED for a FOUND finding whose effect is the expected command. It stores no verdict row. No non-test Go on this branch calls `effect_slot_settle` (UNKNOWN to APPLIED); only migrations and database tests do. So the slot stays UNKNOWN after the finding, and the watch is opened in the finding's transaction (`FindingStore.write`, after the slot finding). The DB accepts a watch on an UNKNOWN or APPLIED slot. The settle call itself is outside this task.
2. **Not wired.** `cmd/core` is out of scope: nothing builds `Store.Watcher` or `FindingStore.Watcher`, and nothing supplies `verifier.Request.RemedyWatch` or `effectfinding.Request.RemedyWatch` (the first read of the original, the window from the pack, the remedy's slot, grant and decision). Those callers are NOT wired.
3. **The binding of a late read to the original's slot is the Record alone.** `EffectFindingPayload` has no slot reference; the late read is bound by tenant, `core-outcome`, FOUND, the finding's id and its position after the watch's opening. A forged FOUND could only keep the room taken, never release it.
4. **A safer-reading addition:** a late read from BEFORE the watch opened is refused (`ErrNoLateSuccess`); the first read the watch itself writes is the evidence when it finds the original.
5. **(c) The release of an absent remedy's room is not ruled and nothing here does it (OD-P-188).**
6. `record/chain/writer_versions_test.go`: a `versionFromTable` flag on the declared writers, in the EXE-14 style; EXE-14's own hunk (not merged) may conflict textually on merge.

## Pre-work for the next agent
- Exact next step: compose the stores in `cmd/core` (the watcher on Outcome's login, the first read of the original taken with `FindEffect` for the original's key, the pack's window); name the event that closes an incident (OUT-07); settle the slot on a FOUND finding (A985).
- Open questions (owner): items 1 to 3 above (Architect).
- Files to read first: `outcome/postremedy/README.md`, `outcome/store/remedy_watch.go`, `outcome/store/remedy_watch_test.go`.
- Do not touch: the migrations 0049 to 0064, `record-event.v4.json`, `trust/exposure`.

# Session 2026-12-11 10:30 WAT · OUT-06 (A1167, A1170; main merged, #1490 retargeted to main per A1149)

## Session summary
- What changed (PR links): #1490. A1149: merged `origin/main`, base now `main`. A1167: the finding writer calls `effect_slot_settle` in the finding's transaction only for an EFFECT_CONFIRMED finding of a slot the caller read as UNKNOWN (`Request.SlotWasUnknown`, `Write.Settle`); an EFFECT_ABSENT_CONFIRMED finding is stored and settles nothing (A1170: the slot keeps its state, DISPATCHED or UNKNOWN); no call for anything else; a false claim is refused by the database and rolls the finding and its event back.
- Why: rulings A1149, A1167, A1170.
- Tests added: `store/finding_settle_test.go` (five tests; red `4e8bbd9d2`, local, A770).
- Debt entries: none. Conflicts raised: none.
- **Not done: A1156** (cmd/core composes Outcome's watcher and Trust's driver, /readyz lists both; a replayed finding returns the stored verdict and opens a missing watch). No due-watch sweeper exists in Outcome, the window and the sweep period are settings no ruling gives (AGENT-16), and the verdict store has no reader by correlation.

## Pre-work for the next agent
- Exact next step: callers of `effectfinding.Writer` must set `SlotWasUnknown` from the slot's own row (Outcome's login cannot read `effect_slot`).
- Files to read first: `outcome/store/finding.go` (`write`), `outcome/effectfinding/writer.go`.
- Do not touch: 0059.


# Session 2026-12-11 15:00 WAT · OUT-06 (round 4: A1177, A1182)

## Session summary
- What changed (PR links: #1490): main merged in (A1177; `writer_versions_test.go` kept both declared writers). A1182, EL finding 1 of #1487: the watch opens at the instant of its opening Record event. New migration `0066_post_remedy_watch_opens_at.sql` (a second guard trigger, `post_remedy_watch_opening_instant`, on INSERT); Outcome's writer takes the instant from its own clock, to the millisecond, and `OpenRequest` and `verifier.RemedyWatch` no longer carry an opening instant; a replay compares the window's length, not its instants.
- Why: A caller that named `opens_at` could choose a window that was already over and close the watch with no late success at once; Trust would release the room on that event.
- Risks, and how they are contained: `closes_at` is still the caller's; its length is the pack's `late_arrival_watch_ms` (A1187) and the database cannot read a pack, so SR rules on any further binding. The migration number is a claim (A34): 0065 is TRU-17's and unmerged.
- Tests added (REQ-VER-007, INV-37): `TestAWatchOpensAtTheInstantOfItsOpeningEvent` (three off instants refused, 23); `TestOpenWatchTakesItsInstantsToTheMillisecond` now sets the clock, not the request; the "opens at another instant" conflict case of `TestOpenWatchReplayWritesNothingTwice` is gone with the member it tested.
- Regression cases added: the red commit `08c3ebdf0` (local failure recorded in its message, A770).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: A1156 and A1187 (the watcher's composition, the verdict reader by correlation and the window from the pack's `late_arrival_watch_ms`) are a separate stacked PR.
- Open questions (owner): whether the window length needs a database binding beyond the writer (SR).
- Files to read first: `migrations/0066_post_remedy_watch_opens_at.sql`, `outcome/postremedy/writer.go` (`validate`, `openedAlready`).
- Do not touch: `0064` (merged).

# Session 2026-12-11 18:30 WAT · OUT-06 (A1194, A1198, A1200)

## Session summary
- What changed (PR: the closes_at PR, base main): migration 0067. `post_remedy_watch_open` takes a window in milliseconds; the database computes `opens_at` (the opening event's instant) and `closes_at = opens_at + window_ms`, reads no clock, and refuses a window of zero or less, an opening event that is not a POST_REMEDY_WATCH_OPENED, and an opening event earlier than the remedy's dispatch event. Outcome's writer passes `OpenRequest.WindowMS` as it is (A1207 (10): the request and `verifier.RemedyWatch` carry milliseconds, `WindowMS`, so a window that is not a whole second is kept whole). `record_event_lookup_by_object` is new.
- Why: A1194, A1198 (a new migration in its own PR, since #1490 merged), A1200 (no `now()`).
- Risks, and how they are contained: Tier 1 migration. The order named #1490; #1490 had merged, so this is a new migration as A1198 says. The "remedy's dispatch event" is read as the latest DISPATCH_ATTEMPTED whose object_ref is the slot's grant. A remedy with no such event is refused.
- Tests added (REQ-VER-007, REQ-AUD-001; INV-37, INV-21): `platform/db/post_remedy_watch_closes_at_test.go`, two in `outcome/postremedy/open_test.go`. The existing watch tests call the new function with a window and their worlds put a DISPATCH_ATTEMPTED on the Record.
- Regression cases added: red commit `0bf573367`.
- Debt entries: none. Conflicts raised: the order text and A1198 differ on where the change lands; A1198 is committed and was followed.

## Pre-work for the next agent
- Exact next step: SR and one independent role read of 0067. Renumber if 0065 merges first or the number is taken.
- Open questions (Architect): none. The window is `window_ms` end to end (A1207 (10)); the stacked PRs (#1506) that name `WindowSeconds` follow when they merge this one.
- Files to read first: `migrations/0067_post_remedy_watch_closes_at.sql`, `outcome/postremedy/writer.go` (`openIn`).
- Do not touch: `0064`, `0066`.

# Session 2026-12-11 20:00 WAT · OUT-06 (A1217, replaces A1211's window wording)

## Session summary
- What changed (PR: #1508): migration 0067 rewritten (unmerged, so no forward-only issue). `post_remedy_watch_open` takes neither `window_ms` nor `closes_at` and copies `opens_at` and `closes_at` from the opening event's payload in the Record; refusals: `closes_at` not later than `opens_at`, no or malformed times (the Timestamp shape is matched before the cast: `timestamptz` reads `tomorrow` and `now`, which would read the clock), a row whose times differ from the event's (a second guard trigger, whoever inserts), and the two of A1200 kept (not a POST_REMEDY_WATCH_OPENED; opening before the remedy's dispatch or none on the Record). The named index `record_event_type_object_idx (tenant_id, event_type, object_ref)` is added (A1211, kept by A1217). The writer already wrote both times in the event; it no longer passes the window.
- Why: A1217. The window is Outcome's, computed once from the manifest-verified pack value (A1187) and signed into the Record; the database copies it, so a replay gives the same watch (INV-21).
- Risks, and how they are contained: Tier 1 migration. The payload column is read as the Record's (its hash is in the signed body; chain verification, not this function, proves the column). The dispatch guard compares the payload's `opens_at` (the watch's own start) with the dispatch event; 0066's guard (opens_at is the event's own instant) is kept, so in the writer's output the two coincide. No contract change: record-event.v5 `PostRemedyWatchOpenedPayload` requires both times (read: `contracts/schemas/record-event.v5.json`).
- Tests added (REQ-VER-007, REQ-AUD-001; INV-37, INV-21): `platform/db/post_remedy_watch_closes_at_test.go` (copy, no window or instant callable, closes not later than opens refused, no or malformed times refused, a row with other times refused whoever writes it, dispatch guards, the named index); the test world's opening event carries the payload. Disclosed edits: the window cases of `TestAWatchHasAWindowAndOneRemedyHasOneWatch` moved to the new file (renamed `TestAMalformedWatchIdIsRefusedAndOneRemedyHasOneWatch`); two tests build the event with the window instead of passing it.
- Regression cases added: red commit `5961e170b` (local failure recorded in its message).
- Debt entries: none. Conflicts raised: none (A1217 replaces A1211's wording; recorded in `DEC-2026-12-11-ruling-a1217`).

## Pre-work for the next agent
- Exact next step: SR and one independent role read of 0067. Renumber if the number is taken (the first of #1501 and #1488 to merge keeps 0065; this file follows it). #1506 merges this PR's `WindowMS` change after #1508 merges.
- Open questions (Architect): none.
- Files to read first: `migrations/0067_post_remedy_watch_closes_at.sql`, `outcome/postremedy/writer.go` (`openIn`).
- Do not touch: `0064`, `0066`.

# Session 2026-12-12 09:00 WAT · OUT-06 (F1 of the read of 0067; C1, a follow-up of #1508 by the Founder's order)

## Session summary
- What changed (PR: #1509): migration 0069 replaces `post_remedy_watch_event_times()` so the opening event a watch copies its window from must name this remedy's watch, decision, slot and grant (JSON strings equal to the row's). C2 owns 0067 and its test; both are untouched and C2 was told on #1508 before the work started.
- Why: F1 of the independent read of 0067: the event was bound to the watch by type and tenant only, so one remedy's event could give another its window.
- Risks, and how they are contained: Tier 1 migration. `CREATE OR REPLACE` of one guard function keeps the trigger, `ENABLE ALWAYS`, owner and privileges; the guard runs for any writer. The writer (`outcome/postremedy`) already writes the four members (the typed payload requires them), so the green path is unchanged.
- Tests added (REQ-VER-007, REQ-AUD-001; INV-37, INV-21): `platform/db/post_remedy_watch_opening_event_identity_test.go` (another remedy's event refused; each of four members wrong, missing, null or a number refused; a direct writer refused).
- Regression cases added: red commit `85614b17c`.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR and one independent role read of 0069 (not the author); renumber if 0069 is taken at merge.
- Open questions (owner): none.
- Files to read first: `migrations/0069_post_remedy_watch_opening_event_is_the_remedys.sql`, `migrations/0067_post_remedy_watch_closes_at.sql`.
- Do not touch: `0067`, `0064`, `0066`.
