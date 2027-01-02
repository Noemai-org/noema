// Package sandbox is the domain of the developer sandbox and the developer portal's backend (SBX-01 to SBX-04; REQ-SBX-001 to REQ-SBX-004; design v3.2 sections 9 and 10).
//
// The sandbox is a Compose profile of the same two deployables, not a third (design 12B). This package holds what is the sandbox's own: the twelve starter scenarios, the fault catalogue,
// the scoring of an attack run, the five conformance statuses, the readiness attestation, the operation-contract validator, and the routes that serve them.
//
// It never decides anything Trust decides. A scenario's allowed outcomes say what a correct run may end in; the run's real outcome comes from the real core through a port, and nothing here
// fabricates one. A fault is produced by the target's own mechanism or the hostility proxy; a fault with no producer is reported unavailable and its scenario is Blocked, never passed.
//
// May import: platform/clock and the standard library.
//
// Must never: read the oracle or the held-out set (INV-22); hold a production credential (E13); run an attack against a production tenant (E23); count Blocked, Not run or Unobservable as a pass;
// fix a default for any Founder value (open sign-up, readiness lifetime, body limit).
package sandbox
