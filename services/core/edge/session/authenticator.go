package session

import (
	"context"
	"errors"
	"regexp"
)

// Authenticator is the seam through which the session identity reaches the core (SEC-22, P6; REQ-SEC-001, REQ-API-004; INV-12, AGENT-10). It takes the request's context
// (a deadline and cancellation, never a value of the request) and the bearer credential and nothing else: no header, no query, no body and no peer address ever reach it, so
// no other part of a request can name the caller. It returns the
// principal of the authenticated session or an error that satisfies errors.Is(err, ErrInvalid), and never both.
//
// The first implementation is *Verifier, the synthetic IdP's ES256 verifier (ruling A1). An adapter to the enterprise's own IdP (OIDC first, SAML later) is a second
// implementation behind the same seam; it is not built here. The contract an adapter must meet, and the conformance suite it must pass before it is mounted, are in
// docs/security/authenticator-contract.md and edge/authtest.
//
// An implementation: holds no mutable state that a request can change, or guards it (it is called from every request goroutine at once); takes time only from the clock
// it was built with (INV-21); never puts the credential in an error (a log line would then hold it); and fails closed on anything it cannot check (INV-16): there is no
// partial acceptance. Service identities are a separate thing (mTLS between the services, REQ-API-005) and never come through this interface.
type Authenticator interface {
	Authenticate(ctx context.Context, credential string) (Principal, error)
}

// Authenticate is Verify under the interface's name. It does no I/O, so the context only ends it early: a request that is already cancelled is refused. A nil *Verifier
// refuses everything: a configuration that lost its verifier must not accept anyone.
func (v *Verifier) Authenticate(ctx context.Context, credential string) (Principal, error) {
	if v == nil {
		return Principal{}, invalid("no verifier")
	}
	if ctx == nil || ctx.Err() != nil {
		return Principal{}, invalid("request ended")
	}
	return v.Verify(credential)
}

var _ Authenticator = (*Verifier)(nil)

// sessionRef is the shape of a SessionId in contracts/schemas/common.v1.json: `ses_` and 2 to 32 letters or digits. It is a reference to the session, never the token.
var sessionRef = regexp.MustCompile(`^ses_[0-9A-Za-z]{2,32}$`)

// ValidatePrincipal checks that a principal returned by an Authenticator can be used by the rest of the core. Every field the Intent Object, the Record and the role gate
// read must be set and must agree with the single role. It is the same check for every implementation, applied by Middleware to whatever an Authenticator returns, so
// a faulty or hostile implementation cannot hand the core a half-filled identity (INV-12, INV-16). It accepts everything the synthetic IdP's verifier returns, and it checks
// no clock: expiry is the Authenticator's own proof.
func ValidatePrincipal(p Principal) error {
	switch {
	case p.ID == "" || len(p.ID) > MaxSubjectLen:
		return invalid("principal id")
	case p.Tenant == "":
		return invalid("principal tenant")
	case !knownRole(p.Role):
		return invalid("principal role")
	case p.PrincipalType != principalTypes[p.Role]:
		return invalid("principal type")
	case p.AssertedBy == "":
		return invalid("asserting issuer")
	case !sessionRef.MatchString(p.AuthnRef):
		return invalid("session reference")
	case p.IssuedAt.IsZero() || p.ExpiresAt.IsZero() || !p.ExpiresAt.After(p.IssuedAt):
		return invalid("session times")
	}
	return nil
}

// errNoAuthenticator is the error of a configuration that gave the edge no Authenticator.
var errNoAuthenticator = errors.New("session: an Authenticator is required")

// NilAuthenticator reports whether a is absent: nil, or an interface that holds a nil *Verifier (a typed nil, which a plain comparison with nil does not see).
func NilAuthenticator(a Authenticator) bool {
	if a == nil {
		return true
	}
	v, ok := a.(*Verifier)
	return ok && v == nil
}

// RequireAuthenticator returns an error for an absent Authenticator.
func RequireAuthenticator(a Authenticator) error {
	if NilAuthenticator(a) {
		return errNoAuthenticator
	}
	return nil
}
