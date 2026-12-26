package db_test

// PLT-11 (REQ-SEC-004, REQ-DATA-001; INV-11, INV-12; DEBT-06; SR condition 2 of noema#1618, A2003): the matrix attacks the roles it lists. This file closes the other direction:
// every role that holds a privilege on a tenant table, read from the catalog, must be a role the matrix exercises, so a grant to a new role cannot go untested.
// A role that holds a privilege and is not exercised fails here, naming the role and the table. All names are SYNTHETIC test data.

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// matrixExercisedRoles are the roles runMatrix attacks every tenant table with (the group role of each actor). runMatrix asserts that its actors are exactly these roles.
var matrixExercisedRoles = map[string]bool{
	"trust_rw": true, "execution_rw": true, "outcome_rw": true, "evidence_rw": true, "orchestrator_rw": true, "record_read": true,
	"record_emitter": true, "record_verify": true, "record_verify_result": true, "evidence_verify": true, "noema_migrator": true,
}

// assertActorsAreTheExercisedRoles fails when the matrix attacks a role that matrixExercisedRoles does not list, or lists a role that no actor attacks, so the list the catalog
// check trusts is the list the matrix runs. The migration login is an actor only in the non-superuser shape, so migratorPresent says whether it must be there.
func assertActorsAreTheExercisedRoles(t *testing.T, actors []matrixActor, migratorPresent bool) {
	t.Helper()
	ran := map[string]bool{}
	for _, a := range actors {
		ran[a.role] = true
	}
	for role := range ran {
		if !matrixExercisedRoles[role] {
			t.Errorf("the matrix attacks role %s, which matrixExercisedRoles does not list", role)
		}
	}
	for role := range matrixExercisedRoles {
		if !ran[role] && (role != "noema_migrator" || migratorPresent) {
			t.Errorf("matrixExercisedRoles lists %s, which no actor of the matrix attacks", role)
		}
	}
}

// notExercisedByTheMatrix are the roles that hold a privilege on a tenant table and are not attacked by the matrix, each with the reason. A role listed here must not be able to log in.
var notExercisedByTheMatrix = map[string]string{
	"record_append": "owner of the Record tables and of the Record functions (A920): never a login; the Record append and verify tests run its functions as the definer",
}

// rolesHoldingAPrivilege returns, for every non-superuser role holding a table or column privilege on a tenant table (the ACL, the owner's default included), the tables it reaches.
func rolesHoldingAPrivilege(t *testing.T, pool *pgxpool.Pool) map[string][]string {
	t.Helper()
	rows, err := pool.Query(ctx(t), `
		SELECT r.rolname, tb.n
		  FROM unnest($1::text[]) tb(n)
		  JOIN pg_class c ON c.oid = ('public.' || tb.n)::regclass
		  CROSS JOIN LATERAL aclexplode(coalesce(c.relacl, acldefault('r', c.relowner))) a
		  JOIN pg_roles r ON r.oid = a.grantee
		 WHERE NOT r.rolsuper
		UNION
		SELECT r.rolname, tb.n
		  FROM unnest($1::text[]) tb(n)
		  JOIN pg_attribute at ON at.attrelid = ('public.' || tb.n)::regclass AND at.attacl IS NOT NULL
		  CROSS JOIN LATERAL aclexplode(at.attacl) a
		  JOIN pg_roles r ON r.oid = a.grantee
		 WHERE NOT r.rolsuper
		 ORDER BY 1, 2`, catalogTenantTables(t, pool))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var role, table string
		if err := rows.Scan(&role, &table); err != nil {
			t.Fatal(err)
		}
		out[role] = append(out[role], table)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatal("no role holds a privilege on a tenant table: the catalog query is not reading the grants")
	}
	return out
}

// unexercisedRoles lists, sorted, the roles that hold a privilege on a tenant table and are neither exercised by the matrix nor reviewed as not exercised; with a login-capable
// reviewed exception it also lists that role.
func unexercisedRoles(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	var bad []string
	for role, tables := range rolesHoldingAPrivilege(t, pool) {
		if matrixExercisedRoles[role] {
			continue
		}
		if _, reviewed := notExercisedByTheMatrix[role]; reviewed {
			var canLogin bool
			if err := pool.QueryRow(ctx(t), `SELECT rolcanlogin FROM pg_roles WHERE rolname = $1`, role).Scan(&canLogin); err != nil {
				t.Fatal(err)
			}
			if canLogin {
				bad = append(bad, fmt.Sprintf("%s (reviewed as not exercised, but it can log in)", role))
			}
			continue
		}
		bad = append(bad, fmt.Sprintf("%s (reaches %s)", role, strings.Join(tables, ",")))
	}
	sort.Strings(bad)
	return bad
}

// REQ-SEC-004 (PLT-11): every role holding a privilege on a tenant table is attacked by the cross-tenant matrix, or reviewed as not exercised and unable to log in.
func TestEveryRoleHoldingAPrivilegeOnATenantTableIsExercisedByTheMatrix(t *testing.T) {
	pool := migrated(t)
	for _, b := range unexercisedRoles(t, pool) {
		t.Errorf("role %s holds a privilege on a tenant table and no test exercises it: add it to the matrix actors (matrixExercisedRoles), or review it in notExercisedByTheMatrix", b)
	}
	for role := range matrixExercisedRoles {
		if _, both := notExercisedByTheMatrix[role]; both {
			t.Errorf("role %s is listed as exercised and as not exercised", role)
		}
	}
}

// REQ-SEC-004 (PLT-11), hand mutant of the check itself: a role granted a privilege on a tenant table and exercised by no test is reported, and a table-level grant and a column-level
// grant both count. The roles are dropped afterwards (roles are cluster-wide).
func TestTheRoleCoverageCheckReportsAnUnexercisedRole(t *testing.T) {
	pool := migrated(t)
	for name, grant := range map[string]string{
		"plt11_table_grant":  `GRANT SELECT ON investigation TO %s`,
		"plt11_column_grant": `GRANT UPDATE (tenant_id) ON investigation TO %s`,
	} {
		role := pgx.Identifier{name}.Sanitize()
		if _, err := pool.Exec(ctx(t), `CREATE ROLE `+role+` NOLOGIN`); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(ctx(t), `DROP OWNED BY `+role)
			_, _ = pool.Exec(ctx(t), `DROP ROLE IF EXISTS `+role)
		})
		before := strings.Join(unexercisedRoles(t, pool), "\n")
		if strings.Contains(before, name) {
			t.Fatalf("%s is reported before any grant: %s", name, before)
		}
		if _, err := pool.Exec(ctx(t), fmt.Sprintf(grant, role)); err != nil {
			t.Fatal(err)
		}
		after := strings.Join(unexercisedRoles(t, pool), "\n")
		if !strings.Contains(after, name+" (reaches investigation)") {
			t.Errorf("a role granted a privilege on a tenant table (%s) is not reported:\n%s", name, after)
		}
	}
	if matrixExercisedRoles["plt11_table_grant"] || len(matrixExercisedRoles) == 0 {
		t.Fatal("matrixExercisedRoles is empty or names the mutant role: the check would prove nothing")
	}
}

// REQ-SEC-004 (PLT-11): a reviewed exception that can log in is reported (the exception is for provisioning and function-owner roles only).
func TestAReviewedNotExercisedRoleThatCanLogInIsReported(t *testing.T) {
	pool := migrated(t)
	role := pgx.Identifier{"plt11_login_exception"}.Sanitize()
	if _, err := pool.Exec(ctx(t), `CREATE ROLE `+role+` LOGIN`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		delete(notExercisedByTheMatrix, "plt11_login_exception")
		_, _ = pool.Exec(ctx(t), `DROP OWNED BY `+role)
		_, _ = pool.Exec(ctx(t), `DROP ROLE IF EXISTS `+role)
	})
	if _, err := pool.Exec(ctx(t), `GRANT SELECT ON investigation TO `+role); err != nil {
		t.Fatal(err)
	}
	notExercisedByTheMatrix["plt11_login_exception"] = "mutant"
	if got := strings.Join(unexercisedRoles(t, pool), "\n"); !strings.Contains(got, "plt11_login_exception (reviewed as not exercised, but it can log in)") {
		t.Errorf("a login-capable reviewed exception is not reported:\n%s", got)
	}
}
