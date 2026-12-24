package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// compose_exposure_reader.go reads the tenant's exposure meter for the governed-write gate (GW1, A1320; REQ-TRU-014, INV-11, INV-31): `exposure_read(unit)` over the tenant's OWN trust_rw login, which
// takes the tenant from the login and never from an argument. The row is read at the moment of the question and never cached. A unit with no envelope row is "not declared" (the table then reads
// no limit); any other failure is an error and the gate fails closed.

// poolExposureReader reads over one Trust login per tenant. A tenant with no login is an error, never another tenant's meter (INV-12).
type poolExposureReader struct {
	Pools   map[string]*pgxpool.Pool
	Timeout time.Duration
}

var _ ExposureReader = poolExposureReader{}

func (r poolExposureReader) Read(ctx context.Context, tenantID, unit string) (used, limit int64, declared bool, err error) {
	pool := r.Pools[tenantID]
	if pool == nil || r.Timeout <= 0 {
		return 0, 0, false, ErrGovernedGate
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	err = pool.QueryRow(ctx, `SELECT used_magnitude, limit_magnitude FROM exposure_read($1)`, unit).Scan(&used, &limit)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, 0, false, nil
	case err != nil:
		return 0, 0, false, ErrGovernedGate
	}
	return used, limit, true, nil
}

// composeGovernedGate sets Trust's governed-write gate over the pack and the tenants' Trust logins. A pack that declares no compensating write needs none and sets nothing; one that declares
// such a write and cannot build its gate (no lattice, no limits, no reason codes) is a startup error, never a gate that is silently absent (INV-32, AGENT-16).
func composeGovernedGate(pack *trustpack.Pack, logins map[string]*pgxpool.Pool, timeout time.Duration, svc *intake.Service, logger *slog.Logger) error {
	if pack == nil || svc == nil {
		return nil
	}
	g, err := newGovernedGate(pack, poolExposureReader{Pools: logins, Timeout: timeout})
	if err != nil {
		return inputsFail("the pack's governed-write gate cannot be built", err)
	}
	if g != nil {
		if logger != nil {
			g.report = func(branch, held string) { logger.Info("governed gate answered", "branch", branch, "held", held) } // A1401: a name from a fixed vocabulary, never a value
		}
		svc.Governed = g
	}
	return nil
}
