package main

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// errStepFacts is the descriptor reader's refusal; the text is fixed and carries no value.
var errStepFacts = errors.New("cmd/core: the capability's step facts cannot be read from its descriptor")

// stepFactsFromDescriptors is not built yet.
func stepFactsFromDescriptors([]contracts.CapabilityDescriptorV3) (planStepFactsReader, error) {
	return nil, errStepFacts
}

var _ = context.Background
