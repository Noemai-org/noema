package db_test

// PLT-11 (REQ-SEC-004, REQ-DATA-001; INV-11, INV-12; DEBT-06): who can REACH a tenant table, locked for every table and not only the decision tables.
//   1. The grant matrix: every role's privileges on every tenant table are the reviewed ones. A new GRANT, to any role or to PUBLIC, fails here until it is reviewed. TRUNCATE, REFERENCES
//      and TRIGGER are listed on purpose: row-level security does not restrict them.
//   2. Every SECURITY DEFINER function that takes a tenant as an argument is reviewed, with the test that proves a login of another tenant is refused.
//   3. The registry tables (A920) have no row security: every function that touches one is reviewed, and each reads the tenant from the login.
// All of it reads the catalog of a migrated database. All data is SYNTHETIC.

import (
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

var grantRoles = []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "record_read", "record_verify", "evidence_verify", "record_emitter", "record_append", "noema_migrator"}

// directPrivileges is what the ACLs of the table and of its columns grant to the role ITSELF (the owner has all by default): the group role is the unit of review, and a login inherits
// from it. Membership is left out on purpose: roles are cluster-wide and other tests add members to them.
func directPrivileges(t *testing.T, pool *pgxpool.Pool, table, role string) string {
	t.Helper()
	rows, err := pool.Query(ctx(t), `
		SELECT DISTINCT a.privilege_type FROM pg_class c, aclexplode(coalesce(c.relacl, acldefault('r', c.relowner))) a, pg_roles r
		 WHERE c.oid = ('public.' || $1)::regclass AND r.rolname = $2 AND a.grantee = r.oid
		UNION
		SELECT DISTINCT a.privilege_type FROM pg_attribute at, aclexplode(at.attacl) a, pg_roles r
		 WHERE at.attrelid = ('public.' || $1)::regclass AND at.attacl IS NOT NULL AND r.rolname = $2 AND a.grantee = r.oid`, table, role)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		have[p] = true
	}
	out := ""
	for _, p := range []struct{ l, p string }{{"S", "SELECT"}, {"I", "INSERT"}, {"U", "UPDATE"}, {"D", "DELETE"}, {"T", "TRUNCATE"}, {"R", "REFERENCES"}, {"G", "TRIGGER"}} {
		if have[p.p] {
			out += p.l
		}
	}
	return out
}

// REQ-SEC-004 (PLT-11): the privileges of every role on every tenant table are exactly the reviewed ones (S select, I insert, U update, D delete, T truncate, R references, G trigger),
// and PUBLIC holds none. Read through has_any_column_privilege / has_table_privilege, so a column grant and an inherited grant count.
func TestEveryTenantTableHasOnlyTheReviewedGrants(t *testing.T) {
	pool := migrated(t)
	tables := catalogTenantTables(t, pool)
	seen := map[string]bool{}
	for _, tb := range tables {
		seen[tb] = true
		want, ok := reviewedGrants[tb]
		if !ok {
			t.Errorf("%s holds a tenant_id and has no reviewed grants: review who may reach it, then add it to reviewedGrants", tb)
			continue
		}
		for _, role := range grantRoles {
			got := directPrivileges(t, pool, tb, role)
			if got != want[role] {
				t.Errorf("%s: role %s holds %q, reviewed %q", tb, role, got, want[role])
			}
		}
		var pub int
		if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM pg_class c, aclexplode(c.relacl) a WHERE c.oid = ('public.' || $1)::regclass AND a.grantee = 0`, tb).Scan(&pub); err != nil || pub != 0 {
			t.Errorf("%s: PUBLIC holds %d privileges on it (%v), want none", tb, pub, err)
		}
		var colPub int
		if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM pg_attribute at, aclexplode(at.attacl) a WHERE at.attrelid = ('public.' || $1)::regclass AND at.attacl IS NOT NULL AND a.grantee = 0`, tb).Scan(&colPub); err != nil || colPub != 0 {
			t.Errorf("%s: PUBLIC holds %d column privileges on it (%v), want none", tb, colPub, err)
		}
	}
	for tb := range reviewedGrants {
		if !seen[tb] {
			t.Errorf("reviewedGrants names %s, which no longer holds a tenant_id", tb)
		}
	}
}

// No runtime power role may hold DELETE, TRUNCATE, REFERENCES or TRIGGER on a tenant table: TRUNCATE and REFERENCES ignore row security, and none of the five powers deletes a row.
// The owner roles (noema_migrator, record_append) are the provisioning and Record-function owners, never a runtime login (A920).
func TestNoRuntimePowerRoleCanTruncateDeleteReferenceOrTriggerATenantTable(t *testing.T) {
	for tb, byRole := range reviewedGrants {
		for _, role := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "record_read", "record_verify", "evidence_verify", "record_emitter"} {
			if strings.ContainsAny(byRole[role], "DTRG") {
				t.Errorf("reviewedGrants gives %s %q on %s: a runtime role may not delete, truncate, reference or trigger a tenant table", role, byRole[role], tb)
			}
		}
	}
	if len(reviewedGrants) == 0 {
		t.Fatal("reviewedGrants is empty: nothing was checked")
	}
}

type tenantArgDefiner struct {
	executors string // the non-superuser roles that can execute it, sorted
	guard     string // why a login of another tenant is refused
	test      string // "<file>: <TestName>" that proves it (the file must contain the test), or "" for a function no runtime role can execute
}

// REQ-SEC-004, INV-12 (PLT-11): a SECURITY DEFINER function that is handed a tenant must not trust it. Every one is listed with the roles that can run it and the test that shows a
// login of another tenant is refused. A new one fails here.
func TestEverySecurityDefinerFunctionThatTakesATenantArgumentHasBeenReviewed(t *testing.T) {
	pool := migrated(t)
	rows, err := pool.Query(ctx(t), `
		SELECT p.proname, coalesce((SELECT string_agg(coalesce(r.rolname, 'PUBLIC'), ',' ORDER BY coalesce(r.rolname, 'PUBLIC')) FROM aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
		        LEFT JOIN pg_roles r ON r.oid = a.grantee WHERE a.privilege_type = 'EXECUTE' AND (a.grantee = 0 OR r.rolname = ANY($1))), '')
		  FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = 'public' AND p.prokind = 'f' AND p.prosecdef
		   AND EXISTS (SELECT 1 FROM unnest(coalesce(p.proargnames, '{}')) a WHERE a ILIKE '%tenant%')
		 ORDER BY 1`, grantRoles)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var name, execs string
		if err := rows.Scan(&name, &execs); err != nil {
			t.Fatal(err)
		}
		seen[name] = true
		want, ok := reviewedTenantArgDefiners[name]
		if !ok {
			t.Errorf("%s is SECURITY DEFINER, takes a tenant argument and has not been reviewed: show that a login of another tenant is refused, then list it", name)
			continue
		}
		if want.executors != execs {
			t.Errorf("%s: executable by %q, reviewed %q", name, execs, want.executors)
		}
		for _, r := range strings.Split(execs, ",") {
			switch r {
			case "", "noema_migrator", "record_append":
			default:
				if want.test == "" {
					t.Errorf("%s: the runtime role %s can execute it and no test is named", name, r)
				}
			}
		}
		if want.guard == "" {
			t.Errorf("%s: the reviewed entry has no guard", name)
		}
		if want.test != "" {
			file, fn, _ := strings.Cut(want.test, ": ")
			src, err := os.ReadFile("../../" + file)
			if err != nil {
				t.Errorf("%s: the named test file %s cannot be read: %v", name, file, err)
			} else if !strings.Contains(string(src), "func "+fn+"(") {
				t.Errorf("%s: %s does not contain the test %s", name, file, fn)
			}
		}
	}
	for name := range reviewedTenantArgDefiners {
		if !seen[name] {
			t.Errorf("reviewedTenantArgDefiners names %s, which no longer takes a tenant argument or is not SECURITY DEFINER", name)
		}
	}
}

type registryTouch struct {
	how       string // "session_user": reads the login's own mapping; "login_tenant": takes the tenant from decision_login_tenant(); "provisioning": no runtime role may execute it
	executors string
}

// REQ-SEC-004 (A920, PLT-11): the four registry tables (tenant_class of migration 0204 is the fourth) carry no row security (migrations 0052, 0054, and tenant_login of 0004: no runtime role holds a privilege on them). So the
// functions that touch them ARE the isolation: each reads the tenant of the connecting login, or is provisioning that no runtime role can execute. A new function over a registry fails here.
func TestEveryFunctionThatTouchesARegistryTableHasBeenReviewed(t *testing.T) {
	pool := migrated(t)
	rows, err := pool.Query(ctx(t), `
		SELECT p.proname || '(' || pg_get_function_identity_arguments(p.oid) || ')', p.prosrc,
		       coalesce((SELECT string_agg(coalesce(r.rolname, 'PUBLIC'), ',' ORDER BY coalesce(r.rolname, 'PUBLIC')) FROM aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
		                  LEFT JOIN pg_roles r ON r.oid = a.grantee WHERE a.privilege_type = 'EXECUTE' AND (a.grantee = 0 OR r.rolname = ANY($1))), '')
		  FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = 'public' AND p.prokind = 'f' AND p.prosrc ~ '\m(tenant_login|exposure_envelope|tenant_pack_set|tenant_class)\M'
		 ORDER BY 1`, grantRoles)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var sig, src, execs string
		if err := rows.Scan(&sig, &src, &execs); err != nil {
			t.Fatal(err)
		}
		name, _, _ := strings.Cut(sig, "(")
		seen[name] = true
		want, ok := reviewedRegistryTouches[name]
		if !ok {
			t.Errorf("%s reads or writes a registry table and has not been reviewed", sig)
			continue
		}
		if want.executors != execs {
			t.Errorf("%s: executable by %q, reviewed %q", name, execs, want.executors)
		}
		switch want.how {
		case "session_user":
			if !strings.Contains(src, "session_user") {
				t.Errorf("%s is reviewed as reading the mapping by session_user and its body does not use it", name)
			}
		case "login_tenant":
			if !strings.Contains(src, "login_tenant()") {
				t.Errorf("%s is reviewed as taking the tenant from the login mapping and its body does not call it", name)
			}
		case "provisioning":
			for _, r := range strings.Split(execs, ",") {
				switch r {
				case "", "noema_migrator", "record_append":
				default:
					t.Errorf("%s is provisioning and the role %s can execute it", name, r)
				}
			}
		default:
			t.Errorf("%s: unknown review kind %q", name, want.how)
		}
	}
	for name := range reviewedRegistryTouches {
		if !seen[name] {
			t.Errorf("reviewedRegistryTouches names %s, which no longer touches a registry table", name)
		}
	}
}
