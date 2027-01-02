package controller_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// BEN-39 P4 (OD-P-228 point 4; A1509 as amended; S4; Q7; INV-03, INV-07, AGENT-08; SYNTHETIC): the Controller's answer to the agent key list's check at the E8 spend, which the spend makes
// immediately before the commit. An INVALID list refuses the spend with nothing written: the grant stays ISSUED, nothing is dispatched, it is never OUTCOME_UNKNOWN, and there is no retry. A
// revoked key or delegation voids the grant, as a brake hit does, with a SECURITY_EVENT CREDENTIAL_REVOKED.

// securityEvents captures the SECURITY_EVENTs the Controller appends (E7 appends REVALIDATION_PASSED before the spend; only the security events are these tests').
func securityEvents(w *World) *[]controller.Event {
	var got []controller.Event
	w.FailAppend = func(e controller.Event) error {
		if e.Type == "SECURITY_EVENT" {
			got = append(got, e)
		}
		return nil
	}
	return &got
}

func TestAnInvalidKeyListLeavesTheGrantUnspentAndDispatchesNothing(t *testing.T) {
	w, c, g := setup(t)
	w.AgentSpend = &controller.SpendResult{AgentKeysInvalid: true}
	events := securityEvents(w)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || !out.AgentKeysInvalid || out.Void != "" || out.Receipt != nil || out.Replayed {
		t.Fatalf("outcome %+v err %v, want the refusal with the grant left ISSUED", out, err)
	}
	if s := w.Snapshot(); len(s.Dispatches) != 0 || len(s.Effects) != 0 || len(w.Recovery) != 0 {
		t.Fatalf("an INVALID list dispatched or voided: %+v", s)
	}
	if got := w.statusOf(g.Grant.GrantID); got != "ISSUED" {
		t.Fatalf("grant %s, want ISSUED", got)
	}
	if len(*events) != 0 {
		t.Fatalf("events %+v", *events)
	}
	// Q7: no retry. Presenting the grant again is refused again: the Controller adds no loop.
	out, err = c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || !out.AgentKeysInvalid || len(w.Snapshot().Dispatches) != 0 {
		t.Fatalf("second presentation %+v err %v", out, err)
	}
}

func TestARevokedKeyOrDelegationVoidsTheGrantWithASecurityEvent(t *testing.T) {
	w, c, g := setup(t)
	w.AgentSpend = &controller.SpendResult{AgentCredentialRevoked: true}
	events := securityEvents(w)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	// EL finding 1 on noema#1588 (A2283): the void names the revocation, never the kill switch: STATE_CHANGED (the authority the grant was issued on changed), with the
	// refusal reason UNAUTHENTICATED on GRANT_VOIDED itself, so the Record names the cause even if the SECURITY_EVENT after it cannot be appended.
	if err != nil || out.Void != controller.VoidStateChanged || out.Receipt != nil {
		t.Fatalf("outcome %+v err %v, want the grant void as STATE_CHANGED", out, err)
	}
	if s := w.Snapshot(); len(s.Dispatches) != 0 || len(s.Effects) != 0 {
		t.Fatalf("a revoked credential dispatched: %+v", s)
	}
	if got := w.statusOf(g.Grant.GrantID); got != "VOID" {
		t.Fatalf("grant %s, want VOID", got)
	}
	if len(*events) != 1 || (*events)[0].Type != "SECURITY_EVENT" || (*events)[0].Kind != "CREDENTIAL_REVOKED" || (*events)[0].GrantID != g.Grant.GrantID ||
		(*events)[0].Payload["capability_id"] != g.Grant.CapabilityID {
		t.Fatalf("events %+v", *events)
	}
	for k := range (*events)[0].Payload {
		if k != "grant_id" && k != "capability_id" && k != "delegation_ref" {
			t.Fatalf("the event carries %q (AGENT-13: ids only)", k)
		}
	}
}

// A1734 (last item), A1510: a spend refused for an INVALID agent key list is not recorded in the Record, and the metric noema_agent_key_list_spend_refusals_total counts it, once per refusal.
// A refusal for any other reason (a revoked credential) is not counted by it.
func TestAnInvalidKeyListRefusalIsCountedAndNotRecorded(t *testing.T) {
	w, c, g := setup(t)
	w.AgentSpend = &controller.SpendResult{AgentKeysInvalid: true}
	c.Metrics = &controller.Metrics{}
	before := -1
	c.Boundary = func(p controller.Point) error {
		if p == controller.PointInSpendBeforeCommit {
			before = len(w.Snapshot().Record)
		}
		return nil
	}
	for i := 1; i <= 2; i++ {
		out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err != nil || !out.AgentKeysInvalid {
			t.Fatalf("presentation %d: outcome %+v err %v", i, out, err)
		}
		if after := len(w.Snapshot().Record); before < 0 || after != before {
			t.Fatalf("presentation %d: the Record held %d events before the spend and %d after: the refusal was recorded (A1510)", i, before, after)
		}
		if got := c.Metrics.AgentKeyListSpendRefusals(); got != uint64(i) {
			t.Fatalf("presentation %d: %s = %d, want %d (A1734)", i, controller.MetricAgentKeyListSpendRefusals, got, i)
		}
	}
}

func TestARevokedCredentialIsNotCountedAsAnInvalidKeyList(t *testing.T) {
	w, c, g := setup(t)
	w.AgentSpend = &controller.SpendResult{AgentCredentialRevoked: true}
	c.Metrics = &controller.Metrics{}
	if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil {
		t.Fatal(err)
	}
	if got := c.Metrics.AgentKeyListSpendRefusals(); got != 0 {
		t.Fatalf("%s = %d after a revoked credential, want 0 (A1734 counts the INVALID list only)", controller.MetricAgentKeyListSpendRefusals, got)
	}
}
