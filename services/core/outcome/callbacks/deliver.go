package callbacks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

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

// ErrBudgetSpent: every attempt of the retry budget failed. The delivery stops; the Record event stands and a later offer of the same fact may try again.
var ErrBudgetSpent = errors.New("callbacks: the retry budget is spent")

// ErrRefused: the receiver refused the event in a way a retry cannot change (a 4xx other than 429).
var ErrRefused = errors.New("callbacks: the receiver refused the event")

// Fact is a Record event the tenant's callback reports. It carries ids, one hold reason word and a time, and no free text, so nothing an operator typed can reach a body
// (AGENT-09, AGENT-13). The ids come from the Record event itself.
type Fact struct {
	RecordEventID string
	Kind          Kind
	ProposalID    string
	CorrelationID string
	HoldReason    string // one word of hold-reason.v1; only for KindHeld
	At            time.Time
}

// Config holds the Founder's values. There is no default for either: New refuses a value that is not positive (AGENT-16).
type Config struct {
	RetryBudget int           // attempts per delivery, the first one included
	Timeout     time.Duration // the bound of one attempt
}

// Recorder answers whether a Record event exists. The deliverer reads the Record; it writes no hold state and keeps no second source of truth (INV-30).
type Recorder interface {
	Recorded(ctx context.Context, recordEventID string) (bool, error)
}

// Signer signs the canonical bytes of an event without its sig member. The key handling of the callback signature is decided outside this package.
type Signer interface {
	Sign(ctx context.Context, canonical []byte) (keyID, value string, err error)
}

// Poster sends the bytes to the tenant's registered callback address. The address is fixed inside it, and it opens connections only through platform/egress.
type Poster interface {
	Post(ctx context.Context, body []byte) (status int, err error)
}

// Sent remembers which events the receiver accepted, so an event offered again is not sent again.
type Sent interface {
	WasSent(ctx context.Context, eventID string) (bool, error)
	MarkSent(ctx context.Context, eventID string) error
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
	cfg    Config
	rec    Recorder
	signer Signer
	post   Poster
	sent   Sent
}

// New builds a Deliverer. It refuses a budget or a timeout that is not positive and any missing port.
func New(cfg Config, r Recorder, s Signer, p Poster, l Sent) (*Deliverer, error) {
	if cfg.RetryBudget <= 0 || cfg.Timeout <= 0 {
		return nil, errors.New("callbacks: the retry budget and the timeout are config fields with no default; both must be positive")
	}
	if r == nil || s == nil || p == nil || l == nil {
		return nil, errors.New("callbacks: a port is missing")
	}
	return &Deliverer{cfg: cfg, rec: r, signer: s, post: p, sent: l}, nil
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
	keyID, val, err := d.signer.Sign(ctx, canon)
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

// Deliver reports f to the tenant's callback. The Record event must exist first (INV-30); an event already accepted is not sent again; every attempt sends the same
// bytes; an attempt that times out, fails on the network or meets a 5xx or 429 is tried again until the budget is spent.
func (d *Deliverer) Deliver(ctx context.Context, f Fact) (Result, error) {
	ok, err := d.rec.Recorded(ctx, f.RecordEventID)
	if err != nil {
		return Result{}, fmt.Errorf("callbacks: read the Record: %w", err)
	}
	if !ok {
		return Result{}, ErrNotRecorded
	}
	res := Result{EventID: EventID(f.RecordEventID)}
	done, err := d.sent.WasSent(ctx, res.EventID)
	if err != nil {
		return res, fmt.Errorf("callbacks: read the sent: %w", err)
	}
	if done {
		res.AlreadyDelivered = true
		return res, nil
	}
	_, body, err := d.build(ctx, f)
	if err != nil {
		return res, err
	}
	for res.Attempts < d.cfg.RetryBudget {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		res.Attempts++
		actx, cancel := context.WithTimeout(ctx, d.cfg.Timeout)
		status, perr := d.post.Post(actx, body)
		cancel()
		switch {
		case perr == nil && status >= http.StatusOK && status < http.StatusMultipleChoices:
			if err := d.sent.MarkSent(ctx, res.EventID); err != nil {
				return res, fmt.Errorf("callbacks: mark delivered: %w", err)
			}
			res.Delivered = true
			return res, nil
		case perr == nil && status >= http.StatusBadRequest && status < http.StatusInternalServerError && status != http.StatusTooManyRequests:
			return res, fmt.Errorf("%w: status %d", ErrRefused, status)
		}
	}
	return res, ErrBudgetSpent
}
