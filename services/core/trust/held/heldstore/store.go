// Package heldstore is Trust's own store of holds (UI-08; O9 of docs#485; REQ-TRU-017, REQ-SEC-004, REQ-AUD-001; INV-11, INV-12; AGENT-16): it writes the row of a hold and reads the latest hold of an action,
// in the caller's transaction on Trust's own tenant login. The tenant is the login's: the row security of migration 0243 refuses a row of another tenant, and a read of another tenant's finds none. The version
// of a hold is the database's, made from the row's content; nothing here chooses it.
//
// May import: the standard library, pgx and trust/held.
//
// Must never: read a clock, hold a limit or a default for an expiry, write the Record, decide.
package heldstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/trust/held"
)

// ErrExists is a second hold for a decision that already has one.
var ErrExists = errors.New("heldstore: the decision already has a hold")

// Store writes and reads holds. It holds no state.
type Store struct{}

type fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Open stores the hold and returns its version, the one the database made. The hold is validated first, so a hold with no expiry or no time made never reaches a statement.
func (*Store) Open(ctx context.Context, tx pgx.Tx, tenantID string, h held.Hold) (string, error) {
	if err := h.Validate(); err != nil {
		return "", err
	}
	ev := make([]fact, 0, len(h.Evidence))
	for _, f := range h.Evidence {
		ev = append(ev, fact{f.Label, f.Value})
	}
	evidence, err := json.Marshal(ev)
	if err != nil {
		return "", fmt.Errorf("heldstore: the evidence cannot be written: %w", err)
	}
	var advice, target, disabled *string
	if h.Advice != "" {
		advice = &h.Advice
	}
	if h.TargetMasked != "" {
		target = &h.TargetMasked
	}
	if h.OverrideDisabledReason != "" {
		disabled = &h.OverrideDisabledReason
	}
	var version string
	err = tx.QueryRow(ctx, `INSERT INTO held_action (tenant_id, hold_ref, investigation_id, correlation_id, decision_id, intent_hash, requested_by, execution_state, reason_code, hold_reason, advice,
		release_condition, action_text, target_masked, evidence, policy_version, override_disabled_reason, created_at, not_after)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15::jsonb, $16, $17, $18, $19) RETURNING version`,
		tenantID, h.Ref, h.InvestigationID, h.CorrelationID, h.DecisionID, h.IntentHash, h.RequestedBy, string(h.State), h.ReasonCode, h.Reason, advice, h.ReleaseCondition, h.ActionText, target,
		string(evidence), h.PolicyVersion, disabled, h.CreatedAt.UTC(), h.NotAfter.UTC()).Scan(&version)
	var pg *pgconn.PgError
	switch {
	case errors.As(err, &pg) && pg.Code == "23505":
		return "", ErrExists
	case err != nil:
		return "", fmt.Errorf("heldstore: the hold could not be stored: %w", err)
	}
	return version, nil
}

// Row is a stored hold, its version and the decision already taken on it, if any.
type Row struct {
	Hold     held.Hold
	Version  string
	Terminal held.Kind // an override, refusal or recorded outcome; empty when none
}

// Latest reads the latest hold of an action of the tenant. found is false when the action has none, and another tenant's reads as none.
func (*Store) Latest(ctx context.Context, tx pgx.Tx, tenantID, investigationID string) (Row, bool, error) {
	var r Row
	var evidence []byte
	var advice, target, disabled, terminal *string
	var state string
	err := tx.QueryRow(ctx, `SELECT a.hold_ref, a.investigation_id, a.correlation_id, a.decision_id, a.intent_hash, a.requested_by, a.execution_state, a.reason_code, a.hold_reason, a.advice,
		a.release_condition, a.action_text, a.target_masked, a.evidence, a.policy_version, a.override_disabled_reason, a.created_at, a.not_after, a.version,
		(SELECT d.decision FROM held_decision d WHERE d.tenant_id = a.tenant_id AND d.hold_ref = a.hold_ref AND d.decision <> 'RECHECK')
		FROM held_action a WHERE a.tenant_id = $1 AND a.investigation_id = $2 ORDER BY a.created_at DESC, a.hold_ref DESC LIMIT 1`, tenantID, investigationID).
		Scan(&r.Hold.Ref, &r.Hold.InvestigationID, &r.Hold.CorrelationID, &r.Hold.DecisionID, &r.Hold.IntentHash, &r.Hold.RequestedBy, &state, &r.Hold.ReasonCode, &r.Hold.Reason, &advice,
			&r.Hold.ReleaseCondition, &r.Hold.ActionText, &target, &evidence, &r.Hold.PolicyVersion, &disabled, &r.Hold.CreatedAt, &r.Hold.NotAfter, &r.Version, &terminal)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Row{}, false, nil
	case err != nil:
		return Row{}, false, fmt.Errorf("heldstore: the hold could not be read: %w", err)
	}
	var facts []fact
	if err := json.Unmarshal(evidence, &facts); err != nil {
		return Row{}, false, fmt.Errorf("heldstore: the stored evidence is not a list of facts: %w", err)
	}
	for _, f := range facts {
		r.Hold.Evidence = append(r.Hold.Evidence, held.Fact{Label: f.Label, Value: f.Value})
	}
	r.Hold.State = held.State(state)
	r.Hold.CreatedAt, r.Hold.NotAfter = r.Hold.CreatedAt.UTC(), r.Hold.NotAfter.UTC()
	for dst, src := range map[*string]*string{&r.Hold.Advice: advice, &r.Hold.TargetMasked: target, &r.Hold.OverrideDisabledReason: disabled} {
		if src != nil {
			*dst = *src
		}
	}
	if terminal != nil {
		r.Terminal = held.Kind(*terminal)
	}
	return r, true, nil
}

// Errors of a release.
var (
	// ErrNotReleasable is a release of a hold that has no override of that event, or whose fresh decision is the held one, or that is another tenant's.
	ErrNotReleasable = errors.New("heldstore: the hold has no such override to release it")
	// ErrReleased is a second fresh decision on one override.
	ErrReleased = errors.New("heldstore: the override was already released to a fresh decision")
)

// OverrideOf reads the override recorded on a hold of the tenant, as Trust reads it. found is false when no override stands on it (a refusal, a recorded outcome and a re-check are not one).
func (*Store) OverrideOf(ctx context.Context, tx pgx.Tx, tenantID, holdRef string) (held.OverrideRecord, bool, error) {
	var o held.OverrideRecord
	err := tx.QueryRow(ctx, `SELECT hold_ref, hold_version, event_id, decided_by, decided_at FROM held_decision WHERE tenant_id = $1 AND hold_ref = $2 AND decision = 'OVERRIDE'`, tenantID, holdRef).
		Scan(&o.HoldRef, &o.Version, &o.EventID, &o.DecidedBy, &o.DecidedAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return held.OverrideRecord{}, false, nil
	case err != nil:
		return held.OverrideRecord{}, false, fmt.Errorf("heldstore: the override could not be read: %w", err)
	}
	o.DecidedAt = o.DecidedAt.UTC()
	return o, true, nil
}

// Release records that Trust made the fresh decision freshDecisionID for the override of the hold, at at (the caller's clock). It is once for an override, and never for any decision but a new one. It issues
// no grant and dispatches nothing.
func (*Store) Release(ctx context.Context, tx pgx.Tx, tenantID, holdRef, overrideEventID, freshDecisionID string, at time.Time) error {
	if at.IsZero() {
		return fmt.Errorf("%w: the time of the release is given, and has no default", held.ErrHold)
	}
	_, err := tx.Exec(ctx, `INSERT INTO held_release (tenant_id, hold_ref, override_event_id, decision_id, released_at) VALUES ($1, $2, $3, $4, $5)`, tenantID, holdRef, overrideEventID, freshDecisionID, at.UTC())
	var pg *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &pg) && (pg.Code == "23503" || pg.Code == "23000" || pg.Code == "42501" || pg.Code == "23514"):
		return ErrNotReleasable
	case errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "held_release_pkey":
		return ErrReleased
	case errors.As(err, &pg) && pg.Code == "23505":
		return ErrNotReleasable
	}
	return fmt.Errorf("heldstore: the release could not be stored: %w", err)
}
