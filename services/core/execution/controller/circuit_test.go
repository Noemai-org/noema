package controller_test

// CAP-01 (REQ-CAP-003 acceptance "with the circuit open, dispatches SHALL be 0"; EC-E08; INV-03, INV-07): E6 asks the tenant's circuit of the plan step's capability. An open circuit
// voids the grant before revalidation and spend: no GRANT_SPENT, no DISPATCH_ATTEMPTED, no dispatch, and a RecoveryRequest for Trust. An allowed call is settled by the target's
// health after the dispatch (a timeout, a reset, a 5xx or no response is a failure; an acknowledgement or a refusal from the target is a response); a grant voided after E6 gives its
// call back unsettled. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/breaker"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type gateCall struct{ tenant, capability string }

type fakePermit struct {
	done     []bool
	released int
}

func (p *fakePermit) Done(ok bool) error { p.done = append(p.done, ok); return nil }
func (p *fakePermit) Release()           { p.released++ }

type fakeGate struct {
	calls   []gateCall
	refuse  error
	permits []*fakePermit
}

func (g *fakeGate) Allow(tenant, capability string) (controller.CircuitPermit, error) {
	g.calls = append(g.calls, gateCall{tenant, capability})
	if g.refuse != nil {
		return nil, g.refuse
	}
	p := &fakePermit{}
	g.permits = append(g.permits, p)
	return p, nil
}

func hasEvent(s Snapshot, typ string) bool {
	for _, e := range s.Record {
		if e.Type == typ {
			return true
		}
	}
	return false
}

func TestAnOpenCircuitVoidsTheGrantAtE6AndNothingIsDispatched(t *testing.T) {
	w, c, g := setup(t)
	gate := &fakeGate{refuse: &breaker.OpenError{State: breaker.Open}}
	c.Circuits = gate
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Void != controller.VoidCircuitOpen {
		t.Fatalf("outcome %+v, %v; want the grant voided at E6 (CIRCUIT_OPEN)", out, err)
	}
	s := w.Snapshot()
	if len(s.Dispatches) != 0 || hasEvent(s, "GRANT_SPENT") || hasEvent(s, "DISPATCH_ATTEMPTED") || hasEvent(s, "REVALIDATION_PASSED") {
		t.Fatalf("dispatches %d, record %+v; want no dispatch, no spend and no revalidation", len(s.Dispatches), s.Record)
	}
	if len(s.Recovery) != 1 {
		t.Fatalf("recovery requests %v; want one for Trust", s.Recovery)
	}
	if len(gate.calls) != 1 || gate.calls[0] != (gateCall{TenantID, Capability}) {
		t.Fatalf("gate asked %+v; want once, for the tenant and the plan step's capability", gate.calls)
	}
}

func TestAGateThatHasNoCircuitForTheCapabilityAlsoVoids(t *testing.T) {
	w, c, g := setup(t)
	c.Circuits = &fakeGate{refuse: breaker.ErrNoCircuit}
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Void != controller.VoidWritesDisabled || len(w.Snapshot().Dispatches) != 0 {
		t.Fatalf("outcome %+v, %v, dispatches %d; want a void and no dispatch", out, err, len(w.Snapshot().Dispatches))
	}
}

// The reason tells an operator which of the two stopped the write (noema#1548, condition 1): a switch somebody turned on, or a target that is failing. With both, the switch is the answer.
func TestTheSwitchAndTheCircuitVoidForTheirOwnReason(t *testing.T) {
	w, c, g := setup(t)
	gate := &fakeGate{refuse: &breaker.OpenError{State: breaker.HalfOpen}}
	c.Circuits = gate
	w.Mutate(func(w *World) { w.KillSwitch = true })
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Void != controller.VoidWritesDisabled || len(gate.calls) != 0 {
		t.Errorf("switch on and circuit open: %+v, %v, %d calls of the gate; want WRITES_DISABLED and none", out, err, len(gate.calls))
	}
	w, c, g = setup(t)
	c.Circuits = gate
	if out, err = c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || out.Void != controller.VoidCircuitOpen || len(w.Snapshot().Dispatches) != 0 {
		t.Errorf("a probe already in flight: %+v, %v; want CIRCUIT_OPEN and no dispatch", out, err)
	}
}

func TestAnAllowedCallIsSettledByTheTargetsHealth(t *testing.T) {
	for name, tc := range map[string]struct {
		fault FaultMode
		ok    bool
	}{
		"acknowledged":          {FaultNone, true},
		"refused by the target": {FaultRejected, true},
		"lost response":         {FaultLostResponse, false},
		"dropped request":       {FaultDroppedRequest, false},
		"5xx before":            {FaultServerErrBefore, false},
		"5xx after":             {FaultServerErrAfter, false},
		"reset":                 {FaultConnReset, false},
	} {
		t.Run(name, func(t *testing.T) {
			w, c, g := setup(t)
			gate := &fakeGate{}
			c.Circuits = gate
			w.SetFaults(func() FaultMode { return tc.fault })
			if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil {
				t.Fatal(err)
			}
			if len(gate.permits) != 1 || len(gate.permits[0].done) != 1 || gate.permits[0].done[0] != tc.ok || gate.permits[0].released != 0 {
				t.Fatalf("permits %+v; want one settled Done(%v)", gate.permits, tc.ok)
			}
		})
	}
}

func TestAGrantVoidedAfterE6GivesItsCallBackUnsettled(t *testing.T) {
	w, c, g := setup(t)
	gate := &fakeGate{}
	c.Circuits = gate
	w.RevalChanged = []string{"case.status"}
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Void == "" {
		t.Fatalf("outcome %+v, %v; want a void at E7", out, err)
	}
	if len(gate.permits) != 1 || len(gate.permits[0].done) != 0 || gate.permits[0].released != 1 {
		t.Fatalf("permits %+v; want the call given back once, never counted", gate.permits)
	}
}

// End to end over the real circuit: two failed dispatches open it (minimum samples 2, rate 0.5), and the next grant is never dispatched.
func TestTwoTimeoutsOpenTheCircuitAndTheNextGrantDispatchesNothing(t *testing.T) {
	w, c, g := setup(t)
	p, err := breaker.ParamsOfV3(v3Limits())
	if err != nil {
		t.Fatal(err)
	}
	var changes []breaker.State
	set, err := breaker.NewSet(w.Clock, map[string]breaker.Params{Capability: p}, breaker.Policy{MinSamples: 2, Cooldown: time.Minute},
		func(_ breaker.Key, _, to breaker.State) error { changes = append(changes, to); return nil })
	if err != nil {
		t.Fatal(err)
	}
	c.Circuits = setGate{set}
	w.SetFaults(func() FaultMode { return FaultDroppedRequest })
	if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil {
		t.Fatal(err)
	}
	now := w.Clock.Now()
	for i := 2; i <= 3; i++ {
		gi := w.IssueGrant(i, now.Add(-time.Minute), now.Add(10*time.Minute))
		w.Store(gi)
		out, err := c.Execute(ctx(t), TenantID, gi.Grant.GrantID)
		if err != nil {
			t.Fatal(err)
		}
		if i == 3 && out.Void != controller.VoidCircuitOpen {
			t.Fatalf("third grant: %+v; want CIRCUIT_OPEN with the circuit open", out)
		}
	}
	if n := len(w.Snapshot().Dispatches); n != 2 {
		t.Fatalf("dispatches %d; want 2 (the third is refused by the open circuit)", n)
	}
	if len(changes) != 1 || changes[0] != breaker.Open {
		t.Fatalf("state changes %v; want one, to OPEN", changes)
	}
}

// setGate adapts the real breaker.Set to the controller's port, as the composition does.
type setGate struct{ s *breaker.Set }

func (g setGate) Allow(tenant, capability string) (controller.CircuitPermit, error) {
	p, err := g.s.Allow(tenant, capability)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func v3Limits() contracts.CapabilityDescriptorV3Limits {
	return contracts.CapabilityDescriptorV3Limits{RatePerPrincipalPerHour: 5, TimeoutMs: 3000,
		CircuitBreaker: contracts.CapabilityDescriptorV3LimitsCircuitBreaker{ErrorRate: json.Number("0.5"), WindowS: 60}}
}

// outward is a dispatcher made of one function.
type outward func(context.Context, controller.DispatchRequest) controller.TransportResult

func (f outward) Dispatch(ctx context.Context, r controller.DispatchRequest) controller.TransportResult {
	return f(ctx, r)
}

// shortStep is the world's binder with a step timeout a test can wait for.
type shortStep struct{ controller.Binder }

func (b shortStep) Plan(ctx context.Context, g controller.Grant) (controller.PlanStep, error) {
	s, err := b.Binder.Plan(ctx, g)
	s.TimeoutMS = 20
	return s, err
}

// SR2 on noema#1548, condition 5 (REQ-CAP-003): a dispatch cut because the caller hung up is still OUTCOME_UNKNOWN (INV-07) and is given back to the circuit; one that met the step's own timeout
// counts, and so does an answer that arrived as the caller left.
func TestADispatchTheCallerCancelsDoesNotCountAgainstTheTarget(t *testing.T) {
	unknown, ack := controller.TransportResult{Class: controller.TransportTimeout}, controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: "ack_1", RawCode: "200"}
	for name, tc := range map[string]struct {
		hangUp         bool
		answer         controller.TransportResult
		done, released int
	}{
		"the caller hangs up":                   {true, unknown, 0, 1},
		"the step's own timeout":                {false, unknown, 1, 0},
		"an answer that beat the caller's exit": {true, ack, 1, 0},
	} {
		t.Run(name, func(t *testing.T) {
			_, c, g := setup(t)
			gate := &fakeGate{}
			c.Circuits = gate
			c.Bind = shortStep{c.Bind}
			caller, hangUp := context.WithCancel(ctx(t))
			defer hangUp()
			c.Out = outward(func(call context.Context, _ controller.DispatchRequest) controller.TransportResult {
				if tc.hangUp {
					hangUp()
				}
				<-call.Done()
				return tc.answer
			})
			out, err := c.Execute(caller, TenantID, g.Grant.GrantID)
			if err == nil && (out.Receipt == nil || out.Receipt.State != controller.Classify(tc.answer)) {
				t.Errorf("outcome %+v; what the circuit counts must not change the receipt", out)
			}
			if len(gate.permits) != 1 || len(gate.permits[0].done) != tc.done || gate.permits[0].released != tc.released {
				t.Fatalf("permits %+v; want done %d, released %d", gate.permits[0], tc.done, tc.released)
			}
		})
	}
}

// SR2 on noema#1548, condition 6, on the write side: a dispatcher that panics gives its call back, so the probe slot is free.
func TestADispatchThatPanicsGivesItsCallBack(t *testing.T) {
	_, c, g := setup(t)
	gate := &fakeGate{}
	c.Circuits = gate
	c.Out = outward(func(context.Context, controller.DispatchRequest) controller.TransportResult {
		panic("synthetic dispatcher panic")
	})
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic was swallowed")
			}
		}()
		_, _ = c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	}()
	if len(gate.permits) != 1 || len(gate.permits[0].done) != 0 || gate.permits[0].released != 1 {
		t.Fatalf("permits %+v; want the call given back once", gate.permits)
	}
}
