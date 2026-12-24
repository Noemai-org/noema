// Package handoffbind tells the Recorder which handoff setting an ESCALATE is bound to (EXE-18, TRU-25; REQ-TRU-010; INV-12; A1867). It reads the tenant's own setting in the decision's transaction and decides
// nothing.
package handoffbind

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// Binder implements recorder.HandoffSettings over the settings store.
type Binder struct{}

var _ recorder.HandoffSettings = Binder{}

// InForce implements recorder.HandoffSettings.
func (Binder) InForce(ctx context.Context, tx pgx.Tx, capabilityID string) (recorder.HandoffSetting, bool, error) {
	s, err := settings.InForce(ctx, tx, capabilityID)
	if errors.Is(err, settings.ErrNone) {
		return recorder.HandoffSetting{}, false, nil
	}
	if err != nil {
		return recorder.HandoffSetting{}, false, err
	}
	return recorder.HandoffSetting{CapabilityID: s.CapabilityID, Version: s.Version}, true, nil
}
