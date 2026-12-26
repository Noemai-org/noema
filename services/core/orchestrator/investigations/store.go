// Package investigations stores the investigation projection of PERD 28.2 (STM-01 slice 2): one row per investigation, unique per recorded input, moved by a
// compare-and-swap on its version in the same transaction that appends the Record event INVESTIGATION_STATE_CHANGED (the Record comes first, PERD 32.4, EC-E16).
//
// May import: the standard library, pgx, internal packages, orchestrator, record/chain, edge/session (the role constants only, A1072).
//
// Must never: decide a state (the machine does), take a tenant from anything but the login (the database binds it), or write a row without its Record event.
package investigations

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	rollbackTimeout = 5 * time.Second // the bound of a rollback after a failure, on its own deadline: the request's may be spent
	errPrefix       = "investigations: "
	emitter         = "core-workflows" // the orchestrator's Record identity (migration 0004)
	eventType       = "INVESTIGATION_STATE_CHANGED"
)

var (
	// ErrRequest marks a request that cannot be honoured; nothing was written.
	ErrRequest = errors.New(errPrefix + "the request is not valid")
	// ErrNoRecordedInput marks an input the Record does not confirm as an INPUT_RECEIVED of this tenant, principal and correlation: no investigation is made for it.
	ErrNoRecordedInput = errors.New(errPrefix + "the Record does not confirm this input")
	// ErrNoInvestigation: there is no such investigation for this tenant; another tenant's is not told apart from none.
	ErrNoInvestigation = errors.New(errPrefix + "no such investigation")
)

// Inputs confirms, against the Record, that the INPUT_RECEIVED event a Start names exists and belongs to this session and correlation (A161, A169). A nil return is the
// confirmation; any error means the input is not confirmed.
type Inputs interface {
	Confirm(ctx context.Context, sess orchestrator.Session, ref, correlationID string) error
}

// Recorded is what the Record holds for one event, as a Lookuper returns it.
type Recorded struct{ EventType, TenantID, PrincipalID, CorrelationID string }

// Lookuper reads one event of a tenant's Record by ID (record/admission.Reader, through a thin adapter in the composition root).
type Lookuper interface {
	Lookup(ctx context.Context, tenantID, eventID string) (Recorded, error)
}

// ConfirmWith turns a Lookuper into Inputs: the event must exist and be an INPUT_RECEIVED of the session's tenant and principal and the request's correlation.
func ConfirmWith(l Lookuper) Inputs { return lookupInputs{l: l, eventType: "INPUT_RECEIVED"} }

// ConfirmProposalWith is ConfirmWith for Mode 2 (BEN-39 P6b, A1490 D3): the event must be a PROPOSAL_RECEIVED of the session's tenant and principal and the
// request's correlation. Neither confirmation takes the other's event, and a PROPOSAL_DEDUPLICATED never starts an investigation.
func ConfirmProposalWith(l Lookuper) Inputs {
	return lookupInputs{l: l, eventType: "PROPOSAL_RECEIVED"}
}

type lookupInputs struct {
	l         Lookuper
	eventType string
}

func (c lookupInputs) Confirm(ctx context.Context, sess orchestrator.Session, ref, correlationID string) error {
	r, err := c.l.Lookup(ctx, sess.TenantID, ref)
	if err != nil {
		return fmt.Errorf("%w: lookup: %w", ErrNoRecordedInput, err)
	}
	if r.EventType != c.eventType || r.TenantID != sess.TenantID || r.PrincipalID == "" || r.PrincipalID != sess.PrincipalID || r.CorrelationID != correlationID {
		return ErrNoRecordedInput
	}
	return nil
}

var (
	tenantRe        = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	investigationRe = regexp.MustCompile(`\Ainv_[0-9A-Za-z]{2,32}\z`)
	correlationRe   = regexp.MustCompile(`\Acorr_[0-9A-Za-z]{2,32}\z`)
	recordedRe      = regexp.MustCompile(`\Arecev_[0-9A-Za-z]{2,32}\z`)
	authnRefRe      = regexp.MustCompile(`\Ases_[0-9A-Za-z]{2,32}\z`) // the SessionId of contracts/schemas/common.v1.json
	issuerRe        = regexp.MustCompile(`\A[a-z][a-z0-9_-]*\z`)      // the contract's asserted_by pattern (ruling A163), the same as migration 0039's CHECK
)

// Pool starts the transactions of the orchestrator's login. Its connections authenticate as the tenant's own orchestrator login, so the database, not this
// package, decides which tenant's rows they can see and write (row-level security with FORCE, migration 0025).
type Pool interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

// Store is the investigation store. Appender writes the Record event in the store's transaction.
type Store struct {
	Pool     Pool
	Appender *chain.Appender
	Inputs   Inputs // required: Start makes an investigation only for an input the Record confirms
}

// StartRequest names a new investigation for one recorded INPUT_RECEIVED (A161).
type StartRequest struct {
	InvestigationID  string // proposed; the row of an earlier Start for the same input keeps its own
	CorrelationID    string
	InputReceivedRef string // the Record event ID the input gateway wrote
}

func needDeadline(ctx context.Context) error {
	if _, ok := ctx.Deadline(); !ok {
		return errors.New(errPrefix + "the context needs a deadline")
	}
	return nil
}

func (s *Store) ready() error {
	if s == nil || s.Pool == nil || s.Appender == nil || s.Inputs == nil {
		return fmt.Errorf("%w: the store is not configured", ErrRequest)
	}
	return nil
}

// roles are the four roles of A1; a session names exactly one. They are the edge's own constants, so the store spells none (A1072); their values are what migration 0036's CHECK on
// principal_role lists, which role_check_test.go reads.
var roles = map[string]bool{string(session.RoleEndUser): true, string(session.RoleOps): true, string(session.RoleApprover): true, string(session.RoleAudit): true}

// checkVerified is checkSession plus what a NEW row must carry (migration 0036): the role of the verified session and the reference of the session; and, when the session carries one, a verified
// issuer in its form (migration 0039; an absent issuer is allowed and stored as NULL). Nothing of a request is read.
func checkVerified(sess orchestrator.Session) error {
	if err := checkSession(sess); err != nil {
		return err
	}
	if !roles[sess.Role] || !authnRefRe.MatchString(sess.AuthnRef) {
		return fmt.Errorf("%w: the session has no valid role and authn reference", ErrRequest)
	}
	if sess.AssertedBy != "" && !issuerRe.MatchString(sess.AssertedBy) {
		return fmt.Errorf("%w: the session's verified issuer is outside its form", ErrRequest) // an empty issuer is stored as NULL, never replaced by a value (A584)
	}
	return nil
}

func checkSession(sess orchestrator.Session) error {
	if !tenantRe.MatchString(sess.TenantID) || sess.PrincipalID == "" {
		return fmt.Errorf("%w: the session has no valid tenant and principal", ErrRequest)
	}
	return nil
}

// Start makes the investigation of a recorded input, or finds the one an earlier Start made (idempotent per tenant and input, noema#477). created is true only for
// the call that made the row. The role and the authn reference written are those of the verified session the caller passes (INV-12; A441): sess.Role, sess.AuthnRef and, when it carries one, sess.AssertedBy (the verified issuer, migration 0039), which the
// edge's session middleware produced. StartRequest carries neither, so no request value can reach the columns. A repeat Start keeps the first row's. The returned Investigation carries the state and version the row has now; a caller that finds a version above 0 must not run it again.
func (s *Store) Start(ctx context.Context, sess orchestrator.Session, r StartRequest) (orchestrator.Investigation, bool, error) {
	if err := needDeadline(ctx); err != nil {
		return orchestrator.Investigation{}, false, err
	}
	if err := s.ready(); err != nil {
		return orchestrator.Investigation{}, false, err
	}
	if err := checkVerified(sess); err != nil {
		return orchestrator.Investigation{}, false, err
	}
	if !investigationRe.MatchString(r.InvestigationID) || !correlationRe.MatchString(r.CorrelationID) || !recordedRe.MatchString(r.InputReceivedRef) {
		return orchestrator.Investigation{}, false, fmt.Errorf("%w: an investigation, correlation or recorded-input reference is outside its pattern", ErrRequest)
	}
	if err := s.Inputs.Confirm(ctx, sess, r.InputReceivedRef, r.CorrelationID); err != nil {
		if errors.Is(err, ErrNoRecordedInput) {
			return orchestrator.Investigation{}, false, err
		}
		return orchestrator.Investigation{}, false, fmt.Errorf("%w: %w", ErrNoRecordedInput, err)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return orchestrator.Investigation{}, false, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	var inv orchestrator.Investigation
	var state, corr string
	var principal string
	err = tx.QueryRow(ctx, `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref, asserted_by)
		VALUES ($1, $2, $3, $4, 'RECEIVED', 0, $5, $6, $7, NULLIF($8, '')) ON CONFLICT ON CONSTRAINT investigation_one_per_input DO NOTHING
		RETURNING investigation_id, state, state_version, correlation_id, principal_ref`, sess.TenantID, r.InvestigationID, r.InputReceivedRef, r.CorrelationID, sess.PrincipalID, sess.Role, sess.AuthnRef, sess.AssertedBy).Scan(&inv.ID, &state, &inv.Version, &corr, &principal)
	created := err == nil
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `SELECT investigation_id, state, state_version, correlation_id, principal_ref FROM investigation WHERE tenant_id = $1 AND input_received_ref = $2`,
			sess.TenantID, r.InputReceivedRef).Scan(&inv.ID, &state, &inv.Version, &corr, &principal)
	}
	if err != nil {
		return orchestrator.Investigation{}, false, fmt.Errorf("%sstart: %w", errPrefix, err)
	}
	if corr != r.CorrelationID {
		return orchestrator.Investigation{}, false, fmt.Errorf("%w: the recorded input already belongs to another correlation", ErrRequest)
	}
	if principal != sess.PrincipalID {
		return orchestrator.Investigation{}, false, fmt.Errorf("%w: the recorded input already belongs to another principal's investigation", ErrRequest)
	}
	if err := tx.Commit(ctx); err != nil {
		return orchestrator.Investigation{}, false, fmt.Errorf("%scommit: %w", errPrefix, err)
	}
	inv.State = orchestrator.State(state)
	return inv, created, nil
}

// AppendChange is the orchestrator.Recorder: in one transaction it locks the investigation's row, refuses (ErrStaleVersion) a change made against another state or
// version than the row's own, appends INVESTIGATION_STATE_CHANGED as core-workflows, and only then moves the row, comparing and swapping on the version the caller
// read. If any step fails the transaction rolls back and neither the event nor the move remains.
func (s *Store) AppendChange(ctx context.Context, sess orchestrator.Session, ch orchestrator.Change) error {
	if err := needDeadline(ctx); err != nil {
		return err
	}
	if err := s.ready(); err != nil {
		return err
	}
	if err := checkSession(sess); err != nil {
		return err
	}
	if !investigationRe.MatchString(ch.ID) || ch.FromVersion < 0 || ch.ToVersion != ch.FromVersion+1 || ch.From == "" || ch.To == "" {
		return fmt.Errorf("%w: a change names an investigation, two states and the next version", ErrRequest)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	var corr, state string
	var version int64
	err = tx.QueryRow(ctx, `SELECT correlation_id, state, state_version FROM investigation WHERE tenant_id = $1 AND investigation_id = $2 FOR UPDATE`,
		sess.TenantID, ch.ID).Scan(&corr, &state, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: no such investigation for this tenant", ErrRequest)
	}
	if err != nil {
		return fmt.Errorf("%sread: %w", errPrefix, err)
	}
	if version != ch.FromVersion || state != string(ch.From) {
		return fmt.Errorf("%w: the row is %s at version %d", orchestrator.ErrStaleVersion, state, version)
	}
	if _, err := s.Appender.Append(ctx, tx, chain.Event{TenantID: sess.TenantID, CorrelationID: corr, WrittenBy: emitter, Actor: emitter, EventType: eventType, ObjectRef: ch.ID,
		Payload: map[string]any{"investigation_id": ch.ID, "from": string(ch.From), "to": string(ch.To), "from_version": ch.FromVersion, "to_version": ch.ToVersion}}); err != nil {
		return fmt.Errorf("%sappend %s: %w", errPrefix, eventType, err)
	}
	tag, err := tx.Exec(ctx, `UPDATE investigation SET state = $1, state_version = $2, updated_at = now() WHERE tenant_id = $3 AND investigation_id = $4 AND state_version = $5`,
		string(ch.To), ch.ToVersion, sess.TenantID, ch.ID, ch.FromVersion)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23000" {
		return fmt.Errorf("%w: the database refused the move: %s", orchestrator.ErrStaleVersion, pe.Message)
	}
	if err != nil {
		return fmt.Errorf("%smove: %w", errPrefix, err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("%w: the row moved first", orchestrator.ErrStaleVersion)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%scommit: %w", errPrefix, err)
	}
	return nil
}

// rollback ends a transaction that did not commit. A rollback after a commit is a no-op, so its error is not actionable.
func rollback(ctx context.Context, tx pgx.Tx) {
	c, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
	defer cancel()
	_ = tx.Rollback(c)
}

// PrincipalOf is the principal that started the investigation (migration 0029; A243): the read-only fact a route needs to refuse another principal's request for it. An
// investigation of another tenant, or none, is ErrNoInvestigation: the two are not told apart.
func (s *Store) PrincipalOf(ctx context.Context, sess orchestrator.Session, investigationID string) (string, error) {
	if err := needDeadline(ctx); err != nil {
		return "", err
	}
	if err := s.ready(); err != nil {
		return "", err
	}
	if err := checkSession(sess); err != nil {
		return "", err
	}
	if !investigationRe.MatchString(investigationID) {
		return "", fmt.Errorf("%w: an investigation is outside its pattern", ErrRequest)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return "", fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	var principal string
	err = tx.QueryRow(ctx, `SELECT principal_ref FROM investigation WHERE tenant_id = $1 AND investigation_id = $2`, sess.TenantID, investigationID).Scan(&principal)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNoInvestigation
	}
	if err != nil {
		return "", fmt.Errorf("%sread: %w", errPrefix, err)
	}
	return principal, nil
}

// Snapshot is what Read returns: the state and the principal of one investigation, as the row holds them. A row from before migration 0029 holds an empty principal.
type Snapshot struct {
	State     orchestrator.State
	Principal string
	// Version and CorrelationID are the row's own (RCV-06, gap 4): the end of an escalation case moves the row by a change made against this version, for this correlation only.
	Version       int64
	CorrelationID string
}

// Read is the read-only method of the investigation route (A243): the state and the principal of one investigation of the session's tenant, in a read-only transaction. It
// says what the row says and does not decide who may see it: the caller compares the principal with the authenticated session's. An investigation of another tenant, or none,
// is ErrNoInvestigation: the two are not told apart. The session must name a principal, but the principal never selects the row.
func (s *Store) Read(ctx context.Context, sess orchestrator.Session, investigationID string) (Snapshot, error) {
	if err := needDeadline(ctx); err != nil {
		return Snapshot{}, err
	}
	if err := s.ready(); err != nil {
		return Snapshot{}, err
	}
	if err := checkSession(sess); err != nil {
		return Snapshot{}, err
	}
	if !investigationRe.MatchString(investigationID) {
		return Snapshot{}, fmt.Errorf("%w: an investigation is outside its pattern", ErrRequest)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return Snapshot{}, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	var state, principal, corr string
	var version int64
	err = tx.QueryRow(ctx, `SELECT state, principal_ref, state_version, correlation_id FROM investigation WHERE tenant_id = $1 AND investigation_id = $2`, sess.TenantID, investigationID).
		Scan(&state, &principal, &version, &corr)
	if errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, ErrNoInvestigation
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("%sread: %w", errPrefix, err)
	}
	return Snapshot{State: orchestrator.State(state), Principal: principal, Version: version, CorrelationID: corr}, nil
}

// ErrNoRecordedSession marks an investigation whose row carries no principal role and authn reference (a row from before migration 0036): recovery refuses it.
var ErrNoRecordedSession = errors.New(errPrefix + "the investigation records no session")

// RecordedSession is the session facts the row holds, written at creation from the verified session (migrations 0036 and 0039). AssertedBy is the verified issuer; it is empty when the
// row holds none (a row from before 0039, or a Start whose session carried none): the store says what the row says and never fills it in (A584). Whether recovery refuses such a row is PR B of A592.
type RecordedSession struct{ PrincipalID, PrincipalRole, AuthnRef, AssertedBy string }

// SessionOf is the read path for recovery (noema#789; A441): the principal, the role and the authn reference the row holds, which Start wrote from the verified session. It says what the
// row says and decides nothing. An investigation of another tenant, or none, is ErrNoInvestigation: the two are not told apart. A row from before migration 0036 holds NULL in both
// columns and is ErrNoRecordedSession: recovery has no session to build from it and refuses. The caller's session names the tenant; its role and principal never select the row.
func (s *Store) SessionOf(ctx context.Context, sess orchestrator.Session, investigationID string) (RecordedSession, error) {
	if err := needDeadline(ctx); err != nil {
		return RecordedSession{}, err
	}
	if err := s.ready(); err != nil {
		return RecordedSession{}, err
	}
	if err := checkSession(sess); err != nil {
		return RecordedSession{}, err
	}
	if !investigationRe.MatchString(investigationID) {
		return RecordedSession{}, fmt.Errorf("%w: an investigation is outside its pattern", ErrRequest)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return RecordedSession{}, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	var principal string
	var role, ref, issuer *string
	err = tx.QueryRow(ctx, `SELECT principal_ref, principal_role, authn_ref, asserted_by FROM investigation WHERE tenant_id = $1 AND investigation_id = $2`, sess.TenantID, investigationID).Scan(&principal, &role, &ref, &issuer)
	if errors.Is(err, pgx.ErrNoRows) {
		return RecordedSession{}, ErrNoInvestigation
	}
	if err != nil {
		return RecordedSession{}, fmt.Errorf("%sread: %w", errPrefix, err)
	}
	if role == nil || ref == nil || principal == "" {
		return RecordedSession{}, ErrNoRecordedSession
	}
	rs := RecordedSession{PrincipalID: principal, PrincipalRole: *role, AuthnRef: *ref}
	if issuer != nil {
		rs.AssertedBy = *issuer
	}
	return rs, nil
}
