// Package bridge joins the controller's ports to a connector through the generic ports: Dispatcher is the Dispatcher of E9 and Revalidator the Revalidator of E7. Each resolves the capability
// id to one of the four archetypes through the pack's bindings (A1071, D5) and hands the operation to the connector, which implements it. It carries an ActionResult across as a TransportResult
// and decides nothing: Execution classifies it and Outcome verifies it (INV-04, AGENT-21). It names no capability id and no parameter (INV-14).
//
// Implements: REQ-EXE-004 (conditional writes), REQ-EXE-006 (one call, no retry), REQ-EXE-007 (raw status beside
// the class), REQ-EXE-003 (revalidation reads), REQ-CAP-002 (no mapping, no call). Task ENV-03 (the Execution
// bridge named open in status/ENV-03.md).
//
// May import: ports, execution/controller. It does not import a connector (A1052); the composition and the tests do.
//
// Must never: retry; send a conditional write without an expected version; call a capability the pack did not bind;
// import trust or outcome; declare success.
package bridge
