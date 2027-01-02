package chain_test

// SEC-24 step 1 (A2013; REQ-AUD-006, REQ-AUD-001; INV-03; SYNTHETIC): Append passes the caller's context to the emitter's signer, so a deadline on the append bounds the signing call that happens
// while the tenant's chain head is locked.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

type seeingSigner struct {
	inner chain.Signer
	seen  *context.Context
}

func (s seeingSigner) SignRecordEvent(ctx context.Context, body map[string]any) (string, string, []byte, error) {
	*s.seen = ctx
	return s.inner.SignRecordEvent(ctx, body)
}

type chainCtxKey struct{}

func TestAppendPassesTheCallersContextToTheSigner(t *testing.T) {
	w := newWorld(t, "ten_aa")
	var seen context.Context
	w.app.Signers["core-execution"] = seeingSigner{inner: w.app.Signers["core-execution"], seen: &seen}
	tx, err := w.writer(t, "ten_aa", "core-execution").Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	c := context.WithValue(ctx(t), chainCtxKey{}, "marker")
	if _, err := w.app.Append(c, tx, event("ten_aa", 1)); err != nil {
		t.Fatal(err)
	}
	if seen == nil || seen.Value(chainCtxKey{}) != "marker" {
		t.Fatal("Append did not pass the caller's context to the signer")
	}
}
