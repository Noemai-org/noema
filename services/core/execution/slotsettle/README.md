# services/core/execution/slotsettle

Date: 2026-12-10 (amended the same day by A1146 and A1136) · Status: built (EXE-14 slice 4); not wired into `cmd/core`

## What this is for

Execution settles its own effect slot when it receives Outcome's verdict (A1113). The package reads the tenant's verified Record for one correlation, finds Outcome's `VERDICT` and its `VERIFICATION_READ` findings, and moves the slot with the holder's own function, writing the `EFFECT_SLOT_APPLIED` or `EFFECT_SLOT_UNKNOWN` event (record-event.v4 minor 4.4, emitter `core-execution`) in the same transaction. It imports neither Outcome nor Trust: the hand-off is the Record.

## Tasks and requirements

- EXE-14 – the effect slot. REQ-EXE-009, REQ-VER-006. SoT: INV-37, INV-38, INV-11, AGENT-07, AGENT-21. Rulings: A1113, A985, A944, A1114, A1135 as settled by A1146.

## What is done

- `Settler.Settle(ctx, correlationID)` in `settle.go`; the reading of the Record in `facts.go`.
- A DISPATCHED slot goes to APPLIED when Outcome's latest verdict of the receipt of the slot's holding grant is ACHIEVED and a slot finding of this slot and epoch reads EFFECT_CONFIRMED whose event is, on the verified chain, a `core-outcome` finding FOUND of that read id. The event names the finding.
- A DISPATCHED slot goes to UNKNOWN when that verdict is UNKNOWN (`effect_slot_advance`, DISPATCHED to UNKNOWN, by the holding grant: migration 0049, A944).
- An UNKNOWN slot is never moved by this package (A1146, under A985). The settler finds it, reads nothing of its evidence, writes nothing and changes nothing, and that is no error: the skip is `SLOT_UNKNOWN`. Only the A985 finding moves it, through the table trigger of migration 0059, which is unchanged. DISPATCHED to UNKNOWN on an UNKNOWN verdict is a move into UNKNOWN, which A1113 keeps; A1146 forbids moves out of it.
- Each event carries the minor version that defines its payload, taken at run time from `contracts.EventMinor` (the one table, `contracts/record-event-versions.json`, A1136, D8): "4.4" for both events today, in the `schema_version` column and in the signed body. A type the table lacks is refused (`ErrPayload`) before anything is written. The version is never a literal of this package; `record/chain` `TestEveryWriterPutsTheVersionOfTheTable` lists `move` as a writer whose version comes from the table (`versionFromTable`), and `versionIsTheTables` in `settle_test.go` holds both events to it.
- Nothing else moves a slot, and each skip says why (`Result.Skips`): no verdict, a verdict that settles nothing, no FOUND finding, an absence, contradictory findings, a slot not DISPATCHED, a slot already APPLIED or RELEASED, a slot UNKNOWN. A replay writes nothing twice.

## What is not done

- An absence never settles a slot, and no release is built: a release needs a new decision, a new grant and the release function, in the new grant's spend transaction.
- No caller: nothing in `cmd/core` or the orchestrator calls `Settle`. It needs the tenant's execution login, the tenant's `record_read` login and the Record appender in the composition.
- A FOUND finding without a verdict settles nothing (the safer reading of A1113; "when Execution receives Outcome's verdict").

## Blockers and constraints

- The import rules in `execution/doc.go`; the boundary tests in `boundary_test.go` hold them, and hold that the only slot function the package calls is `effect_slot_advance`, from one place (`move`), guarded on a DISPATCHED slot, and that the package names none of the functions that are Outcome's (`effect_slot_settle`, a finding) or a release's.
- No threshold, TTL or budget is read or set here.

## What it needs

- A composition that calls `Settle` after Outcome's verdict (orchestrator, after G1).

## Tests

`go test ./execution/slotsettle` from `services/core` (a PostgreSQL through `internal/testpg`).
