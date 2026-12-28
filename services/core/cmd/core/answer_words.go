package main

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/inputgateway"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

// answer_words.go is a person's own words as the answer to "which one?" (AMB-03; REQ-AMB-005, US-02, US-11; INV-02, INV-06, INV-12): "The one ending 8372". The words are matched with the labels of the
// candidates the Record offered, never by a model, and a match is the choice of that option: the option handler takes it with all its rules, so there is one way to a settled reference. Words that
// name no single candidate choose nothing: they are a message like any other.

// offersOptions says whether a question of this mode is about candidates the person can choose from.
func offersOptions(mode string) bool {
	return mode == string(contracts.ClarificationV1ModeOPTIONS) || mode == string(contracts.ClarificationV1ModeATTRIBUTE)
}

// inWords takes the words of an answer that names its question (clarification_id and text).
func (h heldQuestion) inWords(ctx context.Context, s understanding.Session, text string) (slotanswer.Result, error) {
	option, ok, err := h.handler.Match(ctx, s, h.question.ClarificationID, text)
	if err != nil {
		return slotanswer.Result{}, err
	}
	if !ok {
		return slotanswer.Result{}, answerIsMessageError{conversation: h.found.Investigation.ID}
	}
	res, err := h.handler.Answer(ctx, s, h.question.ClarificationID, option)
	return res, taken409(err)
}

// savedAnswer is the handler's Intake for a message: it keeps the version to go on from, and the message's own worker runs it.
type savedAnswer struct{ ref string }

func (a *savedAnswer) Reevaluate(_ context.Context, _ understanding.Session, intentRef string) (string, error) {
	a.ref = intentRef
	return "", nil
}

// asAnswer takes a plain message as the answer to the question its investigation waits on, when its words name one of the offered candidates. The answer is saved here, against the investigation as it was
// read, so of two answers one is saved; what follows is the message's run. A message to options that expired has them resolved again and the person is asked anew, as for a chosen option (PUS-02).
// false is a message that answers nothing: it goes on as it did (INP-01).
func (f *followUps) asAnswer(ctx context.Context, s orchestrator.Session, t orchestrator.Turn, objectRef string, w investigations.Waiting, prior intentstore.Admitted) (taken, bool, error) {
	if w.Investigation.State != "AWAITING_CLARIFICATION" && w.Investigation.State != "DORMANT" {
		return taken{}, false, nil
	}
	question, fresh, err := f.waitsOn(ctx, s.TenantID, t)
	if err != nil || question == "" {
		return taken{}, false, err
	}
	who := understanding.Session{TenantID: s.TenantID, PrincipalID: s.PrincipalID, AuthnRef: s.AuthnRef, PrincipalType: s.PrincipalType, AssertedBy: s.AssertedBy}
	held, err := f.in.open(ctx, who, question)
	if err != nil {
		return taken{}, false, movedOn(err)
	}
	if !offersOptions(held.question.Mode) {
		return taken{}, false, nil
	}
	if held.question.IntentHash != prior.IntentHash { // an answer is saved and its run has not moved the investigation yet
		if err := f.in.stopped(ctx, s.TenantID, t.CorrelationID); errors.Is(err, errAnswerInFlight) {
			return taken{}, false, inputgateway.ErrConversationMoved
		} else if err != nil {
			return taken{}, false, err
		}
		return taken{}, false, nil
	}
	h, id := held.handler, held.question.ClarificationID
	option, ok, err := h.Match(ctx, who, id, t.Text)
	if err != nil || !ok {
		return taken{}, false, movedOn(err)
	}
	if !fresh { // the words were recorded before the question was asked: they answered an earlier one, and never select from options the person had not seen
		return taken{}, false, inputgateway.ErrConversationMoved
	}
	saved, resume := &savedAnswer{}, h.Intake.(answerIntake)
	h.Intake, h.Message = saved, objectRef
	if _, err := h.Answer(ctx, who, id, option); saved.ref == "" {
		if err == nil {
			err = errFollowRow
		}
		return taken{}, false, movedOn(err)
	}
	inv := held.found.Investigation
	if inv.State == "DORMANT" {
		store, err := f.in.stores.For(s.TenantID)
		if err != nil {
			return taken{}, false, err
		}
		if inv, err = resume.resume(ctx, store, s, who, inv, saved.ref); err != nil {
			return taken{}, false, err
		}
	}
	return taken{inv: inv, priorRef: saved.ref, saved: true}, true, nil
}

// waitsOn is the last question the Record holds for the conversation, and whether the message was recorded after it.
func (f *followUps) waitsOn(ctx context.Context, tenantID string, t orchestrator.Turn) (question string, fresh bool, err error) {
	rows, err := f.in.rows.Chain(ctx, tenantID)
	if err != nil {
		return "", false, err
	}
	var asked, said int64
	for _, r := range rows {
		switch {
		case r.CorrelationID != t.CorrelationID:
		case r.EventType == "CLARIFICATION_REQUESTED":
			question, asked = r.ObjectRef, r.Seq
		case r.EventID == t.InputReceivedRef:
			said = r.Seq
		}
	}
	if said == 0 {
		return "", false, errFollowRow // the message is recorded before anything runs
	}
	return question, said > asked, nil
}

// movedOn is the refusal of a message whose question was answered, replaced or closed between its reading and its saving. Any other error stays.
func movedOn(err error) error {
	if errors.Is(err, slotanswer.ErrSuperseded) || errors.Is(err, slotanswer.ErrStaleCandidateSet) || errors.Is(err, intentstore.ErrMoved) || errors.Is(err, slotanswer.ErrExpired) {
		return inputgateway.ErrConversationMoved
	}
	return err
}
