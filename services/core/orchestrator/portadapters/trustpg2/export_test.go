package trustpg2

// A552 (interim, relayed, not yet committed): the confirmation store no longer creates requests in production. A request exists only through the Recorder's CONFIRM decision, in the
// same transaction (trust/recorder). The creator below is a TEST helper: it makes the request rows that the answer and expiry tests of this package need, with the same checks the store
// had, and is compiled into the tests only (an in-package _test file, so it is not part of the package a service imports).

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// NewRequest is a confirmation request to store (the fields of trustport.NewConfirmationRequest).
type NewRequest struct {
	TenantID      string
	CorrelationID string
	IntentID      string
	Version       int // at least 1
	Binding       confirm.BindingInput
	Requirement   string
	RequesterID   string
	// TTL is how long the request lives, counted by the DATABASE clock from the moment it is stored. There is no time field: the store never sends a time (A368 (ii)).
	TTL        time.Duration
	Supersedes string
	// Signer, when set, signs the request's body as Trust's writer does (A2276): the expiry is read first and written with the signature. Forge, when set, changes the body before it is signed, so the
	// signature stored is over another body than the row (a changed packet hash, a swapped request id, another capability, requirement or expiry). With no Signer the row has no signature.
	Signer grants.Signer
	Forge  func(*grants.ConfirmationRequestBody)
}

// RequestedEvent is what a test sink gets for a request opened by Open (production never appends it here: the Recorder's Writer does, A552).
type RequestedEvent struct {
	TenantID, CorrelationID, RequestID, BindingHash, Requirement, Supersedes string
}

// Open stores a new request and returns its ID, for tests only. The Record event is appended inside the transaction, before the commit: if the append fails, nothing is stored.
func (r Requests) Open(ctx context.Context, n NewRequest) (string, error) {
	if err := r.ready(); err != nil {
		return "", err
	}
	hash, err := confirm.BindingHash(n.Binding)
	switch {
	case !hasDeadline(ctx), err != nil, !safeRe.MatchString(n.TenantID), !safeRe.MatchString(n.CorrelationID), !safeRe.MatchString(n.IntentID), n.Version < 1,
		!requirementRe.MatchString(n.Requirement), !safeRe.MatchString(n.RequesterID), n.TTL <= 0, n.Supersedes != "" && !requestIDRe.MatchString(n.Supersedes):
		return "", ErrRequestForm
	}
	id, err := r.IDs.ID("cfr")
	if err != nil {
		return "", fmt.Errorf("trustpg2: make a request ID: %w", err)
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("trustpg2: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	b := n.Binding
	var expires time.Time
	if err := tx.QueryRow(ctx, `SELECT now() + make_interval(secs => $1::float8)`, n.TTL.Seconds()).Scan(&expires); err != nil {
		return "", mapErr("read the expiry", err)
	}
	var sig, kid *string
	if n.Signer != nil {
		body := grants.ConfirmationRequestBody{TenantID: n.TenantID, PrincipalID: b.PrincipalID, RequesterID: n.RequesterID, IntentID: n.IntentID, ConfirmationRequestID: id, BindingHash: hash, CapabilityID: b.CapabilityID, ApproverRequirement: n.Requirement, ExpiresAt: grants.RequestExpiry(expires)}
		if n.Forge != nil {
			n.Forge(&body)
		}
		s, err := grants.SignConfirmationRequestBody(ctx, n.Signer, body)
		if err != nil {
			return "", fmt.Errorf("trustpg2: sign: %w", err)
		}
		sig, kid = &s.Value, &s.KeyId
	}
	if _, err := tx.Exec(ctx, `INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id,
			target_ref, params_hash, evidence_set_hash, plan_hash, policy_version, binding_hash, requirement, requester_id, expires_at, supersedes_request_id, signature, sig_key_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, NULLIF($18, ''), $19, $20)`,
		n.TenantID, id, n.CorrelationID, n.IntentID, n.Version, b.PrincipalID, b.IntentHash, b.CapabilityID, b.TargetRef, b.ParamsHash, b.EvidenceSetHash, b.PlanHash, b.PolicyVersion,
		hash, n.Requirement, n.RequesterID, expires, n.Supersedes, sig, kid); err != nil {
		return "", mapErr("store the request", err)
	}
	if sink, ok := r.Events.(interface {
		Requested(context.Context, pgx.Tx, RequestedEvent) error
	}); ok {
		if err := sink.Requested(ctx, tx, RequestedEvent{TenantID: n.TenantID, CorrelationID: n.CorrelationID, RequestID: id, BindingHash: hash, Requirement: n.Requirement,
			Supersedes: n.Supersedes}); err != nil {
			return "", fmt.Errorf("trustpg2: record CONFIRMATION_REQUESTED: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("trustpg2: commit: %w", err)
	}
	return id, nil
}

// LookupAt is Lookup judged at the instant `at` instead of the database's now(), so that the boundary of the expiry (A612: exactly at expiry is expired) can be tested exactly.
func (r Requests) LookupAt(ctx context.Context, tenantID, requestID string, at time.Time) (confirm.StoredRequest, bool, error) {
	return r.lookup(ctx, tenantID, requestID, &at)
}
