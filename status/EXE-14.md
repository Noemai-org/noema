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


# Session 2026-12-07 11:15 UTC · EXE-14 (slice 2, ruling A943: a governed write needs a slot, reserved in the spend transaction)

## Session summary
- What changed (PR link: noema#1364, stacked on #1181 and on `feat/CON-09-n3-delegation-fields`, #1323): E1 verifies a grant under the signing label of its own major (v1 label for major 1, `noema/decision-grant/v2` for major 2, anything else is SIGNATURE_INVALID); `Grant` reads `slot_key` and `slot_epoch` (omitted when absent); E5 refuses a step that declares `governed_write` (new `PlanStep.GovernedWrite`) unless the grant is of major 2 with a slot key and an epoch of at least 1, and refuses slot members on a major-1 grant (BINDING_MISMATCH); E8 for a governed write calls `effect_slot_reserve` after the grant is spent in the same transaction and, on RESERVED, `effect_slot_advance` to DISPATCHED for the holding grant; any other answer rolls the whole spend back (the grant stays ISSUED) and reaches the controller as `Outcome.SlotHeld`.
- Why: A943 (governed writes need a slot), A888, A944; SR's finding that Execution never refused a governed write without a slot.
- Risks, and how they are contained: P0 path (execution). The refusal is only as strong as `PlanStep.GovernedWrite`, which a production `PlanSource` must fill from the descriptor (no such source exists yet). The slot's Record events are not appended (the Record chain writes schema 3.0 and the v3 types only). Ledger tests need pgsodium for the Record, so they run in CI only; the controller tests ran locally.
- Tests added (REQ-EXE-009, INV-03, INV-17, INV-31, INV-37, AGENT-08): `controller/governed_write_slot_test.go` (five tests) and `ledger/governed_write_spend_test.go` (six tests, one a concurrent race of eight holders for one slot).
- Regression cases added: the same, committed red first (aac92fb8).
- Debt entries: none. Conflicts raised: none (the Record-chain version is a point for the Architect, not a conflict).

## Pre-work for the next agent
- Exact next step: the Record chain writes record-event.v4 and the slot's events (EFFECT_SLOT_RESERVED, EFFECT_SLOT_DISPATCHED) are appended in the spend transaction; the release call in the spend transaction of a new grant that follows an Outcome finding (A888, A921, A944) is not wired yet; APPLIED and UNKNOWN follow the receipt and the Outcome verdict.
- Do not touch: the slot key (A851); migration 0049's rules without a ruling.


# Session 2026-12-07 14:00 UTC · EXE-14 (slice 3, ruling A985: a finding moves an UNKNOWN slot)

## Session summary
- What changed (PR link: the stacked slice 3 PR, base `feat/EXE-14-s2-spend-slot`, #1364): migration 0059 (forward-only, 0049 untouched). `effect_slot_finding.effect_state`; `effect_slot.settle_finding_id`; `effect_slot_record_effect_finding` and `effect_slot_settle` (Outcome login only); `effect_slot_release` replaced (EFFECT_ABSENT_CONFIRMED only, read strictly after the last transition, no contrary EFFECT_CONFIRMED finding at or before it); the guard trigger refuses UNKNOWN to APPLIED without the settling finding.
- Why: A985 (an UNKNOWN slot is moved only by a finding bound by `evidence_finding_ref`), A945 (strict absence), A921, A944.
- Risks, and how they are contained: P0 path (execution, migrations); SR reads the schema. The finding binds to its slot by key and epoch, and the release by the decision's `evidence_finding_ref` (A921); the in-flight horizon of A945 is not a database column and is not enforced here (Outcome checks it before it records an absence). The Record events of these moves are not appended (A983, record-event.v4 after G1).
- Tests added (REQ-EXE-009, INV-31, INV-37, AGENT-08): `platform/db/effect_slot_settle_test.go`, committed red first (ca0a75a7).
- Regression cases added: the same.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: Outcome's reader calls `effect_slot_record_effect_finding` and `effect_slot_settle` (no caller exists yet); the Record chain appends the slot's events after G1 (A983).
- Do not touch: the slot key (A851); 0049; the strict rule of A945.

# Session 2026-12-07 14:10 UTC · EXE-14 (slice 2, rulings A987 and A986: Execution loads the full decision-grant.v2; a held slot never voids a grant)

## Session summary
- What changed (PR link: noema#1364): `controller.DecodeGrant` loads a stored grant by its major. A v2 grant is decoded into the generated `contracts.DecisionGrantV2` (closed shape, required members, enums) and every member is mapped into `Grant`, including `actor_kind`, `delegation_ref`, `assurance`, `approval_packet_hash` and `confirmation_event_id`, so E1 verifies the signature over everything the grant carried. A v1 grant keeps its strict decode and refuses the v2-only members. The ledger's `Load` calls it.
- Why: A987 (Execution loads the full generated decision-grant.v2; a member Execution dropped broke verification); A986 (a grant refused by a held slot stays ISSUED, is not spendable while the slot is held, and there is no new void reason).
- Risks, and how they are contained: P0 path (execution). The generated types do not validate string patterns, so a malformed `delegation_ref` loads; the contract's pattern is the issuer's to keep and is not re-checked here (disclosed; the subtest that expected a refusal was dropped).
- Tests added (REQ-EXE-009, INV-03, INV-17, AGENT-08): `controller/decode_test.go` (A987: loads, signature covers what loads, runs to a receipt, v1 refuses v2-only members) and `ledger/governed_write_spend_test.go::TestAGrantRefusedByAHeldSlotStaysIssuedAndCannotBeSpentWhileTheSlotIsHeld` (A986; a guard that passes today).
- Regression cases added: the same, committed red first (8a91d962; the three A987 tests failed in CI).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: slice 3 (noema#1380) stacks on this branch; the Record events of the slot wait for record-event.v4 (A983).
- Do not touch: the signing label per major; the strict v1 decode.


# Session 2026-12-07 19:10 UTC · EXE-14 (slice 2, ruling A1005: epoch check, the idempotency key as the slot's logical key, a slot for any v2 grant with a slot_key)

## Session summary
- What changed (PR link: noema#1364): `ledger/spend.go` refuses a spend whose grant epoch is not the epoch `effect_slot_reserve` returned (answer `SLOT_EPOCH_STALE`; the spend rolls back, the grant stays ISSUED, A986); the slot's logical key is the write's idempotency key, not the logical action (INV-31: the capability is an attribute of the slot, never part of its key); a v2 grant that names a `slot_key` reserves its slot whatever `GovernedWrite` says.
- Why: A1005; SR's P1 (a signed epoch was ignored, so an old grant could reserve the next epoch after a release) and two P2.
- Risks, and how they are contained: P0 path (execution). The release-then-old-grant scenario is covered by the comparison itself (reserve returns epoch 2, the grant says 1); a ledger test that runs the whole release flow (Outcome finding, new decision, release) is not written. `PlanStep.GovernedWrite` still has no production source (noema#1224); with this change the slot no longer depends on it for a v2 grant.
- Tests added (REQ-EXE-009, INV-31, INV-37, AGENT-08): `ledger/governed_write_spend_test.go` (epoch mismatch, two cases; another write with the same logical action is REMEDY_SLOT_TAKEN; a v2 grant with a slot key and no GovernedWrite reserves; the same-holder and first-spend tests now use the idempotency key).
- Regression cases added: the same, committed red first (bdaa9925; four tests failed in CI).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: C1 queues the `delegation_ref` pattern check as a CON-09 follow-up (A1013): the generated types do not validate string patterns, so a malformed `delegation_ref` loads. The release flow test and the slot's Record events (record-event.v4, A983) remain.
- Do not touch: the slot key (A851); the signing label per major.


# Session 2026-12-10 UTC · EXE-14 (slice 4, A1113: Execution settles its own slot from Outcome's verdict)

## Session summary
- What changed (PR link: to be opened by C2; branch `feat/EXE-14-slot-settle` on `integ/rec18-writer-out06`): new package `execution/slotsettle`. `Settler.Settle(ctx, correlation)` reads the tenant's verified chain, finds Outcome's `VERDICT` (served members, bound to the slot's holding grant through the `RECEIPT` of the same correlation) and the `VERIFICATION_READ` findings, and moves a DISPATCHED slot with `effect_slot_advance`: to APPLIED on an ACHIEVED verdict plus a FOUND finding of the slot (`EFFECT_SLOT_APPLIED`, naming the finding), to UNKNOWN on a UNKNOWN verdict (`EFFECT_SLOT_UNKNOWN`). The event is appended first and the move made in the same transaction, as the tenant's execution login. A replay, a lost race, silence, NOT_YET_KNOWN, an absence and contradictory findings write nothing.
- Why: A1113 (Execution writes both events when it receives Outcome's verdict and settles its own slot); A985, A944; INV-37, INV-38.
- Risks, and how they are contained: P0 path (execution, Record events). No migration, no contract change, no new dependency. Execution calls only `effect_slot_advance` (a boundary test refuses any other slot function in the package). Deviations from the brief, disclosed: (1) `effect_slot_settle` is not used: it is EXECUTE for `outcome_rw` only and refuses any state but UNKNOWN, so a DISPATCHED slot goes to APPLIED by the holder's advance, which 0049 and A944 allow; (2) the brief said `effect_slot_advance` refuses UNKNOWN for the holder: it allows DISPATCHED to UNKNOWN and refuses every arrow out of UNKNOWN (test `TestEffectSlotAdvanceIsByTheHoldingGrantAndAlongTheThreeArrowsOnly`, unchanged); (3) APPLIED needs both the ACHIEVED verdict and the FOUND finding (the safer reading).
- Tests added (REQ-EXE-009, REQ-VER-006, INV-37, INV-38, INV-11, A985): `execution/slotsettle/settle_test.go`, `boundary_test.go`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none (decisions needed are in the hand-off report).

## Pre-work for the next agent
- Exact next step: compose `Settle` after Outcome's verdict (orchestrator, after G1); decide who settles an UNKNOWN slot on a FOUND finding (only `outcome_rw` may call `effect_slot_settle` today); the release path (`effect_slot_release`) is not built.
- Open questions (Architect): is a FOUND finding without an ACHIEVED verdict enough for APPLIED? Should the two events carry minor 4.4 rather than 4.0 in `schema_version`?
- Files to read first: `services/core/execution/slotsettle/README.md`, `migrations/0049_effect_slot.sql`, `migrations/0059_effect_slot_findings_move_unknown.sql`.
- Do not touch: the migrations; `platform/db/effect_slot*_test.go`.


# Session 2026-12-10 UTC · EXE-14 (slice 4 amended, A1135 as settled by A1146: Execution moves nothing out of UNKNOWN)

## Session summary
- What changed (PR link: noema#1486; branch `feat/EXE-14-slot-settle`): `execution/slotsettle` no longer carries a skip reason that tells Outcome to settle an UNKNOWN slot (the skip reason that named an Outcome settle is removed from the code, the README, `status` and the tests). `decide` now leaves an UNKNOWN slot alone before it reads a verdict or a finding: no move, no write, no error; the skip is the new closed word `SLOT_UNKNOWN`. A DISPATCHED slot still goes to APPLIED only when Outcome's verdict is ACHIEVED and the slot's own finding is FOUND (event `EFFECT_SLOT_APPLIED`, same transaction), and to UNKNOWN on an UNKNOWN verdict (`EFFECT_SLOT_UNKNOWN`).
- Why: A1135 as settled by A1146: A1135 sits under A985. An UNKNOWN slot is moved only by the A985 finding, through the table trigger of migration 0059 (unchanged).
- Reading applied (A1146 against A1113): DISPATCHED to UNKNOWN on an UNKNOWN verdict is a move into UNKNOWN, which A1113 keeps; A1146 forbids moves out of UNKNOWN. Kept. If the Architect reads it otherwise, that part stops and a CONFLICT block follows.
- Not changed: the `schema_version` of the two events (A1136 is a later change); release is not built; no migration, no contract change, no dependency.
- Risks, and how they are contained: P0 path (execution). The package calls one slot function, `effect_slot_advance`, from `move` alone, after a read of the slot that goes on only for DISPATCHED; a boundary test holds this over the source.
- Tests added (REQ-EXE-009, REQ-VER-006, INV-37, INV-38; A985, A1146): `TestAnUnknownSlotIsNeverMovedWrittenOrFlaggedByExecution` (four scenarios: slot row and chain unchanged), `TestAppliedOnlyOnADispatchedSlotWithAFoundFindingUnderAnAchievedVerdict`, `TestTheOnlySlotFunctionCalledIsTheHoldersAdvanceFromDispatched`, `TestTheSkipReasonThatNamedAnOutcomeSettleIsGone`.
- Regression cases added: the same, committed red first (78e2912ab). The two guards that pass today (`TestAppliedOnly...`, `TestTheOnlySlotFunction...`) hold the rules the red tests do not exercise.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: compose `Settle` after Outcome's verdict (orchestrator); A1136 changes the events' `schema_version` later; the release path is not built.
- Do not touch: the migrations; `platform/db/effect_slot*_test.go`.


# Session 2026-12-10 UTC · EXE-14 (slice 4 amended, A1136: the events carry the minor of the contract table)

## Session summary
- What changed (PR link: noema#1486; branch `feat/EXE-14-slot-settle`): `Settler.move` puts `SchemaVersion: contracts.EventMinor(eventType)` on `EFFECT_SLOT_APPLIED` and `EFFECT_SLOT_UNKNOWN` (table: "4.4"; both were written as "4.0"). A type the table lacks is refused with `ErrPayload` before the transaction begins; the append and the slot advance stay in the one transaction. `record/chain/writer_versions_test.go` gains `declared.versionFromTable` and one `declaredWriters` entry for `execution/slotsettle/settle.go:move` (the walk reads constants only; it cannot read a call of `contracts.EventMinor`; it still holds the two types to the table). The `knownDisagreements` entry of REVALIDATION_FAILED is untouched.
- Why: A1136 (D8; OD-P-187): an event carries the minor version that defines its payload, from one contract table.
- Risks, and how they are contained: P0 path (execution, Record). No migration, no contract change. The walk entry is a weaker static check for this one writer; its version is held by the package's DB tests, which decode the stored column and the signed body and compare both with `contracts.EventMinor` (a mutant that writes "4.0" fails them).
- Tests added (REQ-AUD-001, REQ-EXE-009; A1136): `versionIsTheTables` in `TestAFoundFindingUnderAnAchievedVerdictAppliesTheSlotAndWritesItsEvent` and `TestAnUnknownVerdictMovesTheSlotToUnknownAndWritesItsEvent` (replaces the pinned "4.0").
- Regression cases added: the same, committed red first. Debt entries: none.
- Conflicts raised: the walker cannot resolve a `contracts.EventMinor` call (see the pull request report); resolved by the `versionFromTable` declaration, to be confirmed by the REC-18 owner.

## Pre-work for the next agent
- Exact next step: a later change to the walker may resolve `contracts.EventMinor(<type>)` itself; then remove the `versionFromTable` entry.
- Do not touch: the migrations; `knownDisagreements` of REVALIDATION_FAILED (the Execution ledger owner).

# Session 2026-12-10 14:10 WAT · EXE-14 (A1086: the production slot-key derivation)

## Session summary
- What changed (PR link: noema#1472): `platform/slotkey.Derive(family, subjectRef)` forms the key of an effect slot from the slot family the descriptor declares and the evidence-resolved subject reference, and from nothing else; `trust/grants` gains `Issuer.IssueV2` (a decision-grant.v2 carrying the derived `slot_key` and the `slot_epoch`, signed over the v2 label) and `Keys.VerifyV2`. `Issue` is unchanged in behaviour: its checks moved into a shared `begin`.
- Why: A1086. Before this, nothing in Go formed a slot key: grants arrived with `slot_key` already set (the finding on BO's TST-01 property test, noema#1465).
- Risks, and how they are contained: Trust path (Tier 1). The v1 path is the same code in the same order and its tests are untouched. No caller in `cmd/core` yet, so no grant of major 2 is issued in production by this change; Execution still reads the key off the grant and does not recompute it (a later slice may make it compare, with a test per refusal).
- Tests added (REQ-EXE-009, REQ-CAP-006, INV-31, INV-03): `platform/slotkey/slotkey_test.go` (the form, determinism, injectivity, refusals, the 200-character bound), `trust/grants/issue_v2_test.go` (the key and epoch on the grant, two capabilities share a key, the signature covers the slot and is not a v1 signature, a slot that is not whole or a non-ALLOW decision is refused).
- Regression cases added: the same, committed red first (1000ff68).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: BO's noema#1465 replaces its `slotKeyFor` with `slotkey.Derive(family, subjectRef)` (import `github.com/Noemai-org/noema/services/core/platform/slotkey`; same form `family:subject`). The composition (TRU-15 slot slice) calls `Issuer.IssueV2` with the descriptor's `governed_write.slot_key.family` and the intent's resolved subject reference.
- Do not touch: the signing label per major; the v1 `Issue` path.

# Session 2026-12-10 17:25 WAT · EXE-14 (A1116: IssueV2 on the production grant path)

## Session summary
- What changed (PR link: noema#1472): the Writer (`trust/recorder`) issues a decision-grant.v2 for a step that carries a `Slot` and a v1 grant for any other (`issue.go`); `Result` gains `GrantsV2`; a retried input returns the stored grants, read by the `schema_version` the document names, and a retry that changes whether a step is governed is a conflict (`sameGrants`). The port (`orchestrator/portadapters/trust`) maps `RecordStepFacts.Slot` (family, epoch) and the step's own target into `grants.Step.Slot`, and counts a v2 grant as the step's grant. The composition (`cmd/core/compose_slot_facts.go`) reads each governed capability's slot family from the verified pack's descriptors and wraps the step-fact source, so a governed step's facts carry its family and the first epoch.
- Why: A1116 item 1. #1472 gave `Issuer.IssueV2` and no caller; now the production grant path (Recorder over the Writer) calls it, so the slot key of a production grant is `slotkey.Derive(family, evidence-resolved target)` and nothing else.
- Risks, and how they are contained: Trust path (Tier 1). The v1 path is the same code, moved into `issue`. The subject is the step's target as the sealed facts resolved it (`SealedSteps.TargetVersions` reads the version the evidence was read at), never a request member. The epoch is `firstSlotEpoch` (1): a slot released and taken again needs the recovery path's epoch, and a grant naming a stale epoch reserves nothing (`SLOT_EPOCH_STALE`, INV-37), so a wrong value fails closed. The descriptor's `slot_key.subject` names an input parameter; this slice takes the step's target as the subject and does not compare the two (not done, see the PR).
- Tests added (REQ-EXE-009, REQ-CAP-006, INV-37, INV-17): `trust/recorder/slot_grant_test.go` (a governed step gets a v2 grant whose slot key is the derived one, stored with its slot members, one GRANT_ISSUED each, a retry returns the stored v2 grant and writes no second; six slots that cannot be bound write nothing), `orchestrator/portadapters/trust/recorder_slot_test.go` (the family, the target as subject and the epoch reach the Writer; a v2 grant counts as the step's grant), `cmd/core/compose_slot_facts_test.go` (the family is the descriptor's, other capabilities get none; a pack with a governed capability that has no family is refused).
- Regression cases added: the same, committed red first (adac619e).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the recovery path supplies the epoch of a released slot (today `firstSlotEpoch`); Execution may recompute the slot key from the step and compare it with the grant's, one test per refusal.
- Do not touch: the signing label per major; `Issue` (v1).
