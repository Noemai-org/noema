package trustport_test

// AMB-03 (REQ-AMB-005, REQ-CTX-006; INV-06, INV-12): the reference of the option the person chose, from a fresh read as the session. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"reflect"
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
		"as it was":          {func(*optTargets) {}, true, "sim.item:B", true, false, "scoped"},
		"on the floor":       {func(o *optTargets) { o.tc.Ranked[1].Score = 50 }, true, "sim.item:B", true, false, "scoped"},
		"below the floor":    {func(o *optTargets) { o.tc.Ranked[1].Score = 49 }, true, "", false, false, "scoped"},
		"another label":      {func(o *optTargets) { o.tc.Ranked[1].Display = "10 on Monday" }, true, "", false, false, "scoped"},
		"gone":               {func(o *optTargets) { o.tc.Ranked = o.tc.Ranked[:1] }, true, "", false, false, "scoped"},
		"no reference":       {func(o *optTargets) { o.tc.Refs = nil }, true, "", true, false, "scoped"},
		"a failed read":      {func(o *optTargets) { o.err = errors.New("synthetic") }, true, "", false, true, "scoped"},
		"another principal":  {func(o *optTargets) { o.a.PrincipalID = "usr_other" }, true, "", false, true, ""},
		"another version":    {func(o *optTargets) { o.a.Version = 2 }, true, "", false, true, ""},
		"a resolved slot":    {func(o *optTargets) { o.a.View.RequiredSlots["subject_resource"] = decide.SlotResolved }, true, "sim.item:B", true, false, "resolved"},
		"no ranker for that": {func(o *optTargets) { o.a.View.RequiredSlots["subject_resource"] = decide.SlotResolved }, false, "", false, true, ""},
	} {
		o := &optTargets{a: intake.AdmittedIntent{TenantID: tenantA, IntentID: intentID, Version: 1, PrincipalID: user, View: decide.IntentView{Version: 1, RequiredSlots: map[string]decide.SlotStatus{"subject_resource": decide.SlotAmbiguous}}},
			tc: intake.TargetCandidates{Disambiguation: intake.Disambiguation{Floor: 50}, Refs: map[string]string{"cand_a": "sim.item:A", "cand_b": "sim.item:B"},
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

// AMB-03 (REQ-AMB-005, REQ-CTX-006; INV-06, INV-12): the words of a person are compared with every label of the candidates that were offered, read as the session, and only while all of them still stand.
func TestAMB03TheOfferedCandidatesAreDescribedByEveryLabelWhileAllOfThemStand(t *testing.T) {
	s := understanding.Session{TenantID: tenantA, PrincipalID: user}
	for name, c := range map[string]struct {
		mut func(*optTargets)
		ok  bool
		err bool
	}{
		"as they were":      {func(*optTargets) {}, true, false},
		"one below floor":   {func(o *optTargets) { o.tc.Ranked[1].Score = 49 }, false, false},
		"one gone":          {func(o *optTargets) { o.tc.Ranked = o.tc.Ranked[:2] }, false, false},
		"a failed read":     {func(o *optTargets) { o.err = errors.New("synthetic") }, false, true},
		"another principal": {func(o *optTargets) { o.a.PrincipalID = "usr_other" }, false, true},
		"another tenant":    {func(o *optTargets) { o.a.TenantID = "ten_other" }, false, true},
		"another version":   {func(o *optTargets) { o.a.Version = 2 }, false, true},
	} {
		o := &optTargets{a: intake.AdmittedIntent{TenantID: tenantA, IntentID: intentID, Version: 1, PrincipalID: user, View: decide.IntentView{Version: 1, RequiredSlots: map[string]decide.SlotStatus{"subject_resource": decide.SlotAmbiguous}}},
			tc: intake.TargetCandidates{Disambiguation: intake.Disambiguation{Floor: 50, AnswerWords: []string{"one"}, AttributeOrder: []decide.AttributeSpec{{Name: "day", LabelTemplate: "on {value}"}, {Name: "place", LabelTemplate: "at {value}"}}},
				Ranked: []intake.RankedCandidate{{Candidate: decide.Candidate{ID: "cand_x", Display: "never offered"}, Score: 95},
					{Candidate: decide.Candidate{ID: "cand_a", Display: "10 on Monday", Attrs: map[string]string{"day": "Monday", "place": "Yaba"}}, Score: 50},
					{Candidate: decide.Candidate{ID: "cand_b", Display: "10 on Friday", Attrs: map[string]string{"day": "Friday"}}, Score: 80}}}}
		c.mut(o)
		got, words, ok, err := trustport.OptionTargets{Intents: o, Candidates: o}.Described(tctx(t), s, intentID, 1, "subject_resource", []string{"cand_b", "cand_a"})
		if ok != c.ok || (err != nil) != c.err {
			t.Errorf("%s: %v %v; want %v, error %v", name, ok, err, c.ok, c.err)
		}
		if want := []decide.Described{{ID: "cand_b", Labels: []string{"10 on Friday", "on Friday"}}, {ID: "cand_a", Labels: []string{"10 on Monday", "on Monday", "at Yaba"}}}; c.ok && (!reflect.DeepEqual(got, want) || !reflect.DeepEqual(words, []string{"one"})) {
			t.Errorf("%s: %+v %v; want %+v", name, got, words, want)
		}
		if !c.ok && (got != nil || words != nil) {
			t.Errorf("%s: %+v %v with no match possible", name, got, words)
		}
	}
}
