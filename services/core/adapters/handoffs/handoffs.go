// Package handoffs is the one place that lists the kinds of handoff connector a build has (EXE-18; A1870).
package handoffs

import (
	"encoding/json"
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// Builder makes the connector of one kind for one tenant.
type Builder = func(cfg json.RawMessage, tenant contracts.CommonV1TenantId, clk clock.Clock) (connectorsdk.Connector, error)

// ErrConfig is a configuration a kind does not accept.
var ErrConfig = errors.New("handoffs: not built")

// Builders is not built.
func Builders() map[string]Builder {
	none := func(json.RawMessage, contracts.CommonV1TenantId, clock.Clock) (connectorsdk.Connector, error) {
		return nil, ErrConfig
	}
	return map[string]Builder{"slack": none, "webhook": none}
}
