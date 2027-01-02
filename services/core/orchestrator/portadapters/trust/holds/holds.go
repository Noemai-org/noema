// Package holds writes and reads the holds of a tenant in the Record (TRU-14; R16, R20 of 2 Jan 2027, OD-P-428; REQ-TRU-010, REQ-STM-001, REQ-AUD-001; INV-03, INV-11, INV-21, INV-30; EC-E16).
//
// A hold is an ACTION_HELD event written by Trust before anything else happens, and it is the only state of a hold: an open hold is an ACTION_HELD with no HOLD_RELEASED, HOLD_REFUSED or
// HOLD_EXPIRED that names it (R20). Admit takes the ceilings of trust/hold over counts that are read from the Record, under a lock on the tenant, so that simultaneous asks never exceed one.
// ExpireDue writes HOLD_EXPIRED for a hold that has outlived its age. List is the operator's page of open holds, with a cursor. The ceilings and the page size are configuration with no default
// in code (AGENT-16, AGENT-28). This package is the only source of hold state: no table, cache or second status is kept.
package holds

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/hold"
)

const (
	emitter        = "core-trust"
	schemaVersion  = "8.0"
	recordEventKey = "record_event_pkey"
	uniqueViolated = "23505"
	callTimeout    = 15 * time.Second
)

// ErrConfig is returned for a missing collaborator, or a ceiling or page size that is not set: a missing value is never replaced by a default.
var ErrConfig = errors.New("holds: the store is not configured")

// ErrRequest is returned for a request that names no tenant, principal, proposal or a reason outside hold-reason.v1.
var ErrRequest = errors.New("holds: the request is not valid")

// ErrCursor is returned for a cursor that is not one this store gave.
var ErrCursor = errors.New("holds: the cursor is not valid")

// CeilingFullError is returned when a ceiling is full: the hold is not taken and nothing is written (hold.ReasonCeilingFull).
type CeilingFullError struct {
	Reason string
	Scope  hold.Scope
}

func (e *CeilingFullError) Error() string {
	return fmt.Sprintf("holds: the %s ceiling is full (%s)", e.Scope, e.Reason)
}

// Beginner opens the transaction of the Trust login.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Config is what a Store needs. Every field is required.
type Config struct {
	TenantID string // the tenant the logins are bound to
	Begin    Beginner
	Reader   chain.Queryer // the record_read login of the tenant
	Appender *chain.Appender
	Clock    clock.Clock
	Limits   hold.Limits
	PageSize int
	// Events is the cap on the events one open hold carries and on the events all of a tenant's open holds carry (R35; Founder values of 2 Jan 2027). It has no default: New refuses a store
	// without both.
	Events hold.EventLimits
}

// Store is the holds of one tenant's Record.
type Store struct{ c Config }

// New checks the configuration.
func New(c Config) (*Store, error) {
	if !tenantRe.MatchString(c.TenantID) || c.Begin == nil || c.Reader == nil || c.Appender == nil || c.Clock == nil || c.Limits.Validate() != nil || c.Events.Validate() != nil || c.PageSize <= 0 {
		return nil, ErrConfig
	}
	return &Store{c: c}, nil
}

// Request asks for one hold.
type Request struct {
	TenantID      string
	CorrelationID string
	PrincipalID   string // usr_..., the principal of the authenticated session
	ProposalID    string // prp_...
	Reason        string // a word of hold-reason.v1
}

// Held is a hold that is in the Record.
type Held struct {
	EventID    string
	ProposalID string
	ExpiresAt  time.Time
	Already    bool // the proposal was held before: this is that hold
}

var (
	userRe     = regexp.MustCompile(`^usr_[0-9A-Za-z]{2,32}$`)
	proposalRe = regexp.MustCompile(`^prp_[0-9A-Za-z]{2,32}$`)
	tenantRe   = regexp.MustCompile(`^ten_[0-9A-Za-z_]{1,32}$`)
	corrRe     = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
)

// reasons is the list of hold-reason.v1.json; a test holds it to the contract.
var reasons = map[string]bool{
	"WAITING_FOR_EXTERNAL_CONDITION": true, "AWAITING_CLARIFICATION": true, "AWAITING_AUTHENTICATED_CONFIRMATION": true, "STATE_CONFLICT": true, "EXECUTION_OUTCOME_UNKNOWN": true,
	"DEPENDENCY_UNAVAILABLE": true, "EVIDENCE_PROVENANCE_UNRESOLVED": true, "AWAITING_AUTHORITY": true, "AWAITING_HUMAN_OWNERSHIP": true, "OPERATOR_STOP": true,
}

// Reasons are the words of hold-reason.v1 the store accepts.
func Reasons() []string {
	out := make([]string, 0, len(reasons))
	for r := range reasons {
		out = append(out, r)
	}
	return out
}

func actorOf(principal string) string { return "end_user:" + principal }

// idSource gives one fixed event ID, so that a second write of the same event is refused by the Record's key and not stored twice.
type idSource string

func (i idSource) ID(string) (string, error) { return string(i), nil }

func eventIDFor(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return "recev_h" + hex.EncodeToString(h.Sum(nil))[:24]
}

// Admit takes one hold: under a lock on the tenant it reads the counts from the Record, asks trust/hold whether one more fits, and writes ACTION_HELD in the same transaction. If the append fails
// nothing is held (EC-E16). A proposal that is held already is that hold, and nothing more is written (O4).
func (s *Store) Admit(ctx context.Context, r Request) (Held, error) {
	if r.TenantID != s.c.TenantID || !corrRe.MatchString(r.CorrelationID) || !userRe.MatchString(r.PrincipalID) || !proposalRe.MatchString(r.ProposalID) || !reasons[r.Reason] {
		return Held{}, ErrRequest
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	tx, err := s.c.Begin.Begin(ctx)
	if err != nil {
		return Held{}, fmt.Errorf("holds: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "holds:"+r.TenantID); err != nil {
		return Held{}, fmt.Errorf("holds: lock the tenant: %w", err)
	}
	now := s.c.Clock.Now().UTC()
	id := eventIDFor(r.TenantID, r.ProposalID)
	if held, ok, err := s.find(ctx, id); err != nil {
		return Held{}, err
	} else if ok {
		held.Already = true
		return held, nil
	}
	counts, err := s.counts(ctx, r.PrincipalID)
	if err != nil {
		return Held{}, err
	}
	if d := hold.Admit(s.c.Limits, counts); !d.Admitted {
		return Held{}, &CeilingFullError{Reason: d.Reason, Scope: d.Scope}
	}
	if err := s.CheckEvent(ctx, r.ProposalID, "ACTION_HELD"); err != nil { // R35: ACTION_HELD is the first event of the hold and counts toward both caps
		return Held{}, err
	}
	expires := now.Add(s.c.Limits.MaxAge)
	one := &chain.Appender{Clock: s.c.Appender.Clock, IDs: idSource(id), Signers: s.c.Appender.Signers, Observe: s.c.Appender.Observe}
	_, err = one.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: actorOf(r.PrincipalID), EventType: "ACTION_HELD", SchemaVersion: schemaVersion,
		ObjectRef: r.ProposalID, Payload: map[string]any{"proposal_id": r.ProposalID, "hold_reason": r.Reason, "expires_at": expires.Format(time.RFC3339Nano)}})
	if err != nil {
		return Held{}, fmt.Errorf("holds: append ACTION_HELD: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Held{}, fmt.Errorf("holds: commit: %w", err)
	}
	return Held{EventID: id, ProposalID: r.ProposalID, ExpiresAt: expires}, nil
}

// find reads an ACTION_HELD by its event ID from the Record (the open ones and the closed alike: a proposal is held once).
func (s *Store) find(ctx context.Context, eventID string) (Held, bool, error) {
	rows, err := s.c.Reader.Query(ctx, `SELECT event_id, object_ref, payload::text FROM record_read_chain_t() WHERE event_id = $1 AND event_type = 'ACTION_HELD'`, eventID)
	if err != nil {
		return Held{}, false, fmt.Errorf("holds: read the hold: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return Held{}, false, rows.Err()
	}
	var id, ref, payload string
	if err := rows.Scan(&id, &ref, &payload); err != nil {
		return Held{}, false, fmt.Errorf("holds: read the hold: %w", err)
	}
	var p struct {
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return Held{}, false, fmt.Errorf("holds: the stored hold is unreadable: %w", err)
	}
	return Held{EventID: id, ProposalID: ref, ExpiresAt: p.ExpiresAt}, true, nil
}

// counts reads the open holds of the tenant and of the principal from the Record.
func (s *Store) counts(ctx context.Context, principal string) (hold.Counts, error) {
	rows, err := s.c.Reader.Query(ctx, `SELECT open_all, open_actor FROM record_count_open_holds_t($1)`, actorOf(principal))
	if err != nil {
		return hold.Counts{}, fmt.Errorf("holds: count the open holds: %w", err)
	}
	defer rows.Close()
	var c hold.Counts
	if !rows.Next() {
		return hold.Counts{}, fmt.Errorf("holds: the count of open holds returned no row: %w", rows.Err())
	}
	var all, mine int64
	if err := rows.Scan(&all, &mine); err != nil {
		return hold.Counts{}, fmt.Errorf("holds: count the open holds: %w", err)
	}
	c.Tenant, c.Principal = int(all), int(mine)
	return c, nil
}

// Open is one open hold as the operator's list shows it. It names a proposal and a reason word; it carries no account detail and no operator text.
type Open struct {
	Seq         int64
	EventID     string
	Correlation string
	ProposalID  string
	PrincipalID string
	Reason      string
	HeldAt      time.Time
	ExpiresAt   time.Time
}

// Page is one page of open holds. Next is the cursor of the page after it, when More is true.
type Page struct {
	Items []Open
	More  bool
	Next  int64
}

// List is one page of the open holds of the tenant after the cursor (zero for the first page), in the order they were held. The page is at most the configured size.
func (s *Store) List(ctx context.Context, cursor int64) (Page, error) {
	if cursor < 0 {
		return Page{}, ErrCursor
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	opens, err := s.page(ctx, cursor, s.c.PageSize+1)
	if err != nil {
		return Page{}, err
	}
	p := Page{}
	if len(opens) > s.c.PageSize {
		p.More = true
		opens = opens[:s.c.PageSize]
	}
	p.Items = opens
	if len(opens) > 0 {
		p.Next = opens[len(opens)-1].Seq
	}
	return p, nil
}

func (s *Store) page(ctx context.Context, after int64, limit int) ([]Open, error) {
	rows, err := s.c.Reader.Query(ctx, `SELECT seq, event_id, actor, object_ref, correlation_id, body, payload FROM record_read_open_holds_t($1, $2)`, after, limit)
	if err != nil {
		return nil, fmt.Errorf("holds: list the open holds: %w", err)
	}
	defer rows.Close()
	var out []Open
	for rows.Next() {
		var o Open
		var actor, body, payload string
		if err := rows.Scan(&o.Seq, &o.EventID, &actor, &o.ProposalID, &o.Correlation, &body, &payload); err != nil {
			return nil, fmt.Errorf("holds: list the open holds: %w", err)
		}
		var b struct {
			At time.Time `json:"at"`
		}
		var p struct {
			Reason    string    `json:"hold_reason"`
			ExpiresAt time.Time `json:"expires_at"`
		}
		if err := json.Unmarshal([]byte(body), &b); err != nil {
			return nil, fmt.Errorf("holds: the stored hold is unreadable: %w", err)
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return nil, fmt.Errorf("holds: the stored hold is unreadable: %w", err)
		}
		o.PrincipalID = actor[len("end_user:"):]
		o.HeldAt, o.Reason, o.ExpiresAt = b.At, p.Reason, p.ExpiresAt
		out = append(out, o)
	}
	return out, rows.Err()
}

// ExpireDue writes HOLD_EXPIRED for every open hold that has reached its age or its own expiry, and returns how many it closed. A hold is closed once: the event's ID comes from the hold it
// names, so a second sweep, or a second process, finds the Record's key refused and writes nothing.
func (s *Store) ExpireDue(ctx context.Context) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*callTimeout)
	defer cancel()
	now := s.c.Clock.Now().UTC()
	closed, cursor := 0, int64(0)
	for {
		opens, err := s.page(ctx, cursor, s.c.PageSize)
		if err != nil {
			return closed, err
		}
		for _, o := range opens {
			if !hold.Expired(s.c.Limits, o.HeldAt, now) && now.Before(o.ExpiresAt) {
				continue
			}
			wrote, err := s.expire(ctx, o)
			if err != nil {
				return closed, err
			}
			if wrote {
				closed++
			}
		}
		if len(opens) < s.c.PageSize {
			return closed, nil
		}
		cursor = opens[len(opens)-1].Seq
	}
}

func (s *Store) expire(ctx context.Context, o Open) (bool, error) {
	tx, err := s.c.Begin.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("holds: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	one := &chain.Appender{Clock: s.c.Appender.Clock, IDs: idSource(eventIDFor("expired", o.EventID)), Signers: s.c.Appender.Signers, Observe: s.c.Appender.Observe}
	_, err = one.Append(ctx, tx, chain.Event{CorrelationID: o.Correlation, TenantID: s.c.TenantID, WrittenBy: emitter, Actor: emitter, EventType: "HOLD_EXPIRED", SchemaVersion: schemaVersion, ObjectRef: o.ProposalID,
		Payload: map[string]any{"proposal_id": o.ProposalID, "held_event_id": o.EventID}})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == uniqueViolated && pg.ConstraintName == recordEventKey {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("holds: append HOLD_EXPIRED: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("holds: commit: %w", err)
	}
	return true, nil
}

// EventCapFullError is returned when a hold already carries the most events the deployment allows and the event does not close it: nothing is written.
type EventCapFullError struct {
	Reason string
	Scope  hold.Scope // ScopePrincipal stands for the one hold's own cap; ScopeTenant for the cap of the tenant's open holds
}

func (e *EventCapFullError) Error() string {
	return "holds: the " + string(e.Scope) + " event cap is full (" + e.Reason + ")"
}

// CheckEvent says whether one more event of eventType may be written on the hold of proposalID. An event that closes the hold (HOLD_RELEASED, HOLD_REFUSED, HOLD_EXPIRED) is always admitted, so a
// hold at its cap can be closed; any other event is refused at the cap with *EventCapFullError, and The count is read from the Record: every event whose
// object is the proposal.
func (s *Store) CheckEvent(ctx context.Context, proposalID, eventType string) error {
	if !proposalRe.MatchString(proposalID) {
		return ErrRequest
	}
	if hold.Terminal(eventType) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	onHold, onTenant, err := s.eventCounts(ctx, proposalID)
	if err != nil {
		return err
	}
	if d := hold.AdmitEventOf(s.c.Events, int(onHold), int(onTenant), eventType); !d.Admitted {
		scope := hold.ScopeTenant
		if onHold >= int64(s.c.Events.MaxEventsPerHold) {
			scope = hold.ScopePrincipal
		}
		return &EventCapFullError{Reason: d.Reason, Scope: scope}
	}
	return nil
}

// eventCounts reads, from the Record, the events on one proposal and the events on all the open holds of the tenant.
func (s *Store) eventCounts(ctx context.Context, proposalID string) (onHold, onOpenHolds int64, err error) {
	rows, err := s.c.Reader.Query(ctx, `SELECT on_hold, on_open_holds FROM record_count_hold_events_t($1)`, proposalID)
	if err != nil {
		return 0, 0, fmt.Errorf("holds: count the events of the hold: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return 0, 0, fmt.Errorf("holds: the count of events returned no row: %w", rows.Err())
	}
	if err := rows.Scan(&onHold, &onOpenHolds); err != nil {
		return 0, 0, fmt.Errorf("holds: count the events of the hold: %w", err)
	}
	return onHold, onOpenHolds, nil
}
