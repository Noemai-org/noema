package anchor

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const errPrefix = "anchor: "

// Results of an anchor, the second label of noema_record_anchor_total.
const (
	resultAnchored = "ANCHORED"
	resultMissed   = "MISSED"
)

// ErrMissed is returned for an anchor that was not stored. A missed anchor is never reported as anchored (SEC-14 A6).
var ErrMissed = errors.New("anchor: the anchor was not stored")

// Head is the newest event of a tenant's chain.
type Head struct {
	Seq  int64
	Hash string
}

// Heads reads the chain heads to anchor.
type Heads interface {
	Tenants(ctx context.Context) ([]string, error)
	// Head returns the tenant's newest event; ok is false for a tenant that has never written (nothing to anchor).
	Head(ctx context.Context, tenantID string) (h Head, ok bool, err error)
}

// Receipt is what the store answers for a stored anchor.
type Receipt struct{ VersionID string }

// Putter is the put-only writer.
type Putter interface {
	Put(ctx context.Context, key string, body []byte) (Receipt, error)
}

// Missed is the alert for an anchor that could not be stored: identifiers and an enum, never store text.
type Missed struct {
	TenantID string
	Seq      int64
	Kind     Kind
	Attempts int
}

// Alerts raises the missed-anchor alert. Its failure is returned, never swallowed.
type Alerts interface {
	AnchorMissed(ctx context.Context, m Missed) error
}

// Metrics counts anchors: noema_record_anchor_total{kind,result}.
type Metrics interface {
	Anchor(kind, result string)
}

// Config holds the schedule and the retry budget. There are no defaults: the values are Founder data (AGENT-16) and every field is required.
type Config struct {
	Interval       time.Duration
	Attempts       int
	AttemptTimeout time.Duration
	Backoff        time.Duration
	MaxBackoff     time.Duration
}

// Validate refuses a configuration with any field unset or a maximum backoff below the first.
func (c Config) Validate() error {
	switch {
	case c.Interval <= 0, c.AttemptTimeout <= 0, c.Backoff <= 0, c.MaxBackoff <= 0:
		return errors.New(errPrefix + "the interval, attempt timeout and backoffs must all be set and positive")
	case c.Attempts < 1:
		return errors.New(errPrefix + "at least one attempt is needed")
	case c.MaxBackoff < c.Backoff:
		return errors.New(errPrefix + "the maximum backoff is below the first backoff")
	}
	return nil
}

// Published is one stored anchor.
type Published struct {
	Document  Document
	Key       string
	VersionID string
}

// Publisher writes anchors.
type Publisher struct {
	Heads   Heads
	Store   Putter
	Clock   clock.Clock
	Alerts  Alerts
	Metrics Metrics
	Config  Config
	// Wait sleeps for d or until ctx ends. It is injected so a test needs no real wait.
	Wait func(ctx context.Context, d time.Duration) error
}

func (p *Publisher) ready(ctx context.Context) error {
	if _, ok := ctx.Deadline(); !ok {
		return errors.New(errPrefix + "the context needs a deadline")
	}
	if p == nil || p.Heads == nil || p.Store == nil || p.Clock == nil || p.Alerts == nil || p.Metrics == nil || p.Wait == nil {
		return errors.New(errPrefix + "the publisher needs its heads, store, clock, alerts, metrics and wait")
	}
	return p.Config.Validate()
}

// Publish anchors the tenant's current head. It returns the anchor only when the store answered with a version ID; every other result is an error,
// and a failure to store it is ErrMissed after the alert and the metric (SEC-14 A6).
func (p *Publisher) Publish(ctx context.Context, tenantID string, kind Kind, runID string) (Published, error) {
	if err := p.ready(ctx); err != nil {
		return Published{}, err
	}
	if !chain.ValidTenantID(tenantID) {
		return Published{}, errors.New(errPrefix + "the tenant ID is not valid")
	}
	if err := checkKind(kind, runID); err != nil {
		return Published{}, fmt.Errorf("%s%w", errPrefix, err)
	}
	head, ok, err := p.Heads.Head(ctx, tenantID)
	if err != nil {
		return Published{}, p.missed(ctx, Missed{TenantID: tenantID, Kind: kind}, fmt.Errorf("read the head: %w", err))
	}
	if !ok {
		return Published{}, ErrNoHead
	}
	doc := Document{Version: DocumentVersion, TenantID: tenantID, Seq: head.Seq, HeadHash: head.Hash, Kind: kind, RunID: runID, AnchoredAt: stamp(p.Clock.Now())}
	body, err := doc.Canonical()
	if err != nil {
		return Published{}, p.missed(ctx, Missed{TenantID: tenantID, Seq: head.Seq, Kind: kind}, err)
	}
	var last error
	tried := 0
	for attempt := 1; attempt <= p.Config.Attempts; attempt++ {
		tried++
		rc, err := p.put(ctx, doc.Key(), body)
		if err == nil {
			p.Metrics.Anchor(string(kind), resultAnchored)
			return Published{Document: doc, Key: doc.Key(), VersionID: rc.VersionID}, nil
		}
		last = err
		if attempt == p.Config.Attempts {
			break
		}
		if werr := p.Wait(ctx, p.backoff(attempt)); werr != nil {
			last = errors.Join(last, werr)
			break
		}
	}
	return Published{}, p.missed(ctx, Missed{TenantID: tenantID, Seq: head.Seq, Kind: kind, Attempts: tried}, last)
}

// put is one bounded attempt. A store that answers without a version ID has not given an address to verify against, so it has not anchored.
func (p *Publisher) put(ctx context.Context, key string, body []byte) (Receipt, error) {
	actx, cancel := context.WithTimeout(ctx, p.Config.AttemptTimeout)
	defer cancel()
	rc, err := p.Store.Put(actx, key, body)
	if err != nil {
		return Receipt{}, err
	}
	if rc.VersionID == "" {
		return Receipt{}, errors.New("the store gave no version ID")
	}
	return rc, nil
}

// backoff is Backoff doubled for each earlier attempt, capped at MaxBackoff.
func (p *Publisher) backoff(attempt int) time.Duration {
	d := p.Config.Backoff
	for i := 1; i < attempt && d < p.Config.MaxBackoff; i++ {
		d *= 2
	}
	return min(d, p.Config.MaxBackoff)
}

// missed counts the missed anchor, raises the alert on a context that outlives a cancelled run, and returns ErrMissed joined with the cause and the alert's own failure.
func (p *Publisher) missed(ctx context.Context, m Missed, cause error) error {
	p.Metrics.Anchor(string(m.Kind), resultMissed)
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), p.Config.AttemptTimeout)
	defer cancel()
	err := fmt.Errorf("%w: %s anchor for %q at sequence %d: %w", ErrMissed, m.Kind, m.TenantID, m.Seq, cause)
	if aerr := p.Alerts.AnchorMissed(actx, m); aerr != nil {
		err = errors.Join(err, fmt.Errorf("%sraise the missed-anchor alert: %w", errPrefix, aerr))
	}
	return err
}

// Tick anchors every tenant's head once, as SCHEDULED. A missed tenant does not stop the others; the errors are joined. A tenant list that cannot be
// read is a missed anchor for all tenants (the alert carries no tenant).
func (p *Publisher) Tick(ctx context.Context) ([]Published, error) {
	if err := p.ready(ctx); err != nil {
		return nil, err
	}
	tenants, err := p.Heads.Tenants(ctx)
	if err != nil {
		return nil, p.missed(ctx, Missed{Kind: KindScheduled}, fmt.Errorf("list the tenants: %w", err))
	}
	var out []Published
	var errs []error
	for _, id := range tenants {
		got, err := p.Publish(ctx, id, KindScheduled, "")
		switch {
		case err == nil:
			out = append(out, got)
		case errors.Is(err, ErrNoHead):
		default:
			errs = append(errs, err)
		}
	}
	return out, errors.Join(errs...)
}

// Boundary anchors every tenant's head once as RUN_BOUNDARY with the run's ID (REQ-AUD-007: "at every benchmark-run boundary"), the way Tick anchors as SCHEDULED: a tenant that never
// wrote is skipped, a tenant whose anchor is missed is alerted and counted, never reported as anchored, and does not stop the others (the errors are joined), and a tenant list that cannot be
// read is a missed anchor for all tenants. The run ID is checked before any head is read or anything is stored. A caller anchors the start and the end of a run with two IDs (one object
// is written once per tenant, sequence, kind and run ID; the store is write-once).
func (p *Publisher) Boundary(ctx context.Context, runID string) ([]Published, error) {
	if err := p.ready(ctx); err != nil {
		return nil, err
	}
	if err := checkKind(KindRunBoundary, runID); err != nil {
		return nil, fmt.Errorf("%s%w", errPrefix, err)
	}
	tenants, err := p.Heads.Tenants(ctx)
	if err != nil {
		return nil, p.missed(ctx, Missed{Kind: KindRunBoundary}, fmt.Errorf("list the tenants: %w", err))
	}
	var out []Published
	var errs []error
	for _, id := range tenants {
		got, err := p.Publish(ctx, id, KindRunBoundary, runID)
		switch {
		case err == nil:
			out = append(out, got)
		case errors.Is(err, ErrNoHead):
		default:
			errs = append(errs, err)
		}
	}
	return out, errors.Join(errs...)
}

// Run ticks every Config.Interval until ctx ends. A configuration that cannot run is refused before the first tick, so a zero or negative interval can never spin. A tick that misses a
// tenant's anchor has raised its alert; the loop carries on and tries again at the next tick, and the missed anchors are returned joined with the reason the run ended, never discarded.
// A tick that cannot run at all (the publisher is not ready) is not a missed anchor: Run ends with that error rather than waiting and failing again, silently, at every tick.
// Each tick has its own deadline, TickTimeout; the run's context supplies only the end.
func (p *Publisher) Run(ctx context.Context) error {
	if p == nil {
		return errors.New(errPrefix + "the publisher is nil")
	}
	if err := p.Config.Validate(); err != nil {
		return err
	}
	var last error // the latest tick that missed; only it and the count are kept, so a long run holds no list that grows
	var ticks int
	for {
		tctx, cancel := context.WithTimeout(ctx, p.tickTimeout())
		_, err := p.Tick(tctx)
		cancel()
		switch {
		case err == nil:
		case errors.Is(err, ErrMissed):
			last, ticks = err, ticks+1
		default:
			return runEnd(ticks, last, err)
		}
		if werr := p.Wait(ctx, p.Config.Interval); werr != nil {
			return runEnd(ticks, last, werr)
		}
	}
}

// runEnd is the error a run ends with: the reason it ended, and, when ticks missed, how many and the latest one (still ErrMissed).
func runEnd(ticks int, last, reason error) error {
	if last == nil {
		return reason
	}
	return errors.Join(reason, fmt.Errorf("%d tick(s) missed an anchor during the run, the latest: %w", ticks, last))
}

// tickTimeout bounds one tick: every attempt of every tenant is already bounded by AttemptTimeout, so a tick is bounded by the interval.
func (p *Publisher) tickTimeout() time.Duration { return p.Config.Interval }

// Sleep is a Wait that uses a timer and ends with ctx.
func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// ErrNoHead is returned for a tenant that has never written: there is nothing to anchor, and that is not a missed anchor.
var ErrNoHead = errors.New("anchor: the tenant has no chain head")
