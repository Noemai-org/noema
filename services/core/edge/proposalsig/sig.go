// Package proposalsig is the proposal signature of a Mode 2 agent request (BEN-39 P2; A1490 D1, D3 steps 3, 6 and 7, D15; A1518).
//
// Every agent-route request, status reads included, carries one signature header. The agent signs, with the ES256 key its tenant's key list names
// (edge/agentkeys), a Scope: the audience, the tenant, the method and path, the SHA-256 of the exact body, the SHA-256 of the exact session token, the
// key id, created, expires and a nonce. The message is crypto.SigningMessage(Label, RFC 8785 form of the scope), so no other object's signature is a
// proposal signature and the signature cannot be paired with another token, body, route, audience or tenant.
//
// Freshness (A1518): expires is after created; expires minus created is at most the window; created is at most now plus the skew; now is at most
// expires plus the skew. The window and the skew are Founder configuration with no default. Freshness never substitutes for the signature, the
// audience, the tenant or the key id, each of which is checked on its own.
//
// Every refusal is ErrInvalid, so a caller learns nothing about which check failed. Time comes only from platform/clock (INV-21).
package proposalsig

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"errors"
	"math/big"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// Label is the domain label of a proposal signature (the form of crypto's labels).
const Label = "noema/agent-proposal/v1"

// ErrInvalid is every refusal of this package.
var ErrInvalid = errors.New("proposalsig: invalid proposal signature")

// refuse is every refusal of this package. why names the check in the code that calls it and is never put in the error: a refusal that said
// which check failed would tell an attacker what to change in a forged request (RFC 9421 §8.3; RFC 9457 §5).
func refuse(why string) error {
	_ = why
	return ErrInvalid
}

// Scope is what one proposal signature covers. The edge builds it from the request it received and the signature header's parameters; nothing in it
// is taken from the body except the body's hash.
type Scope struct {
	Audience    string
	Tenant      string
	Method      string
	Path        string
	BodySHA256  string // crypto.Hash of the exact body bytes (of the empty body for a read)
	TokenSHA256 string // crypto.Hash of the exact bearer token bytes
	Kid         string
	Created     int64 // Unix seconds
	Expires     int64 // Unix seconds
	Nonce       string
}

// Message is the byte string the agent signs.
func Message(s Scope) ([]byte, error) {
	canon, err := crypto.CanonicalJSON(map[string]any{
		"aud": s.Audience, "tenant_id": s.Tenant, "method": s.Method, "path": s.Path, "body_sha256": s.BodySHA256, "token_sha256": s.TokenSHA256,
		"kid": s.Kid, "created": s.Created, "expires": s.Expires, "nonce": s.Nonce,
	})
	if err != nil {
		return nil, err
	}
	return crypto.SigningMessage(Label, canon), nil
}

// Config is the checker's configuration. Every field is required (A1518; AGENT-16).
type Config struct {
	FreshnessWindow time.Duration
	Skew            time.Duration
	Clock           clock.Clock
}

// Checker verifies proposal signatures. It holds no mutable state.
type Checker struct {
	window, skew time.Duration
	clock        clock.Clock
}

// NewChecker refuses a missing clock and any setting that breaks 0 < skew < window (A1518 (a), (b)).
func NewChecker(c Config) (*Checker, error) {
	if c.Clock == nil || c.Skew <= 0 || c.FreshnessWindow <= c.Skew {
		return nil, errors.New("proposalsig: a clock and 0 < skew < freshness window are required")
	}
	return &Checker{window: c.FreshnessWindow, skew: c.Skew, clock: c.Clock}, nil
}

// AcceptanceSpan is the longest time over which one signed scope is accepted: the window plus 2 times the skew (A1518 (c)). A replay retention must
// be greater.
func AcceptanceSpan(window, skew time.Duration) time.Duration { return window + 2*skew }

const sigLen = 64

// lowSMax is N/2 of P-256: only the low form of a signature is one spelling (as edge/session).
func lowSMax() *big.Int { return new(big.Int).Rsh(elliptic.P256().Params().N, 1) }

// Verify checks sig over s with pub, then the freshness of s. pub is the key the tenant's VALID list names for s.Kid; the caller looked it up.
func (c *Checker) Verify(pub *ecdsa.PublicKey, s Scope, sig []byte) error {
	if pub == nil || pub.Curve != elliptic.P256() {
		return refuse("key")
	}
	if len(sig) != sigLen {
		return refuse("signature")
	}
	msg, err := Message(s)
	if err != nil {
		return refuse("scope")
	}
	r, ss := new(big.Int).SetBytes(sig[:sigLen/2]), new(big.Int).SetBytes(sig[sigLen/2:])
	if ss.Cmp(lowSMax()) > 0 {
		return refuse("signature")
	}
	sum := sha256.Sum256(msg)
	if !ecdsa.Verify(pub, sum[:], r, ss) {
		return refuse("signature")
	}
	return c.fresh(s)
}

// fresh holds A1518's four rules, on the injected clock.
func (c *Checker) fresh(s Scope) error {
	created, expires, now := time.Unix(s.Created, 0).UTC(), time.Unix(s.Expires, 0).UTC(), c.clock.Now()
	switch {
	case !expires.After(created):
		return refuse("expires is not after created")
	case expires.Sub(created) > c.window:
		return refuse("longer than the freshness window")
	case created.After(now.Add(c.skew)):
		return refuse("created in the future")
	case now.After(expires.Add(c.skew)):
		return refuse("expired")
	}
	return nil
}
