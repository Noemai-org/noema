package trustport_test

// TRU-23 (REQ-TRU-017 (b), (d), REQ-TRU-009; SoT §39: "approval is not permission to dispatch"; INV-17, INV-25; SYNTHETIC): after the approval and before the grant, Trust shows the approver's
// and the initiating principal's authority in force, and the grant rests on the same binding the approval was given for. Status is pure: it answers Given only when everything holds.

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type cpStanding struct {
	mu    sync.Mutex
	by    map[string]confirm.Standing
	err   error
	asked []string
}

func (s *cpStanding) Standing(_ context.Context, tenant, principal string) (confirm.Standing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, tenant+"/"+principal)
	if s.err != nil {
		return "", s.err
	}
	return s.by[principal], nil
}

func cpActive(ids ...string) *cpStanding {
	s := &cpStanding{by: map[string]confirm.Standing{}}
	for _, id := range ids {
		s.by[id] = confirm.StandingActive
	}
	return s
}

func cpBuildStanding(t *testing.T, requirement string, st *cpStore, src confirm.StandingSource) *cpWorld {
	t.Helper()
	w := &cpWorld{pol: &cpPolicy{terms: trustport.ConfirmationTerms{Required: true, Requirement: requirement, ExpiresIn: cpTTL}}, st: st, pl: &cpPlanner{hash: "sha256:dd"}}
	p, err := trustport.NewConfirmationPath(trustport.ConfirmationDeps{Policy: w.pol, Store: w.st, Planner: w.pl, Clock: clock.NewManual(cpNow), Standing: src})
	if err != nil {
		t.Fatal(err)
	}
	w.path = p
	return w
}

// (d) With both in force the confirmation is Given, and the source was asked about the session's tenant, the approver and the initiating principal.
func TestAGivenConfirmationNeedsTheApproverAndTheInitiatorInForce(t *testing.T) {
	src := cpActive("prn_1", "prn_2")
	w := cpBuildStanding(t, "MAKER_CHECKER", &cpStore{req: cpAnswered("MAKER_CHECKER", cpAccept("prn_2", "approver")), found: true}, src)
	got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
	if err != nil || got.Status != intake.ConfirmationGiven || got.EventID != "cfe_1" {
		t.Fatalf("got %+v %v", got, err)
	}
	if len(src.asked) != 2 || src.asked[0] != "ten_1/prn_2" || src.asked[1] != "ten_1/prn_1" {
		t.Fatalf("asked %v, want the approver and the initiating principal of the session's tenant", src.asked)
	}
}

// (d) Revoked after the approval and before the grant, the approver or the initiating principal: the approval is refused, never Given, and the Record is told why.
func TestAnApproverOrInitiatorRevokedBetweenApprovalAndGrantMeansNoGrant(t *testing.T) {
	cases := map[string]*cpStanding{
		"the approver is revoked":             {by: map[string]confirm.Standing{"prn_1": confirm.StandingActive, "prn_2": confirm.StandingRevoked}},
		"the initiating principal is revoked": {by: map[string]confirm.Standing{"prn_1": confirm.StandingRevoked, "prn_2": confirm.StandingActive}},
		"both are revoked":                    {by: map[string]confirm.Standing{"prn_1": confirm.StandingRevoked, "prn_2": confirm.StandingRevoked}},
		"the approver is not known":           {by: map[string]confirm.Standing{"prn_1": confirm.StandingActive}},
		"the initiator is not known":          {by: map[string]confirm.Standing{"prn_2": confirm.StandingActive}},
	}
	for name, src := range cases {
		w := cpBuildStanding(t, "MAKER_CHECKER", &cpStore{req: cpAnswered("MAKER_CHECKER", cpAccept("prn_2", "approver")), found: true}, src)
		got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
		if err != nil || got.Status != intake.ConfirmationRefused || got.RequestID != "cfr_1" || got.EventID != "" || got.NewRequest != nil || got.RefusalReason != confirm.RefusalApproverNotEligible {
			t.Errorf("%s: got %+v %v, want Refused for cfr_1 with the reason %s and no event", name, got, err, confirm.RefusalApproverNotEligible)
		}
	}
}

// (d) A source that cannot answer is an error, which the intake turns into UNKNOWN: never Given, never a request, never a refusal that blames the person.
func TestASourceThatCannotAnswerIsAnErrorAndNeverGiven(t *testing.T) {
	boom := errors.New("down")
	w := cpBuildStanding(t, "MAKER_CHECKER", &cpStore{req: cpAnswered("MAKER_CHECKER", cpAccept("prn_2", "approver")), found: true}, &cpStanding{err: boom})
	got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
	if !errors.Is(err, confirm.ErrStandingUnavailable) || got != (intake.Confirmation{}) {
		t.Fatalf("got %+v %v", got, err)
	}
}

// SELF: the approver is the initiator; one question, not two.
func TestASelfConfirmationAsksAboutThePersonOnce(t *testing.T) {
	src := cpActive("prn_1")
	w := cpBuildStanding(t, "SELF", &cpStore{req: cpAnswered("SELF", cpAccept("prn_1")), found: true}, src)
	got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
	if err != nil || got.Status != intake.ConfirmationGiven || len(src.asked) != 1 {
		t.Fatalf("got %+v %v asked %v", got, err, src.asked)
	}
}

// Nothing is asked when nothing could be Given: a pending request, a decline, a changed binding, an expired request and an ineligible answer need no standing to be what they are.
func TestStandingIsOnlyAskedWhereAConfirmationCouldBeGiven(t *testing.T) {
	src := cpActive("prn_1", "prn_2")
	decline := cpAccept("prn_2", "approver")
	decline.Response = confirm.Decline
	for name, st := range map[string]*cpStore{
		"no request":  {found: false},
		"no answer":   {req: cpOpen("MAKER_CHECKER"), found: true},
		"a decline":   {req: cpAnswered("MAKER_CHECKER", decline), found: true},
		"ineligible":  {req: cpAnswered("MAKER_CHECKER", cpAccept("prn_1", "approver")), found: true},
		"wrong roles": {req: cpAnswered("MAKER_CHECKER", cpAccept("prn_2")), found: true},
	} {
		w := cpBuildStanding(t, "MAKER_CHECKER", st, src)
		_, _ = w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
		if len(src.asked) != 0 {
			t.Fatalf("%s: the source was asked %v", name, src.asked)
		}
	}
}

// (d) The grant is bound to the approved action and its state: any change of the evidence, the policy version or the plan since the approval is never Given, even with everyone in force. (The
// other bound values are the stored request's own and are compared again by the database when the ALLOW spends the confirmation: trust/recorder, TestAConfirmationThatDoesNotExistIs...)
func TestAnyChangeOfTheStateOrThePlanSinceTheApprovalIsNeverGiven(t *testing.T) {
	src := cpActive("prn_1", "prn_2")
	cases := map[string]struct {
		fresh func(*intake.FreshBinding)
		plan  string
	}{
		"the evidence changed":       {fresh: func(f *intake.FreshBinding) { f.ConfirmationBindingEvidenceHash = "sha256:c2" }},
		"the policy version changed": {fresh: func(f *intake.FreshBinding) { f.PolicyVersion = "pol_2" }},
		"the plan changed":           {plan: "sha256:ee"},
	}
	for name, c := range cases {
		w := cpBuildStanding(t, "MAKER_CHECKER", &cpStore{req: cpAnswered("MAKER_CHECKER", cpAccept("prn_2", "approver")), found: true}, src)
		if c.plan != "" {
			w.pl.hash = c.plan
		}
		f := cpFresh()
		if c.fresh != nil {
			c.fresh(&f)
		}
		got, err := w.path.Status(cpCtx(t), cpAdmitted(), f)
		if err != nil || got.Status == intake.ConfirmationGiven || got.EventID != "" {
			t.Errorf("%s: got %+v %v, want no Given", name, got, err)
		}
	}
	if len(src.asked) != 0 {
		t.Errorf("the source was asked %v for an approval that could not be given anyway", src.asked)
	}
}

// With no source composed the confirmation is refused, not judged as before (A1787 reverses the state before composition that status/TRU-23.md named).
func TestWithNoSourceComposedTheConfirmationIsRefused(t *testing.T) {
	w := cpBuildStanding(t, "MAKER_CHECKER", &cpStore{req: cpAnswered("MAKER_CHECKER", cpAccept("prn_2", "approver")), found: true}, nil)
	if got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh()); err != nil || got.Status != intake.ConfirmationRefused {
		t.Fatalf("got %+v %v", got, err)
	}
}
