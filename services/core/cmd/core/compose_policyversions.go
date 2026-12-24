package main

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
)

// EnvPolicyPackFiles names the pack files that carry other versions of a loaded pack's policy.
const EnvPolicyPackFiles = "NOEMA_POLICY_PACK_FILES"

func policyVersions(Env) ([][]byte, error) { return nil, errors.New("not built") }

func policyBook(own []byte, _ [][]byte) (*intakeadapters.PolicyBook, error) {
	return intakeadapters.LoadPolicyBook(own)
}

func servesAPolicy(_, _ [][]byte) error { return nil }
