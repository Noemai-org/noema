package main

import (
	"context"
	"log/slog"
	"sync/atomic"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
)

// unopenable_handoffs.go counts the handoffs that no operator can open and alerts on the ones of a live tenant (EXE-18; REQ-TRU-010, REQ-TRU-017; A2121; AGENT-13, AGENT-21).

// MetricHandoffNotOpenable is the name of the counter (PERD 44.1: noema_<name>_total). Its one label is LabelTenantLive.
const MetricHandoffNotOpenable = "noema_handoff_not_openable_total"

// LabelTenantLive is "true" when at least one capability of the tenant was in force at ASSISTED or GOVERNED, else "false".
const LabelTenantLive = "tenant_live"

// unopenableHandoffs is the count so far and the alert. As noema_injection_record_failures_total (A722), the count is in the process: noema#1630 brings the exporter, and until it registers this value a zero on a
// dashboard proves nothing. The console's own number comes from the Record (orchestrator/handoff/list) and does not depend on it.
type unopenableHandoffs struct {
	log         *slog.Logger
	quiet, live atomic.Uint64
}

var _ trustport.UnopenableHandoffs = (*unopenableHandoffs)(nil)

// HandoffUnopenable implements trustport.UnopenableHandoffs. In a tenant that is not live nobody was to take the matter, so it is a count and no alert.
func (u *unopenableHandoffs) HandoffUnopenable(ctx context.Context, tenantID, decisionID string, h trustrecorder.HandoffUnopenable) {
	if !h.Raised {
		u.quiet.Add(1)
		return
	}
	u.live.Add(1)
	telemetry.Logger(ctx, u.log).LogAttrs(ctx, slog.LevelError, "a matter of a live tenant was given to a person and nobody can open it: its capability is not in a live mode",
		slog.String("tenant_id", tenantID), slog.String("decision_id", decisionID), slog.String("mode", h.Mode.String()))
}

// Value is the count for one value of LabelTenantLive.
func (u *unopenableHandoffs) Value(tenantLive bool) uint64 {
	if tenantLive {
		return u.live.Load()
	}
	return u.quiet.Load()
}
