// Package bridge joins the controller's ports to a connector: ConnectorDispatcher is the Dispatcher of E9 and ConnectorRevalidator the Revalidator of E7, for a connector of action-connector.v1. The
// pack's descriptor names the capability's command, its parameters and its revalidation reads; this package names none. It carries an answer across as a TransportResult and decides nothing:
// Execution classifies it and Outcome verifies it (INV-04, AGENT-21).
//
// Implements: REQ-EXE-004 (conditional writes), REQ-EXE-006 (one call, no retry), REQ-EXE-007 (raw status beside the class), REQ-EXE-003 (revalidation reads), REQ-EXE-011 (bound by the pack),
// REQ-CAP-002 (no binding, no call). Tasks ENV-03 and EXE-16.
//
// May import: adapters (the read-back of orchestration.go), execution/binding, execution/controller, internal/contracts, workflows.
//
// Must never: retry; send a conditional write without an expected version; call a capability that has no binding; import trust or outcome; declare success.
package bridge
