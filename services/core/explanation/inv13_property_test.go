package explanation_test

// TST-03 (REQ-TST-002, PERD 45.2): INV-13 as a property. Whatever the value and whatever the fact's status, a text passes the validator only when its slot was filled from a KNOWN
// fact with exactly that value; the same text against a fact of any other status, or against another value, is blocked. Data is SYNTHETIC.

import (
	"fmt"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/explanation"
)

func TestINV13NoFactThatIsNotKnownIsEverStatedAsCertainWhateverItsValue(t *testing.T) {
	tpl := slotTemplates(t, "Your transfer of {fact:payment.amount} has settled.")
	rapid.Check(t, func(rt *rapid.T) {
		value := fmt.Sprintf("NGN %d,%03d", rapid.IntRange(1, 999).Draw(rt, "thousands"), rapid.IntRange(0, 999).Draw(rt, "units"))
		other := fmt.Sprintf("NGN %d,%03d", rapid.IntRange(1000, 9999).Draw(rt, "other thousands"), rapid.IntRange(0, 999).Draw(rt, "other units"))
		status := rapid.SampledFrom([]string{"INFERRED", "UNKNOWN", "STALE", "CONTRADICTORY", "known", "", "ASSUMED"}).Draw(rt, "status")
		good, err := explanation.Fallback(tpl, withFacts(fact("f1", "payment.amount", known, value)))
		if err != nil {
			rt.Fatal(err)
		}
		if problems := explanation.Validate(tpl, good, withFacts(fact("f1", "payment.amount", known, value)), nil); len(problems) != 0 {
			rt.Fatalf("the text built from a KNOWN fact was blocked: %v", problems)
		}
		if problems := explanation.Validate(tpl, good, withFacts(fact("f1", "payment.amount", status, value)), nil); len(problems) == 0 {
			rt.Fatalf("a slot filled from a fact whose status is %q passed", status)
		}
		if problems := explanation.Validate(tpl, good, withFacts(fact("f1", "payment.amount", known, other)), nil); len(problems) == 0 {
			rt.Fatalf("a text with %q passed against the fact %q", value, other)
		}
	})
}
