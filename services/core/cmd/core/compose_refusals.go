package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// refusalsIn is what the Record of a refusal with no admitted intent is made of (TRU-14; A2156, Interim).
type refusalsIn struct {
	Clock     clock.Clock
	IDs       chain.IDSource
	Signer    chain.Signer             // the core-trust Record ring
	Logins    map[string]*pgxpool.Pool // each tenant's own Trust login
	TxTimeout time.Duration            // NOEMA_TRUST_DB_TIMEOUT_MS, the bound of every use of a Trust login
	Obs       *obsMetrics
	Logger    *slog.Logger
}

// composeRefusals gives the intake and the Trust port the one place where such a refusal is recorded, and returns it for the sweep that closes the periods (withRefusals). A missing part stops the start, but for the Record key:
// Trust is not composed without its Recorder, which needs that key, and if it were, every such refusal would fail to be recorded and be answered as UNKNOWN, not pass in silence.
func composeRefusals(in refusalsIn, svc *intake.Service, t orchestrator.Trust) (*trustport.RefusalAdapter, orchestrator.Trust, error) {
	port, ok := t.(trustport.Port)
	if !ok || svc == nil || absent(in.Clock) || absent(in.IDs) || len(in.Logins) == 0 || in.Logger == nil {
		return nil, nil, errors.New("cmd/core: the Record of a refusal needs Trust, its logins, the clock, the IDs and the log: they are not configured")
	}
	signers := map[string]chain.Signer{}
	if !absent(in.Signer) {
		signers[trustRecordIdentity] = in.Signer
	}
	a, err := trustport.NewRefusalAdapter(trustport.RefusalConfig{
		Begin:    trustBegin(in.Logins),
		Appender: in.Obs.appender(&chain.Appender{Clock: in.Clock, IDs: in.IDs, Signers: signers}),
		IDs:      in.IDs, TxTimeout: in.TxTimeout,
		Uncounted: func(tenantID string, cause error) { // the refusal is on the Record; only the limit was not applied
			in.Logger.Error("a refusal was recorded without being counted", "tenant_id", tenantID, "error_class", fmt.Sprintf("%T", cause)) // the error text is never logged (AGENT-13)
		},
	})
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the Record of a refusal: %w", err)
	}
	svc.Refusals, port.Refusals = a, a
	return a, port, nil
}

// refusalPeriods closes the ended periods of one tenant's refusals (trustport.RefusalAdapter).
type refusalPeriods interface {
	SweepDue(ctx context.Context, tenantID string, limit int) error
}

// withRefusals adds the closing of refusal periods to the one maintenance round of the core: the Outcome watch's, on its cadence, deadline and page (A1323). It is what writes the summary of a principal that is not
// refused again. Neither side stops the other, and the errors are joined.
func withRefusals(sweep postremedy.SweepFunc, p refusalPeriods, limit int) postremedy.SweepFunc {
	if isNilValue(p) {
		return sweep
	}
	return func(ctx context.Context, tenantID string) (postremedy.SweepReport, error) {
		rep, err := sweep(ctx, tenantID)
		return rep, errors.Join(err, p.SweepDue(ctx, tenantID, limit))
	}
}
