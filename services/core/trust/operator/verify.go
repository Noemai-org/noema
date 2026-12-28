package operator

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
	"slices"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// Audience is the audience of an operator token. A token for any other audience is refused.
const Audience = "operator"

// Errors. ErrInvalid is returned for every token the core will not accept, whatever the reason. ErrNotForThisRequest is returned only for a token that is authentic and valid but names another tenant or
// another action than the request in hand.
var (
	ErrInvalid           = errors.New("operator: invalid token")
	ErrNotForThisRequest = errors.New("operator: the token is not for this request")
)

func invalid(why string) error { return fmt.Errorf("%w: %s", ErrInvalid, why) }

// Policy is the deployment's rule for a STEP_UP login of an operator. All three parts are the Founders' data and none has a default (AGENT-16): the zero Policy means no login is ever STEP_UP.
type Policy struct {
	MaxAge        time.Duration // the longest time between the login and the change; a login exactly this old counts
	AllowedAMR    []string      // every factor the token names must be listed: it must exclude any factor an agent can complete in the person's open browser
	PossessionAMR []string      // at least one factor the token names must be listed: a possession factor on a separate channel (a subset of AllowedAMR)
}

func (p Policy) zero() bool {
	return p.MaxAge == 0 && len(p.AllowedAMR) == 0 && len(p.PossessionAMR) == 0
}

func (p Policy) valid() bool {
	if p.MaxAge <= 0 || len(p.AllowedAMR) == 0 || len(p.PossessionAMR) == 0 {
		return false
	}
	for _, f := range p.AllowedAMR {
		if f == "" {
			return false
		}
	}
	for _, f := range p.PossessionAMR {
		if !slices.Contains(p.AllowedAMR, f) {
			return false
		}
	}
	return true
}

// Config is what a Verifier needs. Keys, Issuer, MaxLifetime and Clock are required; a zero Skew allows no leeway; a zero Policy refuses every raise, and a partly set one is an error.
type Config struct {
	Keys        map[string]*ecdsa.PublicKey // by kid
	Issuer      string
	MaxLifetime time.Duration // the longest a token may live (exp - iat); positive. The composition holds it to the session ceiling (Trust imports nothing of the edge)
	Skew        time.Duration // the leeway on iat and exp; zero or more, below MaxLifetime
	Policy      Policy
	RefusedAMR  []string // factors that make a token invalid for every action, a lowering included; a policy may not name one
	Clock       clock.Clock
}

// Verifier checks operator tokens. It holds no mutable state.
type Verifier struct {
	keys    map[string]*ecdsa.PublicKey
	issuer  string
	maxLife time.Duration
	skew    time.Duration
	policy  Policy
	refused []string // factors that make a token invalid
	clock   clock.Clock
}

// NewVerifier refuses to start without keys, an issuer, a maximum lifetime and a clock, and accepts only P-256 keys.
func NewVerifier(c Config) (*Verifier, error) {
	if len(c.Keys) == 0 || c.Issuer == "" || c.MaxLifetime <= 0 || c.Clock == nil {
		return nil, errors.New("operator: keys, an issuer, a positive maximum lifetime and a clock are all required")
	}
	if c.Skew < 0 || c.Skew >= c.MaxLifetime {
		return nil, errors.New("operator: the skew must be zero or more and below the maximum lifetime")
	}
	if !c.Policy.zero() && !c.Policy.valid() {
		return nil, errors.New("operator: the step-up policy is partly set: it needs an age, the allowed factors and a possession factor that is one of them, or nothing at all")
	}
	for _, f := range c.RefusedAMR {
		if f == "" || slices.Contains(c.Policy.AllowedAMR, f) || slices.Contains(c.Policy.PossessionAMR, f) {
			return nil, errors.New("operator: a refused factor has no name, or the step-up policy names it")
		}
	}
	v := &Verifier{refused: slices.Clone(c.RefusedAMR), keys: make(map[string]*ecdsa.PublicKey, len(c.Keys)), issuer: c.Issuer, maxLife: c.MaxLifetime, skew: c.Skew, clock: c.Clock,
		policy: Policy{MaxAge: c.Policy.MaxAge, AllowedAMR: slices.Clone(c.Policy.AllowedAMR), PossessionAMR: slices.Clone(c.Policy.PossessionAMR)}}
	for kid, k := range c.Keys {
		if kid == "" || k == nil || k.Curve != elliptic.P256() {
			return nil, fmt.Errorf("operator: key %q is missing or not P-256", kid)
		}
		v.keys[kid] = k
	}
	return v, nil
}

// Verified is what the core read from a token it verified. Nothing else may build an Operator for modes.Decide.
type Verified struct {
	Operator   modes.Operator // the principal, the tenant, the permissions, the strength of the login and the once-only id: all from the token
	ActionHash string         // the action the token is for (already equal to the request's)
	ExpiresAt  time.Time
}

type header struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type claims struct {
	Iss         string   `json:"iss"`
	Aud         string   `json:"aud"`
	Sub         string   `json:"sub"`
	Tenant      string   `json:"tenant_id"`
	JTI         string   `json:"jti"`
	Iat         *int64   `json:"iat"`
	Exp         *int64   `json:"exp"`
	AuthTime    *int64   `json:"auth_time"`
	AMR         []string `json:"amr"`
	Permissions []string `json:"permissions"`
	ActionHash  string   `json:"action_hash"`
}

var (
	// subRe is the name part of an operator principal (mode-config.v1 OperatorPrincipal is "operator:" and this).
	subRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	tenantRe = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)
	// jtiRe bounds the once-only id: it is stored, so it is short and has no space or control character.
	jtiRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
	actionRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// b64 is strict: the unused trailing bits of a segment must be zero, so one token has exactly one spelling.
var b64 = base64.RawURLEncoding.Strict()

// segments names the three parts of a compact token, so no count is written as a number.
var segments = []string{"header", "claims", "signature"}

// ActionHash is the hash a token must carry for the change of one tenant: the SHA-256 of the RFC 8785 text of an object with the tenant's ID and every member of the request that is present. The
// request names no tenant (INV-12), so the tenant is added here from the path of the route and checked against the token's own.
func ActionHash(tenantID string, r contracts.ModeChangeRequestV1) (string, error) {
	m := map[string]any{"tenant_id": tenantID, "schema_version": string(r.SchemaVersion), "capability_id": string(r.CapabilityId), "segment": string(r.Segment),
		"expected_version": r.ExpectedVersion, "read_enabled": r.ReadEnabled, "write_mode": string(r.WriteMode)}
	if r.NotBefore != nil {
		m["not_before"] = string(*r.NotBefore)
	}
	if r.NotAfter != nil {
		m["not_after"] = string(*r.NotAfter)
	}
	return crypto.HashOf(m)
}

// Verify checks the token and that it is for this tenant and this request. It returns the verified operator, or an error that satisfies errors.Is(err, ErrInvalid) or errors.Is(err, ErrNotForThisRequest)
// and a zero Verified. The tenant is the one the route names; the token's own tenant is the only one the change is made in, and the two must be the same.
func (v *Verifier) Verify(token, tenantID string, req contracts.ModeChangeRequestV1) (Verified, error) {
	c, err := v.read(token)
	if err != nil {
		return Verified{}, err
	}
	want, err := ActionHash(tenantID, req)
	if err != nil {
		return Verified{}, fmt.Errorf("operator: the request's action cannot be hashed: %w", err)
	}
	return v.forAction(c, tenantID, want)
}

// PermissionOpen is the permission a token needs to open a handoff. As with a mode change, the caller checks it: this package only says what the token holds.
const PermissionOpen = "handoff.open"

// OpenActionHash is the hash a token must carry to open one handoff of one tenant: the SHA-256 of the RFC 8785 text of the action, the reference and the tenant. No mode change has the same members, so a token
// for one action is never a token for the other.
func OpenActionHash(tenantID, handoffRef string) (string, error) {
	return crypto.HashOf(map[string]any{"action": PermissionOpen, "handoff_ref": handoffRef, "tenant_id": tenantID})
}

// VerifyOpen checks the token as Verify does, and that it is for opening this handoff of this tenant (EXE-18, A2021).
func (v *Verifier) VerifyOpen(token, tenantID, handoffRef string) (Verified, error) {
	c, err := v.read(token)
	if err != nil {
		return Verified{}, err
	}
	want, err := OpenActionHash(tenantID, handoffRef)
	if err != nil {
		return Verified{}, fmt.Errorf("operator: the action cannot be hashed: %w", err)
	}
	return v.forAction(c, tenantID, want)
}

// forAction holds the token's claims to one tenant and one action, and gives the operator they name.
func (v *Verifier) forAction(c claims, tenantID, want string) (Verified, error) {
	if c.Tenant != tenantID || c.ActionHash != want {
		return Verified{}, ErrNotForThisRequest
	}
	now := v.clock.Now()
	auth := time.Unix(*c.AuthTime, 0).UTC()
	return Verified{
		Operator:   modes.Operator{PrincipalID: "operator:" + c.Sub, TenantID: c.Tenant, Permissions: slices.Clone(c.Permissions), Assurance: v.assurance(auth, c.AMR, now), TokenID: c.JTI},
		ActionHash: c.ActionHash,
		ExpiresAt:  time.Unix(*c.Exp, 0).UTC(),
	}, nil
}

// read checks everything about the token itself.
func (v *Verifier) read(token string) (claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != len(segments) {
		return claims{}, invalid("not three parts")
	}
	hb, err := b64.DecodeString(parts[0])
	if err != nil {
		return claims{}, invalid("header encoding")
	}
	var h header
	if json.Unmarshal(hb, &h) != nil || !headerMembersAllowed(hb) {
		return claims{}, invalid("header")
	}
	if h.Alg != "ES256" {
		return claims{}, invalid("algorithm")
	}
	key, ok := v.keys[h.Kid]
	if !ok {
		return claims{}, invalid("key")
	}
	if !signatureValid(key, parts) {
		return claims{}, invalid("signature")
	}
	cb, err := b64.DecodeString(parts[1])
	if err != nil {
		return claims{}, invalid("claims encoding")
	}
	var c claims
	if json.Unmarshal(cb, &c) != nil {
		return claims{}, invalid("claims")
	}
	if c.Iss != v.issuer || c.Aud != Audience || !subRe.MatchString(c.Sub) || !tenantRe.MatchString(c.Tenant) || !jtiRe.MatchString(c.JTI) || !actionRe.MatchString(c.ActionHash) ||
		c.Iat == nil || c.Exp == nil || c.AuthTime == nil || *c.AuthTime <= 0 || len(c.AMR) == 0 {
		return claims{}, invalid("claims")
	}
	for _, f := range c.AMR {
		if f == "" || slices.Contains(v.refused, f) {
			return claims{}, invalid("factors")
		}
	}
	for i, p := range c.Permissions {
		if p == "" || slices.Contains(c.Permissions[:i], p) {
			return claims{}, invalid("permissions")
		}
	}
	iat, exp, auth := time.Unix(*c.Iat, 0).UTC(), time.Unix(*c.Exp, 0).UTC(), time.Unix(*c.AuthTime, 0).UTC()
	now := v.clock.Now()
	if iat.After(now.Add(v.skew)) || !exp.Add(v.skew).After(now) || !exp.After(iat) || exp.Sub(iat) > v.maxLife || auth.After(iat.Add(v.skew)) {
		return claims{}, invalid("time")
	}
	return c, nil
}

// assurance is the strength of the login in the words of enums.v2 Assurance: STEP_UP when the login is no older than the policy allows (and not in the future), every factor is listed and at least one is a
// possession factor; otherwise SESSION. With no policy it is always SESSION. The comparison of a factor is exact: no case folding and no trimming.
func (v *Verifier) assurance(auth time.Time, amr []string, now time.Time) modes.Assurance {
	p := v.policy
	if !p.valid() || auth.After(now) || now.Sub(auth) > p.MaxAge {
		return modes.AssuranceSession
	}
	possession := false
	for _, f := range amr {
		if !slices.Contains(p.AllowedAMR, f) {
			return modes.AssuranceSession
		}
		if slices.Contains(p.PossessionAMR, f) {
			possession = true
		}
	}
	if !possession {
		return modes.AssuranceSession
	}
	return modes.AssuranceStepUp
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
