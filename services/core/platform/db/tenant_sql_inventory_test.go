package db_test

// PLT-11 (REQ-SEC-004, REQ-DATA-001; INV-12; DEBT-06 "no repository-layer test that every query is tenant-scoped"): the repository-layer test.
//
// The database scopes a statement by the LOGIN that runs it (row-level security keyed on session_user), so the question for the code is not "does the SQL carry a tenant
// predicate" but "which code runs SQL over a tenant table, and could it run it on a connection that is not a tenant's own login". This test walks the Go syntax tree of every
// non-test file under services/core, finds every string literal that names a tenant table in a SQL position (FROM, JOIN, INTO, UPDATE, TABLE), and compares the result with a
// reviewed inventory: file, the tables it touches, and how many of its read/update/delete statements carry no `tenant_id` predicate (so they rely on the login's row security alone). A
// new file, a new table in a file, or a new unfiltered statement fails until a person reviews it. A reviewed file that no longer matches fails too, so the list cannot rot.
// Second, no non-test code may set the session's role, authorization, settings or row_security, except OpenAsRole's SET ROLE to a group role (session_user stays the login).

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type sqlInventoryEntry struct {
	tables     string // the tenant tables the file's SQL names, sorted, comma-separated
	unfiltered int    // statements that read, update or delete a tenant table with no `tenant_id` in the literal: scoped by the login's row security alone
	pool       string // "login": runs on a pool handed in by the composition root, one per tenant, from that tenant's own login; "verify": an all-tenant READ-ONLY verification login; "result-writer": the verification-result writer's own login (INSERT on record_verification_result only, A2240); "test-support": a non-test file used only by tests
}

// coreRoot is services/core, from the package directory.
const coreRoot = "../.."

func walkGoFiles(t *testing.T, visit func(path string, file *ast.File, fset *token.FileSet)) {
	t.Helper()
	fset := token.NewFileSet()
	err := filepath.WalkDir(coreRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "testdata", "vendor", "node_modules", ".git":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("parse %s: %w", p, err)
		}
		visit(filepath.ToSlash(strings.TrimPrefix(p, coreRoot+"/")), f, fset)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func stringLiterals(f *ast.File) []string {
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		bl, ok := n.(*ast.BasicLit)
		if !ok || bl.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(bl.Value)
		if err == nil {
			out = append(out, s)
		}
		return true
	})
	return out
}

var sqlWriteOrRead = regexp.MustCompile(`(?is)^\s*(?:WITH\b.*?\)\s*)?(SELECT|UPDATE|DELETE)\b`)

// REQ-SEC-004 (PLT-11): every statement of the core over a tenant table is in a reviewed file.
func TestEveryCoreStatementOverATenantTableIsInAReviewedFile(t *testing.T) {
	tables := catalogTenantTables(t, migrated(t))
	res := map[string]*regexp.Regexp{}
	for _, tb := range tables {
		res[tb] = regexp.MustCompile(`(?is)\b(?:FROM|JOIN|INTO|UPDATE|TABLE)\s+(?:ONLY\s+)?(?:public\.)?"?` + regexp.QuoteMeta(tb) + `"?(?:[\s;,)(]|$)`)
	}
	got := map[string]sqlInventoryEntry{}
	walkGoFiles(t, func(path string, f *ast.File, _ *token.FileSet) {
		touched := map[string]bool{}
		unfiltered := 0
		for _, lit := range stringLiterals(f) {
			stmtTouches := false
			for tb, re := range res {
				if re.MatchString(lit) {
					touched[tb] = true
					stmtTouches = true
				}
			}
			if stmtTouches && sqlWriteOrRead.MatchString(lit) && !strings.Contains(lit, "tenant_id") {
				unfiltered++
			}
		}
		if len(touched) > 0 {
			names := make([]string, 0, len(touched))
			for n := range touched {
				names = append(names, n)
			}
			sort.Strings(names)
			got[path] = sqlInventoryEntry{tables: strings.Join(names, ","), unfiltered: unfiltered}
		}
	})
	if len(got) < 10 {
		t.Fatalf("the scan found tenant-table SQL in only %d files: it is not reading the tree", len(got))
	}
	for path, g := range got {
		want, ok := reviewedTenantSQL[path]
		switch {
		case !ok:
			t.Errorf("%s runs SQL over tenant tables (%s; %d statements with no tenant_id predicate) and is not reviewed: confirm which pool it uses (a tenant's own login, never the migration or an admin pool), then add it to reviewedTenantSQL", path, g.tables, g.unfiltered)
		case want.tables != g.tables || want.unfiltered != g.unfiltered:
			t.Errorf("%s: reviewed %+v, now %+v (pool class aside): review the change (new table, or a new statement with no tenant_id predicate that relies on row security alone), then update reviewedTenantSQL", path, want, g)
		}
	}
	for path, want := range reviewedTenantSQL {
		switch want.pool {
		case "login", "verify", "result-writer", "test-support":
		default:
			t.Errorf("%s: reviewed pool class %q is not one of login, verify, result-writer, test-support", path, want.pool)
		}
		if _, ok := got[path]; !ok {
			t.Errorf("reviewedTenantSQL names %s, which no longer runs SQL over a tenant table: remove the entry", path)
		}
	}
}

var forbiddenSession = regexp.MustCompile(`(?is)\b(?:SET\s+(?:LOCAL\s+|SESSION\s+)?(?:ROLE|SESSION\s+AUTHORIZATION|row_security|session_replication_role|[a-z_]+\.[a-z_]+\s*(?:=|TO))|set_config\s*\(|RESET\s+ROLE|BYPASSRLS|NO\s+FORCE\s+ROW|DISABLE\s+ROW\s+LEVEL|DISABLE\s+TRIGGER|ALTER\s+(?:ROLE|USER)\b)`)

// scanForbiddenSessionStatements returns "file: literal" for every string literal in non-test code that changes the session's role, authorization, settings or row security, other
// than the one reviewed statement: OpenAsRole's `SET ROLE ` + group role.
func scanForbiddenSessionStatements(t *testing.T) []string {
	t.Helper()
	var hits []string
	walkGoFiles(t, func(path string, f *ast.File, _ *token.FileSet) {
		for _, lit := range stringLiterals(f) {
			if !forbiddenSession.MatchString(lit) {
				continue
			}
			if path == "platform/db/db.go" && strings.TrimSpace(lit) == "SET ROLE" {
				continue
			}
			if reviewed(reviewedSessionStatements[path], strings.TrimSpace(lit)) {
				continue
			}
			hits = append(hits, fmt.Sprintf("%s: %q", path, strings.TrimSpace(lit)))
		}
	})
	sort.Strings(hits)
	return hits
}

func reviewed(list []string, lit string) bool {
	for _, l := range list {
		if l == lit {
			return true
		}
	}
	return false
}

// The scanner is itself tested: it must see what it claims to see.
func TestTheTenantSQLScannerSeesTheStatementsItClaimsToSee(t *testing.T) {
	src := "package x\nvar a = `SELECT 1 FROM public.decision_grant WHERE grant_id = $1`\nvar b = \"SET LOCAL app.tenant_id = 'x'\"\nvar c = \"SET ROLE \"\nvar d = \"SELECT set_config('a.b','c',true)\"\n"
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	lits := stringLiterals(f)
	if len(lits) != 4 {
		t.Fatalf("found %d literals, want 4", len(lits))
	}
	re := regexp.MustCompile(`(?is)\b(?:FROM|JOIN|INTO|UPDATE|TABLE)\s+(?:ONLY\s+)?(?:public\.)?"?decision_grant"?(?:[\s;,)(]|$)`)
	if !re.MatchString(lits[0]) || !sqlWriteOrRead.MatchString(lits[0]) || strings.Contains(lits[0], "tenant_id") {
		t.Errorf("the table regexp or the unfiltered test misses %q", lits[0])
	}
	for _, i := range []int{1, 2, 3} {
		if !forbiddenSession.MatchString(lits[i]) {
			t.Errorf("the forbidden-statement regexp misses %q", lits[i])
		}
	}
	for _, ok := range []string{"SELECT decision_login_tenant()", "UPDATE decision_grant SET status = 'SPENT'", "SET search_path = pg_catalog, pg_temp"} {
		if forbiddenSession.MatchString(ok) {
			t.Errorf("the forbidden-statement regexp rejects the harmless %q", ok)
		}
	}
	if _, err := os.Stat(filepath.Join(coreRoot, "platform", "db", "db.go")); err != nil {
		t.Fatal(err)
	}
}

var poolOpeners = regexp.MustCompile(`^(pgxpool\.New|pgxpool\.NewWithConfig|pgx\.Connect|pgx\.ConnectConfig|db\.Open|db\.OpenAsRole|sql\.Open)$`)

// REQ-SEC-004 (PLT-11): a connection to the database is made in a few reviewed places only. Every other package that runs SQL over a tenant table is HANDED a pool by the composition
// root, which builds one pool per tenant from that tenant's own DSN file (cmd/core: loginPools; cmd/ops; the verification job), so the SQL of a package cannot reach for a wider login.
func TestPoolsAreOpenedOnlyInTheReviewedFiles(t *testing.T) {
	got := map[string]int{}
	walkGoFiles(t, func(path string, f *ast.File, _ *token.FileSet) {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && poolOpeners.MatchString(id.Name+"."+sel.Sel.Name) {
				got[path]++
			}
			return true
		})
	})
	for path, n := range got {
		if _, ok := reviewedPoolOpeners[path]; !ok {
			t.Errorf("%s opens a database connection (%d calls) and is not reviewed: say which login it connects as, then add it to reviewedPoolOpeners", path, n)
		}
	}
	for path := range reviewedPoolOpeners {
		if got[path] == 0 {
			t.Errorf("reviewedPoolOpeners names %s, which no longer opens a connection: remove the entry", path)
		}
	}
}
