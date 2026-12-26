package modes_test

// TRU-21 (REQ-TRU-017; SoT v1.18 §39 "Mode is capped by pack, connector qualification tier and Trust policy"): the effective mode is the minimum of the request and every cap.

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func anyMode() *rapid.Generator[modes.Mode] {
	return rapid.SampledFrom([]modes.Mode{modes.Off, modes.Read, modes.Shadow, modes.Assisted, modes.Governed})
}

// REQ-TRU-017 property: the effective mode never exceeds the request or any cap, and equals the lowest of them.
func TestEffectiveNeverExceedsAnyCap(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		req := anyMode().Draw(t, "requested")
		caps := modes.Caps{Pack: anyMode().Draw(t, "pack"), Tier: anyMode().Draw(t, "tier"), Policy: anyMode().Draw(t, "policy")}
		got, _ := modes.Effective(req, caps)
		for name, c := range map[string]modes.Mode{"request": req, "pack": caps.Pack, "tier": caps.Tier, "policy": caps.Policy} {
			if got > c {
				t.Fatalf("effective %s exceeds the %s %s", got, name, c)
			}
		}
		low := req
		for _, c := range []modes.Mode{caps.Pack, caps.Tier, caps.Policy} {
			low = min(low, c)
		}
		if got != low {
			t.Fatalf("effective %s, the lowest is %s", got, low)
		}
	})
}

// REQ-TRU-017 property (monotone): raising a cap or the request never lowers the effective mode, and lowering never raises it.
func TestEffectiveIsMonotone(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		req := anyMode().Draw(t, "requested")
		caps := modes.Caps{Pack: anyMode().Draw(t, "pack"), Tier: anyMode().Draw(t, "tier"), Policy: anyMode().Draw(t, "policy")}
		higher := anyMode().Draw(t, "higher")
		base, _ := modes.Effective(req, caps)
		for name, c2 := range map[string]modes.Caps{
			"pack":   {Pack: max(caps.Pack, higher), Tier: caps.Tier, Policy: caps.Policy},
			"tier":   {Pack: caps.Pack, Tier: max(caps.Tier, higher), Policy: caps.Policy},
			"policy": {Pack: caps.Pack, Tier: caps.Tier, Policy: max(caps.Policy, higher)},
		} {
			if up, _ := modes.Effective(req, c2); up < base {
				t.Fatalf("raising the %s cap lowered %s to %s", name, base, up)
			}
		}
		if up, _ := modes.Effective(max(req, higher), caps); up < base {
			t.Fatalf("raising the request lowered %s to %s", base, up)
		}
	})
}

// REQ-TRU-017 (fail closed): a cap that is not given is OFF, so a zero Caps allows nothing, and no cap is ever read as "no limit".
func TestAnAbsentCapAllowsNothing(t *testing.T) {
	if got, by := modes.Effective(modes.Governed, modes.Caps{}); got != modes.Off || len(by) != 3 {
		t.Errorf("zero caps: %s capped by %v", got, by)
	}
	full := modes.Caps{Pack: modes.Governed, Tier: modes.Governed, Policy: modes.Governed}
	for _, drop := range []func(c modes.Caps) modes.Caps{
		func(c modes.Caps) modes.Caps { c.Pack = 0; return c },
		func(c modes.Caps) modes.Caps { c.Tier = 0; return c },
		func(c modes.Caps) modes.Caps { c.Policy = 0; return c },
	} {
		if got, _ := modes.Effective(modes.Governed, drop(full)); got != modes.Off {
			t.Errorf("one cap missing: %s", got)
		}
	}
	if got, by := modes.Effective(modes.Governed, full); got != modes.Governed || len(by) != 0 {
		t.Errorf("all caps open: %s capped by %v", got, by)
	}
}

// REQ-TRU-017: a cap is never silent. Every cap below the request is named, in a fixed order.
func TestEveryCapThatHeldItDownIsNamed(t *testing.T) {
	got, by := modes.Effective(modes.Governed, modes.Caps{Pack: modes.Assisted, Tier: modes.Shadow, Policy: modes.Governed})
	if got != modes.Shadow || len(by) != 2 || by[0] != modes.CapPack || by[1] != modes.CapTier {
		t.Errorf("%s capped by %v, want SHADOW by [PACK TIER]", got, by)
	}
	if got, by := modes.Effective(modes.Shadow, modes.Caps{Pack: modes.Shadow, Tier: modes.Governed, Policy: modes.Governed}); got != modes.Shadow || len(by) != 0 {
		t.Errorf("a cap equal to the request is not a cap on it: %s %v", got, by)
	}
	if got, _ := modes.Effective(modes.Mode(99), modes.Caps{Pack: modes.Governed, Tier: modes.Governed, Policy: modes.Governed}); got != modes.Off {
		t.Errorf("an unknown request is %s", got)
	}
}

// REQ-TRU-017, REQ-EXE-010 (the connector tier gate): tier A is autonomous, B writes only after a recorded approval, C never dispatches; a missing, expired or unknown qualification allows no write.
// The write-free modes need no connector write, so SHADOW is the most any of those allows.
func TestTheTierCapFollowsTheTierGate(t *testing.T) {
	for _, c := range []struct {
		tier    string
		current bool
		want    modes.Mode
	}{
		{"A", true, modes.Governed}, {"B", true, modes.Assisted}, {"C", true, modes.Shadow},
		{"A", false, modes.Shadow}, {"B", false, modes.Shadow}, {"", true, modes.Shadow}, {"D", true, modes.Shadow}, {"a", true, modes.Shadow},
	} {
		if got := modes.TierCap(c.tier, c.current); got != c.want {
			t.Errorf("tier %q current=%v: %s, want %s", c.tier, c.current, got, c.want)
		}
	}
}
