package main

import (
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/internal/operatorkeys"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// maxTokenBytes bounds what is read of the tokens. An operating limit of this command, not a safety threshold: one signed token of about a thousand bytes for each capability of the file.
const maxTokenBytes = 1 << 18

// identitySettings are what the operator tokens are held to: the provider's keys and issuer, how long a token may live, and the step-up policy. The policy is the Founders' data (OD-P-321): with none of it no
// login is a step-up, and every raise is refused.
type identitySettings struct {
	keyDir      string
	issuer      string
	maxLifetime time.Duration
	skew        time.Duration
	policy      operator.Policy
	profile     string // empty is a deployment
}

// newVerifier is the verifier of the operator tokens, the one cmd/ops uses for the mode route.
func newVerifier(s identitySettings, clk clock.Clock) (*operator.Verifier, error) {
	keys, err := operatorkeys.Load(os.ReadDir, os.ReadFile, s.keyDir)
	if err != nil {
		return nil, err
	}
	return operator.NewVerifier(operator.Config{Keys: keys, Issuer: s.issuer, MaxLifetime: s.maxLifetime, Skew: s.skew, Policy: s.policy, Profile: s.profile, Clock: clk})
}

// readTokens reads the operator tokens: one on each line, in the order of the modes file, and nothing else.
func readTokens(in io.Reader) ([]string, error) {
	raw, err := io.ReadAll(io.LimitReader(in, maxTokenBytes+1))
	if err != nil || len(raw) > maxTokenBytes {
		return nil, errors.New("the tokens cannot be read within the bound")
	}
	text := strings.TrimSuffix(string(raw), "\n")
	if text == "" {
		return nil, nil
	}
	return strings.Split(text, "\n"), nil
}

// proven is one initial setting and the operator whose token was verified for exactly it.
type proven struct {
	req contracts.ModeChangeRequestV1
	op  modes.Operator
}

// prove holds each setting of the file to its own token (INV-12): the person, their permission and the strength of their login are what the token says. One token that is not valid, not for this tenant and this
// setting, or of a person who may not change modes, and the run changes nothing. It returns the capability whose token was refused.
func prove(v *operator.Verifier, tenant string, seeds []contracts.ModeChangeRequestV1, tokens []string) ([]proven, string, error) {
	out := make([]proven, 0, len(seeds))
	for i, req := range seeds {
		got, err := v.Verify(tokens[i], tenant, req)
		if err != nil {
			return nil, string(req.CapabilityId), err
		}
		if !slices.Contains(got.Operator.Permissions, modes.PermissionModeChange) {
			return nil, string(req.CapabilityId), errors.New("the token does not hold the permission to change a mode")
		}
		out = append(out, proven{req: req, op: got.Operator})
	}
	return out, "", nil
}
