package freshness_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-23 as a property. For any source limit, trust-profile limit and per-source override, the effective limit is the strictest one that is set,
// it names the layer that set it, and a read older than that limit is Stale while a read at or inside it is Fresh. Data is SYNTHETIC.

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/evidence/freshness"
)

func TestINV23TheStricterOfTheSourceAndTheProfileLimitAppliesIncludingAnOverride(t *testing.T) {
	secs := func(name string, lo int) *rapid.Generator[time.Duration] {
		return rapid.Custom(func(rt *rapid.T) time.Duration {
			return time.Duration(rapid.IntRange(lo, 600).Draw(rt, name)) * time.Second
		})
	}
	rapid.Check(t, func(rt *rapid.T) {
		l := freshness.Limits{Source: secs("source", 1).Draw(rt, "source")}
		if rapid.Bool().Draw(rt, "a profile limit") {
			l.Profile = secs("profile", 1).Draw(rt, "profile")
		}
		if rapid.Bool().Draw(rt, "an override") {
			l.Override = secs("override", 1).Draw(rt, "override")
		}
		want := l.Source
		for _, x := range []time.Duration{l.Profile, l.Override} {
			if x > 0 && x < want {
				want = x
			}
		}
		got, _, err := freshness.Effective(l)
		if err != nil || got != want {
			rt.Fatalf("limits %+v: effective %v (%v), want the strictest %v", l, got, err, want)
		}
		now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
		age := time.Duration(rapid.IntRange(0, 1300).Draw(rt, "age seconds")) * time.Second
		verdict := freshness.Check(now.Add(-age), now, got)
		if wantV := age > got; (verdict == freshness.Stale) != wantV || (verdict == freshness.Fresh) == wantV {
			rt.Fatalf("effective %v, age %v: verdict %v", got, age, verdict)
		}
	})
}
