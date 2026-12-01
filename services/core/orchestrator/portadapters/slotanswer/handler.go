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
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// Typed refusals. Each is a fixed text that names no identifier and no answer (AGENT-13).
var (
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

// Prior is the stored latest version of an intent, as the Trust login of the session's tenant reads it. AnsweredBy is the id of the clarification whose answer created this version, read
// from the CLARIFICATION_ANSWERED event the version was saved with; it is empty for a version no answer created (A806).
type Prior struct {
	Intent     understanding.AdmittedIntent
	IntentNode string
	SubjectRef string
	Epoch      int
	AnsweredBy string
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

var clarificationIDRe = regexp.MustCompile(`\Aclr_[0-9A-Za-z]{2,32}\z`)

// Answer handles one SLOT answer, for the session's own tenant and principal. The order is the safety of it: the request is checked (nothing is called for a bad one); the question is
// found for the tenant; it must be a SLOT question that has not expired; the intent must be the principal's and still the version the question was asked about (a question is used once: once
// the answer is saved the latest version moves on, so a second answer finds the intent superseded); only then the Interpreter is asked, with the untrusted text; the core builds v(N+1)
// from the stored intent (understanding.SupersedeWithSlot, which never overwrites a slot the intent holds); the gate admits it or the answer is rejected and nothing is saved; the
// next version is saved; Trust runs again over it (A743). A failure after the save reports the error and the saved intent stays: a retry then finds the intent superseded and cannot answer
// twice.
func (h Handler) Answer(ctx context.Context, s understanding.Session, clarificationID, text string) (Result, error) {
	if h.Questions == nil || h.Interpreter == nil || h.Intents == nil || h.Gate == nil || h.Intake == nil || h.Clock == nil || h.MaxTextBytes <= 0 || !s.Valid() ||
		!clarificationIDRe.MatchString(clarificationID) || strings.TrimSpace(text) == "" || len(text) > h.MaxTextBytes {
		return Result{}, ErrIncomplete
	}
	if _, ok := ctx.Deadline(); !ok {
		return Result{}, ErrIncomplete
	}
	q, found, err := h.Questions.ByID(ctx, s.TenantID, clarificationID)
	if err != nil {
		return Result{}, fmt.Errorf("slotanswer: read the question: %w", err)
	}
	if !found {
		return Result{}, ErrNotFound
	}
	if q.Mode != string(contracts.ClarificationV1ModeSLOT) {
		return Result{}, ErrNotSlotQuestion
	}
	now := h.Clock.Now()
	if !now.Before(q.ExpiresAt) {
		return Result{}, ErrExpired
	}
	prior, ok, err := h.Intents.Latest(ctx, s.TenantID, q.IntentID)
	if err != nil {
		return Result{}, fmt.Errorf("slotanswer: read the intent: %w", err)
	}
	if !ok || prior.Intent.Object().Principal.PrincipalId != contracts.CommonV1PrincipalId(s.PrincipalID) {
		return Result{}, ErrNotFound // another principal's question is not found, never "refused": it reveals nothing (A590, INV-12)
	}
	if prior.Intent.Hash() != q.IntentHash {
		return Result{}, ErrSuperseded
	}
	value, err := h.Interpreter.SlotValue(ctx, s, q.Slot, text)
	if err != nil {
		return Result{}, fmt.Errorf("slotanswer: interpret the answer: %w", err)
	}
	doc, err := understanding.SupersedeWithSlot(prior.Intent, q.Slot, value, now)
	if err != nil {
		if errors.Is(err, understanding.ErrSlotAlreadySet) {
			return Result{}, ErrSuperseded
		}
		return Result{}, fmt.Errorf("%w: %w", ErrAnswerRejected, err)
	}
	adm, err := h.Gate.Admit(doc, s, string(prior.Intent.Object().CorrelationId))
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrAnswerRejected, err)
	}
	if err := h.Intents.SaveNext(ctx, s, prior, adm.Intent); err != nil {
		return Result{}, fmt.Errorf("slotanswer: save the next version: %w", err)
	}
	o := adm.Intent.Object()
	ref := fmt.Sprintf("%s@%d", o.IntentId, o.Version)
	outcome, err := h.Intake.Reevaluate(ctx, s, ref)
	if err != nil {
		return Result{IntentRef: ref}, fmt.Errorf("slotanswer: re-run Trust: %w", err)
	}
	return Result{IntentRef: ref, Outcome: outcome}, nil
}
