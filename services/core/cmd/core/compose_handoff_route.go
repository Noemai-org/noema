package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/handoffconn"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// compose_handoff_route.go sends the delivery of a handoff to the tenant's own connector and reads it back (EXE-18; REQ-EXE-006, REQ-EXE-007, REQ-VER-001, REQ-TRU-010; INV-03, INV-04, INV-12, INV-14;
// A1853, A1867, A1900). The capabilities are the DELIVER_HANDOFF steps the served packs declare; the connector is the one of the tenant's setting; nothing here names a product.

// HandoffConnectors builds the registry of the deployment's handoff connectors.
type HandoffConnectors func(getenv func(string) string, clk clock.Clock) (*handoffconn.Registry, []string, error)

const (
	handoffRefParam = "handoff_ref"
	// factHandoffSetting is the fact that changed when the tenant's choice is no longer the one the handoff was bound to.
	factHandoffSetting = "handoff.setting"
)

// servedDelivery is one delivery capability of a served pack and the pack that declares it.
type servedDelivery struct {
	Capability string
	Pack       *trustpack.Pack
	Connector  bool // the pack lets its handoffs go to a connector, not to the console alone
}

// deliveriesOf is every delivery the packs declare. A handoff that cannot be read is an error.
func deliveriesOf(packs []*trustpack.Pack) ([]servedDelivery, error) {
	var out []servedDelivery
	for _, p := range packs {
		h, err := packdoc.HandoffOf(p.PackBytes())
		if err != nil {
			return nil, fmt.Errorf("cmd/core: a served pack's handoff: %w", err)
		}
		for _, id := range h.Deliveries() {
			out = append(out, servedDelivery{Capability: id, Pack: p, Connector: h.Connector})
		}
	}
	return out, nil
}

// servedDeliveries is deliveriesOf over every pack this process serves.
func servedDeliveries(env Env, src PackSource, sets map[string]packset.Set) ([]servedDelivery, error) {
	packs, err := servedPacks(env, src, sets)
	if err != nil {
		return nil, err
	}
	return deliveriesOf(packs)
}

func deliveryIDs(ds []servedDelivery) (out []string) {
	for _, d := range ds {
		out = append(out, d.Capability)
	}
	return out
}

// handoffRoute stands in front of the other write seams for the deliveries alone.
type handoffRoute struct {
	caps  map[string]bool
	out   handoffconn.Dispatcher
	pins  handoffPinsReader
	restD controller.Dispatcher
	restR controller.Revalidator
}

var (
	_ controller.Dispatcher  = (*handoffRoute)(nil)
	_ controller.Revalidator = (*handoffRoute)(nil)

	errHandoffRest = errors.New("cmd/core: the capability delivers no handoff and no other write seam is built")
)

// Dispatch implements controller.Dispatcher.
func (r *handoffRoute) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	if handoffStub {
		return controller.TransportResult{}
	}
	switch {
	case r.caps[req.CapabilityID]:
		return r.out.Dispatch(ctx, req)
	case r.restD == nil:
		return controller.TransportResult{Class: controller.TransportDefect, RawCode: "NO_ADAPTER_FOR_CAPABILITY"}
	}
	return r.restD.Dispatch(ctx, req)
}

// Revalidate implements controller.Revalidator. A delivery reads the handoff's own binding again, just before the grant is spent: the tenant's choice must still be the one the handoff was decided under,
// and the step must still name that connector and that handoff. A binding that no longer holds is a changed fact and nothing is sent; one that cannot be read is an error, never a pass.
// The destination is read too, and the send is conditional on what it holds now.
func (r *handoffRoute) Revalidate(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	if handoffStub {
		return controller.Revalidation{Passed: true}, nil
	}
	if !r.caps[step.CapabilityID] {
		if r.restR == nil {
			return controller.Revalidation{}, errHandoffRest
		}
		return r.restR.Revalidate(ctx, g, step)
	}
	pins, err := r.pins.HandoffStep(ctx, g.TenantID, g.DecisionID)
	switch {
	case errors.Is(err, errNoHandoffStep):
		return controller.Revalidation{ChangedFacts: []string{factHandoffSetting}}, nil
	case err != nil:
		return controller.Revalidation{}, err
	case pins.ConnectorID == "" || pins.ConnectorID != step.ConnectorRef || pins.HandoffRef == "" || step.Params[handoffRefParam] != pins.HandoffRef:
		return controller.Revalidation{ChangedFacts: []string{factHandoffSetting}}, nil
	}
	subject, token, err := r.out.Version(ctx, g.TenantID, pins.ConnectorID, pins.HandoffRef)
	if err != nil {
		return controller.Revalidation{}, err
	}
	return controller.Revalidation{Passed: true, ExpectedFrom: []controller.TargetVersion{{ResourceRef: subject, VersionToken: token}}}, nil
}

// handoffEffects reads a delivered handoff back for Outcome. The verifier names the effect by the pack's subject variable, the bare reference; the connector's own subject carries the contract's prefix.
// It is a pointer, so that two capabilities that read one entity through one connector are seen to do so.
type handoffEffects struct{ src handoffconn.Source }

var _ effectread.Source = (*handoffEffects)(nil)

// EffectRows implements effectread.Source.
func (h *handoffEffects) EffectRows(ctx context.Context, tenant contracts.CommonV1TenantId, entity, ref, key string) (class, id string, rows []map[string]any, err error) {
	return h.src.EffectRows(ctx, tenant, entity, handoffconn.SubjectPrefix+ref, key)
}

// sentThroughSQL is the connector of the setting version a handoff was bound to. Outcome reads it on its own login, whatever the tenant has chosen since: a message is read back where it was sent.
const sentThroughSQL = `SELECT s.connector_id FROM public.handoff_binding_t($2) b
	JOIN public.handoff_setting s ON s.tenant_id = $1 AND s.capability_id = b.o_capability_id AND s.config_version = b.o_config_version AND s.destination = 'CONNECTOR'`

func sentThrough[P rowQuerier](pools map[string]P) func(context.Context, contracts.CommonV1TenantId, string) (string, error) {
	if handoffStub {
		return func(context.Context, contracts.CommonV1TenantId, string) (string, error) { return "", nil }
	}
	return func(ctx context.Context, tenant contracts.CommonV1TenantId, handoffRef string) (string, error) {
		pool, ok := pools[string(tenant)]
		if !ok {
			return "", errNoGovernedTenant
		}
		var id string
		if err := pool.QueryRow(ctx, sentThroughSQL, string(tenant), handoffRef).Scan(&id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", errNoHandoffStep
			}
			return "", fmt.Errorf("cmd/core: the connector a handoff was sent through: %w", err)
		}
		return id, nil
	}
}

// handoffSeamsIn is what the composition gives the handoff's seams.
type handoffSeamsIn struct {
	Env        Env
	Clock      clock.Clock
	Parts      *executionParts
	Deliveries []servedDelivery
	Connectors HandoffConnectors
}

// completeHandoffSeams puts the handoff's route in front of the write seams and gives the verifier each delivery's read-back. With no declared delivery that may go to a connector, or no Execution side,
// it changes nothing. A deployment that names no targets file keeps an empty registry, through which nothing is sent, and the gap is named; a pack whose delivery has no outcome that reads one entity
// stops the start, for its deliveries could never be proven.
func completeHandoffSeams(in handoffSeamsIn, s writePathSeams) (writePathSeams, map[string]effectread.Source, []string, error) {
	if handoffStub {
		return s, nil, nil, nil
	}
	caps := map[string]bool{}
	entities := map[string]string{}
	for _, d := range in.Deliveries {
		if !d.Connector {
			continue
		}
		o, err := newPackOutcomes(d.Pack.PackBytes())
		if err != nil {
			return s, nil, nil, err
		}
		if entities[d.Capability], err = o.targetEntityOf(d.Capability); err != nil {
			return s, nil, nil, fmt.Errorf("cmd/core: the outcome of a handoff's delivery: %w", err)
		}
		caps[d.Capability] = true
	}
	if len(caps) == 0 || in.Parts == nil {
		return s, nil, nil, nil
	}
	if in.Connectors == nil {
		return s, nil, []string{"execution: handoff connectors not built"}, nil
	}
	reg, missing, err := in.Connectors(in.Env.Getenv, in.Clock)
	if err != nil {
		return s, nil, nil, err
	}
	pins, ok := planInputsOver(in.Parts.ExecutionPools).(handoffPinsReader)
	if reg == nil || !ok {
		return s, nil, nil, errors.New("cmd/core: the handoff connectors cannot be used")
	}
	var gaps []string
	for _, n := range missing {
		gaps = append(gaps, "execution: "+n+" missing")
	}
	route := &handoffRoute{caps: caps, pins: pins, restD: s.Dispatcher, restR: s.Revalidator,
		out: handoffconn.Dispatcher{Registry: reg, ConnectorRef: func(r controller.DispatchRequest) string { return r.ConnectorRef }}}
	s.Dispatcher, s.Revalidator = route, route
	effects, of := map[string]effectread.Source{}, map[string]*handoffEffects{}
	for capability, entity := range entities {
		if of[entity] == nil {
			of[entity] = &handoffEffects{src: handoffconn.Source{Registry: reg, Entity: entity, ConnectorOf: sentThrough(in.Parts.OutcomePools)}}
		}
		effects[capability] = of[entity]
	}
	return s, effects, gaps, nil
}

// joinedEffects is both maps in one; a capability of both is an error, for one of its two connectors would be lost.
func joinedEffects(a, b map[string]effectread.Source) (map[string]effectread.Source, error) {
	if handoffStub {
		return a, nil
	}
	if len(b) == 0 {
		return a, nil
	}
	out := make(map[string]effectread.Source, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		if _, dup := out[k]; dup {
			return nil, errors.New("cmd/core: one capability is a governed write and the delivery of a handoff")
		}
		out[k] = v
	}
	return out, nil
}
