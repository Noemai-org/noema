package main

// The database reader of the tenant's pack bindings (TRU-19, N16; REQ-TRU-016; INV-12, INV-14), read through the tenant's own Trust login. The table is a registry that no power can read (A920);
// the login reads its own tenant's rows through tenant_pack_set_of_login() (migration 0054), whose tenant is the login's and never an argument.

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

// pgPackBindings reads the tenant's pack set through db, which is the Trust login of the tenant.
type pgPackBindings struct{ db queryer }

var _ packSetBindings = pgPackBindings{}

// Bindings returns the bound packs of the tenant of db's login, in the order of their refs. The tenant is the login's: the argument names the tenant the caller means and the database never
// reads it, so a login asked for another tenant's set gets its own.
func (p pgPackBindings) Bindings(ctx context.Context, _ string) ([]packset.Binding, error) {
	rows, err := p.db.Query(ctx, `SELECT pack_ref, manifest_sha256, locale FROM tenant_pack_set_of_login() ORDER BY pack_ref`)
	if err != nil {
		return nil, errPackBindingsRead
	}
	defer rows.Close()
	var out []packset.Binding
	for rows.Next() {
		var b packset.Binding
		var locale *string // NULL: a binding made with no locale
		if err := rows.Scan(&b.Ref, &b.ManifestSHA256, &locale); err != nil {
			return nil, errPackBindingsRead
		}
		if locale != nil {
			b.Locale = *locale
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
