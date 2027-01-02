package sandbox

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// SBX-02 (REQ-ENV-006; AGENT-21, INV-12, AGENT-13; design v3.2 section 10): a readiness attestation is stored and signed, and it is read back as proof only once it verifies: signature, expiry, deployment and the
// configuration it was made for. The signer of these tests is SYNTHETIC and lives in tests only; the key of a deployment's signer is a Founder decision (a key id and its public key), so no key is made in code.

type syntheticSigner struct {
	priv ed25519.PrivateKey
	kid  string
	err  error
}

func newSynthetic(t *testing.T) (*syntheticSigner, ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &syntheticSigner{priv: priv, kid: "SYNTHETIC.ed25519.1"}, pub
}

func (s *syntheticSigner) Sign(_ context.Context, msg []byte) ([]byte, string, error) {
	if s.err != nil {
		return nil, "", s.err
	}
	return ed25519.Sign(s.priv, msg), s.kid, nil
}

type keys map[string]ed25519.PublicKey

func (k keys) Verify(kid string, msg, sig []byte) bool {
	p, ok := k[kid]
	return ok && ed25519.Verify(p, msg, sig)
}

type memStore struct {
	m   map[string]SignedAttestation
	err error
}

func (s *memStore) Save(_ context.Context, a SignedAttestation) error {
	if s.err != nil {
		return s.err
	}
	if s.m == nil {
		s.m = map[string]SignedAttestation{}
	}
	s.m[a.Body.ID] = a
	return nil
}

func (s *memStore) Load(_ context.Context, workspace, id string) (SignedAttestation, bool, error) {
	a, ok := s.m[id]
	if !ok || a.Body.WorkspaceID != workspace {
		return SignedAttestation{}, false, s.err
	}
	return a, true, s.err
}

type attestEnv struct {
	h      http.Handler
	store  *memStore
	signer *syntheticSigner
	clk    *clock.Manual
}

func attestWithStore(t *testing.T, store *memStore, signer *syntheticSigner, pub ed25519.PublicKey) attestEnv {
	t.Helper()
	clk := clock.NewManual(t0)
	d := Deps{Sessions: sessions{&dev}, Clock: clk, Ports: Ports{Runs: goodRuns()}, Deployments: testDeployments(), Readiness: four}
	if store != nil {
		d.Attestations = AttestationStores{Store: store, Signer: signer, Verifier: keys{signer.kid: pub}}
	}
	return attestEnv{New(Config{ReadinessTTL: time.Hour, MaxBodyBytes: 4096}, d), store, signer, clk}
}

func TestAnIssuedAttestationIsStoredSignedAndReadBackAsVerifiedOnlyWhenItVerifies(t *testing.T) {
	signer, pub := newSynthetic(t)
	e := attestWithStore(t, &memStore{}, signer, pub)
	w := do(e.h, "POST", attest, `{"deployment_id":"dep_sbx"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"attestation_id":"att_`) || !strings.Contains(w.Body.String(), `"signed":true`) || !strings.Contains(w.Body.String(), `"kid":"SYNTHETIC.ed25519.1"`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if len(e.store.m) != 1 {
		t.Fatalf("stored %d", len(e.store.m))
	}
	var id string
	for k := range e.store.m {
		id = k
	}
	r := do(e.h, "GET", attest+"?deployment_id=dep_sbx&id="+id, "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"verified":true`) || !strings.Contains(r.Body.String(), `"parts"`) {
		t.Fatalf("%d %s", r.Code, r.Body.String())
	}
}

func TestWithNoStoreOrNoSignerTheAttestationIsReturnedUnsignedAndIsNeverReadBack(t *testing.T) {
	e := attestWithStore(t, nil, &syntheticSigner{}, nil)
	w := do(e.h, "POST", attest, `{"deployment_id":"dep_sbx"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"signed":false`) || strings.Contains(w.Body.String(), "attestation_id") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if r := do(e.h, "GET", attest+"?deployment_id=dep_sbx&id=att_000000000000000000000000", ""); r.Code != 503 {
		t.Errorf("a read with no store: %d", r.Code)
	}
}

func TestAStoreOrSignerThatFailsIssuesNoAttestation(t *testing.T) {
	signer, pub := newSynthetic(t)
	signer.err = errors.New("kms down")
	e := attestWithStore(t, &memStore{}, signer, pub)
	if w := do(e.h, "POST", attest, `{"deployment_id":"dep_sbx"}`); w.Code != 503 || strings.Contains(w.Body.String(), "expires_at") || len(e.store.m) != 0 {
		t.Fatalf("signer: %d %s", w.Code, w.Body.String())
	}
	signer2, pub2 := newSynthetic(t)
	e2 := attestWithStore(t, &memStore{err: errors.New("db")}, signer2, pub2)
	if w := do(e2.h, "POST", attest, `{"deployment_id":"dep_sbx"}`); w.Code != 503 || strings.Contains(w.Body.String(), "expires_at") {
		t.Fatalf("store: %d %s", w.Code, w.Body.String())
	}
}

func issued(t *testing.T, e attestEnv) string {
	t.Helper()
	if w := do(e.h, "POST", attest, `{"deployment_id":"dep_sbx"}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	for k := range e.store.m {
		return k
	}
	t.Fatal("nothing stored")
	return ""
}

func TestAnExpiredAChangedOrAForgedAttestationIsNeverVerified(t *testing.T) {
	signer, pub := newSynthetic(t)
	e := attestWithStore(t, &memStore{}, signer, pub)
	id := issued(t, e)
	get := func() string { return do(e.h, "GET", attest+"?deployment_id=dep_sbx&id="+id, "").Body.String() }
	if !strings.Contains(get(), `"verified":true`) {
		t.Fatal("not verified at first")
	}
	a := e.store.m[id]
	a.Body.ConfigHash = "cfg-other"
	e.store.m[id] = a
	if b := get(); !strings.Contains(b, `"verified":false`) || !strings.Contains(b, `"reason":"signature"`) {
		t.Errorf("a changed body: %s", b)
	}
	a.Body.ConfigHash = "cfg1"
	a.Sig[0] ^= 0xff
	e.store.m[id] = a
	if b := get(); !strings.Contains(b, `"verified":false`) {
		t.Errorf("a forged signature: %s", b)
	}
	a.Sig[0] ^= 0xff
	e.store.m[id] = a
	e.clk.Advance(2 * time.Hour)
	if b := get(); !strings.Contains(b, `"verified":false`) || !strings.Contains(b, `"reason":"expired"`) {
		t.Errorf("expired: %s", b)
	}
}

func TestAnAttestationForAnotherConfigurationOrAnUnknownKeyIsNotVerified(t *testing.T) {
	signer, pub := newSynthetic(t)
	e := attestWithStore(t, &memStore{}, signer, pub)
	id := issued(t, e)
	deps := testDeployments()
	d := deps["dep_sbx"]
	d.ConfigHash = "cfg2"
	deps["dep_sbx"] = d
	e.h = New(Config{ReadinessTTL: time.Hour, MaxBodyBytes: 4096}, Deps{Sessions: sessions{&dev}, Clock: e.clk, Ports: Ports{Runs: goodRuns()}, Deployments: deps, Readiness: four, Attestations: AttestationStores{Store: e.store, Signer: signer, Verifier: keys{signer.kid: pub}}})
	if b := do(e.h, "GET", attest+"?deployment_id=dep_sbx&id="+id, "").Body.String(); !strings.Contains(b, `"verified":false`) || !strings.Contains(b, `"reason":"configuration"`) {
		t.Errorf("another configuration: %s", b)
	}
	e2 := attestWithStore(t, e.store, signer, nil)
	e2.h = New(Config{ReadinessTTL: time.Hour, MaxBodyBytes: 4096}, Deps{Sessions: sessions{&dev}, Clock: e.clk, Ports: Ports{Runs: goodRuns()}, Deployments: testDeployments(), Readiness: four, Attestations: AttestationStores{Store: e.store, Signer: signer, Verifier: keys{}}})
	if b := do(e2.h, "GET", attest+"?deployment_id=dep_sbx&id="+id, "").Body.String(); !strings.Contains(b, `"verified":false`) || !strings.Contains(b, `"reason":"signature"`) {
		t.Errorf("an unknown key: %s", b)
	}
}

func TestAnotherWorkspacesAttestationIsNotFoundAndProductionIsRefused(t *testing.T) {
	signer, pub := newSynthetic(t)
	e := attestWithStore(t, &memStore{}, signer, pub)
	id := issued(t, e)
	if r := do(e.h, "GET", attest+"?deployment_id=dep_else&id="+id, ""); r.Code != 404 {
		t.Errorf("another workspace: %d", r.Code)
	}
	if r := do(e.h, "GET", attest+"?deployment_id=dep_prod&id="+id, ""); r.Code != 403 {
		t.Errorf("production: %d", r.Code)
	}
	if r := do(e.h, "GET", attest+"?deployment_id=dep_sbx&id=att_111111111111111111111111", ""); r.Code != 404 {
		t.Errorf("unknown id: %d", r.Code)
	}
	if r := do(e.h, "GET", attest+"?deployment_id=dep_sbx&id=../x", ""); r.Code != 400 {
		t.Errorf("a bad id: %d", r.Code)
	}
}
