package reconcilerport_test

// A1377, N3 (REQ-CAP-006, INV-02, INV-12; SYNTHETIC): the reconciliation carries the facts the pack declares from the sealed items, read by the pack's reader; a failing reader is a read error, and a
// config with no reader gives none.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	reconcilerport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/reconciler"
)

type sealedReader struct {
	facts map[string]string
	err   error
	items int
}

func (s *sealedReader) SealedFactsOf(_ context.Context, _ string, items []layer.Item) (map[string]string, error) {
	s.items = len(items)
	return s.facts, s.err
}

func sealedAdapter(t *testing.T, w *world, r reconcilerport.SealedFactsReader) *reconcilerport.Adapter {
	t.Helper()
	a, err := reconcilerport.New(reconcilerport.Config{SealedFacts: r, Snapshots: w.store, Classifiers: reconcilerport.ReconcilerAt(w.baseConf), Pack: finPack(), Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestTheReconciliationCarriesTheSealedFactsTheReaderReadFromTheSealedItems(t *testing.T) {
	w := newWorld(t, agree()...)
	r := &sealedReader{facts: map[string]string{"pending_text": "sealed@example.test"}}
	got, err := sealedAdapter(t, w, r).Reconcile(ctx(t), tenant, snapID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SealedFacts["pending_text"] != "sealed@example.test" || r.items != 3 {
		t.Fatalf("facts %v from %d items, want the reader's facts from the three sealed items", got.SealedFacts, r.items)
	}
}

func TestAFailingSealedFactsReaderIsAReadErrorAndNoReaderGivesNoFacts(t *testing.T) {
	w := newWorld(t, agree()...)
	if _, err := sealedAdapter(t, w, &sealedReader{err: errors.New("boom")}).Reconcile(ctx(t), tenant, snapID); !errors.Is(err, reconcilerport.ErrRead) {
		t.Fatalf("err = %v, want ErrRead", err)
	}
	got, err := sealedAdapter(t, w, nil).Reconcile(ctx(t), tenant, snapID)
	if err != nil || got.SealedFacts != nil {
		t.Fatalf("no reader: facts %v, err %v", got.SealedFacts, err)
	}
}
