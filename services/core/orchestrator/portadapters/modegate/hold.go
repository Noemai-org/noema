package modegate

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// hold.go puts on the Record that a stored GOVERNED runs in ASSISTED because nobody can be handed a matter (EXE-18; A2121; REQ-TRU-017, REQ-AUD-001; SoT §39 "No silent downgrade").
//
// The gate runs in the transaction of a decision, which may be refused and rolled back, and the hold is true all the same. So the gate only looks: when the Record does not say so yet it answers
// modes.UnrecordedHold, nothing is decided, and the Recorder's adapter writes the event in a transaction of its own (HoldRecorder) and asks again. It costs one read, and only while a capability is held.

const holdEmitter = "core-trust"

// recorded is nil when the setting is not held or the Record says that it is.
func (g *TrustGate) recorded(ctx context.Context, tx pgx.Tx, cfg *modes.Config, caps modes.Caps) error {
	h, held := modes.HeldFrom(cfg, caps, g.clock.Now())
	if !held {
		return nil
	}
	said, err := holdSaid(ctx, tx, h)
	if err != nil || said {
		return err
	}
	return &modes.UnrecordedHold{Held: h}
}

func holdSaid(ctx context.Context, tx pgx.Tx, h modes.Held) (said bool, err error) {
	if err := tx.QueryRow(ctx, `SELECT capability_mode_hold_recorded_t($1)`, h.Ref()).Scan(&said); err != nil {
		return false, fmt.Errorf("modegate: whether the hold is on the Record could not be read: %w", err)
	}
	return said, nil
}

// HoldRecorder writes the event of a hold, once for each hold whoever asks.
type HoldRecorder struct{ Appender *chain.Appender }

// RecordHold writes in tx, which is Trust's login of the tenant, and does not commit. The lock makes a second writer wait for the first and then find its event.
func (r HoldRecorder) RecordHold(ctx context.Context, tx pgx.Tx, tenantID, correlationID string, h modes.Held) error {
	if r.Appender == nil {
		return ErrConfig
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('mode-hold:' || $1 || '/' || $2, 0))`, tenantID, h.Ref()); err != nil {
		return fmt.Errorf("modegate: the hold could not be locked: %w", err)
	}
	said, err := holdSaid(ctx, tx, h)
	if err != nil || said {
		return err
	}
	if _, err := r.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: correlationID, WrittenBy: holdEmitter, Actor: holdEmitter, EventType: "OPS_ALERT_RAISED", ObjectRef: h.Ref(),
		Payload: map[string]any{"schema_version": "1.0", "alert": "GOVERNED_HELD_AT_ASSISTED", "capability_id": h.CapabilityID, "config_version": h.ConfigVersion, "pack_version": h.PackVersion,
			"requested_mode": modes.Governed.String(), "effective_mode": modes.Assisted.String(), "reason": string(h.Reason)}}); err != nil {
		return fmt.Errorf("modegate: the hold could not be put on the Record: %w", err)
	}
	return nil
}
