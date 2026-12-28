package controller_test

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// A1315 (REQ-EXE-004, INV-03; SYNTHETIC): a conditional write is conditional on the grant's own version; without one, nothing is spent or sent.

// passingReval passes every write.
type passingReval struct{}

func (passingReval) Revalidate(context.Context, controller.Grant, controller.PlanStep) (controller.Revalidation, error) {
	return controller.Revalidation{Passed: true}, nil
}

// seeingOut records each request, then delegates.
type seeingOut struct {
	inner controller.Dispatcher
	reqs  []controller.DispatchRequest
}

func (s *seeingOut) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	s.reqs = append(s.reqs, req)
	return s.inner.Dispatch(ctx, req)
}

func TestAConditionalWriteIsSentTheGrantsOwnVersion(t *testing.T) {
	w, c, g := setup(t)
	out := &seeingOut{inner: w}
	c.Reval, c.Out = passingReval{}, out
	if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil {
		t.Fatal(err)
	}
	if len(out.reqs) != 1 || len(out.reqs[0].ExpectedFrom) != 1 || out.reqs[0].ExpectedFrom[0].VersionToken != "v_1" {
		t.Fatalf("dispatched %+v; want the grant's own version", out.reqs)
	}
}

func TestAConditionalWriteWithNoVersionAnywhereIsVoidedAndNothingIsSentOrSpent(t *testing.T) {
	w, c, _ := setup(t)
	now := w.Clock.Now()
	g := w.IssueGrant(7, now.Add(-time.Minute), now.Add(10*time.Minute))
	g.Grant.TargetVersions = nil
	g = w.SignWithMessage(g, crypto.GrantSigningMessage)
	w.Store(g)
	c.Reval = passingReval{}
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Void != controller.VoidRevalidationFailed || out.Receipt != nil {
		t.Fatalf("%+v, %v; want a void grant (REVALIDATION_UNAVAILABLE) and no receipt", out, err)
	}
	if s := w.Snapshot(); len(s.Dispatches) != 0 || s.Spent[g.Grant.GrantID] {
		t.Fatalf("dispatches %+v, spent %v; want nothing sent or spent", s.Dispatches, s.Spent)
	}
}
