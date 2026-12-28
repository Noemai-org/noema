package tripwire

// The Record writer of the tripwire (EXE-13; REQ-EXE-008, REQ-OPS-002, REQ-AUD-001; INV-12; EC-E16, AGENT-13; A1002, A1721, A1768, A1960): over one tenant's execution login and as core-execution, it
// appends TRIPWIRE_FIRED for a firing, and, for rules that refused to load, SECURITY_EVENT TRIPWIRE_RULES_REFUSED with the operator's alert OPS_ALERT_RAISED in the same transaction.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	writer          = "core-execution"
	eventFired      = "TRIPWIRE_FIRED"
	firedVersion    = "4.9" // the minor of record-event.v4 that has the type (A1768)
	eventSecurity   = "SECURITY_EVENT"
	kindRefused     = "TRIPWIRE_RULES_REFUSED"
	refusedVersion  = "4.14" // the minor of record-event.v4 that has the kind (A1960)
	eventAlert      = "OPS_ALERT_RAISED"
	correlationKind = "corr"
)

// Beginner starts a transaction on one tenant's execution login.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// ErrRecorderConfig: a missing part of the recorder. There are no defaults (AGENT-16).
var ErrRecorderConfig = errors.New("tripwire: the recorder is not configured")

// ErrFiring: a firing that the event cannot name (no rule, signal or document hash, or a scope that is the whole tenant).
var ErrFiring = errors.New("tripwire: the firing is not one the record can name")

// PGRecorder is the Recorder and the RefusalRecorder of one tenant. Timeout bounds each append.
type PGRecorder struct {
	TenantID string
	DB       Beginner
	Appender *chain.Appender
	Timeout  time.Duration
}

var (
	_ Recorder        = (*PGRecorder)(nil)
	_ RefusalRecorder = (*PGRecorder)(nil)
)

// Incident appends TRIPWIRE_FIRED to its own tenant's Record; a firing of another tenant is refused with ErrTenant. Whether the scope was engaged before has no member in the contract; it is the KILL_SWITCH_CHANGED and TRIPWIRE_FIRED events before this one that say so.
func (r *PGRecorder) Incident(ctx context.Context, f Firing, _ bool) error {
	if f.RuleID == "" || f.Signal == "" || f.RulesHash == "" || f.Scope.Key == "" || (f.Scope.Kind != brake.Capability && f.Scope.Kind != brake.Principal) {
		return ErrFiring
	}
	if r != nil && f.TenantID != r.TenantID {
		return ErrTenant
	}
	p := map[string]any{"rule_id": f.RuleID, "signal": f.Signal, "scope_kind": string(f.Scope.Kind), "scope_ref": f.Scope.Key, "rules_hash": f.RulesHash}
	if f.Scope.Kind == brake.Principal {
		p["principal_ref"] = f.Scope.Key
	}
	return r.append(ctx, chain.Event{EventType: eventFired, SchemaVersion: firedVersion, Payload: p})
}

// RulesRefused appends the security event, with the loader's fixed reason, and the operator's alert. Both or neither.
func (r *PGRecorder) RulesRefused(ctx context.Context, reason string) error {
	return r.append(ctx,
		chain.Event{EventType: eventSecurity, Kind: kindRefused, SchemaVersion: refusedVersion, Payload: map[string]any{"reason": reason}},
		chain.Event{EventType: eventAlert, Payload: map[string]any{"alert": kindRefused}})
}

func (r *PGRecorder) append(ctx context.Context, events ...chain.Event) error {
	if r == nil || r.TenantID == "" || r.DB == nil || r.Appender == nil || r.Appender.IDs == nil || r.Timeout <= 0 {
		return ErrRecorderConfig
	}
	corr, err := r.Appender.IDs.ID(correlationKind)
	if err != nil {
		return fmt.Errorf("tripwire: no correlation id: %w", err)
	}
	bounded, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	tx, err := r.DB.Begin(bounded)
	if err != nil {
		return fmt.Errorf("tripwire: the event could not be begun: %w", err)
	}
	defer func() {
		undo, end := context.WithTimeout(context.WithoutCancel(ctx), r.Timeout)
		defer end()
		_ = tx.Rollback(undo) // after a commit it does nothing
	}()
	for _, ev := range events {
		ev.TenantID, ev.CorrelationID, ev.WrittenBy, ev.Actor, ev.ObjectRef = r.TenantID, corr, writer, writer, r.TenantID
		if _, err := r.Appender.Append(bounded, tx, ev); err != nil {
			return fmt.Errorf("tripwire: the event could not be appended: %w", err)
		}
	}
	if err := tx.Commit(bounded); err != nil {
		return fmt.Errorf("tripwire: the event could not be committed: %w", err)
	}
	return nil
}
