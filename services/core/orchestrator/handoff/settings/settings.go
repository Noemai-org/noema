// Package settings keeps where a tenant's handoffs go: the console only, or one connector and one channel the tenant named (TRU-25; REQ-TRU-017, REQ-TRU-010; INV-12; A1855, A1867, A1900). A change is a new
// version, written with its CONFIG_CHANGED Record event in one transaction. The package names no connector and no channel product: both are the tenant's data.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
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

const (
	emitter   = "admin"
	eventType = "CONFIG_CHANGED"
	config    = "HANDOFF_SETTING"
)

// The shapes of handoff-setting.v1; the generated type checks the members and their kinds, not their patterns.
var (
	operatorRe   = regexp.MustCompile(`\Aoperator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
	capabilityRe = regexp.MustCompile(`\A([a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+)?\z`)
	connectorRe  = regexp.MustCompile(`\A[a-z][a-z0-9_-]{1,63}\z`)
	channelRe    = regexp.MustCompile(`\A[a-z][a-z0-9_-]{0,63}\z`)
	labelRe      = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9 .,()_-]{0,63}\z`)
)

const maxCapability = 128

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
func Parse(body []byte) (contracts.HandoffSettingChangeRequestV1, error) {
	var r contracts.HandoffSettingChangeRequestV1
	if err := json.Unmarshal(body, &r); err != nil || !whole(r) {
		return contracts.HandoffSettingChangeRequestV1{}, ErrInvalid
	}
	return r, nil
}

// whole holds the rules of the contract that the generated type does not.
func whole(r contracts.HandoffSettingChangeRequestV1) bool {
	if r.ExpectedVersion < 0 || len(r.CapabilityId) > maxCapability || !capabilityRe.MatchString(string(r.CapabilityId)) || !labelRe.MatchString(string(r.Label)) {
		return false
	}
	switch Destination(r.Destination) {
	case ConsoleOnly:
		return r.ConnectorId == nil && r.ChannelRef == nil
	case Connector:
		return r.ConnectorId != nil && r.ChannelRef != nil && connectorRe.MatchString(string(*r.ConnectorId)) && channelRe.MatchString(string(*r.ChannelRef))
	}
	return false
}

// Set stores the operator's choice as the next version and appends its Record event, in tx, which is a transaction on the tenant's admin emitter login. tenantID and operator come from the verified operator
// identity, never from the request (INV-12). An error writes nothing the caller may keep: the caller rolls tx back. A change moves no handoff that is already decided (A1867: a send is bound to the version it was
// decided under).
func (s *Store) Set(ctx context.Context, tx pgx.Tx, tenantID, operator, correlationID string, req contracts.HandoffSettingChangeRequestV1) (Setting, error) {
	if s == nil || s.Appender == nil {
		return Setting{}, ErrConfig
	}
	if !operatorRe.MatchString(operator) || !whole(req) {
		return Setting{}, ErrInvalid
	}
	var login string
	var version *int64
	var dest, conn, channel, label *string
	if err := tx.QueryRow(ctx, `SELECT o_tenant_id, o_version, o_destination, o_connector_id, o_channel_ref, o_label FROM handoff_setting_lock_t($1)`, string(req.CapabilityId)).
		Scan(&login, &version, &dest, &conn, &channel, &label); err != nil {
		return Setting{}, fmt.Errorf("settings: the current setting could not be read: %w", err)
	}
	if login != tenantID {
		return Setting{}, ErrNotTenant
	}
	var before *Setting
	current := int64(0)
	if version != nil {
		current = *version
		before = &Setting{CapabilityID: string(req.CapabilityId), Version: current, Destination: Destination(text(dest)), ConnectorID: text(conn), ChannelRef: text(channel), Label: text(label)}
	}
	if req.ExpectedVersion != current {
		return Setting{}, ErrStale
	}
	after := Setting{CapabilityID: string(req.CapabilityId), Version: current + 1, Destination: Destination(req.Destination), Label: string(req.Label)}
	if req.ConnectorId != nil && req.ChannelRef != nil {
		after.ConnectorID, after.ChannelRef = string(*req.ConnectorId), string(*req.ChannelRef)
	}
	payload := map[string]any{"schema_version": "1.0", "config": config, "capability_id": after.CapabilityID, "changed_by": operator, "after": side(after)}
	if before != nil {
		payload["before"] = side(*before)
	}
	ev, err := s.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: correlationID, WrittenBy: emitter, Actor: operator, EventType: eventType, ObjectRef: tenantID, Payload: payload})
	if err != nil {
		return Setting{}, fmt.Errorf("settings: the Record event could not be appended: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT handoff_setting_apply_t($1)`, ev.EventID); err != nil {
		return Setting{}, fmt.Errorf("settings: the setting could not be stored: %w", err)
	}
	return after, nil
}

// Reader reads one row on a Trust or an Execution login. A pool, a connection and a transaction are readers.
type Reader interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// At is the choice that held for the capability at the instant: its own setting when it has one, else the tenant's default. No setting at all is ErrNone. The tenant is the login's (row security).
func At(ctx context.Context, q Reader, capabilityID string, at time.Time) (Setting, error) {
	var s Setting
	var conn, channel *string
	err := q.QueryRow(ctx, `SELECT capability_id, config_version, destination, connector_id, channel_ref, label FROM handoff_setting
		WHERE capability_id IN ($1, '') AND changed_at <= $2 ORDER BY (capability_id = $1) DESC, config_version DESC LIMIT 1`, capabilityID, at.UTC()).
		Scan(&s.CapabilityID, &s.Version, &s.Destination, &conn, &channel, &s.Label)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Setting{}, ErrNone
	case err != nil:
		return Setting{}, fmt.Errorf("settings: the setting could not be read: %w", err)
	}
	s.ConnectorID, s.ChannelRef = text(conn), text(channel)
	return s, nil
}

// side is one side of the change as the payload carries it.
func side(s Setting) map[string]any {
	m := map[string]any{"config_version": s.Version, "destination": string(s.Destination), "label": s.Label}
	if s.Destination == Connector {
		m["connector_id"], m["channel_ref"] = s.ConnectorID, s.ChannelRef
	}
	return m
}

func text(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
