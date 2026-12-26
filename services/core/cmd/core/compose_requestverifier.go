package main

import (
	"errors"
	"fmt"
	"sync"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// requestVerifier is the confirmation stores' check of the signature Trust put on a request (A2276; SoT §47.4, F-5; REQ-SEC-005): what the composition holds of Trust's identity is the public key
// directory custody publishes, and nothing that signs (INV-29). The directory is read at the first use, not when the route is built: custody writes it when Trust's keys are opened, which can come
// after the route is built. A failure is not cached, so a directory that is filled in later is read then; a success is kept for the life of the process, as the verifying registries of Execution and
// Outcome are (a rotation is a restart). Any failure to load is a refusal: the store accepts nothing it cannot verify.
type requestVerifier struct {
	dir string
	n   int
	mu  sync.Mutex
	v   *grants.Verifier
}

// newRequestVerifier needs EnvGrantPublicKeyDir and EnvGrantKeyMaxActive, with no default (AGENT-16). It reads no file.
func newRequestVerifier(env Env) (*requestVerifier, error) {
	dir := env.Getenv(EnvGrantPublicKeyDir)
	if dir == "" {
		return nil, errors.New("cmd/core: the confirmation stores need " + EnvGrantPublicKeyDir + " to verify the requests Trust signed")
	}
	n, err := parseKeyOverlap(EnvGrantKeyMaxActive, env.Getenv(EnvGrantKeyMaxActive))
	if err != nil {
		return nil, err
	}
	return &requestVerifier{dir: dir, n: n}, nil
}

func (r *requestVerifier) verifier() (*grants.Verifier, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.v != nil {
		return r.v, nil
	}
	reg, err := loadGrantVerifier(r.dir, r.n)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: %s: %w", EnvGrantPublicKeyDir, err)
	}
	v, err := grants.NewVerifier(reg)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: %s: %w", EnvGrantPublicKeyDir, err)
	}
	r.v = v
	return v, nil
}

// VerifyConfirmationRequestBody implements trustpg2.RequestVerifier.
func (r *requestVerifier) VerifyConfirmationRequestBody(b grants.ConfirmationRequestBody, sig contracts.CommonV1Sig) error {
	if r == nil {
		return grants.ErrSignature
	}
	v, err := r.verifier()
	if err != nil {
		return grants.ErrSignature
	}
	return v.VerifyConfirmationRequestBody(b, sig)
}
