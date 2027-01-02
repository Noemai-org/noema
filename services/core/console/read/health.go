package read

// UI-08 console slice 6, screen 7 (REQ-UI-003, REQ-SEC-004, REQ-AUD-003; INV-12, INV-25, AGENT-21; A1901 item 3, A1903, A2028; migration 0233): what the System health screen reads of the login's own
// tenant, through the four functions of that migration, in one read-only transaction so every section says one instant. This file adds no query of its own, no write and no tenant argument.
//
// What an empty source is: an empty slice, a nil time or a nil failover read. Never a zero the page could show as a count it did not read (A1903).

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// HealthConnector is the newest qualification record of one connector command. The signature is the core's to check before it uses a tier; the console shows the stored record and says so.
type HealthConnector struct {
	Connector, Command, Tier string
	QualifiedAt, ValidUntil  time.Time
}

// HealthFailovers is what the Record holds of provider failovers for the tenant. A tenant with none has a nil value, not a Total of 0.
type HealthFailovers struct {
	Total  int64
	Latest time.Time
}

// HealthKey is one signing identity: when its newest ACTIVE key was registered (nil when none is active), and how many keys are retired and revoked. No key id, public key or signature is read.
type HealthKey struct {
	Identity         string
	ActiveSince      *time.Time
	Retired, Revoked int64
}

// HealthVerification is the newest stored result of the Record's verifier for the tenant (migration 0240), as the verifier wrote it: what it saw at VerifiedAt, never that the Record is current. The words
// of Chain and Anchor are the stored ones; the page says them in words and maps nothing else. NewestMatchedAt is nil when no anchor matched.
type HealthVerification struct {
	VerifiedAt            time.Time
	Chain                 string
	EventsChecked         int64
	Anchor                string
	AnchorsRead, Findings int64
	Voided                int64 // how many findings of that run a verified correction voided (migration 0239): read, and no finding
	NewestMatchedAt       *time.Time
}

// Health is the System health screen's read.
type Health struct {
	AsOf         time.Time
	Connectors   []HealthConnector
	Acknowledged *time.Time // when the newest write a target acknowledged was dispatched; nil when none was
	Failovers    *HealthFailovers
	Keys         []HealthKey
	Verification *HealthVerification // nil when the verifier has stored no result for the tenant: "No data", never a zero result
}

// Health reads the four facts of the login's own tenant. More rows than limit in the connector list or the key list is one ErrUnavailable: a list is never shortened without saying so. The limit is the
// enterprise's page size maximum (a setting of the console with no default, AGENT-16).
func (d *DB) Health(ctx context.Context, clk clock.Clock, limit int) (Health, error) {
	if clk == nil || limit < 1 {
		return Health{}, ErrBadPage
	}
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return Health{}, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	h := Health{AsOf: clk.Now().UTC()}
	if h.Connectors, err = healthConnectors(ctx, tx, limit); err != nil {
		return Health{}, ErrUnavailable
	}
	if err := tx.QueryRow(ctx, `SELECT console_health_acknowledged_t()`).Scan(&h.Acknowledged); err != nil {
		return Health{}, ErrUnavailable
	}
	var total int64
	var latest *time.Time
	if err := tx.QueryRow(ctx, `SELECT o_total, o_latest FROM console_health_failovers_t()`).Scan(&total, &latest); err != nil || total < 0 {
		return Health{}, ErrUnavailable
	}
	if total > 0 {
		if latest == nil {
			return Health{}, ErrUnavailable // a count with no time is not a fact the page can show
		}
		h.Failovers = &HealthFailovers{Total: total, Latest: latest.UTC()}
	}
	if h.Keys, err = healthKeys(ctx, tx, limit); err != nil {
		return Health{}, ErrUnavailable
	}
	if h.Verification, err = healthVerification(ctx, tx); err != nil {
		return Health{}, ErrUnavailable
	}
	return h, nil
}

func healthVerification(ctx context.Context, tx pgx.Tx) (*HealthVerification, error) {
	var v HealthVerification
	var newest *time.Time
	err := tx.QueryRow(ctx, `SELECT o_verified_at, o_chain_outcome, o_events_checked, o_anchor_outcome, o_anchors_checked, o_anchor_findings, o_newest_anchor_at FROM console_health_verification_t()`).
		Scan(&v.VerifiedAt, &v.Chain, &v.EventsChecked, &v.Anchor, &v.AnchorsRead, &v.Findings, &newest)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// the voided count of the newest result by id, in the same transaction (migration 0241): a run is never shown with another run's count
	if err := tx.QueryRow(ctx, `SELECT o_voided FROM console_health_anchor_voided_t()`).Scan(&v.Voided); err != nil {
		return nil, err // a result with no count is not a result the page can say
	}
	v.VerifiedAt = v.VerifiedAt.UTC()
	if newest != nil {
		u := newest.UTC()
		v.NewestMatchedAt = &u
	}
	return &v, nil
}

func healthConnectors(ctx context.Context, tx pgx.Tx, limit int) ([]HealthConnector, error) {
	rows, err := tx.Query(ctx, `SELECT o_connector_id, o_command, o_tier, o_qualified_at, o_valid_until FROM console_health_connectors_t()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HealthConnector
	for rows.Next() {
		if len(out) >= limit {
			return nil, errTooMany
		}
		var c HealthConnector
		if err := rows.Scan(&c.Connector, &c.Command, &c.Tier, &c.QualifiedAt, &c.ValidUntil); err != nil {
			return nil, err
		}
		c.QualifiedAt, c.ValidUntil = c.QualifiedAt.UTC(), c.ValidUntil.UTC()
		out = append(out, c)
	}
	return out, rows.Err()
}

func healthKeys(ctx context.Context, tx pgx.Tx, limit int) ([]HealthKey, error) {
	rows, err := tx.Query(ctx, `SELECT o_identity, o_active_since, o_retired, o_revoked FROM console_health_keys_t()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HealthKey
	for rows.Next() {
		if len(out) >= limit {
			return nil, errTooMany
		}
		var k HealthKey
		if err := rows.Scan(&k.Identity, &k.ActiveSince, &k.Retired, &k.Revoked); err != nil {
			return nil, err
		}
		if k.ActiveSince != nil {
			u := k.ActiveSince.UTC()
			k.ActiveSince = &u
		}
		out = append(out, k)
	}
	return out, rows.Err()
}
