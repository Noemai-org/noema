# postremedy

Date: 2026-12-10 · Status: built (OUT-06 slice 3, A1113 Outcome row, A1115); composed by nothing yet · SYNTHETIC data only

## What this is for

A remedy of a write whose outcome was not known is watched for a window. If the original lands late, that is a late success (A893) and Outcome opens an incident for the exposure. This package is the writer of the three Record events that say so, as `core-outcome`, with the payloads of record-event.v4 minor 4.4: `POST_REMEDY_WATCH_OPENED`, `POST_REMEDY_WATCH_CLOSED` and `INCIDENT_OPENED`. Trust reads them from the Record and releases or keeps the exposure itself (`trust/exposure`); this package calls nothing of Trust's, holds no Trust privilege, and imports no Trust, Execution, adapter, provider, workflow or orchestrator package (a test). The hand-off is the Record and nothing else.

## Tasks and requirements

- OUT-06, slice 3 (A1113 Outcome row, A1115; the tables are OUT-07's migration 0064). REQ-VER-007, REQ-AUD-001, REQ-SEC-004. INV-37, INV-11, INV-12, INV-38. AGENT-08, AGENT-16. EC-E16, PERD 32.4.

## What it does

`Writer.OpenWatch(ctx, OpenRequest)`: one transaction on Outcome's own tenant login. The `POST_REMEDY_WATCH_OPENED` event is appended first, then `post_remedy_watch_open` binds the row to it.

| Step | Refusal |
|---|---|
| the request is well formed; the context has a deadline; the writer is wired | `ErrRequest`, `ErrConfig` |
| the window is present and above zero: it is pack data and has no default (AGENT-16) | `ErrNoWindow` |
| the verified Record holds no watch of the decision: the same watch is a replay (nothing written), another one is a conflict | `ErrConflict` |
| the event is appended, then the row (the slot exists, was dispatched, and is held by this decision and grant) | `ErrRecord`, `ErrRefused` |

`Writer.CloseWatch(ctx, CloseRequest)`: closes an OPEN watch, once.

| Close | Condition | Writes, in one transaction, each event first |
|---|---|---|
| `NO_LATE_SUCCESS` (`Late` nil) | the injected clock is at or after the end of the window (`ErrWindowOpen`), and no slot finding says the original exists (`ErrLateSuccessFound`) | `POST_REMEDY_WATCH_CLOSED`, then `post_remedy_watch_close` |
| `LATE_SUCCESS` (`Late` set) | the named finding proves a late success (`ErrNoLateSuccess`); the unit and the magnitude are the exposure Trust reserved (`ErrNotReserved`) | `INCIDENT_OPENED`, `incident_open`, then `POST_REMEDY_WATCH_CLOSED` naming the incident, `post_remedy_watch_close` |

A watch that is closed already is a replay and writes nothing: the first close is returned with `Replayed`. Asking for the other result is `ErrClosedDifferently`. Two closers at once write one close: the loser's transaction fails on the database's own state check, rolls its events back, reads the watch and answers with the winner's close. A watch that was never opened is `ErrNoSuchWatch`.

What proves a late success, read from the database and the verified Record and never from the caller's word (the caller names two ids): a slot finding of this tenant, of the watch's slot key, at an epoch before the remedy's, reading `EFFECT_CONFIRMED` and naming the event; and that event on the verified Record, a `VERIFICATION_READ` written by `core-outcome` with the finding's id as its `object_ref` and the answer `FOUND`. The remedy's own epoch is the remedy, not the original. The exposure is read from Trust's `EXPOSURE_RESERVED` of the remedy's decision; a magnitude above or below it is refused (decision needed, below).

## Contract of the events

All three: `written_by` and `actor` `core-outcome`; `schema_version` 4.4 (the minor that defines these payloads, A1114; the chain writer takes any 4.x minor); `object_ref` the watch id (`prw_`) or the incident id (`inc_`); `correlation_id` the caller's (the remedy's); the instant is the one read from the injected clock, to the millisecond, pinned into the event, its payload and the checks. The payloads are `PostRemedyWatchOpenedPayload`, `PostRemedyWatchClosedPayload` and `IncidentOpenedPayload`. The generated types check closed objects, not strings: the patterns the writer checks itself are in `Patterns()` and a test holds them equal to the contract.

## What is not done

- Nothing decides what opens a watch, and nothing composes this writer (`cmd/core` is not touched). The likely trigger is a remedy grant dispatched while the original's slot is UNKNOWN; that is a decision for the Architect.
- An incident is never closed: no event closes one (`status/OUT-07.md`, CONFLICT).
- No function can write the finding that proves a late success today (`status/OUT-06.md`, slice 3, conflict 1).
- The verdict compose-and-store of the A1113 row exists already (`outcome/store.RecordVerdict`) and is not rebuilt here.

## How to run its tests

From `services/core/`: `go test ./outcome/postremedy/`. They run against a real PostgreSQL and a real signed chain through `internal/testpg`.
