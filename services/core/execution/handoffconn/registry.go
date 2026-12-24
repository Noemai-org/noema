package handoffconn

import (
	"encoding/json"
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// EnvTargetsFile names the one deployment file that lists the destinations.
const EnvTargetsFile = "NOEMA_HANDOFF_TARGETS_FILE"

// Builder makes the connector of one kind for one tenant from its own closed configuration. It is an alias of a plain function type, so the package that lists the kinds imports nothing from here.
// Its error text is never repeated: it may hold a value of the configuration.
type Builder = func(cfg json.RawMessage, tenant contracts.CommonV1TenantId, clk clock.Clock) (connectorsdk.Connector, error)

// ErrTargets is a targets file that cannot be used. The text names the setting and the position of the target, never a value.
var ErrTargets = errors.New(EnvTargetsFile + " cannot be used")

type pair struct {
	tenant    contracts.CommonV1TenantId
	connector string
}

// Registry holds the connectors of a deployment by tenant and connector ID. It never changes after New.
type Registry struct {
	connectors map[pair]connectorsdk.Connector
}

// Connector returns the tenant's connector of that ID. Another tenant's is not found.
func (r *Registry) Connector(tenant contracts.CommonV1TenantId, id string) (connectorsdk.Connector, bool) {
	if r == nil {
		return nil, false
	}
	c, ok := r.connectors[pair{tenant, id}]
	return c, ok
}

// Len is how many connectors the deployment names.
func (r *Registry) Len() int { return len(r.connectors) }

// Load is not built.
func Load(func(string) string, map[string]Builder, clock.Clock) (*Registry, []string, error) {
	return nil, nil, errors.New("handoffconn: not built")
}

// New is not built.
func New([]byte, map[string]Builder, clock.Clock) (*Registry, error) {
	return nil, errors.New("handoffconn: not built")
}
