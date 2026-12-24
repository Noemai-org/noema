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

var (
	_ slotanswer.Targets = OptionTargets{}
	_ slotanswer.Labels  = OptionTargets{}
)

// TargetOf is the reference of the chosen candidate. It is not ok when the fresh read does not hold the candidate, holds it below the pack's floor, or gives it another label than the option had.
func (t OptionTargets) TargetOf(ctx context.Context, s understanding.Session, intentID string, version int, c slotanswer.Choice) (string, bool, error) {
	tc, err := t.read(ctx, s, intentID, version, c.Slot)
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

// Described gives the offered candidates as they read now, each with its whole label and that of every askable attribute it has, and the pack's filler words (slotanswer.Labels). It is not ok when one
// of them is not there any more or is below the pack's floor: what the person was shown no longer stands, so their words select nothing.
func (t OptionTargets) Described(ctx context.Context, s understanding.Session, intentID string, version int, slot string, offered []string) ([]decide.Described, []string, bool, error) {
	tc, err := t.read(ctx, s, intentID, version, slot)
	if err != nil {
		return nil, nil, false, err
	}
	now := map[string]intake.RankedCandidate{}
	for _, r := range tc.Ranked {
		if r.Score >= tc.Disambiguation.Floor {
			now[r.ID] = r
		}
	}
	out := make([]decide.Described, 0, len(offered))
	for _, id := range offered {
		r, ok := now[id]
		if !ok {
			return nil, nil, false, nil
		}
		d := decide.Described{ID: id}
		for _, attribute := range append([]string{""}, attributesOf(tc.Disambiguation.AttributeOrder)...) {
			if label, ok := decide.OptionLabel(r.Candidate, attribute, tc.Disambiguation.AttributeOrder); ok {
				d.Labels = append(d.Labels, label)
			}
		}
		out = append(out, d)
	}
	return out, tc.Disambiguation.AnswerWords, true, nil
}

func attributesOf(order []decide.AttributeSpec) []string {
	names := make([]string, len(order))
	for i, a := range order {
		names[i] = a.Name
	}
	return names
}

// read is the session's own candidates for the slot of the version, read now.
func (t OptionTargets) read(ctx context.Context, s understanding.Session, intentID string, version int, slot string) (intake.TargetCandidates, error) {
	if t.Intents == nil || t.Candidates == nil {
		return intake.TargetCandidates{}, ErrConfig
	}
	a, err := t.Intents.Get(ctx, s.TenantID, intentID, version)
	if err != nil {
		return intake.TargetCandidates{}, err
	}
	if a.TenantID != s.TenantID || a.PrincipalID != s.PrincipalID || a.IntentID != intentID || a.Version != version {
		return intake.TargetCandidates{}, refuseCandidates(ErrCandidatesIntent, nil)
	}
	read := t.Candidates.ScopedCandidates
	if a.View.RequiredSlots[slot] == decide.SlotResolved { // the question was asked over a reference Trust's ranking did not hold (A1297)
		rr, ok := t.Candidates.(intake.ResolvedRanker)
		if !ok {
			return intake.TargetCandidates{}, ErrConfig
		}
		read = rr.RankResolved
	}
	return read(ctx, s.TenantID, s.PrincipalID, a)
}
