// Package exposure is Trust's writer of the three exposure events and the driver that reads Outcome's close of a watch from the Record (TRU-17; A1113, A879, A893, A912, A1129, A1130, A1131, A1134; REQ-TRU-014, REQ-EXE-009,
// REQ-VER-007, REQ-AUD-001; INV-32, INV-37, INV-11, INV-12, INV-21; EC-E16, PERD 32.4).
//
// Implements: the Meter, which wraps the writing functions of migrations 0063 and 0065 (exposure_reserve, exposure_release, exposure_record_realised, exposure_release_expired_grant; all executable
// by trust_rw only) and appends the matching event as core-trust in the same transaction (EXPOSURE_RESERVED, EXPOSURE_RELEASED, EXPOSURE_RECORDED; the closed payloads of record-event.v4 minor 4.4);
// and the Driver, which reads the tenant's verified Record rows, acts on Outcome's POST_REMEDY_WATCH_CLOSED (never releasing while the Record holds an incident of the decision, A1129) and expires
// unspent grants at their expiry (A1130). The Driver releases only on a watch close and on grant expiry (A1131).
//
// May import: the standard library, pgx, internal/contracts and record/chain. Trust reads Outcome's events from the Record and never an Outcome table (A1113).
//
// Must never: import an Outcome or Execution package, write a table of another power, hold a limit, a window or a unit of its own (they are pack and Founder data, AGENT-16, INV-14), read a clock, call a
// provider or Temporal, or write an event when the meter's function refused. Nothing here decides: the meter's database function decides, the Record says what happened.
package exposure
