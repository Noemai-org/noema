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
	docs map[string]string
	ent  *ecdsa.PrivateKey
	jkt  string
	tok  string
}

func newWorld2(t *testing.T) *world2 {
	ent, bound := ec(t), ec(t)
	raw, _ := json.Marshal(jwk(&bound.PublicKey))
	jkt, _ := agentauth.Thumbprint(raw)
	pub := jwk(&ent.PublicKey)
	pub["kid"] = "e1"
	keys, _ := json.Marshal(map[string]any{"keys": []any{pub}})
	w := &world2{ent: ent, jkt: jkt, docs: map[string]string{
		"https://example.test/.well-known/poppy.json":                       `{"protocol_version":"1.0","organization":{"name":"Example","domain":"example.test"},"auth":{"issuer":"` + iss + `"},"apis":[{"type":"openapi"}]}`,
		"https://example.test/.well-known/oauth-protected-resource":         `{"resource":"https://example.test","authorization_servers":["` + iss + `"]}`,
		iss + "/.well-known/oauth-authorization-server":                     `{"issuer":"` + iss + `","protected_resources":["https://example.test"],"grant_types_supported":["refresh_token"],"revocation_endpoint":"` + iss + `/revoke","pushed_authorization_request_endpoint":"` + iss + `/par"}`,
		iss + "/jwks.json": string(keys),
	}}
	w.tok = sign(t, ent, map[string]any{"iss": iss, "aud": "https://example.test", "sub": "subject-1", "client_id": client, "scope": "orders:read", "exp": now2.Add(10 * time.Minute).Unix(), "jti": "t1", "cnf": map[string]any{"jkt": jkt}})
	return w
}

func (w *world2) mode2() *server.Mode2 {
	return &server.Mode2{
		Fetch: func(_ context.Context, url string) ([]byte, error) {
			if d, ok := w.docs[url]; ok {
				return []byte(d), nil
			}
			return nil, errors.New("not found")
		},
		KeysURL: func(issuer string) string { return issuer + "/jwks.json" },
		Skew:    30 * time.Second, Now: func() time.Time { return now2 },
	}
}

func TestAnEnterpriseTokenIsAdmittedAfterEveryDocumentChecks(t *testing.T) {
	w := newWorld2(t)
	got, err := w.mode2().Admit(context.Background(), host, w.tok, client, w.jkt)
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
		"no skew is configured": func(w *world2, m *server.Mode2) (string, string, string) {
			m.Skew = 0
			return w.tok, client, w.jkt
		},
	} {
		w := newWorld2(t)
		m := w.mode2()
		tok, c, jkt := mutate(w, m)
		if got, err := m.Admit(context.Background(), host, tok, c, jkt); err == nil || got.Subject != "" {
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
