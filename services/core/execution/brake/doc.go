// Package brake is the pure part of the emergency brake (EXE-12; N5; REQ-EXE-008, REQ-OPS-002; INV-03, INV-12): what a scope is, which scopes a spend must check and in which order, and
// whether an engaged scope covers a spend. The engage, the void of open grants, the cancellation of queued work and the database locks come with the build; the lock order is fixed here
// (A835; the route is in services/core/cmd/ops/SCOPED_BRAKE.md) so no path can wait on another in a cycle. The brake stops future work; it does not undo a change already committed in the enterprise system.
package brake
