// Package ranker is the candidate ranking port of the Trust adapters (REQ-AMB-003, REQ-AMB-002; INV-01, INV-14, INV-21; AGENT-16): it scores candidates by the pack's weights and
// tolerances, in exact arithmetic, as the model service's reference does (understanding/resolution/ranking.py). It holds no weight, no tolerance and no floor: all come from the pack's
// `understanding.ranking` (exact decimal strings, never floats). It decides nothing: Trust sorts, floors and asks.
//
// Features, each an exact share in [0, 1]: amount falls in a straight line from 1 (exact) to 0 at the pack's tolerance ratio of the wanted amount; temporal is 1 inside the window and
// falls to 0 over the pack's tolerance in seconds; recipient is the match the candidates read computed in core (the request's surface against the name; no name is here); relationship is 1
// when the beneficiary source matched; type_direction is 1 when the direction is the expected one. A feature with nothing to compare scores 0, which can only lower a score.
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

// ErrConfig is returned when the pack's ranking data is absent or not exact: a weight that is not a whole number of basis points, weights that do not sum to one, a negative tolerance.
var ErrConfig = errors.New("ranker: the pack's ranking data is missing or not exact")

// Ranker implements trustport.CandidateRanker over candidaterank.Config.
type Ranker struct{ cfg candidaterank.Config }

var _ trustport.CandidateRanker = (*Ranker)(nil)

// New reads `understanding.ranking` from the verified pack's bytes.
func New(pack []byte) (*Ranker, error) {
	var doc struct {
		Understanding *struct {
			Ranking struct {
				Weights              map[string]string `json:"weights"`
				AmountToleranceRatio string            `json:"amount_tolerance_ratio"`
				TimeToleranceSeconds int64             `json:"time_tolerance_seconds"`
			} `json:"ranking"`
		} `json:"understanding"`
	}
	if err := json.Unmarshal(pack, &doc); err != nil || doc.Understanding == nil {
		return nil, ErrConfig
	}
	rk := doc.Understanding.Ranking
	if len(rk.Weights) != 5 {
		return nil, ErrConfig
	}
	var w [5]int64
	for i, name := range []string{"amount", "recipient", "temporal", "relationship", "type_direction"} {
		v, err := candidaterank.ParseBP(rk.Weights[name])
		if err != nil {
			return nil, ErrConfig
		}
		w[i] = v
	}
	tol, err := candidaterank.ParseBP(rk.AmountToleranceRatio)
	if err != nil || rk.TimeToleranceSeconds < 0 || w[0]+w[1]+w[2]+w[3]+w[4] != candidaterank.UnitBP {
		return nil, ErrConfig
	}
	return &Ranker{cfg: candidaterank.Config{
		Weights:           candidaterank.Weights{AmountBP: w[0], RecipientBP: w[1], TemporalBP: w[2], RelationshipBP: w[3], TypeDirectionBP: w[4]},
		AmountToleranceBP: tol, TimeToleranceSeconds: rk.TimeToleranceSeconds,
	}}, nil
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
	target := candidaterank.Target{HasAmount: terms.HasAmount && terms.AmountMinor > 0, AmountMinor: terms.AmountMinor, Currency: terms.Unit, HasWindow: !terms.From.IsZero() && !terms.To.IsZero(), From: terms.From, To: terms.To}
	out := make([]trustport.CandidateScore, 0, len(rows))
	for _, c := range rows {
		at, err := time.Parse(time.RFC3339, string(c.OccurredAt))
		if err != nil {
			return nil, err
		}
		if target.HasWindow {
			at = wholeSecondsAway(at, terms.From, terms.To)
		}
		recipient := int64(0)
		if terms.CounterpartySurface != "" && c.RecipientMatch.Denominator > 0 {
			share, err := candidaterank.ShareBP(c.RecipientMatch.Numerator, c.RecipientMatch.Denominator)
			if err != nil {
				return nil, err
			}
			recipient = share
		}
		cand := candidaterank.Candidate{ID: c.CandidateId, AmountMinor: int64(c.AmountMinor), Currency: string(c.Currency), OccurredAt: at, RecipientBP: recipient,
			AliasMatch: c.BeneficiaryAliasMatch != nil && *c.BeneficiaryAliasMatch, Direction: string(c.Direction)}
		f := candidaterank.Features{AmountBP: r.cfg.AmountFeatureBP(target, cand), RecipientBP: cand.RecipientBP, TemporalBP: r.cfg.TemporalFeatureBP(target, cand),
			RelationshipBP: candidaterank.RelationshipFeatureBP(cand), TypeDirectionBP: candidaterank.TypeDirectionFeatureBP(target, cand)}
		out = append(out, trustport.CandidateScore{CandidateID: c.CandidateId, ScoreBP: r.cfg.ScoreBP(f)})
	}
	return out, nil
}
