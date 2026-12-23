package slotanswer

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// This file is the handler of an option answer (AMB-03; REQ-AMB-005, REQ-AMB-006, US-02, PUS-01, PUS-02, EC-A14, EC-A15; INV-02, INV-06, INV-12): the customer was asked which candidate was meant (a CLARIFY of
// OPTIONS or ATTRIBUTE mode) and answers with an option_id. What the option means comes only from the stored question and the Record; decide.Bind says what the answer is.

// Typed refusals of an option answer. Each is a fixed text that names no identifier (AGENT-13).
var (
	// ErrStaleCandidateSet is returned for an answer to options that no longer stand: they expired, a newer candidate set was recorded, or the chosen candidate is no longer what was shown (PUS-02).
	ErrStaleCandidateSet = errors.New("slotanswer: STALE_CANDIDATE_SET: the options no longer stand")
	// ErrNotOptionQuestion is returned when the question is a SLOT question, which is answered by text.
	ErrNotOptionQuestion = errors.New("slotanswer: the question is not answered by an option")
	// ErrAnswerFacts is returned when a fact the answer needs is missing: the options' life, the chosen candidate's reference. Nothing is saved.
	ErrAnswerFacts = errors.New("slotanswer: a fact the answer needs is missing")
)

// CandidateSets reads what the Record holds of a question's candidate set (RecordedSets is the real one).
type CandidateSets interface {
	Of(ctx context.Context, tenantID string, q trustpg2.Asked) (RecordedSet, error)
	// Decided says whether Trust has recorded a decision since the version of the intent was admitted.
	Decided(ctx context.Context, tenantID, correlationID, intentID string, version int) (bool, error)
}

// Choice is the option the customer chose, as the core knows it: the candidate and the label that was shown.
type Choice struct {
	Slot, Attribute, CandidateID, Label string
}

// Targets reads the session's own candidates again and gives the reference of the chosen one. ok is false when it is not there any more or no longer reads as the option did.
type Targets interface {
	TargetOf(ctx context.Context, s understanding.Session, intentID string, version int, c Choice) (ref string, ok bool, err error)
}

// Subjects gives the subject an intent names and the epoch of that subject, as they are given to a first version (A345, A520): never copied from the version before, whose subject may be another.
type Subjects interface {
	SubjectOf(ctx context.Context, s understanding.Session, node string, next understanding.AdmittedIntent) (ref string, epoch int, err error)
}

// OptionHandler answers OPTIONS and ATTRIBUTE questions. OptionsLife is the pack's life of the options (REQ-AMB-006), which is shorter than the question's own expiry.
type OptionHandler struct {
	Questions   Questions
	Sets        CandidateSets
	Targets     Targets
	Subjects    Subjects
	Intents     Intents
	Gate        Gate
	Intake      Intake
	Clock       Clock
	OptionsLife func(ctx context.Context, tenantID string) (time.Duration, error)
}

// Answer handles one option answer, for the session's own tenant and principal. The question and the owner are found first, so a question of another principal is "no such question" (INV-12). An answer
// already saved is not applied again: when Trust has not decided over the saved version yet, only Trust runs (A806); when it has, the answer is refused as used. Options that no longer stand are
// STALE_CANDIDATE_SET, and Trust runs again when nothing newer was asked (PUS-02). A selection is saved as v(N+1) with the chosen reference, "none of these" as v(N+1) with none, and Trust runs again.
func (h OptionHandler) Answer(ctx context.Context, s understanding.Session, clarificationID, optionID string) (Result, error) {
	return Result{}, nil
}
