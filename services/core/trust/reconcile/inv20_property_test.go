package reconcile_test

// TST-03 (REQ-TST-002, PERD 45.2): INV-20 as a property. For any allow-list, any capability and any target, a frozen target permits a capability exactly when it is on the pack's
// allow-list, and a target that is not frozen permits any named capability; a Permission names the target it was asked for. Data is SYNTHETIC.

import (
	"errors"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

func TestINV20AFrozenTargetPermitsExactlyTheCapabilitiesOnTheAllowList(t *testing.T) {
	ids := rapid.StringMatching(`[a-z]{1,3}\.cap\.[a-z]{1,6}`)
	rapid.Check(t, func(rt *rapid.T) {
		allowed := rapid.SliceOfN(ids, 0, 5).Draw(rt, "allowed")
		capability := rapid.OneOf(ids, rapid.SampledFrom(append([]string{""}, allowed...))).Draw(rt, "capability")
		target := rapid.SampledFrom([]string{"", "acct_1", "acct_2"}).Draw(rt, "target")
		frozen := rapid.Bool().Draw(rt, "frozen")
		on := false
		for _, a := range allowed {
			on = on || a == capability
		}
		p, err := reconcile.NewFreezeGate(allowed).PermitTarget(frozen, capability, target)
		switch {
		case target == "":
			if !errors.Is(err, reconcile.ErrNoTarget) || p.Valid() {
				rt.Fatalf("a permission without a target was given: %v", err)
			}
		case capability == "" || (frozen && !on):
			if !errors.Is(err, reconcile.ErrFrozen) || p.Valid() {
				rt.Fatalf("frozen=%v capability %q allowed=%v: permitted (%v)", frozen, capability, on, err)
			}
		default:
			if err != nil || !p.Valid() || p.Capability() != capability {
				rt.Fatalf("frozen=%v capability %q allowed=%v: refused (%v)", frozen, capability, on, err)
			}
		}
	})
}
