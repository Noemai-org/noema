package operatorkeys

import (
	"errors"
	"slices"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// SyntheticFactor is the factor of the synthetic operator's login (cmd/synthetic-operator-idp). No person has it.
const SyntheticFactor = "synthetic"

// The two profiles whose tenants, operators and logins are all synthetic. Any other name, and none, is a deployment (A2222, A2236).
const (
	profileBench = "bench"
	profileTest  = "test"
)

// The step-up age, token lifetime and leeway of the synthetic stacks (OD-P-321, approved for those stacks only, A2236). They are here to be refused, never to be used: a deployment that carries the three was
// configured from a synthetic stack.
const (
	syntheticMaxAge      = 5 * time.Minute
	syntheticMaxLifetime = 5 * time.Minute
	syntheticSkew        = time.Minute
)

// NewVerifier makes the verifier of the operator tokens for the run profile the process was started in. A deployment refuses to start on a policy that names the synthetic factor or on the synthetic stacks' three
// values together, and its verifier takes no token of a synthetic login. The values are refused as a set because each alone may be one that the Founders choose for a real tenant. The profile is read here, at the
// start of the process, and the verifier never learns it: its code is the same in every profile (REQ-TST-006).
func NewVerifier(profile string, c operator.Config) (*operator.Verifier, error) {
	if profile == profileBench || profile == profileTest {
		return operator.NewVerifier(c)
	}
	if c.Policy.MaxAge == syntheticMaxAge && c.MaxLifetime == syntheticMaxLifetime && c.Skew == syntheticSkew {
		return nil, errors.New("the operator token values are those of the synthetic stacks: a deployment needs its own")
	}
	c.RefusedAMR = append(slices.Clone(c.RefusedAMR), SyntheticFactor)
	return operator.NewVerifier(c)
}
