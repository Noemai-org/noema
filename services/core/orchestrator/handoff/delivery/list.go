package delivery

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// The statuses a handoff may show beside the four ends (the values of the console's handoff list; A1855, A1875, A1879).
const (
	Sending         Status = "SENDING"              // on its way to its connector: nothing is proven yet
	Delivered       Status = "DELIVERED_VERIFIED"   // Outcome read it back at its destination
	WaitingToOpen   Status = "WAITING_TO_BE_OPENED" // for the console alone, and nobody opened it
	DeliveredOpened Status = "DELIVERED_OPENED"     // for the console alone, and an operator opened it
	NotSentShadow   Status = "NOT_SENT_SHADOW"      // decided in SHADOW: nothing was or will be sent
)

const (
	toConsole = "CONSOLE_ONLY"
	shadow    = "SHADOW"
)

// ErrPage is a list asked for with no page size or with a cursor that no list gave.
var ErrPage = errors.New("handoff/delivery: the page is not valid")

// Row is one handoff as the Record holds it, for the console (REQ-TRU-010, REQ-UI-003). Its codes are the Record's: whoever shows it puts the pack's words in their place. It carries no raw reference, amount,
// user text, connector or channel name; the label is the one the tenant gave the destination.
type Row struct {
	Ref             string
	InvestigationID string // empty when the matter has none, or more than one
	CreatedAt       time.Time
	Mode            string // empty when the decision was about no capability, or is older than the member
	Reason          string // the first reason code of the decision
	Unresolved      string // the capability or intent that could not be served
	TargetMasked    string // the target's kind and at most its last four characters; empty when none was known
	EvidenceRef     string // the sealed evidence the decision read; empty when it read none
	Destination     string // CONSOLE_ONLY or CONNECTOR, of the setting the handoff is bound to; empty when the tenant had chosen none
	Label           string
	Status          Status
	ChangedAt       time.Time // when Status last changed; zero for NOT_CONFIGURED and NOT_SENT_SHADOW, which never do
	OpenedBy        string    // operator:<sub>; empty until an operator opened it
	OpenedAt        time.Time
}

// Page is one page of handoffs, newest first. Next is the cursor of the page after it; 0 when there is none.
type Page struct {
	Rows []Row
	Next int64
}

// List reads a page of the handoffs of the login's tenant, newest first, in q, a transaction or a pool on that tenant's control-plane login. The tenant is the login's and never an argument (INV-12). It writes
// nothing: only openstore.Open opens a handoff (A1891). With unopened, the ones an operator opened are left out; before is the Next of an earlier page, or 0. The caller gives the page size.
func List(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, clk clock.Clock, unopened bool, before int64, size int) (Page, error) {
	const listStub = true // the red commit: nothing is read yet
	if listStub {
		return Page{}, nil
	}
	if clk == nil || size < 1 || before < 0 {
		return Page{}, ErrPage
	}
	var from *int64
	if before > 0 {
		from = &before
	}
	rows, err := q.Query(ctx, `SELECT o_seq, o_handoff_ref, COALESCE(o_investigation_id, ''), o_created_at, COALESCE(o_mode, ''), COALESCE(o_reason, ''), COALESCE(o_unresolved, ''), COALESCE(o_target_masked, ''),
		COALESCE(o_evidence_ref, ''), COALESCE(o_destination, ''), COALESCE(o_label, ''), COALESCE(o_opened_by, ''), o_opened_at, o_verified_at, COALESCE(o_alert, ''), o_alert_at, COALESCE(o_grant_id, ''), o_expires_at,
		COALESCE(o_void_reason, ''), o_spent, COALESCE(o_receipt_id, ''), COALESCE(o_verdict, ''), o_changed_at, o_superseded, o_stopped, o_stopped_at FROM handoff_list_t($1, $2, $3)`, unopened, from, size+1)
	if err != nil {
		return Page{}, fmt.Errorf("handoff/delivery: read the handoffs: %w", err)
	}
	now := clk.Now()
	seqs := []int64{}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Row, error) {
		var (
			h                                               Row
			f                                               known
			seq                                             int64
			opened, verified, alerted, expires, changed, st *time.Time
		)
		err := r.Scan(&seq, &h.Ref, &h.InvestigationID, &h.CreatedAt, &h.Mode, &h.Reason, &h.Unresolved, &h.TargetMasked, &h.EvidenceRef, &h.Destination, &h.Label, &h.OpenedBy, &opened, &verified, &f.alert, &alerted,
			&f.GrantID, &expires, &f.VoidReason, &f.Spent, &f.ReceiptID, &f.Verdict, &changed, &f.superseded, &f.stopped, &st)
		f.Mode, f.Destination, f.ExpiresAt = h.Mode, h.Destination, utc(expires)
		h.CreatedAt, h.OpenedAt = h.CreatedAt.UTC(), utc(opened)
		f.created, f.opened, f.verified, f.alertedAt, f.changed, f.stoppedAt = h.CreatedAt, h.OpenedAt, utc(verified), utc(alerted), utc(changed), utc(st)
		h.Status, h.ChangedAt = f.status(now)
		seqs = append(seqs, seq)
		return h, err
	})
	if err != nil {
		return Page{}, fmt.Errorf("handoff/delivery: read the handoffs: %w", err)
	}
	p := Page{Rows: list}
	if len(list) > size { // the row beyond the page only says that there is another page
		p.Rows, p.Next = list[:size], seqs[size-1]
	}
	return p, nil
}

func utc(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.UTC()
}

// known is everything the Record says of one handoff's arrival.
type known struct {
	Progress
	alert                                                    Status
	superseded, stopped                                      bool
	created, opened, verified, alertedAt, changed, stoppedAt time.Time
}

// status names what is known, the strongest fact first: what was never to be sent, what is proven, how a delivery ended, and only then what is under way. While a handoff is under way Next answers, so the console
// says what the courier is about to record and never more than the Record proves (AGENT-21).
func (k known) status(now time.Time) (Status, time.Time) {
	switch {
	case k.Mode == shadow:
		return NotSentShadow, time.Time{}
	case k.Destination == toConsole && !k.opened.IsZero():
		return DeliveredOpened, k.opened
	case k.Destination == toConsole:
		return WaitingToOpen, k.created
	case !k.verified.IsZero():
		return Delivered, k.verified
	case k.alert == NotConfigured:
		return NotConfigured, time.Time{}
	case k.alert != "":
		return k.alert, k.alertedAt
	}
	step, end := Next(k.Progress, now)
	switch {
	case step == Alert && end == NotConfigured:
		return NotConfigured, time.Time{}
	case step == Alert:
		return end, k.changed
	case k.Verdict == achieved: // Outcome's sweep is about to record the arrival
		return Sending, k.changed
	case k.superseded && k.Spent: // a later handoff of the same matter took its place, so nobody looks for this one's arrival again
		return Unknown, k.changed
	case k.superseded:
		return Failed, k.changed
	case k.stopped && !k.Spent:
		return Held, latest(k.changed, k.stoppedAt)
	}
	return Sending, k.changed
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
