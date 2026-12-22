package outcomee2e_test

// PLT-12 (REQ-OPS-002, REQ-TST-007): the backup and restore tooling of the tests. A backup is a real pg_dump of the real migrated database and a restore is a real
// pg_restore into a second database that was bootstrapped the way deploy/compose/postgres/init.sh bootstraps one (testpg.NewDatabase). No dump is simulated, no
// table is copied by the test. SYNTHETIC data only (AGENT-25).

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pgBinEnv names a directory that holds pg_dump and pg_restore when the machine's own are older than the server (CI runs a server newer than the runner's client).
const pgBinEnv = "NOEMA_PG_BIN"

// pgTools holds the two client programs of a backup and a restore.
type pgTools struct{ dump, restore string }

var majorRE = regexp.MustCompile(`(\d+)(?:\.\d+)*`)

// toolMajor is the major version a client program reports, or 0.
func toolMajor(path string) int {
	out, err := exec.Command(path, "--version").Output()
	if err != nil {
		return 0
	}
	m := majorRE.FindStringSubmatch(string(out))
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return n
}

// findPGTools returns pg_dump and pg_restore of a version at least that of the server (a dump of a newer server by an older client is refused by pg_dump itself).
// It never skips: a machine with no such tool fails the test with the way to fix it, because a restore that was never tested is not a restore.
func findPGTools(t testing.TB, admin *pgxpool.Pool) pgTools {
	t.Helper()
	var num int
	if err := admin.QueryRow(bg(t), `SELECT current_setting('server_version_num')::int`).Scan(&num); err != nil {
		t.Fatal(err)
	}
	serverMajor := num / 10000
	var dirs []string
	if d := os.Getenv(pgBinEnv); d != "" {
		dirs = append(dirs, d)
	}
	matches, _ := filepath.Glob("/usr/lib/postgresql/*/bin")
	sort.Slice(matches, func(i, j int) bool { return matches[i] > matches[j] })
	dirs = append(dirs, matches...)
	if p, err := exec.LookPath("pg_dump"); err == nil {
		dirs = append(dirs, filepath.Dir(p))
	}
	for _, d := range dirs {
		dump, restore := filepath.Join(d, "pg_dump"), filepath.Join(d, "pg_restore")
		if toolMajor(dump) >= serverMajor && toolMajor(restore) >= serverMajor {
			return pgTools{dump: dump, restore: restore}
		}
	}
	t.Fatalf("no pg_dump and pg_restore of major version %d or newer found (looked in %s, /usr/lib/postgresql/*/bin and PATH); set %s to a directory that holds them", serverMajor, pgBinEnv, pgBinEnv)
	return pgTools{}
}

// run executes a client program and fails the test with its output when it fails.
func run(t testing.TB, name string, args ...string) []byte {
	t.Helper()
	out, err := runErr(name, args...)
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", filepath.Base(name), strings.Join(redact(args), " "), err, out)
	}
	return out
}

func runErr(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	return buf.Bytes(), err
}

// redact hides a connection string in a message: the throwaway server needs no password, but a DSN is never printed.
func redact(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if strings.Contains(a, "://") {
			a = "<dsn>"
		}
		out[i] = a
	}
	return out
}

// backup writes a custom-format dump of the database at dsn and returns its path and how long it took. Ownership and privileges are kept: they are what a restore must return.
func (p pgTools) backup(t testing.TB, dsn string) (string, time.Duration) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "noema.dump")
	start := time.Now()
	run(t, p.dump, "--format=custom", "--file="+file, "--dbname="+dsn)
	return file, time.Since(start)
}

// restoreList is the dump's table of contents without what the bootstrap step provides: the pgsodium extension and its schema, functions and privileges. The extension
// is created and its event triggers switched off by the bootstrap (deploy/compose/postgres/init.sh, testpg.NewDatabase) before any restore, as they are before any migration;
// a dump never carries them as data and a restore must not re-create them.
func (p pgTools) restoreList(t testing.TB, dump string, drop ...string) string {
	t.Helper()
	toc := run(t, p.restore, "--list", dump)
	var keep []string
	for _, line := range strings.Split(string(toc), "\n") {
		if strings.HasPrefix(line, ";") || strings.TrimSpace(line) == "" {
			keep = append(keep, line)
			continue
		}
		skip := strings.Contains(line, "pgsodium")
		for _, d := range drop {
			skip = skip || strings.Contains(line, d)
		}
		if skip {
			line = ";" + line
		}
		keep = append(keep, line)
	}
	list := filepath.Join(t.TempDir(), "restore.list")
	if err := os.WriteFile(list, []byte(strings.Join(keep, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	return list
}

// restoreInto runs pg_restore of the dump into the database at dsn with the list, in one transaction that stops at the first error, and returns how long it took. It fails the
// test when pg_restore fails.
func (p pgTools) restoreInto(t testing.TB, dump, list, dsn string) time.Duration {
	t.Helper()
	d, out, err := p.tryRestoreInto(dump, list, dsn)
	if err != nil {
		t.Fatalf("pg_restore: %v\n%s", err, out)
	}
	return d
}

// tryRestoreInto is restoreInto that returns pg_restore's failure instead of ending the test, for a restore that is meant to be refused.
func (p pgTools) tryRestoreInto(dump, list, dsn string) (time.Duration, []byte, error) {
	start := time.Now()
	out, err := runErr(p.restore, "--exit-on-error", "--single-transaction", "--use-list="+list, "--dbname="+dsn, dump)
	return time.Since(start), out, err
}

// structureQueries fingerprint everything a restore must give back besides the rows: owners, privileges, row security (enabled and forced), policies, functions with their
// owners, privileges and search paths, triggers with their state, constraints, indexes and sequences.
var structureQueries = []struct{ name, sql string }{
	{"table", `SELECT c.relname, c.relkind::text, pg_get_userbyid(c.relowner), c.relrowsecurity::text, c.relforcerowsecurity::text, CASE WHEN c.relacl = acldefault((CASE c.relkind WHEN 'S' THEN 's' ELSE 'r' END)::"char", c.relowner) THEN '' ELSE coalesce(c.relacl::text, '') END
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'v', 'S') ORDER BY c.relname`},
	{"column_acl", `SELECT c.relname, a.attname, a.attacl::text FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND a.attacl IS NOT NULL AND NOT a.attisdropped ORDER BY 1, 2`},
	{"policy", `SELECT c.relname, p.polname, p.polcmd::text, p.polpermissive::text,
			coalesce((SELECT string_agg(CASE WHEN r = 0 THEN 'PUBLIC' ELSE pg_get_userbyid(r) END, ',' ORDER BY r) FROM unnest(p.polroles) r), ''),
			coalesce(pg_get_expr(p.polqual, p.polrelid), ''), coalesce(pg_get_expr(p.polwithcheck, p.polrelid), '')
		FROM pg_policy p JOIN pg_class c ON c.oid = p.polrelid ORDER BY 1, 2`},
	{"function", `SELECT p.oid::regprocedure::text, pg_get_userbyid(p.proowner), p.prosecdef::text, coalesce(p.proconfig::text, ''), CASE WHEN p.proacl = acldefault('f'::"char", p.proowner) THEN '' ELSE coalesce(p.proacl::text, '') END, md5(p.prosrc)
		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname = 'public' ORDER BY 1`},
	{"trigger", `SELECT c.relname, t.tgname, t.tgenabled::text, pg_get_triggerdef(t.oid) FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND NOT t.tgisinternal ORDER BY 1, 2`},
	{"constraint", `SELECT c.relname, k.conname, pg_get_constraintdef(k.oid) FROM pg_constraint k JOIN pg_class c ON c.oid = k.conrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' ORDER BY 1, 2`},
	{"index", `SELECT tablename, indexname, indexdef FROM pg_indexes WHERE schemaname = 'public' ORDER BY 1, 2`},
	{"sequence", `SELECT sequencename, coalesce(last_value::text, '') FROM pg_sequences WHERE schemaname = 'public' ORDER BY 1`},
	{"schema", `SELECT nspname, pg_get_userbyid(nspowner), CASE WHEN nspacl = acldefault('n'::"char", nspowner) THEN '' ELSE coalesce(nspacl::text, '') END FROM pg_namespace WHERE nspname = 'public'`},
}

// fingerprint is one line per fact of the database: its structure as above, then for every public table the number of rows and a hash of their text in a fixed order.
// It is read by the superuser, which row security does not bind, so it sees every tenant's rows.
func fingerprint(t testing.TB, admin *pgxpool.Pool) []string {
	t.Helper()
	var out []string
	for _, q := range structureQueries {
		rows, err := admin.Query(bg(t), q.sql)
		if err != nil {
			t.Fatalf("fingerprint %s: %v", q.name, err)
		}
		for rows.Next() {
			vals, err := rows.Values()
			if err != nil {
				rows.Close()
				t.Fatal(err)
			}
			parts := make([]string, len(vals))
			for i, v := range vals {
				parts[i] = fmt.Sprint(v)
			}
			out = append(out, q.name+" | "+strings.Join(parts, " | "))
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := admin.Query(bg(t), `SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	for _, name := range tables {
		var n int64
		var h string
		q := `SELECT count(*), md5(coalesce(string_agg(x::text, E'\n' ORDER BY x::text), '')) FROM public.` + pgx.Identifier{name}.Sanitize() + ` x`
		if err := admin.QueryRow(bg(t), q).Scan(&n, &h); err != nil {
			t.Fatalf("fingerprint rows of %s: %v", name, err)
		}
		out = append(out, fmt.Sprintf("rows | %s | %d | %s", name, n, h))
	}
	return out
}

// diffLines names the lines that only one side has, so a failure says what the restore lost or changed.
func diffLines(src, dst []string) (onlySrc, onlyDst []string) {
	in := func(set []string) map[string]bool {
		m := map[string]bool{}
		for _, s := range set {
			m[s] = true
		}
		return m
	}
	s, d := in(src), in(dst)
	for _, l := range src {
		if !d[l] {
			onlySrc = append(onlySrc, l)
		}
	}
	for _, l := range dst {
		if !s[l] {
			onlyDst = append(onlyDst, l)
		}
	}
	return onlySrc, onlyDst
}
