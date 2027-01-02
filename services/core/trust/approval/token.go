// Package approval verifies the approval token Trust reads an approver's evidence from (TRU-15, N2; REQ-TRU-009; INV-12, INV-25; A828.4, A832).
//
// The channel an agent cannot drive is a separate token with its own audience, `approver`, that agent credentials never receive and that a session token is not. It is an ES256 JWT. This package checks
// the signature against a key it holds by `kid`, the issuer, the audience, the expiry, the issue time and a maximum lifetime, and returns a confirm.VerifiedApproval: the approver, the tenant, the
// decision, the packet hash, the binding hash, the login time, the factors and the once-only id, all read from the verified token and from nothing else. Anything it cannot check is refused with one
// error, ErrInvalid. Time comes from platform/clock only (INV-21).
//
// The claim names (`sub`, `tenant_id`, `decision_id`, `packet_hash`, `binding_hash`, `auth_time`, `amr`, `jti`) are a proposal that follows the fields of confirm.VerifiedApproval; the issuer of the
// bench token (IL, A828.4) and this package must agree on them before either merges (AGENT-15). There is no number in this file: the lifetime, the skew and the issuer are configuration (AGENT-16).
package approval

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// Audience is the audience of an approval token. A token for any other audience, a session token included, is refused.
const Audience = "approver"

// ErrInvalid is returned for every token Trust will not accept, whatever the reason.
var ErrInvalid = errors.New("approval: invalid token")

func invalid(why string) error { return fmt.Errorf("%w: %s", ErrInvalid, why) }

// Config is what a Verifier needs. Every field but Skew is required; a zero Skew allows no leeway.
type Config struct {
	Keys        map[string]*ecdsa.PublicKey // by kid
	Issuer      string
	MaxLifetime time.Duration // the longest a token may live (exp - iat); positive
	Skew        time.Duration // the leeway on iat and exp; zero or more, below MaxLifetime
	Clock       clock.Clock
}

// Verifier checks approval tokens. It holds no mutable state.
type Verifier struct {
	keys    map[string]*ecdsa.PublicKey
	issuer  string
	maxLife time.Duration
	skew    time.Duration
	clock   clock.Clock
}

// NewVerifier refuses to start without keys, an issuer, a maximum lifetime and a clock, and accepts only P-256 keys.
func NewVerifier(c Config) (*Verifier, error) {
	if len(c.Keys) == 0 || c.Issuer == "" || c.MaxLifetime <= 0 || c.Clock == nil {
		return nil, errors.New("approval: keys, an issuer, a positive maximum lifetime and a clock are all required")
	}
	if c.Skew < 0 || c.Skew >= c.MaxLifetime {
		return nil, errors.New("approval: the skew must be zero or more and below the maximum lifetime")
	}
	v := &Verifier{keys: make(map[string]*ecdsa.PublicKey, len(c.Keys)), issuer: c.Issuer, maxLife: c.MaxLifetime, skew: c.Skew, clock: c.Clock}
	for kid, k := range c.Keys {
		if kid == "" || k == nil || k.Curve != elliptic.P256() {
			return nil, fmt.Errorf("approval: key %q is missing or not P-256", kid)
		}
		v.keys[kid] = k
	}
	return v, nil
}

type header struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type claims struct {
	Iss        string   `json:"iss"`
	Aud        string   `json:"aud"`
	Sub        string   `json:"sub"`
	Tenant     string   `json:"tenant_id"`
	JTI        string   `json:"jti"`
	Iat        *int64   `json:"iat"`
	Exp        *int64   `json:"exp"`
	AuthTime   *int64   `json:"auth_time"`
	AMR        []string `json:"amr"`
	Binding    string   `json:"binding_hash"`
	DecisionID string   `json:"decision_id"`
	PacketHash string   `json:"packet_hash"`
}

// b64 is strict: the unused trailing bits of a segment must be zero, so one token has exactly one spelling.
var b64 = base64.RawURLEncoding.Strict()

// segments names the three parts of a compact token, so no count is written as a number.
var segments = []string{"header", "claims", "signature"}

// jtiForm is the one form of the once-only id. The database column that keeps it unique has the same rule, so an id that cannot be stored is an invalid token and not an outage.
var jtiForm = regexp.MustCompile(`^[A-Za-z0-9_.:@-]{1,128}$`)

// Verify returns the verified approval of a valid token, or an error that satisfies errors.Is(err, ErrInvalid) and a zero VerifiedApproval.
func (v *Verifier) Verify(token string) (confirm.VerifiedApproval, error) {
	parts := strings.Split(token, ".")
	if len(parts) != len(segments) {
		return confirm.VerifiedApproval{}, invalid("not three parts")
	}
	hb, err := b64.DecodeString(parts[0])
	if err != nil {
		return confirm.VerifiedApproval{}, invalid("header encoding")
	}
	var h header
	if json.Unmarshal(hb, &h) != nil || !headerMembersAllowed(hb) {
		return confirm.VerifiedApproval{}, invalid("header")
	}
	if h.Alg != "ES256" {
		return confirm.VerifiedApproval{}, invalid("algorithm")
	}
	key, ok := v.keys[h.Kid]
	if !ok {
		return confirm.VerifiedApproval{}, invalid("key")
	}
	if !signatureValid(key, parts) {
		return confirm.VerifiedApproval{}, invalid("signature")
	}
	cb, err := b64.DecodeString(parts[1])
	if err != nil {
		return confirm.VerifiedApproval{}, invalid("claims encoding")
	}
	var c claims
	if json.Unmarshal(cb, &c) != nil {
		return confirm.VerifiedApproval{}, invalid("claims")
	}
	if c.Iss != v.issuer || c.Aud != Audience || c.Sub == "" || strings.Contains(c.Sub, ":") || c.Tenant == "" || !jtiForm.MatchString(c.JTI) || c.Binding == "" || c.DecisionID == "" || c.PacketHash == "" ||
		c.Iat == nil || c.Exp == nil || c.AuthTime == nil || *c.AuthTime <= 0 || len(c.AMR) == 0 {
		return confirm.VerifiedApproval{}, invalid("claims")
	}
	for _, f := range c.AMR {
		if f == "" {
			return confirm.VerifiedApproval{}, invalid("factors")
		}
	}
	iat, exp, auth := time.Unix(*c.Iat, 0).UTC(), time.Unix(*c.Exp, 0).UTC(), time.Unix(*c.AuthTime, 0).UTC()
	now := v.clock.Now()
	if iat.After(now.Add(v.skew)) || !exp.Add(v.skew).After(now) || !exp.After(iat) || exp.Sub(iat) > v.maxLife || auth.After(iat.Add(v.skew)) {
		return confirm.VerifiedApproval{}, invalid("time")
	}
	return confirm.VerifiedApproval{BindingHash: c.Binding, TenantID: c.Tenant, SubjectID: c.Sub, DecisionID: c.DecisionID, PacketHash: c.PacketHash,
		AuthTime: auth, AMR: append([]string(nil), c.AMR...), JTI: c.JTI}, nil
}

// signatureValid checks the raw r||s ES256 signature over header.claims. Either spelling of the signature is accepted, low-S or high-S (A2138 (4)): the token is from the identity provider, ECDSA verifies s and N-s alike, and
// replay protection is keyed on the token's once-only id (`jti`) and never on signature bytes, so the two spellings are one token and one replay.
func signatureValid(key *ecdsa.PublicKey, parts []string) bool {
	sig, err := b64.DecodeString(parts[len(parts)-1])
	if err != nil {
		return false
	}
	n := elliptic.P256().Params().N
	half := len(n.Bytes()) // the byte length of one P-256 scalar
	if len(sig) != half+half {
		return false
	}
	r, s := new(big.Int).SetBytes(sig[:half]), new(big.Int).SetBytes(sig[half:])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	return ecdsa.Verify(key, sum[:], r, s)
}

// headerMembersAllowed accepts only the members alg, kid and typ. A token that names its own key (jwk, jku, x5u, x5c) or carries critical extensions (crit) is refused.
func headerMembersAllowed(hb []byte) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal(hb, &m) != nil {
		return false
	}
	for name := range m {
		if name != "alg" && name != "kid" && name != "typ" {
			return false
		}
	}
	return true
}
