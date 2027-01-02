package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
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
	ResumeProposal(ctx context.Context, s orchestrator.Session, t orchestrator.ProposalTurn, inv orchestrator.Investigation, decided func()) (orchestrator.Result, error)
}

// runHold is the per-proposal run hold (proposalgateway.RecordJournal.Hold): a session advisory lock that a run holds while it runs, so a run in this or any
// other process is never made twice, and a run that died (its session with it) leaves the proposal free to resume. Another holder is proposalgateway.ErrInFlight.
type runHold interface {
	Hold(ctx context.Context, tenantID, key string) (func(), error)
}

// journalRunHold is the run hold over the proposal journal's hold (A1727 made Hold return a proposalgateway.Held): the run writes nothing through it, so only
// its Release is used.
type journalRunHold struct {
	j *proposalgateway.RecordJournal
}

func (h journalRunHold) Hold(ctx context.Context, tenantID, key string) (func(), error) {
	held, err := h.j.Hold(ctx, tenantID, key)
	if err != nil {
		return nil, err
	}
	return held.Release, nil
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
	clk     clock.Clock   // the status's reading time: a grant that expired unspent is NOT_EXECUTED (Q7)
	bound   time.Duration // the start setting (NOEMA_INVESTIGATION_START_TIMEOUT_MS): it bounds the store call and the Record read
}

var _ proposalgateway.Runner = (*proposalRuns)(nil)

// newProposalRuns refuses a composition with a member missing. stores is the tenants' proposal stores, never the Mode 1 stores.
func newProposalRuns(starter *turnStarter, stores startStores, runner proposalTurnRunner, rows proposalRows, hold runHold, clk clock.Clock, bound time.Duration) (*proposalRuns, error) {
	if starter == nil || stores == nil || runner == nil || rows == nil || hold == nil || clk == nil || bound <= 0 {
		return nil, errors.New("cmd/core: the proposal runs need the pool, the proposal stores, the runner, the Record reader, the run hold, the clock and the start setting")
	}
	return &proposalRuns{starter: starter, stores: stores, runner: runner, rows: rows, hold: hold, clk: clk, bound: bound}, nil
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

// Run starts the proposal's run and answers RECEIVED. An investigation that has moved is read from the Record: one past RECEIVED is answered as it is and never
// run again; one the Record still shows as RECEIVED (no decision) is a run that stopped, or one still running, and is handed to the pool, where the run hold
// tells them apart (A1679: a stuck RECEIVED resolves on the retry; item 7).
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
		view, err := p.State(ctx, a, q.CorrelationID, q.ProposalID)
		if err != nil || view.Progress != contracts.ProposalReplyV1ProposalProgressRECEIVED {
			return view, err // it has moved past RECEIVED: a run is never made twice
		}
	}
	turn := orchestrator.ProposalTurn{InvestigationID: invID, CorrelationID: q.CorrelationID, ProposalReceivedRef: q.ProposalReceivedRef, RequestID: q.RequestID, IntentRef: q.IntentRef}
	job := startJob{key: sess.TenantID + "/" + q.ProposalReceivedRef, session: sess, turn: orchestrator.Turn{InvestigationID: invID, CorrelationID: q.CorrelationID},
		do: func(rctx context.Context) error { return p.resume(rctx, sess, turn, inv) }}
	if err := p.starter.submit(job); err != nil {
		return proposalgateway.View{}, err
	}
	return proposalgateway.View{Progress: contracts.ProposalReplyV1ProposalProgressRECEIVED}, nil
}

// resume is one run of the pool. It takes the proposal's run hold first: another holder is a live run, here or in another process, and nothing is done. Under
// the hold the Record is read again, and a proposal it shows decided is not evaluated again; otherwise the run resumes from the stored state inv, whose moves are
// made against its version. The hold is released once Trust's decision is recorded (A1727: no pooled connection is held for the whole run; a later run reads the
// decision on the Record and does nothing, and the grant is single use), or when the run ends before that; a process that dies releases it with its session.
func (p *proposalRuns) resume(ctx context.Context, sess orchestrator.Session, turn orchestrator.ProposalTurn, inv orchestrator.Investigation) error {
	hctx, cancel := context.WithTimeout(ctx, p.bound)
	release, err := p.hold.Hold(hctx, sess.TenantID, "run|"+turn.ProposalReceivedRef)
	cancel()
	if errors.Is(err, proposalgateway.ErrInFlight) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cmd/core: the proposal's run hold: %w", err)
	}
	release = sync.OnceFunc(release)
	defer release()
	rctx, cancel := context.WithTimeout(ctx, p.bound)
	rows, err := p.rows.Rows(rctx, sess.TenantID, turn.CorrelationID)
	cancel()
	if err != nil {
		return err
	}
	view, err := proposalView(rows, p.clk.Now())
	if err != nil {
		return err
	}
	if view.Progress != contracts.ProposalReplyV1ProposalProgressRECEIVED {
		return nil // decided: one decision per proposal
	}
	_, err = p.runner.ResumeProposal(ctx, sess, turn, inv, release) // A1727: the hold ends once Trust's decision is recorded, not with the run
	return err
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
	return proposalView(rows, p.clk.Now())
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
	return verifiedCorrelation(tenantID, correlationID, all)
}

// verifiedCorrelation verifies the tenant's whole chain from genesis and keeps the rows of one correlation, in chain order: what a status poll reads is what was verified.
func verifiedCorrelation(tenantID, correlationID string, all []chain.Row) ([]chain.Row, error) {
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
