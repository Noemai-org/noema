package agentauth

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
)

// This file is the public surface of the Mode 1 authorization server (design v3.4 8.3B, 8.3D): discovery, the pushed authorization request and the token endpoint. The browser leg
// (the person signs in through the enterprise's own sign-in and consents) is the person's pages, not here. Every refusal is one body per endpoint, so a caller learns nothing from the
// difference, and the reason goes to the Record through the caller's ports, never to the wire.

const assertionType = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"

// HTTPConfig holds the lifetimes of the endpoints. They are Founder values; zero refuses.
type HTTPConfig struct {
	AssertionMaxLife time.Duration
	Skew             time.Duration
	DPoPWindow       time.Duration
}

// Authority is a Mode 1 authorization server over a Server.
type Authority struct {
	Server *Server
	Issuer string
	Domain string
	Name   string
	Ops    []Operation
	// Channels are the channels the pack offers (Poppy 3.1). No default: with none, discovery is not served.
	Channels []Channel
	// Resolve fetches and checks the agent's metadata document and its key set. The fetch follows no redirect and only public HTTPS addresses (the caller's port).
	Resolve func(ctx context.Context, clientID string) (Client, KeySet, error)
	Replay  *ReplayCache
	Now     func() time.Time
	Cfg     HTTPConfig
	// Issue makes the access token for a grant. It is nil until the Steward commits the signing identity (A2305): with no Issue, the token endpoint issues nothing.
	Issue func(Grant) (token string, ttl time.Duration, err error)
}

// TokenID returns a token's jti. Call it only on a token that has verified.
func TokenID(tok string) string {
	p, ok := parse(tok)
	if !ok {
		return ""
	}
	return str(p.claims, "jti")
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func refuse(w http.ResponseWriter, kind string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": kind})
}

// Handler serves /.well-known/poppy.json, /par and /token.
func (a *Authority) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/poppy.json", a.discovery)
	mux.HandleFunc("/par", a.par)
	mux.HandleFunc("/token", a.token)
	return mux
}

func (a *Authority) discovery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "", http.StatusMethodNotAllowed)
		return
	}
	raw, err := Discovery(a.Issuer, a.Domain, a.Name, a.Ops, a.Channels)
	if err != nil {
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

// client authenticates the calling agent from the form: its metadata and keys, then its signed assertion, used once.
func (a *Authority) client(r *http.Request, now time.Time) (Client, bool) {
	if r.PostForm.Get("client_assertion_type") != assertionType || r.PostForm.Get("client_secret") != "" {
		return Client{}, false
	}
	id := r.PostForm.Get("client_id")
	c, set, err := a.Resolve(r.Context(), id)
	if err != nil {
		return Client{}, false
	}
	tok := r.PostForm.Get("client_assertion")
	if VerifyClientAssertion(tok, set, AssertionOptions{ClientID: c.ID, Issuer: a.Issuer, MaxLife: a.Cfg.AssertionMaxLife, Skew: a.Cfg.Skew}, now) != nil {
		return Client{}, false
	}
	if !a.Replay.First("assertion|"+c.ID+"|"+TokenID(tok), now.Add(a.Cfg.AssertionMaxLife+a.Cfg.Skew), now) {
		return Client{}, false
	}
	return c, true
}

// key verifies the DPoP proof for this endpoint, used once, and returns the key the token is bound to.
func (a *Authority) key(r *http.Request, path string, now time.Time) (string, bool) {
	proof := r.Header.Get("DPoP")
	jkt, err := VerifyDPoP(proof, DPoPRequest{Method: http.MethodPost, URL: a.Issuer + path, Window: a.Cfg.DPoPWindow}, now)
	if err != nil || !a.Replay.First("dpop|"+jkt+"|"+TokenID(proof), now.Add(a.Cfg.DPoPWindow*2), now) {
		return "", false
	}
	return jkt, true
}

func (a *Authority) form(w http.ResponseWriter, r *http.Request, kind string) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "", http.StatusMethodNotAllowed)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if r.ParseForm() != nil || a.Server == nil || a.Replay == nil || a.Resolve == nil || a.Now == nil {
		refuse(w, kind)
		return false
	}
	return true
}

func (a *Authority) offers(scopes []string) bool {
	if len(scopes) == 0 {
		return false
	}
	for _, s := range scopes {
		if !slices.ContainsFunc(a.Ops, func(o Operation) bool { return o.Scope == s }) {
			return false
		}
	}
	return true
}

func (a *Authority) par(w http.ResponseWriter, r *http.Request) {
	if !a.form(w, r, "invalid_client") {
		return
	}
	now := a.Now()
	c, ok := a.client(r, now)
	if !ok {
		refuse(w, "invalid_client")
		return
	}
	jkt, ok := a.key(r, "/par", now)
	scopes := strings.Fields(r.PostForm.Get("scope"))
	if !ok || r.PostForm.Get("response_type") != "code" || !a.offers(scopes) {
		refuse(w, "invalid_client")
		return
	}
	ru, err := a.Server.Push(c, PushedRequest{RedirectURI: r.PostForm.Get("redirect_uri"), Scopes: scopes, State: r.PostForm.Get("state"), CodeChallenge: r.PostForm.Get("code_challenge"),
		CodeChallengeMethod: r.PostForm.Get("code_challenge_method"), KeyThumbprint: jkt}, now)
	if err != nil {
		refuse(w, "invalid_client")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"request_uri": ru, "expires_in": int(a.Server.cfg.RequestLifetime.Seconds())})
}

func (a *Authority) token(w http.ResponseWriter, r *http.Request) {
	if !a.form(w, r, "invalid_grant") {
		return
	}
	now := a.Now()
	c, ok := a.client(r, now)
	if !ok {
		refuse(w, "invalid_grant")
		return
	}
	jkt, okKey := a.key(r, "/token", now)
	if !okKey || r.PostForm.Get("grant_type") != "authorization_code" || a.Issue == nil {
		refuse(w, "invalid_grant")
		return
	}
	g, err := a.Server.Redeem(r.PostForm.Get("code"), Redemption{ClientID: c.ID, RedirectURI: r.PostForm.Get("redirect_uri"), Verifier: r.PostForm.Get("code_verifier"), KeyThumbprint: jkt}, now)
	if err != nil {
		refuse(w, "invalid_grant")
		return
	}
	tok, ttl, err := a.Issue(g)
	if err != nil || tok == "" || ttl <= 0 {
		refuse(w, "invalid_grant")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"access_token": tok, "token_type": "DPoP", "expires_in": int(ttl.Seconds()), "scope": strings.Join(g.Scopes, " ")})
}
