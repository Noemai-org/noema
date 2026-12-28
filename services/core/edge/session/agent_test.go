package session_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// SYNTHETIC values (AGENT-25). The agent lifetime here is a test value, not the Founders' (A1518).
const (
	agentKid      = "idp-agent-test"
	agentAudience = "noema-core"
	agentTenant   = "ten_SYNTH01"
	agentLife     = 4 * time.Minute
	agentSkew     = 20 * time.Second
)

var agentNow = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

type agentIssuer struct{ priv *ecdsa.PrivateKey }

func newAgentIssuer(t testing.TB) agentIssuer {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return agentIssuer{priv: k}
}

func enc(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// sign signs raw claims bytes as they are, so a test can send repeated or unknown members.
func (i agentIssuer) sign(t testing.TB, header string, claims string) string {
	t.Helper()
	signing := enc([]byte(header)) + "." + enc([]byte(claims))
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, i.priv, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	session.LowS(s).FillBytes(sig[32:])
	return signing + "." + enc(sig)
}

const agentHeader = `{"alg":"ES256","typ":"JWT","kid":"` + agentKid + `"}`

func agentClaims(over map[string]any, drop ...string) string {
	c := map[string]any{"sub": "usr_SYNTH01", "aud": agentAudience, "iss": session.Issuer, "tenant_id": agentTenant, "roles": []string{"agent"},
		"iat": agentNow.Unix(), "exp": agentNow.Add(3 * time.Minute).Unix(), "actor_kind": "AGENT", "agent_id": "agt_SYNTH01",
		"delegation_ref": "dlg_SYNTH01", "cnf": map[string]any{"kid": "agk_SYNTH01"}}
	for k, v := range over {
		c[k] = v
	}
	for _, k := range drop {
		delete(c, k)
	}
	b, _ := json.Marshal(c)
	return string(b)
}

func agentVerifier(t testing.TB, i agentIssuer) *session.AgentVerifier {
	t.Helper()
	v, err := session.NewAgentVerifier(session.AgentConfig{Keys: map[string]*ecdsa.PublicKey{agentKid: &i.priv.PublicKey}, Audience: agentAudience,
		Tenants: []string{agentTenant}, MaxLifetime: agentLife, Skew: agentSkew, Clock: clock.NewManual(agentNow)})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// A1490 D2: the token's sub is the represented principal; the agent, the one delegation and the key binding come from the verified token only.
func TestAnAgentTokenNamesThreeSeparateIdentities(t *testing.T) {
	i := newAgentIssuer(t)
	p, err := agentVerifier(t, i).VerifyAgent(i.sign(t, agentHeader, agentClaims(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "usr_SYNTH01" || p.AgentID != "agt_SYNTH01" || p.DelegationRef != "dlg_SYNTH01" || p.KeyID != "agk_SYNTH01" || p.Tenant != agentTenant ||
		p.PrincipalType != "end_user" || p.AssertedBy != session.Issuer || !strings.HasPrefix(p.AuthnRef, "ses_") || len(p.AuthnRef) != 36 {
		t.Fatalf("principal %+v", p)
	}
	if !p.ExpiresAt.Equal(agentNow.Add(3 * time.Minute)) {
		t.Fatalf("expires %v", p.ExpiresAt)
	}
}

// A1490 D2, D3 step 1; A1518 explicit validation: issuer, audience, algorithm and key id each refused on its own; strict claims, no member the edge
// does not know (no assurance: the edge sets it), no repeated member, one role, one link.
func TestEveryWrongAgentTokenIsRefused(t *testing.T) {
	i := newAgentIssuer(t)
	other := newAgentIssuer(t)
	v := agentVerifier(t, i)
	tokens := map[string]string{
		"another issuer":                 i.sign(t, agentHeader, agentClaims(map[string]any{"iss": "someone-else"})),
		"another audience":               i.sign(t, agentHeader, agentClaims(map[string]any{"aud": "noema-other"})),
		"another algorithm":              i.sign(t, `{"alg":"HS256","typ":"JWT","kid":"`+agentKid+`"}`, agentClaims(nil)),
		"no algorithm":                   i.sign(t, `{"typ":"JWT","kid":"`+agentKid+`"}`, agentClaims(nil)),
		"another key id":                 i.sign(t, `{"alg":"ES256","typ":"JWT","kid":"idp-other"}`, agentClaims(nil)),
		"another key":                    other.sign(t, agentHeader, agentClaims(nil)),
		"a header that names a key":      i.sign(t, `{"alg":"ES256","typ":"JWT","kid":"`+agentKid+`","jwk":{}}`, agentClaims(nil)),
		"a human role":                   i.sign(t, agentHeader, agentClaims(map[string]any{"roles": []string{string(session.RoleEndUser)}})),
		"two roles":                      i.sign(t, agentHeader, agentClaims(map[string]any{"roles": []string{"agent", "approver"}})),
		"an assurance claim":             i.sign(t, agentHeader, agentClaims(map[string]any{"assurance": "STEP_UP"})),
		"an unknown claim":               i.sign(t, agentHeader, agentClaims(map[string]any{"scope": "everything"})),
		"a repeated claim":               i.sign(t, agentHeader, strings.Replace(agentClaims(nil), `"sub":"usr_SYNTH01"`, `"sub":"usr_SYNTH01","sub":"usr_SYNTH02"`, 1)),
		"a human actor kind":             i.sign(t, agentHeader, agentClaims(map[string]any{"actor_kind": "HUMAN"})),
		"no agent id":                    i.sign(t, agentHeader, agentClaims(nil, "agent_id")),
		"no delegation":                  i.sign(t, agentHeader, agentClaims(nil, "delegation_ref")),
		"a delegation chain":             i.sign(t, agentHeader, agentClaims(map[string]any{"delegation_ref": []string{"dlg_SYNTH01", "dlg_SYNTH02"}})),
		"no key binding":                 i.sign(t, agentHeader, agentClaims(nil, "cnf")),
		"a key binding with more":        i.sign(t, agentHeader, agentClaims(map[string]any{"cnf": map[string]any{"kid": "agk_SYNTH01", "jwk": map[string]any{}}})),
		"a repeated binding kid":         i.sign(t, agentHeader, strings.Replace(agentClaims(nil), `"kid":"agk_SYNTH01"`, `"kid":"agk_SYNTH01","kid":"agk_SYNTH02"`, 1)),
		"a principal that is an agent":   i.sign(t, agentHeader, agentClaims(map[string]any{"sub": "agt_SYNTH01"})),
		"an agent id that is a person":   i.sign(t, agentHeader, agentClaims(map[string]any{"agent_id": "usr_SYNTH01"})),
		"a binding that is not a key id": i.sign(t, agentHeader, agentClaims(map[string]any{"cnf": map[string]any{"kid": "agt_SYNTH01"}})),
		"a delegation of another shape":  i.sign(t, agentHeader, agentClaims(map[string]any{"delegation_ref": "SYNTH01"})),
		"an unserved tenant":             i.sign(t, agentHeader, agentClaims(map[string]any{"tenant_id": "ten_SYNTH02"})),
		"longer than the agent lifetime": i.sign(t, agentHeader, agentClaims(map[string]any{"exp": agentNow.Add(agentLife + time.Second).Unix()})),
		"expired beyond the skew":        i.sign(t, agentHeader, agentClaims(map[string]any{"iat": agentNow.Add(-3 * time.Minute).Unix(), "exp": agentNow.Add(-agentSkew - time.Second).Unix()})),
		"issued beyond the skew":         i.sign(t, agentHeader, agentClaims(map[string]any{"iat": agentNow.Add(agentSkew + time.Second).Unix(), "exp": agentNow.Add(2 * time.Minute).Unix()})),
		"no iat":                         i.sign(t, agentHeader, agentClaims(nil, "iat")),
		"a fractional exp":               i.sign(t, agentHeader, strings.Replace(agentClaims(nil), `"exp":`+jsonInt(agentNow.Add(3*time.Minute).Unix()), `"exp":`+jsonInt(agentNow.Add(3*time.Minute).Unix())+".5", 1)),
		"not three parts":                "a.b",
		"trailing data after the claims": i.sign(t, agentHeader, agentClaims(nil)+" {}"),
	}
	for name, tok := range tokens {
		if _, err := v.VerifyAgent(tok); !errors.Is(err, session.ErrInvalid) {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

// A1683 (P3): claim names are case-sensitive. encoding/json matches a struct field by case folding, so a token that spells a claim in another case, alone
// or beside the exact spelling, would decode into that claim; each is refused, at the top level and inside cnf. SYNTHETIC tokens, validly signed.
func TestAgentClaimNamesAreCaseSensitive(t *testing.T) {
	i := newAgentIssuer(t)
	v := agentVerifier(t, i)
	base := agentClaims(nil)
	swap := func(from, to string) string { return strings.Replace(base, from, to, 1) }
	tokens := map[string]string{
		"sub then SUB":               swap(`"sub":"usr_SYNTH01"`, `"sub":"usr_SYNTH01","SUB":"usr_SYNTH02"`),
		"SUB then sub":               swap(`"sub":"usr_SYNTH01"`, `"SUB":"usr_SYNTH02","sub":"usr_SYNTH01"`),
		"Sub alone":                  swap(`"sub":`, `"Sub":`),
		"a folded long s alone":      swap(`"sub":`, `"\u017fub":`),
		"sub then a folded long s":   swap(`"sub":"usr_SYNTH01"`, `"sub":"usr_SYNTH01","\u017fub":"usr_SYNTH02"`),
		"actor_kind then Actor_Kind": swap(`"actor_kind":"AGENT"`, `"actor_kind":"AGENT","Actor_Kind":"HUMAN"`),
		"kid then KID in cnf":        swap(`"kid":"agk_SYNTH01"`, `"kid":"agk_SYNTH01","KID":"agk_SYNTH02"`),
		"Kid alone in cnf":           swap(`"kid":`, `"Kid":`),
		"a Kelvin-sign kid in cnf":   swap(`"kid":`, `"\u212aid":`),
		"CNF alone":                  swap(`"cnf":`, `"CNF":`),
	}
	for name, claims := range tokens {
		if claims == base {
			t.Fatalf("%s: the substitution did not apply", name)
		}
		if p, err := v.VerifyAgent(i.sign(t, agentHeader, claims)); !errors.Is(err, session.ErrInvalid) {
			t.Errorf("%s: accepted with principal %q, key %q (err %v)", name, p.ID, p.KeyID, err)
		}
	}
	if _, err := v.VerifyAgent(i.sign(t, agentHeader, base)); err != nil {
		t.Fatalf("the exact spelling must still verify: %v", err)
	}
}

func jsonInt(n int64) string { b, _ := json.Marshal(n); return string(b) }

// The agent token's lifetime ceiling is below the human ceiling (A1518 (b)), and the verifier refuses to start otherwise; there is no default.
func TestTheAgentVerifierHasNoDefault(t *testing.T) {
	i := newAgentIssuer(t)
	base := session.AgentConfig{Keys: map[string]*ecdsa.PublicKey{agentKid: &i.priv.PublicKey}, Audience: agentAudience, Tenants: []string{agentTenant},
		MaxLifetime: agentLife, Skew: agentSkew, Clock: clock.NewManual(agentNow)}
	bad := map[string]func(c *session.AgentConfig){
		"no keys":                         func(c *session.AgentConfig) { c.Keys = nil },
		"no audience":                     func(c *session.AgentConfig) { c.Audience = "" },
		"no tenants":                      func(c *session.AgentConfig) { c.Tenants = nil },
		"no lifetime":                     func(c *session.AgentConfig) { c.MaxLifetime = 0 },
		"a lifetime of the human ceiling": func(c *session.AgentConfig) { c.MaxLifetime = session.CeilingLifetime },
		"no clock":                        func(c *session.AgentConfig) { c.Clock = nil },
		"a skew not below the lifetime":   func(c *session.AgentConfig) { c.Skew = agentLife },
		"a P-384 key": func(c *session.AgentConfig) {
			k, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
			c.Keys = map[string]*ecdsa.PublicKey{agentKid: &k.PublicKey}
		},
	}
	for name, change := range bad {
		c := base
		change(&c)
		if _, err := session.NewAgentVerifier(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A1490: the agent role is mounted only on the agent routes. A human route's session check refuses an agent token, and an agent route's refuses a human
// token; neither principal is found in the other's context.
func TestTheAgentRoleNeverReachesAHumanRoute(t *testing.T) {
	i := newAgentIssuer(t)
	agentTok := i.sign(t, agentHeader, agentClaims(nil))
	human, err := session.NewVerifier(session.Config{Keys: map[string]*ecdsa.PublicKey{agentKid: &i.priv.PublicKey}, Audience: agentAudience,
		Tenants: []string{agentTenant}, MaxLifetime: 5 * time.Minute, Skew: agentSkew, Clock: clock.NewManual(agentNow)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := human.Verify(agentTok); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("a human verifier accepted an agent token: %v", err)
	}
	humanTok := i.sign(t, agentHeader, `{"sub":"usr_SYNTH01","aud":"`+agentAudience+`","iss":"`+session.Issuer+`","tenant_id":"`+agentTenant+`","roles":["`+string(session.RoleEndUser)+`"],"iat":`+jsonInt(agentNow.Unix())+`,"exp":`+jsonInt(agentNow.Add(3*time.Minute).Unix())+`}`)
	if _, err := human.Verify(humanTok); err != nil {
		t.Fatalf("the human token itself is good: %v", err)
	}
	if _, err := agentVerifier(t, i).VerifyAgent(humanTok); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("an agent verifier accepted a human token: %v", err)
	}

	var sawAgent, sawHuman bool
	h := session.AgentMiddleware(agentVerifier(t, i), fixedIDs{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, sawAgent = session.AgentFromContext(r.Context())
		_, sawHuman = session.FromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))
	for name, tc := range map[string]struct {
		tok  string
		code int
	}{"agent token": {agentTok, http.StatusNoContent}, "human token": {humanTok, http.StatusUnauthorized}, "no token": {"", http.StatusUnauthorized}} {
		sawAgent, sawHuman = false, false
		req := httptest.NewRequest(http.MethodGet, "/v1/proposals/prp_SYNTH01", nil)
		if tc.tok != "" {
			req.Header.Set("Authorization", "Bearer "+tc.tok)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.code {
			t.Errorf("%s: status %d, want %d", name, rec.Code, tc.code)
		}
		if tc.code == http.StatusNoContent && (!sawAgent || sawHuman) {
			t.Errorf("%s: agent in context %v, human in context %v", name, sawAgent, sawHuman)
		}
		if rec.Header().Get(session.CorrelationHeader) == "" {
			t.Errorf("%s: no correlation id", name)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Add("Authorization", "Bearer "+agentTok)
	req.Header.Add("Authorization", "Bearer "+agentTok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("two Authorization headers: status %d", rec.Code)
	}
}

type fixedIDs struct{}

func (fixedIDs) ID(prefix string) (string, error) { return prefix + "_SYNTH01", nil }

// The verifier's patterns are common.v3's (generated types do not check patterns).
func TestTheAgentPatternsAreTheContracts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(contractsDir, "schemas", "common.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Defs map[string]struct {
			Pattern string `json:"pattern"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for name, got := range session.AgentPatterns() {
		if want := doc.Defs[name].Pattern; want == "" || got != want {
			t.Errorf("%s: verifier %q, contract %q", name, got, want)
		}
	}
}

// An agent session and a human session of the same principal, key and issue time never share a session reference.
func TestAnAgentSessionReferenceIsNotAHumanOne(t *testing.T) {
	i := newAgentIssuer(t)
	human, err := session.NewVerifier(session.Config{Keys: map[string]*ecdsa.PublicKey{agentKid: &i.priv.PublicKey}, Audience: agentAudience,
		Tenants: []string{agentTenant}, MaxLifetime: 5 * time.Minute, Skew: agentSkew, Clock: clock.NewManual(agentNow)})
	if err != nil {
		t.Fatal(err)
	}
	hp, err := human.Verify(i.sign(t, agentHeader, `{"sub":"usr_SYNTH01","aud":"`+agentAudience+`","iss":"`+session.Issuer+`","tenant_id":"`+agentTenant+`","roles":["`+string(session.RoleEndUser)+`"],"iat":`+jsonInt(agentNow.Unix())+`,"exp":`+jsonInt(agentNow.Add(3*time.Minute).Unix())+`}`))
	if err != nil {
		t.Fatal(err)
	}
	ap, err := agentVerifier(t, i).VerifyAgent(i.sign(t, agentHeader, agentClaims(nil)))
	if err != nil {
		t.Fatal(err)
	}
	other, err := agentVerifier(t, i).VerifyAgent(i.sign(t, agentHeader, agentClaims(map[string]any{"agent_id": "agt_SYNTH02"})))
	if err != nil {
		t.Fatal(err)
	}
	if hp.AuthnRef == ap.AuthnRef || ap.AuthnRef == other.AuthnRef {
		t.Fatalf("references collide: human %s agent %s other agent %s", hp.AuthnRef, ap.AuthnRef, other.AuthnRef)
	}
}
