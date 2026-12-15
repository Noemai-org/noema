package intake

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// A1297 (a tightening): Trust holds a reference Understanding marked RESOLVED to its own ranking. The reference stands only when the ranking is AUTO_RESOLVED to the same reference; anything
// else is treated as an unresolved slot; a failed read fails closed. Proves REQ-AMB-001, REQ-AMB-002, INV-06, INV-16. All data is SYNTHETIC.

// f7r is f7 with the resolved-slot ranking port.
type f7r struct {
	*f7
	rank    TargetCandidates
	rankErr error
}

func (f *f7r) RankResolved(_ context.Context, tenantID, principalID string, _ AdmittedIntent) (TargetCandidates, error) {
	if err := f.hit("Candidates.RankResolved", tenantID, principalID); err != nil {
		return TargetCandidates{}, err
	}
	return f.rank, f.rankErr
}

func resolvedRanked(state candidaterank.State, ref string) TargetCandidates {
	tc := TargetCandidates{Disambiguation: disambiguation(), Ranked: twoCandidates(), ReferenceSlot: "counterparty", SetID: "cns_synth0001"}
	tc.Resolution = &candidaterank.Resolution{State: state, ResolvedRef: ref, TopBP: 9000, SecondBP: 3000, MarginBP: 6000}
	return tc
}

func newResolvedEval(t *testing.T, f *f7r) *evaluation {
	t.Helper()
	e := newEval(t, resolvedView(), f.f7, nil)
	e.svc.Ports.Candidates = f
	e.intent.TargetRef = "cand_a"
	return e
}

func TestT7ResolvedReferenceStandsWhenTrustRanksTheSameOne(t *testing.T) {
	f := &f7r{f7: newFake(), rank: resolvedRanked(candidaterank.AutoResolved, "cand_a")}
	e := newResolvedEval(t, f)
	d, trace := runStep(t, e, decide.T7TargetResolution)
	continued(t, "agree", d, trace, decide.T7TargetResolution)
	if e.resolution == nil || e.resolution.Resolution.State != candidaterank.AutoResolved {
		t.Fatalf("the ranking is not kept for CANDIDATES_RESOLVED: %+v", e.resolution)
	}
}

func TestT7ResolvedReferenceIsNotAdmittedWhenTrustResolvesAnotherOne(t *testing.T) {
	f := &f7r{f7: newFake(), rank: resolvedRanked(candidaterank.AutoResolved, "cand_b")}
	e := newResolvedEval(t, f)
	d, trace := runStep(t, e, decide.T7TargetResolution)
	if d.Outcome() != decide.Clarify || len(trace) != int(decide.T7TargetResolution) || trace[decide.T7TargetResolution-1].Result != decide.StepTerminal {
		t.Fatalf("a reference Trust ranks elsewhere was admitted: %s %v", d.Outcome(), trace)
	}
	if e.resolution == nil {
		t.Fatal("the ranking is not kept for the Record")
	}
}

func TestT7ResolvedReferenceTreatedAsUnresolvedWhenTheRankingIsAmbiguous(t *testing.T) {
	f := &f7r{f7: newFake(), rank: resolvedRanked(candidaterank.Ambiguous, "")}
	e := newResolvedEval(t, f)
	d, trace := runStep(t, e, decide.T7TargetResolution)
	if d.Outcome() != decide.Clarify || d.Clarification() == nil {
		t.Fatalf("got %s %v, want the clarify branch of T7", d.Outcome(), codes(d))
	}
	if len(trace) != int(decide.T7TargetResolution) || trace[decide.T7TargetResolution-1].Result != decide.StepTerminal {
		t.Errorf("trace %v", trace)
	}
}

func TestT7ResolvedReferenceFailsClosedWhenTheCandidateReadFails(t *testing.T) {
	f := &f7r{f7: newFake(), rankErr: errFake}
	e := newResolvedEval(t, f)
	d, trace := runStep(t, e, decide.T7TargetResolution)
	failed(t, "read error", d, trace, decide.T7TargetResolution, decide.StepFailed)
}

func TestT7ResolvedPortWithNothingToRankPassesAsBefore(t *testing.T) {
	f := &f7r{f7: newFake(), rankErr: ErrCandidatesNotNeeded}
	e := newResolvedEval(t, f)
	d, trace := runStep(t, e, decide.T7TargetResolution)
	continued(t, "not needed", d, trace, decide.T7TargetResolution)
}
