// Package modestore writes a mode change and its Record event in one transaction (TRU-21, P1; REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; SoT v1.18 §39, PLAT-FR-18, BD-17).
//
// A change runs as the tenant's own admin emitter login (migration 0011, the ops process's database identity, A699) through two definer functions (migration 0200): the first takes a lock on the
// capability and returns its current version, the second inserts the next version. In between, trust/modes.Decide judges the change, and after it the CONFIG_CHANGED Record event is appended, all in
// one transaction: if the append fails the change fails (PERD §32.4, EC-E16), and a refusal rolls back, so the prior setting stays the one in force and nothing ever lowers a mode by itself.
//
// The operator is a verified identity (modes.Operator) that the caller built from the operator token; this package reads nothing from a request body but the request. The caps, the evidence and
// the tenant's class come from Sources, which the composition reads from the pack, the connector qualification record and committed data: an operator supplies none of them. A source that cannot
// answer is a fault and nothing is written (fail closed).
//
// May import: trust/modes, record/chain, platform/clock and pgx. Must never: read the oracle, hold a number, or name an industry or a pack.
package modestore
