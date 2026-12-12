package readseal_test

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
)

type ctxReads struct {
	inner *reads
	got   *[]string
}

func (c ctxReads) ReadTransaction(ctx context.Context, s adapters.Scope, co, tx string) ([]layer.Item, error) {
	*c.got = append(*c.got, "read:"+telemetry.CorrelationFrom(ctx))
	return c.inner.ReadTransaction(ctx, s, co, tx)
}

type ctxClassify struct {
	inner *classifier
	got   *[]string
}

func (c ctxClassify) Classify(ctx context.Context, tenantID string, items []layer.Item) (readseal.Classified, error) {
	*c.got = append(*c.got, "classify:"+telemetry.CorrelationFrom(ctx))
	return c.inner.Classify(ctx, tenantID, items)
}

// REQ-CTX-007, REQ-AUD-004: the read runs in a workflow activity, whose context has no edge chain, yet the injection screen of a stored payload refuses a read that has no correlation
// (payloadread.ErrScreenRefused). The adapter knows the intent's correlation, so the reads under it carry that one (A1248, found by the G1 stack run).
func TestTheReadsCarryTheIntentsCorrelationInTheirContext(t *testing.T) {
	r := newRig()
	var seen []string
	r.a.Transactions = ctxReads{inner: r.rd, got: &seen}
	r.a.Reconciler = ctxClassify{inner: r.cl, got: &seen}
	if _, err := r.a.Read(deadline(t), session, ref); err != nil {
		t.Fatal(err)
	}
	want := []string{"read:" + corr, "classify:" + corr}
	if len(seen) != 2 || seen[0] != want[0] || seen[1] != want[1] {
		t.Errorf("contexts carried %v, want %v", seen, want)
	}
}
