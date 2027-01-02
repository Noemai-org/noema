# services/core/platform/signoutage

Date: 2026-12-28 · Status: built and tested, not yet composed in `cmd/core` (SEC-24, A2133)

## What this is for

The port through which work that a signing failure refused is reported: a tenant and a class of work, nothing else (no secret, no key, no provider text). The Record appender, Trust's writer, Execution's controller and sweeper call it where a signing failure already refuses their work; `record/outage` implements it over the database and writes the one `SIGNING_OUTAGE_RECOVERED` Record event after recovery (record-event.v4 minor 4.18).

## Tasks and requirements

- SEC-24 (A2133, A2018, A2139). REQ-AUD-001, REQ-SEC-001; INV-07; AGENT-13, AGENT-16.

## What is done

- `Class` and `Classes()`: the closed set `GRANT_ISSUANCE`, `DECISION_RECORD_SIGNING`, `RECEIPT_SIGNING`, `RECORD_APPEND_SIGNING`, equal to the contract's `SigningRefusedCounts` (a test reads the contract).
- `Port`: `Refused`, `Recovered`, `Settle`. A nil `Port` reports nothing.

## How to run its tests

`cd services/core && go test ./platform/signoutage/...`

## What is not done

No implementation here: `record/outage` is the one implementation. No class for a confirmation request: no confirmation request is signed in this tree yet (A2009).

- **The tracker is not composed.** `cmd/core` builds no `record/outage.Tracker` and sets `Outage` on no writer, so in a running core nothing is counted or reported yet. Composing it (one tracker on each tenant's `execution_rw`-style login that is also the emitter's, set on the appender, Trust's writer, the grant issuer and the controller, with `Settle` called by the sweeper) is the open follow-up, and it needs the sweeper's caller (noema#1748) and a configured call timeout (AGENT-16). It is named here, not built here.
- **With more than one core, the waiting set is per process.** `record/outage` keeps the classes an outage still waits for in the memory of the process that refused them (and reloads them once from the database after a restart). If core A refused and core B signs next, B does not know the class is waiting and reports no recovery; the outage ends when A signs again or restarts, so with two cores the end time of an outage, and so its summary event, can be late. The counts are never lost: they are in the database. A shared waiting set (read from the database at each recovery) would cost a round trip on every successful signature and is not built (AGENT-03); it is a follow-up if two cores run.
- **A recovery racing a refusal.** Within one process, a refusal of a class that lands while a recovery of the same class is being recorded is not forgotten (`TestARefusalThatLandsDuringARecoveryOfTheSameClassIsNotForgotten`).
- **A failed `Settle` is its own error.** The sweeper returns it as a `*controller.SettleError` beside the true count of receipts it wrote, and `RecoveryLoop.OnSettleError` receives it apart from a receipt failure.
