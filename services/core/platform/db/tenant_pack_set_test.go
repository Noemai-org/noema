package db_test

// TRU-19 (N16), migration 0054: the pack set of a tenant (REQ-TRU-016, REQ-SEC-004, INV-14). The binding is written by the provisioning function only, never by a runtime login; Trust reads its own
// tenant's rows under forced row security. These tests connect as real logins against a real PostgreSQL. All data is SYNTHETIC.

import (
	"strings"
	"testing"
)

const (
	tpHashA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	tpHashB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func (w *cfWorld) bindPack(tenant, ref, hash string) error {
	c, cancel := cfCtx()
	defer cancel()
	_, err := w.admin.Exec(c, `SELECT bind_tenant_pack($1, $2, $3)`, tenant, ref, hash)
	return err
}

// REQ-TRU-016: two packs bind to one tenant; Trust reads exactly its own tenant's bindings.
func TestTwoPacksBindToOneTenantAndTrustReadsItsOwn(t *testing.T) {
	w := newCfWorld(t)
	if err := w.bindPack("ten_a", "va@1", tpHashA); err != nil {
		t.Fatal(err)
	}
	if err := w.bindPack("ten_a", "vb@2", tpHashB); err != nil {
		t.Fatal(err)
	}
	if err := w.bindPack("ten_b", "va@1", tpHashA); err != nil {
		t.Fatal(err)
	}
	var caller string
	if err := w.admin.QueryRow(ctx(t), `SELECT session_user`).Scan(&caller); err != nil {
		t.Fatal(err)
	}
	rows, err := w.trustA.Query(ctx(t), `SELECT pack_ref, manifest_sha256, bound_by FROM tenant_pack_set ORDER BY pack_ref`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var refs []string
	for rows.Next() {
		var ref, hash, by string
		if err := rows.Scan(&ref, &hash, &by); err != nil {
			t.Fatal(err)
		}
		if by != caller { // bound_by is the calling login (session_user), never a parameter
			t.Errorf("%s: bound_by %q, want the provisioning login %q", ref, by, caller)
		}
		refs = append(refs, ref)
	}
	if strings.Join(refs, ",") != "va@1,vb@2" {
		t.Fatalf("ten_a's login reads %v", refs)
	}
	if n := countRows(t, w.trustB, "tenant_pack_set"); n != 1 {
		t.Fatalf("ten_b's login reads %d rows, want its own 1", n)
	}
}

// REQ-TRU-016 (Security: the binding is written by the provisioning command only): no runtime login inserts a binding, and only the provisioning function's caller can call it.
func TestNoRuntimeLoginWritesABinding(t *testing.T) {
	w := newCfWorld(t)
	c := ctx(t)
	_, err := w.trustA.Exec(c, `INSERT INTO tenant_pack_set (tenant_id, pack_ref, manifest_sha256, bound_by) VALUES ('ten_a', 'va@1', $1, 'x')`, tpHashA)
	wantRefused(t, err)
	_, err = w.trustA.Exec(c, `SELECT bind_tenant_pack('ten_a', 'va@1', $1)`, tpHashA)
	wantRefused(t, err)
	_, err = w.execA.Exec(c, `SELECT bind_tenant_pack('ten_a', 'va@1', $1)`, tpHashA)
	wantRefused(t, err)
	if _, err := w.execA.Exec(c, `SELECT 1 FROM tenant_pack_set`); err == nil {
		t.Fatal("Execution reads the pack set")
	}
	if n := countRows(t, w.admin, "tenant_pack_set"); n != 0 {
		t.Fatalf("%d rows after the refusals", n)
	}
}

// REQ-TRU-016: one binding per pack_ref and one version per vertical in a tenant; a malformed ref or hash and an unknown tenant are refused.
func TestBindingsAreUniqueWellFormedAndForARealTenant(t *testing.T) {
	w := newCfWorld(t)
	if err := w.bindPack("ten_a", "va@1", tpHashA); err != nil {
		t.Fatal(err)
	}
	wantSQLState(t, w.bindPack("ten_a", "va@1", tpHashA), "23505")
	wantSQLState(t, w.bindPack("ten_a", "va@2", tpHashB), "23505") // a second version of one vertical in one tenant
	if err := w.bindPack("ten_b", "va@2", tpHashB); err != nil {   // another tenant may run another version
		t.Fatal(err)
	}
	for _, ref := range []string{"", "va", "va@0", "VA@1", "va@1@2", "1a@1", "va@1234567890"} {
		wantState(t, w.bindPack("ten_a", ref, tpHashA), "23")
	}
	for _, h := range []string{"", "sha256:xyz", strings.Repeat("a", 64), "sha256:" + strings.Repeat("A", 64)} {
		wantState(t, w.bindPack("ten_a", "vb@1", h), "23")
	}
	wantState(t, w.bindPack("ten_zz", "va@1", tpHashA), "23")
}

// REQ-AUD-001: a binding is never updated, deleted or truncated, by any role. The table has forced row security bound to the login's tenant, for Trust only.
func TestBindingsAreInsertOnlyAndTenantScoped(t *testing.T) {
	w := newCfWorld(t)
	if err := w.bindPack("ten_a", "va@1", tpHashA); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{`UPDATE tenant_pack_set SET manifest_sha256 = '` + tpHashB + `'`, `DELETE FROM tenant_pack_set`, `TRUNCATE tenant_pack_set`} {
		if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was allowed", stmt)
		}
		if _, err := w.trustA.Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was allowed to Trust", stmt)
		}
	}
	var enabled, forced bool
	if err := w.admin.QueryRow(ctx(t), `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'public.tenant_pack_set'::regclass`).Scan(&enabled, &forced); err != nil || !enabled || !forced {
		t.Fatalf("row security enabled=%v forced=%v: %v", enabled, forced, err)
	}
	if n := countRows(t, w.admin, "tenant_pack_set"); n != 1 {
		t.Fatalf("%d rows, want 1", n)
	}
}
