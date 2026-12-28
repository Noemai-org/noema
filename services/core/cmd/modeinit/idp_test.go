package main

// The operators' identity provider of these tests: it signs an operator token (trust/operator) for a setting of the modes file. SYNTHETIC: the key is made for each test and the policy's values are the test's.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

type idp struct {
	t   *testing.T
	key *ecdsa.PrivateKey
	dir string // of the public key
	now time.Time
	n   int
}

func newIDP(t *testing.T, now time.Time) *idp {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pkix, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	p := &idp{t: t, key: key, dir: t.TempDir(), now: now}
	if err := os.WriteFile(filepath.Join(p.dir, "k1.pem"), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pkix}), 0o444); err != nil {
		t.Fatal(err)
	}
	return p
}

// token is a token of provisioner_1, logged in a minute ago with a possession factor, for one setting of one tenant. change edits its claims before it is signed.
func (p *idp) token(tenant string, req contracts.ModeChangeRequestV1, change func(map[string]any)) string {
	p.t.Helper()
	hash, err := operator.ActionHash(tenant, req)
	if err != nil {
		p.t.Fatal(err)
	}
	p.n++
	claims := map[string]any{"iss": "x-operator-idp", "aud": "operator", "sub": "provisioner_1", "tenant_id": tenant, "jti": "jti_" + strconv.Itoa(p.n), "iat": p.now.Unix(), "exp": p.now.Add(5 * time.Minute).Unix(),
		"auth_time": p.now.Add(-time.Minute).Unix(), "amr": []string{"pwd", "hwk"}, "permissions": []string{"mode.change"}, "action_hash": hash}
	if change != nil {
		change(claims)
	}
	part := func(v any) string {
		raw, err := json.Marshal(v)
		if err != nil {
			p.t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	signed := part(map[string]any{"alg": "ES256", "kid": "k1", "typ": "JWT"}) + "." + part(claims)
	sum := sha256.Sum256([]byte(signed))
	r, s, err := ecdsa.Sign(rand.Reader, p.key, sum[:])
	if err != nil {
		p.t.Fatal(err)
	}
	if n := elliptic.P256().Params().N; s.Cmp(new(big.Int).Rsh(n, 1)) > 0 {
		s = new(big.Int).Sub(n, s)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signed + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// tokens are the good ones for every setting of a modes file; a file that does not read has none.
func (p *idp) tokens(tenant, seedJSON string) string {
	seeds, err := parseSeeds([]byte(seedJSON))
	if err != nil {
		return ""
	}
	var out strings.Builder
	for _, req := range seeds {
		out.WriteString(p.token(tenant, req, nil) + "\n")
	}
	return out.String()
}
