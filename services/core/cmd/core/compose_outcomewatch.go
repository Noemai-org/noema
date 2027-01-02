package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

// The Outcome watch's settings (STM-01, A1191; REQ-VER-004, REQ-VER-007, REQ-SEC-004; INV-29, AGENT-16). All four are required and none has a default; a missing one is a named gap of /readyz.
const (
	// NOEMA_OUTCOME_DSN_DIR (EnvOutcomeDSNDir, execution.go) is the directory of Outcome's own per-tenant logins (outcome_rw); the watch reads the same one.
	// NOEMA_OUTCOME_KEY_DIR (EnvOutcomeKeyDir) and NOEMA_OUTCOME_KEY_MAX_ACTIVE (EnvOutcomeKeyMaxActive) are declared with Outcome's verifier settings (compose_verifier.go); the watch reads the same two.
	// EnvOutcomeWatchSweepMS is the time between two rounds of the watch sweep, in whole milliseconds. The sweep is the REQ-VER-004 fallback of the Temporal timer, which is the primary closer.
	EnvOutcomeWatchSweepMS = "NOEMA_OUTCOME_WATCH_SWEEP_MS"
	// EnvOutcomeWatchSweepTimeoutMS is the deadline of one tenant's sweep, in whole milliseconds (A1323).
	EnvOutcomeWatchSweepTimeoutMS = "NOEMA_OUTCOME_WATCH_SWEEP_TIMEOUT_MS"
	// EnvOutcomeWatchRollbackTimeoutMS bounds the rollback of a failed watch write, in whole milliseconds (A1323).
	EnvOutcomeWatchRollbackTimeoutMS = "NOEMA_OUTCOME_WATCH_ROLLBACK_TIMEOUT_MS"
	// EnvOutcomeWatchPageLimit is how many open watches one tenant's sweep lists (A1323).
	EnvOutcomeWatchPageLimit = "NOEMA_OUTCOME_WATCH_PAGE_LIMIT"
)

// outcomeWatchNames is the order in which a missing setting is named. The last three are the values of A1323 (bench values, SYNTHETIC and non-canonical, in deploy/compose; none in code or a pack).
var outcomeWatchNames = []string{EnvOutcomeDSNDir, EnvOutcomeKeyDir, EnvOutcomeKeyMaxActive, EnvOutcomeWatchSweepMS, EnvOutcomeWatchSweepTimeoutMS, EnvOutcomeWatchRollbackTimeoutMS, EnvOutcomeWatchPageLimit}

// outcomeWatchSettings are the four settings, once all are given and valid.
type outcomeWatchSettings struct {
	DSNDir, KeyDir string
	KeyMaxActive   int
	SweepEvery     time.Duration
	SweepTimeout   time.Duration
	Rollback       time.Duration
	PageLimit      int
}

// outcomeWatch is the built component: the sweep loop and the writer of each tenant. It is nil until the loop can be built whole: /readyz names "outcome watch" while it is.
type outcomeWatch struct {
	Sweeper *postremedy.Sweeper
	// Writers is the post-remedy writer of each tenant, on that tenant's own logins. The write path opens a watch through it when a correction reaches ACHIEVED.
	Writers map[string]*postremedy.Writer
	// Arrivals verifies the handoffs that arrived and hands their investigations off, in the same round (A1869, A1891).
	Arrivals handoffArrivals
	fatal    chan error
}

// Fatal delivers the error that ended the sweep loop, if it ends on its own (it ends only on a configuration it refuses).
func (w *outcomeWatch) Fatal() <-chan error {
	if w == nil {
		return nil
	}
	return w.fatal
}

// outcomeWatchSettingsFrom reads the four settings. An absent one is named in missing, in the order of the constants; a present one that is not valid is an error that names the setting and never
// echoes the value (AGENT-13). With any missing, the settings are the zero value: nothing is invented.
func outcomeWatchSettingsFrom(env Env) (set outcomeWatchSettings, missing []string, err error) {
	get := func(name string) string {
		if env.Getenv == nil {
			return ""
		}
		return env.Getenv(name)
	}
	names := outcomeWatchNames
	for _, n := range names {
		if get(n) == "" {
			missing = append(missing, n)
		}
	}
	var out outcomeWatchSettings
	out.DSNDir, out.KeyDir = get(EnvOutcomeDSNDir), get(EnvOutcomeKeyDir)
	if v := get(EnvOutcomeKeyMaxActive); v != "" {
		n, err := parseKeyOverlap(EnvOutcomeKeyMaxActive, v) // A739: the one overlap bound of every key ring
		if err != nil {
			return outcomeWatchSettings{}, nil, err
		}
		out.KeyMaxActive = n
	}
	if v := get(EnvOutcomeWatchSweepMS); v != "" {
		d, err := recorderSettingMS(env, EnvOutcomeWatchSweepMS)
		if err != nil {
			return outcomeWatchSettings{}, nil, err
		}
		out.SweepEvery = d
	}
	if v := get(EnvOutcomeWatchSweepTimeoutMS); v != "" {
		d, err := recorderSettingMS(env, EnvOutcomeWatchSweepTimeoutMS)
		if err != nil {
			return outcomeWatchSettings{}, nil, err
		}
		out.SweepTimeout = d
	}
	if v := get(EnvOutcomeWatchRollbackTimeoutMS); v != "" {
		d, err := recorderSettingMS(env, EnvOutcomeWatchRollbackTimeoutMS)
		if err != nil {
			return outcomeWatchSettings{}, nil, err
		}
		out.Rollback = d
	}
	if v := get(EnvOutcomeWatchPageLimit); v != "" {
		n, err := parsePositive(EnvOutcomeWatchPageLimit, v)
		if err != nil {
			return outcomeWatchSettings{}, nil, err
		}
		out.PageLimit = n
	}
	if len(missing) > 0 {
		return outcomeWatchSettings{}, missing, nil
	}
	return out, nil, nil
}

// checkOutcomeWatch reads the settings and says which are missing, for Components.OutcomeWatchUnbuilt.
func checkOutcomeWatch(env Env) (missing []string, err error) {
	_, missing, err = outcomeWatchSettingsFrom(env)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the Outcome watch: %w", err)
	}
	return missing, nil
}

// buildOutcomeWatch builds the watch once all its settings are given and the Execution side's Outcome logins exist: one post-remedy writer per tenant on that tenant's own outcome_rw login, its
// Record read on the tenant's record_read login, and the sweep loop over them in sorted tenant order, started under ctx. With a setting missing, or no Execution parts, it builds nothing and
// returns no error: /readyz keeps naming the gap. The returned function stops the loop and closes the Record read pools.
func buildOutcomeWatch(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource, parts *executionParts, trust exposureIn, orch *orchestratorRecorder, deliverers delivererSource, logger *slog.Logger) (*outcomeWatch, func(), error) {
	noop := func() {}
	set, missing, err := outcomeWatchSettingsFrom(env)
	if err != nil {
		return nil, noop, fmt.Errorf("cmd/core: the Outcome watch: %w", err)
	}
	if len(missing) > 0 || parts == nil || len(parts.OutcomePools) == 0 || env.Getenv(EnvRecordReadDSNDir) == "" {
		return nil, noop, nil
	}
	ring, err := signing.LoadRing(outcomeIdentity, set.KeyDir, signing.Options{MaxActive: set.KeyMaxActive})
	if err != nil {
		return nil, noop, fmt.Errorf("cmd/core: %s: the signing keys cannot be loaded", EnvOutcomeKeyDir)
	}
	readers, closeReaders, err := loginPools(ctx, env, EnvRecordReadDSNDir)
	if err != nil {
		return nil, noop, err
	}
	rec := trust.Obs.appender(&chain.Appender{Clock: clk, IDs: ids, Signers: map[string]chain.Signer{outcomeIdentity: ring}})
	w := &outcomeWatch{Writers: make(map[string]*postremedy.Writer, len(parts.OutcomePools)), fatal: make(chan error, 1)}
	tenants := make([]string, 0, len(parts.OutcomePools))
	var drivers map[string]exposureRunner
	for tenant, pool := range parts.OutcomePools {
		reader, ok := readers[tenant]
		if !ok {
			closeReaders()
			return nil, noop, fmt.Errorf("cmd/core: %s: tenant %s has no Record read login for the Outcome watch", EnvRecordReadDSNDir, tenant)
		}
		w.Writers[tenant] = &postremedy.Writer{Pool: pool, Reader: reader, Rec: rec, Clock: clk, IDs: ids, RollbackTimeout: set.Rollback}
		if d, ok := trust.driver(tenant, reader, clk, ids, set.Rollback); ok {
			if drivers == nil {
				drivers = map[string]exposureRunner{}
			}
			drivers[tenant] = d
		}
		tenants = append(tenants, tenant)
	}
	sort.Strings(tenants)
	delivers, err := deliverers()
	if err != nil {
		closeReaders()
		return nil, noop, err
	}
	w.Arrivals, err = newHandoffArrivals(orch, parts.OutcomePools, rec, delivers, set.Rollback)
	if err != nil {
		closeReaders()
		return nil, noop, err
	}
	w.Sweeper = &postremedy.Sweeper{
		Clock: clk, Every: set.SweepEvery, Timeout: set.SweepTimeout, Tenants: tenants,
		Sweep: withRefusals(watchSweep(w.Writers, drivers, w.Arrivals, clk, set.PageLimit), trust.Refusals, set.PageLimit),
		OnError: func(tenantID string, err error) {
			logger.Error("outcome watch sweep", "tenant_id", tenantID, "error_class", fmt.Sprintf("%T", err)) // the error text is never logged (AGENT-13)
		},
	}
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := w.Sweeper.Run(rctx); err != nil {
			w.fatal <- err
		}
	}()
	return w, func() { cancel(); <-done; closeReaders() }, nil
}

// exposureRunner is Trust's side of the sweep: it acts on the closes of watches and on grants that expired unspent (A893, A1130). trust/exposure.Driver implements it.
type exposureRunner interface {
	ProcessWatchClosed(ctx context.Context, tenantID string) (exposure.Report, error)
	ProcessExpiredGrants(ctx context.Context, tenantID string, now time.Time) (exposure.ExpiryReport, error)
}

// dueSweeper is Outcome's side of the sweep: the post-remedy writer's SweepDue.
type dueSweeper interface {
	SweepDue(ctx context.Context, tenantID string, limit int) (postremedy.SweepReport, error)
}

// exposureIn is what Trust leaves for the sweep: the core-trust Record ring and each tenant's own trust_rw login.
type exposureIn struct {
	Signer chain.Signer
	Logins map[string]*pgxpool.Pool
	// Refusals closes the ended periods of the refusals with no admitted intent (A2156); nil closes none.
	Refusals refusalPeriods
	// Obs is the process's metrics: the appenders of the sweep report a signing refusal to the outage tracker (SEC-24). Nil observes and reports nothing.
	Obs *obsMetrics
}

// driver is the tenant's exposure driver on its trust_rw login (the meter) and its record_read login (the rows). With no signer or no login there is none, and the sweep runs Outcome's side alone.
func (e exposureIn) driver(tenant string, reader *pgxpool.Pool, clk clock.Clock, ids chain.IDSource, rollback time.Duration) (exposureRunner, bool) {
	login := e.Logins[tenant]
	if e.Signer == nil || login == nil || reader == nil {
		return nil, false
	}
	rec := e.Obs.appender(&chain.Appender{Clock: clk, IDs: ids, Signers: map[string]chain.Signer{trustRecordIdentity: e.Signer}})
	return exposure.Driver{Rows: exposure.PoolRows{Pool: reader}, Meter: &exposure.Meter{Pool: login, Rec: rec, RollbackTimeout: rollback}}, true
}

// watchSweep is one tenant's sweep: Outcome closes the watches whose window is over, then Trust acts on every close and on every grant that expired unspent, then the handoffs that arrived are
// verified and their investigations handed off (A1869, A1891). They run on the one cadence and the one deadline of A1323; none skips another, and the errors are joined. A tenant with no writer is an error, never another tenant's sweep (INV-12).
func watchSweep[W dueSweeper](writers map[string]W, drivers map[string]exposureRunner, arrivals handoffArrivals, clk clock.Clock, limit int) postremedy.SweepFunc {
	return func(ctx context.Context, tenantID string) (postremedy.SweepReport, error) {
		w, ok := writers[tenantID]
		if !ok {
			return postremedy.SweepReport{}, errNoGovernedTenant
		}
		rep, err := w.SweepDue(ctx, tenantID, limit)
		d, has := drivers[tenantID]
		if !has {
			return rep, errors.Join(err, arrivals.SweepDue(ctx, tenantID, limit))
		}
		_, werr := d.ProcessWatchClosed(ctx, tenantID)
		_, eerr := d.ProcessExpiredGrants(ctx, tenantID, clk.Now())
		return rep, errors.Join(err, werr, eerr, arrivals.SweepDue(ctx, tenantID, limit))
	}
}
