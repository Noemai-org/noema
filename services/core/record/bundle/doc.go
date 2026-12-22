// Package bundle exports one tenant's Record as a bundle that an auditor verifies offline, from the bundle and a separately published set of public keys
// alone, without trusting our servers (REC-12, N8, A830; OD-P-155).
//
// Implements: REQ-AUD-007 (the offline half; the anchor check is added when REC-07 merges), REQ-AUD-001, REQ-AUD-006. SoT: INV-11, INV-10, INV-21.
//
// May import: the standard library, platform/crypto, execution/signing (Verify only), record/chain, pgx (export.go only).
//
// Must never: import a database, a network or a file API in format.go or verify.go (a test fails on it), take a key from the bundle, report a
// signature, a payload or a key in a finding, or repair a chain. It never writes a Record event.
//
// The files: format.go (the two documents and the findings), verify.go (the offline verifier), export.go (the exporter, a read under the verification login).
package bundle
