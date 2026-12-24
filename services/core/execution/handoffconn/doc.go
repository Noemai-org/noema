// Package handoffconn reaches every handoff destination outside the console through one interface: the four operations of action-connector.v1 (EXE-18; A1870, A1872, A1873, A1877; REQ-EXE-006,
// REQ-EXE-010, REQ-CAP-007; INV-03, INV-07, INV-14, INV-37). It holds the registry of the connectors a deployment names, the controller's dispatcher of `deliver_handoff`, and the source the
// Outcome read-back uses.
//
// It knows no product and no kind: the builders are given to it, so a new kind of destination is a new connector and no change here. It never retries, never says that something not found is
// absent, and sends nothing for a tenant or a connector that the deployment did not name.
//
// May import: internal/contracts, platform/clock, platform/connectorsdk, execution/connector and execution/controller. It imports no adapter.
package handoffconn
