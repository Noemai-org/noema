# trust/exposure

Date: 2026-12-10 · Status: slice of TRU-17 (A1113); the reservation in the spend transaction is not built (see "What is not done")

## What this is for

Trust's writer of the three exposure events and the driver that reads Outcome's close of a watch from the Record. The meter is a row in PostgreSQL (migration 0063: `exposure_reserve`, `exposure_release`, `exposure_record_late`, all executable by `trust_rw` only). This package calls those functions on Trust's own login and appends the matching event as `core-trust` **in the same transaction**: if the append fails, the function's change is rolled back with it (PERD 32.4, EC-E16). It decides nothing: the database function decides, the Record says what happened.

## Tasks and requirements

- TRU-17 (A1113): REQ-TRU-014; REQ-EXE-009, REQ-VER-007, REQ-AUD-001; SoT INV-32, INV-37, INV-11, INV-12, INV-21, INV-14, INV-30.
- Payloads: the closed objects of `record-event.v4` minor 4.4 ([REC], OD-P-184): `ExposureReservedPayload`, `ExposureReleasedPayload`, `ExposureRecordedPayload`; read from Outcome: `PostRemedyWatchClosedPayload`, `IncidentOpenedPayload`.

## What is done

| Piece | What it does |
|---|---|
| `Meter.Reserve` / `ReserveIn` | `exposure_reserve`, then `EXPOSURE_RESERVED` with the function's used and limit. Typed errors: `ErrEnvelopeExceeded` (23X01), `ErrNoEnvelope` (23X02), `ErrNotAllowDecision` (23X07), `ErrReleasedReplay` (23X06), and the others of `errors.go`, by SQLSTATE only. |
| `Meter.Release` / `ReleaseIn` | `exposure_release` with `WatchClosed` or `RemedyUndone`, then `EXPOSURE_RELEASED`. The unit and the magnitude of the event are the reservation's own, read from `exposure_entry` in the same transaction. |
| `Meter.RecordLate` / `RecordLateIn` | `exposure_record_late`, then `EXPOSURE_RECORDED` with the realised magnitude and the incident. The room stays taken. The unit must be the reservation's (`ErrUnitMismatch`). |
| `Driver.ProcessWatchClosed` | Reads the tenant's verified Record rows (`PoolRows`: a `record_read` login, `chain.ReadChain` then `chain.VerifyRows`), finds `POST_REMEDY_WATCH_CLOSED` written by `core-outcome`, and: `NO_LATE_SUCCESS` gives release (`WATCH_CLOSED`) and `EXPOSURE_RELEASED`; `LATE_SUCCESS` gives `EXPOSURE_RECORDED` from the matching `INCIDENT_OPENED` (its unit and magnitude) and releases nothing. A watch still open, or a remedy that is only confirmed, writes nothing. |

A replay writes nothing twice: the database counts a replay once, the Meter asks whether this transaction inserted the row (`xmin`) and writes the event only if it did, and the Driver also skips a decision whose `EXPOSURE_RELEASED` or `EXPOSURE_RECORDED` is already on the Record.

The event is `core-trust`, actor `core-trust`, `schema_version` `4.0` (the writer's default for a type only record-event.v4 has), `object_ref` the decision id, and the correlation of the request (for the Driver, the correlation of the close of the watch).

## What is not done

- **The reservation in the spend transaction.** `exposure_reserve` is `trust_rw` only and READ COMMITTED only; the spend transaction runs as `execution_rw` and SERIALIZABLE, and a login writes only its own emitter. They cannot share a transaction. No port is built: the CONFLICT block of `status/TRU-17.md` has the options. `ReserveIn` takes any Trust-owned transaction.
- **The release for an undone remedy.** `CORRECTION_CONFIRMED` is an effect state of Trust's reading (`trust/lattice`); no Record event carries it, so nothing tells the Driver that a remedy is undone. `Meter.Release(RemedyUndone)` exists and is tested; no driver calls it.
- **Closing an incident.** A late success keeps the room taken "until the incident closes" (A893); no ruling defines an event that closes an incident, and none is invented here.

## Blockers and constraints

- Imports no Outcome or Execution package (SoT 51; `boundary_test.go`). Outcome's events are read from the Record only.
- No limit, window or unit of its own: the units are the pack's, the limits are Founder data in the envelope (AGENT-16, INV-14).
- Only events `core-outcome` wrote count; an event of the same type from another emitter is ignored.

## What it needs

`trust_rw` on the tenant's login for the Meter, a `record_read` login of the same tenant for `PoolRows`, a `chain.Appender` with the `core-trust` signer, and a rollback timeout from configuration.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `trust/finality` | decides the reservation (`Result.Reserve`, the meter's unit) | [finality](../finality/README.md) |
| `record/chain` | the writer and the verified rows | [chain](../../record/chain/README.md) |
| migration 0063 | the three functions | [migrations](../../migrations/0063_exposure_unit.sql) |

## How to run its tests

`cd services/core && go test ./trust/exposure/` (a real PostgreSQL through `internal/testpg`; the Record tests need pgsodium in the server).
