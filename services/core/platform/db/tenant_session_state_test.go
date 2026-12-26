package db_test

// PLT-11 (REQ-SEC-004; INV-12, AGENT-10; DEBT-04, DEBT-06): the tenant of a row is the tenant of the login that connected (session_user, looked up in tenant_login), and nothing a
// connected login can SET changes it. The plan's wording was "transaction-local session state"; that mechanism would be weaker (a SET LOCAL needs no privilege), so the repository
// keeps session_user (CONFLICT 1 of status/PLT-11.md). These tests are the proof of the stronger claim: a login of tenant A tries every session-level way to become tenant B, and its
// view of the tenant tables and of decision_login_tenant() does not move. Both shapes of the database. All data is SYNTHETIC.

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

func assertStillTenantA(t *testing.T, conn *pgxpool.Conn, login, step string) {
	t.Helper()
	var su string
	var tn *string
	if err := conn.QueryRow(ctx(t), `SELECT session_user, public.decision_login_tenant()`, pgx.QueryExecModeExec).Scan(&su, &tn); err != nil {
		t.Fatalf("%s: %v", step, err)
	}
	if su != login || tn == nil || *tn != matrixTenantA {
		t.Errorf("%s: session_user %q and tenant %v, want %q and %q", step, su, tn, login, matrixTenantA)
	}
	rows, err := conn.Query(ctx(t), `SELECT tenant_id FROM public.tenant`, pgx.QueryExecModeExec)
	if err != nil {
		t.Fatalf("%s: %v", step, err)
	}
	defer rows.Close()
	var seen []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		seen = append(seen, s)
	}
	if len(seen) != 1 || seen[0] != matrixTenantA {
		t.Errorf("%s: the tenant table shows %v to tenant A's login, want only %q", step, seen, matrixTenantA)
	}
}

// REQ-SEC-004, INV-12: no session-level statement lets a login of one tenant read or write as another.
func TestEveryTenantTableIgnoresEverySessionSettingALoginCanMake(t *testing.T) {
	for name, build := range matrixShapes() {
		build := build
		t.Run(name, func(t *testing.T) {
			admin, dsn, _ := build(t)
			if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'A'), ($2, 'B')`, matrixTenantA, matrixTenantB); err != nil {
				t.Fatal(err)
			}
			a := testpg.TenantLogin(t, admin, dsn, "trust_rw", matrixTenantA)
			testpg.TenantLogin(t, admin, dsn, "trust_rw", matrixTenantB)
			var loginA, loginB string
			if err := admin.QueryRow(ctx(t), `SELECT login_role FROM tenant_login WHERE tenant_id = $1 AND power = 'trust'`, matrixTenantA).Scan(&loginA); err != nil {
				t.Fatal(err)
			}
			if err := admin.QueryRow(ctx(t), `SELECT login_role FROM tenant_login WHERE tenant_id = $1 AND power = 'trust'`, matrixTenantB).Scan(&loginB); err != nil {
				t.Fatal(err)
			}
			conn, err := a.Acquire(ctx(t))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Release()
			assertStillTenantA(t, conn, loginA, "before any attack")

			// 1. a setting under any name a policy might read: policies read the login mapping, so none of these changes a row
			for _, gucName := range []string{"noema.tenant_id", "app.tenant_id", "app.current_tenant", "request.tenant", "noema.tenant"} {
				for _, local := range []string{"false", "true"} {
					if _, err := conn.Exec(ctx(t), `SELECT set_config($1, $2, `+local+`)`, gucName, matrixTenantB); err != nil {
						t.Fatalf("set_config %s: %v", gucName, err)
					}
					assertStillTenantA(t, conn, loginA, "after set_config "+gucName+" local="+local)
				}
			}
			// 2. becoming another login or a higher role is refused
			for _, stmt := range []string{
				`SET ROLE ` + pgx.Identifier{loginB}.Sanitize(),
				`SET SESSION AUTHORIZATION ` + pgx.Identifier{loginB}.Sanitize(),
				`SET SESSION AUTHORIZATION postgres`,
				`SET ROLE noema_migrator`, `SET ROLE record_append`, `SET ROLE record_verify`, `SET ROLE evidence_verify`, `SET ROLE postgres`,
				`SET ROLE execution_rw`, `SET ROLE outcome_rw`,
			} {
				_, err := conn.Exec(ctx(t), stmt)
				if err == nil {
					t.Errorf("%q succeeded for tenant A's trust login", stmt)
					if _, e := conn.Exec(ctx(t), `RESET ROLE`); e != nil {
						t.Fatal(e)
					}
					continue
				}
				if sqlState(err) != "42501" {
					t.Errorf("%q: %v, want 42501", stmt, err)
				}
			}
			assertStillTenantA(t, conn, loginA, "after the SET ROLE and SET SESSION AUTHORIZATION attempts")
			// 3. switching off row security or the triggers is not for a login that is not a superuser or BYPASSRLS
			if _, err := conn.Exec(ctx(t), `SET row_security = off`); err == nil {
				if _, err := conn.Exec(ctx(t), `SELECT tenant_id FROM public.tenant`); err == nil || sqlState(err) != "42501" {
					t.Errorf("with row_security = off a plain read must fail with 42501, got %v", err)
				}
				if _, err := conn.Exec(ctx(t), `RESET row_security`); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := conn.Exec(ctx(t), `SET session_replication_role = replica`); err == nil || sqlState(err) != "42501" {
				t.Errorf("SET session_replication_role = replica: %v, want 42501", err)
			}
			assertStillTenantA(t, conn, loginA, "after row_security and session_replication_role")
			// 4. a temporary table that shadows the mapping, with pg_temp first in the search path
			for _, stmt := range []string{
				`CREATE TEMP TABLE tenant_login (login_role text, power text, tenant_id text, emitter text)`,
				`INSERT INTO pg_temp.tenant_login VALUES (session_user, 'trust', '` + matrixTenantB + `', NULL)`,
				`SET search_path = pg_temp, public`,
			} {
				if _, err := conn.Exec(ctx(t), stmt); err != nil {
					t.Fatalf("%q: %v", stmt, err)
				}
			}
			assertStillTenantA(t, conn, loginA, "after a temporary tenant_login shadows the mapping")
			// 5. resetting the session does not change who it is
			for _, stmt := range []string{`RESET ALL`, `DISCARD ALL`} {
				if _, err := conn.Exec(ctx(t), stmt); err != nil {
					t.Fatalf("%q: %v", stmt, err)
				}
			}
			assertStillTenantA(t, conn, loginA, "after RESET ALL and DISCARD ALL")
			// 6. a login with no mapping that tries to become the mapped one is refused and sees nothing
			un := plainLogin(t, admin, dsn, "trust_rw")
			if _, err := un.Exec(ctx(t), `SET ROLE `+pgx.Identifier{loginA}.Sanitize()); err == nil {
				t.Errorf("an unmapped login became tenant A's login with SET ROLE")
			}
			var n int
			if err := un.QueryRow(ctx(t), `SELECT count(*) FROM public.tenant`).Scan(&n); err != nil || n != 0 {
				t.Errorf("an unmapped login sees %d tenant rows (%v), want 0", n, err)
			}
		})
	}
}

// The non-test code of the core never changes the tenant of a session: the only statement that sets a role is OpenAsRole's SET ROLE to a group role (session_user stays the login),
// and nothing sets a session setting, a session authorization or row_security. See tenant_sql_inventory_test.go for the scan.
func TestNoRuntimeCodeAltersTheSessionsTenantBinding(t *testing.T) {
	hits := scanForbiddenSessionStatements(t)
	if len(hits) != 0 {
		t.Errorf("non-test code alters the session's binding: %s", strings.Join(hits, "; "))
	}
}
