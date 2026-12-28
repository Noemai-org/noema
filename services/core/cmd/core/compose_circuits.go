package main

// compose_circuits.go: the circuit breakers of CAP-01 in the composition (REQ-CAP-003; EC-E08; INV-11, INV-30, AGENT-16; rulings A1548, A1580). One circuit per tenant and capability,
// built on first use from the capability's own descriptor limits and the policy of the pack's execution-limits file; no number is written here. Each change of a circuit's state is appended
// to the tenant's Record as CIRCUIT_STATE_CHANGED (record-event 4.8) before it lets a call through; a change the Record refuses is undone to OPEN by the breaker (fail closed). The state is
// held in this process and is protection, not a fact: after a restart every circuit starts CLOSED with an empty window, and the Record holds every change made before it (INV-30).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/execution/breaker"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/limits"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	// circuitEventType is the Record event of a circuit's change of state (PERD 32.2).
	circuitEventType = "CIRCUIT_STATE_CHANGED"
	// circuitEventMinor is the record-event.v4 minor of its payload (noema#1568). A constant, so the writer guard of record/chain (REC-18, A1136) holds it to the contract's table.
	circuitEventMinor = "4.8"
)

var (
	errCircuitLimits = errors.New("cmd/core: the circuit limits of the served packs cannot be read")
	errCircuitRecord = errors.New("cmd/core: CIRCUIT_STATE_CHANGED could not be appended")
)

// circuitLimits is what every circuit is built from: the limits of each capability's descriptor (breaker.ParamsOfV3) and the one breaker policy of the packs' execution-limits files.
type circuitLimits struct {
	params map[string]breaker.Params
	policy breaker.Policy
}

// has says whether the capability has limits, so a circuit can exist for it.
func (c *circuitLimits) has(capabilityID string) bool {
	if c == nil {
		return false
	}
	_, ok := c.params[capabilityID]
	return ok
}

// circuitLimitsOf reads the limits of the served packs. With no pack, no descriptor at v3 or no execution-limits file it is nil and no error: no circuit can be built, as before. Two
// execution-limits files whose policies differ, or a descriptor whose limits breaker.ParamsOfV3 refuses, is an error: no policy and no limit is chosen for them (AGENT-16).
func circuitLimitsOf(packs []*trustpack.Pack) (*circuitLimits, error) {
	if len(packs) == 0 {
		return nil, nil
	}
	ds, err := unionDescriptors(packs)
	if err != nil {
		return nil, err
	}
	var pol *breaker.Policy
	for _, p := range packs {
		for _, raw := range p.LimitsFiles() {
			l, err := limits.Load(bytes.NewReader(raw))
			if err != nil {
				if isExecutionLimitsFile(raw) { // a file that claims to be execution limits and does not load is a broken one: fail closed, never "no circuits"
					return nil, fmt.Errorf("%w: an execution-limits file does not load: %w", errCircuitLimits, err)
				}
				continue // another limits file of the pack (each kind is loaded by its own reader)
			}
			if pol != nil && *pol != l.Breaker {
				return nil, fmt.Errorf("%w: two execution-limits files give different breaker policies", errCircuitLimits)
			}
			b := l.Breaker
			pol = &b
		}
	}
	if pol == nil || len(ds) == 0 {
		return nil, nil
	}
	out := &circuitLimits{params: make(map[string]breaker.Params, len(ds)), policy: *pol}
	for i := range ds {
		if ds[i].Limits == nil {
			return nil, fmt.Errorf("%w: a capability descriptor has no limits", errCircuitLimits)
		}
		p, err := breaker.ParamsOfV3(*ds[i].Limits)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errCircuitLimits, err)
		}
		out.params[string(ds[i].CapabilityId)] = p
	}
	return out, nil
}

// isExecutionLimitsFile says whether a pinned limits file is meant to be an execution-limits.v1 document: it is not a JSON object, or it carries a circuit_breaker or a dispatch_budget
// member. A file that is not a JSON object is broken whatever its kind, so it counts too. Other kinds (anchor, session, masking and so on) carry neither member.
func isExecutionLimitsFile(raw []byte) bool {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return true
	}
	_, cb := doc["circuit_breaker"]
	_, db := doc["dispatch_budget"]
	return cb || db
}

// circuitRecorder appends CIRCUIT_STATE_CHANGED for one circuit's change in the tenant's own transaction, over the tenant's own login, as one writer identity, and commits. Each change is
// its own system event with a correlation ID of its own, as a key announcement is, and that ID is its object: an object_ref is minted by the core, never derived from the payload. The payload is the change and nothing of the target (record-event 4.8).
type circuitRecorder struct {
	login   func(tenantID string) (*pgxpool.Pool, bool)
	app     *chain.Appender
	writer  string
	timeout time.Duration
}

// record implements breaker.ChangeRecorder. The minor is the constant the contract's table gives the type. Any failure is an error that names no value; the breaker then keeps the circuit OPEN.
func (r circuitRecorder) record(k breaker.Key, c breaker.Change) error {
	if r.app == nil || r.app.IDs == nil || r.login == nil || r.timeout <= 0 || r.writer == "" {
		return errCircuitRecord
	}
	pool, ok := r.login(k.TenantID)
	if !ok || pool == nil {
		return errCircuitRecord
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()
	corr, err := r.app.IDs.ID("corr")
	if err != nil {
		return errCircuitRecord
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return errCircuitRecord
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }() // a no-op after the commit
	payload := contracts.RecordEventV4CircuitStateChangedPayload{
		CapabilityId: contracts.CommonV1PackId(k.CapabilityID), FromState: contracts.RecordEventV4CircuitState(c.From), ToState: contracts.RecordEventV4CircuitState(c.To),
		Reason: c.Reason, WindowCalls: int64(c.WindowCalls), WindowFailures: int64(c.WindowFailures),
	}
	if _, err := r.app.Append(ctx, tx, chain.Event{TenantID: k.TenantID, CorrelationID: corr, WrittenBy: r.writer, Actor: r.writer, EventType: circuitEventType,
		ObjectRef: corr, SchemaVersion: circuitEventMinor, Payload: payload}); err != nil {
		return errCircuitRecord
	}
	if err := tx.Commit(ctx); err != nil {
		return errCircuitRecord
	}
	return nil
}

// newCircuitSet builds the set of circuits over the limits, recording through the recorder.
func newCircuitSet(clk clock.Clock, l *circuitLimits, rec circuitRecorder) (*breaker.Set, error) {
	if l == nil {
		return nil, errCircuitLimits
	}
	return breaker.NewSetReporting(clk, l.params, l.policy, rec.record)
}

// writeCircuits is the set as the Controller's gate at E6 (controller.Circuits).
type writeCircuits struct{ set *breaker.Set }

var _ controller.Circuits = writeCircuits{}

// Allow implements controller.Circuits. A refusal is never a permit.
func (w writeCircuits) Allow(tenantID, capabilityID string) (controller.CircuitPermit, error) {
	if w.set == nil {
		return nil, breaker.ErrNoCircuit
	}
	p, err := w.set.Allow(tenantID, capabilityID)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, breaker.ErrNoCircuit
	}
	return p, nil
}

// readCircuits is the set as the evidence reader's gate (portread.Circuits).
type readCircuits struct{ set *breaker.Set }

var _ portread.Circuits = readCircuits{}

// Allow implements portread.Circuits. A refusal is never a permit.
func (r readCircuits) Allow(tenantID, capabilityID string) (portread.CircuitPermit, error) {
	if r.set == nil {
		return nil, breaker.ErrNoCircuit
	}
	p, err := r.set.Allow(tenantID, capabilityID)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, breaker.ErrNoCircuit
	}
	return p, nil
}
