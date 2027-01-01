package resume_test

// ING-21 (ruling 2 of 1 Jan 2027; REQ-INP-004; INV-12; EC-C03): an agent follows up on its own investigation by reference. Only the owning agent's session opens it: the session's
// tenant, principal AND agent must be the ones the stored intent names. Another agent's reference, another principal's, another tenant's, a customer's and an unknown one read exactly
// alike (ErrNotFound); all but the unknown and the other tenant's raise a security event. No database: spies. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/resume"
)

var agentSession = understanding.AgentSession{Session: session, AgentID: "agt_01J9X3A1B2C3D4E5F6G7H8J9K0", DelegationRef: "dlg_1"}

const agentActor = "agent:agt_01J9X3A1B2C3D4E5F6G7H8J9K0"

func agentPrior(principal, agent string) intentstore.Admitted {
	p := map[string]any{"principal_id": principal}
	if agent != "" {
		p["agent_id"] = agent
	}
	doc, _ := json.Marshal(map[string]any{"intent_id": "int_1", "version": 1, "principal": p})
	return intentstore.Admitted{TenantID: session.TenantID, IntentID: "int_1", Version: 1, CorrelationID: corr, JSON: doc}
}

func TestTheOwningAgentFollowsUpOnItsOwnInvestigation(t *testing.T) {
	r, rd, st, dn := world(agentPrior(session.PrincipalID, agentSession.AgentID))
	got, err := r.OpenForAgent(context.Background(), agentSession, agentActor, ref)
	if err != nil {
		t.Fatal(err)
	}
	if got.IntentID != "int_1" || len(rd.got) != 1 || rd.got[0] != corr || st.calls != 1 || len(dn.got) != 0 {
		t.Errorf("got %+v; reads %v; states %d; denials %v", got, rd.got, st.calls, dn.got)
	}
}

func TestAnotherAgentsInvestigationIsNotFoundAndRaisesASecurityEvent(t *testing.T) {
	for name, a := range map[string]intentstore.Admitted{
		"another agent of the same principal": agentPrior(session.PrincipalID, "agt_01J9ZZZZZZZZZZZZZZZZZZZZZZ"),
		"another principal's agent":           agentPrior("usr_99999", agentSession.AgentID),
		"a customer's investigation":          agentPrior(session.PrincipalID, ""),
	} {
		r, _, st, dn := world(a)
		if _, err := r.OpenForAgent(context.Background(), agentSession, agentActor, ref); !errors.Is(err, resume.ErrNotFound) {
			t.Errorf("%s: err %v, want ErrNotFound", name, err)
		}
		if len(dn.got) != 1 || dn.got[0] != session.TenantID+"|"+agentActor+"|"+corr || st.calls != 0 {
			t.Errorf("%s: denials %v, state reads %d; want one security event for the session's tenant, actor and chain, and no state read", name, dn.got, st.calls)
		}
	}
}

func TestACrossTenantOrUnknownReferenceIsNotFoundWithNoSecurityEvent(t *testing.T) {
	other := agentPrior(session.PrincipalID, agentSession.AgentID)
	other.TenantID = "ten_other"
	foreign, _, _, dn1 := world(other)
	unknown, _, _, dn2 := world(intentstore.Admitted{})
	unknown.Reader.(*readerSpy).err = intentstore.ErrNotFound
	var first error
	for name, r := range map[string]resume.Resolver{"cross-tenant": foreign, "unknown": unknown} {
		_, err := r.OpenForAgent(context.Background(), agentSession, agentActor, ref)
		if !errors.Is(err, resume.ErrNotFound) {
			t.Errorf("%s: err %v", name, err)
		}
		if first == nil {
			first = err
		} else if err.Error() != first.Error() {
			t.Errorf("%s: %q differs from %q", name, err, first)
		}
	}
	if len(dn1.got)+len(dn2.got) != 0 {
		t.Errorf("a reference of no tenant's investigation raised security events: %v %v", dn1.got, dn2.got)
	}
}

func TestTheAnswerForAnotherAgentIsTheAnswerForAMissingReference(t *testing.T) {
	missing, _, _, _ := world(intentstore.Admitted{})
	missing.Reader.(*readerSpy).err = intentstore.ErrNotFound
	other, _, _, _ := world(agentPrior(session.PrincipalID, "agt_01J9ZZZZZZZZZZZZZZZZZZZZZZ"))
	_, e1 := missing.OpenForAgent(context.Background(), agentSession, agentActor, ref)
	_, e2 := other.OpenForAgent(context.Background(), agentSession, agentActor, ref)
	if e1 == nil || e2 == nil || e1.Error() != e2.Error() {
		t.Fatalf("missing %v, another agent's %v: they must read the same", e1, e2)
	}
}

func TestAnAgentSessionWithoutAnAgentOrAnInvalidOneReadsNothing(t *testing.T) {
	noAgent := agentSession
	noAgent.AgentID = ""
	invalid := agentSession
	invalid.Session.TenantID = ""
	for name, s := range map[string]understanding.AgentSession{"no agent": noAgent, "invalid session": invalid} {
		r, rd, _, dn := world(agentPrior(session.PrincipalID, agentSession.AgentID))
		if _, err := r.OpenForAgent(context.Background(), s, agentActor, ref); !errors.Is(err, resume.ErrNotFound) || len(rd.got) != 0 || len(dn.got) != 0 {
			t.Errorf("%s: err %v, reads %v, denials %v; want ErrNotFound and nothing read", name, err, rd.got, dn.got)
		}
	}
}

func TestAnEndedInvestigationOfTheOwningAgentIsTerminalAndAnotherAgentsIsNot(t *testing.T) {
	own, _, st, _ := world(agentPrior(session.PrincipalID, agentSession.AgentID))
	st.ended = true
	if _, err := own.OpenForAgent(context.Background(), agentSession, agentActor, ref); !errors.Is(err, resume.ErrTerminal) {
		t.Errorf("owner: err %v, want ErrTerminal", err)
	}
	other, _, st2, _ := world(agentPrior(session.PrincipalID, "agt_01J9ZZZZZZZZZZZZZZZZZZZZZZ"))
	st2.ended = true
	if _, err := other.OpenForAgent(context.Background(), agentSession, agentActor, ref); !errors.Is(err, resume.ErrNotFound) || st2.calls != 0 {
		t.Errorf("another agent: err %v, state reads %d; the ownership check comes before the state", err, st2.calls)
	}
}

func TestAnIncompleteResolverIsAConfigurationErrorForAnAgentToo(t *testing.T) {
	if _, err := (resume.Resolver{}).OpenForAgent(context.Background(), agentSession, agentActor, ref); err == nil || errors.Is(err, resume.ErrNotFound) {
		t.Errorf("err %v, want a configuration error", err)
	}
}
