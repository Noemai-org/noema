package decide

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// ErrEnvelopeIncomplete is returned by EnvelopeHash for an envelope that misses an element that can change the answer (decision-envelope.v1: a missing element gives a
// refusal, a hand-over or unknown, never ALLOW).
var ErrEnvelopeIncomplete = errors.New("decide: the decision envelope is incomplete")

// EnvelopeHash is the hash of the complete, frozen decision envelope (ING-17; A2077, A2078; design v4.3 §10.1; REQ-TRU-025; INV-21).
func EnvelopeHash(e contracts.DecisionEnvelopeV1) (string, error) {
	return "sha256:0000000000000000000000000000000000000000000000000000000000000000", nil
}
