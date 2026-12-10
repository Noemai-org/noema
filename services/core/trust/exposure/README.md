# trust/exposure

Date: 2026-12-10 · Status: TRU-17, round 3 (A1113, A1129, A1130, A1131, A1134); the reservation is made at grant issue by `trust/recorder`, and an unspent grant's room comes back at expiry

## What this is for

Trust's writer of the three exposure events and the driver that reads Outcome's close of a watch from the Record. The meter is a row in PostgreSQL (migrations 0063 and 0065: `exposure_reserve`, `exposure_release`, `exposure_record_late`, `exposure_record_realised`, `exposure_release_expired_grant`, all executable by `trust_rw` only). This package calls those functions on Trust's own login and appends the matching event as `core-trust` **in the same transaction**: if the append fails, the function's change is rolled back with it (PERD 32.4, EC-E16). It decides nothing: the database function decides, the Record says what happened.

## Tasks and requirements

- TRU-17 (A1113): REQ-TRU-014; REQ-EXE-009, REQ-VER-007, REQ-AUD-001; SoT INV-32, INV-37, INV-11, INV-12, INV-21, INV-14, INV-30.
- Payloads: the closed objects of `record-event.v4` minor 4.4 ([REC], OD-P-184): `ExposureReservedPayload`, `ExposureReleasedPayload`, `ExposureRecordedPayload`; read from Outcome: `PostRemedyWatchClosedPayload`, `IncidentOpenedPayload`.

## What is done

| Piece | What it does |
|---|---|
| `Meter.Reserve` / `ReserveIn` | `exposure_reserve`, then `EXPOSURE_RESERVED` with the function's used and limit. Typed errors: `ErrEnvelopeExceeded` (23X01), `ErrNoEnvelope` (23X02), `ErrNotAllowDecision` (23X07), `ErrReleasedReplay` (23X06), and the others of `errors.go`, by SQLSTATE only. |
| `Meter.Release` / `ReleaseIn` | `exposure_release` with `WatchClosed` or `RemedyUndone`, then `EXPOSURE_RELEASED`. The unit and the magnitude of the event are the reservation's own, read from `exposure_entry` in the same transaction. `ReleaseRequest.Recheck` runs after the transaction holds the Record's chain head and before the function (A1129). `GrantExpired` is not a `ReleaseRequest` reason. |
| `Meter.RecordLate` / `RecordLateIn` | `exposure_record_realised` (A1134): the incident's FULL realised magnitude is covered by the reservation while it is held and not released; the EXCESS, `max(0, realised - reserved)` (the whole amount when released or when there is no reservation), is stored in `exposure_excess` and written as `EXPOSURE_RECORDED` (magnitude = the excess, at least 1). An excess of 0 writes no event and marks the reservation held late. The meter may stand over its cap; a new reservation is then refused (23X01); a real effect never is. The unit must be the reservation's (`ErrUnitMismatch`); a unit with no envelope is `ErrNoEnvelope`. |
| `Driver.ProcessWatchClosed` | Reads the tenant's verified Record rows (`PoolRows`: a `record_read` login, `chain.ReadChain` then `chain.VerifyRows`), finds `POST_REMEDY_WATCH_CLOSED` written by `core-outcome`. `NO_LATE_SUCCESS` gives release (`WATCH_CLOSED`) and `EXPOSURE_RELEASED`, **unless the Record holds an `INCIDENT_OPENED` of `core-outcome` for the decision** (A1129): the release transaction takes the Record's chain head, re-reads the verified Record through `RecordRows`, and on an incident releases nothing, records the incident's late success instead (once) and returns `ErrIncidentOnWatch` on every run (action `INCIDENT_ON_WATCH`). An unreadable Record, or an unreadable `INCIDENT_OPENED` of Outcome, releases nothing. `LATE_SUCCESS` gives `RecordLate` from the matching `INCIDENT_OPENED` (its unit and full magnitude): action `RECORDED` (event written), `LATE_HELD` (no excess, no event). It is keyed by incident id; the Driver releases only on a watch close and on grant expiry (A1131), never for `REMEDY_UNDONE`, and does nothing for `CORRECTION_CONFIRMED`. |
| `Meter.ReleaseExpiredGrant` / `ReleaseExpiredGrantIn` | `exposure_release_expired_grant` (migration 0065), in one call: `FOR UPDATE` on the grant row; refuses unless the grant is ISSUED, never spent and `expires_at <= now` (`ErrGrantNotExpirable` 23X09; `ErrNoGrant` 23X08 for none of the tenant's); moves it to EXPIRED; releases the decision's reservation with the reason `GRANT_EXPIRED` and writes `EXPOSURE_RELEASED`, only when no other grant of the decision is SPENT, live or has a spend row, and no late success is held. |
| `Driver.ProcessExpiredGrants(ctx, tenant, now)` | The sweep: the tenant's ISSUED grants at or past expiry, never spent, whose decision holds an unreleased reservation, each in its own transaction (`ExpiredReleased` or `ExpiredKept`). A grant spent in between is skipped (the spend won). |

A replay writes nothing twice: the database counts a replay once, the Meter asks whether this transaction inserted the row (`xmin`) and writes the event only if it did, and the Driver also skips a decision whose `EXPOSURE_RELEASED` or `EXPOSURE_RECORDED` is already on the Record.

**Lock order.** Every call of the Meter takes the Record's chain head first (`record_lock_head_t`, free to take again in the same transaction), then the grant row, then the meter's advisory lock (0061). The decision's own transaction holds the head from `DECISION_MADE`, so no two transactions can wait on each other.

**One reservation per decision.** The reservation is made once, at the first reserving step (`recorder.Request.StepReservations`); `exposure_reserve` counts a decision once. Its room therefore comes back only when no grant of the decision is spent or live: the last sibling to expire releases it, and a spent grant keeps it until the watch closes.

The event is `core-trust`, actor `core-trust`, `schema_version` `4.0` (the writer's default for a type only record-event.v4 has), `object_ref` the decision id, and the correlation of the request (for the Driver, the correlation of the close of the watch).

## What is not done

- **Nothing reserves from Execution.** The reservation is made in the decision's transaction (A1130): `execution/ledger/spend.go` is untouched. `execution_rw` keeps its older right to move a grant's status (0012); that right gives no room back, because only `exposure_release_expired_grant` releases for `GRANT_EXPIRED`.
- **The release for an undone remedy (A1131).** `Meter.Release(RemedyUndone)` stays built and tested and is called by nothing; nothing is added for `CORRECTION_CONFIRMED`.
- **Closing an incident.** A late success keeps the room taken "until the incident closes" (A893); no ruling defines an event that closes an incident, and none is invented here.

## Blockers and constraints

- Imports no Outcome or Execution package (SoT 51; `boundary_test.go`). Outcome's events are read from the Record only; the package's SQL names no Outcome table (`incident`, `post_remedy_watch`, ...), which a test checks over every string literal. Nothing under `execution/` calls the Meter.
- No limit, window or unit of its own: the units are the pack's, the limits are Founder data in the envelope (AGENT-16, INV-14).
- Only events `core-outcome` wrote count; an event of the same type from another emitter is ignored.

## What it needs

`trust_rw` on the tenant's login for the Meter, a `record_read` login of the same tenant for `PoolRows`, a `chain.Appender` with the `core-trust` signer, and a rollback timeout from configuration.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `trust/finality` | decides the reservation (`Result.Reserve`, the meter's unit) | [finality](../finality/README.md) |
| `record/chain` | the writer and the verified rows | [chain](../../record/chain/README.md) |
| migration 0063 | the first three functions | [migrations](../../migrations/0063_exposure_unit.sql) |
| migration 0065 | the excess, `exposure_record_realised`, the third release reason and the grant expiry | [migrations](../../migrations/0065_exposure_grant_expiry.sql) |
| `trust/recorder` | calls `ReserveIn` in the decision's transaction | [recorder](../recorder/README.md) |

## How to run its tests

`cd services/core && go test ./trust/exposure/` (a real PostgreSQL through `internal/testpg`; the Record tests need pgsodium in the server).
