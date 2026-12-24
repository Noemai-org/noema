// Package ranker is the candidate ranking port of the Trust adapters (REQ-AMB-003, REQ-AMB-002; INV-01, INV-14, INV-21; AGENT-16): it scores candidates by the features the pack declares,
// in exact arithmetic, as the model service's reference does. It holds no feature name, no weight, no tolerance and no floor: all come from the pack's `understanding.ranking.features`
// (exact decimal strings, never floats). It decides nothing: Trust sorts, floors and asks.
//
// Each feature has a kind and the candidate attribute it reads, by the name the pack gives it: tolerance reads a whole number (and the unit in `unit_field`), categorical a label, exact a
// flag. Temporal reads the candidate's own instant. Alias reads the share the candidates read computed in core under the feature's id (the request's surface against the name; no name is
// here). A feature with nothing to compare scores 0, which can only lower a score.
//
// The arithmetic is platform/candidaterank's (A797): the same integer basis-point features and the same single flooring of the sum, so there is one definition of the score. The temporal gap is
// rounded UP to whole seconds (A797), so a fraction of a second never makes a candidate look closer to the window than it is.
package ranker

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
)

// ErrConfig is returned when the pack's ranking data is absent or not exact: a weight that is not a whole number of basis points, weights that do not sum to one, a negative tolerance, a
// kind the platform does not know, a feature that names no field.
var ErrConfig = errors.New("ranker: the pack's ranking data is missing or not exact")

// Ranker implements trustport.CandidateRanker over candidaterank.Config.
type Ranker struct {
	cfg candidaterank.Config
	// fields and units are the candidate field each feature reads, and the field of its unit, by feature id.
	fields, units map[string]string
}

var (
	_ trustport.CandidateRanker   = (*Ranker)(nil)
	_ trustport.CandidateResolver = (*Ranker)(nil)
)

// New reads `understanding.ranking` from the verified pack's bytes.
func New(pack []byte) (*Ranker, error) {
	var doc struct {
		Understanding *struct {
			Ranking struct {
				Features []struct {
					ID               string `json:"id"`
					Kind             string `json:"kind"`
					Field            string `json:"field"`
					Weight           string `json:"weight"`
					ToleranceRatio   string `json:"tolerance_ratio"`
					ToleranceSeconds int64  `json:"tolerance_seconds"`
					UnitField        string `json:"unit_field"`
				} `json:"features"`
			} `json:"ranking"`
		} `json:"understanding"`
	}
	if err := json.Unmarshal(pack, &doc); err != nil || doc.Understanding == nil {
		return nil, ErrConfig
	}
	r := &Ranker{fields: map[string]string{}, units: map[string]string{}}
	for _, f := range doc.Understanding.Ranking.Features {
		weight, err := candidaterank.ParseBP(f.Weight)
		if err != nil || f.Field == "" {
			return nil, ErrConfig
		}
		feature := candidaterank.Feature{ID: f.ID, Kind: candidaterank.Kind(f.Kind), WeightBP: weight, ToleranceSeconds: f.ToleranceSeconds}
		if feature.Kind == candidaterank.KindTolerance {
			if feature.ToleranceBP, err = candidaterank.ParseBP(f.ToleranceRatio); err != nil || f.UnitField == "" {
				return nil, ErrConfig
			}
		}
		r.cfg.Features = append(r.cfg.Features, feature)
		r.fields[f.ID], r.units[f.ID] = f.Field, f.UnitField
	}
	// The thresholds of auto-resolve are not this port's: Trust holds them. The members set here only let the declaration itself be validated.
	r.cfg.MaxAboveFloor, r.cfg.MaxRaw = 1, 1
	if r.cfg.Validate() != nil {
		return nil, ErrConfig
	}
	return r, nil
}

// wholeSecondsAway moves at toward the window so that its gap to the window is a whole number of seconds, rounded up: a candidate is never nearer than it is.
func wholeSecondsAway(at, from, to time.Time) time.Time {
	switch {
	case at.Before(from):
		gap := from.Sub(at)
		return from.Add(-ceilSecond(gap))
	case at.After(to):
		gap := at.Sub(to)
		return to.Add(ceilSecond(gap))
	}
	return at
}

func ceilSecond(d time.Duration) time.Duration {
	if rem := d % time.Second; rem != 0 {
		return d + time.Second - rem
	}
	return d
}

// Rank scores every candidate; the scores are in the order of the rows, one each.
func (r *Ranker) Rank(ctx context.Context, terms trustport.CandidateSearch, rows []contracts.CandidatesResponseV3Candidate) ([]trustport.CandidateScore, error) {
	if r == nil {
		return nil, ErrConfig
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target := r.target(terms)
	out := make([]trustport.CandidateScore, 0, len(rows))
	for _, row := range rows {
		cand, err := r.candidate(terms, row)
		if err != nil {
			return nil, err
		}
		out = append(out, trustport.CandidateScore{CandidateID: row.CandidateId, ScoreBP: r.cfg.ScoreBP(r.cfg.FeaturesOf(target, cand))})
	}
	return out, nil
}

// Resolve applies the pack's auto-resolve rule to the candidates (candidaterank.Config.Rank, A1297): the features are the pack's and the floor, the margin and the bounds are the pack's thresholds,
// handed in for this call; the port holds none of them. Trust, not the port, acts on the result.
func (r *Ranker) Resolve(ctx context.Context, terms trustport.CandidateSearch, rows []contracts.CandidatesResponseV3Candidate, th trustport.ResolveThresholds) (candidaterank.Resolution, error) {
	if r == nil {
		return candidaterank.Resolution{}, ErrConfig
	}
	if err := ctx.Err(); err != nil {
		return candidaterank.Resolution{}, err
	}
	cfg := r.cfg
	cfg.FloorBP, cfg.MarginBP, cfg.MaxAboveFloor, cfg.MaxRaw = th.FloorBP, th.MarginBP, th.MaxAboveFloor, th.MaxRaw
	cands := make([]candidaterank.Candidate, 0, len(rows))
	for _, row := range rows {
		cand, err := r.candidate(terms, row)
		if err != nil {
			return candidaterank.Resolution{}, err
		}
		cand.ResourceRef = string(row.ResourceRef)
		cands = append(cands, cand)
	}
	return cfg.Rank(cands, r.target(terms), candidaterank.Context{})
}

func hasWindow(terms trustport.CandidateSearch) bool {
	return !terms.From.IsZero() && !terms.To.IsZero()
}

// target is what the request describes, for the features that have something to compare with. A label feature's wanted label is the node's declared expected value for the attribute it reads;
// with none declared it has nothing to compare and scores 0.
func (r *Ranker) target(terms trustport.CandidateSearch) candidaterank.Target {
	wanted := map[string]candidaterank.Wanted{}
	for _, f := range r.cfg.Features {
		switch {
		case f.Kind == candidaterank.KindTolerance && terms.HasAmount && terms.AmountMinor > 0:
			wanted[f.ID] = candidaterank.Wanted{Quantity: &candidaterank.Quantity{Minor: terms.AmountMinor, Currency: terms.Unit}}
		case f.Kind == candidaterank.KindTemporal && hasWindow(terms):
			wanted[f.ID] = candidaterank.Wanted{Window: &candidaterank.Window{From: terms.From, To: terms.To}}
		case f.Kind == candidaterank.KindCategorical:
			if label, ok := terms.Expected[r.fields[f.ID]]; ok {
				wanted[f.ID] = candidaterank.Wanted{Label: &label}
			}
		}
	}
	return candidaterank.Target{Wanted: wanted}
}

// candidate reads from the row the value of each declared feature. An attribute the row does not have is an absent value.
func (r *Ranker) candidate(terms trustport.CandidateSearch, row contracts.CandidatesResponseV3Candidate) (candidaterank.Candidate, error) {
	at, err := time.Parse(time.RFC3339, string(row.OccurredAt))
	if err != nil {
		return candidaterank.Candidate{}, err
	}
	cand := candidaterank.Candidate{ID: row.CandidateId, OccurredAt: at, Values: map[string]candidaterank.Value{}}
	for _, f := range r.cfg.Features {
		var v candidaterank.Value
		name := r.fields[f.ID]
		switch f.Kind {
		case candidaterank.KindTolerance:
			if minor, _, ok := candidatefields.Number(row, name); ok {
				if unit, ok := candidatefields.Text(row, r.units[f.ID]); ok {
					v.Quantity = &candidaterank.Quantity{Minor: minor, Currency: unit}
				}
			}
		case candidaterank.KindTemporal:
			v.Instant = at
			if hasWindow(terms) {
				v.Instant = wholeSecondsAway(at, terms.From, terms.To)
			}
		case candidaterank.KindCategorical:
			if label, ok := candidatefields.Text(row, name); ok {
				v.Label = &label
			}
		case candidaterank.KindAlias:
			if terms.CounterpartySurface != "" && row.FeatureScores != nil {
				if m, ok := (*row.FeatureScores)[f.ID]; ok && m.Denominator > 0 {
					share, err := candidaterank.ShareBP(m.Numerator, m.Denominator)
					if err != nil {
						return candidaterank.Candidate{}, err
					}
					v.ShareBP = share
				}
			}
		case candidaterank.KindExact:
			known := flag(row, name)
			v.Flag = &known
		}
		cand.Values[f.ID] = v
	}
	return cand, nil
}

// flag is true only for a boolean attribute of that name that says true.
func flag(row contracts.CandidatesResponseV3Candidate, name string) bool {
	a, ok := candidatefields.Attribute(row, name)
	var b bool
	return ok && a.ValueType == contracts.CandidatesResponseV3AttributeValueTypeBOOLEAN && json.Unmarshal(a.Value, &b) == nil && b
}
