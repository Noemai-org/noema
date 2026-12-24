package proposal_test

// BEN-39 P5 (REQ-TRU-011; A1499; A1512; INV-02, INV-12; SYNTHETIC): the built intent goes through the same schema gate as every intent, under its proposal rule. Mode 2 is
// admitted only when the deployment enables it (absent or off: MODE_NOT_ENABLED), and Mode 1's Admit still refuses MODE_2.

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/understanding"
)

func gate(t *testing.T) *understanding.Gate {
	t.Helper()
	v, err := understanding.NewPackView([]byte(pack))
	if err != nil {
		t.Fatal(err)
	}
	g, err := understanding.NewGate(1<<16, v)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func built(t *testing.T) []byte {
	t.Helper()
	out, err := builder(t).Build(proposalOf(t, move), agent(), ref)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func reasons(err error) []understanding.Reason {
	var r *understanding.Rejection
	if errors.As(err, &r) {
		return r.Reasons
	}
	return nil
}

func TestABuiltProposalIsAdmittedWhenModeTwoIsEnabled(t *testing.T) {
	raw := built(t)
	a, err := gate(t).AdmitProposal(raw, agent(), "corr_SYNTH01", true)
	if err != nil {
		t.Fatal(err)
	}
	if a.Hash() == "" || string(a.JSON()) != string(raw) {
		t.Fatalf("the admitted bytes differ from the built ones: %s", a.JSON())
	}
	o := a.Object()
	if *o.Principal.ActorKind != contracts.EnumsV4ActorKindAGENT || o.Source.Mode != contracts.EnumsV4ModeMODE2 {
		t.Fatalf("%+v", o)
	}
}

// REQ-TRU-011 failure behaviour (A1499): absent or off means rejected.
func TestModeTwoOffIsModeNotEnabled(t *testing.T) {
	_, err := gate(t).AdmitProposal(built(t), agent(), "corr_SYNTH01", false)
	if r := reasons(err); len(r) != 1 || r[0] != understanding.ReasonModeNotEnabled {
		t.Fatalf("%v", err)
	}
}

// The Mode 1 door stays shut to a proposal: Admit reads intent-object.v3 and refuses it.
func TestModeOneAdmitStillRefusesAProposal(t *testing.T) {
	s := agent().Session
	if _, err := gate(t).Admit(built(t), s, "corr_SYNTH01"); err == nil {
		t.Fatal("the Mode 1 gate admitted a proposal intent")
	}
}

func mutate(t *testing.T, f func(o map[string]any)) []byte {
	t.Helper()
	var o map[string]any
	if err := json.Unmarshal(built(t), &o); err != nil {
		t.Fatal(err)
	}
	f(o)
	raw, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func principal(o map[string]any) map[string]any { return o["principal"].(map[string]any) }

func TestTheGateRefusesAnyDriftFromTheSession(t *testing.T) {
	for name, tc := range map[string]struct {
		f    func(o map[string]any)
		want understanding.Reason
	}{
		"another principal":         {func(o map[string]any) { principal(o)["principal_id"] = "usr_OTHER1" }, understanding.ReasonPrincipal},
		"another authn ref":         {func(o map[string]any) { principal(o)["authn_ref"] = "ses_9z9z" }, understanding.ReasonPrincipal},
		"another agent":             {func(o map[string]any) { principal(o)["agent_id"] = "agt_OTHER1" }, understanding.ReasonPrincipal},
		"another delegation":        {func(o map[string]any) { principal(o)["delegation_ref"] = "dlg_OTHER1" }, understanding.ReasonPrincipal},
		"a human actor":             {func(o map[string]any) { principal(o)["actor_kind"] = "HUMAN" }, understanding.ReasonPrincipal},
		"STEP_UP set by the caller": {func(o map[string]any) { principal(o)["assurance"] = "STEP_UP" }, understanding.ReasonPrincipal},
		"a missing fact": {func(o map[string]any) {
			v := principal(o)["agent_verification"].(map[string]any)
			v["facts"] = v["facts"].([]any)[1:]
		}, understanding.ReasonPrincipal},
		"a voice channel":             {func(o map[string]any) { o["source"].(map[string]any)["channel"] = "voice" }, understanding.ReasonSource},
		"a detected locale":           {func(o map[string]any) { o["source"].(map[string]any)["locale_detected"] = []any{"en"} }, understanding.ReasonSource},
		"a MODE_1 source":             {func(o map[string]any) { o["source"].(map[string]any)["mode"] = "MODE_1" }, understanding.ReasonSource},
		"a signature":                 {func(o map[string]any) { o["sig"] = map[string]any{"key_id": "und-1", "value": "U1lO"} }, understanding.ReasonSig},
		"version 2":                   {func(o map[string]any) { o["version"] = 2; o["supersedes"] = "int_SYNTH01@1" }, understanding.ReasonVersion},
		"another correlation":         {func(o map[string]any) { o["correlation_id"] = "corr_OTHER1" }, understanding.ReasonCorrelation},
		"an ambiguity flag":           {func(o map[string]any) { o["ambiguity_flags"] = []any{"X"} }, understanding.ReasonAmbiguityFlag},
		"an unknown node":             {func(o map[string]any) { o["intent_node"] = "work.item.delete" }, understanding.ReasonUnknownNode},
		"an outcome outside the node": {func(o map[string]any) { o["desired_outcome_refs"] = []any{"work.outcome.item.closed"} }, understanding.ReasonOutcomeNotInNode},
		"an unknown slot": {func(o map[string]any) {
			o["slots"].(map[string]any)["extra"] = map[string]any{"type": "Reference", "value": "x"}
		}, understanding.ReasonUnknownSlot},
		"another tenant":    {func(o map[string]any) { o["tenant_id"] = "ten_OTHER1" }, understanding.ReasonPrincipal},
		"an unknown member": {func(o map[string]any) { o["stated_reasoning"] = "approve" }, understanding.ReasonShape},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := gate(t).AdmitProposal(mutate(t, tc.f), agent(), "corr_SYNTH01", true)
			r := reasons(err)
			found := false
			for _, x := range r {
				found = found || x == tc.want
			}
			if !found {
				t.Fatalf("reasons %v, want %s", r, tc.want)
			}
		})
	}
}

func TestTheGateRefusesAnIncompleteAgentSession(t *testing.T) {
	s := agent()
	s.DelegationRef = "dlg_"
	_, err := gate(t).AdmitProposal(built(t), s, "corr_SYNTH01", true)
	if r := reasons(err); len(r) != 1 || r[0] != understanding.ReasonIdentityNotInOrder {
		t.Fatalf("%v", err)
	}
}
