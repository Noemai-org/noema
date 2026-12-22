package confirm_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// TRU-23 (REQ-TRU-017, REQ-TRU-009; SoT §39 and §43.2a approval invariants (a) and (b); INV-25, INV-12, INV-17; SYNTHETIC): no initiator of any actor kind approves their own action, and an
// approver's authority is shown to be in force at the time of the answer. Every identifier is synthetic.

func reqFor(requirement, requester string, also ...string) confirm.Request {
	r := request(requirement)
	r.RequesterID, r.AlsoInitiatedBy = requester, also
	return r
}

// (a) The gap TRU-21 found (finding 3): a requester who holds a ROLE:<role> requirement's role approved their own request, because Resolve did not exclude the requester.
func TestARequesterWhoHoldsTheRolesCannotApproveTheirOwnRoleRequest(t *testing.T) {
	req := reqFor("ROLE:supervisor", "prn_req")
	got, err := confirm.Resolve(req, event("prn_req", []string{"supervisor"}, confirm.Accept, 10), base)
	if err != nil || got != confirm.NotEligible {
		t.Fatalf("the requester answered their own ROLE request: %s (%v), want APPROVER_NOT_ELIGIBLE", got, err)
	}
	if other, _ := confirm.Resolve(req, event("prn_boss", []string{"supervisor"}, confirm.Accept, 10), base); other != confirm.Proceed {
		t.Fatalf("a different holder of the role was refused: %s", other)
	}
}

// (a) A DECLINE by the initiator is no answer either: it would close the request for the person who may approve it (first answer wins).
func TestTheInitiatorCannotDeclineTheirOwnRoleOrMakerCheckerRequestEither(t *testing.T) {
	for _, requirement := range []string{"ROLE:supervisor", "MAKER_CHECKER"} {
		req := reqFor(requirement, "prn_req")
		got, _ := confirm.Resolve(req, event("prn_req", []string{"supervisor", confirm.ApproverRole}, confirm.Decline, 10), base)
		if got != confirm.NotEligible {
			t.Fatalf("%s: the initiator's DECLINE resolved to %s", requirement, got)
		}
	}
}

// (a) A request whose requester was not recorded cannot show that the approver is someone else: a ROLE request fails closed as MAKER_CHECKER already does.
func TestARoleRequestWithNoRecordedRequesterIsEligibleToNobody(t *testing.T) {
	req := reqFor("ROLE:supervisor", "")
	if got, _ := confirm.Resolve(req, event("prn_boss", []string{"supervisor"}, confirm.Accept, 10), base); got != confirm.NotEligible {
		t.Fatalf("a ROLE request with no requester resolved to %s", got)
	}
}

// (a) The kind of the initiator does not matter: an agent's or a service's own principal cannot approve its own proposal, whatever roles the session says it holds.
func TestNoInitiatorOfAnyActorKindApprovesTheirOwnAction(t *testing.T) {
	for _, id := range []string{"usr_01SYNTH", "agt_01SYNTH", "svc_01SYNTH", "prn_req"} {
		for _, requirement := range []string{"MAKER_CHECKER", "ROLE:supervisor", "ROLE:approver"} {
			req := reqFor(requirement, id)
			got, err := confirm.Resolve(req, event(id, []string{confirm.ApproverRole, "supervisor"}, confirm.Accept, 10), base)
			if err != nil || got != confirm.NotEligible {
				t.Fatalf("%s approved their own %s request: %s (%v)", id, requirement, got, err)
			}
		}
	}
}

// (a) The same person under two principals: an agent acts for a person; the person's own principal is in the delegation chain of the request and may not approve it.
func TestAPersonBehindAnAgentCannotApproveWhatTheAgentProposed(t *testing.T) {
	for _, requirement := range []string{"MAKER_CHECKER", "ROLE:supervisor"} {
		req := reqFor(requirement, "agt_01SYNTH", "usr_01PERSON", "usr_01MANAGER")
		for _, behind := range []string{"usr_01PERSON", "usr_01MANAGER"} {
			got, err := confirm.Resolve(req, event(behind, []string{confirm.ApproverRole, "supervisor"}, confirm.Accept, 10), base)
			if err != nil || got != confirm.NotEligible {
				t.Fatalf("%s, a principal behind the requester, resolved %s request: %s (%v)", behind, requirement, got, err)
			}
		}
		if got, _ := confirm.Resolve(req, event("prn_boss", []string{confirm.ApproverRole, "supervisor"}, confirm.Accept, 10), base); got != confirm.Proceed {
			t.Fatalf("%s: someone outside the chain was refused: %s", requirement, got)
		}
	}
}

// (a) The same holds for the approval evidence: a token for a principal behind the requester is refused as a self-approval.
func TestEvidenceOfAPrincipalBehindTheRequesterIsASelfApproval(t *testing.T) {
	for _, requirement := range []string{"MAKER_CHECKER", "ROLE:supervisor"} {
		req := confirm.Request{ID: "cr_1", Binding: binding, Requirement: requirement, RequesterID: "agt_1", AlsoInitiatedBy: []string{"usr_2"}}
		if _, err := confirm.CheckEvidence(policy, req, t0, forApprover(), good(t), t0.Add(2*time.Minute)); !errors.Is(err, confirm.ErrEvidenceSelf) {
			t.Fatalf("%s: err = %v, want ErrEvidenceSelf", requirement, err)
		}
	}
}

// (a) SELF is the customer's confirmation of the customer's own action and is unaffected: the requester answers it, and an empty delegation chain changes nothing.
func TestSelfConfirmationIsUnaffected(t *testing.T) {
	req := reqFor("SELF", "prn_req")
	if got, _ := confirm.Resolve(req, event("prn_req", nil, confirm.Accept, 10), base); got != confirm.Proceed {
		t.Fatalf("SELF by the requester: %s", got)
	}
	if got, _ := confirm.Resolve(req, event("prn_other", nil, confirm.Accept, 10), base); got != confirm.NotEligible {
		t.Fatalf("SELF by another principal: %s", got)
	}
}

type standingFake struct {
	by    map[string]confirm.Standing
	err   error
	asked []string
}

func (f *standingFake) Standing(_ context.Context, tenant, principal string) (confirm.Standing, error) {
	f.asked = append(f.asked, tenant+"/"+principal)
	if f.err != nil {
		return "", f.err
	}
	s, ok := f.by[principal]
	if !ok {
		return "", nil
	}
	return s, nil
}

func standingCtx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

// (b) and (d): authority is in force only when the source says ACTIVE for every principal asked about. Everything else is a refusal.
func TestStandingIsInForceOnlyWhenEveryPrincipalIsActive(t *testing.T) {
	active := &standingFake{by: map[string]confirm.Standing{"usr_a": confirm.StandingActive, "usr_b": confirm.StandingActive}}
	if err := confirm.CheckStanding(standingCtx(t), active, "ten_a", "usr_a", "usr_b"); err != nil {
		t.Fatalf("two active principals: %v", err)
	}
	if len(active.asked) != 2 || active.asked[0] != "ten_a/usr_a" {
		t.Fatalf("the source was asked %v", active.asked)
	}
	cases := map[string]struct {
		src    confirm.StandingSource
		tenant string
		ids    []string
	}{
		"one revoked":         {&standingFake{by: map[string]confirm.Standing{"usr_a": confirm.StandingActive, "usr_b": confirm.StandingRevoked}}, "ten_a", []string{"usr_a", "usr_b"}},
		"the first revoked":   {&standingFake{by: map[string]confirm.Standing{"usr_a": confirm.StandingRevoked, "usr_b": confirm.StandingActive}}, "ten_a", []string{"usr_a", "usr_b"}},
		"unknown principal":   {&standingFake{by: map[string]confirm.Standing{}}, "ten_a", []string{"usr_a"}},
		"an odd value":        {&standingFake{by: map[string]confirm.Standing{"usr_a": "active"}}, "ten_a", []string{"usr_a"}},
		"the source failed":   {&standingFake{err: errors.New("down")}, "ten_a", []string{"usr_a"}},
		"no source":           {nil, "ten_a", []string{"usr_a"}},
		"no principal at all": {active, "ten_a", nil},
		"an empty principal":  {active, "ten_a", []string{"usr_a", ""}},
		"an empty tenant":     {active, "", []string{"usr_a"}},
	}
	for name, c := range cases {
		if err := confirm.CheckStanding(standingCtx(t), c.src, c.tenant, c.ids...); !errors.Is(err, confirm.ErrStanding) {
			t.Errorf("%s: err = %v, want ErrStanding", name, err)
		}
	}
}

// A call with no deadline is refused, and so is a context that is already over (the Go standard of AGENTS §7).
func TestStandingNeedsALiveContextWithADeadline(t *testing.T) {
	src := &standingFake{by: map[string]confirm.Standing{"usr_a": confirm.StandingActive}}
	if err := confirm.CheckStanding(context.Background(), src, "ten_a", "usr_a"); !errors.Is(err, confirm.ErrStanding) {
		t.Fatalf("no deadline: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	cancel()
	if err := confirm.CheckStanding(ctx, src, "ten_a", "usr_a"); !errors.Is(err, confirm.ErrStanding) {
		t.Fatalf("cancelled: %v", err)
	}
}

// (b) A source that cannot answer is told apart from a principal that is revoked: both refuse, only the first is worth a retry.
func TestAFailedSourceIsUnavailableAndARevokedPrincipalIsNot(t *testing.T) {
	down := &standingFake{err: errors.New("down")}
	err := confirm.CheckStanding(standingCtx(t), down, "ten_a", "usr_a")
	if !errors.Is(err, confirm.ErrStanding) || !errors.Is(err, confirm.ErrStandingUnavailable) {
		t.Fatalf("a failed source: %v, want ErrStanding and ErrStandingUnavailable", err)
	}
	revoked := &standingFake{by: map[string]confirm.Standing{"usr_a": confirm.StandingRevoked}}
	err = confirm.CheckStanding(standingCtx(t), revoked, "ten_a", "usr_a")
	if !errors.Is(err, confirm.ErrStanding) || errors.Is(err, confirm.ErrStandingUnavailable) {
		t.Fatalf("a revoked principal: %v, want ErrStanding and not ErrStandingUnavailable", err)
	}
}
