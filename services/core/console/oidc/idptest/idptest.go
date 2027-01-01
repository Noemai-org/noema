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
	// Permissions are the permissions the provider signs into the operator token it gives this person for an action (the names trust/operator checks: mode.change, brake.clear, handoff.open).
	Permissions []string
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
	// CoreAudience is the audience of the session token the provider signs for the core's edge at an approver's step-up; "noema-core-synthetic" when empty.
	CoreAudience string
}

// Provider is a running SYNTHETIC provider.
type Provider struct {
	Server       *httptest.Server
	ClientID     string
	ClientSecret string
	Alg          string
	Kid          string
	// ApproverKid is the key id of the key that signs the approver tokens (a key of its own, ES256, whatever the ID tokens use); ApproverPublic is its public half.
	ApproverKid string
	// SessionKid is the key id of the key that signs the session tokens for the core's edge (a key of its own, ES256).
	SessionKid string
	// OperatorKid is the key id of the key that signs the operator tokens (a key of its own, ES256); OperatorPublic is its public half, which the ops process's operator.Verifier is given.
	OperatorKid string

	opts     Options
	ec       *ecdsa.PrivateKey
	rsaKey   *rsa.PrivateKey
	approver *ecdsa.PrivateKey
	sessKey  *ecdsa.PrivateKey
	operator *ecdsa.PrivateKey

	mu         sync.Mutex
	people     map[string]Person
	tickets    map[string]authRequest
	codes      map[string]authRequest
	tokens     int
	mutate     func(claims map[string]any)
	mutateAp   func(claims map[string]any)
	mutateSs   func(claims map[string]any)
	noSess     bool
	withhold   bool
	withholdOp bool
	mutateOp   func(claims map[string]any)
	always     bool
	failNext   int
	huge       bool
	session    string // the person the provider holds a login for (the last one picked): what `prompt=none` answers from
	stale      bool   // the provider ignores `prompt=login` and `max_age=0` and keeps the person's old login time (a provider that does not re-authenticate)
}

type authRequest struct {
	redirect, state, nonce, challenge, client, subject string
	fresh                                              bool // prompt=login or max_age=0: the person logs in again, so the signed auth_time is now
	// packet, binding and decision are what an approval's step-up request told the provider the approver was shown (A2305); all three empty for any other sign-in.
	packet, binding, decision string
	// actionHash is what the console said the person is signing in for: the provider signs an operator token for exactly that hash (EXE-12, A2165); empty for an ordinary sign-in and for an approval.
	actionHash string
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
		o.Lifetime = 5 * time.Minute
	}
	if o.CoreAudience == "" {
		o.CoreAudience = "noema-core-synthetic"
	}
	if o.Now == nil {
		o.Now = clock.System{}.Now
	}
	p := &Provider{ClientID: o.ClientID, ClientSecret: ClientSecretValue, Alg: o.Alg, Kid: "synthetic-key-1", ApproverKid: "synthetic-approver-1", SessionKid: "synthetic-session-1", OperatorKid: "synthetic-operator-1", opts: o, people: map[string]Person{}, tickets: map[string]authRequest{}, codes: map[string]authRequest{}}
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
	if p.approver, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
		panic(err)
	}
	if p.sessKey, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
		panic(err)
	}
	if p.operator, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/authorize", p.authorize)
	mux.HandleFunc("/authorize/pick", p.pick)
	mux.HandleFunc("/token", p.token)
	p.Server = httptest.NewTLSServer(mux)
	return p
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

// ApprovalAudience is the audience of the approver token: the audience Trust's verifier requires. It is written here, not imported, because the console never links Trust.
const ApprovalAudience = "approver"

// ApproverPublic is the public key of the approver tokens: what the core's verifier is given (a deployment mounts the provider's published key).
func (p *Provider) ApproverPublic() *ecdsa.PublicKey { return &p.approver.PublicKey }

// SessionIssuer is the issuer of the session token: the one issuer the core's edge accepts (edge/session.Issuer). It is written here, not imported, because the console never links the edge.
const SessionIssuer = "noema-poc-idp"

// SessionRole is the one role of the session token: the approver's.
const SessionRole = "approver"

// CoreAudience is the audience the core's edge requires of the session token.
func (p *Provider) CoreAudience() string { return p.opts.CoreAudience }

// SessionPublic is the public key of the session tokens: what the core's edge is given as its identity key, in the SYNTHETIC bench only. Production trust stays separate: this provider, its keys and
// its tokens are the bench's, and the core is unchanged.
func (p *Provider) SessionPublic() *ecdsa.PublicKey { return &p.sessKey.PublicKey }

// MutateSession sets a function that edits the claims of each session token before it is signed (nil clears it): how a test makes a wrong audience, role, tenant, issuer or time.
func (p *Provider) MutateSession(f func(claims map[string]any)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mutateSs = f
}

// WithholdSessionToken makes the token endpoint leave the session token out of its answer: a provider that does not sign one.
func (p *Provider) WithholdSessionToken(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.noSess = on
}

// MutateApproval sets a function that edits the claims of each approver token before it is signed (nil clears it): how a test makes a token for another packet, tenant, person, audience or time.
func (p *Provider) MutateApproval(f func(claims map[string]any)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mutateAp = f
}

// WithholdApprovalToken makes the token endpoint leave the approver token out of its answer: a provider that does not honour the step-up request.
func (p *Provider) WithholdApprovalToken(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.withhold = on
}

// AlwaysMintApprovalToken makes the token endpoint give an approver token for every sign-in, even one that asked for none: a provider that gives more than was asked.
func (p *Provider) AlwaysMintApprovalToken(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.always = on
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

// SetSession makes the login the provider holds that of a named person, as if that person had just picked their name: what a second browser of a spec needs, because the provider holds one login at a
// time. A name the provider does not know leaves the login as it was and reports false.
func (p *Provider) SetSession(name string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.people[name]; !ok {
		return false
	}
	p.session = name
	return true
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
		k = map[string]any{"kty": "RSA", "kid": p.Kid, "use": "sig", "alg": "RS256", "n": b64(p.rsaKey.N.Bytes()), "e": b64([]byte{byte(e >> 16), byte(e >> 8), byte(e)})} // #nosec G115 -- the three bytes of the RSA public exponent are taken on purpose (a test identity provider; e fits 24 bits)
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

// HighS returns the same token with its ES256 signature in the other spelling: s replaced by N-s. Both spellings verify under ECDSA; some providers issue either. The token's claims, and so its ID,
// are untouched. It panics for a provider that is not ES256.
func (p *Provider) HighS(token string) string {
	parts := strings.Split(token, ".")
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		panic("idptest: not an ES256 token")
	}
	n := elliptic.P256().Params().N // the order of the curve of every ES256 key of this provider
	s := new(big.Int).SetBytes(sig[32:])
	flipped := new(big.Int).Sub(n, s)
	copy(sig[32:], flipped.FillBytes(make([]byte, 32)))
	return parts[0] + "." + parts[1] + "." + b64(sig)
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
	ticket := rnd()
	req := authRequest{redirect: q.Get("redirect_uri"), state: q.Get("state"), nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), client: q.Get("client_id"),
		fresh:  q.Get("prompt") == "login" || (q.Has("max_age") && q.Get("max_age") == "0"),
		packet: q.Get("packet_hash"), binding: q.Get("binding_hash"), decision: q.Get("decision_id"), actionHash: q.Get("action_hash")}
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
	var approvalToken, sessionToken, operatorToken string
	if req.actionHash != "" && !p.withholdOp {
		operatorToken = p.operatorToken(person, req.actionHash)
	}
	if (req.packet != "" || p.always) && !p.withhold {
		approvalToken = p.approverToken(person, req)
		if !p.noSess {
			sessionToken = p.sessionToken(person)
		}
	}
	p.tokens++
	p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if huge {
		_, _ = w.Write([]byte(`{"id_token":"` + strings.Repeat("A", 1<<20) + `"}`))
		return
	}
	body := map[string]any{"access_token": "synthetic-access-token", "token_type": "Bearer", "expires_in": 600, "id_token": p.Sign(claims)}
	if operatorToken != "" {
		body["operator_token"] = operatorToken
	}
	if approvalToken != "" {
		body["approval_token"] = approvalToken
	}
	if sessionToken != "" {
		body["session_token"] = sessionToken
	}
	out, _ := json.Marshal(body)
	_, _ = w.Write(out)
}

// approverToken signs the token the approver's step-up earned: a separate ES256 token for the audience `approver`, whose claims are the person, their tenant, a once-only id, the time of the login
// the provider signed, the factors, and what the step-up request said the person was shown (the hash of the packet, the request's binding hash, the decision). It is signed with a key the ID tokens do
// not use. The caller holds the lock.
func (p *Provider) approverToken(person Person, req authRequest) string {
	now := p.opts.Now()
	c := map[string]any{
		"iss": p.Issuer(), "aud": ApprovalAudience, "sub": person.Subject, "tenant_id": person.Tenant, "jti": "jti_" + rnd(),
		"iat": now.Unix(), "exp": now.Add(p.opts.Lifetime).Unix(), "auth_time": now.Add(-person.AuthAgo).Unix(), "amr": person.AMR,
		"binding_hash": req.binding, "decision_id": req.decision, "packet_hash": req.packet,
	}
	if p.mutateAp != nil {
		p.mutateAp(c)
	}
	return signES256(p.approver, p.ApproverKid, c)
}

// sessionToken signs the token the core's edge takes as the approver's session: ES256 with a header of alg, kid and typ only, the one issuer of the edge, the core's audience, the person and their tenant, the
// one role approver and a lifetime inside the edge's ceiling. It is signed with a key the ID tokens and the approver tokens do not use. The caller holds the lock.
func (p *Provider) sessionToken(person Person) string {
	now := p.opts.Now()
	c := map[string]any{
		"iss": SessionIssuer, "aud": p.opts.CoreAudience, "sub": person.Subject, "tenant_id": person.Tenant, "roles": []string{SessionRole},
		"iat": now.Unix(), "exp": now.Add(p.opts.Lifetime).Unix(),
	}
	if p.mutateSs != nil {
		p.mutateSs(c)
	}
	return signES256(p.sessKey, p.SessionKid, c)
}

// signES256 signs the claims as a compact JWT with the low-S spelling: one token has one spelling.
func signES256(key *ecdsa.PrivateKey, kid string, c map[string]any) string {
	hb, _ := json.Marshal(map[string]any{"alg": "ES256", "kid": kid, "typ": "JWT"})
	cb, _ := json.Marshal(c)
	signing := b64(hb) + "." + b64(cb)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		panic(err)
	}
	if n := key.Curve.Params().N; s.Cmp(new(big.Int).Rsh(n, 1)) > 0 {
		s = new(big.Int).Sub(n, s) // the low-S spelling: one token has one spelling
	}
	sig := append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	return signing + "." + b64(sig)
}

// OperatorPublic is the public half of the key that signs the operator tokens.
func (p *Provider) OperatorPublic() *ecdsa.PublicKey { return &p.operator.PublicKey }

// MutateOperator changes the claims of every operator token before it is signed (a hostile provider); nil restores them.
func (p *Provider) MutateOperator(f func(claims map[string]any)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mutateOp = f
}

// WithholdOperatorToken makes the provider give no operator token (a provider that cannot sign one).
func (p *Provider) WithholdOperatorToken(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.withholdOp = on
}

// OperatorTokenFor signs an operator token for a person and an action hash directly, the way a sign-in at the provider would give it: for a test that calls the ops process without the console.
func (p *Provider) OperatorTokenFor(person Person, actionHash string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.operatorToken(person, actionHash)
}

// operatorToken signs the token trust/operator.Verifier reads (audience `operator`): the person, their tenant, a once-only id, the time of the login the provider signed, the factors, the permissions and the
// hash of the action the sign-in was for, with a key the ID tokens do not use. The caller holds the lock. SYNTHETIC: no real provider is involved.
func (p *Provider) operatorToken(person Person, actionHash string) string {
	now := p.opts.Now()
	c := map[string]any{
		"iss": p.Issuer(), "aud": "operator", "sub": person.Subject, "tenant_id": person.Tenant, "jti": "jti_" + rnd(),
		"iat": now.Unix(), "exp": now.Add(p.opts.Lifetime).Unix(), "auth_time": now.Add(-person.AuthAgo).Unix(), "amr": person.AMR,
		"permissions": person.Permissions, "action_hash": actionHash,
	}
	if p.mutateOp != nil {
		p.mutateOp(c)
	}
	return signES256(p.operator, p.OperatorKid, c)
}
