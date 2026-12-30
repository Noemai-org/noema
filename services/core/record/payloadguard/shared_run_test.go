package payloadguard_test

// CON-03 (A2224(b)); REQ-SEC-003, REQ-API-001, AGENT-13: SharedRun is the Go form of the shared digit guard of tools/contracts/digit_run.py, the rule the v2 majors of the public contracts
// hold at their free-text members: five digits of any script across separators, or ten digits joined by separators or ASCII commas. The five-digit rule is Mask's own definition.

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

func TestSharedRunRefusesWhatTheSharedGuardRefuses(t *testing.T) {
	for name, s := range map[string]string{
		"five ASCII digits":                      "ref 12345",
		"five digits across a space":             "ref 12 34 5",
		"five digits across a hyphen":            "ref 12-34-5",
		"five digits across a no-break space":    "ref 12\u00a034\u00a05",
		"five digits across a zero-width one":    "ref 12\u200b34\u200b5",
		"digits of another script":               "ref \u0662\u0661\u0664\u0664\u0665",
		"four ASCII and one other-script":        "ref 1234\u0665",
		"ten digits joined by commas":            "total 1,234,567,890",
		"sixteen digits in groups by commas":     "card 4111,1111,1111,1111",
		"ten digits joined by commas and dots":   "total 12,345.67,890",
		"ten digits of another script by commas": "\u0662\u0661\u0664,\u0662\u0661\u0664,\u0662\u0661\u0664,\u0665\u0666",
		"a date joins eight digits":              "at 07:12 on 2026-10-01",
	} {
		if !payloadguard.SharedRun(s) {
			t.Errorf("%s: %q was accepted", name, s)
		}
	}
}

func TestSharedRunLetsThroughWhatTheSharedGuardLetsThrough(t *testing.T) {
	for _, s := range []string{"", "no digits at all", "ending 2144", "UAA 20,000,000 at 07:12", "total 12,345", "1,234,567,89", "opt_1 and opt_2"} {
		if payloadguard.SharedRun(s) {
			t.Errorf("%q was refused", s)
		}
	}
}

// The shared guard's own verdict, from tools/contracts/digit_run.DIGIT_RUN, on 304 strings (seeded random strings over digits of two scripts, separators, commas, zero-width and combining
// characters): the Go form agrees on every one, so the two cannot drift unseen.
func TestSharedRunAgreesWithThePythonGuardOnItsVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/shared_run_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []struct {
			Text    string `json:"text"`
			Refused bool   `json:"refused"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Rows) != 304 {
		t.Fatalf("%d rows, %v", len(doc.Rows), err)
	}
	for _, r := range doc.Rows {
		if got := payloadguard.SharedRun(r.Text); got != r.Refused {
			t.Errorf("%q: SharedRun %v, the shared guard %v", r.Text, got, r.Refused)
		}
	}
}
