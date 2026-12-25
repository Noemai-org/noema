// Package session verifies the synthetic IdP's session tokens at the core's edge (REQ-SEC-001, REQ-API-004, INV-12).
//
// A token is a JWT signed with ES256 (ECDSA P-256, SHA-256). The core checks the signature against a key it knows by `kid`, the audience,
// the tenant, the expiry, the issue time and a maximum lifetime, and takes the principal from `sub` and nothing else. Anything it cannot
// check is a rejection: there is no partial acceptance, and every failure is one error, ErrInvalid, so a caller learns nothing about which
// check failed. Time comes from platform/clock only (INV-21).
//
// The contract is the Architect's ruling A1 (D7 of DEC-2026-11-05, docs#115): issuer `noema-poc-idp`, exact match; claims `sub`, `aud`,
// `exp`, `iat`, `iss`, `tenant_id` and `roles`, all required; exactly one role from the four of ruling A1 (RoleEndUser, ops, approver, audit); ES256 only, with a
// `kid` from the configured set and no other header member than alg, kid and typ; a lifetime ceiling of 15 minutes. There is no `jti`, so a
// stolen token works until `exp`: a named residual risk at that lifetime (A1 item 8). See status/EDG-01.md.
package session

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// ErrInvalid is returned for every token the core will not accept, whatever the reason.
var ErrInvalid = errors.New("session: invalid token")

// Role is a role a session carries.
type Role string

const (
	// RoleEndUser is the role of the person an enterprise's service acts for (ruling A1072; INV-14). Its wire value is still the one of ruling A1: it is what a token's roles claim
	// carries, what the pack's trust profiles and capability tables list as a role, and what migration 0036's CHECK on investigation.principal_role allows. It moves only with
	// all three, in a follow-up of A1072 (a pack change and a new migration); until then no code outside this constant spells it.
	RoleEndUser  Role = "customer"
	RoleOps      Role = "ops"
	RoleApprover Role = "approver"
	RoleAudit    Role = "audit"
)

func knownRole(r Role) bool {
	return r == RoleEndUser || r == RoleOps || r == RoleApprover || r == RoleAudit
}

// Issuer is the one issuer the core accepts (ruling A1). A token's `iss` must equal it exactly.
const Issuer = "noema-poc-idp"

// CeilingLifetime is the longest MaxLifetime a verifier may be configured with (ruling A1, item 4).
const CeilingLifetime = 15 * time.Minute

// MaxSubjectLen bounds `sub` in bytes (ruling A1, item 6). The issuer refuses a longer principal before it signs.
const MaxSubjectLen = 128

// Principal is the authenticated caller. Nothing else in a request may name one (INV-12).
type Principal struct {
	ID     string
	Tenant string
	Role   Role // exactly one (ruling A1)
	// The three fields the Intent Object's principal needs besides the ID (ruling A149). They come from the verified session and from nothing else (INV-12).
	PrincipalType string // from the single role: end_user, operator (ops), auditor (audit), approver (A1072)
	AssertedBy    string // the verified issuer
	AuthnRef      string // "ses_" and 32 hex characters of a hash of the token's kid, sub and iat; never the token
	IssuedAt      time.Time
	ExpiresAt     time.Time
}

// Config is what a Verifier needs. Every field is required.
type Config struct {
	Keys        map[string]*ecdsa.PublicKey // by kid
	Audience    string
	Tenants     []string      // the tenants this deployment serves
	MaxLifetime time.Duration // the longest a token may live (exp - iat); set, positive and at most CeilingLifetime
	Skew        time.Duration // the leeway on iat and exp (ruling A21: 60 s, pack data); configuration with no default (zero allows none), below MaxLifetime
	Clock       clock.Clock
}

// Verifier checks tokens. It holds no mutable state.
type Verifier struct {
	keys     map[string]*ecdsa.PublicKey
	audience string
	tenants  map[string]bool
	maxLife  time.Duration
	skew     time.Duration
	clock    clock.Clock
}

// NewVerifier refuses to start without keys, an audience, tenants, a maximum lifetime and a clock, and accepts only P-256 keys.
func NewVerifier(c Config) (*Verifier, error) {
	if len(c.Keys) == 0 || c.Audience == "" || len(c.Tenants) == 0 || c.MaxLifetime <= 0 || c.Clock == nil {
		return nil, errors.New("session: keys, audience, tenants, a positive maximum lifetime and a clock are all required")
	}
	if c.MaxLifetime > CeilingLifetime {
		return nil, errors.New("session: the maximum lifetime is above the ceiling of 15 minutes")
	}
	if c.Skew < 0 || c.Skew >= c.MaxLifetime {
		return nil, errors.New("session: the skew must be zero or more and below the maximum lifetime")
	}
	v := &Verifier{keys: make(map[string]*ecdsa.PublicKey, len(c.Keys)), audience: c.Audience, tenants: make(map[string]bool, len(c.Tenants)), maxLife: c.MaxLifetime, skew: c.Skew, clock: c.Clock}
	for kid, k := range c.Keys {
		if kid == "" || k == nil || k.Curve != elliptic.P256() {
			return nil, fmt.Errorf("session: key %q is missing or not P-256", kid)
		}
		v.keys[kid] = k
	}
	for _, t := range c.Tenants {
		if t == "" {
			return nil, errors.New("session: an empty tenant")
		}
		v.tenants[t] = true
	}
	return v, nil
}

type header struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type claims struct {
	Sub    string   `json:"sub"`
	Aud    string   `json:"aud"`
	Iss    string   `json:"iss"`
	Tenant string   `json:"tenant_id"`
	Roles  []string `json:"roles"`
	Iat    *int64   `json:"iat"`
	Exp    *int64   `json:"exp"`
}

func invalid(why string) error { return fmt.Errorf("%w: %s", ErrInvalid, why) }

const sigLen = 64

// lowSMax is N/2 of P-256, computed fresh each time: a valid ES256 signature of this verifier has s at or below it. There is no exported or shared
// big.Int to change (Codex review of noema#198). Issuers pass s through LowS.
func lowSMax() *big.Int { return new(big.Int).Rsh(elliptic.P256().Params().N, 1) }

// LowS returns the low form of s (N-s when s is above N/2); both verify under ECDSA, only the low one is accepted here.
func LowS(s *big.Int) *big.Int {
	if s.Cmp(lowSMax()) > 0 {
		return new(big.Int).Sub(elliptic.P256().Params().N, s)
	}
	return s
}

// b64 is strict: the unused trailing bits of a segment must be zero, so one token has exactly one spelling. A lenient decoder ignores them,
// and a token with a respelled last character would verify as the same bytes (found by the fuzz test in CI, 4 Nov 2026). It also refuses CR and LF (strictdecoder.go).
var b64 = strictDecoder{}

// checkSigned checks a token's form, header and ES256 signature and returns the header's kid and the decoded claims bytes; it checks no claim. Verify and
// VerifyAgent share it, so the two token kinds have one header and signature check. strictLowS is true for an agent token only (A2138 (4)): a token from the identity provider may carry either
// signature form (s or N-s verify alike, the claims and the principal are the same, and nothing here keys on the signature bytes: the session reference is a hash of kid, sub and iat), while an
// agent token is bound by its hash into the agent's proposal signature (edge/proposalsig, token_sha256), so it keeps one spelling.
func (v *Verifier) checkSigned(token string, strictLowS bool) (string, []byte, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", nil, invalid("not three parts")
	}
	hb, err := b64.DecodeString(parts[0])
	if err != nil {
		return "", nil, invalid("header encoding")
	}
	var h header
	if json.Unmarshal(hb, &h) != nil {
		return "", nil, invalid("header")
	}
	if !headerMembersAllowed(hb) {
		return "", nil, invalid("header member") // jwk, jku, x5u, x5c, crit and anything else that could name or change the key
	}
	if h.Alg != "ES256" {
		return "", nil, invalid("algorithm")
	}
	key, ok := v.keys[h.Kid]
	if !ok {
		return "", nil, invalid("key")
	}
	sig, err := b64.DecodeString(parts[2])
	if err != nil || len(sig) != sigLen {
		return "", nil, invalid("signature")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r, s := new(big.Int).SetBytes(sig[:sigLen/2]), new(big.Int).SetBytes(sig[sigLen/2:])
	if strictLowS && s.Cmp(lowSMax()) > 0 {
		return "", nil, invalid("signature") // ECDSA accepts s and N-s alike: only the low form is one spelling of an agent token, which a proposal signature binds by its hash (A2138 (4))
	}
	if !ecdsa.Verify(key, sum[:], r, s) {
		return "", nil, invalid("signature")
	}
	cb, err := b64.DecodeString(parts[1])
	if err != nil {
		return "", nil, invalid("claims encoding")
	}
	return h.Kid, cb, nil
}

// Verify returns the principal of a valid token, or an error that satisfies errors.Is(err, ErrInvalid).
func (v *Verifier) Verify(token string) (Principal, error) {
	kid, cb, err := v.checkSigned(token, false)
	if err != nil {
		return Principal{}, err
	}
	var c claims
	if json.Unmarshal(cb, &c) != nil {
		return Principal{}, invalid("claims")
	}
	if c.Sub == "" || c.Iat == nil || c.Exp == nil || c.Aud != v.audience || c.Iss != Issuer || len(c.Sub) > MaxSubjectLen || !v.tenants[c.Tenant] || len(c.Roles) != 1 {
		return Principal{}, invalid("claims")
	}
	iat, exp := time.Unix(*c.Iat, 0).UTC(), time.Unix(*c.Exp, 0).UTC()
	now := v.clock.Now()
	if iat.After(now.Add(v.skew)) || !exp.Add(v.skew).After(now) || exp.Sub(iat) > v.maxLife || !exp.After(iat) {
		return Principal{}, invalid("time")
	}
	role := Role(c.Roles[0])
	if !knownRole(role) {
		return Principal{}, invalid("role")
	}
	if strings.Contains(c.Sub, ":") { // A2135: a verified token for a principal that cannot be an actor; the facts go to the Record through WithPrincipalRefusals
		return Principal{}, &PrincipalFormError{PrincipalRefusal{TenantID: c.Tenant, AuthnRef: authnRef(kid, c.Sub, *c.Iat), Reason: PrincipalRefusalColon, IDDigest: digestOf(c.Sub), Expires: exp}}
	}
	return Principal{ID: c.Sub, Tenant: c.Tenant, Role: role, IssuedAt: iat, ExpiresAt: exp,
		PrincipalType: principalTypes[role], AssertedBy: c.Iss, AuthnRef: authnRef(kid, c.Sub, *c.Iat)}, nil
}

// principalTypes maps the single role of a session to the principal kind of the Intent Object (ruling A149; end user is end_user, ops is operator, audit is auditor; ruling A1072). The Record
// stores the end user's kind under its v1..v4 name: that mapping is record/chain's StoredKind, applied where an actor is written or compared, never here.
var principalTypes = map[Role]string{RoleEndUser: "end_user", RoleOps: "operator", RoleAudit: "auditor", RoleApprover: "approver"}

// authnRef is a reference to the session, not the token: SHA-256 of the JSON array [kid, sub, iat] (one unambiguous spelling, no separator that a sub could
// contain), as "ses_" and the first 32 hex characters, which is the shape of a SessionId in contracts/schemas/common.v1.json. It carries 128 bits.
func authnRef(kid, sub string, iat int64) string {
	raw, err := json.Marshal([]any{kid, sub, iat})
	if err != nil {
		return "" // cannot happen for a string, a string and an integer; an empty reference is refused by the contract
	}
	sum := sha256.Sum256(raw)
	return "ses_" + hex.EncodeToString(sum[:])[:32]
}

// headerMembersAllowed accepts only the members alg, kid and typ. A token that names its own key (jwk, jku, x5u, x5c) or carries critical
// extensions (crit) is refused, as is any member the core does not understand.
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
