package breaker

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// ParamsOfV3 reads the limits of a capability-descriptor.v3 descriptor (CAP-01, REQ-CAP-003): the pack's schema 3.0 descriptors.
func ParamsOfV3(l contracts.CapabilityDescriptorV3Limits) (Params, error) {
	return Params{}, errors.New(errPrefix + "descriptor v3 limits are not read yet")
}
