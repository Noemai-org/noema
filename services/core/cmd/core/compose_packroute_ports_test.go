package main

// TRU-19 (A1174, A1180, A1161; N16; REQ-TRU-016, REQ-TRU-002, REQ-TRU-003, REQ-TRU-004, REQ-SEC-004; INV-12, INV-14, INV-16; AGENT-13): the four Trust ports that read a pack answer from the pack of
// the SESSION's tenant that declares what is asked, and from no other. A tenant with no set is refused, never served the single pack. A pack trustpack cannot decode (pack.v2) is refused, never
// answered by another pack. Every pack here is SYNTHETIC test data (routeWorld).

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type switchStub struct{ asked []string }

func (s *switchStub) Enabled(_ context.Context, tenant string) (bool, error) {
	s.asked = append(s.asked, tenant)
	return true, nil
}

func routedPorts(t *testing.T) (*routedTrust, *switchStub) {
	t.Helper()
	r, err := newPackRouter(routeWorld(t))
	if err != nil {
		t.Fatal(err)
	}
	sw := &switchStub{}
	rt, err := newRoutedTrust(r, syntheticEscalationGraph, sw)
	if err != nil {
		t.Fatal(err)
	}
	return rt, sw
}

func routeCtx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return c
}

// T14: the registry's answer for a capability comes from the pack of the session's tenant that declares it.
func TestTheRegistryAnswersFromThePackOfTheSessionsTenantThatDeclaresTheCapability(t *testing.T) {
	t.Parallel()
	rt, _ := routedPorts(t)
	c, err := rt.Check(routeCtx(t), "ten_bb", routeFinCap, routeRole)
	if err != nil || !c.Registered {
		t.Fatalf("fin capability, ten_bb: %+v, %v; want registered", c, err)
	}
	c, err = rt.Check(routeCtx(t), "ten_bb", routeAcctCap, routeRole)
	if err != nil || c.Registered {
		t.Fatalf("acct capability for a tenant bound to fin only: %+v, %v; want not registered, no error", c, err)
	}
	if c, err = rt.Check(routeCtx(t), "ten_aa", routeAcctCap, routeRole); err != nil || !c.Registered {
		t.Fatalf("acct capability, ten_aa: %+v, %v; want registered by the acct pack itself (GW1)", c, err)
	}
}

// A tenant with no set is refused by every port, never served the single pack (SR's note on noema#1165; INV-12, INV-16).
func TestATenantWithNoSetIsRefusedByEveryTrustPort(t *testing.T) {
	t.Parallel()
	rt, sw := routedPorts(t)
	ctx := routeCtx(t)
	a := intake.AdmittedIntent{TenantID: "ten_zz", IntentNode: routeFinNode}
	checks := map[string]error{}
	_, checks["Check"] = rt.Check(ctx, "ten_zz", routeFinCap, routeRole)
	_, checks["InScope"] = rt.InScope(ctx, "ten_zz", routeFinNode)
	_, checks["RoleAllowed"] = rt.RoleAllowed(ctx, "ten_zz", routeFinNode, routeRole)
	_, _, checks["Requested"] = rt.Requested(ctx, a)
	_, checks["Authorized"] = rt.Authorized(ctx, a)
	_, checks["NeedsWrite"] = rt.NeedsWrite(ctx, a)
	_, checks["Enabled"] = rt.Enabled(ctx, "ten_zz")
	for port, err := range checks {
		if !errors.Is(err, errPackRouteUnknown) {
			t.Errorf("%s for a tenant with no set: %v; want errPackRouteUnknown", port, err)
		}
	}
	if len(sw.asked) != 0 {
		t.Errorf("the kill switch was asked about %v for a tenant with no set", sw.asked)
	}
}

// T5 and T6: a node is in scope, and a role allowed on it, only through the pack of the tenant's set that declares the node.
func TestScopeAndAuthorityAnswerFromThePackOfTheTenantThatDeclaresTheNode(t *testing.T) {
	t.Parallel()
	rt, _ := routedPorts(t)
	ctx := routeCtx(t)
	if ok, err := rt.InScope(ctx, "ten_bb", routeFinNode); err != nil || !ok {
		t.Errorf("InScope(ten_bb, fin node) = %v, %v; want true", ok, err)
	}
	if ok, err := rt.InScope(ctx, "ten_bb", routeAcctNode); err != nil || ok {
		t.Errorf("InScope(ten_bb, acct node) = %v, %v; want false (ten_bb is not bound to acct)", ok, err)
	}
	if _, err := rt.InScope(ctx, "ten_aa", routeAcctNode); err != nil {
		t.Errorf("InScope(ten_aa, acct node): %v; want the acct pack's own answer (GW1)", err)
	}
	if ok, err := rt.RoleAllowed(ctx, "ten_bb", routeAcctNode, routeRole); err != nil || ok {
		t.Errorf("RoleAllowed(ten_bb, acct node) = %v, %v; want false", ok, err)
	}
	if _, err := rt.RoleAllowed(ctx, "ten_aa", routeAcctNode, routeRole); err != nil {
		t.Errorf("RoleAllowed(ten_aa, acct node): %v; want the acct pack's own answer (GW1)", err)
	}
}

// T3: the write rule is the one of the pack that declares the intent's node; the kill switch is the tenant's, and only a tenant with a set is asked.
func TestTheWriteRuleIsThatOfThePackThatDeclaresTheNodeAndTheSwitchIsAskedForTheTenantOnly(t *testing.T) {
	t.Parallel()
	rt, sw := routedPorts(t)
	ctx := routeCtx(t)
	fin := intake.AdmittedIntent{TenantID: "ten_bb", IntentNode: routeFinNode, Slots: map[string]string{"subject_resource": "txn_synth0001", "question_type": "ESCALATION_REQUEST"}}
	if w, err := rt.NeedsWrite(ctx, fin); err != nil || !w {
		t.Errorf("NeedsWrite(fin node, ESCALATION_REQUEST) = %v, %v; want true from fin's own write_when", w, err)
	}
	acct := intake.AdmittedIntent{TenantID: "ten_aa", IntentNode: routeAcctNode}
	if _, err := rt.NeedsWrite(ctx, acct); errors.Is(err, errPackRouteNoTrustPack) || errors.Is(err, errPackRouteLoad) {
		t.Errorf("NeedsWrite(acct node): %v; want the acct pack's own answer (GW1), an answer of its own predicate", err)
	}
	if on, err := rt.Enabled(ctx, "ten_bb"); err != nil || !on {
		t.Errorf("Enabled(ten_bb) = %v, %v; want the switch's answer", on, err)
	}
	if len(sw.asked) != 1 || sw.asked[0] != "ten_bb" {
		t.Errorf("the kill switch was asked about %v, want [ten_bb]", sw.asked)
	}
}

// The composition fills the four ports of the Trust adapters from the router and drops the single pack's (the adapters of the one pack stay for a composition without sets).
func TestTheRoutedPortsReplaceTheSinglePackPortsInTheTrustAdapters(t *testing.T) {
	t.Parallel()
	rt, _ := routedPorts(t)
	a := trustWired{Routed: rt}.fill(TrustAdapters{})
	if a.Capabilities != intake.Capabilities(rt) || a.Scope != intake.Scope(rt) || a.Authority != intake.Authority(rt) {
		t.Errorf("the Trust adapters carry %T, %T, %T; want the routed ports", a.Capabilities, a.Scope, a.Authority)
	}
	if a.Writes != intake.Writes(rt) {
		t.Errorf("the Writes adapter is %T; want the routed one", a.Writes)
	}
}
