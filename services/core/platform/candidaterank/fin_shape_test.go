package candidaterank

// PCK-07: the suites written against the first pack's five features keep their cases and assertions. This file is how they now build them: as a declaration of five features, ids as that
// pack declares them (TestThePacksOwnThresholdsAreTheOnesTheVectorsUse compares the declaration with the pack's own file). Test data only; the package itself names no feature.

import "time"

type Weights struct {
	AmountBP, RecipientBP, TemporalBP, RelationshipBP, TypeDirectionBP int64
}

type finConfig struct {
	Weights              Weights
	FloorBP              int64
	MarginBP             int64
	MaxAboveFloor        int
	AmountToleranceBP    int64
	TimeToleranceSeconds int64
	MaxRaw               int
}

func (c finConfig) real() Config {
	w := c.Weights
	return Config{
		Features: []Feature{
			{ID: "amount", Kind: KindTolerance, WeightBP: w.AmountBP, ToleranceBP: c.AmountToleranceBP},
			{ID: "recipient", Kind: KindAlias, WeightBP: w.RecipientBP},
			{ID: "temporal", Kind: KindTemporal, WeightBP: w.TemporalBP, ToleranceSeconds: c.TimeToleranceSeconds},
			{ID: "relationship", Kind: KindExact, WeightBP: w.RelationshipBP},
			{ID: "type_direction", Kind: KindCategorical, WeightBP: w.TypeDirectionBP},
		},
		FloorBP: c.FloorBP, MarginBP: c.MarginBP, MaxAboveFloor: c.MaxAboveFloor, MaxRaw: c.MaxRaw,
	}
}

type finCandidate struct {
	ID          string
	AmountMinor int64
	Currency    string
	OccurredAt  time.Time
	RecipientBP int64
	AliasMatch  bool
	Direction   string
	ResourceRef string
}

func (c finCandidate) real() Candidate {
	alias, direction := c.AliasMatch, c.Direction
	return Candidate{ID: c.ID, OccurredAt: c.OccurredAt, ResourceRef: c.ResourceRef, Values: map[string]Value{
		"amount":         {Quantity: &Quantity{Minor: c.AmountMinor, Currency: c.Currency}},
		"recipient":      {ShareBP: c.RecipientBP},
		"temporal":       {Instant: c.OccurredAt},
		"relationship":   {Flag: &alias},
		"type_direction": {Label: &direction},
	}}
}

type finTarget struct {
	HasAmount         bool
	AmountMinor       int64
	Currency          string
	HasWindow         bool
	From, To          time.Time
	ExpectedDirection string
}

func (t finTarget) real() Target {
	wanted := map[string]Wanted{}
	if t.HasAmount {
		wanted["amount"] = Wanted{Quantity: &Quantity{Minor: t.AmountMinor, Currency: t.Currency}}
	}
	if t.HasWindow {
		wanted["temporal"] = Wanted{Window: &Window{From: t.From, To: t.To}}
	}
	if t.ExpectedDirection != "" {
		direction := t.ExpectedDirection
		wanted["type_direction"] = Wanted{Label: &direction}
	}
	return Target{Wanted: wanted}
}

type finFeatures struct {
	AmountBP, RecipientBP, TemporalBP, RelationshipBP, TypeDirectionBP int64
}

func finOf(values []FeatureValue) finFeatures {
	f := Features(values)
	return finFeatures{AmountBP: f.Of("amount"), RecipientBP: f.Of("recipient"), TemporalBP: f.Of("temporal"), RelationshipBP: f.Of("relationship"), TypeDirectionBP: f.Of("type_direction")}
}

func (c finConfig) Validate() error { return c.real().Validate() }

func (c finConfig) Rank(cands []finCandidate, t finTarget, ctx Context) (Resolution, error) {
	var real []Candidate
	for _, cand := range cands {
		real = append(real, cand.real())
	}
	return c.real().Rank(real, t.real(), ctx)
}

func (c finConfig) ScoreBP(f finFeatures) int64 {
	return c.real().ScoreBP(Features{{"amount", f.AmountBP}, {"recipient", f.RecipientBP}, {"temporal", f.TemporalBP}, {"relationship", f.RelationshipBP}, {"type_direction", f.TypeDirectionBP}})
}

func (c finConfig) feature(t finTarget, cand finCandidate, id string) int64 {
	return c.real().FeaturesOf(t.real(), cand.real()).Of(id)
}

func (c finConfig) AmountFeatureBP(t finTarget, cand finCandidate) int64 {
	return c.feature(t, cand, "amount")
}

func (c finConfig) TemporalFeatureBP(t finTarget, cand finCandidate) int64 {
	return c.feature(t, cand, "temporal")
}

func RelationshipFeatureBP(cand finCandidate) int64 {
	return finConfig{}.feature(finTarget{}, cand, "relationship")
}

func TypeDirectionFeatureBP(t finTarget, cand finCandidate) int64 {
	return finConfig{}.feature(t, cand, "type_direction")
}
