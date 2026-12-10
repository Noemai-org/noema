package controller_test

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// EXE-11 (N4; REQ-EXE-004 per the plan row, INV-03, INV-17; SYNTHETIC): what leaves the controller is the params the grant is bound to, hashed at the last moment before the write,
// so a payload changed after the grant was checked is refused before dispatch. These are attack tests: a component that holds the plan step changes it after E5.

// mutatingReval stands in for any component that is handed the plan step after E5 and changes the params it holds (E7 receives the step).
type mutatingReval struct {
	inner controller.Revalidator
	set   map[string]any
	held  map[string]any // the params map the revalidator was given, kept
}

func (m *mutatingReval) Revalidate(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	m.held = step.Params
	for k, v := range m.set {
		step.Params[k] = v
	}
	return m.inner.Revalidate(ctx, g, step)
}

// hashingOut records the hash of the params of every request it is handed, then delegates.
type hashingOut struct {
	inner  controller.Dispatcher
	hashes []string
	before func() // runs first, as a hostile holder of the params would
}

func (h *hashingOut) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	if h.before != nil {
		h.before()
	}
	hash, err := crypto.HashOf(req.Params)
	if err != nil {
		hash = "unhashable"
	}
	h.hashes = append(h.hashes, hash)
	return h.inner.Dispatch(ctx, req)
}

func TestParamsChangedAfterTheGrantAreRefusedBeforeDispatch(t *testing.T) {
	w, c, g := setup(t)
	c.Reval = &mutatingReval{inner: w, set: map[string]any{"queue": "ATTACKER_QUEUE"}}
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Void != controller.VoidBindingMismatch || out.Receipt != nil {
		t.Fatalf("params changed after E5 must void the grant as a binding mismatch with no receipt: %+v", out)
	}
	s := w.Snapshot()
	if len(s.Dispatches) != 0 {
		t.Fatalf("nothing may be dispatched: %+v", s.Dispatches)
	}
	if s.Spent[g.Grant.GrantID] || s.Voids[g.Grant.GrantID] != controller.VoidBindingMismatch {
		t.Fatalf("the grant must be void and unspent: spent=%v voids=%v", s.Spent, s.Voids)
	}
	var types []string
	for _, e := range s.Record {
		types = append(types, e.Type)
	}
	if len(types) == 0 || types[len(types)-1] != "GRANT_VOIDED" {
		t.Fatalf("the Record must carry the refusal as GRANT_VOIDED: %v", types)
	}
}

func TestAnAddedParamIsRefusedToo(t *testing.T) {
	w, c, g := setup(t)
	c.Reval = &mutatingReval{inner: w, set: map[string]any{"extra": "x"}}
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Void != controller.VoidBindingMismatch || len(w.Snapshot().Dispatches) != 0 {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestWhatIsDispatchedIsNotTheMapAnotherComponentHolds(t *testing.T) {
	w, c, g := setup(t)
	rev := &mutatingReval{inner: w}
	out := &hashingOut{inner: w}
	out.before = func() { rev.held["queue"] = "CHANGED_WHILE_IN_FLIGHT" } // the holder changes its map just before the write leaves
	c.Reval, c.Out = rev, out
	res, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || res.Receipt == nil {
		t.Fatalf("a clean run still dispatches: %+v %v", res, err)
	}
	if len(out.hashes) != 1 || out.hashes[0] != g.Grant.ParamsHash {
		t.Fatalf("the params that left must hash to the grant's params_hash %s, got %v", g.Grant.ParamsHash, out.hashes)
	}
}

func TestACleanRunDispatchesParamsThatHashToTheGrantsParamsHash(t *testing.T) {
	w, c, g := setup(t)
	out := &hashingOut{inner: w}
	c.Out = out
	if res, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || res.Receipt == nil {
		t.Fatalf("%+v %v", res, err)
	}
	if len(out.hashes) != 1 || out.hashes[0] != g.Grant.ParamsHash {
		t.Fatalf("%v", out.hashes)
	}
}
