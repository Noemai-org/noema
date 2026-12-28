package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/inputgateway"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/resume"
)

// followups.go is a plain-text message on a conversation that already exists (INP-01, A1973; REQ-INP-004, REQ-INT-004; INV-03, INV-07, INV-12). It says two things and decides nothing else:
// where the message is recorded (Bind) and whether the investigation is free to take it (Take). An investigation that waits for the person, or for a time, takes the message as the next version of
// its intent. One that sent a write, was handed off or has ended is never changed: the message starts a new investigation that links it. One that is being evaluated at this moment takes nothing:
// the caller is told to try again, so a message never reaches into a run.

var (
	errFollowBusy = errors.New("cmd/core: the investigation is being evaluated now, so it cannot take the message yet")
	errFollowRow  = errors.New("cmd/core: the investigation of the message cannot be read")
)

// takes are the states in which an investigation is free to take a message, with the state it moves to for it (transitions.yaml). DORMANT moves by its own command, a resume.
var takes = map[orchestrator.State]orchestrator.State{
	"AWAITING_CLARIFICATION": "INTERPRETING", "DORMANT": "INTERPRETING", "AWAITING_CONFIRMATION": "EVALUATING", "WAITING": "EVALUATING",
}

// running are the states of an investigation that a run holds.
var running = map[orchestrator.State]bool{"RECEIVED": true, "INTERPRETING": true, "EVALUATING": true, "PLANNED": true}

// followUps is the follow-up of every tenant. in is the continuation of an answer: the same row, chain, timer and clock.
type followUps struct {
	in        *answerContinuation
	resolvers func(tenantID string) (resume.Resolver, error)
	runner    followRunner
}

// followRunner is the write runner's part of a follow-up.
type followRunner interface {
	answerRunner
	ContinueWithMessage(ctx context.Context, s orchestrator.Session, t orchestrator.Turn, inv orchestrator.Investigation, priorRef string) (orchestrator.Result, error)
}

// Bind implements inputgateway.Bind. A conversation that is not this session's own is inputgateway.ErrNoConversation, whatever the cause, and another person's is a SECURITY_EVENT (the resolver).
func (f *followUps) Bind(ctx context.Context, id inputgateway.Identity, ref string) (string, error) {
	prior, _, err := f.open(ctx, id, ref)
	switch {
	case errors.Is(err, resume.ErrTerminal):
		return "", nil
	case errors.Is(err, resume.ErrNotFound):
		return f.withoutIntent(ctx, id, ref)
	case err != nil:
		return "", err
	}
	if err := f.catchUp(ctx, id.TenantID, id.PrincipalID, ref, prior.CorrelationID); err != nil {
		return "", err
	}
	w, err := f.own(ctx, id.TenantID, id.PrincipalID, prior.CorrelationID)
	if err != nil {
		return "", err
	}
	free, err := f.free(ctx, id.TenantID, prior.CorrelationID, w.Investigation.State)
	if err != nil || !free {
		return "", err
	}
	return prior.CorrelationID, nil
}

// open resolves the conversation for the session that sends the message, with the reader of its tenant.
func (f *followUps) open(ctx context.Context, id inputgateway.Identity, ref string) (intentstore.Admitted, resume.Reader, error) {
	r, err := f.resolvers(id.TenantID)
	if err != nil {
		return intentstore.Admitted{}, nil, err
	}
	principalType, ok := session.PrincipalTypeOf(string(session.RoleEndUser)) // the route is an end user's only
	if !ok || id.PrincipalKind != chain.StoredKind(principalType) {
		return intentstore.Admitted{}, nil, inputgateway.ErrNoConversation
	}
	prior, err := r.Open(ctx, understanding.Session{TenantID: id.TenantID, PrincipalID: id.PrincipalID, AuthnRef: id.SessionID, PrincipalType: principalType, AssertedBy: id.AssertedBy}, id.PrincipalKind+":"+id.PrincipalID, ref)
	return prior, r.Reader, err
}

// withoutIntent is a conversation the resolver has no admitted intent for: this person's own whose first message was not understood is continued in a new one; everything else is not found.
func (f *followUps) withoutIntent(ctx context.Context, id inputgateway.Identity, ref string) (string, error) {
	corr, ok := chainOfInvestigation(ref)
	if !ok {
		return "", inputgateway.ErrNoConversation
	}
	w, err := tenantWaiting{rec: f.in.stores}.WaitingOf(ctx, id.TenantID, corr)
	if errors.Is(err, investigations.ErrNoInvestigation) || (err == nil && w.Session.PrincipalID != id.PrincipalID) {
		return "", inputgateway.ErrNoConversation
	}
	if err != nil {
		return "", err
	}
	if running[w.Investigation.State] {
		if err := f.in.stopped(ctx, id.TenantID, corr); errors.Is(err, errAnswerInFlight) {
			return "", errFollowBusy
		} else if err != nil {
			return "", err
		}
	}
	return "", nil
}

// free says whether an investigation in this state takes the message itself (true) or the message starts a new one (false). A write that was sent is never changed, in any state (INV-07).
func (f *followUps) free(ctx context.Context, tenantID, corr string, state orchestrator.State) (bool, error) {
	_, waits := takes[state]
	if !waits && !running[state] {
		return false, nil
	}
	err := f.in.stopped(ctx, tenantID, corr)
	switch {
	case errors.Is(err, slotanswer.ErrSuperseded):
		return false, nil // a grant was spent: the write is sent or on its way
	case waits && (err == nil || errors.Is(err, errAnswerInFlight)):
		return true, nil // nobody runs an investigation that waits
	case errors.Is(err, errAnswerInFlight):
		return false, errFollowBusy
	}
	return false, err // the run that held it ended without a result: a person or recovery has it, and the message starts again
}

// taken is an investigation held for one message.
type taken struct {
	inv      orchestrator.Investigation
	priorRef string
	saved    bool // the message is already the latest version: a run that stopped after the save goes on from it
}

// catchUp applies what the clock has already decided about the conversation's question. A tenant whose packs state no times asks none (A814), so nothing is due there; a question that waits there
// all the same has no time to be judged by, and the error stays.
func (f *followUps) catchUp(ctx context.Context, tenantID, principalID, investigationID, correlationID string) error {
	err := f.in.lapses.CatchUp(ctx, tenantID, investigationID)
	if !errors.Is(err, errNoLapses) {
		return err
	}
	w, rerr := f.own(ctx, tenantID, principalID, correlationID)
	if rerr != nil {
		return rerr
	}
	if w.Investigation.State == "AWAITING_CLARIFICATION" || w.Investigation.State == "DORMANT" {
		return err
	}
	return nil
}

// Take holds the investigation for the message, once: the row moves on the version read here, so of two messages, or a message and an answer or a confirmation, exactly one gets it (REQ-STM-001).
// none is a message that was taken before. ErrConversationMoved is a conversation that went on without it.
func (f *followUps) Take(ctx context.Context, s orchestrator.Session, t orchestrator.Turn, objectRef string) (held taken, none bool, err error) {
	r, err := f.resolvers(s.TenantID)
	if err != nil {
		return taken{}, false, err
	}
	prior, err := r.Reader.Latest(ctx, t.CorrelationID)
	if err != nil {
		return taken{}, false, fmt.Errorf("%w: %w", errFollowRow, err)
	}
	if err := f.catchUp(ctx, s.TenantID, s.PrincipalID, t.InvestigationID, t.CorrelationID); err != nil {
		return taken{}, false, err
	}
	w, err := f.own(ctx, s.TenantID, s.PrincipalID, t.CorrelationID)
	if err != nil {
		return taken{}, false, err
	}
	inv, ref := w.Investigation, intentRefOf(prior)
	if rawRefOf(prior.JSON) == objectRef {
		if inv.State == "AWAITING_CLARIFICATION" { // it was an answer (AMB-03): a run that stopped between the save and its first move goes on, one that asked again is done
			done, err := slotanswer.RecordedSets{Chain: f.in.rows}.Decided(ctx, s.TenantID, t.CorrelationID, prior.IntentID, prior.Version)
			return taken{inv: inv, priorRef: ref, saved: true}, done, err
		}
		if inv.State != "INTERPRETING" && inv.State != "EVALUATING" {
			return taken{}, true, nil // it was taken, and what came of it is on the Record
		}
		if err := f.in.stopped(ctx, s.TenantID, t.CorrelationID); err != nil {
			return taken{}, errors.Is(err, slotanswer.ErrSuperseded), notSuperseded(err)
		}
		return taken{inv: inv, priorRef: ref, saved: true}, false, nil
	}
	free, err := f.free(ctx, s.TenantID, t.CorrelationID, inv.State)
	if err != nil {
		return taken{}, false, err
	}
	if !free {
		return taken{}, false, inputgateway.ErrConversationMoved
	}
	if held, answers, err := f.asAnswer(ctx, s, t, objectRef, w, prior); answers || err != nil {
		return held, false, err
	}
	next, err := f.move(ctx, s, inv, prior)
	return taken{inv: next, priorRef: ref}, false, err
}

func notSuperseded(err error) error {
	if errors.Is(err, slotanswer.ErrSuperseded) {
		return nil
	}
	return err
}

// move takes the row to the state the message needs, or fails with orchestrator.ErrStaleVersion when something else moved it first.
func (f *followUps) move(ctx context.Context, s orchestrator.Session, inv orchestrator.Investigation, prior intentstore.Admitted) (orchestrator.Investigation, error) {
	store, err := f.in.stores.For(s.TenantID)
	if err != nil {
		return inv, err
	}
	if inv.State == "DORMANT" {
		actor, err := answerActor(understanding.Session{TenantID: s.TenantID, PrincipalID: s.PrincipalID, AuthnRef: s.AuthnRef, PrincipalType: s.PrincipalType, AssertedBy: s.AssertedBy})
		if err != nil {
			return inv, err
		}
		return store.Resume(ctx, s, f.in.machine, inv, actor, prior.IntentID, prior.Version)
	}
	next, ch, err := f.in.machine.Apply(inv, orchestrator.Command{To: takes[inv.State], ExpectedVersion: inv.Version})
	if err != nil {
		return inv, err
	}
	if err := store.AppendChange(ctx, s, ch); err != nil {
		return inv, err
	}
	return next, nil
}

// Run runs a held message to its end.
func (f *followUps) Run(ctx context.Context, s orchestrator.Session, t orchestrator.Turn, held taken) error {
	if held.saved {
		_, err := f.runner.ContinueAfterAnswer(ctx, s, t, held.inv, held.priorRef)
		return err
	}
	_, err := f.runner.ContinueWithMessage(ctx, s, t, held.inv, held.priorRef)
	return err
}

// own reads the investigation of a chain and refuses another person's.
func (f *followUps) own(ctx context.Context, tenantID, principalID, corr string) (investigations.Waiting, error) {
	w, err := tenantWaiting{rec: f.in.stores}.WaitingOf(ctx, tenantID, corr)
	if err != nil {
		return investigations.Waiting{}, err
	}
	if w.Session.PrincipalID != principalID {
		return investigations.Waiting{}, inputgateway.ErrNoConversation
	}
	return w, nil
}

// chainOfInvestigation is the chain correlation id of an investigation id (A234).
func chainOfInvestigation(id string) (string, bool) {
	const prefix = "inv_"
	if len(id) <= len(prefix) || id[:len(prefix)] != prefix {
		return "", false
	}
	corr := "corr_" + id[len(prefix):]
	back, err := investigationIDOf(corr)
	return corr, err == nil && back == id
}

func intentRefOf(a intentstore.Admitted) string { return fmt.Sprintf("%s@%d", a.IntentID, a.Version) }

// rawRefOf is the recorded input a stored version was made from, or "" when it names none.
func rawRefOf(doc []byte) string {
	var d struct {
		Source struct {
			RawRef string `json:"raw_ref"`
		} `json:"source"`
	}
	if json.Unmarshal(doc, &d) != nil {
		return ""
	}
	return d.Source.RawRef
}

// tenantPriors gives the Interpreter port the version a follow-up follows, read with the tenant's own login.
type tenantPriors map[string]resume.Resolver

func (p tenantPriors) PriorOf(ctx context.Context, s orchestrator.Session, correlationID string) (intentstore.Admitted, error) {
	r, ok := p[s.TenantID]
	if !ok {
		return intentstore.Admitted{}, ErrNoInterpreterForTenant
	}
	return r.Reader.Latest(ctx, correlationID)
}

// buildFollowUps puts the follow-up in front of the gateway and its workers. A part that is missing leaves the route without it, and the gap is named.
func buildFollowUps(c Components, svc *gatewayService, runner *orchestrator.WriteRunner) (Components, []string) {
	if svc == nil || svc.Gateway == nil || c.Messages == nil {
		return c, nil
	}
	in, ok := c.Messages.Options.(*answerContinuation)
	if _, unbuilt := c.Messages.Options.(optionAnswers); !ok && !unbuilt {
		return c, nil // as buildAnswerContinuation: the route has no option handlers to continue from
	}
	if !ok || runner == nil || svc.starter == nil {
		return c, []string{followUpGap}
	}
	f := &followUps{in: in, resolvers: c.Understanding.ResumeResolver, runner: runner}
	svc.starter.follow = f
	svc.Gateway.SetBind(f.Bind)
	svc.Gateway.SetPackOf(f.packOf(c.Understanding.Packs))
	routed := *c.Messages
	routed.FollowUps = svc.Gateway
	c.Messages = &routed
	return c, nil
}

// followUpGap is what /readyz says when a plain message on an existing conversation cannot be taken.
const followUpGap = "messages: a plain message does not continue its conversation"

// followJob is a held message on its way to a worker: ready gives the held investigation, or is closed when it was not taken.
type followJob struct{ ready chan taken }

// startFollowUp is the Start of a follow-up: it gets a place in the queue first, then holds the investigation, so a message is never taken that nothing will run.
func (s *turnStarter) startFollowUp(ctx context.Context, sess orchestrator.Session, t inputgateway.Turn, turn orchestrator.Turn) error {
	if s.follow == nil {
		return errors.New("cmd/core: a follow-up cannot be taken: the continuation is not built")
	}
	turn.Follows = true
	job := startJob{key: t.TenantID + "/" + t.Input.EventID, session: sess, turn: turn, follow: &followJob{ready: make(chan taken, 1)}}
	taken, err := s.enqueue(job)
	if err != nil || !taken {
		return err
	}
	defer close(job.follow.ready)
	ctx, cancel := context.WithTimeout(ctx, s.cfg.Start)
	defer cancel()
	held, none, err := s.follow.Take(ctx, sess, turn, t.Input.ObjectRef)
	if err != nil || none {
		return err
	}
	job.follow.ready <- held
	return nil
}

// runFollowUp waits for the message to be held, which the start timeout bounds, and runs it.
func (s *turnStarter) runFollowUp(ctx context.Context, j startJob) error {
	select {
	case held, ok := <-j.follow.ready:
		if !ok {
			return nil // it was refused, and the caller was told
		}
		return s.follow.Run(ctx, j.session, j.turn, held)
	case <-ctx.Done():
		return ctx.Err()
	}
}
