package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/proposalgateway"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// wire_proposals_run.go is the production Runner of the proposal gateway (BEN-39 P6b; REQ-API-001, REQ-INP-002, REQ-AUD-003; INV-12, INV-30, AGENT-10; A161 for
// Mode 2, A1490 D3). It does for an admitted proposal what turnStarter.Start does for an admitted Mode 1 turn: it makes (or finds) the investigation of the
// Record's PROPOSAL_RECEIVED through the tenant's proposal store (investigations.ConfirmProposalWith), as the verified agent session's principal with the
// end-user role, and hands RunProposal to the SAME one bounded pool, so Mode 2 adds no worker and no setting. The reply is RECEIVED at once; the agent reads
// the rest with GET /v1/proposals/{proposal_id}, whose state is read from the verified Record of the proposal's own correlation (proposalView).

// proposalTurnRunner is the run of one proposal from the state its investigation is in: orchestrator.WriteRunner.ResumeProposal.
type proposalTurnRunner interface {
	ResumeProposal(ctx context.Context, s orchestrator.Session, t orchestrator.ProposalTurn, inv orchestrator.Investigation) (orchestrator.Result, error)
}

// runHold is the per-proposal run hold (proposalgateway.RecordJournal.Hold): a session advisory lock that a run holds while it runs, so a run in this or any
// other process is never made twice, and a run that died (its session with it) leaves the proposal free to resume. Another holder is proposalgateway.ErrInFlight.
type runHold interface {
	Hold(ctx context.Context, tenantID, key string) (func(), error)
}

// proposalRows reads the verified rows of one correlation of one tenant's Record, in chain order.
type proposalRows interface {
	Rows(ctx context.Context, tenantID, correlationID string) ([]chain.Row, error)
}

var (
	runRecordedRe = regexp.MustCompile(`\Arecev_[0-9A-Za-z]{2,32}\z`)
	runRequestRe  = regexp.MustCompile(`\A[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\z`)
)

// proposalRuns implements proposalgateway.Runner.
type proposalRuns struct {
	starter *turnStarter
	stores  startStores
	runner  proposalTurnRunner
	rows    proposalRows
	hold    runHold
	bound   time.Duration // the start setting (NOEMA_INVESTIGATION_START_TIMEOUT_MS): it bounds the store call and the Record read
}

var _ proposalgateway.Runner = (*proposalRuns)(nil)

// newProposalRuns refuses a composition with a member missing. stores is the tenants' proposal stores, never the Mode 1 stores.
func newProposalRuns(starter *turnStarter, stores startStores, runner proposalTurnRunner, rows proposalRows, hold runHold, bound time.Duration) (*proposalRuns, error) {
	if starter == nil || stores == nil || runner == nil || rows == nil || bound <= 0 {
		return nil, errors.New("cmd/core: the proposal runs need the pool, the proposal stores, the runner, the Record reader and the start setting")
	}
	return &proposalRuns{starter: starter, stores: stores, runner: runner, rows: rows, hold: hold, bound: bound}, nil
}

// sessionOf is the orchestrator session of a verified agent session: the principal's, with the end-user role (the only principal an agent acts for, A1490), the
// verified reference and the verified issuer. Anything else is refused before any store is asked (INV-12, A584).
func sessionOf(a understanding.AgentSession) (orchestrator.Session, error) {
	principalType, ok := session.PrincipalTypeOf(string(session.RoleEndUser))
	switch {
	case !ok:
		return orchestrator.Session{}, fmt.Errorf("%w: the end-user role has no principal type", ErrStartTurn)
	case !a.Complete():
		return orchestrator.Session{}, fmt.Errorf("%w: the agent session is not complete", ErrStartTurn)
	case a.PrincipalType != principalType:
		return orchestrator.Session{}, fmt.Errorf("%w: an agent acts for an end user only", ErrStartTurn)
	case !startIssuerRe.MatchString(a.AssertedBy):
		return orchestrator.Session{}, fmt.Errorf("%w: the session has no valid verified issuer", ErrStartTurn)
	}
	return orchestrator.Session{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Role: string(session.RoleEndUser), AuthnRef: a.AuthnRef, PrincipalType: principalType,
		AssertedBy: a.AssertedBy}, nil
}

// Run starts the proposal's run and answers RECEIVED; an investigation that has already moved is not run again and its state is read instead.
func (p *proposalRuns) Run(ctx context.Context, a understanding.AgentSession, q proposalgateway.RunRequest) (proposalgateway.View, error) {
	sess, err := sessionOf(a)
	if err != nil {
		return proposalgateway.View{}, err
	}
	invID, err := investigationIDOf(q.CorrelationID)
	if err != nil {
		return proposalgateway.View{}, fmt.Errorf("%w: %w", ErrStartTurn, err)
	}
	if !runRecordedRe.MatchString(q.ProposalReceivedRef) || !runRequestRe.MatchString(q.RequestID) || !runIntentRef(q.IntentRef) {
		return proposalgateway.View{}, fmt.Errorf("%w: the run names no recorded proposal, request or intent", ErrStartTurn)
	}
	if p.starter.isClosed() {
		return proposalgateway.View{}, ErrStartClosed
	}
	store, err := p.stores.StarterFor(sess.TenantID)
	if err != nil {
		return proposalgateway.View{}, err
	}
	sctx, cancel := context.WithTimeout(ctx, p.bound)
	defer cancel()
	inv, _, err := store.Start(sctx, sess, investigations.StartRequest{InvestigationID: invID, CorrelationID: q.CorrelationID, InputReceivedRef: q.ProposalReceivedRef})
	if err != nil {
		return proposalgateway.View{}, fmt.Errorf("cmd/core: the proposal's investigation cannot be started: %w", err)
	}
	if inv.Version > 0 {
		return p.State(ctx, a, q.CorrelationID, q.ProposalID) // it has moved: a run is never made twice
	}
	turn := orchestrator.ProposalTurn{InvestigationID: invID, CorrelationID: q.CorrelationID, ProposalReceivedRef: q.ProposalReceivedRef, RequestID: q.RequestID, IntentRef: q.IntentRef}
	job := startJob{key: sess.TenantID + "/" + q.ProposalReceivedRef, session: sess, turn: orchestrator.Turn{InvestigationID: invID, CorrelationID: q.CorrelationID},
		do: func(rctx context.Context) error {
			_, err := p.runner.ResumeProposal(rctx, sess, turn, orchestrator.Investigation{ID: invID, State: "RECEIVED"})
			return err
		}}
	if err := p.starter.submit(job); err != nil {
		return proposalgateway.View{}, err
	}
	return proposalgateway.View{Progress: "RECEIVED"}, nil
}

// State reads the proposal's progress from the verified Record of its correlation, as the session's tenant. The gateway has already found the proposal for this
// tenant, principal and agent (Journal.Find), so the correlation is that proposal's own.
func (p *proposalRuns) State(ctx context.Context, a understanding.AgentSession, correlationID, _ string) (proposalgateway.View, error) {
	if _, err := investigationIDOf(correlationID); err != nil {
		return proposalgateway.View{}, fmt.Errorf("%w: %w", ErrStartTurn, err)
	}
	rctx, cancel := context.WithTimeout(ctx, p.bound)
	defer cancel()
	rows, err := p.rows.Rows(rctx, a.TenantID, correlationID)
	if err != nil {
		return proposalgateway.View{}, err
	}
	return proposalView(rows)
}

// recordRows is proposalRows over the Record reader's per-tenant record_read logins: one read-only REPEATABLE READ transaction reads the tenant's whole chain,
// verifies it from genesis and keeps the correlation's rows, as the reconstruction does (REQ-AUD-003), so what is read is what was verified.
type recordRows struct{ dbs reconstruct.TenantDBs }

func (r recordRows) Rows(ctx context.Context, tenantID, correlationID string) ([]chain.Row, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New("cmd/core: the Record read needs a deadline")
	}
	db, err := r.dbs.For(tenantID)
	if err != nil {
		return nil, err
	}
	tx, err := db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the Record read: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	all, err := chain.ReadChain(ctx, tx)
	if err != nil {
		return nil, err
	}
	if _, err := chain.VerifyRows(tenantID, all); err != nil {
		return nil, fmt.Errorf("cmd/core: the Record does not verify: %w", err)
	}
	var out []chain.Row
	for _, row := range all {
		if row.CorrelationID == correlationID {
			out = append(out, row)
		}
	}
	return out, nil
}

// runIntentRef is true for the reference of a proposal's intent: the contract's form, read by its one parser (contracts.ParseIntentRef, CON-08), at version 1 (A1490 D6).
func runIntentRef(ref string) bool {
	_, version, err := contracts.ParseIntentRef(ref)
	return err == nil && version == 1
}
