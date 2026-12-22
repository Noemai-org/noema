// Package replay: a read-only replay of past decisions over the Record and sealed snapshots (REC-11, N7, OD-P-154; INV-21).
//
// One past decision is replayed against the policy version it was pinned to, and a set of recorded decisions is replayed against a candidate
// policy that is loaded in memory and never published. The output is a Report, never a Decision Record. The library reads through the
// ports of the Trust policy stage (T11) and writes nothing: it has no write port, imports no writer and publishes nothing (INV-03, INV-17).
//
// May import: trust/intake and trust/decide (their types), trust/intakeadapters (the real policy adapter), trust/policy, platform/clock.
//
// Must never: append to the Record, write a Decision Record or a grant, publish a policy version, hold a database writer, or read the oracle
// or the held-out set (INV-22).
package replay
