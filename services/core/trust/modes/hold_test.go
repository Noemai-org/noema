package modes_test

// EXE-18 (A2121 (a); REQ-TRU-017; SoT §39 "No silent downgrade"): which setting is held, and that each hold has a reference of its own. SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func TestOnlyAGovernedSettingInForceIsHeldAndOnlyWhenNothingElseHoldsIt(t *testing.T) {
	held := modes.Caps{Pack: modes.Assisted, Tier: modes.Governed, Policy: modes.Governed, Hold: modes.HoldNoDestination, PackVersion: "tst@1.0.0"}
	free, tier, policy := held, held, held
	free.Hold, tier.Tier, policy.Policy = "", modes.Assisted, modes.Assisted
	over := prior(3, true, modes.WriteGoverned)
	over.Window.NotAfter = t0
	for name, c := range map[string]struct {
		cfg  *modes.Config
		caps modes.Caps
		want bool
	}{
		"GOVERNED": {prior(3, true, modes.WriteGoverned), held, true}, "no setting": {nil, held, false}, "ASSISTED": {prior(3, true, modes.WriteAssisted), held, false}, "SHADOW": {prior(3, true, modes.WriteShadow), held, false},
		"its window is over": {over, held, false}, "no hold": {prior(3, true, modes.WriteGoverned), free, false}, "the tier holds it": {prior(3, true, modes.WriteGoverned), tier, false},
		"policy holds it": {prior(3, true, modes.WriteGoverned), policy, false},
	} {
		h, ok := modes.HeldFrom(c.cfg, c.caps, t0)
		if ok != c.want || ok != (h != modes.Held{}) {
			t.Errorf("%s: %+v %v, want %v", name, h, ok, c.want)
		}
		if ok && (h.CapabilityID != c.cfg.CapabilityID || h.ConfigVersion != 3 || h.Reason != modes.HoldNoDestination || h.PackVersion != "tst@1.0.0") {
			t.Errorf("%s: %+v", name, h)
		}
	}
}

func TestEachHoldHasAReferenceOfItsOwn(t *testing.T) {
	base := modes.Held{CapabilityID: "tst.cap.a", ConfigVersion: 1, Reason: modes.HoldNoHandoff, PackVersion: "tst@1.0.0"}
	seen := map[string]modes.Held{base.Ref(): base}
	for _, change := range []func(*modes.Held){
		func(h *modes.Held) { h.CapabilityID = "tst.cap.b" }, func(h *modes.Held) { h.ConfigVersion = 2 }, func(h *modes.Held) { h.Reason = modes.HoldNoDestination }, func(h *modes.Held) { h.PackVersion = "tst@1.0.1" },
	} {
		h := base
		change(&h)
		if was, ok := seen[h.Ref()]; ok {
			t.Errorf("%+v and %+v have one reference", was, h)
		}
		seen[h.Ref()] = h
	}
	if base.Ref() != base.Ref() || len(base.Ref()) != len("hold_")+64 {
		t.Error(base.Ref())
	}
}
