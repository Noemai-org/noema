// Package openstore writes the one opening of a handoff: the HANDOFF_OPENED Record event and its handoff_opened row, in the caller's transaction (EXE-18; REQ-TRU-010, REQ-AUD-001; INV-12; A1879, A1891).
// The control plane calls Open from its open route, after it has verified the operator's token and spent it in the same transaction. Nothing else calls it: loading, listing or prefetching a handoff has no path
// to this package. The package decides nothing about delivery; Outcome reads the event back and issues the verdict.
package openstore

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

var (
	// ErrConfig is a store with no appender.
	ErrConfig = errors.New("openstore: the store needs an appender")
	// ErrInvalid is a reference or an operator that is not of the contract's shape.
	ErrInvalid = errors.New("openstore: the handoff reference or the operator is not valid")
	// ErrNotFound is a reference that names no handoff of the login's tenant. Another tenant's handoff answers the same, so the caller learns nothing of it (REQ-SEC-004).
	ErrNotFound = errors.New("openstore: the tenant has no such handoff")
	// ErrShadow is a handoff whose decision was made in SHADOW: it was never handed off, so nobody opens it (A1891).
	ErrShadow = errors.New("openstore: a handoff made in SHADOW cannot be opened")
	// ErrMode is a handoff whose decision names no mode in which a matter is handed off: none, OFF, READ or a word that is no mode.
	ErrMode = errors.New("openstore: the decision of the handoff names no mode in which it can be opened")
)

const (
	emitter    = "admin"
	eventType  = "HANDOFF_OPENED"
	minor      = "4.13" // the record-event minor that added the type (A1891)
	modeShadow = "SHADOW"
)

// live says whether a matter decided in this mode is handed off. It names what is allowed, as migration 0090 does: no mode, OFF, READ, SHADOW and a word that is no mode are not (REQ-TRU-017).
func live(mode *string) bool {
	return mode != nil && (*mode == "ASSISTED" || *mode == "GOVERNED")
}

var (
	refRe      = regexp.MustCompile(`\Ahof_[0-9A-Za-z]{2,32}\z`)
	operatorRe = regexp.MustCompile(`\Aoperator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
)

// Opening is the first and only opening of a handoff.
type Opening struct {
	HandoffRef string
	OpenedBy   string // operator:<sub>
	OpenedAt   time.Time
	EventID    string
}

// Store writes openings.
type Store struct {
	Appender *chain.Appender
}

// Open records that the operator opened the handoff, in tx, which is a transaction on the tenant's admin emitter login. The first call appends HANDOFF_OPENED and stores the row, and first is true. A later call
// writes nothing and returns the first opening unchanged, with first false, whoever makes it. The decisions of one matter for one reason are one handoff (A2037; migration 0090), so any of their references opens it,
// and Opening.HandoffRef is the one it is known by. An error writes nothing the caller may keep: the caller rolls tx back.
//
// tenantID and operator come from the verified operator token (INV-12). A tenant that is not the login's is refused as ErrNotFound.
func (s *Store) Open(ctx context.Context, tx pgx.Tx, tenantID, operator, handoffRef string) (o Opening, first bool, err error) {
	if s == nil || s.Appender == nil {
		return Opening{}, false, ErrConfig
	}
	if !refRe.MatchString(handoffRef) || !operatorRe.MatchString(operator) {
		return Opening{}, false, ErrInvalid
	}
	var loginTenant, one, correlation string
	var mode, by, event *string
	var at *time.Time
	err = tx.QueryRow(ctx, `SELECT o_tenant_id, o_handoff_ref, o_correlation_id, o_mode, o_opened_by, o_opened_at, o_event_id FROM handoff_open_lock_t($1)`, handoffRef).Scan(&loginTenant, &one, &correlation, &mode, &by, &at, &event)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Opening{}, false, ErrNotFound
	case err != nil:
		return Opening{}, false, fmt.Errorf("openstore: the handoff could not be read: %w", err)
	case loginTenant != tenantID:
		return Opening{}, false, ErrNotFound
	case mode != nil && *mode == modeShadow:
		return Opening{}, false, ErrShadow
	case !live(mode):
		return Opening{}, false, ErrMode
	case event != nil && by != nil && at != nil:
		return Opening{HandoffRef: one, OpenedBy: *by, OpenedAt: at.UTC(), EventID: *event}, false, nil
	}
	ev, err := s.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: correlation, WrittenBy: emitter, Actor: operator, EventType: eventType, SchemaVersion: minor, ObjectRef: one,
		Payload: map[string]any{"handoff_ref": one}})
	if err != nil {
		return Opening{}, false, fmt.Errorf("openstore: the Record event could not be appended: %w", err)
	}
	var opened time.Time
	if err := tx.QueryRow(ctx, `SELECT handoff_open_apply_t($1)`, ev.EventID).Scan(&opened); err != nil {
		return Opening{}, false, fmt.Errorf("openstore: the opening could not be stored: %w", err)
	}
	return Opening{HandoffRef: one, OpenedBy: operator, OpenedAt: opened.UTC(), EventID: ev.EventID}, true, nil
}
