// Package signer is the one signing interface of the core (SEC-21-2; REQ-SEC-005; SoT §47.4, F-5). Trust (grants, confirmation requests, Decision Records), Execution (receipts), Outcome
// (verdicts) and every Record emitter (its events) sign through a Signer, so a ring of key files and a managed key service are two implementations of one interface and the code that signs
// is the same for both.
//
// A Signer holds its key and hands out nothing but signatures: it has a key ID, an algorithm and one method that signs the bytes it is given. It has no method that returns the key, and
// the callers that sign (trust/grants, execution/signing) accept nothing else. Verifying is another package, platform/sigverify, which holds public keys only.
//
// May import: nothing. Must never: load a key, name an identity, or hold state.
package signer

import "context"

// Signer signs a message under one key ID. A key ID is <identity>.<algorithm>.<N>: it names its identity and its algorithm (SoT §47.4).
type Signer interface {
	KeyID() string
	Algorithm() string
	// Sign returns the signature of msg as lower-case hex. ctx carries the caller's deadline and cancellation (A2013): a Signer that calls a service obeys it, and every Signer refuses a context that is
	// already done. A Signer that cannot sign (a key service that is down, slow past its deadline or refuses) returns an error and no signature, and the
	// caller issues nothing: no signature means no grant, no receipt, no verdict and no dispatch.
	Sign(ctx context.Context, msg []byte) (string, error)
}
