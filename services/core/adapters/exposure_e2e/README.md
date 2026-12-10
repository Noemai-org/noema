# services/core/adapters/exposure_e2e

Date: 2026-12-10 · Status: test-only package (no production code); built for A1138 (TRU-17, with OUT-06 and OUT-07) · SYNTHETIC data only

## What this is for

The one end-to-end test of Outcome's post-remedy events leading Trust's driver to release or keep the room of an exposure reservation, **through the Record only** (A1138). Outcome writes with its own tenant login (`outcome_rw`: the post-remedy writer, the finding store that opens the watch in the A985 finding's own transaction). Trust's `Driver` reads the tenant's verified Record rows with its own `record_read` login and moves the meter with its own `trust_rw` login. No object passes from one to the other; neither reads the other's tables. It lives under `adapters/` for the reason `outcome_e2e` does: `import-boundary` forbids `trust` and `outcome` from importing each other, in test files too, so only a composition-layer test package can hold both. Neither `trust/exposure` nor `outcome/postremedy` imports the other or this package (a test checks it, transitively).

## Tasks and requirements

- TRU-17 (PR #1488), OUT-06 slice 3 (PR #1490), OUT-07 (PR #1487): A1129, A1130, A1131, A1132, A1133, A1134, A1138, A1147. REQ-TRU-014, REQ-VER-007, REQ-EXE-009, REQ-AUD-001, REQ-SEC-004. INV-37, INV-32, INV-11, INV-12, INV-21, INV-38.

## What is done

Each scenario starts from a real reservation made through Trust's `Meter` (`EXPOSURE_RESERVED` as `core-trust`) and asserts, in order: the Record's events with their emitters and that the chain verifies (`chain.VerifyRows` and `chain.Verify`), the meter as Trust's login reads it, and the tables' rows as their owners read them (Outcome through `post_remedy_watch_read` and `incident_read`, Trust through its own tables).

| Test | Scenario |
|---|---|
| `TestA1138NoLateSuccessReleasesTheRoomThroughTheRecordOnly` | 1. watch opened, first read finds nothing, window ends, `NO_LATE_SUCCESS` close; Trust writes `EXPOSURE_RELEASED{WATCH_CLOSED}`; a reservation of the freed size is then admitted |
| `TestA1138ALateSuccessAfterTheWatchOpenedReleasesNothingAndRecordsTheExcess` | 2. incident and `LATE_SUCCESS` close with the incident id and the evidence hash; realised above the reservation: `EXPOSURE_RECORDED` for the excess, meter over its cap, new reservation refused; realised equal: held late, no event; no `EXPOSURE_RELEASED` in either |
| `TestA1147aTheOriginalsLateSuccessBeforeTheWatchOpensIsCaughtAtOnceAndTrustNeverReleases` | 3. the remedy is UNKNOWN; the A985 finding (EFFECT_CONFIRMED, FOUND) makes it ACHIEVED and the finding store opens the watch in its transaction; the first read finds the original: incident and `LATE_SUCCESS` close in the opening transaction; the Driver run twice never releases |
| `TestA1129AMistakenNoLateSuccessCloseWithAnIncidentIsRefusedByTheDatabaseAndByTrustsRecheck` | 4. raw `post_remedy_watch_close(NO_LATE_SUCCESS)` with an incident: SQLSTATE 23000; the writer: `ErrIncidentOnWatch`; with a `NO_LATE_SUCCESS` close of `core-outcome` appended to the Record after the incident (through the chain appender, no table function) Trust's Driver releases nothing, records the excess and returns `ErrIncidentOnWatch` on every run |
| `TestA1130AnUnspentExpiredGrantIsReleasedByTrustAndASpentGrantsReservationIsNot` | 5. an expired, never-spent grant: `EXPOSURE_RELEASED{GRANT_EXPIRED}` and the room is usable; a spent grant's reservation is not released, however late the sweep |
| `TestA1138ReplaysOfOutcomesOpenersAndTrustsDriverWriteNothingTwice` | 6. every opener, closer and driver run again (the Driver three at once): no event or row twice, the meter does not move |
| `TestA1138TheTwoPowersMeetOnlyInTheRecord` | each login's refusal on the other's tables and functions (42501), the forged appends of the other power's events refused, another tenant sees nothing |
| `TestNeitherProductionPackageImportsTheOtherNorTheE2EPackage` and two more | the boundary: neither production package reaches the other or this package, directly or through its imports; this package holds no production code |

## What is not done

- The verdict store's opener (A1132: the watch opens in the transaction of the remedy's ACHIEVED verdict) is not run end to end: it needs the verifier's receipt world. The finding store's opener (A1147) and the post-remedy writer's own open are.
- The find_effect port of the A985 finding is a fixed answer (the remedy's command was found), the connector's answer as data; the late read of the original in scenario 2 is appended as Outcome's own `VERIFICATION_READ` because the database refuses a slot finding on the original's released epoch (A1133). No failure mode is mocked.
- A FOUND finding does not move the slot UNKNOWN to APPLIED on this branch: nothing calls `effect_slot_settle` (`status/OUT-06.md`). Scenario 3 asserts the finding row and that the slot is not released, not APPLIED. Reported as a CONFLICT with the brief in `status/TRU-17.md`.
- The test clock is the real instant plus a forward offset (`driftClock`), so the database's own `now()` and the writers' clock agree; windows end when the test advances it.
- `testpg` makes one login per power and tenant, so Trust's Driver, Outcome's writer and the test's own audit read share the tenant's one `record_read` login.

## Blockers and constraints

- Imports `trust/exposure`, `outcome/postremedy`, `outcome/store` and `outcome/effectfinding` in test files only. No production code (`boundary_test.go`). No CODEOWNERS line. `tools/ci/go_shard_weights.json` has no entry for this package (an unlisted package counts 2 seconds; the package takes about 8 s).

## What it needs

PostgreSQL with pgsodium (the tests start a throwaway server through `internal/testpg`, or use `NOEMA_TEST_DATABASE_URL`); `go` on the path for the boundary test.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/exposure | the Meter and the Driver under test | [services/core/trust/exposure](../../trust/exposure) |
| outcome/postremedy | the post-remedy writer under test | [services/core/outcome/postremedy](../../outcome/postremedy) |
| outcome/store | the finding store that opens the watch (A1147) | [services/core/outcome/store](../../outcome/store) |
| record/chain | the Record both read and write | [services/core/record/chain](../../record/chain) |
| outcome_e2e | the sibling end-to-end package | [services/core/adapters/outcome_e2e](../outcome_e2e) |

## How to run its tests

From `services/core/`: `go test ./adapters/exposure_e2e/... -count=1`.
