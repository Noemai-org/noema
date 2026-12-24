// Package settings keeps where a tenant's handoffs go: the console only, or one connector and one channel the tenant named (TRU-25; REQ-TRU-017, REQ-TRU-010; INV-12; A1855, A1867, A1900). A change is a new
// version, written with its CONFIG_CHANGED Record event in one transaction. The package names no connector and no channel product: both are the tenant's data.
package settings

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

var (
	// ErrConfig is a store with no appender.
	ErrConfig = errors.New("settings: the store needs an appender")
	// ErrInvalid is a request that is not the contract's (handoff-setting-change-request.v1), or an operator that is not one.
	ErrInvalid = errors.New("settings: the request or the operator is not valid")
	// ErrStale is a request made against another version than the current one: somebody changed the setting since the operator read it. Nothing is written.
	ErrStale = errors.New("settings: the setting changed since it was read")
	// ErrNotTenant is a tenant that is not the login's.
	ErrNotTenant = errors.New("settings: the login is not this tenant's")
	// ErrNone is a tenant that has chosen no destination: nothing may be sent (fail closed).
	ErrNone = errors.New("settings: the tenant has chosen no handoff destination")
)

// Destination is where a handoff goes besides the console, which shows every handoff.
type Destination string

const (
	ConsoleOnly Destination = "CONSOLE_ONLY"
	Connector   Destination = "CONNECTOR"
)

// Setting is one stored version.
type Setting struct {
	CapabilityID string // empty: the tenant's default
	Version      int64
	Destination  Destination
	ConnectorID  string // set for Connector only
	ChannelRef   string // set for Connector only
	Label        string
}

// Store writes settings.
type Store struct {
	Appender *chain.Appender
}

// Parse reads an operator's request (handoff-setting-change-request.v1). An unknown member, a missing one, a connector with no channel or a console-only choice that names a connector is ErrInvalid.
func Parse([]byte) (contracts.HandoffSettingChangeRequestV1, error) {
	return contracts.HandoffSettingChangeRequestV1{}, errors.New("settings: not built")
}

// Set stores the operator's choice as the next version and appends its Record event, in tx, which is a transaction on the tenant's admin emitter login. tenantID and operator come from the verified operator
// identity, never from the request (INV-12). An error writes nothing the caller may keep: the caller rolls tx back. A change moves no handoff that is already decided (A1867: a send is bound to the version it was
// decided under).
func (s *Store) Set(ctx context.Context, tx pgx.Tx, tenantID, operator, correlationID string, req contracts.HandoffSettingChangeRequestV1) (Setting, error) {
	return Setting{}, errors.New("settings: not built")
}

// Reader reads one row on a Trust or an Execution login. A pool, a connection and a transaction are readers.
type Reader interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// At is the choice that held for the capability at the instant: its own setting when it has one, else the tenant's default. No setting at all is ErrNone. The tenant is the login's (row security).
func At(ctx context.Context, q Reader, capabilityID string, at time.Time) (Setting, error) {
	return Setting{}, errors.New("settings: not built")
}
