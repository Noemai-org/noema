package controller

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// ErrRecoveryLoopConfig is returned by RecoveryLoop.Run when a required part is missing. STUB (red commit).
var ErrRecoveryLoopConfig = errors.New(errPrefix + "the recovery loop is not fully configured")

// Recoverer is the one method of the Controller that the loop calls.
type Recoverer interface {
	RecoverAged(ctx context.Context, tenantID string, minAge time.Duration) (int, error)
}

// RecoveryLoop is the caller of the sweeper (A2030). STUB (red commit): Run does nothing.
type RecoveryLoop struct {
	Clock      clock.Clock
	Every      time.Duration
	Timeout    time.Duration
	MinAge     time.Duration
	Tenants    []string
	Recoverers map[string]Recoverer
	OnError    func(tenantID string, err error)
	OnWritten  func(tenantID string, written int)
}

// Run is the loop. STUB.
func (l *RecoveryLoop) Run(ctx context.Context) error { return nil }
