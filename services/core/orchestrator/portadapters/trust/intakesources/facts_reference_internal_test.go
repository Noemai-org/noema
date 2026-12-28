package intakesources

// A1095: a variable named after a Reference slot is bound to that slot's vocabulary value, so a pack can put what the person asked for in front of a rule. Nothing else is read from it.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
)

func TestAReferenceSlotBindsItsValueToTheVariableOfItsName(t *testing.T) {
	a := ask{variable: "wanted_kind", slot: "wanted_kind"}
	for name, raw := range map[string]string{
		"no status":       `{"type":"Reference","value":"second"}`,
		"status RESOLVED": `{"type":"Reference","value":"second","status":"RESOLVED"}`,
	} {
		got, err := slotFact(a, []byte(raw))
		if err != nil || got != predicate.Enum("second") {
			t.Errorf("%s: got %+v, %v; want the value as an enum", name, got, err)
		}
	}
}

func TestAReferenceSlotThatHasNoUsableValueIsRefused(t *testing.T) {
	a := ask{variable: "wanted_kind", slot: "wanted_kind"}
	for name, raw := range map[string]string{
		"no value":                   `{"type":"Reference"}`,
		"an empty value":             `{"type":"Reference","value":""}`,
		"a value that is not text":   `{"type":"Reference","value":3}`,
		"unresolved":                 `{"type":"Reference","value":"second","status":"UNRESOLVED"}`,
		"ambiguous":                  `{"type":"Reference","value":"second","status":"AMBIGUOUS"}`,
		"absent":                     `{"type":"Reference","value":"second","status":"ABSENT"}`,
		"a status of no contract":    `{"type":"Reference","value":"second","status":"MAYBE"}`,
		"another type with a value":  `{"type":"Quantity","value":"second"}`,
		"a Resource slot with value": `{"type":"Resource","value":"second"}`,
	} {
		if got, err := slotFact(a, []byte(raw)); !errors.Is(err, ErrIntent) || !got.IsNull() {
			t.Errorf("%s: got %+v, %v; want ErrIntent and no value", name, got, err)
		}
	}
}
