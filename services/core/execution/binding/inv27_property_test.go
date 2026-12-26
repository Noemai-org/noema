package binding_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-27 as a property over the real binding.Revalidate. A version the target holds counts as unchanged only when it is the one version the
// grant bound: any other version, a missing one, or a grant that bound more than one version is named as changed, so the write is aborted. Data is SYNTHETIC.

import (
	"testing"

	"pgregory.net/rapid"
)

func TestINV27AnyTargetVersionOtherThanTheSingleBoundOneIsChanged(t *testing.T) {
	version := rapid.SampledFrom([]string{"v_1", "v_2", "v_3", "v_4"})
	rapid.Check(t, func(rt *rapid.T) {
		set := rapid.SliceOfNDistinct(version, 1, 3, func(s string) string { return s }).Draw(rt, "bound versions")
		held := version.Draw(rt, "held version")
		changed, err := table(t).Revalidate("x.cap.alpha", map[string][]string{"state": {"OPEN"}, "version": set}, map[string]string{"state": "OPEN", "version": held})
		if err != nil {
			rt.Fatal(err)
		}
		want := len(set) != 1 || set[0] != held
		if got := len(changed) == 1 && changed[0] == "version"; got != want || (!want && len(changed) != 0) {
			rt.Fatalf("bound %v held %q: changed %v, want a change=%v", set, held, changed, want)
		}
	})
}
