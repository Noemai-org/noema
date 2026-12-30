package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// service.go: the one synthetic login service of the test and bench profiles (A2222, A2029, A2022; REQ-SEC-001, REQ-API-004, REQ-TRU-017 (b) and (d); INV-12, INV-16, INV-17). It is
// what the core's NOEMA_IDP_* settings name and what the console signs in with, and there is never a second one (A2113): the key set both read, the directory answer the core's standing check
// asks, and the authorisation code flow with PKCE the console runs. Every person, key and value it serves is SYNTHETIC and it refuses to be built for any profile but test and bench.
//
// The rules it keeps: one fixed algorithm (ES256) and one key; the redirect address of a sign-in must equal one registered address exactly, character for character; PKCE with S256 only; a code
// and a ticket are spent by their first use, right or wrong; a person who is not active gets no ticket, no code and no token; a nonce is not accepted twice while a token it could bear is alive;
// everything pending is bounded and nothing is evicted to make room; a registry that cannot be read answers nothing; every time is the injected clock's (INV-21).

// Config is everything the service needs. Nothing has a default (AGENT-16).
type Config struct {
	Profile      string // "test" or "bench": no other profile can build the service
	Issuer       string // the one issuer, an absolute address, put in every token
	Kid          string // the key's identifier
	Key          *ecdsa.PrivateKey
	Credential   string // the bearer credential the directory asks for
	ClientID     string // the console's client
	ClientSecret string
	Redirects    []string // the registered redirect addresses, each matched exactly
	GroupsClaim  string   // the name of the claim that carries a person's groups
	Users        func() (Users, error)
	IDTokenTTL   time.Duration // the life of an ID token: positive and at most 15 minutes
	CodeTTL      time.Duration // the life of a ticket and of a code
	MaxPending   int           // the most tickets and codes alive at once
	Clock        clock.Clock
}

const (
	minSecretLen  = 32
	maxState      = 128
	maxNonce      = 128
	challengeLen  = 43
	minVerifier   = 43
	maxVerifier   = 128
	maxTokenBody  = 8 << 10
	maxQueryRunes = 4096
	maxRedirects  = 8
)

var (
	clientIDRe   = regexp.MustCompile(`\A[A-Za-z0-9._-]{1,64}\z`)
	claimNameRe  = regexp.MustCompile(`\A[A-Za-z0-9_.:/-]{1,64}\z`)
	challengeRe  = regexp.MustCompile(`\A[A-Za-z0-9_-]{43}\z`)
	verifierRe   = regexp.MustCompile(`\A[A-Za-z0-9._~-]{43,128}\z`)
	reservedName = map[string]bool{"iss": true, "sub": true, "aud": true, "exp": true, "iat": true, "nonce": true, "auth_time": true, "amr": true, "tenant_id": true, "azp": true, "jti": true}
	errConfig    = errors.New("synthetic-idp: a missing or unusable setting")
)

func configError(why string) error { return fmt.Errorf("%w: %s", errConfig, why) }

type ticket struct {
	redirect, state, nonce, challenge string
	created                           time.Time
}

type code struct {
	redirect, nonce, challenge, tenant, subject string
	authTime, created                           time.Time
}

// Service is the login service. It is safe for concurrent use.
type Service struct {
	cfg  Config
	keys []byte
	// nonceCap bounds the nonces remembered: as many as the pending bound could admit while a token they could bear is alive.
	nonceCap int

	mu      sync.Mutex
	tickets map[string]ticket
	codes   map[string]code
	nonces  map[[32]byte]time.Time // the nonce's SHA-256 and when its memory ends
}

// NewService checks the configuration and builds the service. A missing or unusable setting is an error and no service.
func NewService(c Config) (*Service, error) {
	if c.Profile != "test" && c.Profile != "bench" {
		return nil, configError("the profile is test or bench")
	}
	if u, err := url.Parse(c.Issuer); err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(c.Issuer) > 256 || hasSpaceOrControl(c.Issuer) {
		return nil, configError("the issuer is an absolute address")
	}
	if c.Kid == "" || len(c.Kid) > 64 || hasSpaceOrControl(c.Kid) {
		return nil, configError("a key identifier is required")
	}
	if c.Key == nil || c.Key.Curve != elliptic.P256() {
		return nil, configError("the key is an ECDSA P-256 private key")
	}
	if len(c.Credential) < minSecretLen || len(c.ClientSecret) < minSecretLen || hasSpaceOrControl(c.Credential) || hasSpaceOrControl(c.ClientSecret) {
		return nil, configError("the directory credential and the client secret are each at least 32 characters with no space")
	}
	if !clientIDRe.MatchString(c.ClientID) {
		return nil, configError("a client identifier is required")
	}
	if err := checkRedirects(c.Redirects); err != nil {
		return nil, err
	}
	if !claimNameRe.MatchString(c.GroupsClaim) || reservedName[c.GroupsClaim] {
		return nil, configError("the groups claim is a claim name that is not one of the token's own")
	}
	switch {
	case c.Users == nil:
		return nil, configError("a registry of people is required")
	case c.Clock == nil:
		return nil, configError("a clock is required")
	case c.IDTokenTTL <= 0 || c.IDTokenTTL > session.CeilingLifetime:
		return nil, configError("the ID token life is positive and at most 15 minutes")
	case c.CodeTTL <= 0 || c.CodeTTL > session.CeilingLifetime:
		return nil, configError("the code life is positive and at most 15 minutes")
	case c.MaxPending <= 0 || c.MaxPending > 100000:
		return nil, configError("the bound on pending sign-ins is positive")
	}
	pad := func(b []byte) []byte { return append(make([]byte, 32-len(b)), b...) }
	enc := base64.RawURLEncoding
	keys, err := json.Marshal(map[string]any{"keys": []any{map[string]any{"kty": "EC", "crv": "P-256", "kid": c.Kid, "use": "sig", "alg": "ES256",
		"x": enc.EncodeToString(pad(c.Key.X.Bytes())), "y": enc.EncodeToString(pad(c.Key.Y.Bytes()))}}})
	if err != nil {
		return nil, configError("the key set cannot be written")
	}
	windows := int((c.IDTokenTTL+c.CodeTTL+c.CodeTTL-1)/c.CodeTTL) + 1
	return &Service{cfg: c, keys: keys, nonceCap: c.MaxPending * windows, tickets: map[string]ticket{}, codes: map[string]code{}, nonces: map[[32]byte]time.Time{}}, nil
}

func hasSpaceOrControl(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func checkRedirects(rs []string) error {
	if len(rs) == 0 || len(rs) > maxRedirects {
		return configError("one to eight registered redirect addresses are required")
	}
	seen := map[string]bool{}
	for _, r := range rs {
		u, err := url.Parse(r)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(r, "#") ||
			strings.Contains(r, "*") || hasSpaceOrControl(r) || len(r) > 512 || u.Path == "" {
			return configError("a registered redirect address is an absolute address with a path and no query, fragment, user or wildcard")
		}
		if seen[r] {
			return configError("a registered redirect address is repeated")
		}
		seen[r] = true
	}
	return nil
}

// KeysDocument is the public key set as a JWKS document: one EC P-256 key for ES256, no private member.
func (s *Service) KeysDocument() []byte { return append([]byte(nil), s.keys...) }

func (s *Service) now() time.Time { return s.cfg.Clock.Now() }

// noStore wraps a handler so that no answer of the service is stored by anything on the way.
func noStore(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		h.ServeHTTP(w, r)
	})
}

// DirectoryHandler serves the directory answer the core's standing check asks and the key set.
func (s *Service) DirectoryHandler() http.Handler {
	return noStore(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/jwks.json":
			s.serveKeys(w, r)
		case strings.HasPrefix(r.URL.Path, "/directory/"):
			s.serveDirectory(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
}

// ConsoleHandler serves the authorize and token endpoints of the console's sign-in and the key set.
func (s *Service) ConsoleHandler() http.Handler {
	return noStore(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jwks.json":
			s.serveKeys(w, r)
		case "/authorize":
			s.serveAuthorize(w, r)
		case "/authorize/pick":
			s.servePick(w, r)
		case "/token":
			s.serveToken(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
}

func (s *Service) serveKeys(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(s.keys)
}

func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

// sameSecret compares two secrets in time that does not depend on where they differ or how long they are.
func sameSecret(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}

// serveDirectory answers GET /directory/<subject>?tenant_id=<tenant> with the service credential as a bearer token: 200 and exactly "sub", "tenant_id" and "active". A person not in the registry
// is not active; a tenant not in it, a registry that cannot be read and a question that is not one are refusals, never an "active".
func (s *Service) serveDirectory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || got == "" || !sameSecret(got, s.cfg.Credential) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		jsonError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	sub := strings.TrimPrefix(r.URL.Path, "/directory/")
	q := r.URL.Query()
	tenant := q.Get("tenant_id")
	if !usrID.MatchString(sub) || len(q) != 1 || len(q["tenant_id"]) != 1 || !tenantName.MatchString(tenant) {
		jsonError(w, http.StatusBadRequest, "not a question")
		return
	}
	users, err := s.cfg.Users()
	if err != nil {
		jsonError(w, http.StatusServiceUnavailable, "the registry cannot be read")
		return
	}
	people, known := users.Tenants[tenant]
	if !known {
		jsonError(w, http.StatusNotFound, "unknown tenant")
		return
	}
	out, err := json.Marshal(struct {
		Sub    string `json:"sub"`
		Tenant string `json:"tenant_id"`
		Active bool   `json:"active"`
	}{sub, tenant, people[sub].Active})
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(out)
}

func jsonError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	out, _ := json.Marshal(map[string]string{"error": code})
	_, _ = w.Write(out)
}

func random() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// expired says whether something created at `created` is past its life at `now`: a clock that moved backwards makes it expired, never young.
func expired(created, now time.Time, life time.Duration) bool {
	return now.Before(created) || now.Sub(created) > life
}

// pruneLocked drops what is past its life. The caller holds the lock.
func (s *Service) pruneLocked(now time.Time) {
	for k, t := range s.tickets {
		if expired(t.created, now, s.cfg.CodeTTL) {
			delete(s.tickets, k)
		}
	}
	for k, c := range s.codes {
		if expired(c.created, now, s.cfg.CodeTTL) {
			delete(s.codes, k)
		}
	}
	for k, until := range s.nonces {
		if now.After(until) {
			delete(s.nonces, k)
		}
	}
}

var authorizeParams = map[string]bool{"response_type": true, "client_id": true, "redirect_uri": true, "scope": true, "state": true, "nonce": true, "code_challenge": true, "code_challenge_method": true}

func vchars(s string, max int) bool {
	if s == "" || len(s) > max {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// serveAuthorize is the authorisation endpoint: it checks the request whole, and shows a page of the people who are active. The redirect address is checked first and against the registered
// addresses only; a request that fails any check is answered with an error page and the browser is never sent to the address it named.
func (s *Service) serveAuthorize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if len(r.URL.RawQuery) > maxQueryRunes {
		http.Error(w, "request too large", http.StatusBadRequest)
		return
	}
	q := r.URL.Query()
	for k, v := range q {
		if !authorizeParams[k] || len(v) != 1 {
			http.Error(w, "the authorisation request is not valid", http.StatusBadRequest)
			return
		}
	}
	redirect := q.Get("redirect_uri")
	registered := false
	for _, rr := range s.cfg.Redirects {
		if redirect == rr { // exact, byte for byte: no normalisation, no prefix, no wildcard
			registered = true
		}
	}
	nonce, state := q.Get("nonce"), q.Get("state")
	if !registered || q.Get("response_type") != "code" || q.Get("client_id") != s.cfg.ClientID || q.Get("scope") != "openid" || !vchars(state, maxState) || !vchars(nonce, maxNonce) ||
		!challengeRe.MatchString(q.Get("code_challenge")) || q.Get("code_challenge_method") != "S256" {
		http.Error(w, "the authorisation request is not valid", http.StatusBadRequest)
		return
	}
	users, err := s.cfg.Users()
	if err != nil {
		http.Error(w, "the registry cannot be read", http.StatusServiceUnavailable)
		return
	}
	id, err := random()
	if err != nil {
		http.Error(w, "no randomness", http.StatusServiceUnavailable)
		return
	}
	now := s.now()
	key := sha256.Sum256([]byte(nonce))
	s.mu.Lock()
	s.pruneLocked(now)
	if _, replay := s.nonces[key]; replay {
		s.mu.Unlock()
		http.Error(w, "the nonce has been used", http.StatusBadRequest)
		return
	}
	if len(s.tickets)+len(s.codes) >= s.cfg.MaxPending || len(s.nonces) >= s.nonceCap {
		s.mu.Unlock()
		http.Error(w, "too many sign-ins are pending", http.StatusServiceUnavailable)
		return
	}
	s.nonces[key] = now.Add(s.cfg.IDTokenTTL + s.cfg.CodeTTL)
	s.tickets[id] = ticket{redirect: redirect, state: state, nonce: nonce, challenge: q.Get("code_challenge"), created: now}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(pickerPage(id, users)))
}

type listed struct{ tenant, sub, name string }

func pickerPage(ticketID string, users Users) string {
	var people []listed
	for tenant, ps := range users.Tenants {
		for sub, p := range ps {
			if p.Active {
				people = append(people, listed{tenant, sub, p.Name})
			}
		}
	}
	sort.Slice(people, func(i, j int) bool {
		if people[i].tenant != people[j].tenant {
			return people[i].tenant < people[j].tenant
		}
		return people[i].name < people[j].name
	})
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Synthetic identity provider</title></head><body><main><h1>Synthetic identity provider</h1>` +
		`<p>SYNTHETIC. This is a test and bench sign-in. Pick a synthetic person.</p><ul>`)
	for _, p := range people {
		fmt.Fprintf(&b, `<li><a href="/authorize/pick?ticket=%s&amp;who=%s">%s (%s)</a></li>`, url.QueryEscape(ticketID), url.QueryEscape(p.tenant+"/"+p.sub), html.EscapeString(p.name), html.EscapeString(p.tenant))
	}
	b.WriteString(`</ul></main></body></html>`)
	return b.String()
}

// servePick is the person's choice: the ticket is spent whatever follows; a person who is not active, a ticket that is unknown or old and a person who is not in the registry get an error and no code.
func (s *Service) servePick(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	q := r.URL.Query()
	if len(q) != 2 || len(q["ticket"]) != 1 || len(q["who"]) != 1 {
		http.Error(w, "not a sign-in", http.StatusBadRequest)
		return
	}
	now := s.now()
	s.mu.Lock()
	t, ok := s.tickets[q.Get("ticket")]
	delete(s.tickets, q.Get("ticket"))
	s.mu.Unlock()
	if !ok || expired(t.created, now, s.cfg.CodeTTL) {
		http.Error(w, "the sign-in is unknown or has expired", http.StatusBadRequest)
		return
	}
	tenant, sub, found := strings.Cut(q.Get("who"), "/")
	if !found || strings.Contains(sub, "/") {
		http.Error(w, "not a person", http.StatusBadRequest)
		return
	}
	users, err := s.cfg.Users()
	if err != nil {
		http.Error(w, "the registry cannot be read", http.StatusServiceUnavailable)
		return
	}
	if p, ok := users.Tenants[tenant][sub]; !ok || !p.Active {
		http.Error(w, "that person cannot sign in", http.StatusBadRequest)
		return
	}
	id, err := random()
	if err != nil {
		http.Error(w, "no randomness", http.StatusServiceUnavailable)
		return
	}
	s.mu.Lock()
	s.codes[id] = code{redirect: t.redirect, nonce: t.nonce, challenge: t.challenge, tenant: tenant, subject: sub, authTime: now, created: now}
	s.mu.Unlock()
	u, err := url.Parse(t.redirect)
	if err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	v := url.Values{"code": {id}, "state": {t.state}}
	u.RawQuery = v.Encode()
	w.Header().Set("Location", u.String())
	w.WriteHeader(http.StatusFound)
}

// clientAuth reads the client's id and secret from the Basic header, each form-decoded as RFC 6749 asks and as the console encodes them, and compares both without leaking where they differ.
func (s *Service) clientAuth(r *http.Request) bool {
	id, secret, ok := r.BasicAuth()
	if !ok {
		return false
	}
	id, err1 := url.QueryUnescape(id)
	secret, err2 := url.QueryUnescape(secret)
	okID, okSecret := sameSecret(id, s.cfg.ClientID), sameSecret(secret, s.cfg.ClientSecret)
	return err1 == nil && err2 == nil && okID && okSecret
}

// serveToken is the token endpoint. The client proves itself before any code is looked at, so a caller that is refused spends nothing. The code is spent by the first call that names it, right or
// wrong; the redirect address must be the one the code was given for and the verifier must hash to the challenge; the person must still be active.
func (s *Service) serveToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !s.clientAuth(r) {
		w.Header().Set("WWW-Authenticate", `Basic realm="synthetic"`)
		jsonError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxTokenBody)
	if mt, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); strings.TrimSpace(mt) != "application/x-www-form-urlencoded" {
		jsonError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if err := r.ParseForm(); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	form := r.PostForm
	for _, k := range []string{"grant_type", "code", "redirect_uri", "code_verifier"} {
		if len(form[k]) != 1 {
			jsonError(w, http.StatusBadRequest, "invalid_request")
			return
		}
	}
	if form.Get("grant_type") != "authorization_code" {
		jsonError(w, http.StatusBadRequest, "unsupported_grant_type")
		return
	}
	now := s.now()
	s.mu.Lock()
	c, ok := s.codes[form.Get("code")]
	delete(s.codes, form.Get("code")) // spent by its first use, right or wrong
	s.mu.Unlock()
	sum := sha256.Sum256([]byte(form.Get("code_verifier")))
	pkceOK := sameSecret(base64.RawURLEncoding.EncodeToString(sum[:]), c.challenge)
	if !ok || expired(c.created, now, s.cfg.CodeTTL) || form.Get("redirect_uri") != c.redirect || !verifierRe.MatchString(form.Get("code_verifier")) || !pkceOK {
		jsonError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	users, err := s.cfg.Users()
	if err != nil {
		jsonError(w, http.StatusServiceUnavailable, "temporarily_unavailable")
		return
	}
	p, ok := users.Tenants[c.tenant][c.subject]
	if !ok || !p.Active {
		jsonError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	claims := map[string]any{"iss": s.cfg.Issuer, "sub": c.subject, "aud": s.cfg.ClientID, "iat": now.Unix(), "exp": now.Add(s.cfg.IDTokenTTL).Unix(), "auth_time": c.authTime.Unix(),
		"nonce": c.nonce, "tenant_id": c.tenant, s.cfg.GroupsClaim: p.Groups, "amr": p.AMR}
	id, err := signJWT(s.cfg.Key, s.cfg.Kid, claims)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	out, err := json.Marshal(map[string]any{"access_token": "synthetic-not-a-credential", "token_type": "Bearer", "expires_in": int(s.cfg.IDTokenTTL / time.Second), "id_token": id})
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(out)
}
