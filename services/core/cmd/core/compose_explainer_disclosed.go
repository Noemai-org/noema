package main

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/explanation"
)

var _ explanation.SubjectRef = routedFacts(nil)

// SubjectOf is not built yet.
func (r routedFacts) SubjectOf(context.Context, explanation.Subject, string) (string, error) {
	return "", errors.New("cmd/core: not built")
}

func logNotNamed(explanation.Explanation) {}
