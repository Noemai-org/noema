package intake

import (
	"context"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// A1174 (TRU-19): the tenant of the session reaches the two ports that read a pack, so that a router can answer from the pack of that tenant and never from another's.
// REQ-TRU-002, REQ-TRU-003, REQ-CAP-001; INV-12 (identity from the session only), INV-14, REQ-SEC-004. All data is SYNTHETIC.

type tenantAuthority struct {
	noPorts
	tenants []string
	nodes   []string
}

func (a *tenantAuthority) RoleAllowed(_ context.Context, tenantID, intentNode, _ string) (bool, error) {
	a.tenants = append(a.tenants, tenantID)
	a.nodes = append(a.nodes, intentNode)
	return true, nil
}

type tenantCapabilities struct {
	*f13
	tenants []string
}

func (c *tenantCapabilities) Check(ctx context.Context, tenantID, id, role string) (Capability, error) {
	c.tenants = append(c.tenants, tenantID)
	return c.f13.Check(ctx, id, role)
}

// T6 asks the authority about the tenant of the session, with the node of the intent.
func TestT6TheAuthorityIsAskedWithTheTenantOfTheSession(t *testing.T) {
	a := &tenantAuthority{}
	ev := newEv(t, &fake{})
	ev.svc.Ports.Authority = a
	_, trace := run(t, ev, decide.T6TechnicalAuthority)
	wentOn(t, "T6 with an authority that allows the role", trace, decide.T6TechnicalAuthority)
	if !reflect.DeepEqual(a.tenants, []string{tTenant}) || !reflect.DeepEqual(a.nodes, []string{tNode}) {
		t.Errorf("the authority was asked about tenants %v and nodes %v, want [%s] and [%s]", a.tenants, a.nodes, tTenant, tNode)
	}
}

// T14 asks the registry about the tenant of the session for every step of the plan.
func TestT14TheRegistryIsAskedWithTheTenantOfTheSessionAtEachStep(t *testing.T) {
	f := newFake13()
	f.plan = writePlan(stepOn("fin.cap.create_escalation_case", "txn_synth0001"), stepOn("fin.cap.route_to_internal_owner", "txn_synth0001"))
	f.rec = RecordResult{DecisionID: "dec_synth0001", GrantIDs: []string{"grt_synth0001", "grt_synth0002"}}
	c := &tenantCapabilities{f13: f}
	ev := newEval13(t, f)
	ev.svc.Ports.Capabilities = c
	run13(t, ev)
	if !reflect.DeepEqual(c.tenants, []string{t13Tenant, t13Tenant}) {
		t.Errorf("the registry was asked about tenants %v, want the session's tenant %s for each of the two steps", c.tenants, t13Tenant)
	}
}
