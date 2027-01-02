package read

// UI-08 (REQ-UI-003, REQ-SEC-004; INV-07, INV-12; O9 of docs#485; A2381): one action's hold, of the console's own tenant, through console_held_t (migration 0243). The console holds no privilege on the tables
// and the function takes no tenant: the tenant is the login's (INV-12). Another tenant's action, and an action with no hold, read the same: none. Nothing is written and no clock is read: the expiry is
// returned and the caller judges it.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// HoldFact is one masked fact the hold rests on.
type HoldFact struct{ Label, Value string }

// Hold is what the database stores of the latest hold of an action. Terminal is the override, refusal or recorded outcome already taken, empty when none; OverrideDisabledReason is empty when an
// override is offered.
type Hold struct {
	Ref                    string
	Version                string
	State                  string // NOT_COMMITTED, NOT_SENT or SENT_RESULT_UNKNOWN
	ActionText             string
	Target                 string
	HoldReason             string
	Advice                 string
	Evidence               []HoldFact
	OverrideDisabledReason string
	NotAfter               time.Time
	Terminal               string
}

var actionRefRe = regexp.MustCompile(`\Ainv_[0-9A-Za-z]{2,32}\z`)

// ErrBadRef is a reference that is not an action's.
var ErrBadRef = errors.New("read: the action reference is not valid")

// HoldOf reads the latest hold of one action of the login's own tenant.
func (d *DB) HoldOf(ctx context.Context, ref string) (Hold, bool, error) {
	if !actionRefRe.MatchString(ref) {
		return Hold{}, false, ErrBadRef
	}
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return Hold{}, false, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var h Hold
	var target, advice, disabled, terminal *string
	var evidence []byte
	err = tx.QueryRow(ctx, `SELECT o_hold_ref, o_version, o_execution_state, o_action_text, o_target_masked, o_hold_reason, o_advice, o_evidence, o_override_disabled_reason, o_not_after, o_terminal
		FROM console_held_t($1)`, ref).Scan(&h.Ref, &h.Version, &h.State, &h.ActionText, &target, &h.HoldReason, &advice, &evidence, &disabled, &h.NotAfter, &terminal)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Hold{}, false, nil
	case err != nil:
		return Hold{}, false, ErrUnavailable
	}
	var facts []struct{ Label, Value string }
	if json.Unmarshal(evidence, &facts) != nil {
		return Hold{}, false, ErrUnavailable
	}
	for _, f := range facts {
		h.Evidence = append(h.Evidence, HoldFact{Label: f.Label, Value: f.Value})
	}
	for dst, src := range map[*string]*string{&h.Target: target, &h.Advice: advice, &h.OverrideDisabledReason: disabled, &h.Terminal: terminal} {
		if src != nil {
			*dst = *src
		}
	}
	h.NotAfter = h.NotAfter.UTC()
	return h, true, nil
}

// ErrBadCursor is a cursor that is not one this reader made.
var ErrBadCursor = errors.New("console read: not a cursor")

// HoldSummary is one open hold as the operator's list shows it: what it is and when it ends, and nothing of its evidence.
type HoldSummary struct {
	Ref, ActionRef, State, ActionText, HoldReason string
	CreatedAt, NotAfter                           time.Time
}

// HoldPage is one page of the list of open holds, newest first. Next is the cursor of the following page, empty on the last.
type HoldPage struct {
	Items []HoldSummary
	Next  string
}

// holdCursor is the position of the last hold of a page, spelled as "<created_at, RFC 3339 with nanoseconds>|<hold_ref>" in base64url: a position, never a key (INV-12).
func holdCursor(created time.Time, ref string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(created.UTC().Format(time.RFC3339Nano) + "|" + ref))
}

func parseHoldCursor(c string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, "", ErrBadCursor
	}
	at, ref, ok := strings.Cut(string(raw), "|")
	if !ok || !holdRefRe.MatchString(ref) {
		return time.Time{}, "", ErrBadCursor
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return time.Time{}, "", ErrBadCursor
	}
	return t, ref, nil
}

var holdRefRe = regexp.MustCompile(`^hld_[0-9A-Za-z]{2,32}$`)

// OpenHolds reads one page of the open holds of the login's own tenant, newest first: no closing decision stands on them and they have not expired at now. limit is the page size, the caller's and with no
// default; an empty cursor reads the first page. It asks for one more than the page holds, to know whether another page exists, and never returns it.
func (d *DB) OpenHolds(ctx context.Context, cursor string, limit int, now time.Time) (HoldPage, error) {
	if limit < 1 || now.IsZero() {
		return HoldPage{}, ErrBadPage
	}
	var afterAt *time.Time
	var afterRef *string
	if cursor != "" {
		at, ref, err := parseHoldCursor(cursor)
		if err != nil {
			return HoldPage{}, err
		}
		afterAt, afterRef = &at, &ref
	}
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return HoldPage{}, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	rows, err := tx.Query(ctx, `SELECT o_hold_ref, o_investigation_id, o_execution_state, o_action_text, o_hold_reason, o_created_at, o_not_after FROM console_holds_page_t($1, $2, $3, $4)`, now, afterAt, afterRef, limit+1)
	if err != nil {
		return HoldPage{}, ErrUnavailable
	}
	defer rows.Close()
	var page HoldPage
	for rows.Next() {
		var h HoldSummary
		if err := rows.Scan(&h.Ref, &h.ActionRef, &h.State, &h.ActionText, &h.HoldReason, &h.CreatedAt, &h.NotAfter); err != nil {
			return HoldPage{}, ErrUnavailable
		}
		h.CreatedAt, h.NotAfter = h.CreatedAt.UTC(), h.NotAfter.UTC()
		page.Items = append(page.Items, h)
	}
	if rows.Err() != nil {
		return HoldPage{}, ErrUnavailable
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.Next = holdCursor(last.CreatedAt, last.Ref)
	}
	return page, nil
}
