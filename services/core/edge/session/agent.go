package session

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
)

// RoleAgent is the one role an agent's session carries (BEN-39 P3; A1490 D2). It is not one of the four roles of ruling A1: knownRole refuses it, so
// Verify, Middleware and RequireRole never admit an agent token on a human route, and an agent route is mounted with AgentMiddleware only.
const RoleAgent Role = "agent"

// ActorKindAgent is the actor_kind an agent token must carry (enums.v4 ActorKind; CON-09).
const ActorKindAgent = "AGENT"

// The shapes of common.v3 (PrincipalId, AgentId, DelegationId, AgentKeyId, TenantId). Generated types check shape, not patterns, so the verifier checks
// them here; agent_test.go compares each with the schema.
var (
	agentPrincipalRe  = regexp.MustCompile(`^usr_[0-9A-Za-z]{2,32}$`)
	agentIDRe         = regexp.MustCompile(`^agt_[0-9A-Za-z]{2,32}$`)
	agentDelegationRe = regexp.MustCompile(`^dlg_[0-9A-Za-z]{2,32}$`)
	agentKeyIDRe      = regexp.MustCompile(`^agk_[0-9A-Za-z]{2,32}$`)
	agentTenantRe     = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)
)

// AgentPatterns returns the patterns the agent verifier checks, by common.v3 definition name, for the test that compares them with the contract.
func AgentPatterns() map[string]string {
	return map[string]string{"PrincipalId": agentPrincipalRe.String(), "AgentId": agentIDRe.String(), "DelegationId": agentDelegationRe.String(),
		"AgentKeyId": agentKeyIDRe.String(), "TenantId": agentTenantRe.String()}
}

// AgentPrincipal is an authenticated agent request: three identities kept apart (A1490 D2). ID is the represented principal, the token's sub; AgentID is
// the agent; DelegationRef is the one delegation (one link, A1502 to A1504); KeyID is the agent key the token is bound to. None comes from a body or a
// header other than the verified token (INV-12). There is no assurance here: the edge sets SESSION only after every later check has passed (sixth amendment).
type AgentPrincipal struct {
	ID            string
	Tenant        string
	AgentID       string
	DelegationRef string
	KeyID         string
	// PrincipalType is the represented principal's kind. An agent acts for an end user only (A1490 D2: sub is usr_); a delegation from any other kind is
	// refused by the pattern, the safer reading until a decision says otherwise ([OPEN] in status/BEN-39.md, P3).
	PrincipalType string
	AssertedBy    string
	AuthnRef      string // "ses_" and 32 hex characters of a hash of ["agent", kid, sub, agent_id, delegation_ref, kid binding, iat]; never the token
	IssuedAt      time.Time
	ExpiresAt     time.Time
}

// AgentConfig is what an AgentVerifier needs. Every field is required and none has a default (A1518).
type AgentConfig struct {
	Keys     map[string]*ecdsa.PublicKey // the IdP's keys, by kid
	Audience string
	Tenants  []string
	// MaxLifetime is the agent token lifetime ceiling: Founder configuration (A1518, agent_token_lifetime_max_s), strictly below the human CeilingLifetime.
	MaxLifetime time.Duration
	// Skew is the session skew (A21; A1518: the token skew is the existing session skew), zero or more and below MaxLifetime.
	Skew  time.Duration
	Clock clock.Clock
}

// AgentVerifier checks agent tokens. It holds no mutable state. It shares the header and signature checks of Verifier and nothing else: an agent token's
// claims are a closed set, decoded strictly.
type AgentVerifier struct {
	sig     *Verifier
	maxLife time.Duration
}

// NewAgentVerifier refuses to start without every field, with a lifetime at or above the human ceiling, or with a key that is not P-256.
func NewAgentVerifier(c AgentConfig) (*AgentVerifier, error) {
	if c.MaxLifetime <= 0 || c.MaxLifetime >= CeilingLifetime {
		return nil, errors.New("session: the agent token lifetime must be positive and below the human ceiling")
	}
	for _, t := range c.Tenants {
		if !agentTenantRe.MatchString(t) {
			return nil, fmt.Errorf("session: tenant %q is not a tenant id", t)
		}
	}
	v, err := NewVerifier(Config{Keys: c.Keys, Audience: c.Audience, Tenants: c.Tenants, MaxLifetime: c.MaxLifetime, Skew: c.Skew, Clock: c.Clock})
	if err != nil {
		return nil, err
	}
	return &AgentVerifier{sig: v, maxLife: c.MaxLifetime}, nil
}

// agentClaims is the closed claim set of an agent token (agentClaimMembers spells it). It is decoded with DisallowUnknownFields at every depth, after a
// walk that refuses, at any depth, a member name that is not an exact name of the set and two names equal under case folding (A1683): there is no
// assurance, scope, second binding or second spelling a token could add.
type agentClaims struct {
	Sub           string   `json:"sub"`
	Aud           string   `json:"aud"`
	Iss           string   `json:"iss"`
	Tenant        string   `json:"tenant_id"`
	Roles         []string `json:"roles"`
	Iat           *int64   `json:"iat"`
	Exp           *int64   `json:"exp"`
	ActorKind     string   `json:"actor_kind"`
	AgentID       string   `json:"agent_id"`
	DelegationRef string   `json:"delegation_ref"`
	Cnf           *struct {
		Kid string `json:"kid"`
	} `json:"cnf"`
}

// VerifyAgent returns the agent principal of a valid agent token, or an error that satisfies errors.Is(err, ErrInvalid). Every failure is the one error.
func (a *AgentVerifier) VerifyAgent(token string) (AgentPrincipal, error) {
	kid, cb, err := a.sig.checkSigned(token, true)
	if err != nil {
		return AgentPrincipal{}, err
	}
	if !strictMembers(cb, agentClaimMembers) {
		return AgentPrincipal{}, invalid("claims members")
	}
	dec := json.NewDecoder(bytes.NewReader(cb))
	dec.DisallowUnknownFields()
	var c agentClaims
	if dec.Decode(&c) != nil {
		return AgentPrincipal{}, invalid("claims")
	}
	if _, err := dec.Token(); err != io.EOF {
		return AgentPrincipal{}, invalid("claims trailing")
	}
	if c.Iat == nil || c.Exp == nil || c.Cnf == nil || c.Aud != a.sig.audience || c.Iss != Issuer || !a.sig.tenants[c.Tenant] ||
		len(c.Roles) != 1 || Role(c.Roles[0]) != RoleAgent || c.ActorKind != ActorKindAgent ||
		!agentPrincipalRe.MatchString(c.Sub) || !agentIDRe.MatchString(c.AgentID) || !agentDelegationRe.MatchString(c.DelegationRef) || !agentKeyIDRe.MatchString(c.Cnf.Kid) {
		return AgentPrincipal{}, invalid("claims")
	}
	iat, exp := time.Unix(*c.Iat, 0).UTC(), time.Unix(*c.Exp, 0).UTC()
	now := a.sig.clock.Now()
	if iat.After(now.Add(a.sig.skew)) || !exp.Add(a.sig.skew).After(now) || exp.Sub(iat) > a.maxLife || !exp.After(iat) {
		return AgentPrincipal{}, invalid("time")
	}
	return AgentPrincipal{ID: c.Sub, Tenant: c.Tenant, AgentID: c.AgentID, DelegationRef: c.DelegationRef, KeyID: c.Cnf.Kid,
		PrincipalType: principalTypes[RoleEndUser], AssertedBy: c.Iss, IssuedAt: iat, ExpiresAt: exp,
		AuthnRef: agentAuthnRef(kid, c.Sub, c.AgentID, c.DelegationRef, c.Cnf.Kid, *c.Iat)}, nil
}

// agentAuthnRef is a reference to the agent session, never the token, derived apart from a human session's (the "agent" label), so an agent session and a
// human session of the same principal never share a reference.
func agentAuthnRef(kid, sub, agentID, delegationRef, keyID string, iat int64) string {
	raw, err := json.Marshal([]any{"agent", kid, sub, agentID, delegationRef, keyID, iat})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return "ses_" + hex.EncodeToString(sum[:])[:32]
}

// memberSet is a closed set of object member names, each mapped to the member set of its value when that value is an object, or to nil when it is not.
type memberSet map[string]memberSet

// agentClaimMembers is agentClaims's closed claim set, spelled exactly (A1683): encoding/json matches a field name by case folding, so the walk, not the
// decoder, decides which names an agent token may carry.
var agentClaimMembers = memberSet{"sub": nil, "aud": nil, "iss": nil, "tenant_id": nil, "roles": nil, "iat": nil, "exp": nil, "actor_kind": nil,
	"agent_id": nil, "delegation_ref": nil, "cnf": memberSet{"kid": nil}}

// strictMembers walks a JSON document and is false when the document is not one JSON value, or when any object, at any depth, has a member name that is
// not an exact, case-sensitive name of its closed set, or two member names that are equal under case folding (A1683).
func strictMembers(b []byte, allowed memberSet) bool {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if !walkValue(dec, 0, allowed) {
		return false
	}
	_, err := dec.Token()
	return err == io.EOF
}

// maxClaimDepth bounds the walk; an agent token's claims are two levels deep.
const maxClaimDepth = 8

// walkValue walks one value. allowed is the member set when the value may be an object; an object where the set is nil is refused.
func walkValue(dec *json.Decoder, depth int, allowed memberSet) bool {
	if depth > maxClaimDepth {
		return false
	}
	t, err := dec.Token()
	if err != nil {
		return false
	}
	d, ok := t.(json.Delim)
	if !ok {
		return true
	}
	switch d {
	case '{':
		if allowed == nil || !walkMembers(dec, depth, allowed) {
			return false
		}
	case '[':
		for dec.More() {
			if !walkValue(dec, depth+1, nil) {
				return false
			}
		}
	default:
		return false
	}
	_, err = dec.Token()
	return err == nil
}

// walkMembers walks an object's members after its opening brace.
func walkMembers(dec *json.Decoder, depth int, allowed memberSet) bool {
	var seen []string
	for dec.More() {
		k, err := dec.Token()
		name, ok := k.(string)
		if err != nil || !ok {
			return false
		}
		next, known := allowed[name]
		if !known {
			return false
		}
		for _, s := range seen {
			if strings.EqualFold(s, name) {
				return false
			}
		}
		seen = append(seen, name)
		if !walkValue(dec, depth+1, next) {
			return false
		}
	}
	return true
}

type agentCtxKey struct{}

// AgentFromContext returns the agent principal of a request that passed AgentMiddleware. A human principal is never found here, nor an agent one by FromContext.
func AgentFromContext(ctx context.Context) (AgentPrincipal, bool) {
	p, ok := ctx.Value(agentCtxKey{}).(AgentPrincipal)
	return p, ok
}

// AgentRefusal is why the agent middleware refuses: no credentials of the right shape or no valid agent session, or no correlation ID could be minted.
type AgentRefusal int

// The two refusals of the agent middleware.
const (
	AgentRefusedCredentials AgentRefusal = iota + 1
	AgentRefusedNoCorrelation
)

// AgentRefuser writes the body of an agent middleware refusal. corr is the minted correlation ID, or the fixed no-correlation value for AgentRefusedNoCorrelation.
type AgentRefuser func(w http.ResponseWriter, why AgentRefusal, corr string)

// AgentMiddleware requires a valid agent session on every request of an agent route (A1490 D3 steps 1 and 2: the agent role is checked by the token's
// closed claim set). Exactly one Authorization header (D3 step 3). Its refusals are Middleware's: 401 UNAUTHENTICATED with no credential, 401
// SESSION_INVALID with one fixed message otherwise, and a correlation ID the edge mints.
func AgentMiddleware(v *AgentVerifier, ids IDs) func(http.Handler) http.Handler {
	return AgentMiddlewareWith(v, ids, nil)
}

// AgentMiddlewareWith is AgentMiddleware whose refusals refuse writes (BEN-39 P6: the agent routes answer errors.v5's AgentErrorEnvelope, D8). A nil refuse
// keeps AgentMiddleware's errors.v2 bodies. The checks, their order and the statuses are the same either way.
func AgentMiddlewareWith(v *AgentVerifier, ids IDs, refuse AgentRefuser) func(http.Handler) http.Handler {
	credentials := func(w http.ResponseWriter, code contracts.ErrorsV2ErrorCode, message, corr string) {
		if refuse != nil {
			refuse(w, AgentRefusedCredentials, corr)
			return
		}
		writeError(w, code, message, corr)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			corr, ok := correlationID(r, ids)
			if !ok {
				if refuse != nil {
					w.Header().Set(CorrelationHeader, noCorrelationID)
					refuse(w, AgentRefusedNoCorrelation, noCorrelationID)
					return
				}
				refuseNoCorrelation(w)
				return
			}
			r = r.WithContext(telemetry.WithCorrelation(context.WithValue(r.Context(), corrKey{}, corr), corr))
			w.Header().Set(CorrelationHeader, corr)
			values := r.Header.Values("Authorization")
			if len(values) == 0 {
				credentials(w, contracts.ErrorsV2ErrorCodeUNAUTHENTICATED, "A session is required.", corr)
				return
			}
			token, ok := bearerToken(values[0])
			if len(values) != 1 || !ok {
				credentials(w, contracts.ErrorsV2ErrorCodeSESSIONINVALID, "The session is not valid.", corr)
				return
			}
			p, err := v.VerifyAgent(token)
			if err != nil {
				slog.Warn("agent session rejected", "correlation_id", corr)
				credentials(w, contracts.ErrorsV2ErrorCodeSESSIONINVALID, "The session is not valid.", corr)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), agentCtxKey{}, p)))
		})
	}
}
