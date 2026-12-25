// Package connectorsdk is the connector author's kit (CON-13; REQ-CAP-007, REQ-EXE-010, REQ-CAP-003; INV-03, INV-07, INV-33, INV-34, INV-37, INV-38, AGENT-07, AGENT-08, AGENT-21).
//
// A connector is anything that implements the four operations of action-connector.v1 (Connector). This package gives an author the parts that are easy to get wrong and expensive when wrong:
//
//   - outcome.go: the answers of the contract as builders that cannot invent a success (Applied needs a well-formed effect) and a strict reader (Classify) that turns anything it cannot read
//     into an unknown outcome, never a success and never a refusal.
//   - wire.go: what an HTTP answer or a transport error lets a connector say (ClassifyWire). A success status is a transport fact that still needs an independent read of the target's own
//     record; a timeout, a reset, a 5xx, a 429 and a 409 are unknown outcomes; only a fresh 4xx or a request that was never sent is a refusal.
//   - engine.go: the safe order of one governed write over a Target the author describes (check the request, read, find the key, compare the version, write once, read back). Use it, or
//     follow the same order in a hand-written connector; the conformance suite (platform/connectorsdk/conformance) tests the order, not the code.
//   - guard.go: a circuit and a rate limiter in front of a connector's writes (Guard). It takes them as two small ports; execution/breaker's Breaker and RateLimiter satisfy them (the
//     12-line adapter for the Breaker is in guard_test.go and the guide), so the SDK imports nothing from execution.
//   - funcs.go: a Connector made of four functions, for a connector whose methods differ in shape and for a wrapper that overrides one operation.
//
// What this package never does: retry (a retry needs a new grant, AGENT-08), choose a tier (the tier comes from the signed qualification record, which the conformance suite's measurements
// produce), read a credential into a message, or inject a failure (failure modes come from the target's own fault plan and the hostility proxy, never from the connector, AGENT-12).
//
// State is per process: the engine's bound flag and the guard's circuit and counts live in memory and are lost at a restart. A restarted process starts unbound, with a closed circuit and an
// empty allowance; recovery after a restart is find_effect by key, which needs no state of the connector.
//
// May import: the standard library, internal/contracts and platform/clock. An adapter, Execution and the conformance runs import this package, never the reverse.
package connectorsdk
