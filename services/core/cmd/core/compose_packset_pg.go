package main

// The database reader of the tenant's pack bindings (TRU-19, N16; REQ-TRU-016; INV-12, INV-14), read through the tenant's own Trust login. Row security shows that login its tenant's rows
// only (migration 0054).

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// queryer is the part of a pool the reader uses.
type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// pgPackBindings reads tenant_pack_set through db, which is the Trust login of the tenant.
type pgPackBindings struct{ db queryer }

var _ packSetBindings = pgPackBindings{}

// Bindings returns the tenant's bound packs in the order of their refs.
func (p pgPackBindings) Bindings(ctx context.Context, tenantID string) ([]packset.Binding, error) {
	rows, err := p.db.Query(ctx, `SELECT pack_ref, manifest_sha256 FROM tenant_pack_set WHERE tenant_id = $1 ORDER BY pack_ref`, tenantID)
	if err != nil {
		return nil, errPackBindingsRead
	}
	defer rows.Close()
	var out []packset.Binding
	for rows.Next() {
		var b packset.Binding
		if err := rows.Scan(&b.Ref, &b.ManifestSHA256); err != nil {
			return nil, errPackBindingsRead
		}
		out = append(out, b)
	}
	if rows.Err() != nil {
		return nil, errPackBindingsRead
	}
	return out, nil
}

// errPackBindingsRead is the one text of a failed read: it names no table, statement, tenant or driver message (AGENT-13).
var errPackBindingsRead = errors.New("cmd/core: the tenant's pack bindings could not be read")
