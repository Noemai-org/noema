package grants_test

// SEC-19 (P2 slice 1; REQ-SEC-005; SoT §47.4, INV-03; SYNTHETIC keys, AGENT-25): the Signer interface with key IDs. These tests asserted an HMAC ring as the only Signer; since SEC-20 the Signer is
// Trust's Ed25519 key (ed25519_test.go has the refusals of every other signer), and the assertions that do not depend on the algorithm are kept here: the issuer signs through the interface, the
// grant carries the Signer's key ID, and a Signer that fails issues nothing.

import (
	"context"
	"errors"
	"math/rand"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// ringSigner is a Signer over a synthetic ring that can be made to fail.
type ringSigner struct {
	*sigtest.Ring
	err error
}

func (r ringSigner) Sign(ctx context.Context, msg []byte) (string, error) {
	if r.err != nil {
		return "", r.err
	}
	return r.Ring.Sign(context.Background(), msg)
}

func newIssuer(t *testing.T, s grants.Signer) (*grants.Issuer, error) {
	t.Helper()
	return grants.NewIssuer(s, ids.New(clock.NewManual(epoch), rand.New(rand.NewSource(1))), rand.New(rand.NewSource(2)), 10*time.Minute)
}

func TestTheIssuerSignsThroughASigner(t *testing.T) {
	r := sigtest.NewRing(t, "signer", "trust.ed25519.7")
	i, err := newIssuer(t, ringSigner{Ring: r})
	if err != nil {
		t.Fatal(err)
	}
	g, err := i.Issue(context.Background(), decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	if g.Sig.KeyId != "trust.ed25519.7" {
		t.Fatalf("signed under %q", g.Sig.KeyId)
	}
	v, err := grants.NewVerifier(r.Registry(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.VerifyGrant(g); err != nil {
		t.Fatalf("the grant does not verify under the key the Signer used: %v", err)
	}
}

func TestASignerThatFailsIssuesNoGrant(t *testing.T) {
	boom := errors.New("signer down")
	i, err := newIssuer(t, ringSigner{Ring: sigtest.NewRing(t, "signer", "trust.ed25519.1"), err: boom})
	if err != nil {
		t.Fatal(err)
	}
	if g, err := i.Issue(context.Background(), decision(t, decide.Allow), step()); err == nil || !errors.Is(err, boom) {
		t.Fatalf("got %+v, %v; want the signer's error and no grant", g, err)
	}
}

func TestASignerWithNoKeyIDDoesNotStartAnIssuer(t *testing.T) {
	if _, err := newIssuer(t, idSigner{Ring: sigtest.NewRing(t, "signer", "trust.ed25519.1"), id: ""}); err == nil {
		t.Error("an issuer started on a signer with no key ID")
	}
	if _, err := newIssuer(t, nil); err == nil {
		t.Error("an issuer started on a nil signer")
	}
}
