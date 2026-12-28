package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Noemai-org/noema/services/core/explanation"
)

var _ explanation.SubjectRef = routedFacts(nil)

var errNoSubjectSource = errors.New("explainer: the facts source cannot name the resource its facts are about")

// SubjectOf asks the configured pack's source: the answer is about the stored decision and is the same whichever pack words it. A source that cannot say is an error, so the answer is not told and the
// Record never reads as if nothing was disclosed (SoT 38.3).
func (r routedFacts) SubjectOf(ctx context.Context, s explanation.Subject, decisionID string) (string, error) {
	if len(r) == 0 {
		return "", errNoSubjectSource
	}
	src, ok := r[0].(explanation.SubjectRef)
	if !ok {
		return "", errNoSubjectSource
	}
	return src.SubjectOf(ctx, s, decisionID)
}

// logNotNamed leaves the fixed code of an answer that states facts and whose resource the Record does not name.
func logNotNamed(ex explanation.Explanation) {
	if ex.NotNamed != "" {
		slog.Warn("explanation recorded without the resource it is about", "reason", ex.NotNamed)
	}
}
