package grants_test

// BEN-39 P5b (A1490 D5 and D13, S4, REQ-EXE-008, INV-03, INV-17; SYNTHETIC data): the grant of a step an agent proposed carries, signed, the actor kind AGENT, the delegation the agent
// acted under and the agent session's assurance, so that Execution's last check before the commit (E8) knows the grant is an agent's. An agent's step is never issued a v1 grant, which
// cannot carry the actor and would read as a person's.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

func agentStep() grants.Step {
	s := step()
	s.Agent = &grants.AgentActor{DelegationRef: "dlg_synth01"}
	return s
}

func TestAnAgentGrantSignsTheActorKindTheDelegationAndTheSessionAssurance(t *testing.T) {
	k := keys(t)
	g, err := issuer(t, k).IssueStepV2(context.Background(), decision(t, decide.Allow), agentStep())
	if err != nil {
		t.Fatal(err)
	}
	if g.ActorKind == nil || *g.ActorKind != contracts.EnumsV2ActorKindAGENT || g.DelegationRef == nil || string(*g.DelegationRef) != "dlg_synth01" ||
		g.Assurance == nil || *g.Assurance != contracts.EnumsV2AssuranceSESSION {
		t.Fatalf("actor %v delegation %v assurance %v; want AGENT, dlg_synth01, SESSION", g.ActorKind, g.DelegationRef, g.Assurance)
	}
	if g.SlotKey != nil || g.SlotEpoch != nil || g.SchemaVersion != "2.0" {
		t.Fatalf("an unslotted agent grant: slot %v epoch %v schema %q", g.SlotKey, g.SlotEpoch, g.SchemaVersion)
	}
	if err := k.VerifyV2(g); err != nil {
		t.Fatalf("a freshly issued agent grant does not verify: %v", err)
	}
	human := contracts.EnumsV2ActorKindHUMAN
	forged := g
	forged.ActorKind = &human
	if err := k.VerifyV2(forged); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("an agent grant relabelled HUMAN verified: %v", err)
	}
	other := contracts.CommonV2DelegationId("dlg_synth02")
	forged = g
	forged.DelegationRef = &other
	if err := k.VerifyV2(forged); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("an agent grant with another delegation verified: %v", err)
	}
	forged = g
	forged.ActorKind, forged.DelegationRef, forged.Assurance = nil, nil, nil
	if err := k.VerifyV2(forged); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("an agent grant stripped of its actor verified: %v", err)
	}
}

func TestAGovernedAgentGrantCarriesItsSlotAndItsActor(t *testing.T) {
	k := keys(t)
	s := agentStep()
	sl := slot()
	s.Slot = &sl
	g, err := issuer(t, k).IssueStepV2(context.Background(), decision(t, decide.Allow), s)
	if err != nil {
		t.Fatal(err)
	}
	if g.SlotKey == nil || g.SlotEpoch == nil || g.ActorKind == nil || *g.ActorKind != contracts.EnumsV2ActorKindAGENT {
		t.Fatalf("slot %v epoch %v actor %v", g.SlotKey, g.SlotEpoch, g.ActorKind)
	}
	if err := k.VerifyV2(g); err != nil {
		t.Fatal(err)
	}
}

func TestAPersonsGrantCarriesNoActor(t *testing.T) {
	g, err := issuer(t, keys(t)).IssueV2(context.Background(), decision(t, decide.Allow), step(), slot())
	if err != nil {
		t.Fatal(err)
	}
	if g.ActorKind != nil || g.DelegationRef != nil || g.Assurance != nil {
		t.Fatalf("a person's grant carries actor %v delegation %v assurance %v", g.ActorKind, g.DelegationRef, g.Assurance)
	}
	sl := slot()
	s := step()
	s.Slot = &sl
	if g, err = issuer(t, keys(t)).IssueStepV2(context.Background(), decision(t, decide.Allow), s); err != nil || g.ActorKind != nil {
		t.Fatalf("IssueStepV2 of a person's governed step: actor %v, %v", g.ActorKind, err)
	}
}

func TestAnAgentStepIsNeverIssuedAV1Grant(t *testing.T) {
	if _, err := issuer(t, keys(t)).Issue(context.Background(), decision(t, decide.Allow), agentStep()); !errors.Is(err, grants.ErrStep) {
		t.Fatalf("an agent's step was issued a v1 grant, which reads as a person's: %v", err)
	}
}

func TestIssueStepV2RefusesAStepThatIsNeitherGovernedNorAnAgents(t *testing.T) {
	if _, err := issuer(t, keys(t)).IssueStepV2(context.Background(), decision(t, decide.Allow), step()); !errors.Is(err, grants.ErrStep) {
		t.Fatalf("a plain step was issued a v2 grant: %v", err)
	}
}

func TestAnAgentGrantNeedsAWellFormedDelegation(t *testing.T) {
	for _, ref := range []string{"", "dlg_", "dlg_a", "del_synth01", "dlg_synth 01", "dlg_" + "0123456789012345678901234567890123"} {
		s := agentStep()
		s.Agent.DelegationRef = ref
		if _, err := issuer(t, keys(t)).IssueStepV2(context.Background(), decision(t, decide.Allow), s); !errors.Is(err, grants.ErrStep) {
			t.Errorf("delegation %q: %v; want ErrStep", ref, err)
		}
	}
}
