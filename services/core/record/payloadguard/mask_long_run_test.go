package payloadguard_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

// REQ-AUD-003 (Masked), REQ-SEC-003, AGENTS section 7 (mask to the last four digits): the mask of a very long run of digits keeps exactly the last four and hides every other one, in time
// that does not grow faster than the run, and masking the result again changes nothing. All data is SYNTHETIC.
func TestAVeryLongRunOfDigitsKeepsItsLastFourAndNothingElse(t *testing.T) {
	for _, n := range []int{5, 64, 65, 1000, 20000} {
		run := strings.Repeat("7", n-4) + "1234"
		start := time.Now()
		got := payloadguard.Mask(run)
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("a run of %d digits took %v to mask", n, elapsed)
		}
		if want := strings.Repeat("*", n-4) + "1234"; got != want {
			t.Fatalf("a run of %d digits: masked to %d characters with %d stars; want %d stars then 1234", n, len(got), strings.Count(got, "*"), n-4)
		}
		if again := payloadguard.Mask(got); again != got {
			t.Fatalf("a run of %d digits: masking twice changed the string", n)
		}
	}
}

func TestALongRunInsideAReferenceOrBetweenWordsIsMaskedWhereItStands(t *testing.T) {
	long := strings.Repeat("9", 70)
	cases := map[string]string{
		"a reference of 70 digits":        "test.transaction:TX" + long + "8213",
		"between words":                   "account " + long + "8213 was debited",
		"two long runs":                   long + "1111 and " + long + "2222",
		"a run split by a thin space":     strings.Repeat("5", 40) + "\u2009" + strings.Repeat("6", 40),
		"a run of full-width digits":      strings.Repeat("\uff17", 80),
		"a run mixing two scripts":        strings.Repeat("3", 30) + strings.Repeat("\u0664", 30),
		"a run at the very end of a line": "ref " + long,
	}
	for name, in := range cases {
		out := payloadguard.Mask(in)
		if strings.Contains(out, strings.Repeat("9", 5)) || strings.Contains(out, strings.Repeat("5", 5)) {
			t.Errorf("%s: five digits of the run survived the mask", name)
		}
		body, _ := json.Marshal(map[string]any{"note": out})
		if err := payloadguard.Check(body); err != nil {
			t.Errorf("%s: the guard refuses the masked string: %v", name, err)
		}
	}
}
