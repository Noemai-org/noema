package controller_test

// SEC-24 (A2133, A2018; REQ-EXE-006, REQ-AUD-001; INV-07). A signing failure of a receipt refuses work: before the write was sent nothing is dispatched; after it the attempt stays open, nothing is
// re-sent and the sweeper closes it as OUTCOME_UNKNOWN once signing returns. Each refusal is reported to the outage port by class and tenant, and the first success is reported as a recovery; the sweeper then
// settles. SYNTHETIC data only.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
)

var errKeyService = errors.New("the key service is unavailable") // SYNTHETIC

type downRing struct {
	real controller.ReceiptSigner
	down atomic.Bool
}

func (r *downRing) SignReceipt(ctx context.Context, doc map[string]any) (string, string, []byte, error) {
	if r.down.Load() {
		return "", "", nil, errKeyService
	}
	return r.real.SignReceipt(ctx, doc)
}

type spyPort struct {
	mu                         sync.Mutex
	refused, recovered, settle []string
	failRefused, failSettle    error
}

func (s *spyPort) Refused(_ context.Context, tenant string, c signoutage.Class) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refused = append(s.refused, tenant+"/"+string(c))
	return s.failRefused
}
func (s *spyPort) Recovered(_ context.Context, tenant string, c signoutage.Class) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recovered = append(s.recovered, tenant+"/"+string(c))
	return nil
}
func (s *spyPort) Settle(_ context.Context, tenant string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settle = append(s.settle, tenant)
	return 0, s.failSettle
}

func outageRig(t *testing.T) (*World, *controller.Controller, controller.SignedGrant, *downRing, *spyPort) {
	w, c, g := setup(t)
	ring := &downRing{real: signingtest.Ring(t, 1)}
	spy := &spyPort{}
	c.Receipts, c.Outage = ring, spy
	return w, c, g, ring, spy
}

// A2018: the signing service is down after the write was sent. The attempt stays open, the write was sent once, the refusal is reported once, and the sweeper, once signing returns, writes
// OUTCOME_UNKNOWN, reports the recovery and settles. Nothing is sent again.
func TestAReceiptThatCannotBeSignedAfterDispatchIsReportedAndRecoveredBySweeper(t *testing.T) {
	w, c, g, ring, spy := outageRig(t)
	ring.down.Store(true)
	if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); !errors.Is(err, errKeyService) {
		t.Fatalf("Execute: %v", err)
	}
	if len(w.Snapshot().Dispatches) != 1 || len(w.Snapshot().Receipts) != 0 {
		t.Fatalf("dispatches %d receipts %d: the attempt must be open, sent once", len(w.Snapshot().Dispatches), len(w.Snapshot().Receipts))
	}
	if got := spy.refused; len(got) != 1 || got[0] != TenantID+"/RECEIPT_SIGNING" {
		t.Fatalf("refusals reported %v", got)
	}
	if n, err := c.Recover(ctx(t), TenantID); !errors.Is(err, errKeyService) || n != 0 { // the sweeper while the service is still down
		t.Fatalf("Recover while down: %d, %v", n, err)
	}
	if len(spy.refused) != 2 || len(spy.recovered) != 0 {
		t.Fatalf("refused %v recovered %v", spy.refused, spy.recovered)
	}
	ring.down.Store(false)
	if n, err := c.Recover(ctx(t), TenantID); err != nil || n != 1 {
		t.Fatalf("Recover: %d, %v", n, err)
	}
	if rc := w.Snapshot().Receipts[g.Grant.GrantID+"#1"]; rc.State != controller.StateOutcomeUnknown {
		t.Fatalf("receipt %+v", rc)
	}
	if len(w.Snapshot().Dispatches) != 1 {
		t.Fatalf("the write was sent %d times", len(w.Snapshot().Dispatches))
	}
	if len(spy.recovered) != 1 || spy.recovered[0] != TenantID+"/RECEIPT_SIGNING" || len(spy.settle) != 1 || spy.settle[0] != TenantID {
		t.Fatalf("recovered %v settle %v", spy.recovered, spy.settle)
	}
}

// A failure to REPORT never changes the refusal: the signing failure is returned, joined with the report's failure, and the write is neither sent nor receipted differently.
func TestAFailureToReportIsJoinedToTheSigningFailureAndChangesNothing(t *testing.T) {
	w, c, g, ring, spy := outageRig(t)
	ring.down.Store(true)
	spy.failRefused = errors.New("the outage table is unreachable") // SYNTHETIC
	_, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if !errors.Is(err, errKeyService) || !errors.Is(err, spy.failRefused) {
		t.Fatalf("the error hides one of the failures: %v", err)
	}
	if len(w.Snapshot().Dispatches) != 1 || len(w.Snapshot().Receipts) != 0 {
		t.Fatal("the report's failure changed what the controller did")
	}
}

// A success is a recovery of the class; a run that signs fine reports nothing as refused, and a controller with no port reports nothing and behaves as before.
func TestAGoodRunReportsRecoveryOnlyAndNoPortIsTolerated(t *testing.T) {
	_, c, g, _, spy := outageRig(t)
	if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || out.Receipt == nil {
		t.Fatalf("%+v %v", out, err)
	}
	if len(spy.refused) != 0 || len(spy.recovered) != 1 || spy.recovered[0] != TenantID+"/RECEIPT_SIGNING" {
		t.Fatalf("refused %v recovered %v", spy.refused, spy.recovered)
	}
	_, c2, g2 := setup(t)
	if out, err := c2.Execute(ctx(t), TenantID, g2.Grant.GrantID); err != nil || out.Receipt == nil {
		t.Fatalf("no port: %+v %v", out, err)
	}
	if _, err := c2.Recover(ctx(t), TenantID); err != nil {
		t.Fatal(err)
	}
}

// SEC-24 (EL P2 on noema#1841; REQ-EXE-006, REQ-AUD-001; INV-07): a failure to SETTLE the summary events, after the sweeper's receipts were written, is returned apart from them. The count is the
// receipts written; the error is a *SettleError, so a caller that alerts or backs off on a failed receipt path can tell it from one (the receipts stand).
func TestAFailedSettleIsReturnedApartFromTheReceiptsTheSweeperWrote(t *testing.T) {
	w, c, g, ring, spy := outageRig(t)
	ring.down.Store(true)
	if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); !errors.Is(err, errKeyService) {
		t.Fatalf("Execute: %v", err)
	}
	ring.down.Store(false)
	spy.failSettle = errors.New("the Record is unreachable") // SYNTHETIC
	n, err := c.Recover(ctx(t), TenantID)
	var se *controller.SettleError
	if n != 1 || !errors.As(err, &se) || !errors.Is(err, spy.failSettle) {
		t.Fatalf("Recover = (%d, %v); want one receipt and a *SettleError that wraps the failure", n, err)
	}
	if rc := w.Snapshot().Receipts[g.Grant.GrantID+"#1"]; rc.State != controller.StateOutcomeUnknown {
		t.Fatalf("the receipt did not stand: %+v", rc)
	}
	// With nothing failing to settle, the next pass returns no error at all: the settle failure was the pass's alone, and it left nothing half-done.
	spy.failSettle = nil
	if n, err := c.Recover(ctx(t), TenantID); err != nil || n != 0 {
		t.Fatalf("the next pass = (%d, %v); want (0, nil)", n, err)
	}
}
