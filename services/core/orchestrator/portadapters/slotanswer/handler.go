// Package slotanswer is the handler of a SLOT answer (A563, A586, A591, A743, A786; REQ-AMB-001, REQ-AMB-004; INV-02, INV-12; AGENT-09): the customer was asked for the value of one slot
// (a CLARIFY of SLOT mode) and answers in plain text. EL's route (POST /v1/conversations/{conversation_ref}/messages, a message that carries a clarification_id) calls Answer; nothing
// here is HTTP.
//
// May import: understanding, orchestrator/portadapters/trustpg2 (the question's type), the standard library.
//
// Must never: trust the text (it is untrusted data that only supplies a slot value, A591; the Interpreter port turns it into a typed value and the gate judges the slot's name and type);
// take a tenant or a principal from the request (they are the session's, INV-12); answer a question of another tenant or another principal; overwrite a slot the intent holds; run
// after the question expired; run twice for one question.
package slotanswer

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// Typed refusals. Each is a fixed text that names no identifier and no answer (AGENT-13).
var (
	// ErrNotBuilt is the red stub's answer.
	ErrNotBuilt = errors.New("slotanswer: not built")
	// ErrIncomplete is returned for a handler with a port missing, a session that is not valid, a context with no deadline, or an answer that is empty or too long.
	ErrIncomplete = errors.New("slotanswer: the answer cannot be handled as given")
	// ErrNotFound is returned for a question that does not exist for the session's tenant and principal: unknown, another tenant's and another principal's are the same answer.
	ErrNotFound = errors.New("slotanswer: no such question")
	// ErrNotSlotQuestion is returned when the question is not a SLOT question (an OPTIONS or ATTRIBUTE question is answered by option_id, not by text).
	ErrNotSlotQuestion = errors.New("slotanswer: the question is not answered by text")
	// ErrExpired is returned when the question has expired (A591).
	ErrExpired = errors.New("slotanswer: the question has expired")
	// ErrSuperseded is returned when the intent is no longer the one the question was asked about: the question was answered already (a question is used once, A591), or the intent moved.
	ErrSuperseded = errors.New("slotanswer: the question was answered or the intent has moved")
	// ErrAnswerRejected is returned when the answer did not give a value the gate admits: nothing is saved.
	ErrAnswerRejected = errors.New("slotanswer: the answer is not a value the gate admits")
)

// Questions finds the open question a clarification id names, for one tenant (trustpg2.Clarifications).
type Questions interface {
	ByID(ctx context.Context, tenantID, clarificationID string) (trustpg2.Asked, bool, error)
}

// Interpreter turns the untrusted text of an answer into the typed value of one slot, as the slot's JSON object. It is the model service's schema-bound call; its output is data, and the
// gate judges it. A failure is no value.
type Interpreter interface {
	SlotValue(ctx context.Context, s understanding.Session, slot, text string) (json.RawMessage, error)
}

// Prior is the stored latest version of an intent, as the Trust login of the session's tenant reads it.
type Prior struct {
	Intent     understanding.AdmittedIntent
	IntentNode string
	SubjectRef string
	Epoch      int
}

// Intents reads the latest version of an intent and saves the next one (intentstore: the event and the row in one transaction).
type Intents interface {
	Latest(ctx context.Context, tenantID, intentID string) (Prior, bool, error)
	SaveNext(ctx context.Context, s understanding.Session, prior Prior, next understanding.AdmittedIntent) error
}

// Gate is the second schema gate (understanding.Gate).
type Gate interface {
	Admit(raw []byte, s understanding.Session, correlationID string) (understanding.Admission, error)
}

// Intake re-runs Trust over the intent reference "<intent id>@<version>" and returns the outcome name.
type Intake interface {
	Reevaluate(ctx context.Context, s understanding.Session, intentRef string) (string, error)
}

// Clock is the writer's clock.
type Clock interface{ Now() time.Time }

// Handler answers SLOT questions. MaxTextBytes is the bound of an answer, from configuration (AGENT-16): zero refuses every answer.
type Handler struct {
	Questions    Questions
	Interpreter  Interpreter
	Intents      Intents
	Gate         Gate
	Intake       Intake
	Clock        Clock
	MaxTextBytes int
}

// Result is what the answer led to: the new intent reference and the outcome of Trust's new evaluation.
type Result struct {
	IntentRef string
	Outcome   string
}

// Answer handles one SLOT answer. Red stub: not built.
func (h Handler) Answer(ctx context.Context, s understanding.Session, clarificationID, text string) (Result, error) {
	return Result{}, ErrNotBuilt
}
