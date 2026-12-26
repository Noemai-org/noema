package modegate_test

// TRU-25 (A1836; REQ-TRU-017, REQ-SEC-004; INV-03, INV-12, INV-17): grant_mode_binding is keyed by (tenant_id, grant_id) everywhere: its own key, its foreign key to decision_grant and its lookup. A
// binding row of one tenant can never name another tenant's grant. All data is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// REQ-SEC-004, INV-12: the foreign key to decision_grant is (tenant_id, grant_id), and decision_grant carries the matching unique key. With grant_id alone, tenant A's trust login could store a
// binding row of tenant A that names tenant B's grant (the foreign-key check bypasses row security).
func TestABindingCannotNameAnotherTenantsGrant(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	w.set(tenantB, 0, true, modes.WriteGoverned)
	gB := w.grant(tenantB)
	bA, err := w.authorize(tenantA, step(tenantA))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.bind(tenantA, gB, bA); err == nil {
		t.Fatal("tenant A's login stored a binding that names tenant B's grant")
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM grant_mode_binding`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows after the refused binding: %d %v", n, err)
	}
	// the tenant's own grant binds, and B's grant is still free for B
	gA := w.grant(tenantA)
	if err := w.bind(tenantA, gA, bA); err != nil {
		t.Fatalf("A's own grant: %v", err)
	}
	bB, err := w.authorize(tenantB, step(tenantB))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.bind(tenantB, gB, bB); err != nil {
		t.Fatalf("B's own grant after A's refused attempt: %v", err)
	}
}

// REQ-SEC-004: the key and the foreign key are on the pair, read from the catalogue (the exact column lists, in order).
func TestTheBindingKeyAndForeignKeyAreTenantAndGrant(t *testing.T) {
	w := newWorld(t)
	rows, err := w.admin.Query(ctx(t), `SELECT c.conname, c.contype::text,
		(SELECT string_agg(a.attname, ',' ORDER BY k.ord) FROM unnest(c.conkey) WITH ORDINALITY k(attnum, ord) JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum),
		CASE WHEN c.confrelid = 0 THEN '' ELSE c.confrelid::regclass::text END,
		coalesce((SELECT string_agg(a.attname, ',' ORDER BY k.ord) FROM unnest(c.confkey) WITH ORDINALITY k(attnum, ord) JOIN pg_attribute a ON a.attrelid = c.confrelid AND a.attnum = k.attnum), '')
		FROM pg_constraint c WHERE c.conrelid = 'grant_mode_binding'::regclass AND c.contype IN ('p', 'f', 'u') ORDER BY c.conname`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	for rows.Next() {
		var name, typ, cols, ref, refcols string
		if err := rows.Scan(&name, &typ, &cols, &ref, &refcols); err != nil {
			t.Fatal(err)
		}
		got[name] = typ + "|" + cols + "|" + ref + "|" + refcols
	}
	want := map[string]string{
		"grant_mode_binding_pkey":        "p|tenant_id,grant_id||",
		"grant_mode_binding_grant_fkey":  "f|tenant_id,grant_id|decision_grant|tenant_id,grant_id",
		"grant_mode_binding_config_fkey": "f|tenant_id,capability_id,segment,config_version|capability_mode_config|tenant_id,capability_id,segment,config_version",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q want %q", k, got[k], v)
		}
	}
	for k, v := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("unexpected constraint %s = %q", k, v)
		}
	}
	// the lookup index leads with the tenant
	var idx string
	if err := w.admin.QueryRow(ctx(t), `SELECT string_agg(a.attname, ',' ORDER BY k.ord) FROM pg_index i JOIN pg_class ic ON ic.oid = i.indexrelid
		JOIN LATERAL unnest(i.indkey::int2[]) WITH ORDINALITY k(attnum, ord) ON true JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum
		WHERE ic.relname = 'grant_mode_binding_config_idx'`).Scan(&idx); err != nil || idx != "tenant_id,capability_id,segment,config_version" {
		t.Errorf("grant_mode_binding_config_idx columns: %q %v", idx, err)
	}
	// the matching unique key on the table the foreign key points at
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM pg_constraint c WHERE c.conrelid = 'decision_grant'::regclass AND c.contype = 'u'
		AND (SELECT string_agg(a.attname, ',' ORDER BY k.ord) FROM unnest(c.conkey) WITH ORDINALITY k(attnum, ord) JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum) = 'tenant_id,grant_id'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("decision_grant unique (tenant_id, grant_id): %d %v", n, err)
	}
}

// REQ-SEC-004: each tenant's lookup sees its own row only, with both tenants holding a binding; a read of the other's grant id is empty, named as either tenant.
func TestEachTenantsLookupSeesOnlyItsOwnBinding(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	w.set(tenantB, 0, true, modes.WriteGoverned)
	idA, _, err := w.issue(tenantA)
	if err != nil {
		t.Fatal(err)
	}
	idB, _, err := w.issue(tenantB)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		reader, id string
		visible    bool
	}{{tenantA, idA, true}, {tenantB, idB, true}, {tenantA, idB, false}, {tenantB, idA, false}} {
		var n int
		if err := w.exec[c.reader].QueryRow(ctx(t), `SELECT count(*) FROM grant_mode_binding WHERE grant_id = $1`, c.id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if (n == 1) != c.visible || n > 1 {
			t.Errorf("%s reading %s: %d rows, visible want %v", c.reader, c.id, n, c.visible)
		}
	}
}

// REQ-SEC-004, INV-12: tenant A's trust login cannot insert a row for tenant B, even one whose grant and setting are B's own and valid (the insert policy names the login's tenant).
func TestATenantLoginCannotInsertAnotherTenantsBinding(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	w.set(tenantB, 0, true, modes.WriteGoverned)
	gB := w.grant(tenantB)
	if _, err := w.trust[tenantA].Exec(ctx(t), `INSERT INTO grant_mode_binding (tenant_id, grant_id, capability_id, segment, config_version, effective_mode) VALUES ($1, $2, $3, '', 1, 'GOVERNED')`, tenantB, gB, capID); err == nil {
		t.Fatal("tenant A's login stored a binding row of tenant B")
	}
}
