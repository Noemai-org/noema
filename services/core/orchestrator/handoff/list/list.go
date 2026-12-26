// Package list reads a tenant's handoffs for the operator console: what each is, whether it waits, how many wait and how old each is (EXE-18; REQ-TRU-010, REQ-UI-003; INV-04, INV-12, AGENT-21; A1875, A2044,
// A2049). It reads the Record and writes nothing: only openstore.Open opens a handoff (A1891).
package list

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Status is what became of a handoff, in the values of the console's handoff list.
type Status string

const (
	WaitingToOpen   Status = "WAITING_TO_BE_OPENED" // nobody opened it yet
	DeliveredOpened Status = "DELIVERED_OPENED"     // an operator opened it
	Delivered       Status = "DELIVERED_VERIFIED"   // the step that hands the matter over was verified by Outcome, and nobody opened the item
	NotConfigured   Status = "NOT_CONFIGURED"       // the tenant had chosen no destination: opening it proves nothing
	NotSentShadow   Status = "NOT_SENT_SHADOW"      // decided in SHADOW: it would have been handed off
	NotOpenable     Status = "NOT_OPENABLE"         // its decision names no mode, OFF, READ or an unknown one: it does not wait and cannot be opened, and nothing more is known
)

const shadow = "SHADOW"

// named are the five modes a decision can name (SoT §39). Any other word is shown as none.
var named = []string{"OFF", "READ", shadow, "ASSISTED", "GOVERNED"}

// ErrPage is a list asked for with no clock, no page size or a cursor that no list gave.
var ErrPage = errors.New("handoff/list: the page is not valid")

// Row is one handoff as the Record holds it. Its codes are the Record's: whoever shows it puts the pack's words in their place. It carries no raw reference, amount, candidate or user text.
type Row struct {
	Ref             string
	InvestigationID string // empty when the matter has none, or more than one
	CreatedAt       time.Time
	Age             time.Duration // since CreatedAt, on the reader's clock; see Age
	Mode            string        // one of the five; empty when the decision named none, or a word that is no mode
	Reason          string        // the first reason code of the decision
	Unresolved      string        // the capability or intent that could not be served
	TargetConfirmed bool          // false: "not confirmed", and TargetMasked and EvidenceRef are empty (A2044)
	TargetMasked    string        // the target's kind and at most its last four characters
	EvidenceRef     string        // the sealed evidence the decision read
	Destination     string        // of the setting the handoff is bound to; empty when the tenant had chosen none
	Label           string        // the tenant's own name for it
	Status          Status
	ChangedAt       time.Time // when Status last changed; zero for NOT_CONFIGURED, NOT_SENT_SHADOW and NOT_OPENABLE, which never do
	OpenedBy        string    // operator:<sub>; empty until an operator opened it
	OpenedAt        time.Time
	Waiting         bool // one of those Waiting counts
}

// Page is one page of handoffs, newest first. Next is the cursor of the page after it; 0 when there is none. AsOf is the instant the ages were read at.
type Page struct {
	Rows []Row
	Next int64
	AsOf time.Time
}

// Reader reads on a tenant's control-plane login: a pool, or a transaction when the list and the count must be of one instant.
type Reader interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Read gives a page of the handoffs of the login's tenant, newest first. The tenant is the login's and never an argument (INV-12). With unopened, the ones an operator opened are left out; before is the Next of an
// earlier page, or 0. The caller gives the page size.
func Read(ctx context.Context, q Reader, clk clock.Clock, unopened bool, before int64, size int) (Page, error) {
	if clk == nil || size < 1 || before < 0 {
		return Page{}, ErrPage
	}
	var from *int64
	if before > 0 {
		from = &before
	}
	rows, err := q.Query(ctx, `SELECT o_seq, o_handoff_ref, COALESCE(o_investigation_id, ''), o_created_at, COALESCE(o_mode, ''), COALESCE(o_reason, ''), COALESCE(o_unresolved, ''), o_target_confirmed,
		COALESCE(o_target_masked, ''), COALESCE(o_evidence_ref, ''), COALESCE(o_destination, ''), COALESCE(o_label, ''), COALESCE(o_opened_by, ''), o_opened_at, o_verified_at, o_waiting
		FROM handoff_list_t($1, $2, $3)`, unopened, from, size+1)
	if err != nil {
		return Page{}, fmt.Errorf("handoff/list: read the handoffs: %w", err)
	}
	p := Page{AsOf: clk.Now().UTC()}
	seqs := []int64{}
	p.Rows, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (h Row, err error) {
		var seq int64
		var opened, verified *time.Time
		err = r.Scan(&seq, &h.Ref, &h.InvestigationID, &h.CreatedAt, &h.Mode, &h.Reason, &h.Unresolved, &h.TargetConfirmed, &h.TargetMasked, &h.EvidenceRef, &h.Destination, &h.Label, &h.OpenedBy, &opened, &verified, &h.Waiting)
		h.CreatedAt, h.OpenedAt = h.CreatedAt.UTC(), utc(opened)
		if !slices.Contains(named, h.Mode) {
			h.Mode = ""
		}
		h.Age = Age(p.AsOf, h.CreatedAt)
		h.Status, h.ChangedAt = h.status(utc(verified))
		seqs = append(seqs, seq)
		return h, err
	})
	if err != nil {
		return Page{}, fmt.Errorf("handoff/list: read the handoffs: %w", err)
	}
	if len(p.Rows) > size { // the row beyond the page only says that there is another page
		p.Rows, p.Next = p.Rows[:size], seqs[size-1]
	}
	return p, nil
}

// Waiting is how many handoffs of the login's tenant wait to be opened (A2049): only those decided in ASSISTED or GOVERNED, not the opened ones, nor those whose step Outcome verified. It is a number and no judgement: no limit is
// attached to it.
func Waiting(ctx context.Context, q Reader) (int, error) {
	var n int
	if err := q.QueryRow(ctx, `SELECT handoff_waiting_t()`).Scan(&n); err != nil {
		return 0, fmt.Errorf("handoff/list: count the handoffs that wait: %w", err)
	}
	return n, nil
}

// Unopenable is how many handoffs of the login's tenant nobody can open (A2121): All of them, and Raised, the ones decided while the tenant was live, which an operator must be told of. They never wait, so Waiting does
// not count them.
type Unopenable struct{ All, Raised int }

// CountUnopenable reads it, by the same definition of a handoff as Read and Waiting. A row counted here has the status NOT_OPENABLE.
func CountUnopenable(ctx context.Context, q Reader) (u Unopenable, err error) {
	if err := q.QueryRow(ctx, `SELECT o_all, o_raised FROM handoff_not_openable_t()`).Scan(&u.All, &u.Raised); err != nil {
		return Unopenable{}, fmt.Errorf("handoff/list: count the handoffs nobody can open: %w", err)
	}
	return u, nil
}

// Age is how long ago a handoff was made. A clock that jumped back behind it gives 0, never a negative age.
func Age(now, created time.Time) time.Duration {
	return max(now.Sub(created), 0)
}

// status names what is known, the strongest fact first, and never more than the Record proves (AGENT-21).
func (r Row) status(verified time.Time) (Status, time.Time) {
	switch {
	case r.Mode == shadow:
		return NotSentShadow, time.Time{}
	case r.Mode != "ASSISTED" && r.Mode != "GOVERNED":
		return NotOpenable, time.Time{}
	case !r.OpenedAt.IsZero() && r.Destination != "":
		return DeliveredOpened, r.OpenedAt
	case !verified.IsZero():
		return Delivered, verified
	case r.Destination == "":
		return NotConfigured, time.Time{}
	}
	return WaitingToOpen, r.CreatedAt
}

func utc(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.UTC()
}
