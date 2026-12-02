package anchor

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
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

// Validate refuses a configuration with any field unset.
func (c Config) Validate() error { return errNotBuilt }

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

// Publish anchors the tenant's current head.
func (p *Publisher) Publish(ctx context.Context, tenantID string, kind Kind, runID string) (Published, error) {
	return Published{}, errNotBuilt
}

// Tick anchors every tenant's head once, as SCHEDULED. A missed tenant does not stop the others; the errors are joined.
func (p *Publisher) Tick(ctx context.Context) ([]Published, error) { return nil, errNotBuilt }

// Run ticks every Config.Interval until ctx ends.
func (p *Publisher) Run(ctx context.Context) error { return errNotBuilt }

// Sleep is a Wait that uses a timer.
func Sleep(ctx context.Context, d time.Duration) error { return errNotBuilt }

// ErrNoHead is returned for a tenant that has never written: there is nothing to anchor, and that is not a missed anchor.
var ErrNoHead = errors.New("anchor: the tenant has no chain head")
