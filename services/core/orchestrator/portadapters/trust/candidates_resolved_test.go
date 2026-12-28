package trustport_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// A1297 (a tightening), REQ-AMB-001, REQ-AMB-002, INV-06: the adapter ranks the scoped candidates for a RESOLVED reference slot too, with the pack's margin; a node with no margin, or a ranking port that cannot
// resolve, has nothing to check. All data is SYNTHETIC.

// cdResolver is a ranker that also applies the pack's rule; it records the thresholds it was handed.
type cdResolver struct {
	cdRanker
	got  trustport.ResolveThresholds
	res  candidaterank.Resolution
	fail error
}

func (r *cdResolver) Resolve(_ context.Context, _ trustport.CandidateSearch, _ []contracts.CandidatesResponseV3Candidate, th trustport.ResolveThresholds) (candidaterank.Resolution, error) {
	r.got = th
	return r.res, r.fail
}

func cdResolvedIntent() intake.AdmittedIntent {
	a := cdAdmitted(cdAlice)
	a.View.RequiredSlots = map[string]decide.SlotStatus{"target": decide.SlotResolved}
	return a
}

func (r *cdRig) resolvingAdapter(res *cdResolver) trustport.Candidates {
	r.t.Helper()
	r.node.AutoResolve, r.node.AutoResolveMarginBP = true, 3500
	c, err := trustport.NewCandidates(trustport.CandidatesConfig{TenantID: cdTenant, Intents: r.intent, Reader: r.world, Ranker: res, Labeller: r.label, Nodes: map[string]trustport.CandidateNode{cdNode: r.node}})
	if err != nil {
		r.t.Fatalf("NewCandidates: %v", err)
	}
	return c
}

func TestRankResolvedRanksAResolvedSlotWithThePacksThresholds(t *testing.T) {
	r := newCdRig(t)
	res := &cdResolver{res: candidaterank.Resolution{State: candidaterank.AutoResolved, ResolvedRef: "test.item:TX1"}}
	tc, err := r.resolvingAdapter(res).RankResolved(cdCtx(t), cdTenant, cdAlice, cdResolvedIntent())
	if err != nil {
		t.Fatal(err)
	}
	if tc.Resolution == nil || tc.Resolution.ResolvedRef != "test.item:TX1" || tc.ReferenceSlot != "target" {
		t.Fatalf("resolution %+v slot %q", tc.Resolution, tc.ReferenceSlot)
	}
	d := r.node.Disambiguation
	if res.got.MarginBP != 3500 || res.got.FloorBP != d.Floor || res.got.MaxAboveFloor != d.MaxCandidates || res.got.MaxRaw != r.node.MaxRaw {
		t.Errorf("thresholds %+v are not the pack's", res.got)
	}
}

func TestRankResolvedHasNothingToCheckWithoutAMarginOrAResolvingPort(t *testing.T) {
	r := newCdRig(t)
	if _, err := r.adapter().RankResolved(cdCtx(t), cdTenant, cdAlice, cdResolvedIntent()); !errors.Is(err, intake.ErrCandidatesNotNeeded) || !errors.Is(err, trustport.ErrCandidatesNotNeeded) {
		t.Errorf("a port that cannot resolve: %v", err)
	}
	res := &cdResolver{}
	r2 := newCdRig(t)
	r2.node.AutoResolve = false
	c, err := trustport.NewCandidates(trustport.CandidatesConfig{TenantID: cdTenant, Intents: r2.intent, Reader: r2.world, Ranker: res, Labeller: r2.label, Nodes: map[string]trustport.CandidateNode{cdNode: r2.node}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RankResolved(cdCtx(t), cdTenant, cdAlice, cdResolvedIntent()); !errors.Is(err, trustport.ErrCandidatesNotNeeded) {
		t.Errorf("a node with no margin: %v", err)
	}
}

func TestRankResolvedRefusesAnUnresolvedSlotAndScopedRefusesAResolvedOne(t *testing.T) {
	r := newCdRig(t)
	a := r.resolvingAdapter(&cdResolver{})
	if _, err := a.RankResolved(cdCtx(t), cdTenant, cdAlice, cdAdmitted(cdAlice)); !errors.Is(err, trustport.ErrCandidatesNotNeeded) {
		t.Errorf("RankResolved for an unresolved slot: %v", err)
	}
	if _, err := a.ScopedCandidates(cdCtx(t), cdTenant, cdAlice, cdResolvedIntent()); !errors.Is(err, trustport.ErrCandidatesNotNeeded) {
		t.Errorf("ScopedCandidates for a resolved slot: %v", err)
	}
}

func TestAFailedResolveFailsClosed(t *testing.T) {
	r := newCdRig(t)
	res := &cdResolver{fail: errors.New("synthetic")}
	tc, err := r.resolvingAdapter(res).RankResolved(cdCtx(t), cdTenant, cdAlice, cdResolvedIntent())
	if !errors.Is(err, trustport.ErrCandidatesRank) || tc.Resolution != nil {
		t.Fatalf("err %v resolution %+v", err, tc.Resolution)
	}
}

func TestAnUnresolvedSlotCarriesTheRankingToo(t *testing.T) {
	r := newCdRig(t)
	res := &cdResolver{res: candidaterank.Resolution{State: candidaterank.Ambiguous}}
	tc, err := r.resolvingAdapter(res).ScopedCandidates(cdCtx(t), cdTenant, cdAlice, cdAdmitted(cdAlice))
	if err != nil || tc.Resolution == nil || tc.Resolution.State != candidaterank.Ambiguous {
		t.Fatalf("err %v resolution %+v", err, tc.Resolution)
	}
}
