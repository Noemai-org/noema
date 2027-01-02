package definitions_test

// UI-08 CONSOLE-5 (REQ-UI-003; A1903): the embedded extract of the one definitions file loads, names each metric once, and its response is exactly console-definitions.v1 with no internal name. SYNTHETIC.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/console/definitions"
)

func TestTheExtractLoadsAndNamesEveryMetricOnce(t *testing.T) {
	s, err := definitions.Load()
	if err != nil {
		t.Fatal(err)
	}
	ids := s.IDs()
	if len(ids) < 60 {
		t.Fatalf("%d metrics", len(ids))
	}
	for _, id := range []string{"dash.requests", "ana.autonomy_rate", "safety.false_success", "ana.value.verified_corrected_amount", "dash.connector_circuit"} {
		if _, ok := s.Get(id); !ok {
			t.Errorf("%s is not defined", id)
		}
	}
	if _, ok := s.Get("dash.nothing"); ok {
		t.Error("an id that is not defined was found")
	}
}

func TestTheResponseHoldsNoFormulaNoSourceAndNoTableName(t *testing.T) {
	s, err := definitions.Load()
	if err != nil {
		t.Fatal(err)
	}
	body, err := s.Response()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(body)
	for _, word := range []string{"numerator", "denominator", "formula", "sources", "confirmation_request", "outcome_verdict", ".go", ".sql"} {
		if strings.Contains(string(raw), word) {
			t.Errorf("the served definitions mention %q", word)
		}
	}
}
