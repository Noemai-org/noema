// Package handoffbind tells the Recorder which handoff setting an ESCALATE is bound to (EXE-18, TRU-25; REQ-TRU-010; INV-12; A1867). It reads the tenant's own setting in the decision's transaction and decides
// nothing.
package handoffbind

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// ErrConfig is a binder with no clock.
var ErrConfig = errors.New("handoffbind: the binder needs a clock")

// Binder implements recorder.HandoffSettings over the settings store.
type Binder struct{ clock clock.Clock }

var _ recorder.HandoffSettings = (*Binder)(nil)

// New builds the binder.
func New(clk clock.Clock) (*Binder, error) {
	if clk == nil {
		return nil, ErrConfig
	}
	return &Binder{clock: clk}, nil
}

// InForce implements recorder.HandoffSettings.
func (b *Binder) InForce(ctx context.Context, tx pgx.Tx, capabilityID string) (recorder.HandoffSetting, bool, error) {
	return recorder.HandoffSetting{}, false, errors.New("handoffbind: not built")
}
