package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

// answer_resume.go: what an answer does to the investigation that waits for it (AMB-05; REQ-AMB-006, US-11, EC-T06; INV-06, INV-12, INV-30). The option handler (AMB-03) binds the answer, saves
// the next version or finds the options stale, and then has the evaluation run again. Here that evaluation is the write runner's: the investigation moves by the transition table, all evidence is
// read again after the move, and Trust's decision takes its arrow. An investigation that went DORMANT is resumed first, on the Record, and its old options never stand.

var (
	errAnswerInFlight = errors.New("cmd/core: the investigation is being evaluated now")
	errAnswerContext  = errors.New("cmd/core: an event of the investigation has no readable time")
)

// answerText is the turn text of a continuation: the runner requires one and never reads it; the answer itself is in the saved version.
const answerText = "answer"

// answerRunner is the write runner's ContinueAfterAnswer.
type answerRunner interface {
	ContinueAfterAnswer(ctx context.Context, s orchestrator.Session, t orchestrator.Turn, inv orchestrator.Investigation, intentRef string) (orchestrator.Result, error)
}

// answerContinuation is the OptionAnswerer of the composed core: the handler of the session's tenant, between the state of the investigation and the runner.
type answerContinuation struct {
	handlers optionAnswers
	stores   *orchestratorRecorder
	lapses   *clarificationLapses
	rows     slotanswer.ChainRows
	admit    orchestrator.Admissions
	runner   answerRunner
	machine  *orchestrator.Machine
	clock    clock.Clock
	run      time.Duration // how long one evaluation may take: one whose last event is older has ended
}

var _ OptionAnswerer = (*answerContinuation)(nil)

// Answer takes the answer only for an investigation that waits for one (open). Once started, the work is not stopped by a client that hangs up: a write may be under way.
func (a *answerContinuation) Answer(ctx context.Context, s understanding.Session, clarificationID, optionID string) (slotanswer.Result, error) {
	until, ok := ctx.Deadline()
	if !ok || !s.Valid() {
		return slotanswer.Result{}, slotanswer.ErrIncomplete
	}
	ctx, cancel := context.WithDeadline(context.WithoutCancel(ctx), until)
	defer cancel()
	held, err := a.open(ctx, s, clarificationID)
	if err != nil {
		return slotanswer.Result{}, err
	}
	res, err := held.handler.Answer(ctx, s, clarificationID, optionID)
	return res, taken409(err)
}

// taken409 is the error of an answer: when a message or a lapse took the investigation first, the question can no longer be answered (INP-01).
func taken409(err error) error {
	if errors.Is(err, intentstore.ErrMoved) {
		return slotanswer.ErrSuperseded
	}
	return err
}

// heldQuestion is a question whose investigation may take an answer now, with the tenant's handler bound to the investigation as it was read.
type heldQuestion struct {
	handler  slotanswer.OptionHandler
	question trustpg2.Asked
	found    investigations.Waiting
}

// open finds the question and its investigation. The question names the investigation, never the request; another principal's is "no such question" and nothing is done to it (INV-12). Every lapse that
// is due is applied first, so an answer after the pack's expiry is refused even when no timer ran.
func (a *answerContinuation) open(ctx context.Context, s understanding.Session, clarificationID string) (heldQuestion, error) {
	h, ok := a.handlers[s.TenantID]
	if !ok {
		return heldQuestion{}, errAnswerTenant
	}
	q, found, err := h.Questions.ByID(ctx, s.TenantID, clarificationID)
	if errors.Is(err, trustpg2.ErrRequestForm) {
		return heldQuestion{}, slotanswer.ErrIncomplete
	}
	if err != nil {
		return heldQuestion{}, err
	}
	if !found {
		return heldQuestion{}, slotanswer.ErrNotFound
	}
	waiting := tenantWaiting{rec: a.stores}
	w, err := waiting.WaitingOf(ctx, s.TenantID, q.CorrelationID)
	if err != nil {
		return heldQuestion{}, err
	}
	if w.Session.PrincipalID != s.PrincipalID {
		return heldQuestion{}, slotanswer.ErrNotFound
	}
	if err := a.lapses.CatchUp(ctx, s.TenantID, w.Investigation.ID); err != nil {
		return heldQuestion{}, err
	}
	if w, err = waiting.WaitingOf(ctx, s.TenantID, q.CorrelationID); err != nil {
		return heldQuestion{}, err
	}
	switch w.Investigation.State {
	case "AWAITING_CLARIFICATION":
	case "DORMANT":
		h.Sets = lapsedSets{h.Sets}
	case "INTERPRETING", "EVALUATING":
		if err := a.stopped(ctx, s.TenantID, q.CorrelationID); err != nil {
			return heldQuestion{}, err
		}
	case "EXPIRED":
		return heldQuestion{}, slotanswer.ErrExpired
	default:
		return heldQuestion{}, slotanswer.ErrSuperseded // the investigation went on without this answer, or ended
	}
	h.Intake = answerIntake{a: a, correlation: q.CorrelationID, found: w}
	if h.Intents, err = heldAt(h.Intents, w.Investigation.Version, w.Session.AuthnRef != s.AuthnRef); err != nil {
		return heldQuestion{}, err
	}
	return heldQuestion{handler: h, question: q, found: w}, nil
}

// heldSaver saves an answer only while the investigation is where the answer found it, and records the resume when another session of the person answers (US-11).
type heldSaver struct {
	*intentstore.Store
	version int64
	resumed bool
}

func (h heldSaver) SaveAnswering(ctx context.Context, actor string, a intentstore.Admitted, ans intentstore.Answered) (intentstore.Ref, error) {
	ans.StateVersion, ans.Resumed = h.version, h.resumed
	return h.Store.SaveAnswering(ctx, actor, a, ans)
}

// heldAt binds the handler's saver to the version of the investigation that was read; resumed says that the session is not the one the investigation holds.
func heldAt(in slotanswer.Intents, version int64, resumed bool) (slotanswer.Intents, error) {
	stored, ok := in.(slotanswer.StoredIntents)
	if !ok {
		return nil, slotanswer.ErrIncomplete
	}
	saver, ok := stored.Saver.(*intentstore.Store)
	if !ok || version < 1 {
		return nil, slotanswer.ErrIncomplete
	}
	stored.Saver = heldSaver{saver, version, resumed}
	return stored, nil
}

// stopped is nil when the evaluation that has the investigation has ended without a result (a crash), so the same answer may run it again. One that may still run is errAnswerInFlight, and one that
// spent a grant is not an answer's to repeat: recovery and a person have it (INV-07).
func (a *answerContinuation) stopped(ctx context.Context, tenantID, correlationID string) error {
	return runStopped(ctx, a.rows, a.clock.Now(), a.run, tenantID, correlationID)
}

// runStopped judges a run by the last thing it recorded. A notice is recorded by the inbox and not by a run, so it is no sign that one goes on (OUT-04).
func runStopped(ctx context.Context, chainRows slotanswer.ChainRows, now time.Time, run time.Duration, tenantID, correlationID string) error {
	rows, err := chainRows.Chain(ctx, tenantID)
	if err != nil {
		return err
	}
	return stoppedIn(rows, now, run, correlationID)
}

// stoppedIn is runStopped over a Record that was read.
func stoppedIn(rows []chain.Row, now time.Time, run time.Duration, correlationID string) error {
	var last time.Time
	for _, r := range rows {
		if r.CorrelationID != correlationID {
			continue
		}
		if r.EventType == "GRANT_SPENT" || r.EventType == "DISPATCH_ATTEMPTED" {
			return slotanswer.ErrSuperseded
		}
		if r.EventType == "INBOUND_EVENT_RECEIVED" {
			continue
		}
		var b struct {
			At time.Time `json:"at"`
		}
		if json.Unmarshal([]byte(r.Body), &b) != nil || b.At.IsZero() {
			return errAnswerContext
		}
		last = b.At
	}
	if last.IsZero() {
		return errAnswerContext
	}
	if now.Before(last.Add(run)) {
		return errAnswerInFlight
	}
	return nil
}

// lapsedSets is the candidate sets of an investigation that went DORMANT: whatever was offered has lapsed, so the set is resolved again and the person chooses from the new one (REQ-AMB-006).
type lapsedSets struct{ slotanswer.CandidateSets }

func (l lapsedSets) Of(ctx context.Context, tenantID string, q trustpg2.Asked) (slotanswer.RecordedSet, error) {
	set, err := l.CandidateSets.Of(ctx, tenantID, q)
	set.Lapsed = true
	return set, err
}

// answerIntake is the handler's Intake: it runs the investigation on over the version named. The outcome it gives is the state the investigation reached.
type answerIntake struct {
	a           *answerContinuation
	correlation string
	found       investigations.Waiting // as the gate read it: a move made since then, by another answer or a lapse, refuses this one (the row's version is compared at the first move)
}

var _ slotanswer.Intake = answerIntake{}

// Reevaluate resumes a DORMANT investigation, then has the runner continue it, as the session that answered (EC-T06): its tenant, principal and authentication, and the end user's role alone.
func (i answerIntake) Reevaluate(ctx context.Context, s understanding.Session, intentRef string) (string, error) {
	role, ok := answerRole(s)
	if !ok {
		return "", errAnswerActor
	}
	os := orchestrator.Session{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Role: role, AuthnRef: s.AuthnRef, PrincipalType: s.PrincipalType, AssertedBy: s.AssertedBy}
	store, err := i.a.stores.For(s.TenantID)
	if err != nil {
		return "", err
	}
	adm, err := i.a.admit.Lookup(ctx, os, i.found.InputReceivedRef)
	if err != nil {
		return "", err
	}
	inv := i.found.Investigation
	if inv.State == "DORMANT" {
		if inv, err = i.resume(ctx, store, os, s, inv, intentRef); err != nil {
			return "", err
		}
	}
	t := orchestrator.Turn{InvestigationID: inv.ID, CorrelationID: i.correlation, Text: answerText, InputReceivedRef: i.found.InputReceivedRef, RequestID: adm.RequestID}
	res, err := i.a.runner.ContinueAfterAnswer(ctx, os, t, inv, intentRef)
	return string(res.Investigation.State), err
}

func (i answerIntake) resume(ctx context.Context, store *investigations.Store, os orchestrator.Session, s understanding.Session, inv orchestrator.Investigation, intentRef string) (orchestrator.Investigation, error) {
	intentID, version, err := contracts.ParseIntentRef(intentRef)
	if err != nil {
		return inv, err
	}
	actor, err := answerActor(s)
	if err != nil {
		return inv, err
	}
	return store.Resume(ctx, os, i.a.machine, inv, actor, intentID, version)
}

// answersGap is what /readyz says when an answer cannot move its investigation: the route then only has Trust decide again, as AMB-03 left it.
const answersGap = "messages: an answer does not continue its investigation"

// slotAnswersGap is what /readyz says when a question about a missing part cannot be answered in words.
const slotAnswersGap = "messages: a question about a missing part takes no text"

// buildAnswerContinuation puts the continuation in front of the messages route's option handlers. With no route there is nothing to continue; with a route and a part missing the gap is named.
func buildAnswerContinuation(c Components, rec *orchestratorRecorder, runner *orchestrator.WriteRunner) (Components, []string, error) {
	if c.Messages == nil {
		return c, nil, nil
	}
	handlers, ok := c.Messages.Options.(optionAnswers)
	if !ok {
		return c, nil, nil // the route has no option handlers to continue from
	}
	if rec == nil || runner == nil || c.Messages.lapses == nil || c.Records == nil || c.Ports.Admissions == nil {
		return c, []string{answersGap}, nil
	}
	table, err := orchestrator.LoadTable()
	if err != nil {
		return c, nil, err
	}
	routed := *c.Messages
	options := &answerContinuation{handlers: handlers, stores: rec, lapses: c.Messages.lapses, rows: tenantChain{records: c.Records}, admit: c.Ports.Admissions, runner: runner,
		machine: &orchestrator.Machine{Table: table}, clock: c.Messages.Clock, run: c.Messages.Timeout}
	routed.Options = options
	var gaps []string
	if c.Understanding.compile == nil || c.Understanding.Packs == nil {
		gaps = []string{slotAnswersGap}
	} else {
		routed.Answers = &slotContinuation{in: options, packs: c.Understanding.Packs, compile: c.Understanding.compile}
	}
	c.Messages = &routed
	return c, gaps, nil
}
