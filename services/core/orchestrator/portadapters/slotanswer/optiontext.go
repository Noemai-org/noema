package slotanswer

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// Labels reads the candidates a question offered again, as the session's own, and gives every label of each with the pack's filler words. ok is false when one of them no longer stands.
type Labels interface {
	Described(ctx context.Context, s understanding.Session, intentID string, version int, slot string, offered []string) (now []decide.Described, answerWords []string, ok bool, err error)
}

// Match says which option of the question the person's own words name, if they name exactly one (AMB-03; REQ-AMB-005, US-02; INV-02, INV-06, INV-12). It only reads: the caller gives the option to
// Answer, which holds it to the options' life, the set, the version and the label as it holds a chosen one. The question must be the session's own and about candidates; the only candidates
// compared are those the Record says it offered. A question that was answered already is compared as it was asked, so that the same words sent again find
// the same option and Answer refuses or finishes them; when the conversation went on in another way, words match nothing.
func (h OptionHandler) Match(ctx context.Context, s understanding.Session, clarificationID, text string) (optionID string, ok bool, err error) {
	if _, bounded := ctx.Deadline(); !bounded || !h.ready() || !s.Valid() || !clarificationIDRe.MatchString(clarificationID) || text == "" {
		return "", false, ErrIncomplete
	}
	q, prior, err := h.question(ctx, s, clarificationID)
	if err != nil || h.Labels == nil {
		return "", false, err
	}
	asked := int(prior.Intent.Object().Version)
	if prior.Intent.Hash() != q.IntentHash {
		if prior.AnsweredBy != clarificationID {
			return "", false, nil // the conversation went on: these words are about something newer
		}
		asked-- // the question was about the version before its answer
	}
	return h.named(ctx, s, q, asked, text)
}

// named compares the words with the offered candidates of the version the question was asked about.
func (h OptionHandler) named(ctx context.Context, s understanding.Session, q trustpg2.Asked, version int, text string) (string, bool, error) {
	set, err := h.Sets.Of(ctx, s.TenantID, q)
	if err != nil {
		return "", false, fmt.Errorf("slotanswer: read the candidate set: %w", err)
	}
	open, err := openOf(q, set)
	if err != nil {
		return "", false, err
	}
	now, words, ok, err := h.Labels.Described(ctx, s, q.IntentID, version, q.Slot, open.Candidates)
	if err != nil {
		return "", false, fmt.Errorf("slotanswer: read the offered candidates: %w", err)
	}
	if !ok {
		return "", false, nil
	}
	id, ok := decide.MatchDescribed(text, now, words)
	if !ok {
		return "", false, nil
	}
	for _, o := range open.Options {
		if o.CandidateID == id {
			return o.ID, true, nil
		}
	}
	return "", false, ErrRecordedSet
}
