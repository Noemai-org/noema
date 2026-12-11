package main

import (
	"errors"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
)

// candidateNodes builds, from the pack's bytes, the candidate data of every intent node that ranks candidates (A1108).
func candidateNodes(_ []byte, _ int) (map[string]trustport.CandidateNode, error) {
	return nil, errors.New("not built")
}
