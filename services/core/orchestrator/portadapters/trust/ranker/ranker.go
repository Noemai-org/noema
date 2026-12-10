// Package ranker is the candidate ranking port of the Trust adapters (REQ-AMB-003, REQ-AMB-002; INV-01, INV-14, INV-21; AGENT-16): it scores candidates by the features the pack declares,
// in exact arithmetic, as the model service's reference does. It holds no feature name, no weight, no tolerance and no floor: all come from the pack's `understanding.ranking.features`
// (exact decimal strings, never floats). It decides nothing: Trust sorts, floors and asks.
//
// Each feature has a kind and the candidate field it reads: tolerance reads a quantity (and the unit in `unit_field`), temporal an instant, categorical a label. Alias reads the party match the
// candidates read computed in core (the request's surface against the name; no name is here) and exact reads its known-party flag: those two are the only such members a row of
// candidates-response.v2 has. A feature with nothing to compare scores 0, which can only lower a score.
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

var _ trustport.CandidateRanker = (*Ranker)(nil)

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
func (r *Ranker) Rank(ctx context.Context, terms trustport.CandidateSearch, rows []contracts.CandidatesResponseV2Candidate) ([]trustport.CandidateScore, error) {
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

func hasWindow(terms trustport.CandidateSearch) bool {
	return !terms.From.IsZero() && !terms.To.IsZero()
}

// target is what the request describes, for the features that have something to compare with. A label feature has none here: the search carries no expected label.
func (r *Ranker) target(terms trustport.CandidateSearch) candidaterank.Target {
	wanted := map[string]candidaterank.Wanted{}
	for _, f := range r.cfg.Features {
		switch {
		case f.Kind == candidaterank.KindTolerance && terms.HasAmount && terms.AmountMinor > 0:
			wanted[f.ID] = candidaterank.Wanted{Quantity: &candidaterank.Quantity{Minor: terms.AmountMinor, Currency: terms.Unit}}
		case f.Kind == candidaterank.KindTemporal && hasWindow(terms):
			wanted[f.ID] = candidaterank.Wanted{Window: &candidaterank.Window{From: terms.From, To: terms.To}}
		}
	}
	return candidaterank.Target{Wanted: wanted}
}

// candidate reads from the row the value of each declared feature. A field the row does not have is an absent value.
func (r *Ranker) candidate(terms trustport.CandidateSearch, row contracts.CandidatesResponseV2Candidate) (candidaterank.Candidate, error) {
	raw, err := json.Marshal(row)
	if err != nil {
		return candidaterank.Candidate{}, err
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return candidaterank.Candidate{}, err
	}
	at, err := time.Parse(time.RFC3339, string(row.OccurredAt))
	if err != nil {
		return candidaterank.Candidate{}, err
	}
	cand := candidaterank.Candidate{ID: row.CandidateId, OccurredAt: at, Values: map[string]candidaterank.Value{}}
	for _, f := range r.cfg.Features {
		var v candidaterank.Value
		member := members[r.fields[f.ID]]
		switch f.Kind {
		case candidaterank.KindTolerance:
			var q candidaterank.Quantity
			if json.Unmarshal(member, &q.Minor) == nil && json.Unmarshal(members[r.units[f.ID]], &q.Currency) == nil {
				v.Quantity = &q
			}
		case candidaterank.KindTemporal:
			var text string
			if json.Unmarshal(member, &text) == nil {
				instant, err := time.Parse(time.RFC3339, text)
				if err != nil {
					return candidaterank.Candidate{}, err
				}
				if hasWindow(terms) {
					instant = wholeSecondsAway(instant, terms.From, terms.To)
				}
				v.Instant = instant
			}
		case candidaterank.KindCategorical:
			var label string
			if json.Unmarshal(member, &label) == nil {
				v.Label = &label
			}
		case candidaterank.KindAlias:
			if terms.CounterpartySurface != "" && row.RecipientMatch.Denominator > 0 {
				share, err := candidaterank.ShareBP(row.RecipientMatch.Numerator, row.RecipientMatch.Denominator)
				if err != nil {
					return candidaterank.Candidate{}, err
				}
				v.ShareBP = share
			}
		case candidaterank.KindExact:
			known := row.BeneficiaryAliasMatch != nil && *row.BeneficiaryAliasMatch
			v.Flag = &known
		}
		cand.Values[f.ID] = v
	}
	return cand, nil
}
