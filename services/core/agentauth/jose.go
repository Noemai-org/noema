package agentauth

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"strings"
	"sync"
	"time"
)

// This file checks compact JWS tokens with the Go standard library only (no new dependency). It accepts exactly ES256 and PS384, the two algorithms Poppy 1.0 requires, and
// refuses every other algorithm, including none. A token's claims are read only after its signature has verified.

const maxTokenBytes = 16 << 10

// Key is a public key from a JWKS, with its identifier.
type Key struct {
	ID  string
	Pub crypto.PublicKey
}

// KeySet is the published keys of one agent, by key id.
type KeySet map[string]Key

type jwk struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	Kid string `json:"kid"`
	X   string `json:"x"`
	Y   string `json:"y"`
	N   string `json:"n"`
	E   string `json:"e"`
	D   string `json:"d"`
	P   string `json:"p"`
	Q   string `json:"q"`
	K   string `json:"k"`
}

func dec(s string) ([]byte, bool) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	return b, err == nil && len(b) > 0
}

func (j jwk) public() (crypto.PublicKey, bool) {
	if j.D != "" || j.P != "" || j.Q != "" || j.K != "" {
		return nil, false
	}
	switch j.Kty {
	case "EC":
		x, okx := dec(j.X)
		y, oky := dec(j.Y)
		if j.Crv != "P-256" || !okx || !oky || len(x) > 32 || len(y) > 32 {
			return nil, false
		}
		k := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
		if !k.Curve.IsOnCurve(k.X, k.Y) {
			return nil, false
		}
		return k, true
	case "RSA":
		n, okn := dec(j.N)
		e, oke := dec(j.E)
		if !okn || !oke || len(n)*8 < 2048 || len(e) > 4 {
			return nil, false
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, true
	}
	return nil, false
}

// ParseJWKS reads an agent's key set. A private member, an unsupported key type or curve, a key with no id, an off-curve point or an RSA key under 2048 bits refuses the whole set.
func ParseJWKS(raw []byte) (KeySet, error) {
	var doc struct {
		Keys []jwk `json:"keys"`
	}
	if len(raw) > 64<<10 || json.Unmarshal(raw, &doc) != nil || len(doc.Keys) == 0 {
		return nil, ErrRefused
	}
	set := KeySet{}
	for _, j := range doc.Keys {
		pub, ok := j.public()
		if !ok || j.Kid == "" {
			return nil, ErrRefused
		}
		set[j.Kid] = Key{ID: j.Kid, Pub: pub}
	}
	return set, nil
}

// Thumbprint is the RFC 7638 SHA-256 thumbprint of a public JWK, base64url without padding.
func Thumbprint(rawJWK []byte) (string, error) {
	var j jwk
	if json.Unmarshal(rawJWK, &j) != nil {
		return "", ErrRefused
	}
	if _, ok := j.public(); !ok {
		return "", ErrRefused
	}
	var canon string
	switch j.Kty {
	case "EC":
		canon = `{"crv":"` + j.Crv + `","kty":"EC","x":"` + j.X + `","y":"` + j.Y + `"}`
	default:
		canon = `{"e":"` + j.E + `","kty":"RSA","n":"` + j.N + `"}`
	}
	h := sha256.Sum256([]byte(canon))
	return base64.RawURLEncoding.EncodeToString(h[:]), nil
}

type parsed struct {
	header map[string]any
	claims map[string]any
	input  string
	sig    []byte
}

func parse(tok string) (parsed, bool) {
	parts := strings.Split(tok, ".")
	if len(tok) > maxTokenBytes || len(parts) != 3 {
		return parsed{}, false
	}
	var p parsed
	h, ok1 := dec(parts[0])
	c, ok2 := dec(parts[1])
	s, ok3 := dec(parts[2])
	if !ok1 || !ok2 || !ok3 || json.Unmarshal(h, &p.header) != nil || json.Unmarshal(c, &p.claims) != nil {
		return parsed{}, false
	}
	p.input, p.sig = parts[0]+"."+parts[1], s
	return p, true
}

func verifySig(alg string, pub crypto.PublicKey, input string, sig []byte) bool {
	switch alg {
	case "ES256":
		k, ok := pub.(*ecdsa.PublicKey)
		if !ok || len(sig) != 64 {
			return false
		}
		d := sha256.Sum256([]byte(input))
		return ecdsa.Verify(k, d[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:]))
	case "PS384":
		k, ok := pub.(*rsa.PublicKey)
		if !ok {
			return false
		}
		d := sha512.Sum384([]byte(input))
		return rsa.VerifyPSS(k, crypto.SHA384, d[:], sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash}) == nil
	}
	return false
}

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func num(m map[string]any, k string) (time.Time, bool) {
	f, ok := m[k].(float64)
	if !ok || f <= 0 || f > 1e11 {
		return time.Time{}, false
	}
	return time.Unix(int64(f), 0).UTC(), true
}

// verifyWith verifies a token against a key set by the header's kid, allowing only the named algorithms, and returns the parsed token.
func verifyWith(tok string, set KeySet, algs ...string) (parsed, bool) {
	p, ok := parse(tok)
	if !ok {
		return parsed{}, false
	}
	alg := str(p.header, "alg")
	allowed := false
	for _, a := range algs {
		allowed = allowed || a == alg
	}
	k, found := set[str(p.header, "kid")]
	if !allowed || !found || !verifySig(alg, k.Pub, p.input, p.sig) {
		return parsed{}, false
	}
	return p, true
}

// AssertionOptions are what a client assertion is checked against. MaxLife and Skew are configured values; zero refuses.
type AssertionOptions struct {
	ClientID string
	Issuer   string
	MaxLife  time.Duration
	Skew     time.Duration
}

// VerifyClientAssertion checks a private_key_jwt client assertion (RFC 7523; Poppy 1.0 section 4.1): signed by a published key, iss and sub the client, aud exactly the issuer as one
// string, a jti, an expiry in the future and no further than MaxLife.
func VerifyClientAssertion(tok string, set KeySet, o AssertionOptions, now time.Time) error {
	if o.MaxLife <= 0 || o.Skew <= 0 {
		return ErrNotConfigured
	}
	p, ok := verifyWith(tok, set, "ES256", "PS384")
	if !ok {
		return ErrRefused
	}
	exp, okExp := num(p.claims, "exp")
	iat, okIat := num(p.claims, "iat")
	if str(p.claims, "iss") != o.ClientID || str(p.claims, "sub") != o.ClientID || str(p.claims, "aud") != o.Issuer || str(p.claims, "jti") == "" ||
		!okExp || !okIat || !now.Before(exp.Add(o.Skew)) || exp.Sub(now) > o.MaxLife || iat.After(now.Add(o.Skew)) {
		return ErrRefused
	}
	return nil
}

// SessionRequest is the request a Session JWT is checked against.
type SessionRequest struct {
	ClientID    string
	Company     string
	Method      string
	URL         string
	Window      time.Duration
	AccessToken string
}

// Session is what a verified Session JWT says. It grants no access by itself.
type Session struct {
	Agent        string
	UserID       string
	SessionID    string
	JTI          string
	DelegatedKey string
	ExpiresAt    time.Time
}

func jwkThumb(v any) (string, bool) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", false
	}
	t, err := Thumbprint(raw)
	return t, err == nil
}

// VerifySession checks a Poppy-Session JWT (Poppy 1.0 sections 5.2 and 5.3): the delegation from a published key first, then the Session JWT's own signature with the delegated
// key, then the claims against the request. A Session JWT signed directly by a published key, or with no delegation, is refused.
func VerifySession(tok string, published KeySet, r SessionRequest, now time.Time) (Session, error) {
	if r.Window <= 0 {
		return Session{}, ErrNotConfigured
	}
	s, ok := parse(tok)
	if !ok || str(s.header, "typ") != "poppy-session+jwt" || str(s.header, "alg") != "ES256" {
		return Session{}, ErrRefused
	}
	d, ok := verifyWith(str(s.header, "poppy_dlg"), published, "ES256", "PS384")
	if !ok || str(d.header, "typ") != "poppy-delegation+jwt" || str(d.claims, "iss") != r.ClientID {
		return Session{}, ErrRefused
	}
	dIat, okI := num(d.claims, "iat")
	dExp, okE := num(d.claims, "exp")
	if !okI || !okE || !now.Before(dExp) || dExp.Sub(dIat) > 24*time.Hour || str(d.claims, "jti") == "" {
		return Session{}, ErrRefused
	}
	cnf, _ := d.claims["cnf"].(map[string]any)
	key, _ := cnf["jwk"].(map[string]any)
	var j jwk
	raw, _ := json.Marshal(key)
	if json.Unmarshal(raw, &j) != nil || j.Kty != "EC" {
		return Session{}, ErrRefused
	}
	pub, okPub := j.public()
	thumb, okT := jwkThumb(key)
	if !okPub || !okT || str(s.header, "kid") != thumb || !verifySig("ES256", pub, s.input, s.sig) {
		return Session{}, ErrRefused
	}
	iat, okIat := num(s.claims, "iat")
	if str(s.claims, "iss") != r.ClientID || str(s.claims, "aud") != r.Company || str(s.claims, "htm") != r.Method || str(s.claims, "htu") != r.URL ||
		str(s.claims, "sub") == "" || str(s.claims, "sid") == "" || str(s.claims, "jti") == "" || !okIat || iat.After(now.Add(r.Window)) || now.Sub(iat) > r.Window {
		return Session{}, ErrRefused
	}
	ath, has := s.claims["ath"]
	if r.AccessToken == "" {
		if has {
			return Session{}, ErrRefused
		}
	} else {
		h := sha256.Sum256([]byte(r.AccessToken))
		if ath != base64.RawURLEncoding.EncodeToString(h[:]) {
			return Session{}, ErrRefused
		}
	}
	return Session{Agent: r.ClientID, UserID: str(s.claims, "sub"), SessionID: str(s.claims, "sid"), JTI: str(s.claims, "jti"), DelegatedKey: thumb, ExpiresAt: iat.Add(r.Window)}, nil
}

// DPoPRequest is the request a DPoP proof is checked against.
type DPoPRequest struct {
	Method string
	URL    string
	Window time.Duration
}

// VerifyDPoP checks a DPoP proof (RFC 9449 section 4.3) and returns the thumbprint of the key it proves, which the token is then bound to.
func VerifyDPoP(tok string, r DPoPRequest, now time.Time) (string, error) {
	if r.Window <= 0 {
		return "", ErrNotConfigured
	}
	p, ok := parse(tok)
	if !ok || str(p.header, "typ") != "dpop+jwt" || str(p.header, "alg") != "ES256" {
		return "", ErrRefused
	}
	key, _ := p.header["jwk"].(map[string]any)
	raw, _ := json.Marshal(key)
	var j jwk
	if key == nil || json.Unmarshal(raw, &j) != nil || j.Kty != "EC" {
		return "", ErrRefused
	}
	pub, okPub := j.public()
	thumb, okT := jwkThumb(key)
	iat, okIat := num(p.claims, "iat")
	if !okPub || !okT || !verifySig("ES256", pub, p.input, p.sig) || str(p.claims, "jti") == "" || str(p.claims, "htm") != r.Method || str(p.claims, "htu") != r.URL ||
		!okIat || iat.After(now.Add(r.Window)) || now.Sub(iat) > r.Window {
		return "", ErrRefused
	}
	return thumb, nil
}

// ReplayCache remembers token ids until they expire, so a reused jti is refused (RFC 9449 section 11.1). It holds at most max live entries: when it is full it refuses, so a flood cannot grow it
// without bound. The bound is a Founder value with no default.
type ReplayCache struct {
	mu   sync.Mutex
	seen map[string]time.Time
	max  int
}

// NewReplayCache returns an empty cache that holds at most max live entries. A max of zero or less holds none, so every entry is refused.
func NewReplayCache(max int) *ReplayCache {
	return &ReplayCache{seen: map[string]time.Time{}, max: max}
}

// Len is the number of entries held.
func (c *ReplayCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.seen)
}

// First reports whether key has not been seen before and records it until exp. It reports false, and records nothing, when the cache is full of live entries.
func (c *ReplayCache) First(key string, exp, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.seen {
		if !now.Before(e) {
			delete(c.seen, k)
		}
	}
	if _, dup := c.seen[key]; dup || len(c.seen) >= c.max {
		return false
	}
	c.seen[key] = exp
	return true
}
