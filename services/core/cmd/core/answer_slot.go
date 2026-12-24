package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/platform/namedref"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

// answer_slot.go is a person's own words as the answer to a question about one missing part (INP-01, A1971, A563, A591; REQ-AMB-001; INV-02, INV-12; AGENT-09): "When did it happen?" and a line of text.
// The text is compiled as a turn of its own and only the asked slot is taken from the proposal; the gate judges it, the stored intent gets that one value and Trust decides again.

// answerIsMessageError is a text about a slot the intent already holds: it corrects what was said, so it is a message on that conversation (a new version, A1973), never a value put over another.
type answerIsMessageError struct{ conversation string }

func (answerIsMessageError) Error() string {
	return "cmd/core: the answer changes what was said, so it is a message"
}

// slotContinuation is the SlotAnswerer of the composed core, over the continuation of an option answer: the same question, row, timer and runner.
type slotContinuation struct {
	in      *answerContinuation
	packs   *packRegistry
	compile interpreter.Compiler
}

var _ SlotAnswerer = (*slotContinuation)(nil)

func (a *slotContinuation) Answer(ctx context.Context, s understanding.Session, clarificationID, text string) (slotanswer.Result, error) {
	until, ok := ctx.Deadline()
	if !ok || !s.Valid() {
		return slotanswer.Result{}, slotanswer.ErrIncomplete
	}
	ctx, cancel := context.WithDeadline(context.WithoutCancel(ctx), until)
	defer cancel()
	held, err := a.in.open(ctx, s, clarificationID)
	if err != nil {
		return slotanswer.Result{}, err
	}
	h := held.handler
	if offersOptions(held.question.Mode) {
		return held.inWords(ctx, s, text)
	}
	words := slotWords{a: a, held: held, requestID: orchestrator.TurnIDFrom(ctx)}
	res, err := slotanswer.Handler{Questions: h.Questions, Interpreter: words, Intents: h.Intents, Gate: h.Gate, Intake: h.Intake, Clock: h.Clock, MaxTextBytes: maxMessageBody}.Answer(ctx, s, clarificationID, text)
	return res, taken409(err)
}

// slotWords is the handler's Interpreter: the model service's compile, read for one slot.
type slotWords struct {
	a         *slotContinuation
	held      heldQuestion
	requestID string
}

// slotInput is canonical-input.v2 for the text of an answer.
type slotInput struct {
	SchemaVersion string `json:"schema_version"`
	RequestID     string `json:"request_id"`
	CorrelationID string `json:"correlation_id"`
	TenantID      string `json:"tenant_id"`
	SessionID     string `json:"session_id"`
	PrincipalRef  string `json:"principal_ref"`
	Channel       string `json:"channel"`
	Mode          string `json:"mode"`
	Text          string `json:"text"`
	ReceivedAt    string `json:"received_at"`
}

// SlotValue gives the asked slot of the compiled text. A text that gives no such value is refused, and nothing is saved: the person may try again.
func (w slotWords) SlotValue(ctx context.Context, s understanding.Session, slot, text string) (json.RawMessage, error) {
	q := w.held.question
	prior, ok, err := w.held.handler.Intents.Latest(ctx, s, q.IntentID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, slotanswer.ErrNotFound
	}
	if _, has := prior.Intent.Object().Slots[slot]; has {
		return nil, answerIsMessageError{conversation: w.held.found.Investigation.ID}
	}
	parts, ok := w.a.packs.PartsOf(s.TenantID, prior.IntentNode)
	if !ok {
		return nil, errors.New("cmd/core: the pack of the question is not loaded")
	}
	in, err := json.Marshal(slotInput{SchemaVersion: "2.0", RequestID: w.requestID, CorrelationID: q.CorrelationID, TenantID: s.TenantID, SessionID: s.AuthnRef, PrincipalRef: s.PrincipalID,
		Channel: "text", Mode: "MODE_1", Text: text, ReceivedAt: clockText(w.held.handler.Clock)})
	if err != nil {
		return nil, err
	}
	got, err := w.a.compile.Compile(ctx, understanding.CompileRequest{CanonicalInput: in, PackRef: parts.Ref})
	if err != nil {
		return nil, err
	}
	var doc struct {
		Slots map[string]json.RawMessage `json:"slots"`
	}
	if json.Unmarshal(got.IntentObject, &doc) != nil || len(doc.Slots[slot]) == 0 {
		return nil, slotanswer.ErrAnswerRejected
	}
	named, err := namedref.Parse(parts.Pack)
	if err != nil {
		return nil, err
	}
	if n, ok := named[prior.IntentNode]; ok && n.Name == slot {
		return n.Unnamed(doc.Slots[slot]), nil // the words of a reference are the core's to write (AMB-01)
	}
	return doc.Slots[slot], nil
}

func clockText(c slotanswer.Clock) string { return c.Now().UTC().Format(time.RFC3339) }
