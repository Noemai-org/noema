package ranker_test

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/ranker"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
)

// The weights and tolerances below are TEST values (SYNTHETIC), the adopted ones of PERD REQ-AMB-003; the ranker holds none of its own (INV-14, AGENT-16).
const packJSON = `{"understanding":{"ranking":{"features":[{"id":"amount","kind":"tolerance","field":"amount_minor","weight":"0.35","tolerance_ratio":"0.01","unit_field":"currency"},{"id":"recipient","kind":"alias","field":"counterparty","weight":"0.25"},{"id":"temporal","kind":"temporal","field":"occurred_at","weight":"0.20","tolerance_seconds":7200},{"id":"relationship","kind":"exact","field":"known_party","weight":"0.10"},{"id":"type_direction","kind":"categorical","field":"direction","weight":"0.10"}]}}}`

var t0 = time.Date(2026, 11, 18, 9, 30, 0, 0, time.UTC)

func row(id string, amount int64, at time.Time, num, den int64, alias bool) contracts.CandidatesResponseV3Candidate {
	c := fieldstest.V3(contracts.CandidatesResponseV2Candidate{CandidateId: id, AmountMinor: contracts.MoneyV1MinorAmount(amount), Currency: "UAA", OccurredAt: contracts.CommonV1Timestamp(at.Format(time.RFC3339)),
		CounterpartyRef: "cp_1", RecipientMatch: contracts.CandidatesResponseV2CandidateRecipientMatch{Numerator: num, Denominator: den}})
	known := contracts.CandidatesResponseV3Attribute{Key: "known_party", ValueType: contracts.CandidatesResponseV3AttributeValueTypeBOOLEAN, Value: contracts.CandidatesResponseV3AttributeValue(strconv.FormatBool(alias))}
	c.Attributes = append(c.Attributes, known)
	return c
}

func terms() trustport.CandidateSearch {
	return trustport.CandidateSearch{From: t0.Add(-time.Hour), To: t0.Add(time.Hour), HasAmount: true, AmountMinor: 100000, Unit: "UAA", CounterpartySurface: "ada"}
}

// REQ-AMB-003: an exact match on amount, recipient, window and relationship scores the sum of those weights; the expected direction is not given, so it scores 0 (a feature with nothing to
// compare can only lower a score).
func TestAnExactCandidateScoresTheSumOfItsFeaturesWeights(t *testing.T) {
	r, err := ranker.New([]byte(packJSON))
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Rank(context.Background(), terms(), []contracts.CandidatesResponseV3Candidate{row("cand_1", 100000, t0, 1, 1, true)})
	if err != nil || len(got) != 1 || got[0].ScoreBP != 9000 {
		t.Fatalf("scores %v, err %v; want 9000 bp (0.35+0.25+0.20+0.10)", got, err)
	}
}

// Codex P2 on noema#1467 (ranker.go:126), REQ-AMB-003: a node's declared expected value for an attribute is the wanted label of the categorical feature that reads it. Without it the feature
// scores 0 for every candidate; with it a candidate that has the value scores the feature's weight and one that has another value scores 0.
func TestADeclaredExpectedValueReachesTheCategoricalFeature(t *testing.T) {
	r, err := ranker.New([]byte(packJSON))
	if err != nil {
		t.Fatal(err)
	}
	unit := terms().Unit
	cand := func(id, direction string) contracts.CandidatesResponseV3Candidate {
		return fieldstest.V3(contracts.CandidatesResponseV2Candidate{CandidateId: id, AmountMinor: 100000, Currency: contracts.MoneyV1CurrencyCode(unit), Direction: contracts.CandidatesResponseV2CandidateDirection(direction),
			OccurredAt: contracts.CommonV1Timestamp(t0.Format(time.RFC3339)), CounterpartyRef: "cp_1"})
	}
	rows := []contracts.CandidatesResponseV3Candidate{cand("cand_out", "OUTGOING"), cand("cand_in", "INCOMING")}
	none, err := r.Rank(context.Background(), terms(), rows)
	if err != nil || none[0].ScoreBP != none[1].ScoreBP {
		t.Fatalf("no expected value: scores %v, err %v; want equal", none, err)
	}
	want := terms()
	want.Expected = map[string]string{"direction": "OUTGOING"}
	got, err := r.Rank(context.Background(), want, rows)
	if err != nil || got[0].ScoreBP-got[1].ScoreBP != 1000 || got[0].ScoreBP != none[0].ScoreBP+1000 {
		t.Fatalf("scores %v (without: %v), err %v; want the expected direction to add the feature's 1000 bp and the other to add nothing", got, none, err)
	}
}

// The amount feature falls in a straight line to 0 at the tolerance; the temporal one over the pack's seconds; both round the score DOWN.
func TestTheRampsAreExactAndRoundDown(t *testing.T) {
	r, _ := ranker.New([]byte(packJSON))
	half := row("cand_h", 100500, t0, 0, 1, false) // half the tolerance of 1%: amount 0.5
	late := row("cand_l", 100000, t0.Add(time.Hour+3600*time.Second), 0, 1, false)
	got, err := r.Rank(context.Background(), terms(), []contracts.CandidatesResponseV3Candidate{half, late})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].ScoreBP != 1750+2000 { // amount 0.35*0.5, temporal inside 0.20
		t.Errorf("half-tolerance score %d, want 3750", got[0].ScoreBP)
	}
	if got[1].ScoreBP != 3500+1000 { // amount 0.35, temporal 0.20 * (1 - 3600/7200)
		t.Errorf("late score %d, want 4500", got[1].ScoreBP)
	}
}

// A feature with nothing to compare scores 0: no amount, a currency that differs, no surface, no window.
func TestAFeatureWithNothingToCompareScoresZero(t *testing.T) {
	r, _ := ranker.New([]byte(packJSON))
	got, _ := r.Rank(context.Background(), trustport.CandidateSearch{}, []contracts.CandidatesResponseV3Candidate{row("cand_1", 100000, t0, 1, 1, false)})
	if got[0].ScoreBP != 0 {
		t.Errorf("score %d, want 0", got[0].ScoreBP)
	}
	other := terms()
	other.Unit = "USD"
	got, _ = r.Rank(context.Background(), other, []contracts.CandidatesResponseV3Candidate{row("cand_1", 100000, t0, 0, 1, false)})
	if got[0].ScoreBP != 2000 { // temporal only
		t.Errorf("currency mismatch score %d, want 2000", got[0].ScoreBP)
	}
}

// INV-21: the same input gives the same scores, in the order of the rows.
func TestTheSameInputGivesTheSameScores(t *testing.T) {
	r, _ := ranker.New([]byte(packJSON))
	rows := []contracts.CandidatesResponseV3Candidate{row("cand_1", 100500, t0, 1, 3, true), row("cand_2", 99000, t0.Add(-5*time.Hour), 2, 3, false)}
	first, _ := r.Rank(context.Background(), terms(), rows)
	for i := 0; i < 1000; i++ {
		again, _ := r.Rank(context.Background(), terms(), rows)
		if again[0] != first[0] || again[1] != first[1] {
			t.Fatalf("run %d differs: %v vs %v", i, again, first)
		}
	}
}

// AGENT-16: no default. Missing or inexact ranking data is refused.
func TestMissingOrInexactRankingDataIsRefused(t *testing.T) {
	for name, pack := range map[string]string{
		"no understanding":     `{}`,
		"weights not one":      strings.Replace(packJSON, `"0.35"`, `"0.36"`, 1),
		"a float weight":       strings.Replace(packJSON, `"0.35"`, `0.35`, 1),
		"a missing weight":     strings.Replace(packJSON, `"weight":"0.10"}]`, `"extra":"0.10"}]`, 1),
		"a negative tolerance": strings.Replace(packJSON, `"0.01"`, `"-0.01"`, 1),
	} {
		if _, err := ranker.New([]byte(pack)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A797: the temporal gap is rounded UP to whole seconds, so a fraction of a second never makes a candidate look closer to the window. 1.5 s outside scores as 2 s outside.
func TestTheTemporalGapIsRoundedUpToWholeSeconds(t *testing.T) {
	r, _ := ranker.New([]byte(packJSON))
	tm := terms()
	at := tm.From.Add(-1500 * time.Millisecond)
	row := row("cand_1", 1, at, 0, 1, false)
	row.OccurredAt = contracts.CommonV1Timestamp(at.Format("2006-01-02T15:04:05.000Z07:00"))
	got, err := r.Rank(context.Background(), tm, []contracts.CandidatesResponseV3Candidate{row})
	if err != nil {
		t.Fatal(err)
	}
	// 2 s of 7200 s: temporal = floor(10000 x 7198 / 7200) = 9997 bp; the weight 0.20 gives 1999 bp (floored once).
	if got[0].ScoreBP != 1999 {
		t.Errorf("score %d; want 1999 (the gap counted as 2 s)", got[0].ScoreBP)
	}
}

// A797: the ranking port and platform/candidaterank are one definition of the score. Over a grid of whole-second candidates the port's score is candidaterank's, feature by feature.
func TestTheScoreIsCandidateranksOverAGrid(t *testing.T) {
	r, _ := ranker.New([]byte(packJSON))
	cfg := candidaterank.Config{Features: []candidaterank.Feature{
		{ID: "amount", Kind: candidaterank.KindTolerance, WeightBP: 3500, ToleranceBP: 100},
		{ID: "recipient", Kind: candidaterank.KindAlias, WeightBP: 2500},
		{ID: "temporal", Kind: candidaterank.KindTemporal, WeightBP: 2000, ToleranceSeconds: 7200},
		{ID: "relationship", Kind: candidaterank.KindExact, WeightBP: 1000},
		{ID: "type_direction", Kind: candidaterank.KindCategorical, WeightBP: 1000},
	}}
	tm := terms()
	target := candidaterank.Target{Wanted: map[string]candidaterank.Wanted{
		"amount":   {Quantity: &candidaterank.Quantity{Minor: tm.AmountMinor, Currency: tm.Unit}},
		"temporal": {Window: &candidaterank.Window{From: tm.From, To: tm.To}},
	}}
	for _, amount := range []int64{100000, 100123, 100999, 101000, 99000, 50000} {
		for _, offset := range []time.Duration{0, -time.Hour, time.Hour, -2 * time.Hour, 3 * time.Hour, -4 * time.Hour, 5*time.Hour + 1800*time.Second} {
			for _, num := range []int64{0, 1, 2, 3} {
				at := t0.Add(offset)
				c := row("cand_1", amount, at, num, 3, offset%2 == 0)
				got, err := r.Rank(context.Background(), tm, []contracts.CandidatesResponseV3Candidate{c})
				if err != nil {
					t.Fatal(err)
				}
				share, _ := candidaterank.ShareBP(num, 3)
				known, direction := offset%2 == 0, ""
				cand := candidaterank.Candidate{OccurredAt: at, Values: map[string]candidaterank.Value{
					"amount":         {Quantity: &candidaterank.Quantity{Minor: amount, Currency: "UAA"}},
					"recipient":      {ShareBP: share},
					"temporal":       {Instant: at},
					"relationship":   {Flag: &known},
					"type_direction": {Label: &direction},
				}}
				f := cfg.FeaturesOf(target, cand)
				if want := cfg.ScoreBP(f); got[0].ScoreBP != want {
					t.Fatalf("amount %d offset %v num %d: score %d, candidaterank %d", amount, offset, num, got[0].ScoreBP, want)
				}
			}
		}
	}
}

// A1297, REQ-AMB-003: Resolve applies candidaterank's rule with the thresholds it is handed. One exact candidate over the floor resolves to its reference; two with the same score do not
// (the margin is not met); the port holds no threshold of its own.
func TestResolveUsesTheHandedThresholds(t *testing.T) {
	r, err := ranker.New([]byte(packJSON))
	if err != nil {
		t.Fatal(err)
	}
	one := row("cand_1", 100000, t0, 1, 1, true)
	one.ResourceRef = "test.item:TX1"
	th := trustport.ResolveThresholds{FloorBP: 7000, MarginBP: 3500, MaxAboveFloor: 4, MaxRaw: 20}
	got, err := r.Resolve(context.Background(), terms(), []contracts.CandidatesResponseV3Candidate{one}, th)
	if err != nil || got.State != candidaterank.AutoResolved || got.ResolvedRef != "test.item:TX1" {
		t.Fatalf("one exact candidate: %+v, %v", got, err)
	}
	two := row("cand_2", 100000, t0, 1, 1, true)
	two.ResourceRef = "test.item:TX2"
	got, err = r.Resolve(context.Background(), terms(), []contracts.CandidatesResponseV3Candidate{one, two}, th)
	if err != nil || got.State == candidaterank.AutoResolved {
		t.Fatalf("a tie resolved: %+v, %v", got, err)
	}
	th.FloorBP = 9500
	got, err = r.Resolve(context.Background(), terms(), []contracts.CandidatesResponseV3Candidate{one}, th)
	if err != nil || got.State == candidaterank.AutoResolved {
		t.Fatalf("below the handed floor resolved: %+v, %v", got, err)
	}
}
