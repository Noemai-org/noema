package db_test

// EXE-18 (A2116; REQ-TRU-017, REQ-SEC-004; INV-12, INV-16): a direct test of migration 0095, the control plane's read of which packs its own tenant is bound to. SYNTHETIC.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

const packSetSig = "public.capability_mode_pack_set_t()"

func (w *packCountWorld) set(t *testing.T, p *pgxpool.Pool) (string, error) {
	t.Helper()
	rows, err := p.Query(ctx(t), `SELECT o_pack_ref || ' ' || o_manifest_sha256 FROM capability_mode_pack_set_t()`)
	if err != nil {
		return "", err
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return strings.Join(got, "\n"), err
}

// The rows are the login's own tenant's, with the hash each was bound with, and never another's; no other login reads them.
func TestThePackSetIsTheLoginsOwnTenants(t *testing.T) {
	w := newPackCountWorld(t)
	if got, err := w.set(t, w.adminA); err != nil || got != "" {
		t.Errorf("a tenant of no pack: %q %v", got, err)
	}
	w.bind(t, "ten_a", "vb@2", tpHashB)
	w.bind(t, "ten_a", "va@1", tpHashA)
	w.bind(t, "ten_b", "vc@1", tpHashA)
	if got, err := w.set(t, w.adminA); err != nil || got != "va@1 "+tpHashA+"\nvb@2 "+tpHashB {
		t.Errorf("tenant A: %q %v", got, err)
	}
	if got, err := w.set(t, w.adminB); err != nil || got != "vc@1 "+tpHashA {
		t.Errorf("tenant B: %q %v", got, err)
	}
	for name, p := range map[string]*pgxpool.Pool{
		"trust":     testpg.TenantLogin(t, w.admin, w.dsn, "trust_rw", "ten_a"),
		"execution": testpg.TenantLogin(t, w.admin, w.dsn, "execution_rw", "ten_a"),
		"edge":      testpg.EmitterLogin(t, w.admin, w.dsn, "ten_a", "core-edge"),
	} {
		if got, err := w.set(t, p); err == nil || !strings.Contains(err.Error(), "SQLSTATE 42501") {
			t.Errorf("%s login: %q %v, want 42501", name, got, err)
		}
	}
}

func TestThePackSetsPrivilegesAreExact(t *testing.T) {
	w := newPackCountWorld(t)
	var shape string
	if err := w.admin.QueryRow(ctx(t), `SELECT concat_ws(' ', p.pronargs, p.proowner::regrole, p.provolatile, p.prosecdef, p.proconfig) FROM pg_proc p WHERE p.oid = $1::regprocedure`, packSetSig).Scan(&shape); err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf(`0 %s s t {"search_path=pg_catalog, pg_temp"}`, w.ownerNm); shape != want {
		t.Errorf("function shape %s, want %s", shape, want)
	}
	assertFunctionACL(t, w.cfWorld, packSetSig, "record_emitter")
	assertTableACL(t, w.cfWorld, "tenant_pack_set", nil)
}
