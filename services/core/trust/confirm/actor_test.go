package confirm_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// BEN-39 P8 (A1490: "SELF is ineligible for an agent"; A1557; OD-P-232 open; REQ-TRU-009, INV-25, AGENT-16; SYNTHETIC): a request an agent made can never be confirmed by the
// person it acts for under SELF, because an agent may drive that person's own session; and a pack rule that requires STEP_UP for an actor kind fails closed until the approval
// carries verified STEP_UP evidence.

func TestTheActorKindsAreTheContracts(t *testing.T) {
	want := []contracts.EnumsV4ActorKind{contracts.EnumsV4ActorKindHUMAN, contracts.EnumsV4ActorKindSERVICE, contracts.EnumsV4ActorKindAGENT}
	got := confirm.ActorKinds()
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != string(want[i]) {
			t.Fatalf("%v, want %v", got, want)
		}
	}
	if confirm.ActorKindAgent != string(contracts.EnumsV4ActorKindAGENT) {
		t.Fatal(confirm.ActorKindAgent)
	}
}

// A SELF requirement is never created for an agent's request; every other requirement and every other kind is unchanged. An unknown kind is refused, never read as HUMAN.
func TestASelfRequirementIsRefusedForAnAgentAtCreation(t *testing.T) {
	for _, tc := range []struct {
		req, kind string
		want      error
	}{
		{"SELF", "AGENT", confirm.ErrSelfIneligibleForAgent},
		{"SELF", "HUMAN", nil},
		{"SELF", "SERVICE", nil},
		{"SELF", "", nil},
		{"MAKER_CHECKER", "AGENT", nil},
		// A1678 (A1496): an agent's request never reaches a role confirmation; only MAKER_CHECKER (the approver channel) remains for it.
		{"ROLE:approver", "AGENT", confirm.ErrRoleIneligibleForAgent},
		{"ROLE:holder", "AGENT", confirm.ErrRoleIneligibleForAgent},
		{"ROLE:approver", "HUMAN", nil},
		{"ROLE:holder", "HUMAN", nil},
		{"ROLE:approver", "SERVICE", nil},
		{"ROLE:holder", "", nil},
		{"SELF", "agent", confirm.ErrActorKind},
		{"MAKER_CHECKER", "ROBOT", confirm.ErrActorKind},
	} {
		if err := confirm.CheckRequirementFor(tc.req, tc.kind); !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
			t.Errorf("%s for %q: %v, want %v", tc.req, tc.kind, err, tc.want)
		}
	}
}

// At resolution, too: the represented person answering their own agent's SELF request is not eligible, whatever they answer and however fresh the binding.
func TestTheRepresentedPersonCannotSelfConfirmTheirAgentsRequest(t *testing.T) {
	req := request("SELF")
	for _, resp := range []confirm.Response{confirm.Accept, confirm.Decline} {
		got, err := confirm.ResolveFor(req, "AGENT", event("prn_req", nil, resp, 10), base)
		if err != nil || got != confirm.NotEligible || got.MayLeadToGrant() {
			t.Fatalf("%s: %s %v", resp, got, err)
		}
	}
	if got, err := confirm.ResolveFor(req, "HUMAN", event("prn_req", nil, confirm.Accept, 10), base); err != nil || got != confirm.Proceed {
		t.Fatalf("a human's own SELF request: %s %v", got, err)
	}
	if got, err := confirm.ResolveFor(request("MAKER_CHECKER"), "AGENT", event("prn_chk", []string{confirm.ApproverRole}, confirm.Accept, 10), base); err != nil || got != confirm.Proceed {
		t.Fatalf("a checker for an agent's request: %s %v", got, err)
	}
	if got, err := confirm.ResolveFor(request("MAKER_CHECKER"), "AGENT", event("prn_req", []string{confirm.ApproverRole}, confirm.Accept, 10), base); err != nil || got != confirm.NotEligible {
		t.Fatalf("the represented person as checker: %s %v", got, err)
	}
	if got, err := confirm.ResolveFor(req, "ROBOT", event("prn_req", nil, confirm.Accept, 10), base); !errors.Is(err, confirm.ErrActorKind) || got != "" {
		t.Fatalf("an unknown kind: %s %v", got, err)
	}
	// The order of Resolve is kept: a wrong request is WRONG_REQUEST and an expired one EXPIRED before eligibility.
	wrong := event("prn_req", nil, confirm.Accept, 10)
	wrong.RequestID = "cfr_2"
	if got, _ := confirm.ResolveFor(req, "AGENT", wrong, base); got != confirm.WrongRequest {
		t.Fatalf("a wrong request: %s", got)
	}
	if got, _ := confirm.ResolveFor(req, "AGENT", event("prn_req", nil, confirm.Accept, 1001), base); got != confirm.Expired {
		t.Fatalf("an expired request: %s", got)
	}
}

// Evidence too: the person's own step-up token cannot answer their agent's SELF request.
func TestStepUpEvidenceCannotSelfConfirmAnAgentsRequest(t *testing.T) {
	selfReq := makerRequest()
	selfReq.Requirement = "SELF"
	selfSession := forApprover()
	selfSession.ApproverID = "usr_1"
	selfToken := good(t)
	selfToken.SubjectID = "usr_1"
	if got, err := confirm.CheckEvidenceFor(policy, selfReq, "AGENT", t0, selfSession, selfToken, t0.Add(2*time.Minute)); !errors.Is(err, confirm.ErrEvidenceSelf) || got != "" {
		t.Fatalf("%q %v", got, err)
	}
	if got, err := confirm.CheckEvidenceFor(policy, selfReq, "HUMAN", t0, selfSession, selfToken, t0.Add(2*time.Minute)); err != nil || got != confirm.AssuranceStepUp {
		t.Fatalf("a human's own: %q %v", got, err)
	}
	if got, err := confirm.CheckEvidenceFor(policy, makerRequest(), "AGENT", t0, forApprover(), good(t), t0.Add(2*time.Minute)); err != nil || got != confirm.AssuranceStepUp {
		t.Fatalf("a checker's evidence for an agent's request: %q %v", got, err)
	}
	if _, err := confirm.CheckEvidenceFor(policy, makerRequest(), "ROBOT", t0, forApprover(), good(t), t0.Add(2*time.Minute)); !errors.Is(err, confirm.ErrActorKind) {
		t.Fatalf("an unknown kind: %v", err)
	}
}

// A1557: the pack's rule names the kinds STEP_UP is required for; no list is a default. RequiredAssurance reads the list; CheckAssurance fails closed.
func TestAStepUpRequirementFailsClosed(t *testing.T) {
	kinds := []string{"AGENT"}
	if got, err := confirm.RequiredAssurance(kinds, "AGENT"); err != nil || got != confirm.AssuranceStepUp {
		t.Fatalf("%q %v", got, err)
	}
	for _, k := range []string{"HUMAN", "SERVICE", ""} {
		if got, err := confirm.RequiredAssurance(kinds, k); err != nil || got != "" {
			t.Fatalf("%q: %q %v", k, got, err)
		}
	}
	if got, err := confirm.RequiredAssurance(nil, "AGENT"); err != nil || got != "" {
		t.Fatalf("no rule, no requirement (A1557, no default): %q %v", got, err)
	}
	for _, bad := range [][]string{{"ROBOT"}, {""}, {"agent"}} {
		if _, err := confirm.RequiredAssurance(bad, "AGENT"); !errors.Is(err, confirm.ErrActorKind) {
			t.Fatalf("%v: %v", bad, err)
		}
	}
	if _, err := confirm.RequiredAssurance(kinds, "ROBOT"); !errors.Is(err, confirm.ErrActorKind) {
		t.Fatal("an unknown request kind")
	}

	for _, tc := range []struct {
		required, earned string
		ok               bool
	}{
		{"", "", true},
		{"", confirm.AssuranceStepUp, true},
		{confirm.AssuranceStepUp, confirm.AssuranceStepUp, true},
		{confirm.AssuranceStepUp, "", false},
		{confirm.AssuranceStepUp, "SESSION", false},
		{confirm.AssuranceStepUp, "UNSPECIFIED", false},
		{confirm.AssuranceStepUp, "step_up", false},
		{"SESSION", "SESSION", false},
		{"UNSPECIFIED", "", false},
	} {
		err := confirm.CheckAssurance(tc.required, tc.earned)
		if tc.ok != (err == nil) || (!tc.ok && !errors.Is(err, confirm.ErrAssuranceNotMet)) {
			t.Errorf("required %q earned %q: %v", tc.required, tc.earned, err)
		}
	}
}

// A1678 (A1496; SR B1): an agent's request never reaches a role confirmation. ROLE:holder and ROLE:approver (any ROLE:<role>; the pack names its roles) are APPROVER_NOT_ELIGIBLE for an AGENT request whoever answers,
// the represented person or another holder of the role, and whatever the reply; a human's role request resolves as before; Resolve's order (request, expiry) is kept.
func TestAnAgentsRequestNeverReachesARoleConfirmation(t *testing.T) {
	for _, requirement := range []string{"ROLE:holder", "ROLE:approver"} {
		role := requirement[len("ROLE:"):]
		req := request(requirement)
		for _, approver := range []string{"prn_req", "prn_other"} {
			for _, resp := range []confirm.Response{confirm.Accept, confirm.Decline} {
				got, err := confirm.ResolveFor(req, "AGENT", event(approver, []string{role}, resp, 10), base)
				if err != nil || got != confirm.NotEligible || got.MayLeadToGrant() {
					t.Fatalf("%s answered by %s (%s) for an agent: %s %v", requirement, approver, resp, got, err)
				}
			}
			// TRU-23 (SoT section 39, no initiator approves their own request): the requester is refused whatever their kind and role, so a human's role request is answered by another holder.
			want := confirm.Proceed
			if approver == "prn_req" {
				want = confirm.NotEligible
			}
			if got, err := confirm.ResolveFor(req, "HUMAN", event(approver, []string{role}, confirm.Accept, 10), base); err != nil || got != want {
				t.Fatalf("%s answered by %s for a human: %s %v", requirement, approver, got, err)
			}
			if got, err := confirm.ResolveFor(req, "", event(approver, []string{role}, confirm.Accept, 10), base); err != nil || got != want {
				t.Fatalf("%s answered by %s with no kind: %s %v", requirement, approver, got, err)
			}
		}
		wrong := event("prn_other", []string{role}, confirm.Accept, 10)
		wrong.RequestID = "cfr_2"
		if got, _ := confirm.ResolveFor(req, "AGENT", wrong, base); got != confirm.WrongRequest {
			t.Fatalf("%s, a wrong request: %s", requirement, got)
		}
		if got, _ := confirm.ResolveFor(req, "AGENT", event("prn_other", []string{role}, confirm.Accept, 1001), base); got != confirm.Expired {
			t.Fatalf("%s, an expired request: %s", requirement, got)
		}
	}
}

// A1678 (A1496): approval evidence never answers a role requirement on an agent's request, not even a checker's valid step-up token; a human's is judged as before.
func TestEvidenceNeverAnswersARoleRequirementOnAnAgentsRequest(t *testing.T) {
	for _, requirement := range []string{"ROLE:holder", "ROLE:approver"} {
		req := makerRequest()
		req.Requirement = requirement
		if got, err := confirm.CheckEvidenceFor(policy, req, "AGENT", t0, forApprover(), good(t), t0.Add(2*time.Minute)); !errors.Is(err, confirm.ErrRoleIneligibleForAgent) || got != "" {
			t.Fatalf("%s for an agent: %q %v", requirement, got, err)
		}
		if got, err := confirm.CheckEvidenceFor(policy, req, "HUMAN", t0, forApprover(), good(t), t0.Add(2*time.Minute)); err != nil || got != confirm.AssuranceStepUp {
			t.Fatalf("%s for a human: %q %v", requirement, got, err)
		}
	}
	bad := policy
	bad.MaxAge = 0
	req := makerRequest()
	req.Requirement = "ROLE:approver"
	if _, err := confirm.CheckEvidenceFor(bad, req, "AGENT", t0, forApprover(), good(t), t0.Add(2*time.Minute)); !errors.Is(err, confirm.ErrEvidencePolicy) {
		t.Fatalf("the policy is still checked first: %v", err)
	}
}
