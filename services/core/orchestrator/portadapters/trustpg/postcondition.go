package trustpg

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// PostconditionUnverified is a compile stub: the green commit reads the Record.
func (k *KeyDispatches) PostconditionUnverified(context.Context, intake.DispatchKey) (bool, error) {
	return false, nil
}
