package policystore

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	errPrefix = "policystore: "
	// emitter is the operations path's identity on the Record (SEC-04, A1963): a publication is a control-plane operation, made by the tenant's admin emitter login and signed with the admin key.
	emitter = "admin"
)

var (
	// ErrRequest marks a request that cannot be honoured; nothing was written.
	ErrRequest = errors.New(errPrefix + "the request is not valid")
	// ErrNotOperator marks a login the database does not let publish: any login but the tenant's admin emitter login (SEC-04, A1963).
	ErrNotOperator = errors.New(errPrefix + "the login may not publish for this tenant")
	// ErrNotNewer marks a version that is not higher than the active version of its policy_id: the same version again, or a downgrade.
	ErrNotNewer = errors.New(errPrefix + "the version is not higher than the active one")
)

// storeError is a failure of the store as callers see it (A347, AGENT-13): a fixed public text, with the cause kept for errors.Is and errors.As and never printed. The tenant's ID, the
// policy ID and the version, and the driver's message (SQLSTATE text, server and login details) are not in the text. kind, when set, is the sentinel errors.Is finds; cause may be nil.
type storeError struct {
	kind  error
	text  string
	cause error
}

func (e *storeError) Error() string { return e.text }

func (e *storeError) Unwrap() error { return e.cause }

func (e *storeError) Is(target error) bool { return e.kind != nil && errors.Is(e.kind, target) }

var (
	tenantRe      = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)
	correlationRe = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
	policyIDRe    = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)
	versionRe     = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})(\.[1-9][0-9]{0,8})?$`)
	// documentHashRe is the form of a document hash (policy.DocumentHash); the database checks the same form (policy_publication_document_hash_form, migration 0035).
	documentHashRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// Queryer is the read side: a pool, a connection or a transaction.
type Queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Request is one publication.
type Request struct {
	TenantID      string
	CorrelationID string // the correlation of the administrative action
	PolicyID      string
	Version       string // dotted numeric, two or three components: "3.1"
	DocumentHash  string // sha256: and 64 lower-case hex digits, the hash of the policy document (policy.DocumentHash); required: the database refuses a publication without it
}

// Store writes publications. The Appender writes the Record event in the caller's transaction.
type Store struct {
	Appender *chain.Appender
}

// Publish records the version and writes POLICY_PUBLISHED, in the caller's transaction (tx). The event's actor is admin:<the authenticated database role that published> (A474, INV-12; see below), and its payload names the policy, the version and the document_hash the row stores
// (ruling on noema#771, INTERIM: relayed by the Founder in session, not yet committed, AGENTS section 2.3); the hash is a typed sha256 value, which the Record's payload guard accepts whole. If the version is not higher than the active one the database
// refuses it (ErrNotNewer) and nothing is written. The caller commits or rolls back.
func (s *Store) Publish(ctx context.Context, tx pgx.Tx, r Request) error {
	if _, ok := ctx.Deadline(); !ok {
		return errors.New(errPrefix + "the context needs a deadline")
	}
	if s == nil || s.Appender == nil {
		return &storeError{kind: ErrRequest, text: ErrRequest.Error() + ": the store is not configured"}
	}
	switch {
	case !tenantRe.MatchString(r.TenantID), !correlationRe.MatchString(r.CorrelationID), !policyIDRe.MatchString(r.PolicyID), !versionRe.MatchString(r.Version),
		!documentHashRe.MatchString(r.DocumentHash):
		return fmt.Errorf("%w: a tenant, correlation, policy ID, version or document hash is outside its pattern", ErrRequest)
	}
	// The publisher is the authenticated database role (A474, INV-12): policy_publish_t (migration 0078) writes the row with session_user (the login that connected; SET ROLE does not change it, and
	// it is the identity every guard on this table reads) and returns that same value for the Record event. Go never reads it first and passes it back, and no caller supplies it. The function
	// refuses every login that is not the admin login of this tenant, the core's Trust login included.
	var publisher string
	err := tx.QueryRow(ctx, `SELECT policy_publish_t($1, $2, $3, $4)`, r.TenantID, r.PolicyID, r.Version, r.DocumentHash).Scan(&publisher)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && (pe.Code == "23000" || pe.Code == "23505") {
		return &storeError{kind: ErrNotNewer, text: ErrNotNewer.Error(), cause: err}
	}
	if errors.As(err, &pe) && pe.Code == "42501" {
		return &storeError{kind: ErrNotOperator, text: ErrNotOperator.Error(), cause: err}
	}
	if err != nil {
		return &storeError{text: errPrefix + "the publication could not be recorded", cause: err}
	}
	ref := "pol_" + underscored(r.PolicyID) + "_" + underscored(r.Version)
	_, err = s.Appender.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: "admin:" + publisher,
		EventType: "POLICY_PUBLISHED", ObjectRef: ref, Payload: map[string]any{"policy_id": r.PolicyID, "version": r.Version, "document_hash": r.DocumentHash}})
	if err != nil {
		return &storeError{text: errPrefix + "the publication could not be appended to the Record", cause: err}
	}
	return nil
}

// Active is the active version of the tenant's policy as policy_id@version, or "" when the policy has none. The tenant is also bound by the login, so
// a read of another tenant's policy through one's own login finds nothing.
func Active(ctx context.Context, q Queryer, tenantID, policyID string) (string, error) {
	if _, ok := ctx.Deadline(); !ok {
		return "", errors.New(errPrefix + "the context needs a deadline")
	}
	if !tenantRe.MatchString(tenantID) || !policyIDRe.MatchString(policyID) {
		return "", fmt.Errorf("%w: a tenant or policy ID is outside its pattern", ErrRequest)
	}
	var v string
	err := q.QueryRow(ctx, `SELECT version FROM policy_publication WHERE tenant_id = $1 AND policy_id = $2 ORDER BY version_key DESC LIMIT 1`, tenantID, policyID).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", &storeError{text: errPrefix + "the active version could not be read", cause: err}
	}
	return policyID + "@" + v, nil
}

// Offered is the active version of a policy as the operations path sees it, before or after it publishes.
type Offered struct {
	Policy       string // policy_id@version, or "" when the policy has no version
	DocumentHash string // "" for a publication made before hashes were kept (migration 0035)
}

// ActiveForOperator is the active version of the policy and its document hash, read by the tenant's admin login through policy_active_t (migration 0078): that login reads no table, and the
// function answers for its own tenant only. It is the publish command's read; Trust and Execution read with Active and Published.
func ActiveForOperator(ctx context.Context, q Queryer, policyID string) (Offered, error) {
	if _, ok := ctx.Deadline(); !ok {
		return Offered{}, errors.New(errPrefix + "the context needs a deadline")
	}
	if !policyIDRe.MatchString(policyID) {
		return Offered{}, fmt.Errorf("%w: a policy ID is outside its pattern", ErrRequest)
	}
	var version string
	var hash *string
	err := q.QueryRow(ctx, `SELECT version, document_hash FROM policy_active_t($1)`, policyID).Scan(&version, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return Offered{}, nil
	}
	if err != nil {
		return Offered{}, &storeError{text: errPrefix + "the active version could not be read", cause: err}
	}
	o := Offered{Policy: policyID + "@" + version}
	if hash != nil {
		o.DocumentHash = *hash
	}
	return o, nil
}

func underscored(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c == '.' {
			b[i] = '_'
		}
	}
	return string(b)
}
