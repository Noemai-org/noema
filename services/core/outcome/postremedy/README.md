# postremedy

Date: 2026-12-10 · Status: built (OUT-06 slice 3, A1113 Outcome row, A1115; round 3: A1129, A1132, A1133, A1134, A1147); composed by nothing yet · SYNTHETIC data only

## What this is for

A remedy of a write whose outcome was not known is watched for a window. If the original lands late, that is a late success (A893) and Outcome opens an incident for the effect it realised. This package is the writer of the Record events that say so, as `core-outcome`: `POST_REMEDY_WATCH_OPENED`, `POST_REMEDY_WATCH_CLOSED` and `INCIDENT_OPENED` (record-event.v4 minor 4.4) and the first read of the original that a watch takes when it opens, a `VERIFICATION_READ` (minor 4.2). Trust reads them from the Record and releases or keeps the exposure itself (`trust/exposure`); this package calls nothing of Trust's, holds no Trust privilege, and imports no Trust, Execution, adapter, provider, workflow or orchestrator package (a test). The hand-off is the Record and nothing else.

## Tasks and requirements

- OUT-06, slice 3 (A1113 Outcome row, A1115; the tables are OUT-07's migration 0064). REQ-VER-007, REQ-AUD-001, REQ-SEC-004. INV-37, INV-11, INV-12, INV-38. AGENT-08, AGENT-16. EC-E16, PERD 32.4.

## What it does

`Writer.OpenWatch(ctx, OpenRequest)` is `OpenIn` in a transaction of its own. `Writer.OpenIn(ctx, tx, OpenRequest)` writes in the CALLER's READ COMMITTED transaction on Outcome's login and commits nothing: this is how Outcome's stores open the watch of a remedy in the transaction that stores the remedy's ACHIEVED verdict (A1132, `outcome/store.Store`) or its FOUND finding (A1147, `outcome/store.FindingStore`). If the caller's transaction fails or rolls back, nothing of the watch is left; a failed watch open fails the caller's transaction (the verdict or the finding is not kept).

| Step | Refusal |
|---|---|
| the request is well formed; the context has a deadline; the writer is wired | `ErrRequest`, `ErrConfig` |
| the window is present and above zero: it is pack data and has no default (AGENT-16) | `ErrNoWindow` |
| `FirstRead` is present: the answer of find_effect for the ORIGINAL's key, given by the caller, no default (A1147) | `ErrNoFirstRead`, `ErrRequest` (a member malformed; a found answer without its unit and magnitude, or an absence that carries them) |
| the verified Record holds no watch of the decision: the same watch is a replay (nothing written), another one is a conflict | `ErrConflict` |
| `POST_REMEDY_WATCH_OPENED` is appended, then the row (the slot exists, was dispatched, and is held by this decision and grant) | `ErrRecord`, `ErrRefused` |
| the first read is appended as a `VERIFICATION_READ` of the original's correlation; no slot finding row is written (A1133) | `ErrRecord` |
| when the first read says FOUND, in the same transaction: `INCIDENT_OPENED` with the full realised magnitude, then `POST_REMEDY_WATCH_CLOSED` `LATE_SUCCESS` naming the incident and the evidence hash of that read | `ErrRecord`, `ErrRefused` |

A watch whose first read finds the original is therefore closed with `LATE_SUCCESS` before it is ever visible: the Record never holds a `NO_LATE_SUCCESS` close of it, the database refuses one, and so the room is never released (A1147).

`Writer.OpenIncident(ctx, tx, IncidentRequest)` (A1129) opens the incident of an OPEN watch in the caller's transaction: `INCIDENT_OPENED` is appended, then `incident_open` binds the row. The database function locks the watch row, so an incident and a `NO_LATE_SUCCESS` close that race are ordered by the database: one waits for the other and then fails (`ErrNotOpen` for the incident behind a close, `ErrIncidentOnWatch` for the close behind an incident). `Unit` and `Magnitude` are the caller's and are recorded in full (integer 1 to 2^53-1), whether or not an exposure was reserved or released (A1134): this package reads no exposure.

`Writer.CloseWatch(ctx, CloseRequest)`: closes an OPEN watch, once.

| Close | Condition | Writes, in one transaction, each event first |
|---|---|---|
| `NO_LATE_SUCCESS` (`Late` nil) | the injected clock is at or after the end of the window (`ErrWindowOpen`); no slot finding says the original exists (`ErrLateSuccessFound`); the verified Record holds no incident of the watch (`ErrIncidentOnWatch`); the database refuses the close when an incident exists (SQLSTATE 23000) and outside READ COMMITTED (25000) | `POST_REMEDY_WATCH_CLOSED`, then `post_remedy_watch_close` |
| `LATE_SUCCESS` (`Late` set) | the named read is, on the verified Record, a FOUND `VERIFICATION_READ` of `core-outcome` for this tenant, with the finding's id as `object_ref`, taken after the watch opened (`ErrNoLateSuccess`) | `OpenIncident` (`INCIDENT_OPENED`, `incident_open`), then `POST_REMEDY_WATCH_CLOSED` naming the incident and the `evidence_hash`, `post_remedy_watch_close` |

The `evidence_hash` is the `payload_hash` of the verified chain row of the read the late success rests on (`sha256:<64 hex>`). No slot finding row is written or required for a late success (A1133): the original's epoch is released and the database refuses a finding on it. A forged or unverifiable read (another tenant's, another power's, not a read, not FOUND, from before the watch opened, not on the chain) is refused with nothing written.

A watch that is closed already is a replay and writes nothing: the first close is returned with `Replayed`. Asking for the other result is `ErrClosedDifferently`. Two closers at once write one close: the loser's transaction fails on the database's own state check, rolls its events back, reads the watch and answers with the winner's close. A watch that was never opened is `ErrNoSuchWatch`.

## Contract of the events

All four: `written_by` and `actor` `core-outcome`; `schema_version` the minor the contract's table gives the type, looked up with `contracts.EventMinor(type)` when the event is written and never a literal (A1136: 4.4 for the three watch and incident events, 4.2 for the first read); `object_ref` the watch id (`prw_`) or the incident id (`inc_`); `correlation_id` the caller's (the remedy's); the instant is the one read from the injected clock, to the millisecond, pinned into the event, its payload and the checks. The payloads are `PostRemedyWatchOpenedPayload`, `PostRemedyWatchClosedPayload` (with `incident_id` and `evidence_hash` for `LATE_SUCCESS` and neither for `NO_LATE_SUCCESS`), `IncidentOpenedPayload` and `EffectFindingPayload` (the first read, under the original's correlation). The generated types check closed objects, not strings: the patterns the writer checks itself are in `Patterns()` and a test holds them equal to the contract.

## What is not done

- Nothing composes this writer outside Outcome's two stores: `cmd/core` is not touched, so nothing yet supplies `RemedyWatch` (with its first read of the original) to the verifier or to the finding writer, or wires `Store.Watcher` and `FindingStore.Watcher`. What the composition must supply is in `outcome/store/README.md`.
- An incident is never closed: no event closes one (`status/OUT-07.md`, CONFLICT). The incident keeps the room.
- The release of the room of a remedy that settled absent (EFFECT_ABSENT_CONFIRMED, no watch, no incident) is not ruled here and nothing here does it (OD-P-188).
- The first read and a late read name no slot: `EffectFindingPayload` carries none. The binding of the evidence is the verified Record alone (tenant, `core-outcome`, FOUND, the finding's id, after the watch opened). A forged FOUND by a power that can write a `core-outcome` event could keep the room taken; nothing in this package can make it release one.
- An incident committed by `OpenIncident` alone leaves the watch OPEN with the room kept (the safe state); no close names such an incident yet.

## The sweep (A1156, A1181)

`SweepDue(ctx, tenant, limit)` is Outcome's watcher step: it lists the tenant's OPEN watches through `post_remedy_watch_list_open` (earliest close first), and closes each one whose window is over with NO_LATE_SUCCESS through `CloseWatch`, so every refusal of `CloseWatch` holds. A due watch that a finding or an incident forbids closing that way stays OPEN and is named in the report (`LateSuccessFound`, `IncidentOnWatch`): the safe side of a late success is the incident path, never a quiet close. The sweep period is a deployment setting with no default (A1181); nothing in this package sleeps or schedules. Tests: `sweep_test.go`.

## How to run its tests

From `services/core/`: `go test ./outcome/postremedy/`. They run against a real PostgreSQL and a real signed chain through `internal/testpg`.
