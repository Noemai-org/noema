package connectorsdk_test

// CON-13 (REQ-CAP-003; INV-07, AGENT-08): the guard puts the existing circuit breaker and rate limiter in front of a connector's writes. With the circuit open nothing reaches the target,
// every refusal is definite (nothing was sent), the breaker counts only what the connector says about the target, and reads are never blocked. Time is the simulated clock. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/breaker"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	sdk "github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// scripted is a connector that answers from a list and counts what reaches it. It models the connector, never a failure mode of a target.
type scripted struct {
	mu       sync.Mutex
	answers  []contracts.ActionConnectorV1ApplyResponse
	applies  atomic.Int64
	reads    atomic.Int64
	finds    atomic.Int64
	deadline atomic.Bool
}

func (s *scripted) Describe(context.Context) (contracts.ActionConnectorV1DescribeResponse, error) {
	return contracts.ActionConnectorV1DescribeResponse{}, nil
}
func (s *scripted) ReadState(context.Context, contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	s.reads.Add(1)
	return contracts.ActionConnectorV1ReadStateResponse{}, nil
}
func (s *scripted) FindEffect(context.Context, contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	s.finds.Add(1)
	return sdk.NotYetKnown()
}
func (s *scripted) Apply(ctx context.Context, _ contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	s.applies.Add(1)
	if _, ok := ctx.Deadline(); ok {
		s.deadline.Store(true)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.answers) == 0 {
		return sdk.Applied(effect)
	}
	a := s.answers[0]
	if len(s.answers) > 1 {
		s.answers = s.answers[1:]
	}
	return a
}

// breakerCircuit is the 12-line adapter from execution/breaker's Breaker (its Allow returns a concrete *Permit) to sdk.Circuit. A composition root writes the same.
type breakerCircuit struct{ b *breaker.Breaker }

func (c breakerCircuit) Allow() (sdk.Permit, error) {
	p, err := c.b.Allow()
	if err != nil {
		return nil, err
	}
	return p, nil
}
func (c breakerCircuit) Timeout() time.Duration { return c.b.Timeout() }

func guarded(t *testing.T, inner sdk.Connector, clk clock.Clock, perHour int64) *sdk.Guard {
	t.Helper()
	params, err := breaker.ParamsOf(contracts.CapabilityDescriptorV2Limits{RatePerPrincipalPerHour: perHour, TimeoutMs: 250,
		CircuitBreaker: contracts.CapabilityDescriptorV2LimitsCircuitBreaker{ErrorRate: json.Number("0.5"), WindowS: 60}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := breaker.New(clk, params, breaker.Policy{MinSamples: 2, Cooldown: 30 * time.Second}, nil)
	if err != nil {
		t.Fatal(err)
	}
	l, err := breaker.NewRateLimiter(clk, params)
	if err != nil {
		t.Fatal(err)
	}
	g, err := sdk.NewGuard(inner, breakerCircuit{b}, l)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

var unknownTimeout = sdk.Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT)

func TestAnOpenCircuitSendsNothingToTheTarget(t *testing.T) { // REQ-CAP-003: with the circuit open, dispatches are 0
	clk := clock.NewManual(epoch)
	inner := &scripted{answers: []contracts.ActionConnectorV1ApplyResponse{unknownTimeout}}
	g := guarded(t, inner, clk, 1000)
	for i := 0; i < 2; i++ { // two unknown outcomes: 2 of 2 failed, at the error rate and at MinSamples
		if got := sdk.Classify(g.Apply(context.Background(), applyReq())); got.Class != sdk.ClassUnknown {
			t.Fatalf("call %d: %+v", i, got)
		}
	}
	before := inner.applies.Load()
	for i := 0; i < 20; i++ {
		o := sdk.Classify(g.Apply(context.Background(), applyReq()))
		if o.Class != sdk.ClassRefused || o.Code != "CIRCUIT_OPEN" || !o.Definite() {
			t.Fatalf("call %d while open: %+v", i, o)
		}
	}
	if inner.applies.Load() != before {
		t.Fatalf("%d calls reached the target while the circuit was open", inner.applies.Load()-before)
	}
}

func TestTheCircuitAllowsOneProbeAfterTheCooldownAndClosesOnSuccess(t *testing.T) {
	clk := clock.NewManual(epoch)
	inner := &scripted{answers: []contracts.ActionConnectorV1ApplyResponse{unknownTimeout, unknownTimeout, sdk.Applied(effect)}}
	g := guarded(t, inner, clk, 1000)
	g.Apply(context.Background(), applyReq())
	g.Apply(context.Background(), applyReq())
	clk.Advance(29 * time.Second)
	if o := sdk.Classify(g.Apply(context.Background(), applyReq())); o.Code != "CIRCUIT_OPEN" {
		t.Fatalf("before the cooldown: %+v", o)
	}
	clk.Advance(2 * time.Second)
	if o := sdk.Classify(g.Apply(context.Background(), applyReq())); o.Class != sdk.ClassApplied {
		t.Fatalf("the probe: %+v", o)
	}
	if inner.applies.Load() != 3 {
		t.Fatalf("applies %d", inner.applies.Load())
	}
	if o := sdk.Classify(g.Apply(context.Background(), applyReq())); o.Class != sdk.ClassApplied {
		t.Fatalf("closed again: %+v", o)
	}
}

func TestAFailedProbeOpensTheCircuitAgain(t *testing.T) {
	clk := clock.NewManual(epoch)
	inner := &scripted{answers: []contracts.ActionConnectorV1ApplyResponse{unknownTimeout}}
	g := guarded(t, inner, clk, 1000)
	g.Apply(context.Background(), applyReq())
	g.Apply(context.Background(), applyReq())
	clk.Advance(31 * time.Second)
	g.Apply(context.Background(), applyReq()) // the probe fails too
	n := inner.applies.Load()
	if o := sdk.Classify(g.Apply(context.Background(), applyReq())); o.Code != "CIRCUIT_OPEN" || inner.applies.Load() != n {
		t.Fatalf("%+v, %d more calls", o, inner.applies.Load()-n)
	}
}

func TestOnlyWhatTheConnectorSaysAboutTheTargetCountsAsAFailure(t *testing.T) { // a refusal is a healthy target; an unknown outcome is not
	for name, c := range map[string]struct {
		answer contracts.ActionConnectorV1ApplyResponse
		opens  bool
	}{
		"refused":          {sdk.Refused("TARGET_REFUSED"), false},
		"version conflict": {sdk.VersionConflict("v2"), false},
		"duplicate":        {sdk.Duplicate(effect), false},
		"applied":          {sdk.Applied(effect), false},
		"unknown":          {unknownTimeout, true},
		"unreadable":       {contracts.ActionConnectorV1ApplyResponse(`<html>`), true},
	} {
		clk := clock.NewManual(epoch)
		inner := &scripted{answers: []contracts.ActionConnectorV1ApplyResponse{c.answer}}
		g := guarded(t, inner, clk, 1000)
		for i := 0; i < 5; i++ {
			g.Apply(context.Background(), applyReq())
		}
		opened := inner.applies.Load() < 5
		if opened != c.opens {
			t.Errorf("%s: circuit opened=%v, want %v (applies %d)", name, opened, c.opens, inner.applies.Load())
		}
	}
}

func TestTheRateLimitRefusesBeforeAnythingIsSent(t *testing.T) { // REQ-CAP-003
	clk := clock.NewManual(epoch)
	inner := &scripted{}
	g := guarded(t, inner, clk, 3)
	for i := 0; i < 3; i++ {
		if o := sdk.Classify(g.Apply(context.Background(), applyReq())); o.Class != sdk.ClassApplied {
			t.Fatalf("call %d: %+v", i, o)
		}
	}
	o := sdk.Classify(g.Apply(context.Background(), applyReq()))
	if o.Class != sdk.ClassRefused || o.Code != "RATE_LIMITED" || inner.applies.Load() != 3 {
		t.Fatalf("%+v applies %d", o, inner.applies.Load())
	}
	other := applyReq()
	other.TenantId = "ten_bb"
	if o := sdk.Classify(g.Apply(context.Background(), other)); o.Class != sdk.ClassApplied {
		t.Fatalf("another tenant has its own allowance: %+v", o)
	}
	clk.Advance(time.Hour + time.Second)
	if o := sdk.Classify(g.Apply(context.Background(), applyReq())); o.Class != sdk.ClassApplied {
		t.Fatalf("after the hour: %+v", o)
	}
}

func TestAReadIsNeverBlockedByTheCircuitOrTheLimit(t *testing.T) { // verification must stay possible while writes are stopped (INV-38, INV-37)
	clk := clock.NewManual(epoch)
	inner := &scripted{answers: []contracts.ActionConnectorV1ApplyResponse{unknownTimeout}}
	g := guarded(t, inner, clk, 1)
	g.Apply(context.Background(), applyReq())
	g.Apply(context.Background(), applyReq())
	if _, err := g.ReadState(context.Background(), contracts.ActionConnectorV1ReadStateRequest{}); err != nil || inner.reads.Load() != 1 {
		t.Fatalf("read_state: %v, %d", err, inner.reads.Load())
	}
	g.FindEffect(context.Background(), contracts.ActionConnectorV1FindEffectRequest{})
	if inner.finds.Load() != 1 {
		t.Fatal("find_effect did not reach the connector")
	}
}

func TestTheBreakersTimeoutBecomesTheCallsDeadline(t *testing.T) { // REQ-CAP-003: timeout_ms
	inner := &scripted{}
	guarded(t, inner, clock.NewManual(epoch), 1000).Apply(context.Background(), applyReq())
	if !inner.deadline.Load() {
		t.Fatal("the call carried no deadline")
	}
}

func TestManyCallersWhileOpenSendNothing(t *testing.T) { // race detector: the circuit state is shared
	clk := clock.NewManual(epoch)
	inner := &scripted{answers: []contracts.ActionConnectorV1ApplyResponse{unknownTimeout}}
	g := guarded(t, inner, clk, 100000)
	g.Apply(context.Background(), applyReq())
	g.Apply(context.Background(), applyReq())
	n := inner.applies.Load()
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				g.Apply(context.Background(), applyReq())
			}
		}()
	}
	wg.Wait()
	if inner.applies.Load() != n {
		t.Fatalf("%d calls got through an open circuit", inner.applies.Load()-n)
	}
}

func TestNewGuardRefusesMissingParts(t *testing.T) {
	if _, err := sdk.NewGuard(nil, nil, nil); err == nil {
		t.Fatal("a guard with nothing to guard")
	}
	clk := clock.NewManual(epoch)
	g := guarded(t, &scripted{}, clk, 5)
	_ = g
	params, _ := breaker.ParamsOf(contracts.CapabilityDescriptorV2Limits{RatePerPrincipalPerHour: 1, TimeoutMs: 1, CircuitBreaker: contracts.CapabilityDescriptorV2LimitsCircuitBreaker{ErrorRate: "0.5", WindowS: 1}})
	b, _ := breaker.New(clk, params, breaker.Policy{MinSamples: 1, Cooldown: time.Second}, nil)
	if _, err := sdk.NewGuard(&scripted{}, breakerCircuit{b}, nil); err == nil {
		t.Fatal("a guard with no rate limiter")
	}
	if _, err := sdk.NewGuard(&scripted{}, nil, nil); err == nil {
		t.Fatal("a guard with no breaker")
	}
}
