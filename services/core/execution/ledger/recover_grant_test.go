package ledger_test

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// EXE-18, EC-E09, REQ-EXE-006: the recovery of one grant leaves every other attempt alone. Another may still be in flight, and a receipt written for it too early would call its answer unknown.
func TestRecoverGrantWritesTheReceiptOfThatGrantAlone(t *testing.T) {
	w := newWorld(t)
	first, second := w.issue(t, 1), w.issue(t, 2)
	w.ctl.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterSpend {
			return controller.ErrCrash
		}
		return nil
	}
	for _, g := range []string{first.GrantID, second.GrantID} {
		if _, err := w.ctl.Execute(ctx(t), tenant, g); !errors.Is(err, controller.ErrCrash) {
			t.Fatalf("err %v, want the injected crash", err)
		}
	}
	w.ctl.Boundary = nil
	for name, c := range map[string]struct{ tenant, grant string }{"no grant": {tenant, ""}, "a grant nobody spent": {tenant, "grt_none1"}} {
		if n, err := w.ctl.RecoverGrant(ctx(t), c.tenant, c.grant); n != 0 || (c.grant == "") != (err != nil) {
			t.Errorf("%s: %d receipts, %v", name, n, err)
		}
	}
	if n, err := w.ctl.RecoverGrant(ctx(t), tenant, second.GrantID); err != nil || n != 1 {
		t.Fatalf("recover wrote %d (%v), want 1", n, err)
	}
	if left, err := w.led.Dispatching(ctx(t), tenant); err != nil || len(left) != 1 || left[0].GrantID != first.GrantID {
		t.Fatalf("still without an answer: %+v (%v), want the first grant alone", left, err)
	}
	if n, err := w.ctl.RecoverGrant(ctx(t), tenant, second.GrantID); err != nil || n != 0 {
		t.Fatalf("a second recovery wrote %d (%v)", n, err)
	}
	if w.target.count() != 0 {
		t.Fatal("a recovery dispatched")
	}
}
