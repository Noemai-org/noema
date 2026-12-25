package operator

import (
	"errors"
	"slices"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// The standard sign-in token path (UI-08 slice 2; REQ-TRU-017, REQ-SEC-001; INV-12, INV-16; A2021, A2022, A1905).
//
// A person's own OpenID Connect ID token, issued by the enterprise's identity provider for one sign-in the console began for ONE exact action, authorises that action: the provider echoes the nonce
// the console sent, and the nonce is the hash of the action (platform/operatoraction), which names the tenant, the kind, every parameter and a random one-time ID. This package does not read the token:
// an IDTokenReader does (the composition gives it the console's checked reader, one fixed algorithm for the provider), so that Trust imports nothing of the console. What this package decides is
// who the person is (the token's subject, never a header or a certificate), what they may do (the provider's groups mapped to permissions, an unmapped group giving nothing), and how fresh the
// sign-in is (the login time the provider SIGNED, and nothing else).
//
// The legacy path (Verifier, the `operator` audience, the `action_hash` claim, ActionHash) is unchanged and has its own pinned test.

// ErrNotPermitted is returned for a token that is authentic and for this action but whose person holds no permission for it: the groups of the token map to nothing, or not to this kind.
var ErrNotPermitted = errors.New("operator: the person holds no permission for this action")

// IDClaims is what a checked ID token says about the person. Nothing else of the token is read.
type IDClaims struct {
	Subject   string
	Groups    []string
	AMR       []string  // the authentication methods the provider names, if it names any
	AuthTime  time.Time // the login time the provider signed (auth_time): the only source of a fresh sign-in
	ExpiresAt time.Time
}

// IDTokenReader checks an ID token (signature under the provider's one algorithm and keys, issuer, audience, lifetime, tenant) and that its nonce is exactly nonce, and returns the claims. It returns
// ErrNotForThisRequest for a token that is authentic and for this tenant but carries another nonce (the token is for another action), and any other error for a token it will not accept.
type IDTokenReader interface {
	Read(token, nonce, tenantID string) (IDClaims, error)
}

// StandardConfig is what a Standard needs. All are required; Policy.MaxAge is the age a fresh sign-in may have and has no default.
type StandardConfig struct {
	Reader IDTokenReader
	// Permissions maps the groups of a token to the permissions they carry (mode.change, brake.engage, brake.clear). A group the enterprise's map does not name gives nothing.
	Permissions func(groups []string) []string
	// Policy is the three-part rule, all of it required and none of it defaulted (A2138.2): MaxAge is how old the signed login time may be for STEP_UP, every factor the token names must be in AllowedAMR, and at least one must be in PossessionAMR. A token with no amr is never STEP_UP.
	Policy Policy
	Clock  clock.Clock
}

// Standard verifies actions authorised by a person's standard sign-in token. It holds no mutable state.
type Standard struct {
	reader IDTokenReader
	perms  func([]string) []string
	policy Policy
	clock  clock.Clock
}

// NewStandard refuses a configuration with a part missing, a non-positive age, or half of the factor rules.
func NewStandard(c StandardConfig) (*Standard, error) {
	if c.Reader == nil || c.Permissions == nil || c.Clock == nil || c.Policy.MaxAge <= 0 {
		return nil, errors.New("operator: a token reader, a permission map, a clock and the age of a fresh sign-in are all required")
	}
	if len(c.Policy.AllowedAMR) == 0 || len(c.Policy.PossessionAMR) == 0 {
		return nil, errors.New("operator: the three-part fresh-login policy is required: an age, the allowed factors and a possession factor (A2138.2)")
	}
	for _, f := range c.Policy.AllowedAMR {
		if f == "" {
			return nil, errors.New("operator: a factor is empty")
		}
	}
	for _, f := range c.Policy.PossessionAMR {
		if !slices.Contains(c.Policy.AllowedAMR, f) {
			return nil, errors.New("operator: a possession factor is not an allowed factor")
		}
	}
	return &Standard{reader: c.Reader, perms: c.Permissions, clock: c.Clock,
		policy: Policy{MaxAge: c.Policy.MaxAge, AllowedAMR: slices.Clone(c.Policy.AllowedAMR), PossessionAMR: slices.Clone(c.Policy.PossessionAMR)}}, nil
}

// VerifyAction checks the token against this tenant and this exact action, and returns the verified operator: the principal from the token's subject, the tenant from the route (the action names
// the same), the permissions from the groups, the assurance from the signed login time and the action's one-time ID as the once-only ID the owner spends. It returns ErrInvalid for a token that is
// not accepted, ErrNotForThisRequest for a token of another action or an action of another tenant than the route's, and ErrNotPermitted for a person without the permission of the action's kind.
func (s *Standard) VerifyAction(token, tenantID string, a operatoraction.Action) (Verified, error) {
	if s == nil || a.TenantID == "" || a.OneTimeID == "" {
		return Verified{}, invalid("not configured")
	}
	if a.TenantID != tenantID {
		return Verified{}, ErrNotForThisRequest
	}
	c, err := s.reader.Read(token, a.Hash(), tenantID)
	if err != nil {
		if errors.Is(err, ErrNotForThisRequest) {
			return Verified{}, ErrNotForThisRequest
		}
		return Verified{}, invalid("token")
	}
	if !subRe.MatchString(c.Subject) || c.AuthTime.IsZero() {
		return Verified{}, invalid("claims")
	}
	perms := slices.Clone(s.perms(slices.Clone(c.Groups)))
	if !slices.Contains(perms, a.Permission()) {
		return Verified{}, ErrNotPermitted
	}
	return Verified{
		Operator:   modes.Operator{PrincipalID: "operator:" + c.Subject, TenantID: tenantID, Permissions: perms, Assurance: s.assurance(c.AuthTime.UTC(), c.AMR), TokenID: a.OneTimeID},
		ActionHash: a.Hash(),
		ExpiresAt:  c.ExpiresAt.UTC(),
	}, nil
}

// assurance is STEP_UP only when the signed login is no older than the policy's age (a login exactly that old counts) and not in the future; and, when the policy names factors, every factor the
// token names is allowed and at least one is a possession factor. Otherwise it is SESSION. A clock behind the login is not trusted.
func (s *Standard) assurance(auth time.Time, amr []string) modes.Assurance {
	now := s.clock.Now()
	if auth.After(now) || now.Sub(auth) > s.policy.MaxAge {
		return modes.AssuranceSession
	}
	possession := false
	for _, f := range amr {
		if !slices.Contains(s.policy.AllowedAMR, f) {
			return modes.AssuranceSession
		}
		if slices.Contains(s.policy.PossessionAMR, f) {
			possession = true
		}
	}
	if !possession {
		return modes.AssuranceSession
	}
	return modes.AssuranceStepUp
}
