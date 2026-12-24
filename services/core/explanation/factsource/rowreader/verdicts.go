package rowreader

import (
	"context"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

var _ explanation.VerdictFacts = (*Source)(nil)

// FactsAndVerdicts is Facts with the Outcome verdicts of the decision's own writes, from the same rows (A1957). A write with no verdict yet counts as UNKNOWN: its outcome is not known, so an answer that
// speaks for it is not verified (INV-04, INV-07). A decision with no write of its own has no verdict.
func (s *Source) FactsAndVerdicts(ctx context.Context, sub explanation.Subject, decisionID string) (contracts.ExplanationFactsV3, []contracts.EnumsV1Verdict, error) {
	if s == nil {
		return contracts.ExplanationFactsV3{}, nil, ErrConfig
	}
	if sub.TenantID == "" || sub.PrincipalID == "" || !decisionRe.MatchString(decisionID) {
		return contracts.ExplanationFactsV3{}, nil, ErrBadRequest
	}
	rows, err := s.reader.Read(ctx, sub.TenantID, decisionID)
	if err != nil {
		return contracts.ExplanationFactsV3{}, nil, passThrough(err)
	}
	f, err := s.factsOf(ctx, sub, decisionID, rows)
	if err != nil {
		return contracts.ExplanationFactsV3{}, nil, err
	}
	var vs []contracts.EnumsV1Verdict
	for _, e := range rows.Executions {
		switch {
		case !e.OwnGrant:
		case e.Verdict == "":
			vs = append(vs, contracts.EnumsV1VerdictUNKNOWN)
		default:
			vs = append(vs, contracts.EnumsV1Verdict(e.Verdict))
		}
	}
	return f, vs, nil
}
