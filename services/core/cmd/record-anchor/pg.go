package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/anchorstatus"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

// errUnrestrictedLogin is the refusal of a login that is not the restricted verification login (OD-06).
var errUnrestrictedLogin = errors.New("record-anchor: the login is not the restricted verification login")

// pgDatabase is the Record as the verification login sees it.
type pgDatabase struct{ pool *pgxpool.Pool }

// Tenants lists every tenant the verifier would verify: a tenant row, a chain head or an event. The publisher skips one with no head.
func (d pgDatabase) Tenants(ctx context.Context) ([]string, error) {
	rows, err := d.pool.Query(ctx, `SELECT tenant_id FROM tenant UNION SELECT tenant_id FROM record_chain_head UNION SELECT tenant_id FROM record_event ORDER BY 1`)
	if err != nil {
		return nil, fmt.Errorf("record-anchor: list tenants: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("record-anchor: list tenants: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Head reads the tenant's chain head row. A tenant that has never written has none: ok is false and there is nothing to anchor.
func (d pgDatabase) Head(ctx context.Context, tenantID string) (anchor.Head, bool, error) {
	var h anchor.Head
	err := d.pool.QueryRow(ctx, `SELECT seq, hash FROM record_chain_head WHERE tenant_id = $1`, tenantID).Scan(&h.Seq, &h.Hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return anchor.Head{}, false, nil
	}
	if err != nil {
		return anchor.Head{}, false, fmt.Errorf("record-anchor: read the head: %w", err)
	}
	return h, true, nil
}

func (d pgDatabase) verifier(a verify.Alerts, m verify.Metrics, anchors verify.AnchorChecker, clk clock.Clock, results verify.ResultStore, pinned []verify.PinnedKey) runner {
	return &verify.Verifier{DB: d.pool, Alerts: a, Metrics: m, Clock: clk, Anchors: anchors, Results: results, Corrections: verify.RecordEvidence{DB: d.pool}, PinnedCorrectionKeys: pinned}
}

func (d pgDatabase) results() anchorstatus.Source { return anchorstatus.PGSource{DB: d.pool} }

// preflight refuses any login but the restricted verification login: not a superuser, a member of record_verify, and no INSERT, UPDATE, DELETE or TRUNCATE on the Record tables (OD-06). A run as the
// administrator or as a power's login would pass and prove nothing about the roles.
func preflight(ctx context.Context, pool *pgxpool.Pool) error {
	var super, member, writes bool
	err := pool.QueryRow(ctx, `SELECT r.rolsuper, pg_has_role(current_user, 'record_verify', 'MEMBER'),
		has_table_privilege(current_user, 'record_event', 'INSERT,UPDATE,DELETE,TRUNCATE') OR has_table_privilege(current_user, 'record_chain_head', 'INSERT,UPDATE,DELETE,TRUNCATE')
		FROM pg_roles r WHERE r.rolname = current_user`).Scan(&super, &member, &writes)
	if err != nil {
		return fmt.Errorf("record-anchor: read the login's privileges: %w", err)
	}
	if super || !member || writes {
		return errUnrestrictedLogin
	}
	return nil
}

// openDatabase connects, checks the login and returns the Record as that login sees it. The connection string is a credential: it is read, used and never printed.
func openDatabase(ctx context.Context, dsn string) (database, func(), error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, nil, errors.New("record-anchor: the connection string is not valid")
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, nil, errors.New("record-anchor: the connection could not be set up")
	}
	if err := preflight(ctx, pool); err != nil {
		pool.Close()
		return nil, nil, err
	}
	if err := verifierCannotWriteResults(ctx, pool); err != nil {
		pool.Close()
		return nil, nil, err
	}
	return pgDatabase{pool}, pool.Close, nil
}
