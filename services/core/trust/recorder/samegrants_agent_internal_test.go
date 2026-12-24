package recorder

// BEN-39 P5b (A1677, A1675; INV-21, REQ-TRU-005): a retry of a stored ALLOW is answered with the stored decision only when the stored grants are the ones the request
// would issue. An agent's step is issued a decision-grant.v2 that signs the actor kind AGENT and the delegation (issue.go), so the replay check reads the same rule:
// a stored agent grant matches the agent's step of the same delegation, and nothing else. Pure: no database. All values are SYNTHETIC (AGENT-25).

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

const synthHash = contracts.CommonV1Hash("sha256:0000000000000000000000000000000000000000000000000000000000000001")

func agentGrant(dlg string, slot bool) contracts.DecisionGrantV2 {
	g := contracts.DecisionGrantV2{CapabilityId: "cap.synthetic", TargetRef: "tgt_synthetic", ParamsHash: synthHash, PlanHash: synthHash, PlanStep: 1}
	if dlg != "" {
		kind, d := contracts.EnumsV2ActorKindAGENT, contracts.CommonV2DelegationId(dlg)
		g.ActorKind, g.DelegationRef = &kind, &d
	}
	if slot {
		sk, epoch := contracts.CommonV2SlotKey("slk_synthetic"), int64(1)
		g.SlotKey, g.SlotEpoch = &sk, &epoch
	}
	return g
}

func stepOf(dlg string, slot bool) grants.Step {
	s := grants.Step{CapabilityID: "cap.synthetic", TargetRef: "tgt_synthetic", ParamsHash: synthHash, PlanHash: synthHash, PlanStep: 1}
	if dlg != "" {
		s.Agent = &grants.AgentActor{DelegationRef: dlg}
	}
	if slot {
		s.Slot = &grants.GovernedSlot{}
	}
	return s
}

func TestARetryOfAnAgentsStoredGrantMatchesOnlyTheSameAgentStep(t *testing.T) {
	for _, c := range []struct {
		name               string
		storedDlg, stepDlg string
		storedSlot, slot   bool
		want               bool
	}{
		{"the agent's step of the same delegation", "dlg_synthratea", "dlg_synthratea", false, false, true},
		{"an agent's governed step of the same delegation", "dlg_synthratea", "dlg_synthratea", true, true, true},
		{"a governed person's step (unchanged)", "", "", true, true, true},
		{"another delegation of the principal", "dlg_synthratea", "dlg_synthrateb", false, false, false},
		{"a person's step on an agent's stored grant", "dlg_synthratea", "", false, false, false},
		{"an agent's step on a person's governed grant", "", "dlg_synthratea", true, true, false},
		{"an agent's step that drops the slot", "dlg_synthratea", "dlg_synthratea", true, false, false},
		{"an agent's step that adds a slot", "dlg_synthratea", "dlg_synthratea", false, true, false},
	} {
		res := Result{GrantsV2: []contracts.DecisionGrantV2{agentGrant(c.storedDlg, c.storedSlot)}}
		if got := sameGrants(res, Request{Steps: []grants.Step{stepOf(c.stepDlg, c.slot)}}); got != c.want {
			t.Errorf("%s: sameGrants %v, want %v", c.name, got, c.want)
		}
	}
	// A person's ungoverned step and its v1 grant are unchanged.
	v1 := contracts.DecisionGrantV1{CapabilityId: "cap.synthetic", TargetRef: "tgt_synthetic", ParamsHash: synthHash, PlanHash: synthHash, PlanStep: 1}
	if !sameGrants(Result{Grants: []contracts.DecisionGrantV1{v1}}, Request{Steps: []grants.Step{stepOf("", false)}}) {
		t.Error("a person's v1 grant no longer matches its step")
	}
	if sameGrants(Result{Grants: []contracts.DecisionGrantV1{v1}}, Request{Steps: []grants.Step{stepOf("dlg_synthratea", false)}}) {
		t.Error("an agent's step matched a person's v1 grant")
	}
}

// EL on #1586 (safer reading, AGENT-20; A1677: "missing means refuse, not human"): a stored v2 grant that carries a delegation but no actor kind, or a kind other than AGENT, is
// never read as a person's grant. It matches no step: not the person's step of the same capability, and not an agent's step of that delegation.
func TestAStoredGrantWithADelegationAndNoAgentKindMatchesNoStep(t *testing.T) {
	human := contracts.EnumsV2ActorKindHUMAN
	for name, kind := range map[string]*contracts.EnumsV2ActorKind{"no actor kind": nil, "a person's kind": &human} {
		for _, slot := range []bool{false, true} {
			g := agentGrant("dlg_synthratea", slot)
			g.ActorKind = kind
			res := Result{GrantsV2: []contracts.DecisionGrantV2{g}}
			for _, stepDlg := range []string{"", "dlg_synthratea"} {
				if sameGrants(res, Request{Steps: []grants.Step{stepOf(stepDlg, slot)}}) {
					t.Errorf("%s, slot %v: a stored grant with a delegation matched the step of delegation %q", name, slot, stepDlg)
				}
			}
		}
	}
}
