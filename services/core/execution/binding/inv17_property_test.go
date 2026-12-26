package binding_test

// TST-03 (REQ-TST-002, PERD 45.2): INV-17 as a property. For any bound values and any fresh values, revalidation names exactly the reads that changed, and a read that is missing,
// unbound or not equal to the grant is a change, never a pass. A grant therefore survives only an unchanged world. Data is SYNTHETIC.

import (
	"slices"
	"testing"

	"pgregory.net/rapid"
)

func TestINV17EveryChangeToARevalidatedFactIsNamedAndNothingElseIs(t *testing.T) {
	value := rapid.SampledFrom([]string{"OPEN", "ROUTED", "CLOSED", "v1", "v2", ""})
	rapid.Check(t, func(rt *rapid.T) {
		bound := map[string][]string{}
		fresh := map[string]string{}
		for _, fact := range []string{"state", "version"} {
			if rapid.Bool().Draw(rt, "bound "+fact) {
				bound[fact] = rapid.SliceOfNDistinct(value, 1, 3, func(s string) string { return s }).Draw(rt, "set "+fact)
			}
			if rapid.Bool().Draw(rt, "fresh "+fact) {
				fresh[fact] = value.Draw(rt, "value "+fact)
			}
		}
		var want []string
		for _, fact := range []string{"state", "version"} {
			set, hasBound := bound[fact]
			v, hasFresh := fresh[fact]
			ok := hasBound && hasFresh && slices.Contains(set, v)
			if fact == "version" {
				ok = ok && len(set) == 1
			}
			if !ok {
				want = append(want, fact)
			}
		}
		got, err := table(t).Revalidate("x.cap.alpha", bound, fresh)
		if err != nil || !slices.Equal(got, want) {
			rt.Fatalf("bound %v fresh %v: got %v (%v), want %v", bound, fresh, got, err, want)
		}
	})
}
