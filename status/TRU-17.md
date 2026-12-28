# Session 2026-12-05 07:20 WAT · TRU-17

## Session summary
- What changed (PR noema#1184, stacked on noema#1176): slice 1 of TRU-17, `trust/finality.Decide`, the decision table over the lattice, finality and the exposure meter (pure function), with its tests.
- Why: REQ-TRU-014 (INV-32, INV-31); A859 and A860 put TRU-17 at Mon 7 Dec.
- Risks, and how they are contained: nothing composes the package yet; fails closed everywhere (unknown state, undeclared finality, unreadable or mismatched meter, a window not yet passed, an overflow); no Founder value in code.
- Tests added (REQ-TRU-014; INV-32, INV-31): 17 tests including a property test over every state, finality, time, meter and remedy; 15 of 15 hand mutants killed (one survivor was a redundant check and was removed).
- Regression cases added: elapsed time alone; the window's exact end; the envelope's exact edge; an overflowing sum; an unreadable or other-currency or overfull meter; a revocable declaration with no window.
- Debt entries: none. Conflicts raised: none; one reading said in the PR (INSUFFICIENT_EVIDENCE waits).

## Pre-work for the next agent
- Exact next step: `0052_exposure_meter.sql` (per-tenant row, read and updated in the spend transaction, never cached), the `EXPOSURE_RECORDED` event, the pack envelope field once CON-10 lands `pack.v2`, then the wiring in `trust/decide`, then CONFIRM with the approval packet hash inside the binding hash (CON-12).
- Open questions (Founders): FD-18 envelope values; whether INSUFFICIENT_EVIDENCE should wait or escalate.
- Files to read first: `trust/finality/README.md`, `trust/lattice/README.md`.
- Do not touch: `trust/lattice` (TRU-16, #1176).

# Session 2026-12-05 10:10 WAT · TRU-17 (slice 2)

## Session summary
- What changed (PR noema#1184): `0052_exposure_meter.sql` (`exposure_envelope`, `exposure_entry`, `provision_exposure_envelope`, `exposure_reserve`, `exposure_read`), `platform/db/exposure_meter_test.go`, a paragraph in `migrations/README.md`. Red `f3a6995a` is the test file alone and failed (the provisioning and reservation functions do not exist; seen locally, the CI run is read at the green push).
- Why: REQ-TRU-014; no remedy may push the meter beyond its envelope, the meter is a Postgres row read and updated in the spend transaction, an unreadable meter is not eligible.
- Risks, and how they are contained: additive migration, no role created, no existing table touched; the limit is provisioned data (AGENT-16) and no number is in code; `used` is the sum of an insert-only ledger, so it cannot disagree with its history; the advisory lock serialises reservations of one tenant and currency (30 concurrent reservations of 10 against 100: exactly 10 succeed).
- Tests added (REQ-TRU-014, REQ-SEC-004, REQ-AUD-001, INV-12, INV-31, INV-32): 10 tests; 24 of 32 hand mutants of the SQL killed. The 8 survivors are redundant layers kept on purpose: the amount checks in the function and in the column (each refuses what the other does), the truncate trigger of the envelope (a foreign key already refuses a truncate), the entry insert policy (only the function inserts, always for the login's tenant), the two INSERT grants (no INSERT policy for `trust_rw`), and the entry's foreign key (the function checks the envelope).
- Regression cases added: exact-limit, one-over, replay, per-currency and per-tenant cases.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: wire `exposure_read` into `finality.Meter` in `trust/decide` and `exposure_reserve` into the spend transaction with `Result.Reserve`; `EXPOSURE_RECORDED` once REC-16 and REC-17 land; the pack envelope field (CON-10 `pack.v2`) that tells provisioning what limit to set; CONFIRM with the packet hash inside the binding hash (stack on CON-12, noema#1179).
- Open questions (Founders): where the envelope is declared (the pack) and who provisions it; whether the envelope is per currency only or also per capability.
- Files to read first: `migrations/0052_exposure_meter.sql`, `trust/finality/README.md`.
- Do not touch: `0012_decision_record.sql` (`decision_login_tenant`).

# Session 2026-12-05 13:30 WAT · TRU-17 (CI fix)

## Session summary
- What changed (PR noema#1184): the slice 2 green head `ef04e936` failed `TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant`: 0052's `exposure_envelope_provision` policy (`WITH CHECK (true)`) is not bound to a login's tenant. Reproduced locally, then removed the policy (a provisioning write names any tenant; the migrating role is a superuser, as the migrations README states, and is not subject to row security; one that is not is refused, which fails closed). The guard test is untouched; the 10 exposure tests still pass.
- Why: the guard is the red; my earlier local run named only my own tests.
- Tests added: none (the guard is the regression case). Debt: none. Conflicts raised: none.

# Session 2026-12-05 15:10 WAT · TRU-17 (slice 3, the limits as pack data)

## Session summary
- What changed (PR noema#1184): red `1bee97dd` (`limits_test.go`, fails to build: `finality.Limits` undefined), then the green `limits.go`: `Limits`, `Usage`, `Admit`, `ApprovalDeadline`, `StepUpFresh`. The A873 figures appear only in the test file, as synthetic test data; the code holds none (the threshold-literal lint is clean).
- Why: the Architect's order of 5 Dec: build the table with the A873 values from pack data, never constants. The pack's field names for these figures are not in the repository (PCK-08 and `pack.v2` are C2's), so the caller passes a typed `Limits` and this package names no pack member.
- Risks, and how they are contained: it fails closed on every malformed input and wraps nothing; it reads no clock and no store. 20 hand mutants, 19 killed; the survivor (`IsZero` on the step-up time) is equivalent, because `time.Sub` saturates for the zero time and the age check refuses it anyway.
- Tests added (REQ-TRU-014, REQ-TRU-015, REQ-TRU-012; INV-32, INV-25): 7 tests including a property test over any usage and remedy. The red's test file named a currency word the INV-14 lint forbids in core (`naira`); the green renames it (the red's `static` job failed for that as well as for the build).
- Regression cases added: none (new code). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read the usage in the spend transaction; wire `Admit`, `Decide` and the meter into `trust/decide`; `EXPOSURE_RECORDED` (REC-16, REC-17; SOT-C-47 is open: the Architect chooses which of `EXPOSURE_RECORDED`, `EXPOSURE_RESERVED`, `EXPOSURE_RELEASED` survive); the CONFIRM with the packet hash inside the binding hash (stack on noema#1200).
- Open questions (C2, Architect): the pack members that carry these figures (`pack.v2`, PCK-08); the contact cooling-off, the post-remedy watch and the revocability window are consumed elsewhere and are not read here.
- Do not touch: `trust/lattice`.


# Session 2026-12-05 21:15 WAT · TRU-17 slice 4 (A893, A892: the meter's release and late success; the limits from the pack file)

## Session summary
- What changed (PR noema#1184): red `c8d901c2` (7 meter tests: `exposure_release` and `exposure_record_late` did not exist; 2 limits tests: `ParseLimits` did not exist); the green adds to migration 0052 the tables `exposure_release` and `exposure_late_success`, the two functions, and makes the meter's `used` the sum of the reservations without a release; and `finality.ParseLimits`, the strict reader of the fin pack's governed-write limits file (PCK-08, noema#1205).
- Why: A893 (every remedy reserves; room back only for a closed watch with no late success or an undone remedy; a late success keeps the room taken), A892 and the order's item 5 (the figures come from the pack file, none in code).
- Risks, and how they are contained: 0052 is unmerged, so it is edited in place. `ParseLimits` takes the bytes packload returns for the `limits` entry; the composition that picks the file and calls it is later (the manifest entry needs #1205 to merge). The limits file's pack name is not read (INV-14). 14 of 16 hand mutants of the reader and 5 of 6 of the SQL killed; the three survivors are redundant layers (the plain-integer regex beside `ParseInt`, `Validate` beside `build`, the table's reason CHECK beside the function's).
- Tests added: REQ-TRU-014, REQ-TRU-015, INV-32, INV-21, REQ-SEC-004. Debt: none. Conflicts raised: none.
- Not done: the Record events EXPOSURE_RECORDED and EXPOSURE_RELEASED (payloads not decided by A879; the recorder is C2's record-event.v4 work); wiring the meter into `trust/decide`'s spend transaction; the CONFIRM with the packet hash inside the binding hash; "incident closes" has no release path (A893 names two reasons only).

## Pre-work for the next agent
- Exact next step: the spend transaction calls `exposure_reserve` for every remedy and appends EXPOSURE_RESERVED; the watch's closing calls `exposure_release('WATCH_CLOSED')` with EXPOSURE_RELEASED; a late success calls `exposure_record_late` with EXPOSURE_RECORDED.
- Open questions (Architect): what closes an incident and releases a recorded late success (A893 gives REMEDY_UNDONE only).
- Do not touch: the 0052 header (it carries the A893 text).

# Session 2026-12-06 06:45 WAT · TRU-17 (A920, A893, A912: the non-superuser migrator and the finality grounds)

## Session summary
- What changed (PR noema#1184): red `0ad3e9d2` = `trust/finality/finality_test.go` rewritten to A912 (a compile failure: `Input.EffectAt`, `ReadAt` and `Meter.Declared` did not exist) and `platform/db/exposure_nonsuper_test.go` (migrates as a NOSUPERUSER member of `noema_migrator`; first assertion: `provision_exposure_envelope as the non-superuser migration login: new row violates row-level security policy for table "exposure_envelope" (SQLSTATE 42501)`). Green: `finality.Decide` drops `Now` and `ConfirmedAt` for the read's own date; ground (a) is irrevocable or a read dated strictly after `EffectAt + window`; ground (b) is room on a declared envelope; where an envelope is declared every eligible remedy reserves, irrevocable included, and one that does not fit escalates (SR's two P1s and the P2 of 5 Dec); 0052 makes `exposure_envelope` a registry (no row security, no power privilege; `registryTables` and `powerReadOnlyTables` name it) and `exposure_read` a definer function filtered on the tenant of `session_user`.
- Why: A920 (a statement that needs superuser rights is not allowed), A912 and A893.
- Risks, and how they are contained: the envelope loses forced row security by design; the guard exempts it only by name with the reason, and the privilege loop refuses any power-role privilege on it. An undeclared finality stays not eligible even with room (the safer reading; A912 (b) names no finality, so this is a point for the Architect). 0052 is unmerged, so it is edited in place. 11 of 12 hand mutants of `Decide` killed at first; the survivor (`!in.ReadAt.IsZero()` dropped) is equivalent (the zero time is never after a dated instant); the second survivor (the reason on final-but-full) now has an assertion. The existing assertions that pinned forced row security on `exposure_envelope` and counted its rows as Trust are replaced by the no-privilege and `exposure_read` assertions, because the property they pinned no longer exists by design (stated in the PR).
- Tests added (REQ-TRU-014, INV-32, INV-31, REQ-SEC-004): the finality set above, `TestProvisionExposureEnvelopeWorksForTheNonSuperuserMigrationLogin`. Debt: `exposureNonSuperMigrated` duplicates `nonSuperMigrated` of noema#1188 until that merges; the copy and its own test file are then removed. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the spend transaction calls `exposure_reserve` whenever `Decide` returns a non-zero `Reserve`; the caller passes `ReadAt` (the dated authoritative read) and `EffectAt` (the original's attempt), never a clock.
- Open questions (Architect): the undeclared finality with envelope room (A912 (b) names no finality).
- Do not touch: the 0052 header.

# Session 2026-12-07 18:40 WAT · TRU-17 (A1010: the follow-up for #1184's eight P2s)

## Session summary
- What changed (PR noema#1405, stacked on #1184): red `69b1d78c` (tests only); the green adds migration `0061_exposure_meter_hardening.sql` (three functions replaced, one definer helper, one policy), the README paragraph and the `rls_paths_test.go` review entry for `exposure_decision_is_allow`.
- Why: A1010 and C2's read of 0052 (P2 1, 2, 3, 4, 5, 7, 8) with SR's condition; 0052 is not edited (forward-only), so the change is a new migration.
- Risks, and how they are contained: `record_append` gains EXECUTE on `decision_login_tenant()` and a second SELECT policy on `decision_record` that matches the calling login's own tenant; the helper is owned by `record_append`, executable by the migrating role alone, returns one boolean and reads a row only for the login's tenant (function and policy both). Thirteen hand mutants were run against the migration (below).
- Tests added (REQ-TRU-014, REQ-SEC-004, REQ-AUD-001, INV-21, INV-31, INV-32, INV-12): `TestAReplayedSpendOfAReleasedReservationIsRefused` (the old assertion pinned success and is corrected, A1010), `TestTheMeterFunctionsRefuseAnyIsolationLevelButReadCommitted`, `TestAReservationRestsOnTheTenantsOwnAllowDecision`, `TestADecisionIdIsAtMost128Characters`, `TestOnlyTrustCallsTheMeterAndNobodyButTheOwnerProvisions`, `TestExposureReserveDecidesOnTheMeterAfterItHasTheLock`, `TestExposureReleaseDecidesAfterItHasTheLock`, `TestExposureRecordLateDecidesAfterItHasTheLock`; the non-superuser test now runs release, record_late, the ALLOW read and both refusals; the direct-write refusals use complete rows and assert 42501; the three "no row" checks assert `pgx.ErrNoRows`.
- Regression cases added: the above. Hand mutants killed (twelve of thirteen): no isolation check (three, one per function), no released-replay refusal, no ALLOW check, any outcome accepted, id length unbounded (three), no lock line (three: reserve, release, record_late). One survivor, equivalent: dropping the tenant filter inside the helper while the policy still filters.
- Debt entries: P2 6 (a provisioned limit cannot be corrected, lowered or raised): filed in the `docs` register in its own pull request.
- Conflicts raised: none. To confirm (Architect): P2 6 is not built, because "raising needs a new version of the Founder's values" is not something the database can check; P2 7's cross-table concurrency test (slot, scope, exposure) needs a caller that takes all three and is not written.

## Pre-work for the next agent
- Exact next step: the first composition test for SR's condition: a pack that declares an envelope never yields `Meter.Declared: false` (set `Declared` from the pack and test it); then the spend transaction's three locks in order, with the test for it.
- Open questions (Architect): the revision row for a limit (P2 6); what releases a recorded late success (A893 gives REMEDY_UNDONE only).
- Files to read first: `services/core/migrations/0061_exposure_meter_hardening.sql` (the header carries the lock order), `services/core/platform/db/exposure_hardening_test.go`.
- Do not touch: `0052_exposure_meter.sql` once #1184 has merged.

# Session 2026-12-10 19:00 WAT · TRU-17 (A1113: Trust writes the exposure events)

State: In progress (written by a sub-agent of C2; unreviewed work until C2 verifies it and the pull request is read). Branch `feat/TRU-17-exposure-emitters`, cut from `integ/rec18-writer-out06` (not a PR).

## Session summary
- What changed (no PR yet, C2 opens it): the package `services/core/trust/exposure`. `Meter` (`Reserve`, `Release`, `RecordLate`, and the `...In` forms that run in a caller's transaction) calls the three writing functions of migration 0063 on Trust's login and appends `EXPOSURE_RESERVED`, `EXPOSURE_RELEASED` or `EXPOSURE_RECORDED` as `core-trust` in the same transaction; the payload's used and limit are the function's result, the unit and magnitude of a release are read from `exposure_entry` in that transaction. `Driver.ProcessWatchClosed` reads the tenant's verified Record rows (`PoolRows`: `record_read` login, `chain.ReadChain`, `chain.VerifyRows`), finds Outcome's `POST_REMEDY_WATCH_CLOSED` (written by `core-outcome` only) and releases for `NO_LATE_SUCCESS` (reason `WATCH_CLOSED`) or records for `LATE_SUCCESS` from the matching `INCIDENT_OPENED`. Typed errors by SQLSTATE (`errors.go`). Red `c7a145dba` (tests only; the package did not exist, so they did not build). A line in `trust/README.md` and the module README.
- Why: A1113 (who writes each event; A879, A893, A912); REQ-TRU-014, REQ-EXE-009, REQ-VER-007; INV-37, INV-11, INV-12, INV-21.
- Risks, and how they are contained: Tier 1 path (`trust/`). Nothing calls the package yet: no composition, no migration, no contract change, no change to Execution. Imports no Outcome or Execution package (a test lists the imports); writes no table itself (a test refuses INSERT, UPDATE and DELETE in the package). A replay writes nothing twice: the function is idempotent in the database, the Meter checks that this transaction inserted the row (`xmin`, same cast as migration 0060), and the Driver reads its own events from the Record. A held reservation is never released by an open watch or a confirmed remedy.
- Tests added (REQ-TRU-014, REQ-EXE-009, REQ-VER-007; INV-37, INV-11, INV-12, INV-21; EC-E16): 31 tests on a real database over a real signed chain, the Outcome events appended through the chain writer as `core-outcome` on Outcome's login. 22 hand mutants, all killed (the first run had five that did not compile and one survivor, the incident from any emitter; each was replaced by a compiling mutant and the survivor got `TestAnIncidentThatCoreOutcomeDidNotWriteIsNotRead`).
- Regression cases added: the forced append failure (no entry, no release row, no event), the replay, the race, the forged close and the forged incident.
- Debt entries: none.
- Conflicts raised: two (below).

CONFLICT DETECTED
Affected IDs: A879, A893, A912 (b), A1113, REQ-TRU-014, REQ-EXE-009, INV-03, INV-37, SoT 51; migrations 0049, 0052, 0056, 0061, 0063
Statements in conflict: "`EXPOSURE_RESERVED` | Trust | In the spend transaction (already ruled)" (DEC-2026-12-10-rulings-a1103-a1122, section 3, A1113) and "an `EXPOSURE_RESERVED` for this correction is written in the same spend transaction" (A912 (b)) vs "each power writes only its own tables" (A1113) and `exposure_reserve ... TO trust_rw` with "the meter is only safe in a READ COMMITTED transaction" (migration 0063)
Evidence: `execution/ledger/spend.go` runs the spend on `Ledger.Pool`, which "must run as the execution_rw role" (`ledger.go:34-37`), in `pgx.Serializable` (`retry.go:52`, spendWithRetry). `exposure_reserve` is `GRANT EXECUTE ... TO trust_rw` only and raises 25000 in any transaction that is not READ COMMITTED (0063, `exposure_reserve`). A login writes only its own emitter (0056 header: "the five power names (those logins' emitter, fixed by record_insert_t)"), so a core-trust event cannot be appended on the execution connection either. Execution and Trust therefore cannot share a transaction, and no Reserver port can put the reservation inside the spend without one of the changes below.
Proposed alternatives: (1) Trust reserves in its own transaction at decision time, with the ALLOW decision row (0061 header: "The Record row of the decision is written in the same transaction by Trust's recorder"); `Meter.ReserveIn` takes that transaction as it is. Blast radius: the wording of A879 and A912 (b) ("the spend transaction" becomes "the ALLOW decision's transaction"), `trust/recorder`; a grant that is never spent holds room with no release path (A893 names two reasons only), so a third reason or a release on grant expiry would need a ruling and a new migration. (2) Execution calls a `Reserver` port in a neutral package inside its spend, implemented by Trust on its own connection and transaction: not atomic with the spend (a crash between the two holds room for a write that never happened, or a write goes out unreserved if the order is the other); needs a ruling on the order and on the leak. Blast radius: `execution/ledger/spend.go`, the controller, a new neutral package. (3) A SECURITY DEFINER wrapper executable by `execution_rw` that reserves for the spend's decision under Trust's function: a new migration, Execution then writes Trust's tables through a definer (against A1113), and the isolation check of 0061 has to give way to SERIALIZABLE. Blast radius: a security review, 0063's guarantee.
Safer reading applied meanwhile (AGENT-20): nothing reserves, so no remedy is eligible under a declared envelope that needs a reservation; no change to `execution/ledger/spend.go`, no port, no migration. The Meter is built and tested so that whichever option is ruled can call it.
Decision required from: Architect and Founders (the ruling that fixes where the reservation is written, and its release path)

CONFLICT DETECTED
Affected IDs: A893, A1113, REQ-TRU-014, SOT-C-47, SOT-C-55
Statements in conflict: "`EXPOSURE_RELEASED` ... or when the remedy is undone, with `CORRECTION_CONFIRMED` (A893's 'remedy undone', `REMEDY_UNDONE` in migration 0052)" (A1113) vs no Record event type, payload member or table that carries `CORRECTION_CONFIRMED` for a remedy
Evidence: `CORRECTION_CONFIRMED` is a member of the effect-state lattice (`trust/lattice/lattice.go:28`, `contracts/state-registry.md` section 11 row "Effect state", enums.v2 and v3); `trust/finality` reads it as "a correction already exists" (REJECT, `finality.go:74`). The payloads of record-event.v4 minor 4.4 and the verdict reasons (`VerifierReason`) hold no effect state; `EffectFindingPayload.finding_answer` is FOUND, ABSENT_AUTHORITATIVE or NOT_YET_KNOWN. No code writes an event that says a remedy is undone. The wording of A893 ("the remedy is undone, with CORRECTION_CONFIRMED") and its reading by SR ("a confirmed remedy alone releases nothing") name no source Trust can read.
Proposed alternatives: (1) a Record event or a member of an existing payload, written by Outcome, that says the remedy was undone and which decision it undid (a contract change, a new minor of record-event.v4, AGENT-15); Trust then reads it as it reads the close of a watch. (2) a port that Trust's own reconciliation fills when it reads `CORRECTION_CONFIRMED` for the counter-correction of a remedy; the Record would hold that reading as `STATE_RECONCILED`, whose payload is not defined. Blast radius for both: the contract, Outcome's or the reconciler's writer, one more driver case.
Safer reading applied meanwhile (AGENT-20): the Driver releases only on the close of a watch. `Meter.Release` with `RemedyUndone` is built and tested (the event carries `REMEDY_UNDONE`), but no driver calls it. A confirmed remedy with its watch still open releases nothing (tested).
Decision required from: Architect

Also open, not a conflict: no ruling defines an event that closes an incident, so a late success keeps its room taken for good ("until the incident closes", A893). Nothing was invented. And `ExposureRecordedPayload.magnitude` is described as "the realised exposure, the reserved magnitude of the decision"; the Driver writes the incident's magnitude (the realised exposure), which equals the reserved one in the tests; where the two differ, the meter keeps the reserved one and the event says the realised one. For the Architect: whether a realised exposure above the reservation must be refused or escalated.

## Pre-work for the next agent
- Exact next step: the two decisions above. Then: option (1) of the first one calls `Meter.ReserveIn` in `trust/recorder.Writer.Write`'s transaction; the composition root wires `Driver` with `PoolRows` over the tenant's `record_read` login and the Meter over its `trust_rw` login, and runs `ProcessWatchClosed` from a Trust activity (workflow code does no I/O, INV-30).
- Open questions (owner): where the reservation is written and how a reservation that is never spent is released (Architect); the source of "remedy undone" (Architect); what closes an incident (Architect); realised above reserved (Architect).
- Files to read first: `services/core/trust/exposure/README.md`, `services/core/migrations/0063_exposure_unit.sql` (the three functions), `services/core/execution/ledger/spend.go`.
- Do not touch: migrations 0052, 0061, 0063 (merged or claimed), `execution/ledger/spend.go` until the first conflict is ruled.

# Session 2026-12-10 21:30 WAT · TRU-17 (round 3: A1129, A1130, A1131, A1134)

State: In progress (written by a sub-agent of C2; unreviewed work until C2 verifies it and the pull request is read). Branch `feat/TRU-17-exposure-emitters` (PR #1488), base `integ/rec18-writer-out06`. The OUT-07 branch is not merged here, and migration 0064 is absent on this branch (`Migrate` accepts a gap).

## Session summary
- What changed (no PR opened by this session): the reservation moves to grant issue (`trust/recorder.Writer.Write` calls `Meter.ReserveIn` in the decision's transaction, A1130; this resolves the first CONFLICT above by its option (1) and the safer reading it named no longer applies); migration `0065_exposure_grant_expiry.sql` (third release reason GRANT_EXPIRED, `exposure_release_expired_grant`, `exposure_excess`, `exposure_record_realised`, `used` counts the excess); `Meter.ReleaseExpiredGrant` and `Driver.ProcessExpiredGrants` (A1130); the incident re-check in the release transaction (A1129); the excess as the magnitude of EXPOSURE_RECORDED, a real effect never refused (A1134); no release for REMEDY_UNDONE and nothing for CORRECTION_CONFIRMED (A1131).
- Why: rulings A1129, A1130, A1131, A1134 of DEC-2026-12-10-rulings-a1123-a1147 (interim until its pull request merges); REQ-TRU-014, REQ-EXE-009, REQ-VER-007, REQ-EXE-001; INV-32, INV-03, INV-17, INV-21, INV-12.
- Risks, and how they are contained: Tier 1 (trust, a migration). `execution/ledger/spend.go` is not touched and nothing under `execution/` calls the Meter (a test walks the tree). Trust reads no Outcome table (a test lists every SQL string of the package). The grant's expiry is one function with one new UPDATE policy for the definer whose WITH CHECK admits only EXPIRED; `execution_rw` keeps the older right (0012) to move a grant's status, which gives no room back. Every Meter call takes the Record head, then the grant row, then the meter's lock, so the recorder's transaction (head first) cannot deadlock with it.
- Tests added: `platform/db/exposure_grant_expiry_test.go`, `trust/exposure/{expiry,realised,incident_guard}_test.go`, `trust/recorder/reservation_test.go`, `trust/exposure/boundary_test.go` (two new tests), and the late-success tests of `driver_test.go` and `meter_test.go` changed to the excess.
- Regression cases added: the red commit of this session; the forced append failure for the expiry and for the excess; the race of a spend against an expiry in both orders; the incident that appears between the first read and the release; Outcome's uncommitted incident.
- Debt entries: none.
- Conflicts raised: see below.

Corrections made to the red commit's own tests in the green commit (test code only, no assertion weakened): a missing `after` identifier in `expiry_test.go`, grant fixtures without `capability_id` and `target_ref` (the dispatch-budget trigger of migration 0023 reads them), a second login of one name in one test, the use of `time.Now` in a test (the clock lint), and the superuser `admin` INSERT of `exposure_excess` in the db test (row security does not bind a superuser; the privilege check stays for the power roles).

Design notes the reviewer should read first:
- One reservation per decision at the first reserving step: `StepReservations` is index-aligned with `Steps`; the first non-nil entry reserves right before its step's grant; a second non-nil entry is `ErrRequest` (a decision reserves once; the later steps' exposure is not summed here, which is a decision for the Architect if a decision needs more than one reservation). The room of such a decision comes back only when no grant of it is SPENT or live (or has a spend row): the last sibling to expire releases it.
- `exposure_excess` keys its rows by incident id (the join to the Record's EXPOSURE_RECORDED); the ruling asked for an event reference, and the incident id is that reference. An excess of 0 writes no event (the contract's magnitude is at least 1); a nullable `incident_id` on `exposure_late_success` is its replay marker.
- A late success of a decision with no reservation is recorded in full when the unit has an envelope, and is `ErrNoEnvelope` (surfaced, not dropped) when it has none.
- `exposure_record_late` (0052) is kept and no longer called by Trust.
- A1129: the database half (a constraint or trigger on Outcome's side) is not this task's. Trust's half re-reads the Record in the release transaction after it holds the chain head; an incident found there is `ErrIncidentOnWatch` on every run and its late success is recorded instead.

CONFLICT DETECTED
Affected IDs: A1130, A1131, REQ-EXE-001, INV-17, migration 0012
Statements in conflict: "the grant moves to EXPIRED inside the definer function, with no widening of table policies" (A1130) vs `decision_grant_status`, the UPDATE policy of migration 0012 for `execution_rw` (`USING (tenant_id = decision_login_tenant())`), which lets Execution move ANY of its tenant's ISSUED grants to EXPIRED or VOID without Trust (guard trigger 0014 allows ISSUED to any status)
Evidence: `migrations/0012_decision_record.sql:108`; `migrations/0014_grant_spent_void.sql` (the guard); `migrations/0065_exposure_grant_expiry.sql` adds one policy for the definer only (`decision_grant_expire`, WITH CHECK status = 'EXPIRED')
Proposed alternatives: (1) leave as is: Execution's older right gives no room back, because only `exposure_release_expired_grant` releases for GRANT_EXPIRED, so a grant that Execution moves to EXPIRED keeps its room until the watch or a new decision closes it (the safe direction); (2) a later migration narrows `decision_grant_status` to the transitions Execution needs (ISSUED to SPENT, SPENT to VOID), which is a change to Execution's rights and is not made here
Safer reading applied meanwhile (AGENT-20): (1); no policy of Execution is changed
Decision required from: Architect

## Pre-work for the next agent
- Exact next step: C2 reads the diff and opens nothing from this session; the composition root builds `StepReservations` from the finality table's `Reserve` and the pack's unit (no caller does yet), wires `Writer.Reserver` with the Meter and runs `Driver.ProcessWatchClosed` and `Driver.ProcessExpiredGrants` on a schedule from configuration.
- Open questions (owner): more than one reservation per decision (Architect); narrowing Execution's grant-status policy (Architect); the number of the migration at merge (Steward, A34).
- Files to read first: `services/core/migrations/0065_exposure_grant_expiry.sql` (the header), `services/core/trust/exposure/README.md`, `services/core/trust/exposure/expiry.go`.
- Do not touch: migrations 0052, 0061, 0063, `execution/ledger/spend.go`.

# Session 2026-12-10 23:35 WAT · TRU-17 (A1138: the end-to-end test of Outcome's events to Trust's release decision)

State: In progress (written by a sub-agent of C2; unreviewed work until C2 verifies it and the pull request is read). Branch `test/TRU-17-outcome-to-trust-release`: the head of #1490 (OUT-06 slice 3, with #1487's migration 0064) merged with #1488 (TRU-17, migration 0065) and the integration branch. The merge built and vetted as it was; no fix to it was needed.

## Session summary
- What changed (no PR opened by this session): a new test-only package `services/core/adapters/exposure_e2e/` (no production code) with six scenario tests, a powers test and a boundary test; its README; a row in `adapters/README.md`. Nothing under `trust/`, `outcome/`, `migrations/` or `contracts/` is touched.
- Why: A1138 ("Outcome's events lead Trust's driver to release or keep the room, through the Record only"); REQ-TRU-014, REQ-VER-007, REQ-AUD-001; INV-37, INV-32, INV-11, INV-12, INV-21.
- Risks, and how they are contained: a test-only package under `adapters/`, where the import lint allows both powers (`outcome_e2e` does the same). It imports `trust/exposure`, `outcome/postremedy`, `outcome/store` and `outcome/effectfinding` in test files only; a test asserts neither production package reaches the other or this package, directly or through its imports. The two powers share only `internal/contracts`, `record/` and `platform/`.
- Tests added (REQ, INV, US or EC IDs): `TestA1138NoLateSuccessReleasesTheRoomThroughTheRecordOnly`, `TestA1138ALateSuccessAfterTheWatchOpenedReleasesNothingAndRecordsTheExcess` (two cases), `TestA1147aTheOriginalsLateSuccessBeforeTheWatchOpensIsCaughtAtOnceAndTrustNeverReleases`, `TestA1129AMistakenNoLateSuccessCloseWithAnIncidentIsRefusedByTheDatabaseAndByTrustsRecheck`, `TestA1130AnUnspentExpiredGrantIsReleasedByTrustAndASpentGrantsReservationIsNot`, `TestA1138ReplaysOfOutcomesOpenersAndTrustsDriverWriteNothingTwice`, `TestA1138TheTwoPowersMeetOnlyInTheRecord`, `TestNeitherProductionPackageImportsTheOtherNorTheE2EPackage`, `TestNoFileOfEitherPackageNamesTheOtherPowerOrThisPackage`, `TestThisPackageHasNoProductionCode`.
- Regression cases added: none beyond the tests; no defect was found in the merged code of #1488 or #1490.
- Red: none. The package did not exist, and every scenario passed on its first run once the harness compiled (the failures seen on the way were this harness's own: a second login of one name, an expectation of the Record's order, a clock advanced past the database's own now()). The tests were checked by four hand mutants of the production code, each reverted and none committed: the Driver's re-check of the Record removed (killed by the A1129 test), a LATE_SUCCESS close released instead of recorded (killed by scenarios 2, 3 and 6), a first read that finds the original not closing the watch (killed by scenarios 3 and 6), a replayed release reported as a release again (killed by scenario 6).
- Debt entries: none.
- Conflicts raised: one, below.

CONFLICT DETECTED
Affected IDs: A1138 (the brief's scenario 3), A985, A1146, A1147 (a); REQ-VER-007, REQ-EXE-009; INV-37
Statements in conflict: the brief says the A985 path is "effect finding on the remedy's slot settling UNKNOWN -> APPLIED, then the finding store's watch opener" vs the merged code, where `FindingStore.write` records the EFFECT_CONFIRMED finding (`effect_slot_record_effect_finding`) and opens the watch, and nothing in non-test Go calls `effect_slot_settle`, so the slot stays UNKNOWN
Evidence: `services/core/outcome/store/finding.go` (`write`: no settle call); `status/OUT-06.md` lines 64 and 114 ("A FOUND finding does not settle the slot"); `services/core/outcome/README.md` line 41; `status/EXE-14.md` line 134 ("no caller exists yet"); `services/core/migrations/0059_effect_slot_findings_move_unknown.sql` (`effect_slot_settle`, Outcome login only). Observed in this session: after the A985 finding the remedy's epoch 2 reads UNKNOWN.
Proposed alternatives: (1) leave as is: scenario 3 asserts the EFFECT_CONFIRMED finding row, the ACHIEVED verdict, the watch and its incident and close, and that the slot is not released; the APPLIED move is another task's (the settle call and the EFFECT_SLOT_APPLIED writer); (2) a later PR adds the settle call to the finding store and this test then asserts APPLIED
Safer reading applied meanwhile (AGENT-20): (1); the test calls no settle function and asserts nothing about APPLIED
Decision required from: Architect (whose task owns the call of `effect_slot_settle`)

## Pre-work for the next agent
- Exact next step: C2 reads the diff and opens the pull request (this session opened none); when the settle call lands, change the slot assertion of the A1147 test to APPLIED.
- Open questions (owner): who calls `effect_slot_settle` (Architect); whether the verdict store's opener (A1132) needs its own end-to-end case through the verifier's receipt world (C2).
- Files to read first: `services/core/adapters/exposure_e2e/README.md`, `world_test.go`, `scenarios_test.go`.
- Do not touch: `trust/`, `outcome/`, migrations 0063 to 0065 (other branches own them); `tools/ci/go_shard_weights.json` (a package not listed counts 2 seconds).

# Session 2026-12-11 09:30 WAT · TRU-17 (A1158, A1159, A1169)

## Session summary
- What changed (PR links): #1488, migration 0065 edited in place (unmerged). A1158 and A1169: `exposure_release_expired_grant` also releases the room of a grant Execution set to EXPIRED or VOID (never spent, read from `grant_spend` after the grant row lock; the status is left as set, so a released grant never returns to ISSUED); the sweep's candidates include those grants. A1159: the driver records ErrIncidentOnWatch once per watch (the run that records the late success) and skips the watch afterwards as AlreadyHandled, with no error.
- Why: rulings A1158, A1159, A1169 of DEC-2026-12-11-rulings-a1148-a1166.
- Risks, and how they are contained: a VOID grant with a spend row is refused by the ledger read; the row lock is the same one Execution's spend conflicts with.
- Tests added (REQ-TRU-014; INV-32, INV-21): `TestAGrantEndedUnspentByExecutionReleasesItsRoomWhoeverSetIt`, `TestAnUnspentGrantIsReadFromTheSpendLedgerAndNotFromTheStatus`, `TestTheReleaseOfAnEndedGrantTakesTheGrantRowLockBeforeItReadsTheLedger`, `TestAGrantWhoseRoomWasReleasedNeverReturnsToIssued`; the two incident-on-watch tests now assert the skip on runs 2 and 3 (red `f0f3628d5`).
- Regression cases added: the above.
- Debt entries: none.
- Conflicts raised: none. The reason of a release for a VOID grant is GRANT_EXPIRED (no new enum; the contract has three reasons): say if the Architect wants a fourth.

## Pre-work for the next agent
- Exact next step: A1156 (cmd/core composes the watcher and the driver) is not done.
- Open questions (owner): the reason name for a VOID grant's release (Architect).
- Files to read first: `trust/exposure/watch.go` (`incidentOnWatch`), `expiry.go`, `0065`.
- Do not touch: 0012, 0014.


# Session 2026-12-11 16:00 WAT · TRU-17 (round 5: GRANT_VOIDED, A1182, A1187)

## Session summary
- What changed (PR link: noema#1488): the branch merged `feat/REC-20-reason-on-refusals` (noema#1503, record-event minor 4.5). `0065` (edited in place, unmerged) admits a fourth release reason, GRANT_VOIDED, and `exposure_release_expired_grant` writes it when the grant it releases is VOID (EXPIRED stays GRANT_EXPIRED); `exposure_release()` still refuses both. `exposure.Meter.ReleaseExpiredGrantIn` reads the reason the database wrote and carries it on EXPOSURE_RELEASED (`GRANT_VOIDED` is a new `exposure.Reason`, refused in a `ReleaseRequest`).
- Why: A1182 (a VOID grant's release is recorded as GRANT_VOIDED in the 4.5 batch with its migration, never as GRANT_EXPIRED); A1187 condition 1 (GRANT_VOIDED lands before the expiry sweep is wired into a running core; the sweep is NOT wired by this pull request).
- Risks, and how they are contained: Tier 1 (migration, trust). The CHECK of an unmerged table changes in place; the function answers the same columns. Tests: `TestTheRoomOfAVoidGrantIsReleasedWithTheReasonGrantVoided`, the reason-check test (four reasons), `TestAGrantEndedUnspentByExecutionReleasesItsRoomWhoeverSetIt` (VOID asserts GRANT_VOIDED in the payload and the row), `TestAReleaseRequestCannotNameTheGrantExpiredReason` (both reasons). Red first (`8c346ae6f`).
- Tests added (REQ-TRU-014, REQ-AUD-001; INV-32): the same. Regression cases added: the same.
- Debt entries: none.
- Conflicts raised: none. The open question of the previous round (the reason name) is answered by A1182.

## Pre-work for the next agent
- Exact next step: the sweep's composition (A1156, A1187) is a separate pull request (noema, branch `feat/STM-01-watch-window-and-sweeps`).
- Open questions (owner): none.
- Files to read first: `migrations/0065_exposure_grant_expiry.sql` (the function), `trust/exposure/meter.go` (`ReleaseExpiredGrantIn`).
- Do not touch: 0012, 0014.

# Session 2026-12-11 20:20 WAT · TRU-17 (noema#1503 merged: retarget to main)
## Session summary
- What changed (PR: noema#1488): the pull request is retargeted to `main` (noema#1503 merged); `main` merged in, no conflict. The blocking neutrality ratchet of PCK-07 (A1051) now applies to the branch: five hits of `ledger` in comments and one failure message (the new `0065_exposure_grant_expiry.sql`, `boundary_test.go`, `expiry_test.go`, `unspent_test.go`) are reworded to "the spend record"; no exemption added, no baseline raised, no assertion edited.
- Why: the guard failed the branch against `main`'s baseline (new files carry a count of 0).
- Risks, and how they are contained: a comment in an unmerged migration changed (the SQL is unchanged). 0065: the first of noema#1501 and noema#1488 to merge keeps it, the other renumbers (A1217).
- Tests added: none. Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR and one independent role read; renumber 0065 at merge if noema#1501 merges first.
- Do not touch: 0012, 0014.

# Session 2026-12-11 21:00 WAT · TRU-17 (A1220 renumber, A1221 conflicts)
## Session summary
- What changed (PR: noema#1488): (1) A1220: the migration is renumbered from 0065 to 0068 (`0068_exposure_grant_expiry.sql`; noema#1501 keeps 0065, noema#1508 holds 0067). Every reference moves with it: the file, `migrations/README.md` (the entry follows 0066's), `platform/db/exposure_grant_expiry_test.go` (the expected file name), `platform/db/rls_paths_test.go`, `trust/exposure` (doc, meter, errors, README, `expiry_test.go`), and one line of `contracts/README.md` that names the migration. The SQL is unchanged except its own number in two comments. Earlier session sections of this file and other pull requests' notes keep the number they were written under (the history stays true to its date).
- (2) A1221, conflict 1 (the reservation cannot be in the spend transaction): resolved as A1130 has it and as round 3 built it. Trust reserves in its own grant transaction through `Meter.ReserveIn` (`trust/recorder.Writer.Write`); a grant that is never spent gives its room back through the expiry sweep, with GRANT_EXPIRED for an expired grant and GRANT_VOIDED for a void one (A1182). Nothing in Execution calls the meter. The options (2) and (3) of the conflict block are not taken.
- (3) A1221, conflict 2 (no Record source for "remedy undone with CORRECTION_CONFIRMED"): my safer reading stands. The driver releases only on the close of a watch and on grant expiry; `Meter.Release(REMEDY_UNDONE)` is built and tested and no driver calls it (A1131).
- (4) The open points are after G1 (A1221): when the realised amount is above the reserved one, the excess is recorded as EXPOSURE_RECORDED (built, A1134) and Outcome opens an incident; the closing of an incident is not built here.
- Why: A1220 and A1221.
- Risks, and how they are contained: Tier 1 (migration, Trust). A rename of an unmerged migration: no database has it applied, and the migration list is read from the embedded directory, so the number is the only change. The migrations README carries a line for 0066 on `main` that still says "0065 is TRU-17's, unmerged"; it is a merged entry and is not edited here (0065 is noema#1501's).
- Tests added: none; one expectation edited (disclosed): `exposure_grant_expiry_test.go` expects the file name `0068_exposure_grant_expiry.sql`. Regression cases added: none. Debt entries: none. Conflicts raised: none; the two of the PR body are answered (A1221).

## Pre-work for the next agent
- Exact next step: C1 reads both migrations (0067 in noema#1508, 0068 here); SR reads this one.
- Open questions (owner): none for G1; after G1: realised above reserved, and Outcome's incident (Architect).
- Files to read first: `migrations/0068_exposure_grant_expiry.sql`, `trust/exposure/expiry.go`, `trust/recorder` (`ReserveIn`).
- Do not touch: 0012, 0014, 0052, 0061, 0063.
