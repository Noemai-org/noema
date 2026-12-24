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
	_, err := w.admin.Exec(c, `SELECT bind_tenant_pack($1, $2, $3, 'en-NG')`, tenant, ref, hash)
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
	rows, err := w.trustA.Query(ctx(t), `SELECT pack_ref, manifest_sha256, bound_by FROM tenant_pack_set_of_login()`)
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
	var nb int
	if err := w.trustB.QueryRow(ctx(t), `SELECT count(*) FROM tenant_pack_set_of_login()`).Scan(&nb); err != nil || nb != 1 {
		t.Fatalf("ten_b's login reads %d rows (%v), want its own 1", nb, err)
	}
}

// REQ-TRU-016 (Security: the binding is written by the provisioning command only): no runtime login inserts a binding, and only the provisioning function's caller can call it.
func TestNoRuntimeLoginWritesABinding(t *testing.T) {
	w := newCfWorld(t)
	c := ctx(t)
	_, err := w.trustA.Exec(c, `INSERT INTO tenant_pack_set (tenant_id, pack_ref, manifest_sha256, bound_by) VALUES ('ten_a', 'va@1', $1, 'x')`, tpHashA)
	wantRefused(t, err)
	_, err = w.trustA.Exec(c, `SELECT bind_tenant_pack('ten_a', 'va@1', $1, 'en-NG')`, tpHashA)
	wantRefused(t, err)
	_, err = w.execA.Exec(c, `SELECT bind_tenant_pack('ten_a', 'va@1', $1, 'en-NG')`, tpHashA)
	wantRefused(t, err)
	if _, err := w.execA.Exec(c, `SELECT 1 FROM tenant_pack_set`); err == nil {
		t.Fatal("Execution reads the pack set")
	}
	if _, err := w.execA.Exec(c, `SELECT 1 FROM tenant_pack_set_of_login()`); err == nil {
		t.Fatal("Execution calls the pack set reader")
	}
	if _, err := w.trustA.Exec(c, `SELECT 1 FROM tenant_pack_set`); err == nil {
		t.Fatal("Trust reads the table itself: it reads through tenant_pack_set_of_login() only (A920)")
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

// REQ-AUD-001: a binding is never updated, deleted or truncated, by any role. No power role holds a privilege on the table; Trust reads its own tenant's rows through a definer function.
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
	// A920: a registry table, as tenant_login is. No power login holds any privilege on it; Trust reads its own tenant's rows through tenant_pack_set_of_login() (the reader of the test above).
	for _, role := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "record_append"} {
		var any bool
		if err := w.admin.QueryRow(ctx(t), `SELECT has_table_privilege($1, 'public.tenant_pack_set', 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')`, role).Scan(&any); err != nil || any {
			t.Errorf("%s holds a privilege on tenant_pack_set (%v, %v)", role, any, err)
		}
	}
	if n := countRows(t, w.admin, "tenant_pack_set"); n != 1 {
		t.Fatalf("%d rows, want 1", n)
	}
}

// REQ-TRU-016, REQ-SEC-004 (A1011; C2's read of 0054, findings 2 and 7): who may bind a pack to a tenant, and so choose the rules that govern it, is asserted for every role the database knows, not
// for the two that happen to be tried. bind_tenant_pack is executable by its owner (the migrating role) and nobody else; tenant_pack_set_of_login is executable by Trust's login group and nobody
// else; PUBLIC holds neither. A GRANT EXECUTE to any other role, group or PUBLIC in a later migration fails this test.
func TestNoRoleButTheOwnerBindsAPackAndOnlyTrustReadsTheSet(t *testing.T) {
	w := newCfWorld(t)
	roles := append(append([]string{}, groupRolesForProvisioning...), "evidence_verify")
	for _, fn := range []struct {
		sig     string
		allowed map[string]bool
	}{
		{"public.bind_tenant_pack(text, text, text, text)", map[string]bool{}},
		{"public.tenant_pack_set_of_login()", map[string]bool{"trust_rw": true}},
	} {
		for _, role := range roles {
			var can bool
			if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege($1, $2::regprocedure, 'EXECUTE')`, role, fn.sig).Scan(&can); err != nil {
				t.Fatalf("%s for %s: %v", fn.sig, role, err)
			}
			if can != fn.allowed[role] {
				t.Errorf("%s: EXECUTE for %s is %v, want %v", fn.sig, role, can, fn.allowed[role])
			}
		}
		var public bool
		if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege('public', $1::regprocedure, 'EXECUTE')`, fn.sig).Scan(&public); err != nil || public {
			t.Errorf("%s is executable by PUBLIC (%v, %v)", fn.sig, public, err)
		}
	}
	// No role but the owner holds any privilege on the table either: Trust's group, Execution's and the verify and read roles included (the loop of the test above covers six; this adds the rest).
	for _, role := range roles {
		var any bool
		if err := w.admin.QueryRow(ctx(t), `SELECT has_table_privilege($1, 'public.tenant_pack_set', 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')`, role).Scan(&any); err != nil || any {
			t.Errorf("%s holds a privilege on tenant_pack_set (%v, %v)", role, any, err)
		}
	}
	var public bool
	if err := w.admin.QueryRow(ctx(t), `SELECT has_table_privilege('public', 'public.tenant_pack_set', 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')`).Scan(&public); err != nil || public {
		t.Errorf("PUBLIC holds a privilege on tenant_pack_set (%v, %v)", public, err)
	}
}
