package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/trust/packset"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

// compose_governed_route.go routes the write of a governed capability to the connector the pack's descriptor names (GW1, A1320, A1330; REQ-EXE-006, REQ-EXE-007, REQ-EXE-004, INV-03, INV-14). The
// capability set, the connector command and the parameter names are the pack's data (adapter_binding of each capability-descriptor.v3 that declares governed_write); nothing here names an industry, a
// capability or a system. Every other capability keeps the case Site's Dispatcher and Revalidator. This package imports no adapter: the connector comes from effectsource.

// governedConnector is what the route needs of the connector: the write, the fresh read and the read of the effect that the Outcome verdict is made from.
type governedConnector interface {
	bridge.Applier
	bridge.StateReader
	effectread.Source
}

var _ governedConnector = (*effectsource.Connector)(nil)

var errGovernedRest = errors.New("cmd/core: the capability is not a governed write and the case Site is not built")

// governedRoute holds the pack's governed capabilities and the two seams of the others.
type governedRoute struct {
	caps     map[string]bool
	dispatch bridge.ConnectorDispatcher
	reval    bridge.ConnectorRevalidator
	restD    controller.Dispatcher
	restR    controller.Revalidator
}

var (
	_ controller.Dispatcher  = (*governedRoute)(nil)
	_ controller.Revalidator = (*governedRoute)(nil)
)

// Dispatch implements controller.Dispatcher.
func (r *governedRoute) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	if r.caps[req.CapabilityID] || r.restD == nil {
		return r.dispatch.Dispatch(ctx, req) // a capability with no binding resolves to NO_ADAPTER_FOR_CAPABILITY: nothing is sent
	}
	return r.restD.Dispatch(ctx, req)
}

// Revalidate implements controller.Revalidator.
func (r *governedRoute) Revalidate(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	if r.caps[step.CapabilityID] {
		return r.reval.Revalidate(ctx, g, step)
	}
	if r.restR == nil {
		return controller.Revalidation{}, errGovernedRest
	}
	return r.restR.Revalidate(ctx, g, step)
}

// newGovernedRoute builds the route from the pack's descriptors. A governed capability with no adapter binding is an error (it would have no way to be written, and the gate must not be silently
// absent). It returns nil when the pack declares no governed capability.
func newGovernedRoute(ds []contracts.CapabilityDescriptorV3, c governedConnector, restD controller.Dispatcher, restR controller.Revalidator) (*governedRoute, map[string]effectread.Source, error) {
	var bound []binding.Descriptor
	caps := map[string]bool{}
	effects := map[string]effectread.Source{}
	for i := range ds {
		if ds[i].GovernedWrite == nil {
			continue
		}
		b, err := binding.FromDescriptor(&ds[i])
		if err != nil {
			return nil, nil, fmt.Errorf("cmd/core: the governed capability has no usable adapter binding: %w", err)
		}
		bound = append(bound, b)
		caps[b.CapabilityID] = true
		effects[b.CapabilityID] = c
	}
	if len(bound) == 0 {
		return nil, nil, nil
	}
	table, err := binding.New(bound)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the governed bindings are not consistent: %w", err)
	}
	return &governedRoute{caps: caps, dispatch: bridge.ConnectorDispatcher{Table: table, Connector: c}, reval: bridge.ConnectorRevalidator{Connector: c}, restD: restD, restR: restR}, effects, nil
}

// completeGovernedSeams puts the governed route in front of the write seams and hands the verifier the connector for each governed capability. With none of the three connector settings it changes
// nothing; with some it names the missing ones (fixed text); with all it needs the verified pack, and a pack that declares no governed capability changes nothing.
func completeGovernedSeams(env Env, src PackSource, s writePathSeams) (writePathSeams, map[string]effectread.Source, []string, error) {
	return completeGovernedSeamsFor(env, src, nil, s)
}

// governedDescriptors is the capability descriptors at v3 of every served pack, each capability once: the pack source's pack and the packs of the tenants' sets (A1397). It is the gap when no pack
// is served.
func governedDescriptors(env Env, src PackSource, sets map[string]packset.Set) ([]contracts.CapabilityDescriptorV3, bool, error) {
	packs, err := servedPacks(env, src, sets)
	if err != nil {
		return nil, false, err
	}
	if len(packs) == 0 {
		return nil, true, nil
	}
	ds, err := unionDescriptors(packs)
	return ds, false, err
}

// completeGovernedSeamsFor is completeGovernedSeams over every served pack.
func completeGovernedSeamsFor(env Env, src PackSource, sets map[string]packset.Set, s writePathSeams) (writePathSeams, map[string]effectread.Source, []string, error) {
	conn, missing, err := effectsource.FromEnv(env.Getenv)
	if err != nil {
		return s, nil, nil, err
	}
	if len(missing) > 0 {
		var gaps []string
		for _, n := range missing {
			gaps = append(gaps, "execution: "+n+" missing")
		}
		return s, nil, gaps, nil
	}
	if conn == nil {
		return s, nil, nil, nil
	}
	ds, gap, err := governedDescriptors(env, src, sets)
	if err != nil {
		return s, nil, nil, err
	}
	if gap {
		return s, nil, []string{"execution: verified pack missing"}, nil
	}
	route, effects, err := newGovernedRoute(ds, conn, s.Dispatcher, s.Revalidator)
	if err != nil {
		return s, nil, nil, err
	}
	if route == nil {
		return s, nil, nil, nil
	}
	s.Dispatcher, s.Revalidator = route, route
	return s, effects, nil, nil
}

// verifiedPack is the manifest-verified pack, or true when it is not configured.
func verifiedPack(env Env, src PackSource) (*trustpack.Pack, bool, error) {
	if src == nil {
		return nil, true, nil
	}
	p, err := src(env)
	if errors.Is(err, errPackNotConfigured) || (err == nil && p == nil) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	return p, false, nil
}
