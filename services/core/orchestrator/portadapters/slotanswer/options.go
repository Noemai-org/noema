package slotanswer

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// This file is the handler of an option answer (AMB-03; REQ-AMB-005, REQ-AMB-006, US-02, PUS-01, PUS-02, EC-A14, EC-A15; INV-02, INV-06, INV-12): the person was asked which candidate was meant (a CLARIFY of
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

// Choice is the option the person chose, as the core knows it: the candidate and the label that was shown.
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

// OptionHandler answers OPTIONS and ATTRIBUTE questions. OptionsLife is the life of the options in the pack that declares the intent (A1972) (REQ-AMB-006), which is shorter than the question's own expiry.
type OptionHandler struct {
	Questions   Questions
	Sets        CandidateSets
	Targets     Targets
	Subjects    Subjects
	Intents     Intents
	Gate        Gate
	Intake      Intake
	Clock       Clock
	OptionsLife func(ctx context.Context, tenantID, intentNode string) (time.Duration, error)
	// Settled gives the ambiguity flags of the pack that say which reference is meant is not settled; a selection settles them (A1969). Nil: none, and every flag stays.
	Settled func(tenantID, intentNode string) []string
	// Labels reads what the offered candidates say, for an answer in the person's own words (Match). Nil: words select nothing.
	Labels Labels
	// Message is the reference of the recorded input the answer came as, when it came as a plain message (INP-01): the next version is made from it. Empty: the answer names its question, and the
	// version keeps the input of the one before.
	Message string
}

func (h OptionHandler) ready() bool {
	return h.Questions != nil && h.Sets != nil && h.Targets != nil && h.Subjects != nil && h.Intents != nil && h.Gate != nil && h.Intake != nil && h.Clock != nil && h.OptionsLife != nil
}

// Answer handles one option answer, for the session's own tenant and principal. The question and the owner are found first, so a question of another principal is "no such question" (INV-12). An answer
// already saved is not applied again: when Trust has not decided over the saved version yet, only Trust runs (A806); when it has, the answer is refused as used. Options that no longer stand are
// STALE_CANDIDATE_SET, and Trust runs again when nothing newer was asked (PUS-02). A selection is saved as v(N+1) with the chosen reference, "none of these" as v(N+1) with none, and Trust runs again.
func (h OptionHandler) Answer(ctx context.Context, s understanding.Session, clarificationID, optionID string) (Result, error) {
	if _, ok := ctx.Deadline(); !ok || !h.ready() || !s.Valid() || !clarificationIDRe.MatchString(clarificationID) || optionID == "" {
		return Result{}, ErrIncomplete
	}
	q, prior, err := h.question(ctx, s, clarificationID)
	if err != nil {
		return Result{}, err
	}
	o := prior.Intent.Object()
	moved := prior.Intent.Hash() != q.IntentHash
	if moved && prior.AnsweredBy == clarificationID && h.Message == "" { // a message is one input of its own: it never finishes the answer another one gave
		done, err := h.Sets.Decided(ctx, s.TenantID, q.CorrelationID, q.IntentID, int(o.Version))
		if err != nil {
			return Result{}, fmt.Errorf("slotanswer: read the Record: %w", err)
		}
		if done {
			return Result{}, ErrSuperseded // a replay: a question is used once (A591)
		}
		return h.reevaluate(ctx, s, prior.Intent)
	}
	set, err := h.Sets.Of(ctx, s.TenantID, q)
	if err != nil {
		return Result{}, fmt.Errorf("slotanswer: read the candidate set: %w", err)
	}
	if set.Current != q.CandidateSetVersion {
		return Result{}, ErrStaleCandidateSet // a newer set was recorded: resolution already ran again
	}
	if moved {
		return Result{}, ErrSuperseded
	}
	life, err := h.OptionsLife(ctx, s.TenantID, prior.IntentNode)
	if err != nil || life <= 0 {
		return Result{}, fmt.Errorf("slotanswer: read the options' life: %w", errors.Join(ErrAnswerFacts, err))
	}
	now := h.Clock.Now()
	if set.Lapsed || !now.Before(q.ExpiresAt) || !now.Before(set.AskedAt.Add(life)) {
		return h.stale(ctx, s, prior.Intent)
	}
	open, err := openOf(q, set)
	if err != nil {
		return Result{}, err
	}
	b, err := decide.Bind(open, decide.Answer{ClarificationID: clarificationID, CandidateSetVersion: int(q.CandidateSetVersion), Selected: optionID}, now.Unix(), ceilings.MaxClarificationRounds)
	switch {
	case errors.Is(err, decide.ErrStaleCandidateSet):
		return h.stale(ctx, s, prior.Intent)
	case err != nil:
		return Result{}, fmt.Errorf("%w: %w", ErrAnswerRejected, err)
	}
	ref := "" // none of these: no target is named, at any round; the round limit is Trust's to apply (A814)
	if b.Kind == decide.BoundSelected {
		choice := Choice{Slot: q.Slot, Attribute: q.Attribute, CandidateID: b.CandidateID, Label: labelOf(q, optionID)}
		var ok bool
		if ref, ok, err = h.Targets.TargetOf(ctx, s, q.IntentID, int(o.Version), choice); err != nil {
			return Result{}, fmt.Errorf("slotanswer: read the chosen candidate: %w", err)
		}
		if !ok {
			return h.stale(ctx, s, prior.Intent)
		}
		if ref == "" {
			return Result{}, fmt.Errorf("slotanswer: the chosen candidate has no reference: %w", ErrAnswerFacts)
		}
	}
	return h.save(ctx, s, prior, q, ref, now)
}

// question finds the question and the latest version of its intent, both the session's own.
func (h OptionHandler) question(ctx context.Context, s understanding.Session, clarificationID string) (trustpg2.Asked, Prior, error) {
	q, found, err := h.Questions.ByID(ctx, s.TenantID, clarificationID)
	if err != nil {
		return trustpg2.Asked{}, Prior{}, fmt.Errorf("slotanswer: read the question: %w", err)
	}
	if !found {
		return trustpg2.Asked{}, Prior{}, ErrNotFound
	}
	prior, ok, err := h.Intents.Latest(ctx, s, q.IntentID)
	if err != nil {
		return trustpg2.Asked{}, Prior{}, fmt.Errorf("slotanswer: read the intent: %w", err)
	}
	if !ok || prior.Intent.Object().Principal.PrincipalId != contracts.CommonV1PrincipalId(s.PrincipalID) {
		return trustpg2.Asked{}, Prior{}, ErrNotFound // another principal's question is not found, whatever its mode or expiry (A590, INV-12)
	}
	if q.Mode != string(contracts.ClarificationV1ModeOPTIONS) && q.Mode != string(contracts.ClarificationV1ModeATTRIBUTE) {
		return trustpg2.Asked{}, Prior{}, ErrNotOptionQuestion
	}
	return q, prior, nil
}

// save builds v(N+1), has the gate admit it, saves it with the clarification it answers and runs Trust again.
func (h OptionHandler) save(ctx context.Context, s understanding.Session, prior Prior, q trustpg2.Asked, ref string, now time.Time) (Result, error) {
	var settled []string
	if h.Settled != nil {
		settled = h.Settled(s.TenantID, prior.IntentNode)
	}
	doc, err := understanding.SupersedeWithReference(prior.Intent, q.Slot, q.CandidateSetID, ref, now, settled...)
	if err != nil {
		return Result{}, fmt.Errorf("slotanswer: build the next version: %w", err)
	}
	if h.Message != "" {
		if doc, err = understanding.FromInput(doc, h.Message); err != nil {
			return Result{}, fmt.Errorf("slotanswer: name the message: %w", err)
		}
	}
	adm, err := h.Gate.Admit(doc, s, string(prior.Intent.Object().CorrelationId))
	if err != nil {
		return Result{}, fmt.Errorf("slotanswer: admit the next version: %w", err)
	}
	if prior.SubjectRef, prior.Epoch, err = h.Subjects.SubjectOf(ctx, s, prior.IntentNode, adm.Intent); err != nil {
		return Result{}, fmt.Errorf("slotanswer: read the subject's epoch: %w", err)
	}
	if err := h.Intents.SaveNext(ctx, s, prior, adm.Intent, q.ClarificationID); err != nil {
		return Result{}, fmt.Errorf("slotanswer: save the next version: %w", err)
	}
	return h.reevaluate(ctx, s, adm.Intent)
}

// stale refuses the answer and has resolution run again over the same version, so the person is asked again (PUS-02). When that fails, its error is the answer: the retry of the same request runs it again.
func (h OptionHandler) stale(ctx context.Context, s understanding.Session, in understanding.AdmittedIntent) (Result, error) {
	res, err := h.reevaluate(ctx, s, in)
	if err != nil {
		return res, err
	}
	return res, ErrStaleCandidateSet
}

func (h OptionHandler) reevaluate(ctx context.Context, s understanding.Session, in understanding.AdmittedIntent) (Result, error) {
	return Handler{Intake: h.Intake}.reevaluate(ctx, s, in)
}

// openOf is the question as decide.Bind reads it: each stored option with the candidate the Record offered at its place. A question and a set that do not fit each other are an error.
func openOf(q trustpg2.Asked, set RecordedSet) (decide.Open, error) {
	if len(q.Options) == 0 || len(q.Options) != len(set.Offered) {
		return decide.Open{}, ErrRecordedSet
	}
	c := decide.Clarification{NoneOptionID: q.NoneOptionID}
	for i, o := range q.Options {
		c.Options = append(c.Options, decide.Option{ID: o.ID, Label: o.Label, CandidateID: set.Offered[i]})
	}
	return c.Open(q.ClarificationID, int(set.Current), q.ExpiresAt.Unix(), int(q.Round)), nil
}

func labelOf(q trustpg2.Asked, optionID string) string {
	for _, o := range q.Options {
		if o.ID == optionID {
			return o.Label
		}
	}
	return ""
}
