package trustpg2

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// A2135 (REQ-SEC-001, REQ-AUD-001; record-event.v4 minor 4.16): the Record of a refused sign-in. A principal whose id holds a colon cannot be an actor, so its refusal names no actor: the event is the
// emitter's own (core-trust), its object is the session reference, and its payload is the reason and a digest of the id.

// PrincipalRefusedInput is one refusal. It holds no principal id and no token.
type PrincipalRefusedInput struct {
	TenantID      string
	CorrelationID string // the request's correlation (corr_...)
	AuthnRef      string // the session reference (ses_ and 32 hex characters)
	Reason        string // PRINCIPAL_ID_COLON or PRINCIPAL_ID_FORM
	IDDigest      string // the content hash of the id: `sha256:` and 64 lower-case hex digits (principalid.Digest)
}

var (
	correlationRe = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
	sessionRefRe  = regexp.MustCompile(`^ses_[0-9A-Za-z]{2,32}$`)
	digestRe      = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// principalRefuser is what a RecordEvents must also be to write the event; a sink that is not one makes NotePrincipalRefused fail closed.
type principalRefuser interface {
	PrincipalRefused(ctx context.Context, tx pgx.Tx, e PrincipalRefusedInput) error
}

// PrincipalRefused appends SECURITY_EVENT PRINCIPAL_REFUSED in the transaction the store passes it.
func (r RecordEvents) PrincipalRefused(ctx context.Context, tx pgx.Tx, e PrincipalRefusedInput) error {
	if r.Appender == nil {
		return ErrNoAppender
	}
	_, err := r.Appender.Append(ctx, tx, chain.Event{TenantID: e.TenantID, CorrelationID: e.CorrelationID, WrittenBy: emitter, Actor: emitter, EventType: "SECURITY_EVENT", Kind: "PRINCIPAL_REFUSED",
		SchemaVersion: PrincipalRefusedVersion, ObjectRef: e.AuthnRef, Payload: map[string]any{"reason": e.Reason, "principal_id_digest": e.IDDigest}})
	if err != nil {
		return fmt.Errorf("append PRINCIPAL_REFUSED: %w", err)
	}
	return nil
}

// PrincipalRefusedVersion is the record-event.v4 minor that defines the kind (A2135).
const PrincipalRefusedVersion = "4.16"

// NotePrincipalRefused records one refusal in the tenant's own chain, as the tenant's Trust login, in one transaction (the Record first, EC-E16): a failed append leaves nothing and returns the error. A
// form that is not the contract's is ErrRequestForm and writes nothing. The caller (the edge, session.WithPrincipalRefusals) makes it once for each session; the store keeps no mark of its own.
func (r Requests) NotePrincipalRefused(ctx context.Context, in PrincipalRefusedInput) error {
	if err := r.ready(); err != nil {
		return err
	}
	if !hasDeadline(ctx) || !safeRe.MatchString(in.TenantID) || !correlationRe.MatchString(in.CorrelationID) || !sessionRefRe.MatchString(in.AuthnRef) || !digestRe.MatchString(in.IDDigest) ||
		(in.Reason != "PRINCIPAL_ID_COLON" && in.Reason != "PRINCIPAL_ID_FORM") {
		return ErrRequestForm
	}
	ev, ok := r.Events.(principalRefuser)
	if !ok {
		return fmt.Errorf("%w: the Record events cannot write a principal refusal", ErrNoAppender)
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("trustpg2: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := ev.PrincipalRefused(ctx, tx, in); err != nil {
		if errors.Is(err, ErrNoAppender) {
			return err
		}
		return fmt.Errorf("trustpg2: record PRINCIPAL_REFUSED: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("trustpg2: commit: %w", err)
	}
	return nil
}
