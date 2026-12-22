package candidaterank

// PCK-07 (A1049; INV-14, AGENT-16): the features are the pack's declaration. Any ids, any number of them, one comparator per declared kind; the Record names each value by the pack's own id,
// in the pack's order. The domain below is SYNTHETIC and is not any shipped pack's.

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func declared() Config {
	return Config{
		Features: []Feature{
			{ID: "volume", Kind: KindTolerance, WeightBP: 6000, ToleranceBP: 1000},
			{ID: "grade", Kind: KindCategorical, WeightBP: 4000},
		},
		FloorBP: 7000, MarginBP: 1000, MaxAboveFloor: 3, MaxRaw: 5,
	}
}

func TestDeclaredFeaturesRankByTheirKindsAndAreRecordedByTheirIds(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	grade, other := "a", "b"
	cand := func(id string, litres int64, g *string) Candidate {
		return Candidate{ID: id, OccurredAt: at, Values: map[string]Value{"volume": {Quantity: &Quantity{Minor: litres, Currency: "L"}}, "grade": {Label: g}}}
	}
	res, err := declared().Rank([]Candidate{cand("c_1", 1000, &grade), cand("c_2", 1050, &other)},
		Target{Wanted: map[string]Wanted{"volume": {Quantity: &Quantity{Minor: 1000, Currency: "L"}}, "grade": {Label: &grade}}}, Context{})
	if err != nil {
		t.Fatal(err)
	}
	if res.State != AutoResolved || res.ResolvedID != "c_1" || res.TopBP != 10000 || res.SecondBP != 3000 {
		t.Fatalf("got %+v", res)
	}
	got, err := json.Marshal(res.AuditPayload().Candidates[1].Features)
	if err != nil || string(got) != `{"volume_bp":5000,"grade_bp":0}` {
		t.Fatalf("recorded %s, %v", got, err)
	}
}

func TestADeclarationThatCannotBeUsedIsRefused(t *testing.T) {
	for name, change := range map[string]func(*Config){
		"no feature":           func(c *Config) { c.Features = nil },
		"an unknown kind":      func(c *Config) { c.Features[0].Kind = "fuzzy" },
		"a repeated id":        func(c *Config) { c.Features[1].ID = c.Features[0].ID },
		"an id with free text": func(c *Config) { c.Features[0].ID = "Volume now" },
		"weights short of one": func(c *Config) { c.Features[0].WeightBP = 5999 },
		"a negative weight":    func(c *Config) { c.Features[0].WeightBP, c.Features[1].WeightBP = -1, 10001 },
		"a negative tolerance": func(c *Config) { c.Features[0].ToleranceBP = -1 },
	} {
		c := declared()
		change(&c)
		if err := c.Validate(); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: got %v, want ErrConfig", name, err)
		}
	}
}
