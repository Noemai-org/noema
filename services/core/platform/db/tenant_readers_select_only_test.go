package db_test

// PLT-11 (REQ-SEC-004, REQ-AUD-005, REQ-DATA-001; INV-11, INV-12; A2261): every role of allTenantReaders, the logins that read EVERY tenant's rows on purpose, holds SELECT and nothing else, on
// every relation of the public schema, tenant table or not. The catalog is read for the EFFECTIVE privilege (through role membership and PUBLIC), at table level and, where the table level
// is not held, column by column. The one exception is a write that a person reviewed and wrote down in reviewedReaderWrites with its reason; a write that is not listed fails here, and a
// listed write that the catalog no longer shows fails too, so the list cannot rot. Functions are out of scope: who may EXECUTE a definer is reviewed in reviewedTenantArgDefiners.

import (
	"sort"
	"testing"
)

func TestEveryAllTenantReaderHoldsSelectOnly(t *testing.T) {
	pool := migrated(t)
	if len(allTenantReaders) == 0 {
		t.Fatal("allTenantReaders is empty: nothing was checked")
	}
	found := map[string]bool{}
	for role := range allTenantReaders {
		var exists bool
		if err := pool.QueryRow(ctx(t), `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)`, role).Scan(&exists); err != nil || !exists {
			t.Fatalf("%s is in allTenantReaders and is not a role of the database (%v)", role, err)
		}
		rows, err := pool.Query(ctx(t), `
			SELECT c.relname, '' AS col, p AS priv FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace,
			       unnest(ARRAY['INSERT','UPDATE','DELETE','TRUNCATE','REFERENCES','TRIGGER']) AS p
			 WHERE n.nspname = 'public' AND c.relkind IN ('r','p','v','m','f') AND has_table_privilege($1, c.oid, p)
			UNION ALL
			SELECT c.relname, a.attname, p FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped,
			       unnest(ARRAY['INSERT','UPDATE','REFERENCES']) AS p
			 WHERE n.nspname = 'public' AND c.relkind IN ('r','p','v','m','f') AND NOT has_table_privilege($1, c.oid, p) AND has_column_privilege($1, c.oid, a.attnum, p)
			 ORDER BY 1, 2, 3`, role)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var rel, col, priv string
			if err := rows.Scan(&rel, &col, &priv); err != nil {
				t.Fatal(err)
			}
			key := role + " " + priv + " on " + rel
			if col != "" {
				key += "." + col
			}
			found[key] = true
			if _, reviewed := reviewedReaderWrites[key]; !reviewed {
				t.Errorf("%s holds a write privilege: %s. An all-tenant reader holds SELECT only; remove it, or review it and add it to reviewedReaderWrites with the reason", role, key)
			}
		}
		rows.Close()
	}
	var stale []string
	for key := range reviewedReaderWrites {
		if !found[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("reviewedReaderWrites names %q, which the catalog no longer shows", key)
	}
}

// RED (A2261): no write is reviewed yet.
var reviewedReaderWrites = map[string]string{}
