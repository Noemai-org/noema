package main

import (
	"fmt"
	"time"
)

// envRunProfile names the stack the process was started in, as for the ops process (TRU-22, A2236).
const envRunProfile = "NOEMA_PROFILE"

// The approval life and leeway of the synthetic stacks (A2274, OD-P-339), approved for those stacks alone. They are here to be refused, never to be used: a deployment that carries both was configured from a synthetic stack.
const (
	syntheticApprovalLife = 5 * time.Minute
	syntheticApprovalSkew = time.Minute
)

// refuseBenchApprovalValues stops a core that is not started in the bench or the test profile (any other name, and none, is a deployment) on the synthetic stacks' two values together. Each alone may be one that the Founders choose for a
// real tenant. The profile is read once, at the start, and nothing that judges an approval ever learns it (REQ-TST-006).
func refuseBenchApprovalValues(env Env, life, skew time.Duration) error {
	if profile := env.Getenv(envRunProfile); profile == "bench" || profile == "test" || life != syntheticApprovalLife || skew != syntheticApprovalSkew {
		return nil
	}
	return fmt.Errorf("cmd/core: %s and %s are those of the synthetic stacks: a deployment needs its own", EnvApprovalMaxLifetimeMS, EnvApprovalSkewMS)
}
