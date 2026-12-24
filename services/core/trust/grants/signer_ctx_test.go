package grants_test

// SEC-24 step 1 (A2013; REQ-SEC-005; INV-03; SoT §47.4; SYNTHETIC keys, AGENT-25): Sign takes a context, and the issuer, the Decision Record signers and the confirmation request signer pass
// the caller's context to the Signer. A cancelled context issues nothing.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

type grantCtxKey struct{}

// ctxSeeing wraps a SYNTHETIC ring and records the context of each Sign.
type ctxSeeing struct {
	*sigtest.Ring
	seen *context.Context
}

func (c ctxSeeing) Sign(ctx context.Context, msg []byte) (string, error) {
	*c.seen = ctx
	return c.Ring.Sign(ctx, msg)
}

func TestTheIssuerPassesTheCallersContextToTheSigner(t *testing.T) {
	var seen context.Context
	r := sigtest.NewRing(t, "ctx", "trust.ed25519.1")
	i, err := newIssuer(t, ctxSeeing{Ring: r, seen: &seen})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(context.Background(), grantCtxKey{}, "marker")
	if _, err := i.Issue(ctx, decision(t, decide.Allow), step()); err != nil {
		t.Fatal(err)
	}
	if seen == nil || seen.Value(grantCtxKey{}) != "marker" {
		t.Fatal("Issue did not pass the caller's context to the Signer")
	}
}

func TestACancelledContextIssuesNoGrant(t *testing.T) {
	r := sigtest.NewRing(t, "ctx", "trust.ed25519.1")
	var seen context.Context
	i, err := newIssuer(t, ctxSeeing{Ring: r, seen: &seen})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := i.Issue(ctx, decision(t, decide.Allow), step()); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled context issued a grant or gave another error: %v", err)
	}
	if seen != nil {
		t.Fatal("the Signer was asked on a cancelled context")
	}
}
