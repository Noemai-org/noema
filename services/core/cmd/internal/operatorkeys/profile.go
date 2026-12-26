package operatorkeys

import "github.com/Noemai-org/noema/services/core/trust/operator"

// SyntheticFactor is the factor of the synthetic operator's login (cmd/synthetic-operator-idp). No person has it.
const SyntheticFactor = "synthetic"

// NewVerifier makes the verifier of the operator tokens for the run profile the process was started in.
func NewVerifier(_ string, c operator.Config) (*operator.Verifier, error) {
	return operator.NewVerifier(c)
}
