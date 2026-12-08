// Package connector is the connector runtime's tier gate (EXE-15; REQ-EXE-010, REQ-OPS-006; INV-33, INV-34, INV-03). A governed write dispatches only through a connector whose current,
// signed qualification places the command at the tier the decision needs: tier A for an autonomous write, tier B only after a recorded approval, tier C never (a work order and an
// independent verification instead). The tier is read from the qualification record, never from a model or a request. This package is the pure rule; the runtime that calls it at bind and
// at E7 and the qualification table (migration 0050) come with it. A record is read only after its signature verifies: FromSigned checks it with qualsig, then FromRecord reads the tier (A953, A1024). Its Qualification type is the gate's own input: it is filled from the CON-11 contract (connector-qualification-record.v1), and carries no member the plan row does not name (tier, expiry).
package connector
