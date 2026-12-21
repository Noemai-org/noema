package main

// The Outcome side of a governed write (GW1, A1326 gap 8; REQ-VER-001, REQ-OUT-006, REQ-EXE-009; INV-04, INV-07, INV-12, INV-14, INV-38, AGENT-21).
// governedOutcome wraps the Outcome verifier of the write path. After the verifier has given a verdict for a governed write, the target's own answer to find_effect is read on the read credential and kept
// as a finding on the Record, and the write's effect slot is settled from the verdict and that finding. A HTTP status, a receipt or silence settles nothing (INV-04, INV-07). A write that is not governed
// passes through untouched. Every failure is an error and claims no verdict: the verdict already on the Record stays, the slot stays where it is, and a redelivery finds the finding it already wrote
// (the read id is the grant's own). The core names no capability and no target (INV-14): the commands and numbers come from the pack and the qualification record.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/slotsettle"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// governedCap is what the pack gives for one governed capability.
type governedCap struct {
	ConnectorRef        string // the descriptor's adapter_binding.connector_ref: with Command it names the qualification record
	Command             string // the descriptor's adapter_binding.command: the command the target's effect must carry
	SettleWindowSeconds int64  // the pack's settle window of the capability's outcome
	// Remedy is set for a COMPENSATING capability: its ACHIEVED verdict opens the post-remedy watch (A1338). Unit and WatchWindowSeconds are the pack's governed limits' (the unit of the original's
	// magnitude and the pack's late_arrival_watch_ms in whole seconds).
	Remedy             bool
	Unit               string
	WatchWindowSeconds int64
}

// governedFacts are the facts of one grant that the finding is about.
type governedFacts struct {
	CapabilityID, CorrelationID, DecisionID string
	SlotKey, TargetRef, IdempotencyKey      string
	SlotEpoch                               int64
	DispatchedAt                            time.Time
}

type governedFactsSource interface {
	Facts(ctx context.Context, tenantID, grantID string) (governedFacts, error)
}

type findingRecorder interface {
	Record(ctx context.Context, r effectfinding.Request) (effectfinding.Result, error)
}

type slotSettler interface {
	Settle(ctx context.Context, correlationID string) (slotsettle.Result, error)
}

// horizonSource gives the in-flight horizon of the connector's qualification record for a command (absence_conditions.in_flight_horizon_seconds).
type horizonSource interface {
	InFlightHorizon(ctx context.Context, tenantID, connectorRef, command string) (int64, error)
}

// governedTenant is the Outcome and Execution parts of one tenant, each on that tenant's own login (INV-12).
type governedTenant struct {
	Facts    governedFactsSource
	Findings findingRecorder
	Settler  slotSettler
	Horizons horizonSource
	// Originals gives a remedy's original write, read from the plan inputs of its decision.
	Originals originalSource
}

// originalSource reads the original write a remedy's decision was planned with. Absent is (zero, false, nil).
type originalSource interface {
	Original(ctx context.Context, tenantID, decisionID string) (originalWrite, bool, error)
}

var errNoGovernedTenant = errors.New("cmd/core: the tenant has no Outcome parts for governed writes")

type governedOutcome struct {
	Inner   orchestrator.Verifier
	Caps    map[string]governedCap
	Tenants map[string]governedTenant
	// Timeout bounds the finding and the settle when the caller gave no deadline of its own.
	Timeout time.Duration
	// Reader is the connector's find_effect on the read credential, for the first read of a remedy's original (A1338); Clock is the composition's.
	Reader effectfinding.EffectReader
	Clock  effectfinding.Clock
}

var _ orchestrator.Verifier = governedOutcome{}

// Verify implements orchestrator.Verifier.
func (g governedOutcome) Verify(ctx context.Context, s orchestrator.Session, decisionID, grantID string) (contracts.EnumsV1Verdict, error) {
	verdict, err := g.Inner.Verify(ctx, s, decisionID, grantID)
	if err != nil {
		return "", err
	}
	if verdict != contracts.EnumsV1VerdictACHIEVED && verdict != contracts.EnumsV1VerdictUNKNOWN {
		return verdict, nil
	}
	t, ok := g.Tenants[s.TenantID]
	if !ok || s.TenantID == "" {
		return "", errNoGovernedTenant
	}
	if _, has := ctx.Deadline(); !has {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, g.Timeout)
		defer cancel()
	}
	f, err := t.Facts.Facts(ctx, s.TenantID, grantID)
	if err != nil {
		return "", fmt.Errorf("cmd/core: governed facts of %s: %w", grantID, err)
	}
	c, governed := g.Caps[f.CapabilityID]
	if !governed {
		return verdict, nil
	}
	readID, err := readIDOf(grantID)
	if err != nil {
		return "", err
	}
	horizon, err := t.Horizons.InFlightHorizon(ctx, s.TenantID, c.ConnectorRef, c.Command)
	if err != nil {
		return "", fmt.Errorf("cmd/core: the in-flight horizon of %s: %w", grantID, err)
	}
	window := c.SettleWindowSeconds
	var watch *verifier.RemedyWatch
	if c.Remedy {
		if watch, err = g.remedyWatch(ctx, t, c, s.TenantID, grantID, f, horizon); err != nil {
			return "", err
		}
	}
	if _, err := t.Findings.Record(ctx, effectfinding.Request{
		TenantID: s.TenantID, CorrelationID: f.CorrelationID, ReadID: readID, Capability: f.CapabilityID, TargetRef: f.TargetRef, SubjectRef: f.TargetRef,
		IdempotencyKey: f.IdempotencyKey, ExpectedCommand: c.Command, SlotKey: f.SlotKey, SlotEpoch: f.SlotEpoch, DispatchedAt: f.DispatchedAt,
		SettleWindowSeconds: &window, InFlightHorizonSeconds: &horizon, RemedyWatch: watch,
	}); err != nil {
		return "", fmt.Errorf("cmd/core: the effect finding of %s: %w", grantID, err)
	}
	if _, err := t.Settler.Settle(ctx, f.CorrelationID); err != nil {
		return "", fmt.Errorf("cmd/core: the slot settle of %s: %w", grantID, err)
	}
	return verdict, nil
}

// readIDOf makes the id of the finding's read from the grant's own id, so a redelivery of the same verification finds the finding it wrote: `grt_<x>` becomes `evr_<x>`.
func readIDOf(grantID string) (string, error) {
	_, rest, ok := strings.Cut(grantID, "_")
	if !ok || rest == "" {
		return "", errors.New("cmd/core: the grant id has no usable form for a read id")
	}
	return "evr_" + rest, nil
}
