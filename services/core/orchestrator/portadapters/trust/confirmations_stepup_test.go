package trustport_test

// BEN-39 P8 wiring (A1557; A1490; OD-P-232 open; REQ-TRU-009, INV-25, AGENT-16): a pack rule may require STEP_UP assurance of the confirmation of a request an actor kind made.
// Nothing in production earns STEP_UP yet (TRU-15's evidence check has no caller), so such a requirement cannot be met: the adapter refuses, before any store is read, to ask for
// or to give a confirmation it governs (fail closed). A requirement for another kind, and an intent with no kind (every person's intent), are unchanged. SYNTHETIC data.

import (
	"errors"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func cpAgentAdmitted() intake.AdmittedIntent {
	a := cpAdmitted()
	a.Agent = &intake.AgentActor{DelegationRef: "dlg_1"}
	return a
}

func TestAStepUpRequirementForAnAgentIsRefusedBeforeAnyRequestOrAnswer(t *testing.T) {
	for name, st := range map[string]*cpStore{
		"no request yet":     {},
		"an open request":    {req: cpOpen("MAKER_CHECKER"), found: true},
		"an accepted answer": {req: cpAnswered("MAKER_CHECKER", cpAccept("prn_2", "approver")), found: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := cpBuild(t, "MAKER_CHECKER", st)
			w.pol.terms.StepUpKinds = []string{confirm.ActorKindAgent}
			got, err := w.path.Status(cpCtx(t), cpAgentAdmitted(), cpFresh())
			if !errors.Is(err, confirm.ErrAssuranceNotMet) || got != (intake.Confirmation{}) || st.reads != 0 {
				t.Fatalf("got %+v, %v, reads %d; want ErrAssuranceNotMet, nothing, no read", got, err, st.reads)
			}
		})
	}
}

func TestAStepUpRequirementForAnotherKindOrNoneLeavesTheConfirmationAsItWas(t *testing.T) {
	for name, c := range map[string]struct {
		kinds []string
		a     intake.AdmittedIntent
	}{
		"an agent, the rule names HUMAN":    {[]string{confirm.ActorKindHuman}, cpAgentAdmitted()},
		"an agent, no rule":                 {nil, cpAgentAdmitted()},
		"a person's intent, the rule AGENT": {[]string{confirm.ActorKindAgent}, cpAdmitted()},
	} {
		t.Run(name, func(t *testing.T) {
			w := cpBuild(t, "MAKER_CHECKER", &cpStore{})
			w.pol.terms.StepUpKinds = c.kinds
			got, err := w.path.Status(cpCtx(t), c.a, cpFresh())
			if err != nil || got.Status != intake.ConfirmationPending || got.NewRequest == nil || *got.NewRequest != *cpNewRequest("MAKER_CHECKER") {
				t.Fatalf("got %+v, %v; want a pending new request", got, err)
			}
		})
	}
}

func TestAStepUpListOutsideTheContractIsAnErrorNeverARequest(t *testing.T) {
	w := cpBuild(t, "MAKER_CHECKER", &cpStore{})
	w.pol.terms.StepUpKinds = []string{"agent"}
	if got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh()); !errors.Is(err, confirm.ErrActorKind) || got != (intake.Confirmation{}) {
		t.Fatalf("got %+v, %v; want ErrActorKind", got, err)
	}
}

// BEN-39 P6b item 10 (A1678, A1496, A1490; REQ-TRU-009, INV-25): when a fresh evaluation reads an answered request, the resolution is confirm.ResolveFor with the stored intent's actor
// kind (AGENT for an agent's proposal, none for a person's intent). An answer to an agent's request under SELF or any ROLE requirement never proceeds, whoever gave it; MAKER_CHECKER
// and every person's request resolve as before.
func TestAnAnswerToAnAgentsSelfOrRoleRequestNeverProceeds(t *testing.T) {
	for _, c := range []struct {
		requirement string
		ev          confirm.Event
	}{
		{"SELF", cpAccept("prn_1")},
		{"ROLE:supervisor", cpAccept("prn_2", "supervisor")},
		{"ROLE:approver", cpAccept("prn_2", "approver")},
	} {
		t.Run(c.requirement, func(t *testing.T) {
			st := &cpStore{req: cpAnswered(c.requirement, c.ev), found: true}
			w := cpBuild(t, c.requirement, st)
			if got, err := w.path.Status(cpCtx(t), cpAgentAdmitted(), cpFresh()); !errors.Is(err, trustport.ErrApproverNotEligible) || got.Status == intake.ConfirmationGiven {
				t.Fatalf("an agent's request: %+v, %v; want ErrApproverNotEligible", got, err)
			}
			w = cpBuild(t, c.requirement, &cpStore{req: cpAnswered(c.requirement, c.ev), found: true})
			if got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh()); err != nil || got.Status != intake.ConfirmationGiven {
				t.Fatalf("a person's request: %+v, %v; want Given, as before", got, err)
			}
		})
	}
	w := cpBuild(t, "MAKER_CHECKER", &cpStore{req: cpAnswered("MAKER_CHECKER", cpAccept("prn_2", "approver")), found: true})
	if got, err := w.path.Status(cpCtx(t), cpAgentAdmitted(), cpFresh()); err != nil || got.Status != intake.ConfirmationGiven {
		t.Fatalf("an agent's MAKER_CHECKER request: %+v, %v; want Given", got, err)
	}
}
