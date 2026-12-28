package ownedsubject_test

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/ownedsubject"
	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// GW1, A1396 (REQ-AMB-002, REQ-AMB-003, REQ-TRU-003; INV-12, INV-19; AGENT-09): T7 for a node whose subject is the one the principal holds. The ranking is made from the enterprise's own list of
// what the principal holds: exactly one held subject that is the intent's resolves it (AUTO_RESOLVED, recorded as CANDIDATES_RESOLVED by Trust's own Recorder); anything else is not resolved. SYNTHETIC.

func candNodes() map[string]ownedsubject.CandidateNode {
	return map[string]ownedsubject.CandidateNode{"v.node": {Slot: "subject_resource", ResourceKind: "v.thing", Disambiguation: intake.Disambiguation{Floor: 7000, MaxCandidates: 4, MaxDigitRun: 4}}}
}

func newCandidates(t *testing.T, h ownedsubject.Holder) ownedsubject.Candidates {
	t.Helper()
	c, err := ownedsubject.NewCandidates(ownedsubject.CandidatesConfig{TenantID: tenant, Holder: h, Nodes: candNodes()})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func viewOf(status decide.SlotStatus) decide.IntentView {
	return decide.IntentView{Version: 1, RequiredSlots: map[string]decide.SlotStatus{"subject_resource": status}}
}

func withView(a intake.AdmittedIntent, v decide.IntentView) intake.AdmittedIntent {
	a.View = v
	return a
}

func TestAResolvedSubjectThatIsTheOnlyOneHeldIsAutoResolved(t *testing.T) {
	h := &holder{refs: []string{"v.thing:T1"}}
	tc, err := newCandidates(t, h).RankResolved(ctx(t), tenant, principal, withView(intent("v.thing:T1"), viewOf(decide.SlotResolved)))
	if err != nil {
		t.Fatal(err)
	}
	r := tc.Resolution
	if r == nil || r.State != candidaterank.AutoResolved || r.ResolvedRef != "v.thing:T1" || r.ResolvedID == "" || tc.ReferenceSlot != "subject_resource" {
		t.Fatalf("resolution %+v slot %q, want AUTO_RESOLVED to the held subject for subject_resource", r, tc.ReferenceSlot)
	}
	if len(r.Ranked) != 1 || r.AboveFloor != 1 || r.TopBP != 10000 {
		t.Errorf("ranked %+v above %d top %d, want one candidate at full score", r.Ranked, r.AboveFloor, r.TopBP)
	}
	if len(h.asked) != 1 || h.asked[0] != tenant+"|v.thing|"+principal {
		t.Errorf("asked %v, want one read for the session's tenant and principal and the pack's kind", h.asked)
	}
}

func TestAResolvedSubjectThatIsNotHeldOrNotAloneIsNotAutoResolved(t *testing.T) {
	for name, refs := range map[string][]string{"none": nil, "another": {"v.thing:T2"}, "several": {"v.thing:T1", "v.thing:T2"}} {
		tc, err := newCandidates(t, &holder{refs: refs}).RankResolved(ctx(t), tenant, principal, withView(intent("v.thing:T1"), viewOf(decide.SlotResolved)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if tc.Resolution == nil || tc.Resolution.State == candidaterank.AutoResolved || tc.Resolution.ResolvedRef != "" {
			t.Errorf("%s: resolution %+v, want it not resolved", name, tc.Resolution)
		}
	}
}

func TestAnUnresolvedSlotIsAskedWithTheHeldSubjectsAndTheNodesDisambiguation(t *testing.T) {
	tc, err := newCandidates(t, &holder{refs: []string{"v.thing:T1", "v.thing:T2"}}).ScopedCandidates(ctx(t), tenant, principal, withView(intent(""), viewOf(decide.SlotUnresolved)))
	if err != nil {
		t.Fatal(err)
	}
	if len(tc.Ranked) != 2 || tc.Disambiguation.Floor != 7000 || tc.Disambiguation.MaxCandidates != 4 {
		t.Fatalf("ranked %d, disambiguation %+v, want both held subjects and the pack's data", len(tc.Ranked), tc.Disambiguation)
	}
	for _, c := range tc.Ranked {
		if c.ID == "" || c.Score < 7000 {
			t.Errorf("candidate %+v: want an id and a score at or above the floor", c)
		}
	}
}

func TestANodeWithNoHeldSlotNeedsNoCandidatesAndAResolvedSlotIsNotAskedAsUnresolved(t *testing.T) {
	c := newCandidates(t, &holder{refs: []string{"v.thing:T1"}})
	other := withView(intent("v.thing:T1"), viewOf(decide.SlotResolved))
	other.IntentNode = "v.other"
	if _, err := c.RankResolved(ctx(t), tenant, principal, other); !errors.Is(err, intake.ErrCandidatesNotNeeded) {
		t.Errorf("another node: err = %v, want ErrCandidatesNotNeeded", err)
	}
	if _, err := c.ScopedCandidates(ctx(t), tenant, principal, withView(intent("v.thing:T1"), viewOf(decide.SlotResolved))); !errors.Is(err, intake.ErrCandidatesNotNeeded) {
		t.Errorf("a resolved slot asked as unresolved: err = %v, want ErrCandidatesNotNeeded", err)
	}
	if _, err := c.RankResolved(ctx(t), tenant, principal, withView(intent(""), viewOf(decide.SlotUnresolved))); !errors.Is(err, intake.ErrCandidatesNotNeeded) {
		t.Errorf("an unresolved slot ranked as resolved: err = %v, want ErrCandidatesNotNeeded", err)
	}
}

func TestACandidatesReadThatFailsOrIsRefusedIsAnErrorNeverAnAnswer(t *testing.T) {
	good := withView(intent("v.thing:T1"), viewOf(decide.SlotResolved))
	if _, err := newCandidates(t, &holder{err: errors.New("boom")}).RankResolved(ctx(t), tenant, principal, good); !errors.Is(err, ownedsubject.ErrRead) {
		t.Errorf("a failed read: err = %v, want ErrRead", err)
	}
	if _, err := newCandidates(t, &holder{refs: []string{"v.thing:T1"}}).RankResolved(ctx(t), tenant, principal, good); err != nil {
		t.Fatal(err)
	}
	c := newCandidates(t, &holder{refs: []string{"v.thing:T1"}})
	if _, err := c.RankResolved(ctx(t), "ten_other", principal, good); !errors.Is(err, ownedsubject.ErrTenant) {
		t.Errorf("another tenant: err = %v, want ErrTenant", err)
	}
	if _, err := c.RankResolved(t.Context(), tenant, principal, good); !errors.Is(err, ownedsubject.ErrNoDeadline) {
		t.Errorf("no deadline: err = %v, want ErrNoDeadline", err)
	}
	if _, err := (ownedsubject.Candidates{}).RankResolved(ctx(t), tenant, principal, good); !errors.Is(err, ownedsubject.ErrConfig) {
		t.Errorf("zero value: err = %v, want ErrConfig", err)
	}
	for _, bad := range []ownedsubject.CandidatesConfig{{}, {TenantID: tenant, Holder: &holder{}}, {TenantID: tenant, Holder: &holder{}, Nodes: map[string]ownedsubject.CandidateNode{"v.node": {Slot: "", ResourceKind: "v.thing"}}},
		{TenantID: tenant, Holder: &holder{}, Nodes: map[string]ownedsubject.CandidateNode{"v.node": {Slot: "s", ResourceKind: "bad"}}}} {
		if _, err := ownedsubject.NewCandidates(bad); !errors.Is(err, ownedsubject.ErrConfig) {
			t.Errorf("config %+v: err = %v, want ErrConfig", bad, err)
		}
	}
}
