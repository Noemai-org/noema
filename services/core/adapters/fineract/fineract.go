// Package fineract is the Action Connector adapter for a core banking system that serves the Apache Fineract REST API (ENV-22; A861, A874, A878; REQ-CAP-007).
package fineract

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Op is one of the four writes the role holds (A874 as corrected by A878). Releasing a hold is not one of them.
type Op string

const (
	Undo         Op = "undo"
	Hold         Op = "hold"
	Deposit      Op = "deposit"
	ClientUpdate Op = "client_update"
)

// Credential is a user name and the file that holds its password (INV-38).
type Credential struct{ User, PasswordFile string }

// Config is what the adapter is given; it has no defaults of its own.
type Config struct {
	BaseURL, FineractTenant string
	Tenant                  contracts.CommonV1TenantId
	Write, Read             Credential
	Commands                map[string]Op
	SavingsKind, ClientKind string
	Zone                    *time.Location
	DedupWindowSeconds      int64
	HTTP                    *http.Client
	Clock                   clock.Clock
}

// Connector is the adapter. Not built yet.
type Connector struct{}

var errNotBuilt = errors.New("fineract: not built")

// New is not built yet.
func New(Config) (*Connector, error) { return &Connector{}, nil }

func headerKey(contracts.CommonV1IdempotencyKeyId) string { return "" }

// ReadState is not built yet.
func (*Connector) ReadState(context.Context, contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	return contracts.ActionConnectorV1ReadStateResponse{}, errNotBuilt
}

// Apply is not built yet.
func (*Connector) Apply(context.Context, contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	return nil
}

// FindEffect is not built yet.
func (*Connector) FindEffect(context.Context, contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	return nil
}

// Describe is not built yet.
func (*Connector) Describe() contracts.ActionConnectorV1DescribeResponse {
	return contracts.ActionConnectorV1DescribeResponse{}
}
