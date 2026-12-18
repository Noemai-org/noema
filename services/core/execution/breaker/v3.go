package breaker

import (
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// ParamsOfV3 reads the limits of a capability-descriptor.v3 descriptor (CAP-01, REQ-CAP-003): the pack's schema 3.0 descriptors. The v3 limits have the v2 shape, so
// they are read by ParamsOf's one set of rules; nothing is defaulted (AGENT-16).
func ParamsOfV3(l contracts.CapabilityDescriptorV3Limits) (Params, error) {
	return ParamsOf(contracts.CapabilityDescriptorV2Limits{RatePerPrincipalPerHour: l.RatePerPrincipalPerHour, TimeoutMs: l.TimeoutMs,
		CircuitBreaker: contracts.CapabilityDescriptorV2LimitsCircuitBreaker{ErrorRate: l.CircuitBreaker.ErrorRate, WindowS: l.CircuitBreaker.WindowS}})
}
