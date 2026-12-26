package modegate

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// Settings is intake.ModeSettings over the tenants' own Trust logins (A2285; REQ-TRU-017; INV-12, INV-16). It reads the setting the grant's own gate reads (currentConfig), of the whole capability.
type Settings struct {
	pools   trustpg.Pools
	timeout time.Duration
}

var _ intake.ModeSettings = (*Settings)(nil)

// NewSettings takes the tenants' logins and the time limit of one read. A missing part is an error.
func NewSettings(pools map[string]*pgxpool.Pool, timeout time.Duration) (*Settings, error) {
	if timeout <= 0 {
		return nil, errors.New("modegate: the mode settings need a time limit above zero")
	}
	p, err := trustpg.NewPools(pools)
	if err != nil {
		return nil, err
	}
	return &Settings{pools: p, timeout: timeout}, nil
}

// HasMode implements intake.ModeSettings. A mode set to OFF is a setting. A tenant with no login is an error, never read over another tenant's.
func (s *Settings) HasMode(ctx context.Context, tenantID, capabilityID string) (bool, error) {
	if s == nil || tenantID == "" || capabilityID == "" {
		return false, errors.New("modegate: no reader, no tenant or no capability")
	}
	pool, err := s.pools.For(tenantID)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	c, err := currentConfig(ctx, pool, tenantID, capabilityID, "")
	return c != nil, err
}
