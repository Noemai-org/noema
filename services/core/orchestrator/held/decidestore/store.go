// Package decidestore writes the one decision of an operator on a held action: the HOLD_DECISION_RECORDED Record event and its held_decision row, in the caller's transaction (UI-08; O9 of docs#485,
// Interim; A2381; REQ-TRU-017, REQ-TRU-007, REQ-AUD-001; INV-03, INV-04, INV-07, INV-12, INV-17; AGENT-08, AGENT-13, AGENT-16; EC-E16). The ops process calls Decide from its decision route, after it has
// verified the operator's token and spent it in the same transaction. Nothing else calls it.
//
// The Record comes first: the event is appended, and only then is the row stored, in one transaction; if the append fails nothing is stored and nothing is dispatched. This package dispatches nothing at all:
// an override is only the exact-bound approval after which Trust makes a fresh decision and a fresh grant (INV-03, INV-17, AGENT-08), and a recorded outcome is the operator's attestation, never a verdict
// (INV-04). The operator's words, masked by the injected standard redactor, go into the decision row and into the Record, and a hash of the words as typed goes into the Record (O9, AGENT-13); the bound of their length is the enterprise's value and has no default (AGENT-16).
//
// May import: the standard library, pgx, record/chain, platform/clock and trust/held.
//
// Must never: dispatch, issue or spend a grant, write an outcome verdict, call a model, read a clock but the one it is given, hold a default for the bound of the words.
package decidestore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/held"
)

var (
	// ErrConfig is a store with no appender or no clock. A store with no bound for the operator's words is held.ErrConfig.
	ErrConfig = errors.New("decidestore: the store needs an appender and a clock")
	// ErrNotFound is an action that has no hold of the login's tenant. Another tenant's action answers the same, so the caller learns nothing of it (REQ-SEC-004).
	ErrNotFound = errors.New("decidestore: the tenant has no such hold")
	// ErrInvalid is a reference, a version or an operator that is not of its shape.
	ErrInvalid = errors.New("decidestore: the action reference, the version or the operator is not valid")
)

const (
	emitter   = "admin"
	eventType = "HOLD_DECISION_RECORDED"
	minor     = "4.19" // the record-event minor that added the type (O9)
)

var (
	refRe     = regexp.MustCompile(`\Ainv_[0-9A-Za-z]{2,32}\z`)
	versionRe = regexp.MustCompile(`\Ah[a-z]{64}\z`)
	operator  = regexp.MustCompile(`\Aoperator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
)

// Store writes decisions.
type Store struct {
	Appender  *chain.Appender
	Clock     clock.Clock
	ReasonMax int // the most characters of the operator's words: the enterprise's value, no default
	// Mask is the standard redactor's masking of identifiers (platform/redaction): the operator's words go to the Record and to the row after it, and the hash is of the words as typed (O9). Required: with none
	// the store refuses with held.ErrConfig, so a person's words never go out unmasked.
	Mask func(string) string
}

// Result is a decision that was taken. NeedsFreshDecision is true for an override only: the hold is released to Trust, which decides afresh; nothing was sent.
type Result struct {
	HoldRef            string
	Kind               held.Kind
	EventID            string
	DecidedAt          time.Time
	NeedsFreshDecision bool
}

// Decide takes the decision r on the latest hold of the action ref, as the operator, in tx, which is a transaction on the tenant's admin emitter login. The tenant is the login's; operator is
// `operator:<name>` from the verified token (INV-12). An error writes nothing the caller may keep: the caller rolls tx back, which also leaves the operator's token unspent.
func (s *Store) Decide(ctx context.Context, tx pgx.Tx, tenantID, operatorID, ref string, r held.Request) (Result, error) {
	if s == nil || s.Appender == nil || s.Clock == nil {
		return Result{}, ErrConfig
	}
	if s.ReasonMax <= 0 {
		return Result{}, held.ErrConfig // the bound of the operator's words is the enterprise's value and has no default (AGENT-16)
	}
	if !refRe.MatchString(ref) || !versionRe.MatchString(r.Version) || !operator.MatchString(operatorID) {
		return Result{}, ErrInvalid
	}
	r.Operator = operatorID
	masked := ""
	if r.Kind != held.Recheck {
		if err := held.CheckReason(r.Reason, s.ReasonMax); err != nil {
			return Result{}, err
		}
		if s.Mask == nil {
			return Result{}, held.ErrConfig
		}
		if masked = s.Mask(r.Reason); held.HasDigitRun(masked) || strings.TrimSpace(masked) == "" || utf8.RuneCountInString(masked) > s.ReasonMax { // a masker that leaves a run of digits is refused, never stored
			return Result{}, held.ErrReason
		}
	}
	var loginTenant, holdRef, version, correlation, state, requestedBy, policy, evidenceHash string
	var notAfter time.Time
	var overrideDisabled bool
	var terminal *string
	err := tx.QueryRow(ctx, `SELECT o_tenant_id, o_hold_ref, o_version, o_correlation_id, o_execution_state, o_requested_by, o_policy_version, o_evidence_hash, o_not_after, o_override_disabled, o_terminal
		FROM held_decide_lock_t($1)`, ref).Scan(&loginTenant, &holdRef, &version, &correlation, &state, &requestedBy, &policy, &evidenceHash, &notAfter, &overrideDisabled, &terminal)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Result{}, ErrNotFound
	case err != nil:
		return Result{}, fmt.Errorf("decidestore: the hold could not be read: %w", err)
	case loginTenant != tenantID:
		return Result{}, ErrNotFound
	}
	stored := held.Stored{Ref: holdRef, Version: version, State: held.State(state), RequestedBy: requestedBy, NotAfter: notAfter.UTC(), OverrideDisabled: overrideDisabled}
	if terminal != nil {
		stored.Terminal = held.Kind(*terminal)
	}
	if err := held.Admit(stored, r, s.Clock.Now()); err != nil {
		return Result{}, err
	}
	sum := sha256.Sum256([]byte(r.Reason))
	payload := map[string]any{"hold_ref": holdRef, "hold_version": version, "decision": string(r.Kind), "reason_hash": "sha256:" + hex.EncodeToString(sum[:]), "reason_masked": masked, "evidence_hash": evidenceHash, "policy_version": policy}
	var observed *string
	if r.Kind == held.RecordOutcome {
		o := string(r.Observed)
		payload["observed"], observed = o, &o
	}
	ev, err := s.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: correlation, WrittenBy: emitter, Actor: operatorID, EventType: eventType, SchemaVersion: minor, ObjectRef: holdRef, Payload: payload})
	if err != nil {
		return Result{}, fmt.Errorf("decidestore: the Record event could not be appended: %w", err)
	}
	var at time.Time
	if err := tx.QueryRow(ctx, `SELECT held_decide_apply_t($1, $2, $3)`, ev.EventID, masked, observed).Scan(&at); err != nil {
		return Result{}, fmt.Errorf("decidestore: the decision could not be stored: %w", err)
	}
	return Result{HoldRef: holdRef, Kind: r.Kind, EventID: ev.EventID, DecidedAt: at.UTC(), NeedsFreshDecision: r.Kind == held.Override}, nil
}
