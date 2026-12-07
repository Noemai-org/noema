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
- What changed (PR noema#1405, stacked on #1184): red `69b1d78c` (tests only); the green adds migration `0059_exposure_meter_hardening.sql` (three functions replaced, one definer helper, one policy), the README paragraph and the `rls_paths_test.go` review entry for `exposure_decision_is_allow`.
- Why: A1010 and C2's read of 0052 (P2 1, 2, 3, 4, 5, 7, 8) with SR's condition; 0052 is not edited (forward-only), so the change is a new migration.
- Risks, and how they are contained: `record_append` gains EXECUTE on `decision_login_tenant()` and a second SELECT policy on `decision_record` that matches the calling login's own tenant; the helper is owned by `record_append`, executable by the migrating role alone, returns one boolean and reads a row only for the login's tenant (function and policy both). Thirteen hand mutants were run against the migration (below).
- Tests added (REQ-TRU-014, REQ-SEC-004, REQ-AUD-001, INV-21, INV-31, INV-32, INV-12): `TestAReplayedSpendOfAReleasedReservationIsRefused` (the old assertion pinned success and is corrected, A1010), `TestTheMeterFunctionsRefuseAnyIsolationLevelButReadCommitted`, `TestAReservationRestsOnTheTenantsOwnAllowDecision`, `TestADecisionIdIsAtMost128Characters`, `TestOnlyTrustCallsTheMeterAndNobodyButTheOwnerProvisions`, `TestExposureReserveDecidesOnTheMeterAfterItHasTheLock`, `TestExposureReleaseDecidesAfterItHasTheLock`, `TestExposureRecordLateDecidesAfterItHasTheLock`; the non-superuser test now runs release, record_late, the ALLOW read and both refusals; the direct-write refusals use complete rows and assert 42501; the three "no row" checks assert `pgx.ErrNoRows`.
- Regression cases added: the above. Hand mutants killed (twelve of thirteen): no isolation check (three, one per function), no released-replay refusal, no ALLOW check, any outcome accepted, id length unbounded (three), no lock line (three: reserve, release, record_late). One survivor, equivalent: dropping the tenant filter inside the helper while the policy still filters.
- Debt entries: P2 6 (a provisioned limit cannot be corrected, lowered or raised): filed in the `docs` register in its own pull request.
- Conflicts raised: none. To confirm (Architect): P2 6 is not built, because "raising needs a new version of the Founder's values" is not something the database can check; P2 7's cross-table concurrency test (slot, scope, exposure) needs a caller that takes all three and is not written.

## Pre-work for the next agent
- Exact next step: the first composition test for SR's condition: a pack that declares an envelope never yields `Meter.Declared: false` (set `Declared` from the pack and test it); then the spend transaction's three locks in order, with the test for it.
- Open questions (Architect): the revision row for a limit (P2 6); what releases a recorded late success (A893 gives REMEDY_UNDONE only).
- Files to read first: `services/core/migrations/0059_exposure_meter_hardening.sql` (the header carries the lock order), `services/core/platform/db/exposure_hardening_test.go`.
- Do not touch: `0052_exposure_meter.sql` once #1184 has merged.
