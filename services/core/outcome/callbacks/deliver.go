package callbacks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/egress"
)

// SigLabel is the domain label of the callback signature (R37): Outcome signs under its own key, outcome.ed25519.N, and under this label, so a signature over a callback can never be
// replayed as a verdict, a receipt or a Record event. A Signer refuses any other label.
const SigLabel = "noema/outcome-updated/v2"

// Kind is what a callback reports about a held or handed-off action: the event type of outcome-updated.v2.
type Kind string

const (
	KindHeld      Kind = "action.held"
	KindReleased  Kind = "action.hold_released"
	KindRefused   Kind = "action.hold_refused"
	KindExpired   Kind = "action.hold_expired"
	KindHandedOff Kind = "action.handed_off"
)

// ErrNotRecorded: the Record event the notification reports is not in the Record yet. Nothing is sent (INV-30; REQ-VER-005).
var ErrNotRecorded = errors.New("callbacks: the Record event is not recorded; nothing is sent")

// ErrRecordMismatch: the Record event exists but is not of the kind, tenant, proposal and correlation the fact names. Nothing is sent (SR2, 2 Jan 2027).
var ErrRecordMismatch = errors.New("callbacks: the Record event is not the one the fact describes; nothing is sent")

// ErrEndpointUnhealthy: the tenant's callback address answered 401 or 404 and is marked unhealthy; nothing more is posted to it until it is cleared (R27).
var ErrEndpointUnhealthy = errors.New("callbacks: the tenant's callback endpoint is marked unhealthy")

// ErrBudgetSpent: every attempt of the schedule failed. The delivery stops; the Record event stands and a later offer of the same fact may try again.
var ErrBudgetSpent = errors.New("callbacks: the retry budget is spent")

// ErrRefused: the receiver refused the event in a way a retry cannot change (a 4xx other than 429).
var ErrRefused = errors.New("callbacks: the receiver refused the event")

// Fact is a Record event the tenant's callback reports. It carries ids, one hold reason word and a time, and no free text, so nothing an operator typed can reach a body
// (AGENT-09, AGENT-13). The ids come from the Record event itself.
type Fact struct {
	RecordEventID string
	TenantID      string // carried to the ports only; a callback body never names the tenant
	Kind          Kind
	ProposalID    string
	CorrelationID string
	HoldReason    string // one word of hold-reason.v1; only for KindHeld
	At            time.Time
}

// Config holds the Founder's values (R27 of 2 Jan 2027). There is no default for any of them: New refuses a value that is not positive (AGENT-16). The deployment's configuration
// carries the values; this package and its tests carry none.
type Config struct {
	Attempts          int           // attempts per delivery, the first one included
	FirstDelay        time.Duration // the window before the second attempt; each window after it doubles
	DelayCap          time.Duration // the largest window; full jitter draws the wait from [0, window]
	Timeout           time.Duration // the bound of one attempt
	TenantConcurrency int           // at most this many posts at once for one tenant
}

// RecordedEvent is what the Record holds of the event a notification reports: the kind it maps to and the ids the notification must repeat.
type RecordedEvent struct {
	Kind          Kind
	TenantID      string
	ProposalID    string
	CorrelationID string
}

// Recorder reads a Record event. The deliverer reads the Record; it writes no hold state and keeps no second source of truth (INV-30).
type Recorder interface {
	Event(ctx context.Context, recordEventID string) (RecordedEvent, bool, error)
}

// Signer signs the canonical bytes of an event without its sig member under Outcome's own key (R37). It is handed SigLabel and refuses any other label.
type Signer interface {
	Sign(ctx context.Context, label string, canonical []byte) (keyID, value string, err error)
}

// Poster sends the bytes to the tenant's registered callback address. The address comes from the tenant id alone, and connections open only through platform/egress.
// It never follows a redirect: a 3xx is returned as a status.
type Poster interface {
	Post(ctx context.Context, tenantID string, body []byte) (status int, err error)
}

// Sent remembers which events the receiver accepted, so an event offered again is not sent again.
type Sent interface {
	WasSent(ctx context.Context, eventID string) (bool, error)
	MarkSent(ctx context.Context, eventID string) error
}

// Health remembers that a tenant's endpoint answered 401 or 404, so the deliverer does not hammer it.
type Health interface {
	Unhealthy(ctx context.Context, tenantID string) (bool, error)
	MarkUnhealthy(ctx context.Context, tenantID string, status int) error
}

// Jitter draws the wait from the window: full jitter is a value in [0, window]. The deliverer clamps a larger answer to the window.
type Jitter func(window time.Duration) time.Duration

// Ports are the deliverer's collaborators; every one is required.
type Ports struct {
	Record Recorder
	Signer Signer
	Poster Poster
	Sent   Sent
	Health Health
	Clock  clock.Clock
	Jitter Jitter
}

// Result says what a Deliver call did.
type Result struct {
	EventID          string
	Attempts         int
	Delivered        bool
	AlreadyDelivered bool
}

// Deliverer sends the callback events of a held or handed-off action, at least once.
type Deliverer struct {
	cfg Config
	p   Ports
	mu  sync.Mutex
	sem map[string]chan struct{}
}

// New builds a Deliverer. It refuses a schedule with a missing or non-positive value, a delay cap below the first delay, and any missing port.
func New(cfg Config, p Ports) (*Deliverer, error) {
	if cfg.Attempts <= 0 || cfg.FirstDelay <= 0 || cfg.DelayCap <= 0 || cfg.Timeout <= 0 || cfg.TenantConcurrency <= 0 {
		return nil, errors.New("callbacks: the attempts, the first delay, the delay cap, the timeout and the tenant concurrency are config fields with no default; all must be positive")
	}
	if cfg.DelayCap < cfg.FirstDelay {
		return nil, errors.New("callbacks: the delay cap is below the first delay")
	}
	if p.Record == nil || p.Signer == nil || p.Poster == nil || p.Sent == nil || p.Health == nil || p.Clock == nil || p.Jitter == nil {
		return nil, errors.New("callbacks: a port is missing")
	}
	return &Deliverer{cfg: cfg, p: p, sem: map[string]chan struct{}{}}, nil
}

// slot takes one of the tenant's concurrency places, or gives up with the context.
func (d *Deliverer) slot(ctx context.Context, tenant string) (func(), error) {
	d.mu.Lock()
	ch, ok := d.sem[tenant]
	if !ok {
		ch = make(chan struct{}, d.cfg.TenantConcurrency)
		d.sem[tenant] = ch
	}
	d.mu.Unlock()
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// window is the largest wait after the n-th failed attempt (n from 1): the first delay doubled n-1 times, never above the cap.
func (d *Deliverer) window(n int) time.Duration {
	w := d.cfg.FirstDelay
	for i := 1; i < n; i++ {
		if w >= d.cfg.DelayCap-w {
			return d.cfg.DelayCap
		}
		w += w
	}
	if w > d.cfg.DelayCap {
		return d.cfg.DelayCap
	}
	return w
}

// eventIDBytes is how much of the digest an event_id keeps: the length of this string in bytes, whose hex form is the widest body the contract admits (32 alphanumerics). A shape, not a limit.
const eventIDBytes = len("0123456789abcdef")

// EventID is the event_id of the notification of one Record event: derived, so every attempt and every offer of the same fact carries the same one.
func EventID(recordEventID string) string {
	h := sha256.Sum256([]byte("noema:callback:" + recordEventID))
	return "evt_" + hex.EncodeToString(h[:eventIDBytes])
}

var reasonPhrase = map[string]string{
	"WAITING_FOR_EXTERNAL_CONDITION":      "it waits for an external condition",
	"AWAITING_CLARIFICATION":              "it waits for a clarification",
	"AWAITING_AUTHENTICATED_CONFIRMATION": "it waits for a confirmation",
	"STATE_CONFLICT":                      "the state of the target conflicts",
	"EXECUTION_OUTCOME_UNKNOWN":           "the outcome of a sent action is unknown",
	"DEPENDENCY_UNAVAILABLE":              "a dependency is unavailable",
	"EVIDENCE_PROVENANCE_UNRESOLVED":      "the source of the evidence is unresolved",
	"AWAITING_AUTHORITY":                  "it waits for an authority",
	"AWAITING_HUMAN_OWNERSHIP":            "it waits for a person to own it",
	"OPERATOR_STOP":                       "a stop is in force",
}

// Summary is the masked summary of an event, built by template from the kind and the reason word only (REQ-VER-005). It never includes an operator's words.
func Summary(k Kind, reason string) (string, error) {
	switch k {
	case KindHeld:
		p, ok := reasonPhrase[reason]
		if !ok {
			return "", fmt.Errorf("callbacks: %q is not a hold reason", reason)
		}
		return "The action is held: " + p + ".", nil
	case KindReleased:
		return "The hold on the action was released.", nil
	case KindRefused:
		return "The hold on the action ended in a refusal.", nil
	case KindExpired:
		return "The hold on the action ended without a decision.", nil
	case KindHandedOff:
		return "The action was handed to a person.", nil
	}
	return "", fmt.Errorf("callbacks: %q is not a callback kind", k)
}

// build returns the signed canonical body of the notification of f.
func (d *Deliverer) build(ctx context.Context, f Fact) (string, []byte, error) {
	summary, err := Summary(f.Kind, f.HoldReason)
	if err != nil {
		return "", nil, err
	}
	id := EventID(f.RecordEventID)
	m := map[string]any{
		"schema_version": "2.0", "event_id": id, "event_type": string(f.Kind), "correlation_id": f.CorrelationID,
		"proposal_id": f.ProposalID, "summary": summary, "occurred_at": f.At.UTC().Format("2006-01-02T15:04:05Z"),
	}
	if f.Kind == KindHeld {
		m["hold_reason"] = f.HoldReason
	}
	canon, err := crypto.CanonicalJSON(m)
	if err != nil {
		return "", nil, err
	}
	keyID, val, err := d.p.Signer.Sign(ctx, SigLabel, canon)
	if err != nil {
		return "", nil, fmt.Errorf("callbacks: sign: %w", err)
	}
	m["sig"] = map[string]any{"key_id": keyID, "value": val}
	body, err := crypto.CanonicalJSON(m)
	if err != nil {
		return "", nil, err
	}
	var v contracts.OutcomeUpdatedV2
	if err := v.UnmarshalJSON(body); err != nil {
		return "", nil, fmt.Errorf("callbacks: the body is not an outcome-updated.v2: %w", err)
	}
	return id, body, nil
}

// Deliver reports f to the tenant's callback. The Record event must exist first and must be the one f describes (INV-30); an event already accepted is not sent again; an
// endpoint marked unhealthy is not posted to; every attempt sends the same bytes; an attempt that times out, fails on the network or meets a 3xx, 408, 429 or 5xx is tried again
// after a full-jitter wait until the attempts are spent; a 401 or 404 marks the endpoint unhealthy; any other 4xx stops. A failed callback changes no outcome: the deliverer has no
// port that writes one.
func (d *Deliverer) Deliver(ctx context.Context, f Fact) (Result, error) {
	ev, ok, err := d.p.Record.Event(ctx, f.RecordEventID)
	if err != nil {
		return Result{}, fmt.Errorf("callbacks: read the Record: %w", err)
	}
	if !ok {
		return Result{}, ErrNotRecorded
	}
	if ev.Kind != f.Kind || ev.TenantID != f.TenantID || ev.ProposalID != f.ProposalID || ev.CorrelationID != f.CorrelationID {
		return Result{}, ErrRecordMismatch
	}
	res := Result{EventID: EventID(f.RecordEventID)}
	done, err := d.p.Sent.WasSent(ctx, res.EventID)
	if err != nil {
		return res, fmt.Errorf("callbacks: read the sent: %w", err)
	}
	if done {
		res.AlreadyDelivered = true
		return res, nil
	}
	bad, err := d.p.Health.Unhealthy(ctx, f.TenantID)
	if err != nil {
		return res, fmt.Errorf("callbacks: read the endpoint's health: %w", err)
	}
	if bad {
		return res, ErrEndpointUnhealthy
	}
	_, body, err := d.build(ctx, f)
	if err != nil {
		return res, err
	}
	for res.Attempts < d.cfg.Attempts {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		res.Attempts++
		status, perr := d.attempt(ctx, f.TenantID, body)
		switch {
		case errors.Is(perr, egress.ErrEgressDenied):
			return res, perr
		case perr == nil && status >= http.StatusOK && status < http.StatusMultipleChoices:
			if err := d.p.Sent.MarkSent(ctx, res.EventID); err != nil {
				return res, fmt.Errorf("callbacks: mark delivered: %w", err)
			}
			res.Delivered = true
			return res, nil
		case perr == nil && (status == http.StatusUnauthorized || status == http.StatusNotFound):
			if err := d.p.Health.MarkUnhealthy(ctx, f.TenantID, status); err != nil {
				return res, fmt.Errorf("callbacks: mark the endpoint unhealthy: %w", err)
			}
			return res, fmt.Errorf("%w: status %d", ErrEndpointUnhealthy, status)
		case perr == nil && status >= http.StatusBadRequest && status < http.StatusInternalServerError && status != http.StatusTooManyRequests && status != http.StatusRequestTimeout:
			return res, fmt.Errorf("%w: status %d", ErrRefused, status)
		}
		if res.Attempts == d.cfg.Attempts {
			break
		}
		w := d.window(res.Attempts)
		wait := d.p.Jitter(w)
		if wait < 0 {
			wait = 0
		}
		if wait > w {
			wait = w
		}
		select {
		case <-d.p.Clock.After(wait):
		case <-ctx.Done():
			return res, ctx.Err()
		}
	}
	return res, ErrBudgetSpent
}

// attempt posts once, inside the tenant's concurrency cap and the attempt's timeout.
func (d *Deliverer) attempt(ctx context.Context, tenant string, body []byte) (int, error) {
	release, err := d.slot(ctx, tenant)
	if err != nil {
		return 0, err
	}
	defer release()
	actx, cancel := context.WithTimeout(ctx, d.cfg.Timeout)
	defer cancel()
	return d.p.Poster.Post(actx, tenant, body)
}
