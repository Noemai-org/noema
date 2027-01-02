package ownedsubject_test

// TST-03 (REQ-TST-002, PERD 45.2): INV-19 as a property. A list that lacks the target says "not owned" (false, no error), a failed read is an error and never false, and a
// present target is owned only when the read succeeded: absence of a fact is never read from a failure. Data is SYNTHETIC.

import (
	"errors"
	"testing"

	"pgregory.net/rapid"
)

func TestINV19AFailedReadIsNeverReadAsNotOwnedAndAnAbsentTargetIsNeverAnError(t *testing.T) {
	ref := rapid.StringMatching(`v\.thing:[A-Z][0-9]{1,3}`)
	rapid.Check(t, func(rt *rapid.T) {
		refs := rapid.SliceOfN(ref, 0, 6).Draw(rt, "held")
		target := rapid.OneOf(ref, rapid.SampledFrom(append([]string{"v.thing:Z0"}, refs...))).Draw(rt, "target")
		failed := rapid.Bool().Draw(rt, "read fails")
		h := &holder{refs: refs}
		if failed {
			h.err = errors.New("the list could not be read")
		}
		owned, err := build(t, h).OwnsTarget(ctx(t), tenant, principal, intent(target))
		held := false
		for _, r := range refs {
			held = held || r == target
		}
		switch {
		case failed:
			if err == nil || owned {
				rt.Fatalf("a failed read gave owned=%v err=%v", owned, err)
			}
		default:
			if err != nil || owned != held {
				rt.Fatalf("target %q held=%v gave owned=%v err=%v", target, held, owned, err)
			}
		}
	})
}
