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
	if err != nil || out.Void != controller.VoidWritesDisabled || out.Receipt != nil {
		t.Fatalf("outcome %+v err %v, want the grant void", out, err)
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
