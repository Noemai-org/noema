package modes_test

// EXE-18, A1855, A2046 (REQ-TRU-017 acceptance; SoT v1.18 §39 "No silent downgrade"): GOVERNED needs a pack that declares a handoff and a destination the tenant chose. A refusal keeps the prior mode and
// says why. SYNTHETIC.

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func TestGovernedNeedsADeclaredHandoffAndAChosenDestination(t *testing.T) {
	for name, tc := range map[string]struct {
		step, destination bool
		want              modes.Code
	}{
		"neither":        {false, false, modes.CodeHandoffUndeclared},
		"no handoff":     {false, true, modes.CodeHandoffUndeclared},
		"no destination": {true, false, modes.CodeHandoffDestination},
		"both":           {true, true, ""},
	} {
		for class, basis := range map[string]modes.GovernedBasis{"synthetic": {Declaring: 1}, "real": realBasis()} { // evidence never stands in for a handoff, and nor does a synthetic tenant
			basis.HandoffDeclared, basis.HandoffDestination = tc.step, tc.destination
			c := modes.Context{Now: t0, Caps: open, RealStanding: true, SyntheticTenant: class == "synthetic", Governed: basis}
			for _, p := range []*modes.Config{nil, prior(3, true, modes.WriteAssisted)} {
				var exp int64
				if p != nil {
					exp = p.Version
				}
				o, err := modes.Decide(strong(), req(exp, true, modes.WriteGoverned), p, c)
				if modes.CodeOf(err) != tc.want || (tc.want != "" && o.Next != (modes.Config{})) {
					t.Errorf("%s, %s, prior %v: %+v %v, want %q", name, class, p != nil, o, err, tc.want)
				}
			}
		}
	}
}

// Property: without the two facts nothing but GOVERNED is refused for them, and lowering out of GOVERNED never needs them.
func TestNoOtherModeAsksForAHandoff(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		c := modes.Context{Now: t0, Caps: open, RealStanding: true, AssistedOpen: true, SyntheticTenant: rapid.Bool().Draw(t, "synthetic")}
		from := rapid.SampledFrom([]modes.WriteMode{modes.WriteOff, modes.WriteShadow, modes.WriteAssisted, modes.WriteGoverned}).Draw(t, "from")
		to := rapid.SampledFrom([]modes.WriteMode{modes.WriteOff, modes.WriteShadow, modes.WriteAssisted}).Draw(t, "to")
		_, err := modes.Decide(strong(), req(2, true, to), prior(2, true, from), c)
		if code := modes.CodeOf(err); code == modes.CodeHandoffUndeclared || code == modes.CodeHandoffDestination || (from != to && err != nil) {
			t.Fatalf("%s to %s: %v", from, to, err)
		}
	})
}
