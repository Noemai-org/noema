package grants_test

// SEC-19 (P2 slice 1; REQ-SEC-005; SoT §47.4, INV-03; SYNTHETIC keys, AGENT-25): the Signer and Verifier interfaces with key IDs. HMAC is the only
// implementation, its key IDs are grant.hmac.N, and nothing about a grant's bytes or signature changes. Written before the interfaces exist.

import (
	"bytes"
	"errors"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/grants/keyfiles"
)

var (
	_ grants.Signer   = (*grants.Keys)(nil)
	_ grants.Verifier = (*grants.Keys)(nil)
)

// The ring is a Signer: the newest key's ID and an HMAC over the message that is byte-for-byte what the ring signed before the interface existed.
func TestTheKeyRingIsASignerWithTheNewestKeysID(t *testing.T) {
	k := keys(t)
	if k.KeyID() != "k2" || k.Algorithm() != grants.AlgorithmHMACSHA256 {
		t.Fatalf("signer %q, algorithm %q", k.KeyID(), k.Algorithm())
	}
	msg := []byte("a message")
	got, err := k.Sign(msg)
	if err != nil {
		t.Fatal(err)
	}
	if want := crypto.Sign(k2, msg); got != want {
		t.Fatalf("signature %s, want %s", got, want)
	}
	if !k.VerifyBytes(contracts.CommonV1Sig{KeyId: k.KeyID(), Value: got}, msg) {
		t.Fatal("the ring does not verify what it signed")
	}
}

// A nil ring is not a signer: it has no key ID and cannot sign, so nothing is issued under it.
func TestANilRingSignsNothing(t *testing.T) {
	var k *grants.Keys
	if k.KeyID() != "" {
		t.Errorf("a nil ring has the key ID %q", k.KeyID())
	}
	if _, err := k.Sign([]byte("x")); err == nil {
		t.Error("a nil ring signed")
	}
	if _, err := grants.NewIssuer(k, ids.New(clock.NewManual(epoch), nil), bytes.NewReader(make([]byte, 64)), time.Minute); err == nil {
		t.Error("an issuer started on a nil ring")
	}
}

// The issuer needs a Signer, not a ring: the grant carries the Signer's key ID and its signature, and a Signer that fails issues nothing.
type fakeSigner struct {
	id  string
	err error
}

func (f fakeSigner) KeyID() string     { return f.id }
func (f fakeSigner) Algorithm() string { return grants.AlgorithmHMACSHA256 }
func (f fakeSigner) Sign(msg []byte) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return crypto.Sign(k1, msg), nil
}

func newIssuer(t *testing.T, s grants.Signer) (*grants.Issuer, error) {
	t.Helper()
	return grants.NewIssuer(s, ids.New(clock.NewManual(epoch), rand.New(rand.NewSource(1))), rand.New(rand.NewSource(2)), 10*time.Minute)
}

func TestTheIssuerSignsThroughASigner(t *testing.T) {
	i, err := newIssuer(t, fakeSigner{id: "grant.hmac.7"})
	if err != nil {
		t.Fatal(err)
	}
	g, err := i.Issue(decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	if g.Sig.KeyId != "grant.hmac.7" {
		t.Fatalf("signed under %q", g.Sig.KeyId)
	}
	ring, err := grants.NewKeys([]grants.Key{{ID: "grant.hmac.7", Secret: k1}})
	if err != nil {
		t.Fatal(err)
	}
	if err := ring.Verify(g); err != nil {
		t.Fatalf("the grant does not verify under the key the Signer used: %v", err)
	}
}

func TestASignerThatFailsIssuesNoGrant(t *testing.T) {
	boom := errors.New("signer down")
	i, err := newIssuer(t, fakeSigner{id: "grant.hmac.1", err: boom})
	if err != nil {
		t.Fatal(err)
	}
	if g, err := i.Issue(decision(t, decide.Allow), step()); err == nil || !errors.Is(err, boom) {
		t.Fatalf("got %+v, %v; want the signer's error and no grant", g, err)
	}
}

func TestASignerWithNoKeyIDOrAnotherAlgorithmDoesNotStartAnIssuer(t *testing.T) {
	if _, err := newIssuer(t, fakeSigner{id: ""}); err == nil {
		t.Error("an issuer started on a signer with no key ID")
	}
	if _, err := newIssuer(t, nil); err == nil {
		t.Error("an issuer started on a nil signer")
	}
	if _, err := newIssuer(t, edSigner{}); err == nil {
		t.Error("an issuer started on an Ed25519 signer: slice 1 has HMAC only")
	}
}

type edSigner struct{ fakeSigner }

func (edSigner) KeyID() string     { return "trust.ed25519.1" }
func (edSigner) Algorithm() string { return "ed25519" }

// In slice 1 the HMAC signer uses grant.hmac.N, and never an Ed25519 ID (a key ID names its algorithm, SoT §47.4).
func TestAnHMACKeyNeverCarriesAnEd25519KeyID(t *testing.T) {
	for _, id := range []string{"trust.ed25519.1", "core-execution.ed25519.12", "x.ed25519.3"} {
		if _, err := grants.NewKeys([]grants.Key{{ID: id, Secret: k1}}); !errors.Is(err, grants.ErrKeys) {
			t.Errorf("%q: got %v, want ErrKeys", id, err)
		}
	}
	for _, id := range []string{"grant.hmac.1", "grant.hmac.123456", "k1", "grant.k1"} { // the older free forms still work: slice 1 changes no behaviour
		if _, err := grants.NewKeys([]grants.Key{{ID: id, Secret: k1}}); err != nil {
			t.Errorf("%q: %v", id, err)
		}
	}
}

func TestIsHMACKeyID(t *testing.T) {
	for id, want := range map[string]bool{
		"grant.hmac.1": true, "grant.hmac.999999": true, "grant.hmac.0": false, "grant.hmac.01": false, "grant.hmac.": false, "grant.hmac.1.2": false,
		"trust.ed25519.1": false, "grant.k1": false, "": false, "Grant.hmac.1": false,
		"xgrant.hmac.1": false, " grant.hmac.1": false, "grant.hmac.1x": false, "grant.hmac.1\n": false,
	} {
		if got := grants.IsHMACKeyID(id); got != want {
			t.Errorf("%q: got %v, want %v", id, got, want)
		}
	}
}

// What the production loader mounts is always a grant.hmac.N key, so the running core already signs under the slice-1 form.
func TestTheLoaderOnlyMakesGrantHMACKeyIDs(t *testing.T) {
	p, err := keyfiles.Parse("grant.hmac.4.key", []byte(strings.Repeat("ab", 32)+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !grants.IsHMACKeyID(p.Key.ID) || p.Key.ID != "grant.hmac.4" {
		t.Fatalf("key ID %q", p.Key.ID)
	}
}
