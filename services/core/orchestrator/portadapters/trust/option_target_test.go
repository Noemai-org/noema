package trustport_test

// AMB-03 (REQ-AMB-005, REQ-CTX-006; INV-06, INV-12): the reference of the option the customer chose, from a fresh read as the session. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/understanding"
)

type optTargets struct {
	intake.Intents
	a     intake.AdmittedIntent
	tc    intake.TargetCandidates
	err   error
	calls []string
}

func (o *optTargets) Get(context.Context, string, string, int) (intake.AdmittedIntent, error) {
	return o.a, nil
}
func (o *optTargets) ScopedCandidates(_ context.Context, tenant, principal string, _ intake.AdmittedIntent) (intake.TargetCandidates, error) {
	o.calls = append(o.calls, "scoped "+tenant+" "+principal)
	return o.tc, o.err
}

type optRanker struct{ *optTargets }

func (o optRanker) RankResolved(_ context.Context, tenant, principal string, _ intake.AdmittedIntent) (intake.TargetCandidates, error) {
	o.calls = append(o.calls, "resolved "+tenant+" "+principal)
	return o.tc, o.err
}

func TestAMB03TheChosenCandidateIsReadAgainAndMustStillReadAsTheOptionDid(t *testing.T) {
	s := understanding.Session{TenantID: tenantA, PrincipalID: user}
	choice := slotanswer.Choice{Slot: "subject_resource", CandidateID: "cand_b", Label: "10 on Friday"}
	for name, c := range map[string]struct {
		mut    func(*optTargets)
		ranker bool
		ref    string
		ok     bool
		err    bool
		call   string
	}{
		"as it was":          {func(*optTargets) {}, true, "fin.transaction:B", true, false, "scoped"},
		"on the floor":       {func(o *optTargets) { o.tc.Ranked[1].Score = 50 }, true, "fin.transaction:B", true, false, "scoped"},
		"below the floor":    {func(o *optTargets) { o.tc.Ranked[1].Score = 49 }, true, "", false, false, "scoped"},
		"another label":      {func(o *optTargets) { o.tc.Ranked[1].Display = "10 on Monday" }, true, "", false, false, "scoped"},
		"gone":               {func(o *optTargets) { o.tc.Ranked = o.tc.Ranked[:1] }, true, "", false, false, "scoped"},
		"no reference":       {func(o *optTargets) { o.tc.Refs = nil }, true, "", true, false, "scoped"},
		"a failed read":      {func(o *optTargets) { o.err = errors.New("synthetic") }, true, "", false, true, "scoped"},
		"another principal":  {func(o *optTargets) { o.a.PrincipalID = "usr_other" }, true, "", false, true, ""},
		"another version":    {func(o *optTargets) { o.a.Version = 2 }, true, "", false, true, ""},
		"a resolved slot":    {func(o *optTargets) { o.a.View.RequiredSlots["subject_resource"] = decide.SlotResolved }, true, "fin.transaction:B", true, false, "resolved"},
		"no ranker for that": {func(o *optTargets) { o.a.View.RequiredSlots["subject_resource"] = decide.SlotResolved }, false, "", false, true, ""},
	} {
		o := &optTargets{a: intake.AdmittedIntent{TenantID: tenantA, IntentID: intentID, Version: 1, PrincipalID: user, View: decide.IntentView{Version: 1, RequiredSlots: map[string]decide.SlotStatus{"subject_resource": decide.SlotAmbiguous}}},
			tc: intake.TargetCandidates{Disambiguation: intake.Disambiguation{Floor: 50}, Refs: map[string]string{"cand_a": "fin.transaction:A", "cand_b": "fin.transaction:B"},
				Ranked: []intake.RankedCandidate{{Candidate: decide.Candidate{ID: "cand_a", Display: "10 on Monday"}, Score: 90}, {Candidate: decide.Candidate{ID: "cand_b", Display: "10 on Friday"}, Score: 80}}}}
		c.mut(o)
		targets := trustport.OptionTargets{Intents: o, Candidates: o}
		if c.ranker {
			targets.Candidates = optRanker{o}
		}
		ref, ok, err := targets.TargetOf(tctx(t), s, intentID, 1, choice)
		call := ""
		if len(o.calls) == 1 {
			call = o.calls[0]
		}
		if want := c.call; want != "" {
			want += " " + tenantA + " " + user
			if call != want {
				t.Errorf("%s: read %q; want %q", name, call, want)
			}
		}
		if ref != c.ref || ok != c.ok || (err != nil) != c.err {
			t.Errorf("%s: %q %v %v; want %q %v error %v", name, ref, ok, err, c.ref, c.ok, c.err)
		}
	}
	if _, _, err := (trustport.OptionTargets{}).TargetOf(tctx(t), s, intentID, 1, choice); err == nil {
		t.Error("no ports: no error")
	}
}
