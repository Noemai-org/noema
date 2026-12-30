package read

// UI-08 (REQ-UI-003, REQ-SEC-004; INV-07, INV-12; O9 of docs#485; A2381): one action's hold, of the console's own tenant, through console_held_t (migration 0243). The console holds no privilege on the tables
// and the function takes no tenant: the tenant is the login's (INV-12). Another tenant's action, and an action with no hold, read the same: none. Nothing is written and no clock is read: the expiry is
// returned and the caller judges it.

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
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
