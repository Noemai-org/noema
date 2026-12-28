# Status · OUT-07 · Outcome reads a generic target record (Core Engineer 2)

Updated 2026-12-05. All data is SYNTHETIC. State: red head pushed (tests and a stub); green built (the conversion at the read, `consistent` and `env` on `TargetRecord`), pushed 20 minutes or more after the red. Merges after G1 (A860: READY by Sun 6 Dec, merge on Mon 7 Dec after G1 passes).

# Session 2026-12-05 04:30 WAT · OUT-07

## Session summary
- What changed: tests first for `verifier.TargetRecord` (core keys plus pack-typed attributes), `Case.Target()`, `TargetRecord.Row()` and `Equal`, and a neutrality guard (the verifier's decision files name no vertical attribute). PR link: in the PR body (`feat/OUT-07-generic-target-record`).
- Why: plan v1.36 OUT-07 (N9), A859, A860; REQ-VER-001, REQ-VER-002; INV-04, INV-14, INV-19. A refactor of code the G1 path composes: no behaviour change, the verdict tests stay unchanged, merge after G1.
- Risks, and how they are contained: `consistent()` compares records field by field; `Equal` must cover every field and the attributes (a test). A row built from a converted case must equal the row built before (a test with the old construction copied in).
- Tests added (REQ-VER-001, INV-14): `outcome/verifier/target_test.go`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a `TargetReader` port beside `CaseReader`, for a pack whose target is not a case (PCK-08, the `tel` conformance pack), and pack-typed attribute kinds (today every attribute is an opaque reference). Neither is in this slice.
- Open questions (owner): how the pack types an attribute (Architect; the evidence descriptor lists field types for the case entity today).
- Files to read first: `outcome/verifier/target.go`, `verifier.go` (`env`, `consistent`).
- Do not touch: the verdict tests (`verifier_test.go`, `ten02_test.go`).

# Session 2026-12-10 08:30 WAT · OUT-07 (A7)

## Session summary
- What changed: A7 (neutrality register, PCK-07): `CaseReader`, `CaseQuery`, `CasePage` and the `Case` type become `TargetReader` (`FindRecords`), `TargetQuery`, `TargetPage` and `TargetRecord`; `caseEntity` becomes `Config.TargetEntity`, required, no default; `queryByTransaction` becomes `queryBySubject` with the stored value `BY_TRANSACTION` kept. The adapter converts: the case system's reader in `adapters/outcome_e2e` makes the owner queue an attribute. main merged (README conflict: main's version). Red commit first: the tests read target records and a test fails on any case term in the verifier's non-test code.
- Why: A1052, A1077; the register's A7 row. Behaviour is unchanged: the verifier, store and e2e tests keep their assertions.
- Risks, and how they are contained: callers outside this PR (the #1292 branch: `caseread.Reader`, `compose_verifier.go`) name `Cases`, `FindCases` and `verifier.Case`; they change in the same way when main merges into #1292 (named in the PR body).
- Tests added (REQ-VER-001, INV-14): the case-term guard and `TestNewRequiresTheTargetEntityFromConfig` in `target_test.go`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: on the integration branch (#1292) change `evidence/caseread` to return `verifier.TargetPage` from `FindRecords` and make `compose_verifier.go` pass `Targets` and `TargetEntity` (the pack's entity name).
- Open questions (owner): where the pack names the entity the reader serves (Architect; today the scope may hold more than one).
- Files to read first: `outcome/verifier/types.go`, `verifier.go` (`New`).
- Do not touch: the verdict tests' assertions.

# Session 2026-12-10 19:00 WAT · OUT-07 (A1115: the watch and incident tables)

## Session summary
- What changed (PR links): in the PR body (`feat/OUT-07-watch-incident-tables`, targets `main`). Migration `0064_post_remedy_watch_and_incident.sql`: the tables `post_remedy_watch` and `incident` (Outcome's), the helper `record_event_lookup`, the writers `post_remedy_watch_open`, `post_remedy_watch_close` and `incident_open`, the readers `post_remedy_watch_read`, `post_remedy_watch_list_open` and `incident_read`. Migrations README entry. Tests: `platform/db/post_remedy_watch_test.go`, `incident_test.go`.
- Why: A1115 (storage for the post-remedy watch and the incident, `tenant_id`, NOT NULL, named indexes, no cascade, the tenant guard test), with SR's three conditions of docs#314 (forced row-level security by tenant, REVOKE ALL FROM PUBLIC, no update or delete path that closes a watch or an incident without a Record event). REQ-VER-007, REQ-AUD-001, REQ-SEC-004; INV-37, INV-11, INV-12.
- Risks, and how they are contained: Tier 1 migration, needs SR's read and one independent role read (EL or C1). Read first: the guard triggers `post_remedy_watch_guard` and `incident_guard` (the rule is on the table, not only in the functions), then the policies and grants (no role holds any privilege on either table; policies are for the owner's definer functions only; EXECUTE for `outcome_rw` alone), then the three writers. `record_event_lookup` reads the Record for the triggers: owned by `record_append`, EXECUTE for `noema_migrator` alone, the tenant from `record_login_tenant`. The number 0064 is a claim (A34): no open pull request adds a migration above 0063 (scanned 10 Dec 2026 at the push); the later pull request renumbers, and the upgrade test finds the file by name.
- Tests added (REQ-VER-007, REQ-AUD-001, REQ-SEC-004, INV-37, INV-11, INV-12): see the PR body; 22 hand mutants of the migration, all killed (`out07_mutants`).
- Regression cases added: none (no defect).
- Debt entries: none.
- Conflicts raised: **CONFLICT, who closes an incident and with which event (decision required, Architect).** A1113 says "the room stays taken until the incident closes" and lists no event that closes one; `record-event.v4` has `POST_REMEDY_WATCH_OPENED`, `POST_REMEDY_WATCH_CLOSED` and `INCIDENT_OPENED` and no closing event for an incident; no ruling names a writer or a payload. Stopped, as ordered: the `incident` table has the state OPEN only (check `incident_state_check`), no closing column, no closing function, and refuses every UPDATE, DELETE and TRUNCATE. Options: (a) a new event type `INCIDENT_CLOSED` written by Outcome (a contract change: record-event.v4 minor, then a migration adds `closed_at`, `closed_event_id`, the CLOSED state and `incident_close` on the pattern of the watch); (b) an incident closes by an event Trust writes (then Outcome's table is not the place); (c) an incident never closes in the POC (the exposure room stays taken). Safer reading applied meanwhile: an incident never closes, so the room stays taken (fail closed).

## Pre-work for the next agent
- Exact next step: when a ruling names the closing event, a migration after this one adds the closed state of `incident` and its closing function, with the same guard; then the Outcome code (not in this task) calls the writers in the transaction that appends the Record event (append first, then the function, one transaction). Bind the closing event to its watch by a member of its payload or by `object_ref` once record-event.v4 minor 4.4 (OD-P-184, [REC]) defines it.
- Open questions (owner): the incident's closing event (Architect); the payload members and `object_ref` of the three events (OD-P-184).
- Files to read first: `services/core/migrations/0064_post_remedy_watch_and_incident.sql` (header), `platform/db/post_remedy_watch_test.go`.
- Do not touch: merged migrations; the Record tables' policies.

# Session 2026-12-10 21:30 WAT · OUT-07 (A1129, A1133, A1134, A1147 (a): the database side)

## Session summary
- What changed (PR links): in the PR body (#1487, `feat/OUT-07-watch-incident-tables`). Migration 0064 edited in place (unmerged; the number is still a claim, A34: main has no 0064 at this push). (1) A1129: a watch that has an incident never closes with NO_LATE_SUCCESS and closes only with LATE_SUCCESS naming it, in the guard triggers of both tables (any writer); `incident_guard` locks the watch row and refuses an incident unless the watch is OPEN; `incident_open` and `post_remedy_watch_close` take the same row lock and re-check inside it; a close with no late success outside READ COMMITTED is refused (25000). (2) A1133: `post_remedy_watch.evidence_hash`, an argument of `post_remedy_watch_close`, returned by the readers. (3) A1134: `incident_open` needs no exposure entry; the magnitude is 1 to 2^53-1; the unit is an opaque pack code, shape only. (4) A1147 (a): tests only, no schema change was needed.
- Why: rulings A1129, A1133, A1134, A1147 (a) of DEC-2026-12-10-rulings-a1123-a1145; REQ-VER-007, REQ-AUD-001, REQ-SEC-004; INV-37, INV-11, INV-12; AGENT-08.
- Risks, and how they are contained: Tier 1 migration (SR reads it, one independent role read). The lock order is always the watch row first, then the incident insert, so no deadlock between the two writers; the race is tested with two concurrent transactions in both orders, through the functions and through writers that skip them. A close with no late success is refused in REPEATABLE READ or SERIALIZABLE (a snapshot older than the incident could miss it); this is the safer reading, the same as the exposure meter's (0063), and is a decision for SR to confirm.
- Tests added (REQ-VER-007, REQ-AUD-001, REQ-SEC-004, INV-37): see the migrations README entry; the tests of the earlier head that changed: `TestAnIncidentNeedsAnOpenWatchAReservedExposureAndABoundedMagnitude` is renamed `TestAnIncidentNeedsAnOpenWatchAndABoundedMagnitude` (the exposure cases are removed, A1134; a magnitude of 0 is now refused); `TestAnIncidentIsOpenedByALateSuccessAndTheWatchClosesNamingIt` (a magnitude of 0 was accepted, now refused; no exposure is reserved); `lateRemedy` reserves no exposure; the close helper takes the evidence hash argument.
- Regression cases added: none (no defect in merged code).
- Debt entries: none.
- Conflicts raised: none new. The incident's closing event stays the CONFLICT of the session above (no ruling names one; A1131 OD-P-186 says an incident never closes in the POC, which is what the table does).

## Pre-work for the next agent
- Exact next step: the Outcome code calls `post_remedy_watch_open`, `incident_open` and `post_remedy_watch_close` in the transaction that appends the Record event (append first, then the function). Signatures: `post_remedy_watch_open(watch_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, opened_event_id)`; `incident_open(incident_id, decision_id, slot_key, slot_epoch, unit, magnitude, opened_event_id)`; `post_remedy_watch_close(watch_id, result, incident_id, evidence_hash, closed_event_id)`.
- Open questions (owner): the payload binding of the three events waits for record-event 4.4 (REC-18); SR confirms the READ COMMITTED requirement of a close with no late success.
- Files to read first: `services/core/migrations/0064_post_remedy_watch_and_incident.sql` (header, `incident_guard`, `post_remedy_watch_guard`), `platform/db/incident_test.go`.
- Do not touch: migrations 0049, 0059, 0062, 0063 and the effect_slot and exposure functions.

# Session 2026-12-11 08:00 WAT · OUT-07 (A1168, SR's P1 and EL's read of c0354ca35)

## Session summary
- What changed (PR links): #1487, migration 0064 edited in place (unmerged). (1) A1168: `post_remedy_watch.has_incident`, written by `incident_guard` under the watch-row lock; the CHECK `post_remedy_watch_no_late_success_with_incident`; the READ COMMITTED guard (25000) is removed; a closer from an older snapshot meets 40001. (2) EL's nit 3: a LATE_SUCCESS close comes after its incident's event, in the chain and in time. (3) EL's nit 4: the header says why the guards call `record_event_lookup` as invoker and fail closed.
- Why: ruling A1168 (DEC-2026-12-11-rulings-a1148-a1166), SR's P1 on 6fedf4ab, EL's independent read at c0354ca35.
- Risks, and how they are contained: the flag is written only by `incident_guard` (the watch guard refuses a flag change at trigger depth below 2, a clear, and a close that changes it). Tested at all three isolation levels, with the raw writer too.
- Tests added (REQ-VER-007, REQ-AUD-001, INV-37): `TestOpeningAnIncidentSetsTheFlagOnTheWatchRow`, `TestTheWatchRowRefusesNoLateSuccessWhenItsFlagIsSet`, `TestAMistakenCloseIsRefusedAtEveryIsolationLevel`, `TestOnlyTheThreeWritersChangeTheWatchAndIncidentTables` (red `30ec8eba7`), `TestALateSuccessClosesOnlyAfterItsIncidentEvent` (red `ed0df822f`).
- Regression cases added: the A1168 and nit-3 tests above.
- Debt entries: none.
- Conflicts raised: none new.

## Pre-work for the next agent
- Exact next step: **EL's finding 1 is open and is SR's to rule**: `opens_at` and `closes_at` are the caller's and `opens_at` is not tied to the opening event's instant, so a short or past window can close at once and Trust would release the room. A cheap guard (`NEW.opens_at = event_at` of the opening event) needs the Outcome writer (#1490 `OpenWatch`) to pass the event's own instant; the window length is a policy value and is not hard-coded here. Owner: SR to rule, then C2 (0064 if before merge, otherwise 0065 with the Outcome change).
- **EL's finding 2 (follow-up with an owner, A751 form):** the closing event binds to its watch by type, emitter, chain position and single use, not by payload. The payload binding (watch id, decision id in POST_REMEDY_WATCH_OPENED/CLOSED and INCIDENT_OPENED) is the 4.4 payloads of #1484 (OD-P-184, [REC]) plus the check in Outcome's writer (#1490); owner C2, tasks REC-18 and OUT-06 slice 3; it must land before the Outcome code that calls these writers is wired in `cmd/core`.
- Open questions (owner): who closes an incident (Architect, OD-P-186); the two items above.
- Files to read first: `services/core/migrations/0064_post_remedy_watch_and_incident.sql` (header, `incident_guard`, `post_remedy_watch_guard`), `platform/db/incident_test.go`.
- Do not touch: migrations 0049, 0059, 0062, 0063.

