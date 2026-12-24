package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// wire_events_answer.go serves the answer an explanation was recorded with (A1957; REQ-API-001, REQ-UI-001; INV-21): as the stream's `answer` event and as `last_answer` of GET /v1/investigations/{id}, so a
// page that is loaded again shows the same words. It is read from the Record as it was stored; nothing is rendered, worded or judged here.

const (
	evtRendered      = "EXPLANATION_RENDERED"
	evtBlocked       = "EXPLANATION_BLOCKED"
	explainerEmitter = "core-explainer"
)

// answerRow is one recorded explanation that carries an answer.
type answerRow struct {
	eventID string
	at      contracts.CommonV1Timestamp
	answer  explanation.Answer
}

// readAnswer reads the answer of an EXPLANATION_RENDERED row. A row without one gives nil; one that is not the explainer's or not of the contract's shape is an error, never a part of an answer.
func readAnswer(r chain.Row) (*answerRow, error) {
	var p struct {
		Answer json.RawMessage `json:"answer"`
	}
	bad := errors.New("cmd/core: a recorded answer cannot be read")
	if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil {
		return nil, bad
	}
	if len(p.Answer) == 0 {
		return nil, nil
	}
	out := answerRow{eventID: r.EventID}
	var body struct {
		At string `json:"at"`
	}
	if r.WrittenBy != explainerEmitter || json.Unmarshal(p.Answer, &out.answer) != nil || json.Unmarshal([]byte(r.Body), &body) != nil || !utcInstant.MatchString(body.At) {
		return nil, bad
	}
	out.at = contracts.CommonV1Timestamp(canonicalInstant(body.At))
	return &out, nil
}

// currentAnswer is the event id of the explanation whose answer still stands, or "": the last explanation of the correlation, unless the person's next message made a newer version of the request.
func currentAnswer(rows []chain.Row, corr string) string {
	current := ""
	for _, r := range rows {
		if r.CorrelationID != corr {
			continue
		}
		switch r.EventType {
		case evtRendered:
			current = r.EventID
		case evtBlocked, evtAdmitted:
			current = ""
		}
	}
	return current
}

// AnswerReader is the optional second face of an InvestigationReader: the answer that stands for an investigation Read found for the caller. nil and no error: there is none.
type AnswerReader interface {
	LastAnswer(ctx context.Context, tenant, id string) (*explanation.Answer, error)
}

// answeringReader adds the recorded answer to the investigation store's reader.
type answeringReader struct {
	InvestigationReader
	read    chainReader
	timeout time.Duration
}

func (a answeringReader) LastAnswer(ctx context.Context, tenant, id string) (*explanation.Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	rows, err := a.read(ctx, tenant)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.EventType != evtChange || r.ObjectRef != id {
			continue
		}
		current := currentAnswer(rows, r.CorrelationID)
		for _, e := range rows {
			if current != "" && e.EventID == current {
				got, err := readAnswer(e)
				if err != nil || got == nil {
					return nil, err
				}
				return &got.answer, nil
			}
		}
		return nil, nil
	}
	return nil, nil
}

var _ interface {
	InvestigationReader
	AnswerReader
} = answeringReader{}

// withAnswers lets the investigation route serve the recorded answer. With no Record reader the route answers the stage alone, as before.
func withAnswers(env Env, r InvestigationReader, records reconstruct.TenantDBs) (InvestigationReader, error) {
	if records == nil {
		return r, nil
	}
	timeout, err := parseReadTimeout(env)
	if err != nil {
		return nil, err
	}
	return answeringReader{InvestigationReader: r, read: readVerifiedChain(records), timeout: timeout}, nil
}

// lastAnswer is the answer to show with the stage. An investigation still under way has none to look for: the Record is read only once a person can have been answered.
func lastAnswer(ctx context.Context, r InvestigationReader, tenant, id string, state orchestrator.State) (*explanation.Answer, error) {
	with, ok := r.(AnswerReader)
	if !ok || !answerStates[state] {
		return nil, nil
	}
	return with.LastAnswer(ctx, tenant, id)
}

// answerStates are the states in which an explanation may have been given: it was completed, refused or handed to a person (A1974).
var answerStates = map[orchestrator.State]bool{"COMPLETED": true, "REJECTED": true, "ESCALATING": true, "ESCALATED": true}
