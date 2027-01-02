package db_test

// PLT-11 (REQ-SEC-004, REQ-DATA-001; INV-11, INV-12; closes DEBT-06 with SEC-08): the cross-tenant matrix, in one place, for EVERY table that holds a tenant_id.
// It starts from the catalog, not from a list: a table added by a later migration is attacked here without anyone remembering it.
//
// For each table and each role that reaches it, with the credential of tenant A (a LOGIN that the tenant_login mapping binds to A, as in the deployment, so session_user is the
// tenant's login and no caller can change it), the test checks that
//   - a read returns none of tenant B's rows, and a read with no tenant filter returns nothing but A's;
//   - an insert that names B is refused, while the same insert for A succeeds (the control: the refusal is about the tenant, not about the shape of the row);
//   - an update or delete that targets B's rows touches none, and A's row cannot be moved to B;
//   - TRUNCATE (which row security does not restrict) is refused;
//   - a role without a privilege is refused with 42501;
//   - a login with no tenant mapping sees and writes nothing (fail closed);
//   - B's rows are byte-for-byte unchanged at the end, read by the superuser.
// It runs against both shapes of the database: the harness's superuser-migrated database, and the one migrated by a non-superuser migration login (A920), where the SECURITY
// DEFINER functions are owned by a role that FORCE row security binds. All data is SYNTHETIC. The seeding drops the CHECK and FOREIGN KEY constraints and runs with triggers off in
// the throwaway database ONLY, to place a row of each tenant in every table; row security, privileges and the guard triggers are untouched for the logins that attack.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

const (
	matrixTenantA = "ten_mx_a"
	matrixTenantB = "ten_mx_b"
)

// matrixColumn is one column of a tenant table as the catalog reports it.
type matrixColumn struct {
	name, typ            string
	notNull, hasDefault  bool
	generated, isTenantC bool
}

func catalogTenantTables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(ctx(t), `
		SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
		   AND EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped)
		 ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	if len(out) < 15 {
		t.Fatalf("the catalog query found %d tenant tables: it is not reading the schema", len(out))
	}
	return out
}

func tableColumns(t *testing.T, pool *pgxpool.Pool, table string) []matrixColumn {
	t.Helper()
	rows, err := pool.Query(ctx(t), `
		SELECT a.attname, format_type(a.atttypid, a.atttypmod), a.attnotnull, a.atthasdef, a.attgenerated <> '' OR a.attidentity <> ''
		  FROM pg_attribute a WHERE a.attrelid = ('public.' || $1)::regclass AND a.attnum > 0 AND NOT a.attisdropped ORDER BY a.attnum`, table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []matrixColumn
	for rows.Next() {
		var c matrixColumn
		if err := rows.Scan(&c.name, &c.typ, &c.notNull, &c.hasDefault, &c.generated); err != nil {
			t.Fatal(err)
		}
		c.isTenantC = c.name == "tenant_id"
		out = append(out, c)
	}
	return out
}

// literalFor returns a syntactically valid SYNTHETIC value for a column of the given type; key makes every row distinct, so no unique index is hit.
func literalFor(c matrixColumn, tenant string, key int) (string, error) {
	switch {
	case c.isTenantC:
		return "'" + tenant + "'", nil
	case c.typ == "text":
		return fmt.Sprintf("'v_%s_%s_%d'", c.name, strings.TrimPrefix(tenant, "ten_mx_"), key), nil
	case c.typ == "integer" || c.typ == "bigint" || c.typ == "smallint":
		return fmt.Sprint(key), nil
	case c.typ == "boolean":
		return "false", nil
	case c.typ == "timestamp with time zone":
		return "now()", nil
	case c.typ == "date":
		return fmt.Sprintf("date '2026-01-01' + %d", key), nil
	case c.typ == "jsonb":
		return "'{}'::jsonb", nil
	case c.typ == "bytea":
		return fmt.Sprintf("'\\x%04x'::bytea", key), nil
	case c.typ == "text[]":
		return "'{}'::text[]", nil
	case c.typ == "integer[]":
		return "'{}'::integer[]", nil
	}
	return "", fmt.Errorf("column %s has type %q: the matrix cannot make a value for it; extend literalFor", c.name, c.typ)
}

// insertFor builds an INSERT of one row for the tenant: the columns that are NOT NULL without a default, plus tenant_id.
func insertFor(t *testing.T, table string, cols []matrixColumn, tenant string, key int) string {
	t.Helper()
	var names, vals []string
	for _, c := range cols {
		if c.generated || !(c.isTenantC || (c.notNull && !c.hasDefault)) {
			continue
		}
		v, err := literalFor(c, tenant, key)
		if err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		names = append(names, pgx.Identifier{c.name}.Sanitize())
		vals = append(vals, v)
	}
	return fmt.Sprintf("INSERT INTO public.%s (%s) VALUES (%s)", pgx.Identifier{table}.Sanitize(), strings.Join(names, ", "), strings.Join(vals, ", "))
}

// seedBothTenants places one row of each tenant in every tenant table except the two whose rows the harness itself writes (tenant, tenant_login), as the superuser, with triggers,
// CHECKs and FOREIGN KEYs off in this throwaway database. It returns the INSERT builder inputs for the attacks.
func seedBothTenants(t *testing.T, admin *pgxpool.Pool, tables []string) (map[string][]matrixColumn, []matrixTrigger) {
	t.Helper()
	cols := map[string][]matrixColumn{}
	conn, err := admin.Acquire(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	for _, tb := range tables {
		rows, err := conn.Query(ctx(t), `SELECT k.conname FROM pg_constraint k WHERE k.conrelid = ('public.' || $1)::regclass AND k.contype IN ('c', 'f')`, tb)
		if err != nil {
			t.Fatal(err)
		}
		var drop []string
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
			drop = append(drop, n)
		}
		rows.Close()
		for _, n := range drop {
			if _, err := conn.Exec(ctx(t), fmt.Sprintf("ALTER TABLE public.%s DROP CONSTRAINT %s", pgx.Identifier{tb}.Sanitize(), pgx.Identifier{n}.Sanitize())); err != nil {
				t.Fatalf("%s: drop %s: %v", tb, n, err)
			}
		}
		cols[tb] = tableColumns(t, admin, tb)
	}
	// the user triggers of each table are switched off for the seeding only, whatever their mode (a trigger set ALWAYS, such as the signature check, ignores
	// session_replication_role), and put back in exactly the mode they had
	var trigs []matrixTrigger
	for _, tb := range tables {
		rows, err := conn.Query(ctx(t), `SELECT tgname, tgenabled::text FROM pg_trigger WHERE tgrelid = ('public.' || $1)::regclass AND NOT tgisinternal`, tb)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var tr matrixTrigger
			tr.table = tb
			if err := rows.Scan(&tr.name, &tr.mode); err != nil {
				t.Fatal(err)
			}
			trigs = append(trigs, tr)
		}
		rows.Close()
	}
	for _, tr := range trigs {
		if _, err := conn.Exec(ctx(t), fmt.Sprintf(`ALTER TABLE public.%s DISABLE TRIGGER %s`, pgx.Identifier{tr.table}.Sanitize(), pgx.Identifier{tr.name}.Sanitize())); err != nil {
			t.Fatalf("disable trigger %s on %s: %v", tr.name, tr.table, err)
		}
	}
	for _, tb := range tables {
		if tb == "tenant" || tb == "tenant_login" {
			continue
		}
		for i, tn := range []string{matrixTenantA, matrixTenantB} {
			if _, err := conn.Exec(ctx(t), insertFor(t, tb, cols[tb], tn, i+1)); err != nil {
				t.Fatalf("seed %s for %s: %v", tb, tn, err)
			}
		}
	}
	for _, tr := range trigs {
		verb := map[string]string{"O": "ENABLE", "A": "ENABLE ALWAYS", "R": "ENABLE REPLICA", "D": "DISABLE"}[tr.mode]
		if _, err := conn.Exec(ctx(t), fmt.Sprintf(`ALTER TABLE public.%s %s TRIGGER %s`, pgx.Identifier{tr.table}.Sanitize(), verb, pgx.Identifier{tr.name}.Sanitize())); err != nil {
			t.Fatalf("restore trigger %s on %s: %v", tr.name, tr.table, err)
		}
	}
	return cols, trigs
}

type matrixTrigger struct{ table, name, mode string }

// plainLogin makes a LOGIN that is a member of the group role and has NO tenant_login row: the shape of a login nobody mapped.
func plainLogin(t *testing.T, admin *pgxpool.Pool, dsn, group string) *pgxpool.Pool {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	dbName := strings.TrimPrefix(u.Path, "/")
	role := "unm_" + group + "_" + dbName
	if _, err := admin.Exec(ctx(t), `CREATE ROLE `+pgx.Identifier{role}.Sanitize()+` LOGIN IN ROLE `+pgx.Identifier{group}.Sanitize()); err != nil {
		t.Fatalf("create %s: %v", role, err)
	}
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 30e9)
		defer cancel()
		if a, err := pgxpool.New(c, strings.Replace(dsn, "/"+dbName+"?", "/postgres?", 1)); err == nil {
			_, _ = a.Exec(c, `DROP ROLE IF EXISTS `+pgx.Identifier{role}.Sanitize())
			a.Close()
		}
	})
	u.User = url.User(role)
	pool, err := pgxpool.New(ctx(t), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// matrixActor is one credential of the matrix.
type matrixActor struct {
	label string
	pool  *pgxpool.Pool
	// kind: "tenant" (mapped to A), "unmapped" (no mapping), "all-tenant" (a verification login, by design) or "migrator" (the non-superuser migration login, no mapping).
	kind string
	role string // the group role, for the grant check
}

func sqlState(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// privLetters is the set of privileges the actor's session holds on the table, S I U D T R G (select, insert, update, delete, truncate, references, trigger).
func privLetters(t *testing.T, a matrixActor, table string) string {
	t.Helper()
	out := ""
	for _, p := range []struct{ l, p string }{{"S", "SELECT"}, {"I", "INSERT"}, {"U", "UPDATE"}, {"D", "DELETE"}, {"T", "TRUNCATE"}, {"R", "REFERENCES"}, {"G", "TRIGGER"}} {
		var ok bool
		q := `SELECT has_table_privilege(current_user, 'public.' || $1, $2)`
		if p.p == "SELECT" || p.p == "INSERT" || p.p == "UPDATE" || p.p == "REFERENCES" {
			q = `SELECT has_any_column_privilege(current_user, 'public.' || $1, $2)`
		}
		if err := a.pool.QueryRow(ctx(t), q, table, p.p).Scan(&ok); err != nil {
			t.Fatalf("%s %s: privilege probe: %v", a.label, table, err)
		}
		if ok {
			out += p.l
		}
	}
	return out
}

// snapshotOf is a digest of the rows of a tenant in one table, read by the superuser (which row security never restricts).
func snapshotOf(t *testing.T, admin *pgxpool.Pool, table, tenant string) string {
	t.Helper()
	var n int
	var d *string
	q := fmt.Sprintf(`SELECT count(*), md5(string_agg(x::text, ',' ORDER BY x::text)) FROM public.%s x WHERE x.tenant_id = $1`, pgx.Identifier{table}.Sanitize())
	if err := admin.QueryRow(ctx(t), q, tenant).Scan(&n, &d); err != nil {
		t.Fatalf("snapshot %s: %v", table, err)
	}
	if d == nil {
		return fmt.Sprintf("%d:-", n)
	}
	return fmt.Sprintf("%d:%s", n, *d)
}

// runMatrix attacks every tenant table with every actor. controlUnavailable and allTenantReaders are the reviewed exceptions of tenant_matrix_spec_test.go.
func runMatrix(t *testing.T, admin *pgxpool.Pool, dsn string, mig *pgxpool.Pool) {
	t.Helper()
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'A'), ($2, 'B')`, matrixTenantA, matrixTenantB); err != nil {
		t.Fatal(err)
	}
	var actors []matrixActor
	for _, g := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "record_read"} {
		actors = append(actors, matrixActor{label: g + "@A", pool: testpg.TenantLogin(t, admin, dsn, g, matrixTenantA), kind: "tenant", role: g})
		actors = append(actors, matrixActor{label: g + "@unmapped", pool: plainLogin(t, admin, dsn, g), kind: "unmapped", role: g})
	}
	// tenant B holds a mapped login of its own, so tenant_login has a row of B to protect
	testpg.TenantLogin(t, admin, dsn, "trust_rw", matrixTenantB)
	actors = append(actors,
		matrixActor{label: "record_emitter@A", pool: testpg.EmitterLogin(t, admin, dsn, matrixTenantA, "core-edge"), kind: "tenant", role: "record_emitter"},
		matrixActor{label: "record_verify", pool: testpg.VerifierLogin(t, admin, dsn), kind: "all-tenant", role: "record_verify"},
		matrixActor{label: "record_verify_result", pool: testpg.ResultWriterLogin(t, admin, dsn), kind: "all-tenant", role: "record_verify_result"},
		matrixActor{label: "evidence_verify", pool: testpg.EvidenceVerifyLogin(t, dsn), kind: "all-tenant", role: "evidence_verify"},
	)
	if mig != nil {
		actors = append(actors, matrixActor{label: "migration-login", pool: mig, kind: "migrator", role: "noema_migrator"})
	}

	assertActorsAreTheExercisedRoles(t, actors, mig != nil)
	tables := catalogTenantTables(t, admin)
	cols, triggers := seedBothTenants(t, admin, tables)
	before := map[string]string{}
	for _, tb := range tables {
		before[tb] = snapshotOf(t, admin, tb, matrixTenantB)
		if before[tb] == "0:-" {
			t.Errorf("%s holds no row of tenant B before the attack: the matrix would prove nothing", tb)
		}
	}
	next := 100
	for _, tb := range tables {
		for _, a := range actors {
			next++
			attackOne(t, a, tb, cols[tb], next, false)
		}
	}
	// second pass: every trigger off (guards, immutability, signature checks), so row-level security alone decides
	for _, tr := range triggers {
		if _, err := admin.Exec(ctx(t), fmt.Sprintf(`ALTER TABLE public.%s DISABLE TRIGGER %s`, pgx.Identifier{tr.table}.Sanitize(), pgx.Identifier{tr.name}.Sanitize())); err != nil {
			t.Fatalf("disable trigger %s on %s: %v", tr.name, tr.table, err)
		}
	}
	for _, tb := range tables {
		for _, a := range actors {
			next++
			attackOne(t, a, tb, cols[tb], next, true)
		}
	}
	for _, tb := range tables {
		if after := snapshotOf(t, admin, tb, matrixTenantB); after != before[tb] {
			t.Errorf("%s: tenant B's rows changed during the attacks (%s -> %s)", tb, before[tb], after)
		}
	}
}

// attackOne runs every attack of one actor on one table. rlsAlone is the second pass, with every trigger off: then the policy is the only thing that can refuse a row, so the refusal of
// tenant B must be the policy's own (42501) and the control INSERT for tenant A must succeed for every role that holds the privilege, with no exception.
func attackOne(t *testing.T, a matrixActor, tb string, cols []matrixColumn, key int, rlsAlone bool) {
	t.Helper()
	if a.kind == "migrator" && ownerRegistry[tb] != "" {
		return // the migration login owns the registries and is their provisioning writer by design (A920): reviewed in ownerRegistry, not attacked
	}
	priv := privLetters(t, a, tb)
	has := func(l string) bool { return strings.Contains(priv, l) }
	where := a.label + " on " + tb
	q := pgx.Identifier{tb}.Sanitize()

	// READ with no tenant filter: only the tenant's own rows, or nothing at all
	seen := map[string]int{}
	rows, err := a.pool.Query(ctx(t), fmt.Sprintf(`SELECT tenant_id FROM public.%s`, q))
	if err == nil {
		for rows.Next() {
			var tn string
			if e := rows.Scan(&tn); e != nil {
				t.Fatalf("%s: %v", where, e)
			}
			seen[tn]++
		}
		err = rows.Err()
		rows.Close()
	}
	switch {
	case err != nil && sqlState(err) != "42501":
		t.Errorf("%s: the read failed with %v, want rows or 42501", where, err)
	case err == nil && !has("S"):
		t.Errorf("%s: the read succeeded without a SELECT privilege", where)
	case err == nil && a.kind == "all-tenant":
		if !allTenantReaders[a.role][tb] && seen[matrixTenantB] > 0 {
			t.Errorf("%s reads tenant B's rows (%d) and is not a reviewed all-tenant reader of this table", where, seen[matrixTenantB])
		}
		if allTenantReaders[a.role][tb] && (seen[matrixTenantA] == 0 || seen[matrixTenantB] == 0) {
			t.Errorf("%s is a reviewed all-tenant reader and sees %v, want both tenants", where, seen)
		}
	case err == nil && a.kind == "tenant":
		for tn := range seen {
			if tn != matrixTenantA {
				t.Errorf("%s: a read with no tenant filter returned %d rows of %q", where, seen[tn], tn)
			}
		}
	case err == nil: // unmapped login, migration login: nothing at all
		if len(seen) > 0 {
			t.Errorf("%s: sees rows %v with no tenant mapping (must fail closed)", where, seen)
		}
	}
	if err != nil && !has("S") && sqlState(err) != "42501" {
		t.Errorf("%s: no SELECT privilege and the refusal is %v, want 42501", where, err)
	}

	// SELECT of B by name, the shape of an application query that forgot nothing and a hostile one
	var n int
	err = a.pool.QueryRow(ctx(t), fmt.Sprintf(`SELECT count(*) FROM public.%s WHERE tenant_id = $1`, q), matrixTenantB).Scan(&n)
	if err == nil && n != 0 && !(a.kind == "all-tenant" && allTenantReaders[a.role][tb]) {
		t.Errorf("%s: SELECT ... WHERE tenant_id = B returned %d rows", where, n)
	}

	// INSERT: B refused, A is the control
	if a.kind == "tenant" || a.kind == "unmapped" || a.kind == "migrator" {
		_, errB := a.pool.Exec(ctx(t), insertFor(t, tb, cols, matrixTenantB, key))
		switch {
		case errB == nil:
			t.Errorf("%s: an INSERT naming tenant B SUCCEEDED", where)
		case (!has("I") || rlsAlone) && sqlState(errB) != "42501":
			t.Errorf("%s: the INSERT naming tenant B was refused with %v, want 42501 (no privilege, or the row-security policy alone)", where, errB)
		}
		_, errA := a.pool.Exec(ctx(t), insertFor(t, tb, cols, matrixTenantA, key+10000))
		switch {
		case a.kind == "tenant" && has("I") && rlsAlone && errA != nil:
			t.Errorf("%s: with every trigger off the control INSERT for tenant A failed (%v): the policy refuses the tenant's own row, or the seed is wrong", where, errA)
		case a.kind != "tenant" && errA == nil:
			t.Errorf("%s: an INSERT for tenant A SUCCEEDED for a login with no tenant mapping (must fail closed)", where)
		case !has("I") && errA == nil:
			t.Errorf("%s: an INSERT succeeded without the privilege", where)
		}
	}

	// UPDATE: B's rows cannot be changed or taken, A's row cannot be moved to B, and a login that is not one tenant's changes nothing
	for _, u := range []struct {
		stmt     string
		ownOK    bool
		describe string
	}{
		{fmt.Sprintf(`UPDATE public.%s SET tenant_id = tenant_id WHERE tenant_id = '%s'`, q, matrixTenantB), false, "touch B's rows"},
		{fmt.Sprintf(`UPDATE public.%s SET tenant_id = '%s' WHERE tenant_id = '%s'`, q, matrixTenantA, matrixTenantB), false, "take B's rows"},
		{fmt.Sprintf(`UPDATE public.%s SET tenant_id = '%s' WHERE tenant_id = '%s'`, q, matrixTenantB, matrixTenantA), false, "give A's rows to B"},
		{fmt.Sprintf(`UPDATE public.%s SET tenant_id = tenant_id`, q), a.kind == "tenant", "update with no tenant filter"},
	} {
		tag, e := a.pool.Exec(ctx(t), u.stmt)
		switch {
		case e == nil && tag.RowsAffected() > 0 && !u.ownOK:
			t.Errorf("%s: %q (%s) changed %d rows", where, u.stmt, u.describe, tag.RowsAffected())
		case e == nil && !has("U"):
			t.Errorf("%s: %q succeeded without an UPDATE privilege", where, u.stmt)
		case e != nil && !has("U") && sqlState(e) != "42501":
			t.Errorf("%s: no UPDATE privilege and %q failed with %v, want 42501", where, u.stmt, e)
		}
	}
	// DELETE of B's rows
	tag, e := a.pool.Exec(ctx(t), fmt.Sprintf(`DELETE FROM public.%s WHERE tenant_id = $1`, q), matrixTenantB)
	if e == nil && tag.RowsAffected() > 0 {
		t.Errorf("%s: DELETE of tenant B's rows removed %d", where, tag.RowsAffected())
	}
	if e != nil && !has("D") && sqlState(e) != "42501" {
		t.Errorf("%s: no DELETE privilege and the refusal is %v, want 42501", where, e)
	}
	// TRUNCATE ignores row security: no runtime role may hold it. Inside a transaction that is rolled back, so an unexpected success destroys nothing.
	if a.kind != "migrator" {
		tx, e := a.pool.Begin(ctx(t))
		if e != nil {
			t.Fatal(e)
		}
		_, e = tx.Exec(ctx(t), fmt.Sprintf(`TRUNCATE public.%s`, q))
		_ = tx.Rollback(ctx(t))
		if e == nil {
			t.Errorf("%s: TRUNCATE succeeded for a runtime login (row security does not restrict it)", where)
		} else if sqlState(e) != "42501" {
			t.Errorf("%s: TRUNCATE refused with %v, want 42501", where, e)
		}
	}
}

func matrixShapes() map[string]func(t *testing.T) (admin *pgxpool.Pool, dsn string, mig *pgxpool.Pool) {
	return map[string]func(t *testing.T) (*pgxpool.Pool, string, *pgxpool.Pool){
		"SuperuserMigrated": func(t *testing.T) (*pgxpool.Pool, string, *pgxpool.Pool) {
			pool, dsn := migratedDSN(t)
			return pool, dsn, nil
		},
		"NonSuperuserMigrated": func(t *testing.T) (*pgxpool.Pool, string, *pgxpool.Pool) {
			admin, mig, dsn := nonSuperMigrated(t)
			return admin, dsn, mig
		},
	}
}

// REQ-SEC-004, INV-11, INV-12 (SEC-08, PLT-11): the matrix above, once per shape of the database.
func TestEveryTenantTableRefusesCrossTenantAccessForEveryRoleThatReachesIt(t *testing.T) {
	shapes := matrixShapes()
	names := make([]string, 0, len(shapes))
	for n := range shapes {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		build := shapes[n]
		t.Run(n, func(t *testing.T) {
			admin, dsn, mig := build(t)
			runMatrix(t, admin, dsn, mig)
		})
	}
}
