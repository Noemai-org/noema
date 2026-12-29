package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// obs_observe.go: the scheduled Record observer (OBS-06; REQ-OBS-001, REQ-AUD-006; DEBT-02 criterion 2; INV-21, INV-22, AGENT-13, AGENT-16, AGENT-21). On a schedule of the composition's own it
// reads each served tenant's chain, as that tenant's record_read login through the one sanctioned read (record_read_chain_t, the database takes the tenant from the login: DEBT-04), and hands the
// rows to alerting.Standard.ObserveRecord, which counts the SECURITY_EVENT SIGNATURE_INVALID events not counted before in noema_signature_invalid_total. The Record stays the evidence; the counter
// is derived from it and decides nothing.
//
//   - The interval is NOEMA_METRICS_OBSERVE_INTERVAL_MS: required, no default in code, a pack or a Compose file of this change (AGENT-16). Without it the observer does not start, and the gate it feeds
//     stays NO SOURCE (a zero it never counted is not shown). Its value is an [OPEN] item (status/OBS-06.md): the Founders' or the Engineering Lead's number.
//   - The cursor of ObserveRecord is in memory. No existing table holds it and a migration is not built here, so a restart reads each chain again and counts what it finds: an old SIGNATURE_INVALID
//     alerts again after a restart (a false repeat, never a missed alert; DEBT-02 criterion 3 is where that is closed).
//   - A read is the tenant's whole chain (ReadChain has no start position), inside a read-only REPEATABLE READ transaction. Each tenant has an equal share of the interval, so the reads
//     of one pass end inside it however many tenants are slow, and a slow tenant takes no other tenant's time. A tenant whose chain does not fit its share puts the gate back to NO SOURCE.
//   - When a read fails, the gate goes back to NO SOURCE until a pass succeeds again: a zero that was not read from a healthy source is not shown. A SECURITY_EVENT body that cannot be read never
//     becomes readable (the Record does not change), so the gate then stays NO SOURCE for as long as the process runs.
//
// EnvMetricsObserveInterval is the setting. An invalid value stops the process; an absent one means the observer is off.
const EnvMetricsObserveInterval = "NOEMA_METRICS_OBSERVE_INTERVAL_MS"

// observeChainReader reads one tenant's chain, in chain order, within the context's deadline.
type observeChainReader func(ctx context.Context, tenantID string) ([]chain.Row, error)

// recordObserver is the loop. Its fields are set once by newRecordObserver.
type recordObserver struct {
	o       *obsMetrics
	tenants []string
	read    observeChainReader
	every   time.Duration
	onError func(tenantID string, err error)
}

// observeInterval reads the setting: absent is (0, false, nil); present and not a positive whole number of milliseconds that fits a duration is an error that names the setting and never the value.
func observeInterval(env Env) (time.Duration, bool, error) {
	if env.Getenv == nil || env.Getenv(EnvMetricsObserveInterval) == "" {
		return 0, false, nil
	}
	d, err := readMillis(env, EnvMetricsObserveInterval)
	if err != nil {
		return 0, false, err
	}
	return d, true, nil
}

// newRecordObserver builds the loop over the served tenants. onError, when set, is told which tenant failed and why; the caller must not log the text (AGENT-13).
func newRecordObserver(o *obsMetrics, tenants []string, read observeChainReader, every time.Duration, onError func(tenantID string, err error)) *recordObserver {
	return &recordObserver{o: o, tenants: append([]string(nil), tenants...), read: read, every: every, onError: onError}
}

func (r *recordObserver) fail(tenant string, err error) {
	if r.onError != nil {
		r.onError(tenant, err)
	}
}

// Pass reads each tenant once and returns the number of tenants whose read or whose bodies failed. It attaches the signature gate when every tenant was read, and detaches it when any was not: the
// gate then reads NO SOURCE and not a zero (a count it already holds stays visible). A pass cut short by its own context changes nothing.
func (r *recordObserver) Pass(ctx context.Context) int {
	failed := 0
	for _, tenant := range r.tenants {
		rctx, cancel := context.WithTimeout(ctx, r.every/time.Duration(len(r.tenants)))
		rows, err := r.read(rctx, tenant)
		cancel()
		if err == nil {
			_, err = r.o.std.ObserveRecord(tenant, rows)
		}
		if err != nil {
			failed++
			r.fail(tenant, err)
		}
	}
	if ctx.Err() != nil {
		return failed
	}
	var err error
	if failed == 0 {
		err = r.o.attach(gateSignatureInvalid)
	} else {
		err = r.o.std.Detach(gateSignatureInvalid)
	}
	if err != nil {
		r.fail("", err) // a defect of the sources list: loud, never silent
	}
	return failed
}

// Run does a pass at once and then one each interval on the injected clock, until ctx ends. It returns ctx's error.
func (r *recordObserver) Run(ctx context.Context) error {
	for {
		r.Pass(ctx)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-r.o.clk.After(r.every):
		}
	}
}

// recordsReader reads a tenant's chain as that tenant's record_read login, in a read-only REPEATABLE READ transaction (what Build and the Journal read through).
func recordsReader(dbs reconstruct.TenantDBs) observeChainReader {
	return func(ctx context.Context, tenantID string) ([]chain.Row, error) {
		db, err := dbs.For(tenantID)
		if err != nil {
			return nil, err
		}
		tx, err := db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
		if err != nil {
			return nil, fmt.Errorf("record observer: begin: %w", err)
		}
		defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }() // a read-only transaction: nothing to commit
		return chain.ReadChain(ctx, tx)
	}
}

// observerGap says why the observer is not started, as fixed text with no value, or "" when it can start. The gate it feeds then stays NO SOURCE.
func observerGap(env Env, o *obsMetrics, c Components) (time.Duration, string, error) {
	every, on, err := observeInterval(env)
	switch {
	case err != nil:
		return 0, "", err
	case o == nil:
		return 0, "metrics are not built", nil
	case c.Records == nil:
		return 0, "the Record reader is not built", nil
	case len(c.ServedTenants) == 0:
		return 0, "no tenant is served", nil
	case !on:
		return 0, EnvMetricsObserveInterval + " is not set (it has no default)", nil
	}
	return every, "", nil
}

// startRecordObserver starts the loop under ctx when its settings and the Record reader allow, and returns the function that stops it and waits. When it does not start it logs one line saying
// why (fixed text) and returns a stop that does nothing. A failed pass is logged with the tenant's own reference omitted and the error's class only (AGENT-13).
func startRecordObserver(ctx context.Context, env Env, o *obsMetrics, c Components, logger *slog.Logger) (func(), error) {
	every, gap, err := observerGap(env, o, c)
	if err != nil {
		return func() {}, fmt.Errorf("cmd/core: %w", err)
	}
	if gap != "" {
		if logger != nil && o != nil {
			logger.Warn("record observer not started: the signature gate stays NO SOURCE", "reason", gap)
		}
		return func() {}, nil
	}
	onError := func(_ string, err error) {
		if logger != nil && !errors.Is(err, context.Canceled) {
			logger.Error("record observer", "error_class", fmt.Sprintf("%T", err))
		}
	}
	obs := newRecordObserver(o, c.ServedTenants, o.observeRecordCounts(c.ServedTenants, o.observeAttempts(c.ServedTenants, recordsReader(c.Records), onError), onError), every, onError) // UND-07: the same read feeds the prohibited attempts
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); _ = obs.Run(rctx) }()
	return func() { cancel(); <-done }, nil
}
