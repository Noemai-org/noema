// Package idptest is the bench identity provider of the OIDC adapter's tests (TRU-RELEASE-2b, A2029; SYNTHETIC, AGENT-25): an in-process HTTP server that serves a key set and a directory answer for a
// person, mints tokens of every kind the adapter must accept or refuse, and can be told to fail, to be slow, to lie or to change its mind. It is a real server on a loopback port, not a mock library: the
// adapter talks to it over HTTP exactly as it would to a provider. Every key it makes is made per Provider and never stored (no secret in the repository). It is a test helper and nothing in production
// imports it.
package idptest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Token is what one minted token says. Zero values mean "the ordinary valid token": the time, the issuer and the audience of the Provider.
type Token struct {
	Subject   string
	Tenant    string
	Groups    []string
	IssuedAt  time.Time
	ExpiresAt time.Time
	Issuer    string // empty: the Provider's
	Audience  any    // nil: the Provider's, as a string; a []string is an array
	Kid       string // empty: the Provider's first key
	Alg       string // empty: the Provider's algorithm; "none", "HS256" and "RS256" on an ES256 provider make the key-confusion tokens
	Extra     map[string]any
	Header    map[string]any // members added to the header (jwk, jku, crit ...)
}

// Fault is what the directory does instead of answering.
type Fault int

// The faults. FaultNone answers.
const (
	FaultNone           Fault = iota
	FaultStatus500            // 500
	FaultStatus403            // 403
	FaultRedirect             // 302 to somewhere else
	FaultHang                 // never answers (until the request is cancelled)
	FaultJunk                 // 200 with a body that is not JSON
	FaultNoActive             // 200 with no "active"
	FaultActiveAString        // 200 with "active": "true"
	FaultWrongSubject         // 200 for another subject than asked
	FaultWrongTenant          // 200 for another tenant than asked
	FaultHuge                 // 200 with a body far over any sane size
	FaultHTML                 // 200 with a content type that is not JSON
	FaultRedirectToOpen       // 302 to a path of this server that answers 200 and "active": true for anyone
)

// Provider is the bench provider.
type Provider struct {
	Server   *httptest.Server
	Issuer   string
	Audience string
	Alg      string
	Kid      string

	ec  *ecdsa.PrivateKey
	rsa *rsa.PrivateKey

	mu        sync.Mutex
	active    map[string]bool // by "tenant/subject"
	fault     Fault
	calls     int
	asked     []string // "tenant/subject" of each directory question
	creds     []string // the Authorization header of each directory question
	delay     time.Duration
	gate      chan struct{}
	extraKeys []map[string]any
}

// New starts a provider for alg (ES256 or RS256). The server is closed with the test.
func New(t testing.TB, alg string) *Provider {
	t.Helper()
	p := &Provider{Issuer: "https://idp.synthetic.invalid/realm", Audience: "noema-core-synthetic", Alg: alg, Kid: "k1", active: map[string]bool{}}
	var err error
	switch alg {
	case "ES256":
		p.ec, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case "RS256":
		p.rsa, err = rsa.GenerateKey(rand.Reader, 2048)
	default:
		t.Fatalf("idptest: no algorithm %q", alg)
	}
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/jwks", p.serveKeys)
	mux.HandleFunc("/directory/", p.serveDirectory)
	mux.HandleFunc("/open/", p.serveOpen)
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Server.Close)
	return p
}

// DirectoryURL is the base URL of the directory the adapter asks.
func (p *Provider) DirectoryURL() string { return p.Server.URL + "/directory" }

// KeysURL is where the key set is served.
func (p *Provider) KeysURL() string { return p.Server.URL + "/jwks" }

// SetActive says whether a person is in force at the provider.
func (p *Provider) SetActive(tenant, subject string, active bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.active[tenant+"/"+subject] = active
}

// SetFault makes the directory fail from now on.
func (p *Provider) SetFault(f Fault) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fault = f
}

// Hold makes the directory wait on the returned release function before it answers (a slow provider); the answer is released by calling it.
func (p *Provider) Hold() (release func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	g := make(chan struct{})
	p.gate = g
	var once sync.Once
	return func() { once.Do(func() { close(g) }) }
}

// Questions are the directory questions asked so far, as "tenant/subject".
func (p *Provider) Questions() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.asked...)
}

// Credentials are the Authorization headers of the questions asked so far.
func (p *Provider) Credentials() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.creds...)
}

// AddUnusableKey adds a key to the served set that the adapter must refuse to load (a key of the other kind, a private member ...). kind names the defect.
func (p *Provider) AddUnusableKey(kind string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch kind {
	case "private_member":
		k := p.publicJWK()
		k["kid"] = "bad"
		k["d"] = "AAAA"
		p.extraKeys = append(p.extraKeys, k)
	case "other_kind":
		other := map[string]any{"kty": "oct", "kid": "bad", "k": "AAAA"}
		p.extraKeys = append(p.extraKeys, other)
	case "no_kid":
		k := p.publicJWK()
		delete(k, "kid")
		p.extraKeys = append(p.extraKeys, k)
	case "duplicate_kid":
		p.extraKeys = append(p.extraKeys, p.publicJWK())
	}
}

func (p *Provider) publicJWK() map[string]any {
	if p.ec != nil {
		return map[string]any{"kty": "EC", "crv": "P-256", "kid": p.Kid, "use": "sig", "alg": "ES256", "x": b64(pad32(p.ec.X)), "y": b64(pad32(p.ec.Y))}
	}
	return map[string]any{"kty": "RSA", "kid": p.Kid, "use": "sig", "alg": "RS256", "n": b64(p.rsa.N.Bytes()), "e": b64(big.NewInt(int64(p.rsa.E)).Bytes())}
}

// Keys is the key set document as served.
func (p *Provider) Keys() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	keys := append([]map[string]any{p.publicJWK()}, p.extraKeys...)
	raw, _ := json.Marshal(map[string]any{"keys": keys})
	return raw
}

func (p *Provider) serveKeys(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(p.Keys())
}

func (p *Provider) serveDirectory(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	sub := strings.TrimPrefix(r.URL.Path, "/directory/")
	tenant := r.URL.Query().Get("tenant_id")
	p.calls++
	p.asked = append(p.asked, tenant+"/"+sub)
	p.creds = append(p.creds, r.Header.Get("Authorization"))
	f, active, gate := p.fault, p.active[tenant+"/"+sub], p.gate
	p.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-r.Context().Done():
			return
		}
	}
	reply := func(code int, ctype, body string) {
		w.Header().Set("Content-Type", ctype)
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
	switch f {
	case FaultStatus500:
		reply(500, "application/json", `{"error":"boom"}`)
	case FaultStatus403:
		reply(403, "application/json", `{"error":"forbidden"}`)
	case FaultRedirect:
		http.Redirect(w, r, "https://elsewhere.invalid/x", http.StatusFound)
	case FaultRedirectToOpen:
		http.Redirect(w, r, "/open/"+sub+"?tenant_id="+tenant, http.StatusFound)
	case FaultHang:
		<-r.Context().Done()
	case FaultJunk:
		reply(200, "application/json", `{not json`)
	case FaultNoActive:
		reply(200, "application/json", fmt.Sprintf(`{"sub":%q,"tenant_id":%q}`, sub, tenant))
	case FaultActiveAString:
		reply(200, "application/json", fmt.Sprintf(`{"sub":%q,"tenant_id":%q,"active":"true"}`, sub, tenant))
	case FaultWrongSubject:
		reply(200, "application/json", fmt.Sprintf(`{"sub":%q,"tenant_id":%q,"active":true}`, sub+"x", tenant))
	case FaultWrongTenant:
		reply(200, "application/json", fmt.Sprintf(`{"sub":%q,"tenant_id":%q,"active":true}`, sub, tenant+"x"))
	case FaultHuge:
		reply(200, "application/json", `{"sub":"`+strings.Repeat("a", 1<<20)+`"}`)
	case FaultHTML:
		reply(200, "text/html", fmt.Sprintf(`{"sub":%q,"tenant_id":%q,"active":true}`, sub, tenant))
	default:
		reply(200, "application/json", fmt.Sprintf(`{"sub":%q,"tenant_id":%q,"active":%t}`, sub, tenant, active))
	}
}

// Mint signs a token as t says. A zero IssuedAt and ExpiresAt are not supplied: the caller sets both.
func (p *Provider) Mint(t Token) string {
	iss, aud, kid, alg := t.Issuer, t.Audience, t.Kid, t.Alg
	if iss == "" {
		iss = p.Issuer
	}
	if aud == nil {
		aud = p.Audience
	}
	if kid == "" {
		kid = p.Kid
	}
	if alg == "" {
		alg = p.Alg
	}
	claims := map[string]any{"iss": iss, "aud": aud, "sub": t.Subject, "tenant_id": t.Tenant, "groups": t.Groups, "iat": t.IssuedAt.Unix(), "exp": t.ExpiresAt.Unix()}
	for k, v := range t.Extra {
		if v == nil {
			delete(claims, k)
			continue
		}
		claims[k] = v
	}
	header := map[string]any{"alg": alg, "kid": kid, "typ": "JWT"}
	for k, v := range t.Header {
		header[k] = v
	}
	hb, _ := json.Marshal(header)
	cb, _ := json.Marshal(claims)
	signing := b64(hb) + "." + b64(cb)
	switch alg {
	case "none":
		return signing + "."
	case "ES256":
		if p.ec == nil {
			return signing + "." + b64(make([]byte, 64))
		}
		sum := sha256.Sum256([]byte(signing))
		r, s, err := ecdsa.Sign(rand.Reader, p.ec, sum[:])
		if err != nil {
			panic(err)
		}
		sig := make([]byte, 64)
		r.FillBytes(sig[:32])
		s.FillBytes(sig[32:])
		return signing + "." + b64(sig)
	case "RS256":
		if p.rsa == nil {
			return signing + "." + b64(make([]byte, 256))
		}
		sum := sha256.Sum256([]byte(signing))
		sig, err := rsa.SignPKCS1v15(rand.Reader, p.rsa, crypto.SHA256, sum[:])
		if err != nil {
			panic(err)
		}
		return signing + "." + b64(sig)
	}
	return signing + "." + b64([]byte("not a signature of this provider"))
}

// Forge signs the token with a key the provider never published.
func (p *Provider) Forge(t Token) string {
	other := &Provider{Issuer: p.Issuer, Audience: p.Audience, Alg: p.Alg, Kid: p.Kid}
	if p.ec != nil {
		other.ec, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	} else {
		other.rsa, _ = rsa.GenerateKey(rand.Reader, 2048)
	}
	return other.Mint(t)
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func pad32(n *big.Int) []byte {
	out := make([]byte, 32)
	n.FillBytes(out)
	return out
}

// serveOpen answers "active" for anyone: where FaultRedirectToOpen sends a client that follows redirects.
func (p *Provider) serveOpen(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"sub":%q,"tenant_id":%q,"active":true}`, strings.TrimPrefix(r.URL.Path, "/open/"), r.URL.Query().Get("tenant_id"))
}
