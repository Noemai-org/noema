package candidaterank

// PLT-10 slice 1 (N6, N12 to N14; REQ-UND-001, INV-14, INV-21; plan v1.36): the comparators a pack's ranking features are made of, run against the shared comparator vectors
// (contracts/fixtures/comparator_vectors.json), which the Python suite (UND-19, services/model/tests) runs too. The five features the ranker computed before are these comparators with the pack's
// settings: their results are unchanged. All data is SYNTHETIC.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type cmpFile struct {
	Label string `json:"label"`
	Qty   []struct {
		Name   string `json:"name"`
		Wanted *struct {
			Minor    int64  `json:"minor"`
			Currency string `json:"currency"`
		} `json:"wanted"`
		Candidate struct {
			Minor    int64  `json:"minor"`
			Currency string `json:"currency"`
		} `json:"candidate"`
		ToleranceBP int64 `json:"tolerance_bp"`
		Want        int64 `json:"want_bp"`
	} `json:"quantity_tolerance"`
	Time []struct {
		Name   string `json:"name"`
		Window *struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"window"`
		At               string `json:"at"`
		ToleranceSeconds int64  `json:"tolerance_seconds"`
		Want             int64  `json:"want_bp"`
	} `json:"time_window"`
	Bool []struct {
		Name      string `json:"name"`
		Wanted    *bool  `json:"wanted"`
		Candidate *bool  `json:"candidate"`
		Want      int64  `json:"want_bp"`
	} `json:"boolean"`
	Enum []struct {
		Name      string  `json:"name"`
		Wanted    *string `json:"wanted"`
		Candidate *string `json:"candidate"`
		Want      int64   `json:"want_bp"`
	} `json:"enum_equality"`
}

func loadComparatorVectors(t *testing.T) cmpFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "fixtures", "comparator_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v cmpFile
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if v.Label != "SYNTHETIC" {
		t.Fatalf("the vectors are not labelled SYNTHETIC: %q", v.Label)
	}
	if len(v.Qty) == 0 || len(v.Time) == 0 || len(v.Bool) == 0 || len(v.Enum) == 0 {
		t.Fatal("a comparator has no vectors")
	}
	return v
}

func TestTheQuantityComparatorMatchesTheSharedVectors(t *testing.T) {
	for _, tc := range loadComparatorVectors(t).Qty {
		var wanted *Quantity
		if tc.Wanted != nil {
			wanted = &Quantity{Minor: tc.Wanted.Minor, Currency: tc.Wanted.Currency}
		}
		if got := QuantityTolerance(wanted, Quantity{Minor: tc.Candidate.Minor, Currency: tc.Candidate.Currency}, tc.ToleranceBP); got != tc.Want {
			t.Errorf("quantity %s: got %d bp, want %d", tc.Name, got, tc.Want)
		}
	}
}

func TestTheTimeWindowComparatorMatchesTheSharedVectors(t *testing.T) {
	for _, tc := range loadComparatorVectors(t).Time {
		var w *Window
		if tc.Window != nil {
			w = &Window{From: mustTime(t, tc.Window.From), To: mustTime(t, tc.Window.To)}
		}
		if got := TimeWindow(w, mustTime(t, tc.At), tc.ToleranceSeconds); got != tc.Want {
			t.Errorf("time window %s: got %d bp, want %d", tc.Name, got, tc.Want)
		}
	}
}

func TestTheBooleanComparatorMatchesTheSharedVectors(t *testing.T) {
	for _, tc := range loadComparatorVectors(t).Bool {
		if got := BooleanMatch(tc.Wanted, tc.Candidate); got != tc.Want {
			t.Errorf("boolean %s: got %d bp, want %d", tc.Name, got, tc.Want)
		}
	}
}

func TestTheEnumComparatorMatchesTheSharedVectors(t *testing.T) {
	for _, tc := range loadComparatorVectors(t).Enum {
		if got := EnumEquality(tc.Wanted, tc.Candidate); got != tc.Want {
			t.Errorf("enum %s: got %d bp, want %d", tc.Name, got, tc.Want)
		}
	}
}

// REQ-UND-001 "existing ranking results are unchanged": the five features of the ranker are these comparators with the pack's settings, so each feature function gives what its comparator gives, on every
// case of the earlier ranking vectors.
func TestTheFiveFeaturesAreTheComparatorsWithThePacksSettings(t *testing.T) {
	v := loadVectors(t)
	c := vecConfig(t, v)
	for _, tc := range v.AmountRamps {
		tgt := finTarget{HasAmount: tc.Wanted != nil, Currency: "NGN"}
		var wanted *Quantity
		if tc.Wanted != nil {
			tgt.AmountMinor = *tc.Wanted
			wanted = &Quantity{Minor: *tc.Wanted, Currency: "NGN"}
		}
		cand := finCandidate{ID: "cand_x", AmountMinor: tc.Candidate, Currency: "NGN"}
		if tc.CandidateCurrency != "" {
			cand.Currency = tc.CandidateCurrency
		}
		if got, want := QuantityTolerance(wanted, Quantity{Minor: cand.AmountMinor, Currency: cand.Currency}, c.AmountToleranceBP), c.AmountFeatureBP(tgt, cand); got != want {
			t.Errorf("amount %s: comparator %d, feature %d", tc.Name, got, want)
		}
	}
	for _, tc := range v.TemporalRamps {
		tgt := finTarget{HasWindow: !tc.NoWindow, From: mustTime(t, vecWindowFrom), To: mustTime(t, vecWindowTo)}
		var w *Window
		if !tc.NoWindow {
			w = &Window{From: tgt.From, To: tgt.To}
		}
		cand := finCandidate{ID: "cand_x", OccurredAt: mustTime(t, tc.OccurredAt)}
		if got, want := TimeWindow(w, cand.OccurredAt, c.TimeToleranceSeconds), c.TemporalFeatureBP(tgt, cand); got != want {
			t.Errorf("temporal %s: comparator %d, feature %d", tc.Name, got, want)
		}
	}
	for _, alias := range []bool{true, false} {
		a := alias
		if got, want := BooleanMatch(nil, &a), RelationshipFeatureBP(finCandidate{AliasMatch: alias}); got != want {
			t.Errorf("relationship %v: comparator %d, feature %d", alias, got, want)
		}
	}
	for _, tc := range []struct{ expected, direction string }{{"OUT", "OUT"}, {"OUT", "IN"}, {"", "OUT"}, {"", ""}} {
		var wanted *string
		if tc.expected != "" {
			e := tc.expected
			wanted = &e
		}
		d := tc.direction
		if got, want := EnumEquality(wanted, &d), TypeDirectionFeatureBP(finTarget{ExpectedDirection: tc.expected}, finCandidate{Direction: tc.direction}); got != want {
			t.Errorf("direction %q/%q: comparator %d, feature %d", tc.expected, tc.direction, got, want)
		}
	}
}

// INV-14: a comparator knows a kind of value and no vertical's field.
func TestTheComparatorsNameNoVerticalTerm(t *testing.T) {
	src, err := os.ReadFile("comparators.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"beneficiary", "payee", "recipient", "account", "transfer", "payment", "alias"} {
		if strings.Contains(strings.ToLower(string(src)), strings.ToLower(banned)) {
			t.Errorf("comparators.go names %q: a comparator is generic (INV-14)", banned)
		}
	}
}
