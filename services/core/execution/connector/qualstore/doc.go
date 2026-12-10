// Package qualstore reads a command's latest signed connector qualification record from the qualification table (migration 0050; EXE-15; REQ-EXE-010, REQ-OPS-006, REQ-SEC-004; INV-33,
// INV-34, INV-03; A953, A1024). Reader is the controller's Qualifier: the core's Execution login (execution_rw, one tenant's rows by row security) asks for the newest row of a connector's
// command, and connector.FromSigned verifies its signature with the key ring before the tier is read. A row that does not verify, that names another connector or command, or that is
// unreadable as a record is no qualification: the caller treats it as tier C and never falls back to an older row (a newer row that does not verify is a forged or damaged newest record, and
// an older tier must not stand in for it). A read that cannot be made is an error, so the caller can tell "none" from "could not read".
//
// May import: the standard library, pgx, execution/connector. Must never: sign, hold the signer, write the table, name the key settings, or fall back to a default tier.
package qualstore
