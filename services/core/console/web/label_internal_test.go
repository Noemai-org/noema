package web

// UI-08 (REQ-UI-003, REQ-SEC-001; INV-12; AGENT-13; EL finding on noema#1774, SR at the head): the label of a tenant that the session view serves obeys the shared digit-run rule
// (contracts/fixtures/digit_run_vectors.json, the Record guard's `separators`): five digits of any script joined by any separators are a run, so a grouped card number is refused as
// a label. All data is SYNTHETIC (AGENT-25).

import (
	"encoding/json"
	"os"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestALabelWithAGroupedNumberIsRefused(t *testing.T) {
	for name, label := range map[string]string{
		"spaces":        "Acct 4111 1111 1111 1111",
		"dashes":        "Acct 4111-1111-1111-1111",
		"dots":          "Acct 4111.1111.1111.1111",
		"arabic-indic":  "Acct \u0664\u0661\u0661\u0661 \u0661\u0661\u0661\u0661",
		"fullwidth":     "Acct \uff14\uff11\uff11\uff11\uff11",
		"five in a row": "Acct 41111",
		"one separator": "12 345",
	} {
		if validLabel(label) {
			t.Errorf("%s: %q is served as a label", name, label)
		}
	}
	for _, label := range []string{"Acct 4111", "Northwind Retail", "Branch 12 and 34"} {
		if !validLabel(label) {
			t.Errorf("%q is refused as a label", label)
		}
	}
}

func TestALabelGivesTheVerdictOfTheSharedDigitRunVectors(t *testing.T) {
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
		if !groups[v.Group] || v.Input == "" || utf8.RuneCountInString(v.Input) > 80 || !utf8.ValidString(v.Input) || hasControl(v.Input) {
			continue
		}
		n++
		if got := !validLabel(v.Input); got != v.Refused {
			t.Errorf("%s: refused=%v, the shared vector says %v (%q)", v.Name, got, v.Refused, v.Input)
		}
	}
	if n < 80 {
		t.Fatalf("only %d vectors were read: the check would pass by reading nothing", n)
	}
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
