# Status · EXE-14 · the effect slot, slice 1: the table and its functions (Core Engineer 2)

Updated 2026-12-05. All data is SYNTHETIC. State: slice 1 reworked under A888: red head ab52a00 pushed (the A888 tests), green after it (migration `0049_effect_slot.sql` edited in place, README note).

# Session 2026-12-05 03:30 WAT · EXE-14

## Session summary
- What changed: tests first for `effect_slot` (`platform/db/effect_slot_test.go`): the unique key is exactly `(tenant_id, slot_key, slot_epoch)` (A851), holder rules, state graph, release only on a new ALLOW decision, tenant scoping, no direct write path, and a concurrent property test (24 originals, 8 writers each, plus 16 concurrent retries). PR link: in the PR body (`feat/EXE-14-effect-slot`).
- Why: plan v1.36 EXE-14 (REQ-EXE-009), A851, A859, A860; INV-31, INV-37, AGENT-08.
- Risks, and how they are contained: a P0 path (execution, migrations); SR reads the schema. No threshold or TTL is touched.
- Tests added (REQ-EXE-009, INV-31, INV-37, INV-12): `platform/db/effect_slot_test.go`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step (slice 2): wire `effect_slot_reserve` into the spend transaction (E8) once a grant carries the slot key (EXE-15, TRU-16); append `EFFECT_SLOT_RESERVED` and `EFFECT_SLOT_RELEASED` in the same transaction once `record-event.v4` exists (CON-10; needs the Steward's event-type table); map `taken` to `REMEDY_SLOT_TAKEN` (errors.v4, #1162); the crash-point matrix P3.
- Open questions (owner): whether the slot key is derived by Trust or by the connector binding (Architect); the grant FK on `last_grant_id` is deliberately absent (the spend transaction checks the grant).
- Files to read first: `services/core/migrations/0049_effect_slot.sql`, `platform/db/effect_slot_test.go`.
- Do not touch: `0001` to `0048`.

# Session 2026-12-05 13:10 WAT · EXE-14 (CON-11 alignment, A861)

## Session summary
- What changed: the slot key accepts exactly the characters `action-connector.v1` allows for `apply.slot_key` (`^[A-Za-z0-9_.:|-]{1,200}$`), so a slot can never hold a key its connector would refuse. Target-neutral; no connector, no vertical term. Migration 0049 is unmerged, so it is edited in place.
- Why: A861 (build the slot code against CON-11, target-neutral).
- Risks, and how they are contained: a key outside the set is now refused at reserve (23514); no caller exists yet (slice 2), so nothing is affected.
- Tests added (REQ, INV, US or EC IDs): TestEffectSlotKeyUsesTheConnectorContractCharacterSet (REQ-EXE-009, REQ-CAP-007, INV-37).
- Regression cases added: the same test.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: slice 2 (spend wiring) once EXE-15/TRU-16 carry the slot key on the grant and record-event.v4 lands; take the slot key from the grant, never build it from a connector or target name.
- Do not touch: the slot table's key (A851).

# Session 2026-12-05 15:20 WAT · EXE-14 (SR findings on noema#1181)

## Session summary
- What changed: a repeat release is refused and the evidence of the first never changes (guard trigger plus the function); the instant of the absence comes from a recorded find_effect answer (`effect_slot_absence`, `effect_slot_record_absence`), and `effect_slot_release` has no timestamp argument. Migration 0049 is unmerged, so it was edited in place.
- Why: SR findings on noema#1181, ordered under A863 to A877.
- Risks, and how they are contained: the database cannot call a connector, so the answer's `as_of` is still passed by Execution; slice 2 must take it unchanged from `FindEffectResponse` (the only caller). Bounds: not from the future, not before the slot's last transition, no read reference refused.
- Tests added (REQ-EXE-009, REQ-CAP-007, INV-37): `TestEffectSlotRepeatReleaseNeverOverwritesEvidence`, `TestEffectSlotReleaseTakesTheAbsenceFromTheRecordedFindEffectAnswer`, `TestEffectSlotAbsenceAnswerMustFollowTheLastDispatchAndNotBeInTheFuture`.
- Regression cases added: the three above. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: slice 2 (spend wiring) on EXE-15 (noema#1166) and TRU-16 (noema#1176), with the Record events `EFFECT_SLOT_*` from record-event.v4 (the CON-10 second slice).
- Do not touch: the slot key (A851).

# Session 2026-12-05 20:50 WAT · EXE-14 (A888 rework of noema#1181)

## Session summary
- What changed: absence now comes from an Outcome finding (`effect_slot_finding`, written only by `effect_slot_record_finding`, EXECUTE for `outcome_rw`; it replaces `effect_slot_absence` and `effect_slot_record_absence`). A slot is released only by `effect_slot_release(slot, epoch, grant, decision, finding)`, which must run in the transaction that spends the new grant (the `grant_spend` row's xmin is the current transaction), on an ALLOW decision that is not the holder's, a grant of that decision that is not the slot's last grant, a finding of this slot from after its last transition, and a decision recorded after the finding. The arrow DISPATCHED to RELEASED is added; RESERVED to RELEASED is dropped. A release stores the decision, the grant and the finding, and a RELEASED row without all of them is refused by the table. `effect_slot_reserve` now returns `result`: RESERVED, VERIFY_BY_KEY (same key, DISPATCHED or UNKNOWN), ALREADY_CORRECTED (same key, APPLIED) or REMEDY_SLOT_TAKEN (any other key); `taken` is true exactly for REMEDY_SLOT_TAKEN. Migration 0049 is unmerged, so it was edited in place.
- Why: A888; Codex P1 (release evidence) and P2 (DISPATCHED to RELEASED) on noema#1181.
- Risks, and how they are contained: P0 path (execution, migrations); SR reads the schema. The same-transaction check reads the row's xmin, so a spend made inside a savepoint is refused (fails closed); E8 uses no savepoint. The database cannot call a connector, so Outcome passes the finding's `as_of` through; bounds as before (not the future, not before the slot's last transition, a read reference).
- Tests added (REQ-EXE-009, INV-37, AGENT-08): `TestEffectSlotReserveResultsFollowA888`, `TestEffectSlotReleaseNeedsANewGrantSpentInTheSameTransactionAfterAFinding`, `TestEffectSlotDispatchedIsReleasableOnAFindingAndReservedIsNot`, `TestEffectSlotFindingIsWrittenByOutcomeOnly`, `TestEffectSlotReleasedWithoutEvidenceIsRefusedByTheTable`, and the rewritten repeat-release and applied tests.
- Regression cases added: the same tests, committed red first (ab52a00).
- Debt entries: none. Conflicts raised: none.
- Gaps, stated as such: no error code for verify-by-key is committed in errors.v4 (the function returns the word `VERIFY_BY_KEY` as `result`; the caller maps it when a code exists). decision-record.v3 has no member for "the decision cites the finding" (A909 list), so the database checks the decision is newer than the finding and records the finding id the spend passes; it does not read a citation from the decision.

## Pre-work for the next agent
- Exact next step: slice 2, stacked on #1163 (decision-grant.v2 carries the slot key, A890), calling `effect_slot_reserve` and `effect_slot_release` inside the spend transaction and appending the EFFECT_SLOT_* events.
- Do not touch: the slot key (A851).

# Session 2026-12-05 22:40 WAT · EXE-14 (Codex P2 on noema#1181: validate the grant before reserving)

## Session summary
- What changed: `effect_slot_reserve` now refuses (integrity_constraint_violation) unless the decision is a recorded ALLOW decision of the calling tenant, the grant is that decision's, and the grant's `grant_spend` row is this transaction's own (the same xmin check as the release). Made-up ids write nothing, so they cannot take a slot from its legitimate holder. The test helper `reserve` now spends the grant in the same transaction, as the spend transaction does.
- Why: Codex P2 on noema#1181 (an `execution_rw` login could create a RESERVED row with nonexistent grant and decision ids, and the legitimate holder would then get REMEDY_SLOT_TAKEN with no release path).
- Risks, and how they are contained: P0 path (execution, migrations); SR reads the schema. Migration 0049 is unmerged, so it is edited in place. The spend transaction must spend the grant before it reserves; slice 2 does exactly that.
- Tests added (INV-03, INV-37, AGENT-08, REQ-EXE-009): `TestEffectSlotReserveNeedsAGrantSpentInThisTransaction` (made-up ids, a made-up grant, an unspent grant, a grant spent in an earlier transaction, a grant of another decision, another tenant's grant). A decision that is not ALLOW cannot have a grant at all (`decision_grant` refuses it), so it has no case here.
- Regression cases added: the same test, committed red first (6abcb451).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: unchanged (slice 2, spend wiring on decision-grant.v2 of #1163).
- Do not touch: the slot key (A851).
- Follow-up (23:50 WAT): at green `b8134f42` `tests (0)` failed in `TestEveryPathThatTouchesTheDecisionTablesHasBeenReviewed`: `effect_slot_reserve` now reads `decision_record`, so it needs its reviewed-path entry in `rls_paths_test.go` (with the reason, as `effect_slot_release` has). I ran only the slot tests locally, not the whole `platform/db` package; the next run covers the package (the pgsodium tests fail locally only, as on main).


# Session 2026-12-06 04:00 UTC · EXE-14 (ruling A921: tying the release to its slot)

## Session summary
- What changed (PR link: noema#1181): `effect_slot_release` (0049, edited in place because unmerged) now requires (1) the releasing decision's `evidence_finding_ref` to equal the finding ID stored with the release and (2) the releasing grant's `slot_key` to equal the slot's key. Both are read from the signed documents already stored (`decision_record.json`, `decision_grant.json`), so no column is added and the migration does not wait for decision-record.v3 or decision-grant.v2 to merge; a document without the member is refused (fail closed). The epoch is matched through the finding, which is bound to one `(slot_key, slot_epoch)` and which the decision cites; the grant's key (A890: never the epoch) cannot carry it.
- Why: A921 (SR's and Codex's P2s on #1181); A936.
- Risks, and how they are contained: P0 path (execution, migrations); SR reads the schema. The two members are read from the stored JSON until slice 2 binds them to columns; if decision-grant.v2 names the member differently the read fails closed (a release is refused), never open. VERIFY_BY_KEY stays an internal typed result (a test proves no errors contract names it).
- Tests added (REQ-EXE-009, INV-37, AGENT-08): `TestEffectSlotReleaseNeedsTheDecisionsEvidenceFindingRefToEqualTheStoredFinding`, `TestEffectSlotReleaseNeedsTheReleasingGrantsSlotKeyAndTheSlotsEpoch`, `TestEffectSlotASpendInsideASavepointIsRefused` (a real SAVEPOINT; this guard passed at the red head because the xmin check already refused it: it is a regression guard, A921 asks for the proof), `TestEffectSlotVerifyByKeyIsAnInternalResultAndNotAContractErrorCode`.
- Regression cases added: the same, committed red first (6cd4a821; the first two fail at the red head).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: slice 2 (stacked on #1163) binds `slot_key` and `evidence_finding_ref` to the spend transaction's inputs and appends the EFFECT_SLOT_* events.
- Do not touch: the slot key (A851); 0049's release rules without a ruling.


# Session 2026-12-06 06:00 UTC · EXE-14 (ruling A944: the release compares the grant's epoch, the reserve its key, the advance is by the holding grant)

## Session summary
- What changed (PR link: noema#1181): migration 0049, edited in place because unmerged. (1) `effect_slot_release` also compares the releasing grant's `slot_epoch` (read from the stored grant document, like `slot_key`) with the slot's epoch; a grant with no `slot_epoch` releases nothing. (2) `effect_slot_reserve` requires the grant's `slot_key` to equal the slot key, for a new slot and for a retry alike; a grant with no slot key reserves nothing (Codex thread 4814123297). (3) `effect_slot_advance(slot, epoch, to, grant)` allows only RESERVED to DISPATCHED and DISPATCHED to APPLIED or UNKNOWN, and only for the slot's holding grant (its last grant).
- Why: A944 (amends A921); Codex on #1181; SR lists the savepoint test and the epoch-through-the-finding test as missing.
- Risks, and how they are contained: P0 path (execution, migrations); SR reads the schema. The signature of `effect_slot_advance` changes (a fourth argument); no caller exists outside the tests. UNKNOWN to APPLIED is no longer an advance a holder can make: the table's own arrows still allow it, for a later verdict path that has no writer yet (point for the Architect). The grant members are read from the stored JSON, so a grant document that names them differently is refused (fail closed).
- Tests added (REQ-EXE-009, INV-37, AGENT-08): `TestEffectSlotReleaseNeedsTheReleasingGrantsSlotEpochToEqualTheSlotsEpoch`, `TestEffectSlotReserveNeedsTheGrantsSlotKeyToEqualTheSlotKey`, `TestEffectSlotAdvanceIsByTheHoldingGrantAndAlongTheThreeArrowsOnly` (red at the red head), and `TestEffectSlotReleaseMatchesTheSlotsEpochThroughTheFinding` (a regression guard: the finding already binds the epoch). Named for SR: the savepoint test is `TestEffectSlotASpendInsideASavepointIsRefused` and the epoch-through-the-finding test is `TestEffectSlotReleaseMatchesTheSlotsEpochThroughTheFinding`, both in `services/core/platform/db/effect_slot_test.go`. Existing tests now give each grant the slot key (and, for a release, the epoch) it names, and `TestEffectSlotStateGraph` no longer advances UNKNOWN to APPLIED.
- Regression cases added: the same, committed red first (5b4ea843).
- Debt entries: none. Conflicts raised: none. The A942-A977 rulings record is not yet in docs main (ordered by the user's message of 6 Dec).

## Pre-work for the next agent
- Exact next step: slice 2 (spend wiring) reads `slot_key` and `slot_epoch` from decision-grant.v2.
- Do not touch: the slot key (A851); 0049's release and reserve rules without a ruling.
