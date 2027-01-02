package slotkey_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-31 (the slot key half) as a property. The key of an effect slot is a function of the slot family and the subject only, and two different pairs never meet at
// one key, so two capabilities that correct the same original share a key and no other pair can collide with it. The unique constraint in the spend transaction and the cap on verified corrections are
// not proved here. Data is SYNTHETIC.

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/platform/slotkey"
)

func TestINV31TheSlotKeyIsAFunctionOfTheFamilyAndTheSubjectAndNoTwoDifferentPairsShareIt(t *testing.T) {
	part := rapid.StringMatching(`[ab]{1,3}`)
	rapid.Check(t, func(rt *rapid.T) {
		f1, s1 := part.Draw(rt, "family 1"), part.Draw(rt, "subject 1")
		f2, s2 := part.Draw(rt, "family 2"), part.Draw(rt, "subject 2")
		k1, err1 := slotkey.Derive(f1, s1)
		k2, err2 := slotkey.Derive(f2, s2)
		if err1 != nil || err2 != nil {
			rt.Fatalf("valid pairs refused: %v %v", err1, err2)
		}
		if again, _ := slotkey.Derive(f1, s1); again != k1 {
			rt.Fatalf("the key of (%q, %q) changed: %q then %q", f1, s1, k1, again)
		}
		if (f1 != f2 || s1 != s2) && k1 == k2 {
			rt.Fatalf("pairs (%q, %q) and (%q, %q) share the key %q", f1, s1, f2, s2, k1)
		}
		if strings.Count(k1, ":") < 1 {
			rt.Fatalf("key %q lost its separator", k1)
		}
	})
}
