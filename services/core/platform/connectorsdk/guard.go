package connectorsdk

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Permit settles one allowed call: ok is whether the connector's answer says the target is healthy. execution/breaker's *Permit has this method.
type Permit interface{ Done(ok bool) error }

// Circuit is a circuit breaker as a Guard needs it. execution/breaker's Breaker has these two methods with a concrete Permit; the 12-line adapter is in the guide and in guard_test.go. The SDK
// does not import execution (an adapter's imports are the standard library, contracts and platform), so the breaker's numbers, policy and Record events stay where the runtime keeps them.
type Circuit interface {
	// Allow returns a permit, or an error when the circuit allows no call (open, a probe in flight, or a state change that could not be recorded).
	Allow() (Permit, error)
	// Timeout is the descriptor's call timeout (timeout_ms), applied as the call's deadline.
	Timeout() time.Duration
}

// Limiter is a per-principal rate limiter as a Guard needs it. execution/breaker's RateLimiter has this method as it is.
type Limiter interface{ Allow(principal string) bool }

// Guard puts a circuit breaker and a rate limiter in front of a connector's writes (REQ-CAP-003; INV-07, AGENT-08).
//
// What a Guard does: a write the limiter or an open circuit refuses is answered REFUSED RATE_LIMITED or REFUSED CIRCUIT_OPEN and never reaches the connector (so never the target); every
// other write runs under the circuit's timeout. The circuit counts what the connector says about the target: an unknown outcome (a timeout, a reset, a 5xx, an unreadable answer) is a
// failure; a refusal, a version conflict, a duplicate and an applied are not. The numbers are the capability descriptor's and the policy's (execution/breaker.ParamsOf); there is no default
// here (AGENT-16).
//
// What it does not do: it never guards a read. find_effect and read_state must stay possible while writes are stopped, because recovery and the independent verification need them (INV-37,
// INV-38). The allowance is per tenant (a connector does not know the principal; the per-principal rate is Execution's).
//
// State is per process: the circuit and the counts are in memory. A restarted process starts closed and empty, so a target that was being protected is reached again at once; Execution's own
// circuit (CAP-01) is the one the Record shows, and this one is only a second line in front of the target.
type Guard struct {
	inner   Connector
	circuit Circuit
	limiter Limiter
}

var _ Connector = (*Guard)(nil)

// ErrGuard is a guard that cannot be built.
var ErrGuard = errors.New("connectorsdk: a guard needs a connector, a circuit and a rate limiter")

// NewGuard builds the guard. All three parts are required: a guard with no circuit would look protected and not be.
func NewGuard(inner Connector, c Circuit, l Limiter) (*Guard, error) {
	if inner == nil || c == nil || l == nil {
		return nil, ErrGuard
	}
	return &Guard{inner: inner, circuit: c, limiter: l}, nil
}

// Describe passes through.
func (g *Guard) Describe(ctx context.Context) (contracts.ActionConnectorV1DescribeResponse, error) {
	return g.inner.Describe(ctx)
}

// ReadState passes through: a read is never blocked by the circuit or the limit.
func (g *Guard) ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	return g.inner.ReadState(ctx, req)
}

// FindEffect passes through, for the same reason.
func (g *Guard) FindEffect(ctx context.Context, req contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	return g.inner.FindEffect(ctx, req)
}

// Apply sends one write if the limit and the circuit allow it. It never retries.
func (g *Guard) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	if !g.limiter.Allow(string(req.TenantId)) {
		return Refused("RATE_LIMITED")
	}
	permit, err := g.circuit.Allow()
	if err != nil || permit == nil {
		return Refused("CIRCUIT_OPEN") // nothing is sent
	}
	ctx, cancel := context.WithTimeout(ctx, g.circuit.Timeout())
	defer cancel()
	resp := g.inner.Apply(ctx, req)
	// A state change that cannot be recorded puts the breaker back to OPEN (fail closed) and is the breaker's to report; the write has been sent, so its answer is returned whatever happens.
	_ = permit.Done(Classify(resp).Class != ClassUnknown)
	return resp
}
