package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// compose_packroute_ports.go answers the four Trust ports that read a pack (Capabilities, Scope, Authority, Writes) from the pack of the SESSION's tenant that declares what is asked
// (TRU-19, A1174, A1180, A1161; N16; REQ-TRU-016, REQ-TRU-002, REQ-TRU-003, REQ-TRU-004, REQ-SEC-004; INV-12, INV-14, INV-16; AGENT-13, AGENT-16).
//
// Every port now carries the tenant (T6 and T14 pass the session's, A1174), so the answer is routed by it: the pack of the tenant's set that declares the capability or the intent node,
// through the router (compose_packroute.go). The single-pack adapters of trustpack are built once per pack.v1 pack of a set; no pack answers for another's capability or node.
//
// Fail closed. A tenant with no set is refused by every port with errPackRouteUnknown: it is never served the single pack of the process (SR's note on noema#1165). A pack trustpack cannot decode
// (pack.v2) is refused with errPackRouteNoTrustPack when a port is asked about what it declares, and no other pack answers in its place. A pack that is in the set but whose adapter cannot be
// built (for example the escalation graph is not one it holds) refuses the same way, per pack, when asked. A capability or node that the tenant's set does not declare is "not registered",
// "not in scope", "no role" or "no write rule" as the single-pack adapters answer for an unknown one: it is the tenant's pack set that does not hold it. No error names a tenant, a ref, a capability or a node.

// refPorts are the single-pack adapters of one pack, or the reason there are none.
type refPorts struct {
	caps      trustpack.Capabilities
	scope     trustpack.Scope
	authority trustpack.Authority
	rule      *trustport.PackWriteRule // nil: the pack has no write_when, so it answers "no write" for every node (A693)
	err       error
}

// routedTrust implements intake.Capabilities, intake.Scope, intake.Authority and intake.Writes over a pack router.
type routedTrust struct {
	router *packRouter
	sw     trustport.WritesSwitch
	ports  map[string]refPorts // by pack_ref; a ref is declared by one pack of the tenant's set and several tenants may be bound to the same ref and manifest
}

var (
	_ intake.Capabilities = (*routedTrust)(nil)
	_ intake.Scope        = (*routedTrust)(nil)
	_ intake.Authority    = (*routedTrust)(nil)
	_ intake.Writes       = (*routedTrust)(nil)
)

// newRoutedTrust builds the routed ports. graph is the escalation graph of the pack (NOEMA_TRUST_ESCALATION_GRAPH); sw is the tenants' kill switch, which no pack changes. A nil router or switch
// is an error. A pack whose adapters cannot be built is kept with its reason and refuses when asked; it never stops the others and is never answered by them.
func newRoutedTrust(router *packRouter, graph string, sw trustport.WritesSwitch) (*routedTrust, error) {
	if router == nil || sw == nil {
		return nil, trustport.ErrConfig
	}
	rt := &routedTrust{router: router, sw: sw, ports: map[string]refPorts{}}
	for _, tr := range router.tenants {
		for ref, rp := range tr.packs {
			if _, done := rt.ports[ref]; done {
				continue
			}
			rt.ports[ref] = buildRefPorts(rp, graph)
		}
	}
	return rt, nil
}

// buildRefPorts is one pack's adapters, or why there are none.
func buildRefPorts(rp routedPack, graph string) refPorts {
	p, err := rp.TrustPack()
	if err != nil {
		return refPorts{err: err}
	}
	var out refPorts
	if out.caps, err = trustpack.NewCapabilities(p, graph); err != nil {
		// A pack that names no graph (its only writes are governed ones, GW1) has no graph to authorize writes by; a pack that names a graph without the escalation graph stays refused.
		if out.caps, err = trustpack.NewCapabilitiesWithoutGraph(p); err != nil {
			// A pack with graphs of its own and without the escalation graph (the contact pack): it is authorized by the narrower rule only.
			if out.caps, err = trustpack.NewCapabilitiesWithoutEscalation(p, graph); err != nil {
				return refPorts{err: errPackRouteLoad}
			}
		}
	}
	if out.scope, err = trustpack.NewScope(p); err != nil {
		return refPorts{err: errPackRouteLoad}
	}
	if out.authority, err = trustpack.NewAuthority(p); err != nil {
		return refPorts{err: errPackRouteLoad}
	}
	whens, err := p.WriteWhens()
	switch {
	case errors.Is(err, trustpack.ErrConfig):
		return out
	case err != nil:
		return refPorts{err: errPackRouteLoad}
	case len(whens) == 0:
		return out
	}
	if out.rule, err = trustport.NewPackWriteRule(whens); err != nil {
		return refPorts{err: errPackRouteLoad}
	}
	return out
}

// hasSet reports whether the tenant has a pack set at all.
func (r *packRouter) hasSet(tenant string) bool {
	if r == nil {
		return false
	}
	_, ok := r.tenants[tenant]
	return ok
}

// of gives the ports of the pack that declares the name for the tenant. found is false when the tenant has a set and no pack of it declares the name. An error is returned for a tenant with no
// set, and for a pack whose ports are not built.
func (rt *routedTrust) of(tenant, name string, route func(string, string) (routedPack, error)) (p refPorts, found bool, err error) {
	if tenant == "" || !rt.router.hasSet(tenant) {
		return refPorts{}, false, errPackRouteUnknown
	}
	rp, err := route(tenant, name)
	if errors.Is(err, errPackRouteUnknown) {
		return refPorts{}, false, nil
	}
	if err != nil {
		return refPorts{}, false, err
	}
	p, ok := rt.ports[rp.Ref]
	if !ok {
		return refPorts{}, false, errPackRouteLoad
	}
	if p.err != nil {
		return refPorts{}, false, p.err
	}
	return p, true, nil
}

func (rt *routedTrust) ofCapability(tenant, capability string) (refPorts, bool, error) {
	return rt.of(tenant, capability, rt.router.PackOfCapability)
}

func (rt *routedTrust) ofNode(tenant, node string) (refPorts, bool, error) {
	return rt.of(tenant, node, rt.router.PackOfNode)
}

// Check is the registry's answer, from the pack of the tenant's set that declares the capability; a capability no pack of the set declares is not registered.
func (rt *routedTrust) Check(ctx context.Context, tenantID, capabilityID, role string) (intake.Capability, error) {
	p, found, err := rt.ofCapability(tenantID, capabilityID)
	if err != nil || !found {
		return intake.Capability{ID: capabilityID}, err
	}
	return p.caps.Check(ctx, tenantID, capabilityID, role)
}

// Requested is the capability the intent asks for, read by the pack that declares the intent's node.
func (rt *routedTrust) Requested(ctx context.Context, a intake.AdmittedIntent) (intake.Capability, bool, error) {
	p, found, err := rt.ofNode(a.TenantID, a.IntentNode)
	if err != nil || !found {
		return intake.Capability{}, false, err
	}
	return p.caps.Requested(ctx, a)
}

// Authorized is the set of capabilities the intent authorizes, from the pack that declares the intent's node; none when no pack of the set declares the node.
func (rt *routedTrust) Authorized(ctx context.Context, a intake.AdmittedIntent) ([]string, error) {
	p, found, err := rt.ofNode(a.TenantID, a.IntentNode)
	if err != nil || !found {
		return nil, err
	}
	return p.caps.Authorized(ctx, a)
}

// InScope is T5, from the pack of the tenant's set that declares the node.
func (rt *routedTrust) InScope(ctx context.Context, tenantID, intentNode string) (bool, error) {
	p, found, err := rt.ofNode(tenantID, intentNode)
	if err != nil || !found {
		return false, err
	}
	return p.scope.InScope(ctx, tenantID, intentNode)
}

// RoleAllowed is T6, from the pack of the tenant's set that declares the node.
func (rt *routedTrust) RoleAllowed(ctx context.Context, tenantID, intentNode, role string) (bool, error) {
	p, found, err := rt.ofNode(tenantID, intentNode)
	if err != nil || !found {
		return false, err
	}
	return p.authority.RoleAllowed(ctx, tenantID, intentNode, role)
}

// NeedsWrite is the write rule of the pack that declares the intent's node. A node no pack of the set declares has no answer (an error, as the single rule answers an unknown node), and a pack
// with no write_when answers "no write".
func (rt *routedTrust) NeedsWrite(ctx context.Context, a intake.AdmittedIntent) (bool, error) {
	p, found, err := rt.ofNode(a.TenantID, a.IntentNode)
	if err != nil {
		return false, err
	}
	if !found {
		return false, trustport.ErrNoWriteAnswer
	}
	if p.rule == nil {
		return false, nil
	}
	return p.rule.MayWrite(ctx, a)
}

// Enabled is the tenant's kill switch, asked only for a tenant that has a set.
func (rt *routedTrust) Enabled(ctx context.Context, tenantID string) (bool, error) {
	if tenantID == "" || !rt.router.hasSet(tenantID) {
		return false, errPackRouteUnknown
	}
	on, err := rt.sw.Enabled(ctx, tenantID)
	if err != nil {
		return false, err
	}
	return on, nil
}

// errRoutingSetting is the fixed text of a routing that lacks a setting; it names the setting and never a value.
func errRoutingSetting(name string) error {
	return fmt.Errorf("cmd/core: the Trust ports are routed by the tenants' pack sets and need %s", name)
}

// buildRoutedTrust routes the Trust ports over the tenants' pack sets. With no sets map (nil: the composition without NOEMA_PACK_SET_ROOT) it builds nothing and the single pack answers. With a map, even an empty one (the root given and no tenant bound), it
// needs the escalation graph (NOEMA_TRUST_ESCALATION_GRAPH), the bound database deadline and the Trust logins; a missing one stops the composition and is named. Two packs of one tenant that
// declare the same capability or node stop it as well: the process never falls back to the single pack (A1161, INV-16).
func buildRoutedTrust(in trustWiringIn, sets map[string]packset.Set, timeout time.Duration) (*routedTrust, error) {
	if sets == nil {
		return nil, nil
	}
	graph := ""
	if in.Env.Getenv != nil {
		graph = in.Env.Getenv(EnvTrustEscalationGraph)
	}
	switch {
	case graph == "":
		return nil, errRoutingSetting(EnvTrustEscalationGraph)
	case timeout <= 0:
		return nil, errRoutingSetting(EnvTrustDBTimeout)
	case len(in.Pools) == 0:
		return nil, errRoutingSetting(EnvTrustDSNDir)
	}
	router, err := newPackRouter(sets)
	if err != nil {
		return nil, err
	}
	if in.Pack == nil {
		return nil, errRoutingSetting(EnvPackDir) // the kill switch is built only with the pack the process loaded (its own condition); the sets' refs are not of its form
	}
	sw, err := trustport.NewKillSwitch(trustport.PoolsOf(in.Pools), in.Pack.Ref(), timeout)
	if err != nil {
		return nil, inputsFail("the tenant kill switch cannot be built", err)
	}
	return newRoutedTrust(router, graph, sw)
}
