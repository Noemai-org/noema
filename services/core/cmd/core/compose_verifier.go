package main

// The Outcome verifier of the Execution side (A1046, A1047; REQ-VER-001, REQ-VER-002, REQ-OUT-001, REQ-STM-001; INV-04, INV-12, INV-14, AGENT-13, AGENT-16, AGENT-21).

import (
	"context"
	"crypto/ed25519"
	"errors"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/outcome/receiptsig"
	"github.com/Noemai-org/noema/services/core/outcome/request"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The required settings of the verifier. None has a default (AGENT-16); their bench values are SYNTHETIC and live in deploy/compose/bench-stack.yml.
const (
	EnvOutcomeKeyDir          = "NOEMA_OUTCOME_KEY_DIR"
	EnvOutcomeKeyMaxActive    = "NOEMA_OUTCOME_KEY_MAX_ACTIVE"
	EnvOutcomeReadBackoffs    = "NOEMA_OUTCOME_READ_BACKOFFS_MS"
	EnvOutcomeReadMaxPages    = "NOEMA_OUTCOME_READ_MAX_PAGES"
	EnvOutcomeRollbackTimeout = "NOEMA_OUTCOME_ROLLBACK_TIMEOUT_MS"
	EnvOutcomeVerifyTimeout   = "NOEMA_OUTCOME_VERIFY_TIMEOUT_MS"
)

var errVerifierNotBuilt = errors.New("cmd/core: the verifier is not built")

// verifierIn is what the composition gives the verifier.
type verifierIn struct {
	Parts *executionParts
	Clock clock.Clock
	IDs   chain.IDSource
	Pack  PackSource
}

func completeVerifierSeam(Env, verifierIn, writePathSeams) (writePathSeams, []string, error) {
	return writePathSeams{}, nil, errVerifierNotBuilt
}

// verdictSigner signs a verdict's canonical bytes under Outcome's own ring and tag.
type verdictSigner struct{ ring *signing.Ring }

func (verdictSigner) Sign([]byte) (outcomeverifier.Sig, error) {
	return outcomeverifier.Sig{}, errVerifierNotBuilt
}

// receiptKeys is the verify-only view of Execution's public keys.
func receiptKeys(*signing.Ring) receiptsig.PublicKeys { return nilKeys{} }

type nilKeys struct{}

func (nilKeys) Lookup(context.Context, string) (receiptsig.PublicKey, bool, error) {
	return receiptsig.PublicKey{Key: ed25519.PublicKey(nil)}, false, errVerifierNotBuilt
}

// newPackOutcomes reads the pack's outcome definitions and bindings.
func newPackOutcomes([]byte) (request.Outcomes, error) { return nil, errVerifierNotBuilt }
