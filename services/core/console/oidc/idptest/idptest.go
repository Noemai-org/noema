// Package idptest is a SYNTHETIC OpenID Connect provider for tests and the browser stack of the console (UI-08 slice 1; REQ-SEC-001; the bench "uses the synthetic provider", A1905).
// It is a development tool: no production process imports it (the boundary test of cmd/console lists the build's imports and refuses it). It serves an authorisation endpoint with a
// page of synthetic people to pick from, and a token endpoint that checks PKCE and the client's secret, and signs an ID token with ES256 or RS256 as configured. Keys are generated
// when the provider starts and are never written anywhere; the client secret is a fixed SYNTHETIC string. Every person, group and tenant is SYNTHETIC.
package idptest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Person is a SYNTHETIC person the provider can sign in.
type Person struct {
	Subject string
	Groups  []string
	Tenant  string
	// AuthAgo is how long before the token's issue time the person is said to have logged in (the signed auth_time).
	AuthAgo time.Duration
	// AMR is the authentication methods the token names (amr); none when nil.
	AMR []string
	// IgnoresFresh makes the provider keep this person's old login time even when a fresh login is asked for: a person it does not log in again.
	IgnoresFresh bool
}

// Options configure a provider. Alg is ES256 or RS256.
type Options struct {
	Alg         string
	ClientID    string
	GroupsClaim string
	Tenant      string
	Lifetime    time.Duration
	Now         func() time.Time
}

// Provider is a running SYNTHETIC provider.
type Provider struct {
	Server       *httptest.Server
	ClientID     string
	ClientSecret string
	Alg          string
	Kid          string

	opts   Options
	ec     *ecdsa.PrivateKey
	rsaKey *rsa.PrivateKey

	mu       sync.Mutex
	people   map[string]Person
	tickets  map[string]authRequest
	codes    map[string]authRequest
	tokens   int
	mutate   func(claims map[string]any)
	failNext int
	huge     bool
	session  string // the person the provider holds a login for (the last one picked): what `prompt=none` answers from
	stale    bool   // the provider ignores `prompt=login` and `max_age=0` and keeps the person's old login time (a provider that does not re-authenticate)
}

type authRequest struct {
	redirect, state, nonce, challenge, client, subject string
	fresh                                              bool // prompt=login or max_age=0: the person logs in again, so the signed auth_time is now
}

// ClientSecretValue is the SYNTHETIC client secret of every provider.
const ClientSecretValue = "synthetic-client-secret-not-a-real-secret"

// New starts a provider over TLS. The caller closes it.
func New(o Options) *Provider {
	if o.Alg == "" {
		o.Alg = "ES256"
	}
	if o.ClientID == "" {
		o.ClientID = "console-synthetic"
	}
	if o.GroupsClaim == "" {
		o.GroupsClaim = "groups"
	}
	if o.Lifetime == 0 {
		o.Lifetime = 10 * time.Minute
	}
	if o.Now == nil {
		o.Now = clock.System{}.Now
	}
	p := &Provider{sessions: map[string]string{}, ClientID: o.ClientID, ClientSecret: ClientSecretValue, Alg: o.Alg, Kid: "synthetic-key-1", opts: o, people: map[string]Person{}, tickets: map[string]authRequest{}, codes: map[string]authRequest{}}
	var err error
	switch o.Alg {
	case "ES256":
		p.ec, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case "RS256":
		p.rsaKey, err = rsa.GenerateKey(rand.Reader, 2048)
	default:
		panic("idptest: the algorithm is ES256 or RS256")
	}
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/authorize", p.authorize)
	mux.HandleFunc("/authorize/pick", p.pick)
	mux.HandleFunc("/token", p.token)
	p.Server = httptest.NewTLSServer(mux)
	return p
}

// ECPublicKey is the public half of the provider's ES256 key, as the control plane trusts it for the tokens the provider issues for an action; nil for an RS256 provider. The private half never leaves.
func (p *Provider) ECPublicKey() *ecdsa.PublicKey {
	if p.ec == nil {
		return nil
	}
	return &p.ec.PublicKey
}

// Close stops the provider.
func (p *Provider) Close() { p.Server.Close() }

// Issuer, AuthorizeURL and TokenURL are the provider's own addresses.
func (p *Provider) Issuer() string       { return p.Server.URL }
func (p *Provider) AuthorizeURL() string { return p.Server.URL + "/authorize" }
func (p *Provider) TokenURL() string     { return p.Server.URL + "/token" }

// HTTPClient trusts this provider's certificate and nothing else.
func (p *Provider) HTTPClient() *http.Client { return p.Server.Client() }

// AddPerson registers a SYNTHETIC person by a short name that the picker page shows.
func (p *Provider) AddPerson(name string, person Person) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if person.Tenant == "" {
		person.Tenant = p.opts.Tenant
	}
	p.people[name] = person
}

// Person returns a registered SYNTHETIC person by the short name the picker shows.
func (p *Provider) Person(name string) (Person, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	person, ok := p.people[name]
	return person, ok
}

// Mutate sets a function that edits the claims of each ID token before it is signed (nil clears it): how a test makes a wrong issuer, audience, nonce or time.
func (p *Provider) Mutate(f func(claims map[string]any)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mutate = f
}

// IgnoreFreshLogin makes the provider keep a person's old login time even when a fresh login is asked for: a provider that does not re-authenticate. A console that trusted the request instead of
// the signed auth_time would call that login fresh; the owner of the action must not.
func (p *Provider) IgnoreFreshLogin(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stale = on
}

// ForgetSession drops the login the provider holds, so that `prompt=none` answers login_required.
func (p *Provider) ForgetSession() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.session = ""
}

// FailNextTokenCalls makes the next n calls of the token endpoint answer 500.
func (p *Provider) FailNextTokenCalls(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failNext = n
}

// HugeTokenBody makes the token endpoint answer with a body far over any sane limit.
func (p *Provider) HugeTokenBody(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.huge = on
}

// TokenCalls is how many successful exchanges the provider has made.
func (p *Provider) TokenCalls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tokens
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// KeysJSON is the provider's public key set (a JWKS document), the file the console mounts.
func (p *Provider) KeysJSON() []byte {
	var k map[string]any
	if p.ec != nil {
		k = map[string]any{"kty": "EC", "crv": "P-256", "kid": p.Kid, "use": "sig", "alg": "ES256", "x": b64(p.ec.X.FillBytes(make([]byte, 32))), "y": b64(p.ec.Y.FillBytes(make([]byte, 32)))}
	} else {
		e := p.rsaKey.E
		k = map[string]any{"kty": "RSA", "kid": p.Kid, "use": "sig", "alg": "RS256", "n": b64(p.rsaKey.N.Bytes()), "e": b64([]byte{byte(e >> 16), byte(e >> 8), byte(e)})}
	}
	out, _ := json.Marshal(map[string]any{"keys": []any{k}})
	return out
}

// SignRaw signs header.claims with this provider's key under the given algorithm name written in the header; used to make tokens the console must refuse. For ES256 or RS256 the
// signature is a real one; any other name is signed with the provider's key in the shape of its own algorithm (so a header that lies about its algorithm still carries a signature).
func (p *Provider) SignRaw(header, claims map[string]any) string {
	hb, _ := json.Marshal(header)
	cb, _ := json.Marshal(claims)
	signing := b64(hb) + "." + b64(cb)
	sum := sha256.Sum256([]byte(signing))
	var sig []byte
	if p.ec != nil {
		r, s, err := ecdsa.Sign(rand.Reader, p.ec, sum[:])
		if err != nil {
			panic(err)
		}
		// the control plane's operator verifier accepts only the low-S form of a signature (a signature has one spelling); the one value is the same signature to every verifier
		if n := elliptic.P256().Params().N; s.Cmp(new(big.Int).Rsh(n, 1)) > 0 {
			s = new(big.Int).Sub(n, s)
		}
		sig = append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	} else {
		var err error
		sig, err = rsa.SignPKCS1v15(rand.Reader, p.rsaKey, crypto.SHA256, sum[:])
		if err != nil {
			panic(err)
		}
	}
	return signing + "." + b64(sig)
}

// Sign is SignRaw with the provider's own algorithm and key id in the header.
func (p *Provider) Sign(claims map[string]any) string {
	return p.SignRaw(map[string]any{"alg": p.Alg, "kid": p.Kid, "typ": "JWT"}, claims)
}

// Claims is a valid set of claims for a person at the provider's clock, the starting point of a test that changes one.
func (p *Provider) Claims(person Person, nonce string) map[string]any {
	now := p.opts.Now()
	c := map[string]any{
		"iss": p.Issuer(), "sub": person.Subject, "aud": p.ClientID, "exp": now.Add(p.opts.Lifetime).Unix(), "iat": now.Unix(),
		"auth_time": now.Add(-person.AuthAgo).Unix(), "nonce": nonce, "tenant_id": person.Tenant,
	}
	if person.Groups != nil {
		c[p.opts.GroupsClaim] = person.Groups
	}
	if person.AMR != nil {
		c["amr"] = person.AMR
	}
	return c
}

func rnd() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("response_type") != "code" || q.Get("client_id") != p.ClientID || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") == "" || q.Get("nonce") == "" || q.Get("redirect_uri") == "" || !strings.Contains(" "+q.Get("scope")+" ", " openid ") {
		http.Error(w, "synthetic provider: the authorisation request is not valid", http.StatusBadRequest)
		return
	}
	if q.Get("prompt") == "none" {
		p.silent(w, r)
		return
	}
	ticket := rnd()
	req := authRequest{redirect: q.Get("redirect_uri"), state: q.Get("state"), nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), client: q.Get("client_id"),
		fresh: q.Get("prompt") == "login" || (q.Has("max_age") && q.Get("max_age") == "0")}
	if q.Get("prompt") == "none" { // answered from the login the provider holds, with no page, or refused
		p.mu.Lock()
		person, held := p.session, p.session != ""
		if !held {
			p.mu.Unlock()
			p.redirectBack(w, r, req, map[string]string{"error": "login_required"})
			return
		}
		req.subject = person
		code := rnd()
		p.codes[code] = req
		p.mu.Unlock()
		p.redirectBack(w, r, req, map[string]string{"code": code})
		return
	}
	p.mu.Lock()
	p.tickets[ticket] = req
	names := make([]string, 0, len(p.people))
	for n := range p.people {
		names = append(names, n)
	}
	p.mu.Unlock()
	sort.Strings(names)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Synthetic identity provider</title></head><body><main><h1>Synthetic identity provider</h1><p>SYNTHETIC. Pick a synthetic person.</p><ul>`)
	for _, n := range names {
		fmt.Fprintf(&b, `<li><a href="/authorize/pick?ticket=%s&amp;person=%s">%s</a></li>`, ticket, url.QueryEscape(n), html.EscapeString(n))
	}
	b.WriteString(`</ul></main></body></html>`)
	_, _ = w.Write([]byte(b.String()))
}

func (p *Provider) pick(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p.mu.Lock()
	req, ok := p.tickets[q.Get("ticket")]
	delete(p.tickets, q.Get("ticket"))
	_, known := p.people[q.Get("person")]
	if !ok || !known {
		p.mu.Unlock()
		http.Error(w, "synthetic provider: unknown", http.StatusBadRequest)
		return
	}
	req.subject = q.Get("person")
	p.session = req.subject
	code := rnd()
	p.codes[code] = req
	p.mu.Unlock()
	p.redirectBack(w, r, req, map[string]string{"code": code})
}

// redirectBack sends the browser to the client's redirect address with the given members and the client's state.
func (p *Provider) redirectBack(w http.ResponseWriter, r *http.Request, req authRequest, members map[string]string) {
	u, _ := url.Parse(req.redirect)
	v := u.Query()
	for k, val := range members {
		v.Set(k, val)
	}
	v.Set("state", req.state)
	u.RawQuery = v.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

// silent answers a request with prompt=none for the person who signed in last, as a provider with a session does, or with login_required when nobody has.
func (p *Provider) silent(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p.mu.Lock()
	who := ""
	if c, err := r.Cookie(sessionCookie); err == nil {
		who = p.sessions[c.Value]
	}
	_, known := p.people[who]
	var code string
	req := authRequest{redirect: q.Get("redirect_uri"), state: q.Get("state"), nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), client: q.Get("client_id"), details: q.Get("authorization_details"), subject: who}
	if known {
		code = rnd()
		p.codes[code] = req
	}
	p.mu.Unlock()
	u, err := url.Parse(req.redirect)
	if err != nil {
		http.Error(w, "synthetic provider: the redirect is not valid", http.StatusBadRequest)
		return
	}
	v := u.Query()
	v.Set("state", req.state)
	if known {
		v.Set("code", code)
	} else {
		v.Set("error", "login_required")
	}
	u.RawQuery = v.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

// sessionCookie is the provider's own session cookie: a browser that signed in through the picker holds one, and a silent request is answered for the person it names.
const sessionCookie = "synthetic_idp_session"

// SignOut ends every session of the provider: a silent request is then answered with login_required.
func (p *Provider) SignOut() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sessions = map[string]string{}
}

// OmitAccessToken makes the token endpoint answer with no access token; OversizeAccessToken makes it far too large.
func (p *Provider) OmitAccessToken(on bool) { p.mu.Lock(); p.noAccess = on; p.mu.Unlock() }

// OversizeAccessToken makes the access token the token endpoint gives far larger than any token.
func (p *Provider) OversizeAccessToken(on bool) { p.mu.Lock(); p.bigAccess = on; p.mu.Unlock() }

// MutateOperator sets a function that edits the claims of each operator token before it is signed (nil clears it): how a test makes a token for another tenant, action, permission or time.
func (p *Provider) MutateOperator(f func(claims map[string]any)) {
	p.mu.Lock()
	p.mutateOp = f
	p.mu.Unlock()
}

// OperatorTokens is how many operator tokens the provider has issued.
func (p *Provider) OperatorTokens() int { p.mu.Lock(); defer p.mu.Unlock(); return p.operatorFor }

// operatorToken is the token the provider issues for an action: audience `operator`, the person's permissions, and the action hash the console asked it to bind (RFC 9396 authorization_details).
// A provider cannot compute the hash itself, so it passes it through; the control plane that verifies the token checks it against the action. Only an ES256 provider issues one.
func (p *Provider) operatorToken(person Person, details string) (string, bool) {
	var arr []map[string]any
	if p.ec == nil || json.Unmarshal([]byte(details), &arr) != nil || len(arr) != 1 {
		return "", false
	}
	hash, _ := arr[0]["action_hash"].(string)
	now := p.opts.Now()
	claims := map[string]any{"iss": p.Issuer(), "aud": "operator", "sub": person.Subject, "tenant_id": person.Tenant, "jti": "jti_" + rnd(), "iat": now.Unix(), "exp": now.Add(p.opts.Lifetime).Unix(),
		"auth_time": now.Add(-person.AuthAgo).Unix(), "amr": []string{"pwd"}, "permissions": person.Permissions, "action_hash": hash}
	if p.mutateOp != nil {
		p.mutateOp(claims)
	}
	p.operatorFor++
	return p.Sign(claims), true
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	id, secret, ok := r.BasicAuth()
	if !ok || id != p.ClientID || subtle.ConstantTimeCompare([]byte(secret), []byte(p.ClientSecret)) != 1 {
		http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
		return
	}
	_ = r.ParseForm()
	p.mu.Lock()
	if p.failNext > 0 {
		p.failNext--
		p.mu.Unlock()
		http.Error(w, `{"error":"server_error"}`, http.StatusInternalServerError)
		return
	}
	req, found := p.codes[r.PostForm.Get("code")]
	delete(p.codes, r.PostForm.Get("code")) // a code is spent by its first use, right or wrong
	if !found || r.PostForm.Get("grant_type") != "authorization_code" || r.PostForm.Get("redirect_uri") != req.redirect {
		p.mu.Unlock()
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if subtle.ConstantTimeCompare([]byte(b64(sum[:])), []byte(req.challenge)) != 1 {
		p.mu.Unlock()
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	person := p.people[req.subject]
	if req.fresh && !p.stale && !person.IgnoresFresh {
		person.AuthAgo = 0 // the person logged in again just now: the provider signs that time
	}
	claims := p.Claims(person, req.nonce)
	if p.mutate != nil {
		p.mutate(claims)
	}
	huge := p.huge
	p.tokens++
	access := "synthetic-access-token"
	if req.details != "" {
		if t, ok := p.operatorToken(person, req.details); ok {
			access = t
		}
	}
	noAccess, bigAccess := p.noAccess, p.bigAccess
	p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if huge {
		_, _ = w.Write([]byte(`{"id_token":"` + strings.Repeat("A", 1<<20) + `"}`))
		return
	}
	body := map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": 600, "id_token": p.Sign(claims)}
	if noAccess {
		delete(body, "access_token")
	}
	if bigAccess {
		body["access_token"] = strings.Repeat("A", 1<<16)
	}
	out, _ := json.Marshal(body)
	_, _ = w.Write(out)
}
