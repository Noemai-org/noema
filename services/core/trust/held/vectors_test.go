package held_test

import (
	"encoding/json"
	"os"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/trust/held"
)

// AGENT-13: the digit-run rule restated here gives the verdict of the shared vectors, so it cannot drift from the Record guard, the model service's redactor and the UI.
func TestTheDigitRunRuleGivesTheVerdictOfTheSharedVectors(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/fixtures/digit_run_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Vectors []struct {
			Name    string `json:"name"`
			Group   string `json:"group"`
			Input   string `json:"input"`
			Refused bool   `json:"refused"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	groups := map[string]bool{"length": true, "ends_a_run": true, "scripts": true, "separator_joins": true, "separators_in_a_row": true}
	n := 0
	for _, v := range doc.Vectors {
		if !groups[v.Group] || v.Input == "" || !utf8.ValidString(v.Input) {
			continue
		}
		skip := false
		for _, r := range v.Input {
			skip = skip || unicode.IsControl(r)
		}
		if skip {
			continue
		}
		n++
		if got := held.HasDigitRun(v.Input); got != v.Refused {
			t.Errorf("%s: refused=%v, the shared vector says %v (%q)", v.Name, got, v.Refused, v.Input)
		}
	}
	if n < 80 {
		t.Fatalf("only %d vectors were read: the check would pass by reading nothing", n)
	}
}
