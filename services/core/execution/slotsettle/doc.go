// Package slotsettle: Execution settles its own effect slot from Outcome's verdict (EXE-14; A1113, A1135 as settled by A1146; REQ-EXE-009, REQ-VER-006; INV-37, INV-38, INV-11; A985, A944).
//
// Implements: the EFFECT_SLOT_APPLIED and EFFECT_SLOT_UNKNOWN moves of the slot and their Record events (record-event.v4 minor 4.4, emitter core-execution).
//
// May import: platform/*, internal/contracts, record/chain (the Record, read as the tenant's record_read login and appended as the tenant's execution login).
//
// Must never: import trust or outcome; take an outcome from anything but Outcome's own events on the verified Record (a receipt, a status code or silence is never an outcome: INV-04,
// AGENT-07, AGENT-21); move, advance or settle an UNKNOWN slot, or call any slot function but the holder's advance (an UNKNOWN slot is moved only by the A985 finding, through the table trigger of migration 0059, A1146); release a slot (a release needs a new decision and a new grant, and is not built here); write a
// slot move without its Record event in the same transaction.
package slotsettle
