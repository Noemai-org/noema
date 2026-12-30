package planner_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-18 as a property. A plan is built exactly when every step names a capability the registry holds and does not prohibit; any plan that has one registered but
// prohibited ID, or one ID the registry does not know, is refused and has no hash. Data is SYNTHETIC.

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/planner"
)

func TestINV18APlanWithAnUnregisteredOrProhibitedCapabilityCannotBeBuiltOrHashed(t *testing.T) {
	r := reg(t)
	pool := append(append([]string{}, r.IDs()...), "x.cap.never_registered", "")
	rapid.Check(t, func(rt *rapid.T) {
		specs := rapid.SliceOfN(rapid.Custom(func(rt *rapid.T) planner.StepSpec {
			return planner.StepSpec{NodeID: "node", CapabilityID: rapid.SampledFrom(pool).Draw(rt, "capability")}
		}), 1, 4).Draw(rt, "steps")
		callable := true
		for _, s := range specs {
			if !r.Registered(s.CapabilityID) || r.IsProhibited(s.CapabilityID) {
				callable = false
			}
		}
		p, err := planner.New(r, "1.0.0", "node_a", specs)
		if (err == nil) != callable {
			rt.Fatalf("steps %+v: built=%v, want %v (%v)", specs, err == nil, callable, err)
		}
		if err != nil {
			if h, herr := p.Hash(); herr == nil || h != "" {
				rt.Fatalf("a refused plan has a hash %q", h)
			}
		}
	})
}
