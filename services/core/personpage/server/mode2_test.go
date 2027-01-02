package server_test

// PGE-02, Mode 2 (design v3.4 8.3B; E50, E52, E54): the running person server admits an enterprise's own Poppy access token only after the enterprise's discovery file, its two metadata documents and
// the token's key binding all check. SYNTHETIC keys and hosts.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/agentauth"
	"github.com/Noemai-org/noema/services/core/personpage/server"
)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func pad32(b []byte) []byte { return new(big.Int).SetBytes(b).FillBytes(make([]byte, 32)) }

func jwk(k *ecdsa.PublicKey) map[string]any {
	return map[string]any{"kty": "EC", "crv": "P-256", "x": b64(pad32(k.X.Bytes())), "y": b64(pad32(k.Y.Bytes()))}
}

func ec(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func sign(t *testing.T, k *ecdsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	h, _ := json.Marshal(map[string]any{"alg": "ES256", "kid": "e1", "typ": "at+jwt"})
	c, _ := json.Marshal(claims)
	in := b64(h) + "." + b64(c)
	d := sha256.Sum256([]byte(in))
	r, s, err := ecdsa.Sign(rand.Reader, k, d[:])
	if err != nil {
		t.Fatal(err)
	}
	return in + "." + b64(append(pad32(r.Bytes()), pad32(s.Bytes())...))
}

const (
	host   = "example.test"
	iss    = "https://auth.example.test"
	client = "https://agent.example/agent.json"
)

var now2 = time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)

type world2 struct {
	at    time.Time
	calls map[string]int
	docs  map[string]string
	ent   *ecdsa.PrivateKey
	jkt   string
	tok   string
}

func newWorld2(t *testing.T) *world2 {
	ent, bound := ec(t), ec(t)
	raw, _ := json.Marshal(jwk(&bound.PublicKey))
	jkt, _ := agentauth.Thumbprint(raw)
	pub := jwk(&ent.PublicKey)
	pub["kid"] = "e1"
	keys, _ := json.Marshal(map[string]any{"keys": []any{pub}})
	w := &world2{at: now2, calls: map[string]int{}, ent: ent, jkt: jkt, docs: map[string]string{
		"https://example.test/.well-known/poppy.json":               `{"protocol_version":"1.0","organization":{"name":"Example","domain":"example.test"},"auth":{"issuer":"` + iss + `"},"apis":[{"type":"openapi"}]}`,
		"https://example.test/.well-known/oauth-protected-resource": `{"resource":"https://example.test","authorization_servers":["` + iss + `"]}`,
		iss + "/.well-known/oauth-authorization-server":             `{"issuer":"` + iss + `","protected_resources":["https://example.test"],"grant_types_supported":["refresh_token"],"revocation_endpoint":"` + iss + `/revoke","pushed_authorization_request_endpoint":"` + iss + `/par"}`,
		iss + "/jwks.json": string(keys),
	}}
	w.tok = sign(t, ent, map[string]any{"iss": iss, "aud": "https://example.test", "sub": "subject-1", "client_id": client, "scope": "orders:read", "exp": now2.Add(10 * time.Minute).Unix(), "iat": now2.Unix(), "jti": "t1", "cnf": map[string]any{"jkt": jkt}})
	return w
}

func (w *world2) clock() time.Time { return w.at }

func (w *world2) mode2() *server.Mode2 {
	return &server.Mode2{
		Fetch: func(_ context.Context, url string) ([]byte, error) {
			w.calls[url]++
			if d, ok := w.docs[url]; ok {
				return []byte(d), nil
			}
			return nil, errors.New("not found")
		},
		KeysURL: func(issuer string) string { return issuer + "/jwks.json" },
		Domain:  host, KeyTTL: 300 * time.Second, KeyRefresh: 60 * time.Second,
		Skew: 30 * time.Second, Now: w.clock,
	}
}

func TestAnEnterpriseTokenIsAdmittedAfterEveryDocumentChecks(t *testing.T) {
	w := newWorld2(t)
	got, err := w.mode2().Admit(context.Background(), w.tok, client, w.jkt)
	if err != nil || got.Subject != "subject-1" || len(got.Scopes) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestEachFailedCheckRefusesAndTheSubjectIsNeverReturned(t *testing.T) {
	for name, mutate := range map[string]func(*world2, *server.Mode2) (string, string, string){
		"the discovery file is missing": func(w *world2, _ *server.Mode2) (string, string, string) {
			delete(w.docs, "https://example.test/.well-known/poppy.json")
			return w.tok, client, w.jkt
		},
		"the discovery file names another host": func(w *world2, _ *server.Mode2) (string, string, string) {
			w.docs["https://example.test/.well-known/poppy.json"] = strings.Replace(w.docs["https://example.test/.well-known/poppy.json"], `"domain":"example.test"`, `"domain":"other.test"`, 1)
			return w.tok, client, w.jkt
		},
		"the server does not list the company": func(w *world2, _ *server.Mode2) (string, string, string) {
			w.docs[iss+"/.well-known/oauth-authorization-server"] = strings.Replace(w.docs[iss+"/.well-known/oauth-authorization-server"], "https://example.test", "https://else.test", 1)
			return w.tok, client, w.jkt
		},
		"the key set is missing": func(w *world2, _ *server.Mode2) (string, string, string) {
			delete(w.docs, iss+"/jwks.json")
			return w.tok, client, w.jkt
		},
		"the token is bound to another key": func(w *world2, _ *server.Mode2) (string, string, string) { return w.tok, client, "wrong" },
		"the token was issued to another agent": func(w *world2, _ *server.Mode2) (string, string, string) {
			return w.tok, "https://other.example/agent.json", w.jkt
		},
		"the token is not a token": func(w *world2, _ *server.Mode2) (string, string, string) { return "abc", client, w.jkt },
		"the token has no jti": func(w *world2, _ *server.Mode2) (string, string, string) {
			return w.claims(t, func(c map[string]any) { delete(c, "jti") }), client, w.jkt
		},
		"the token has no iat": func(w *world2, _ *server.Mode2) (string, string, string) {
			return w.claims(t, func(c map[string]any) { delete(c, "iat") }), client, w.jkt
		},
		"the token was issued in the future": func(w *world2, _ *server.Mode2) (string, string, string) {
			return w.claims(t, func(c map[string]any) { c["iat"] = now2.Add(time.Hour).Unix() }), client, w.jkt
		},
		"the token has no scope": func(w *world2, _ *server.Mode2) (string, string, string) {
			return w.claims(t, func(c map[string]any) { delete(c, "scope") }), client, w.jkt
		},
		"the issuer is on another domain": func(w *world2, _ *server.Mode2) (string, string, string) {
			evil := "https://auth.evil.test"
			w.docs["https://example.test/.well-known/poppy.json"] = strings.Replace(w.docs["https://example.test/.well-known/poppy.json"], iss, evil, 1)
			w.docs[evil+"/.well-known/oauth-authorization-server"] = strings.ReplaceAll(w.docs[iss+"/.well-known/oauth-authorization-server"], iss, evil)
			w.docs[evil+"/jwks.json"] = w.docs[iss+"/jwks.json"]
			w.docs["https://example.test/.well-known/oauth-protected-resource"] = strings.ReplaceAll(w.docs["https://example.test/.well-known/oauth-protected-resource"], iss, evil)
			w.tok = w.claims(t, func(c map[string]any) { c["iss"] = evil })
			return w.tok, client, w.jkt
		},
		"no skew is configured": func(w *world2, m *server.Mode2) (string, string, string) {
			m.Skew = 0
			return w.tok, client, w.jkt
		},
	} {
		w := newWorld2(t)
		m := w.mode2()
		tok, c, jkt := mutate(w, m)
		if got, err := m.Admit(context.Background(), tok, c, jkt); err == nil || got.Subject != "" {
			t.Errorf("%s: admitted %+v", name, got)
		}
	}
}

func TestIncompleteMode2IsRefusedAtStart(t *testing.T) {
	for name, m := range map[string]*server.Mode2{"no fetch": {KeysURL: func(string) string { return "" }, Skew: 1, Now: func() time.Time { return now2 }}, "no keys": {Fetch: func(context.Context, string) ([]byte, error) { return nil, nil }, Skew: 1, Now: func() time.Time { return now2 }}} {
		if err := m.Valid(); err == nil {
			t.Errorf("%s: valid", name)
		}
	}
}

// claims signs a token like the good one, after mutate.
func (w *world2) claims(t *testing.T, mutate func(map[string]any)) string {
	c := map[string]any{"iss": iss, "aud": "https://example.test", "sub": "subject-1", "client_id": client, "scope": "orders:read", "exp": now2.Add(10 * time.Minute).Unix(), "iat": now2.Unix(), "jti": "t2",
		"cnf": map[string]any{"jkt": w.jkt}}
	mutate(c)
	return sign(t, w.ent, c)
}

// R48: the tenant's configured domain binds, whatever the discovery file says.
func TestTheTenantsConfiguredDomainBindsTheAdmission(t *testing.T) {
	w := newWorld2(t)
	m := w.mode2()
	m.Domain = "other.test"
	if got, err := m.Admit(context.Background(), w.tok, client, w.jkt); err == nil || got.Subject != "" {
		t.Fatalf("a token of another domain was admitted: %+v", got)
	}
}

// R48: keys are cached for the configured time; an unknown key id refreshes at most once per the configured interval; a key missing from the set is refused; nothing stale is used past the limit.
func TestKeysAreCachedRefreshedOnceAndNeverUsedStale(t *testing.T) {
	w := newWorld2(t)
	m := w.mode2()
	keys := iss + "/jwks.json"
	for i := 0; i < 3; i++ {
		if _, err := m.Admit(context.Background(), w.tok, client, w.jkt); err != nil {
			t.Fatal(err)
		}
	}
	if w.calls[keys] != 1 {
		t.Fatalf("the key set was fetched %d times inside the cache time", w.calls[keys])
	}
	other := ec(t) // a token under a key id the set does not have
	h, _ := json.Marshal(map[string]any{"alg": "ES256", "kid": "e2", "typ": "at+jwt"})
	unknown := resign(t, other, h, w.tok)
	for i := 0; i < 3; i++ {
		if _, err := m.Admit(context.Background(), unknown, client, w.jkt); err == nil {
			t.Fatal("a token under an unknown key id was admitted")
		}
	}
	if w.calls[keys] != 1 {
		t.Fatalf("an unknown key id refetched inside the refresh interval (%d fetches)", w.calls[keys])
	}
	w.at = now2.Add(61 * time.Second)
	if _, err := m.Admit(context.Background(), unknown, client, w.jkt); err == nil || w.calls[keys] != 2 {
		t.Fatalf("after the interval an unknown key id should refresh once and still refuse (%d fetches, %v)", w.calls[keys], err)
	}
	// the server goes down: inside the cache time the cached key still serves, past it nothing does
	delete(w.docs, keys)
	w.at = now2.Add(200 * time.Second)
	fresh := w.claims(t, func(c map[string]any) { c["exp"] = w.at.Add(time.Hour).Unix(); c["iat"] = w.at.Unix() })
	if _, err := m.Admit(context.Background(), fresh, client, w.jkt); err != nil {
		t.Fatalf("a cached key inside its time should serve while the server is down: %v", err)
	}
	w.at = now2.Add(61*time.Second + 301*time.Second)
	fresh = w.claims(t, func(c map[string]any) { c["exp"] = w.at.Add(time.Hour).Unix(); c["iat"] = w.at.Unix() })
	if _, err := m.Admit(context.Background(), fresh, client, w.jkt); err == nil {
		t.Fatal("a stale key served past its cache time")
	}
}

// resign makes a token with header h and the payload of tok, signed by k.
func resign(t *testing.T, k *ecdsa.PrivateKey, h []byte, tok string) string {
	t.Helper()
	parts := strings.Split(tok, ".")
	in := b64(h) + "." + parts[1]
	d := sha256.Sum256([]byte(in))
	r, s, err := ecdsa.Sign(rand.Reader, k, d[:])
	if err != nil {
		t.Fatal(err)
	}
	return in + "." + b64(append(pad32(r.Bytes()), pad32(s.Bytes())...))
}
