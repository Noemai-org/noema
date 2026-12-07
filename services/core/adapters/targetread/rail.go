// Package targetread reads a target's own record service in the read_state shape of action-connector.v1 and answers the core's read ports (ENV-26).
package targetread

import (
	"context"
	"errors"
	"net/http"

	"github.com/Noemai-org/noema/services/core/adapters"
)

// Source is one record service.
type Source struct {
	BaseURL         string
	TokenFile       string
	SyntheticHeader string // the header the service puts on every answer; an answer without it is not read (AGENT-25)
	DataSource      string
}

// Owner says whether a transaction reference is the principal's own (INV-12).
type Owner interface {
	Owns(ctx context.Context, scope adapters.Scope, transactionRef string) (bool, error)
}

// Config configures NewRail.
type Config struct {
	Tenant      string
	SubjectKind string // the deployment's subject kind for a transfer, from data (INV-14)
	Switch      Source
	Destination Source
	Owner       Owner
	HTTP        *http.Client
}

// Rail answers adapters.Switch and adapters.Destination.
type Rail struct{}

// NewRail is not built yet.
func NewRail(Config) (*Rail, error) { return nil, errors.New("targetread: not built") }

// SwitchStatus is not built yet.
func (*Rail) SwitchStatus(context.Context, adapters.Scope, string) (adapters.SwitchRead, error) {
	return adapters.SwitchRead{}, errors.New("targetread: not built")
}

// DestinationStatus is not built yet.
func (*Rail) DestinationStatus(context.Context, adapters.Scope, string) (adapters.DestinationRead, error) {
	return adapters.DestinationRead{}, errors.New("targetread: not built")
}
