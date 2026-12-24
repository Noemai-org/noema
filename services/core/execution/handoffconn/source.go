package handoffconn

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// ErrNotHandoff is a read of something that is not the handoff entity or not a handoff reference.
var ErrNotHandoff = errors.New("the read is not of a handoff")

// Source is not built.
type Source struct {
	Registry    *Registry
	Entity      string
	ConnectorOf func(ctx context.Context, tenant contracts.CommonV1TenantId, handoffRef string) (connectorID string, err error)
}

// EffectRows is not built.
func (Source) EffectRows(context.Context, contracts.CommonV1TenantId, string, string, string) (string, string, []map[string]any, error) {
	return "", "", nil, errors.New("handoffconn: not built")
}
