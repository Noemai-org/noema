package modegate

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// Settings is intake.ModeSettings over the tenants' own Trust logins (A2285; REQ-TRU-017).
type Settings struct {
	pools   map[string]*pgxpool.Pool
	timeout time.Duration
}

var _ intake.ModeSettings = (*Settings)(nil)

// NewSettings builds it. RED: not built.
func NewSettings(pools map[string]*pgxpool.Pool, timeout time.Duration) (*Settings, error) {
	return &Settings{pools: pools, timeout: timeout}, nil
}

// HasMode implements intake.ModeSettings. RED: not built.
func (*Settings) HasMode(context.Context, string, string) (bool, error) { return true, nil }
