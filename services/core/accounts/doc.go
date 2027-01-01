// Package accounts is the accounts service of the enterprise's own team: sign-in, sessions bound to one origin, the fresh-sign-in proof, password recovery
// (ACC-01; REQ-ACC-001, REQ-ACC-002; product design v3.2 sections 6, 12B and 13). It is a package inside the core service and never a third deployable
// (design 12B). It asserts who a person is, and nothing more: it never approves, never sees a decision and never mints a grant (BD-05, AGENT-22), so it imports
// no power (trust, execution, outcome, record) and none imports it, which boundary_test.go checks.
//
// Everything outside the package is a port: stores, the password hasher, the second factor, the mailer and the signer. No authentication library is approved yet
// (OD-P-363), so none is imported; the ports are what a library will sit behind. Every limit is a Founder value read from Settings, with no default in code (AGENT-16).
// Time comes only from the injected clock (INV-21). The Principal's page does not use this package: it uses the enterprise's own provider (A2305).
//
// May import: platform/clock, platform/crypto, platform/ids, platform/signer, internal/contracts. Must never: import trust, execution, outcome, record, evidence or
// the orchestrator; load Trust's key; read a request body for identity (INV-12).
package accounts
