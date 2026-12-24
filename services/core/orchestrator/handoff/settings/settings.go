// Package settings keeps where a tenant's handoffs go (TRU-25; REQ-TRU-017, REQ-TRU-010; INV-12; A1855, A1867, A2043, A2046). The operator console is the one destination. A change is a new version, written with
// its CONFIG_CHANGED Record event in one transaction; Provision writes the first one when a tenant is set up.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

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
	// ErrNone is a tenant that has chosen no destination: an opening of its handoffs verifies nothing (fail closed).
	ErrNone = errors.New("settings: the tenant has chosen no handoff destination")
)

// Destination is where a handoff goes. A later one is a new minor of the contract (AGENT-15).
type Destination string

// ConsoleOnly is the operator console, which shows every handoff.
const ConsoleOnly Destination = "CONSOLE_ONLY"

const (
	emitter   = "admin"
	eventType = "CONFIG_CHANGED"
	config    = "HANDOFF_SETTING"
	// consoleLabel is the label of the setting a tenant is set up with; an operator may choose another.
	consoleLabel = "Operator console"
)

// The shapes of handoff-setting.v1; the generated type checks the members and their kinds, not their patterns.
var (
	operatorRe   = regexp.MustCompile(`\Aoperator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
	capabilityRe = regexp.MustCompile(`\A([a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+)?\z`)
	labelRe      = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9 .,()_-]{0,63}\z`)
)

const maxCapability = 128

// Setting is one stored version.
type Setting struct {
	CapabilityID string // empty: the tenant's default
	Version      int64
	Destination  Destination
	Label        string
}

// Store writes settings.
type Store struct {
	Appender *chain.Appender
}

// Parse reads an operator's request (handoff-setting-change-request.v1). An unknown member, a missing one or another destination is ErrInvalid.
func Parse(body []byte) (contracts.HandoffSettingChangeRequestV1, error) {
	var r contracts.HandoffSettingChangeRequestV1
	if err := json.Unmarshal(body, &r); err != nil || !whole(r) {
		return contracts.HandoffSettingChangeRequestV1{}, ErrInvalid
	}
	return r, nil
}

// whole holds the rules of the contract that the generated type does not.
func whole(r contracts.HandoffSettingChangeRequestV1) bool {
	return r.ExpectedVersion >= 0 && len(r.CapabilityId) <= maxCapability && capabilityRe.MatchString(string(r.CapabilityId)) && labelRe.MatchString(string(r.Label)) && Destination(r.Destination) == ConsoleOnly
}

// Set stores the operator's choice as the next version and appends its Record event, in tx, which is a transaction on the tenant's admin emitter login. tenantID and operator come from the verified operator
// identity, never from the request (INV-12). An error writes nothing the caller may keep: the caller rolls tx back. A change moves no handoff that is already decided (A1867: it is bound to the version it was
// decided under).
func (s *Store) Set(ctx context.Context, tx pgx.Tx, tenantID, operator, correlationID string, req contracts.HandoffSettingChangeRequestV1) (Setting, error) {
	if !whole(req) {
		return Setting{}, ErrInvalid
	}
	before, err := s.current(ctx, tx, tenantID, operator, string(req.CapabilityId))
	if err != nil {
		return Setting{}, err
	}
	if req.ExpectedVersion != before.Version {
		return Setting{}, ErrStale
	}
	return s.next(ctx, tx, tenantID, operator, correlationID, before, Setting{CapabilityID: string(req.CapabilityId), Version: before.Version + 1, Destination: Destination(req.Destination), Label: string(req.Label)})
}

// Provision gives the tenant its first default, the console, when it is set up (A2046), in tx as Set does. made is false when the tenant has a default already: that one is returned and nothing is written, so a
// second set-up never overrides an operator.
func (s *Store) Provision(ctx context.Context, tx pgx.Tx, tenantID, operator, correlationID string) (in Setting, made bool, err error) {
	before, err := s.current(ctx, tx, tenantID, operator, "")
	if err != nil {
		return Setting{}, false, err
	}
	if before.Version > 0 {
		return before, false, nil
	}
	in, err = s.next(ctx, tx, tenantID, operator, correlationID, before, Setting{Version: 1, Destination: ConsoleOnly, Label: consoleLabel})
	return in, err == nil, err
}

// current locks the setting of one capability of the login's tenant and reads it; Version is 0 when there is none.
func (s *Store) current(ctx context.Context, tx pgx.Tx, tenantID, operator, capabilityID string) (Setting, error) {
	if s == nil || s.Appender == nil {
		return Setting{}, ErrConfig
	}
	if !operatorRe.MatchString(operator) {
		return Setting{}, ErrInvalid
	}
	var login string
	var version *int64
	var destination, label *string
	if err := tx.QueryRow(ctx, `SELECT o_tenant_id, o_version, o_destination, o_label FROM handoff_setting_lock_t($1)`, capabilityID).Scan(&login, &version, &destination, &label); err != nil {
		return Setting{}, fmt.Errorf("settings: the current setting could not be read: %w", err)
	}
	if login != tenantID {
		return Setting{}, ErrNotTenant
	}
	if version == nil || destination == nil || label == nil {
		return Setting{}, nil
	}
	return Setting{CapabilityID: capabilityID, Version: *version, Destination: Destination(*destination), Label: *label}, nil
}

func (s *Store) next(ctx context.Context, tx pgx.Tx, tenantID, operator, correlationID string, before, after Setting) (Setting, error) {
	payload := map[string]any{"schema_version": "1.0", "config": config, "capability_id": after.CapabilityID, "changed_by": operator, "after": side(after)}
	if before.Version > 0 {
		payload["before"] = side(before)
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

// InForce is the newest version of the capability's own setting when it has one, else of the tenant's default. It compares no clock, so two processes whose clocks differ read the same one. No setting at all is
// ErrNone. The tenant is the login's (row security).
func InForce(ctx context.Context, q Reader, capabilityID string) (Setting, error) {
	var s Setting
	err := q.QueryRow(ctx, `SELECT capability_id, config_version, destination, label FROM handoff_setting
		WHERE capability_id IN ($1, '') ORDER BY (capability_id = $1) DESC, config_version DESC LIMIT 1`, capabilityID).Scan(&s.CapabilityID, &s.Version, &s.Destination, &s.Label)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Setting{}, ErrNone
	case err != nil:
		return Setting{}, fmt.Errorf("settings: the setting could not be read: %w", err)
	}
	return s, nil
}

// side is one side of the change as the payload carries it.
func side(s Setting) map[string]any {
	return map[string]any{"config_version": s.Version, "destination": string(s.Destination), "label": s.Label}
}
