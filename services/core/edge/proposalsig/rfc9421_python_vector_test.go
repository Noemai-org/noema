package proposalsig_test

// ING-01, A2068, A2213 to A2215 (the Founder's order of 29 Dec 2026, item 6: the RFC 9421 builder in wire.py, held to the core's own verifier): the harness's Python builder
// (benchmark/third_party_agent/scripted/wire.py) signed one request under the profile, and this test makes the core's real Verifier accept exactly those bytes, and refuse them
// when any signed byte changes. The vector holds the public key only. How it was made: testdata/README.md of that folder. Every value is SYNTHETIC (AGENT-25).

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

type pythonVector struct {
	Label         string            `json:"label"`
	PublicAddress string            `json:"public_address"`
	Path          string            `json:"path"`
	Body          string            `json:"body"`
	KeyID         string            `json:"keyid"`
	PublicKeyPEM  string            `json:"public_key_pem"`
	Created       int64             `json:"created"`
	Expires       int64             `json:"expires"`
	Nonce         string            `json:"nonce"`
	Headers       map[string]string `json:"headers"`
}

func loadPythonVector(t *testing.T) (pythonVector, *ecdsa.PublicKey) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "benchmark", "third_party_agent", "scripted", "testdata", "go_profile_vector.json"))
	if err != nil {
		t.Fatalf("the Python profile vector cannot be read: %v", err)
	}
	var v pythonVector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if v.Label != "SYNTHETIC" {
		t.Fatalf("the vector is labelled %q, want SYNTHETIC", v.Label)
	}
	blk, _ := pem.Decode([]byte(v.PublicKeyPEM))
	if blk == nil {
		t.Fatal("the vector's public key is not PEM")
	}
	pub, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	ec, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		t.Fatal("the vector's key is not an ECDSA key")
	}
	if strings.Contains(v.PublicKeyPEM, "PRIVATE") {
		t.Fatal("the vector holds a private key")
	}
	return v, ec
}

func (v pythonVector) request(body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, v.PublicAddress+v.Path, strings.NewReader(body))
	for k, val := range v.Headers {
		r.Header.Set(k, val)
	}
	return r
}

func pythonVerifier(v pythonVector) (*proposalsig.Verifier, error) {
	return proposalsig.NewVerifier(proposalsig.VerifierConfig{PublicAddress: v.PublicAddress, FreshnessWindow: time.Minute, Skew: 5 * time.Second,
		Clock: clock.NewManual(time.Unix(v.Created, 0).UTC()), Nonces: &nonceMemory{}})
}

func TestTheCoresVerifierAcceptsTheRequestTheHarnessesPythonBuilderSigned(t *testing.T) {
	v, pub := loadPythonVector(t)
	ver, err := pythonVerifier(v)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ver.Verify(context.Background(), v.request(v.Body), []byte(v.Body), proposalsig.RegisteredKey{ID: v.KeyID, Public: pub})
	if err != nil {
		t.Fatalf("the core refused what the Python builder signed: %v", err)
	}
	if got.KeyID != v.KeyID || got.Created != v.Created || got.Expires != v.Expires || got.Nonce != v.Nonce {
		t.Errorf("verified %+v, want key %s, created %d, expires %d, nonce %s", got, v.KeyID, v.Created, v.Expires, v.Nonce)
	}
}

func TestTheCoreRefusesThePythonRequestWhenAnySignedByteChanges(t *testing.T) {
	v, pub := loadPythonVector(t)
	key := proposalsig.RegisteredKey{ID: v.KeyID, Public: pub}
	for name, change := range map[string]func(*http.Request, *string){
		"the body":          func(_ *http.Request, b *string) { *b = strings.Replace(*b, "SYNTHETIC", "SYNTHETIC2", 1) },
		"the authorization": func(r *http.Request, _ *string) { r.Header.Set("Authorization", r.Header.Get("Authorization")+"x") },
		"the content type":  func(r *http.Request, _ *string) { r.Header.Set("Content-Type", "text/plain") },
		"the signature params": func(r *http.Request, _ *string) {
			r.Header.Set("Signature-Input", strings.Replace(r.Header.Get("Signature-Input"), "created=", "created=1", 1))
		},
		"the path": func(r *http.Request, _ *string) { r.URL.Path += "x" }, // the request line only: the signed @target-uri is rebuilt from it
	} {
		body := v.Body
		r := v.request(body)
		change(r, &body)
		r.Body = http.NoBody
		ver, err := pythonVerifier(v)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ver.Verify(context.Background(), r, []byte(body), key); err == nil {
			t.Errorf("the core accepted the Python request with %s changed", name)
		}
	}
}
