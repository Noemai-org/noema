package trustport

import (
	"context"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// OptionTargets implements slotanswer.Targets over Trust's own ports (AMB-03; REQ-AMB-005, REQ-CTX-006; INV-06, INV-12): the intent is read as Trust reads it, its candidates are read again as the
// session's tenant and principal, and the reference is that of the candidate the Record offered. It decides nothing and records nothing.
type OptionTargets struct {
	Intents    intake.Intents
	Candidates intake.Candidates
}

var _ slotanswer.Targets = OptionTargets{}

// TargetOf is the reference of the chosen candidate. It is not ok when the fresh read does not hold the candidate, holds it below the pack's floor, or gives it another label than the option had.
func (t OptionTargets) TargetOf(ctx context.Context, s understanding.Session, intentID string, version int, c slotanswer.Choice) (string, bool, error) {
	if t.Intents == nil || t.Candidates == nil {
		return "", false, ErrConfig
	}
	a, err := t.Intents.Get(ctx, s.TenantID, intentID, version)
	if err != nil {
		return "", false, err
	}
	if a.TenantID != s.TenantID || a.PrincipalID != s.PrincipalID || a.IntentID != intentID || a.Version != version {
		return "", false, refuseCandidates(ErrCandidatesIntent, nil)
	}
	read := t.Candidates.ScopedCandidates
	if a.View.RequiredSlots[c.Slot] == decide.SlotResolved { // the question was asked over a reference Trust's ranking did not hold (A1297)
		rr, ok := t.Candidates.(intake.ResolvedRanker)
		if !ok {
			return "", false, ErrConfig
		}
		read = rr.RankResolved
	}
	tc, err := read(ctx, s.TenantID, s.PrincipalID, a)
	if err != nil {
		return "", false, err
	}
	for _, r := range tc.Ranked {
		if r.ID != c.CandidateID {
			continue
		}
		label, ok := decide.OptionLabel(r.Candidate, c.Attribute, tc.Disambiguation.AttributeOrder)
		if !ok || label != c.Label || r.Score < tc.Disambiguation.Floor {
			return "", false, nil
		}
		return tc.Refs[r.ID], true, nil
	}
	return "", false, nil
}

// Described is a stub: nothing is read yet.
func (o OptionTargets) Described(context.Context, understanding.Session, string, int, string, []string) ([]decide.Described, []string, bool, error) {
	return nil, nil, false, nil
}
