package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/delivery"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg"
	verifierport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/verifier"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// compose_handoff_courier.go gives the courier of each tenant the four powers it asks (EXE-18; REQ-TRU-010, REQ-EXE-006, REQ-VER-001, REQ-VER-004; INV-01, INV-03, INV-04, INV-12, AGENT-08; A1853, A1855,
// A1869): Trust decides each delivery as its own action decision, Execution spends its one grant, Outcome reads the message back. The courier decides nothing and holds no credential of a destination.

// writesDisabledReason is Trust's reason when the tenant's kill switch is on: the delivery is held, not failed.
const writesDisabledReason = "WRITES_DISABLED"

// handoffStub is the red commit: the parts are named and do nothing yet.
const handoffStub = true

// tenantDeliveries answers which capability delivers a handoff: the delivery of the pack the matter belongs to.
type tenantDeliveries struct {
	// only is the delivery of the one pack the tenant is served by; byNode is asked when it is served by several.
	only   map[string]string
	byNode func(tenantID, intentNode string) (string, error)
	scopes trustport.RouteScopes
}

// For gives the delivery capability of the correlation's matter, or "" when its pack declares none. A matter whose pack cannot be told is an error: no other pack is taken for it.
func (d tenantDeliveries) For(ctx context.Context, s intake.Session, correlationID string) (string, error) {
	if handoffStub {
		return "", nil
	}
	if one, single := d.only[s.TenantID]; single {
		return one, nil
	}
	if d.byNode == nil || d.scopes == nil {
		return "", errPackRouteUnknown
	}
	sc, err := d.scopes.ScopeFor(ctx, s.TenantID, correlationID, s)
	if err != nil {
		return "", err
	}
	return d.byNode(s.TenantID, sc.IntentNode)
}

// newTenantDeliveries reads which pack serves each tenant: the packs of its set, or the pack source's pack for a tenant with no set.
func newTenantDeliveries(env Env, d composeDeps, c Components, tenants []string, scopes trustport.RouteScopes) (tenantDeliveries, map[string]bool, error) {
	out := tenantDeliveries{only: map[string]string{}, scopes: scopes}
	delivers := map[string]bool{}
	for _, tenant := range tenants {
		packs, err := packsOfTenant(env, d.Pack, c.PackSets, tenant)
		if err != nil {
			return out, nil, err
		}
		ds, err := deliveriesOf(packs)
		if err != nil {
			return out, nil, err
		}
		delivers[tenant] = len(ds) > 0
		if len(packs) == 1 {
			out.only[tenant] = firstDelivery(ds)
		}
	}
	if c.packRoutes != nil {
		out.byNode = func(tenantID, intentNode string) (string, error) {
			rp, err := c.packRoutes.PackOfNode(tenantID, intentNode)
			if err != nil {
				return "", err
			}
			p, err := rp.TrustPack()
			if errors.Is(err, errPackRouteNoTrustPack) { // a pack.v2 pack declares no handoff
				return "", nil
			}
			if err != nil {
				return "", err
			}
			ds, err := deliveriesOf([]*trustpack.Pack{p})
			return firstDelivery(ds), err
		}
	}
	return out, delivers, nil
}

func firstDelivery(ds []servedDelivery) string {
	if len(ds) == 0 {
		return ""
	}
	return ds[0].Capability // a pack binds DELIVER_HANDOFF once (packdoc)
}

// oneStep is the runnable answer of a delivery's decision: that step and no other. A delivery has no precondition of the matter's graph: it is needed when none of that can be done.
type oneStep string

var _ intake.Runnable = oneStep("")

func (s oneStep) Runnable(context.Context, intake.RunnableQuery) ([]string, error) {
	return []string{string(s)}, nil
}

// handoffTrust is the courier's Trust.
type handoffTrust struct {
	sessions   trustport.RouteSessions
	deliveries tenantDeliveries
	// decider gives Trust's decision of one step whose runnable answer is the given one.
	decider func(intake.Runnable) stepDecider
}

var _ delivery.Trust = handoffTrust{}

// Ask implements delivery.Trust. Only an ALLOW with a decision and exactly one grant is a grant. A refusal ends the delivery, held when the tenant's kill switch is on. A matter Trust has no admitted scope
// for never gets one, so its delivery ends too: the item stays in the console. Every other failure is an error, and the next round asks again.
func (t handoffTrust) Ask(ctx context.Context, h delivery.Handoff) (delivery.Answer, error) {
	if handoffStub {
		return delivery.Answer{}, nil
	}
	rec, err := t.sessions.SessionByCorrelation(ctx, h.TenantID, h.CorrelationID)
	if err != nil {
		return delivery.Answer{}, fmt.Errorf("cmd/core: the recorded session: %w", err)
	}
	ctx = telemetry.WithCorrelation(ctx, h.CorrelationID)
	capability, err := t.deliveries.For(ctx, intake.Session{TenantID: h.TenantID, PrincipalID: rec.PrincipalID, Role: rec.PrincipalRole}, h.CorrelationID)
	switch {
	case noScope(err):
		return delivery.Answer{Ended: delivery.Failed}, nil
	case err != nil:
		return delivery.Answer{}, err
	case capability == "":
		return delivery.Answer{Ended: delivery.NotConfigured}, nil
	}
	res, err := t.decider(oneStep(capability)).DecideStep(ctx, trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: h.TenantID, CorrelationID: h.CorrelationID, CapabilityID: capability},
		DispositionDecisionID: h.DecisionID()})
	switch {
	case noScope(err):
		return delivery.Answer{Ended: delivery.Failed}, nil
	case err != nil:
		return delivery.Answer{}, fmt.Errorf("cmd/core: Trust's decision on the delivery: %w", err)
	case res.Outcome == string(contracts.EnumsV1DecisionOutcomeALLOW) && res.DecisionID != "" && len(res.GrantIDs) == 1 && res.GrantIDs[0] != "":
		return delivery.Answer{DecisionID: res.DecisionID, GrantID: res.GrantIDs[0]}, nil
	case res.Outcome == string(contracts.EnumsV1DecisionOutcomeALLOW):
		return delivery.Answer{}, trustport.ErrBadAnswer
	case slices.Contains(res.Reasons, writesDisabledReason):
		return delivery.Answer{Ended: delivery.Held}, nil
	}
	return delivery.Answer{Ended: delivery.Failed}, nil
}

func noScope(err error) bool {
	return errors.Is(err, trustport.ErrNoRouteScope) || errors.Is(err, trustport.ErrIntentRef)
}

// grantRecoverer is the part of a tenant's Controller that settles one grant whose attempt left no receipt.
type grantRecoverer interface {
	RecoverGrant(ctx context.Context, tenantID, grantID string) (int, error)
}

// handoffExecution is the courier's Execution: the tenant's own Controller and no other (INV-12), each call under the bound of one Execute.
type handoffExecution struct {
	exec    workflows.GrantExecutor
	recover map[string]grantRecoverer
	timeout time.Duration
}

var _ delivery.Execution = handoffExecution{}

// Execute implements delivery.Execution. What the run came to is on the Record; the next round reads it there.
func (e handoffExecution) Execute(ctx context.Context, tenantID, grantID string) error {
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	_, err := e.exec.ExecuteGrant(ctx, tenantID, grantID)
	return err
}

// RecoverGrant implements delivery.Execution.
func (e handoffExecution) RecoverGrant(ctx context.Context, tenantID, grantID string) error {
	if handoffStub {
		return nil
	}
	r, ok := e.recover[tenantID]
	if !ok {
		return errNoWorkerTenant
	}
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	_, err := r.RecoverGrant(ctx, tenantID, grantID)
	return err
}

// handoffOutcome is the courier's Outcome.
type handoffOutcome struct{ verifier workflows.GrantVerifier }

var _ delivery.Outcome = handoffOutcome{}

// Verify implements delivery.Outcome. The verdict is on the Record; a write whose settle window is open, and one another worker has just verified, are no error: the next round reads the Record again.
func (o handoffOutcome) Verify(ctx context.Context, h delivery.Handoff) error {
	if handoffStub {
		return errors.New("not built")
	}
	_, err := o.verifier.VerifyGrant(ctx, workflows.VerifyRequest{TenantID: h.TenantID, CorrelationID: h.CorrelationID, GrantID: h.GrantID, DispositionDecisionID: h.DecisionID()})
	var open *outcomeverifier.ErrSettleWindowOpen
	if errors.As(err, &open) || errors.Is(err, outcomeverifier.ErrAlreadyVerified) {
		return nil
	}
	return err
}

// withoutWait is the verifier that answers at once: a round that waited out a settle window would hold up every other sweep of the tenant.
func withoutWait(v orchestrator.Verifier) orchestrator.Verifier {
	if handoffStub {
		return v
	}
	if g, ok := v.(governedOutcome); ok { // a delivery is no governed write: the wrapper adds nothing to it
		v = g.Inner
	}
	if p, ok := v.(verifierport.Port); ok {
		p.Waiter = nil
		return p
	}
	return v
}

// lateCouriers holds the couriers once they are built: the sweep that runs them starts before the Execution side exists. Until then a round delivers nothing.
type lateCouriers struct {
	by atomic.Pointer[map[string]*delivery.Courier]
}

func (l *lateCouriers) set(by map[string]*delivery.Courier) { l.by.Store(&by) }

// SweepDue is one tenant's round of the courier. A tenant with none has nothing to deliver.
func (l *lateCouriers) SweepDue(ctx context.Context, tenantID string, limit int) error {
	if handoffStub {
		return nil
	}
	if l == nil {
		return nil
	}
	by := l.by.Load()
	if by == nil || (*by)[tenantID] == nil {
		return nil
	}
	_, err := (*by)[tenantID].SweepDue(ctx, tenantID, limit)
	return err
}

// couriersIn is what the composition gives the couriers.
type couriersIn struct {
	Env   Env
	Clock clock.Clock
	Deps  composeDeps
	C     Components
	Parts TrustParts
	Side  *executionSide
}

// composeCouriers builds the courier of each tenant whose served packs declare a delivery. Without the Execution side, Trust, the orchestrator's store or a timeout none is built; the gaps say so, and the
// handoffs wait in the console.
func composeCouriers(in couriersIn) (map[string]*delivery.Courier, []string, error) {
	if handoffStub {
		return nil, nil, nil
	}
	served, err := servedDeliveries(in.Env, in.Deps.Pack, in.C.PackSets)
	if err != nil || len(served) == 0 {
		return nil, nil, err
	}
	rec, _ := in.C.Ports.Recorder.(*orchestratorRecorder)
	timeout, terr := recorderSettingMS(in.Env, EnvTrustDBTimeout)
	execute, haveExecute, err := millis(in.Env, EnvExecutionExecuteTimeout)
	if err != nil {
		return nil, nil, err
	}
	rollback, haveRollback, err := millis(in.Env, EnvOutcomeWatchRollbackTimeoutMS)
	if err != nil {
		return nil, nil, err
	}
	var gaps []string
	for _, g := range []struct {
		missing bool
		gap     string
	}{
		{in.Parts.Service == nil || len(in.C.TrustLogins) == 0 || terr != nil, "handoff delivery: Trust missing"},
		{in.Side == nil || len(in.Side.Controllers) == 0 || !haveExecute, "handoff delivery: Execution missing"},
		{in.Side == nil || in.Side.Verifier == nil, "handoff delivery: Outcome verifier missing"},
		{rec == nil || !haveRollback, "handoff delivery: orchestrator store missing"},
	} {
		if g.missing {
			gaps = append(gaps, g.gap)
		}
	}
	if len(gaps) > 0 {
		return nil, gaps, nil
	}
	pools, err := trustpg.NewPools(in.C.TrustLogins)
	if err != nil {
		return nil, nil, errors.New("cmd/core: the handoff delivery: the Trust logins are not usable")
	}
	scopes, err := trustport.NewRouteScopeReader(txLogins{pools}, timeout)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the handoff delivery: the scopes: %w", err)
	}
	sessions := tenantSessions{rec}
	// No fresh read is asked for (compare the escalation's decider): a handoff is what is left when the enterprise's own systems do not answer, and Trust lets it pass on the evidence that was sealed.
	decider := func(r intake.Runnable) stepDecider {
		return trustport.RouteSessionHandoff{Sessions: sessions, Next: trustport.RouteDecider{Trust: in.Parts.Service, Scopes: scopes, Runnable: r, Stopped: routeStopped(in.C.AccessLog)}}
	}
	tenants := make([]string, 0, len(in.Side.Controllers))
	exec, recoverers := tenantGrantExecutor{}, map[string]grantRecoverer{}
	for tenant, ctl := range in.Side.Controllers {
		tenants = append(tenants, tenant)
		exec[tenant], recoverers[tenant] = loggedExecutor{inner: bridge.GrantExecutor{Controller: ctl}, log: in.C.AccessLog}, ctl
	}
	deliveries, delivers, err := newTenantDeliveries(in.Env, in.Deps, in.C, tenants, scopes)
	if err != nil {
		return nil, nil, err
	}
	out := map[string]*delivery.Courier{}
	for _, tenant := range tenants {
		if !delivers[tenant] {
			continue
		}
		pool, store := rec.pools[tenant], rec.stores[tenant]
		if pool == nil || store == nil {
			return nil, []string{"handoff delivery: orchestrator store missing"}, nil
		}
		out[tenant] = &delivery.Courier{Clock: in.Clock, Store: &delivery.Store{Pool: pool, Rec: store.Appender, RollbackTimeout: rollback},
			Trust:     handoffTrust{sessions: sessions, deliveries: deliveries, decider: decider},
			Execution: handoffExecution{exec: exec, recover: recoverers, timeout: execute},
			Outcome:   handoffOutcome{verifier: loggedVerifier{inner: grantVerifier{sessions: sessions, verifier: withoutWait(in.Side.Verifier)}, log: in.C.AccessLog}}}
	}
	return out, nil, nil
}

// plugCouriers builds the couriers and hands them to the watch, whose rounds they run in. Without the watch there is no round to run them, and that gap is named too.
func plugCouriers(watch *outcomeWatch, in couriersIn) ([]string, error) {
	by, gaps, err := composeCouriers(in)
	switch {
	case err != nil || len(by) == 0:
		return gaps, err
	case watch == nil || watch.Arrivals.Couriers == nil:
		return []string{"handoff delivery: outcome watch missing"}, nil
	}
	watch.Arrivals.Couriers.set(by)
	return nil, nil
}

// deliveredQueues is the queue port in front of the pack's priority routing: a matter whose pack delivers its handoff has no escalation case, so it has no queue.
type deliveredQueues struct {
	deliveries tenantDeliveries
	next       orchestrator.EscalationQueues
}

var _ orchestrator.EscalationQueues = deliveredQueues{}

// QueueFor implements orchestrator.EscalationQueues. When it cannot be told whose matter it is, nothing is started: two ways to hand one matter off would be two handoffs.
func (q deliveredQueues) QueueFor(ctx context.Context, s orchestrator.Session, decisionID string) (string, error) {
	capability, err := q.deliveries.For(ctx, intake.Session{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Role: s.Role}, telemetry.CorrelationFrom(ctx))
	switch {
	case err != nil:
		return "", err
	case capability != "":
		return "", orchestrator.ErrDeliveredByPack
	}
	return q.next.QueueFor(ctx, s, decisionID)
}
