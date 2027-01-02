package outcomee2e_test

// PLT-12 slice 2 (REQ-OPS-002, REQ-TST-007, REQ-AUD-001; INV-10, INV-11): point-in-time recovery of the real migrated schema, exercised on a private PostgreSQL cluster
// with continuous WAL archiving to a local directory, a base backup taken with pg_basebackup, and recovery to a target time with recovery_target_time. A destructive
// change made after the target time (a tenant row deleted, another written) is not in the recovered cluster, and the recovered cluster is the source as it was at the
// target: the same structure, privileges, row security and rows.
//
// What it does not prove, and why: (1) the Record is not signed here, because a private cluster has no pgsodium (the extension is built into the CI database image only), so the
// markers are rows of `tenant`, a table the migrations create with FORCE ROW LEVEL SECURITY; PITR replays the same WAL bytes whatever the rows are, and the signed chain survives a
// logical restore in restore_test.go. (2) Archiving to a local directory is not durable storage: a real archive is another host's disk or an object store, and zero loss against the
// loss of the host holds only with synchronous multi-zone durability. (3) fsync is on here, but the sandbox's disk says nothing about a production one. The measured times are the
// sandbox's. SYNTHETIC.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

// clusterBin is the directory of the newest PostgreSQL installation that holds the server programs and pg_basebackup (a client-only directory is passed over).
func clusterBin(t testing.TB) string {
	t.Helper()
	matches, _ := filepath.Glob("/usr/lib/postgresql/*/bin")
	sort.Slice(matches, func(i, j int) bool { return matches[i] > matches[j] })
	for _, d := range matches {
		ok := true
		for _, p := range []string{"initdb", "pg_ctl", "pg_basebackup", "psql"} {
			if _, err := os.Stat(filepath.Join(d, p)); err != nil {
				ok = false
			}
		}
		if ok {
			return d
		}
	}
	t.Fatalf("no PostgreSQL installation with initdb, pg_ctl, pg_basebackup and psql under /usr/lib/postgresql/*/bin: a recovery that was never tried is not a recovery")
	return ""
}

// privateCluster is a PostgreSQL server of the test's own, with its data directory and archive directory.
type privateCluster struct {
	bin, dir, data string
	asPG           []string
}

// newDir makes a directory the server's operating system user can write.
func newDir(t testing.TB, parent, name string) string {
	t.Helper()
	d := filepath.Join(parent, name)
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		if out, err := exec.Command("chown", "-R", "postgres", d).CombinedOutput(); err != nil {
			t.Fatalf("chown %s: %v\n%s", d, err, out)
		}
	}
	return d
}

// pgRun runs a PostgreSQL program as the server's operating system user (postgres when the test runs as root, as the shared test server does).
func (c *privateCluster) pgRun(t testing.TB, prog string, args ...string) []byte {
	t.Helper()
	full := append(append([]string{}, c.asPG...), filepath.Join(c.bin, prog))
	full = append(full, args...)
	out, err := runErr(full[0], full[1:]...)
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", prog, strings.Join(redact(args), " "), err, out)
	}
	return out
}

// pitrPort is the port number of the private clusters. They listen on a Unix socket in their own private directory and on no TCP address, so the number is only a name in the socket's file
// name, two clusters cannot collide, and no port is ever chosen before it is bound.
const pitrPort = 5432

func (c *privateCluster) url(db string) string {
	return fmt.Sprintf("postgres://postgres@/%s?host=%s&port=%d&sslmode=disable", db, c.dir, pitrPort)
}

func (c *privateCluster) start(t testing.TB) time.Duration {
	t.Helper()
	begin := wallNow()
	c.pgRun(t, "pg_ctl", "-D", c.data, "-o", fmt.Sprintf("-p %d -k %s -c listen_addresses=''", pitrPort, c.dir), "-l", filepath.Join(c.dir, "log"), "-w", "-t", "120", "start")
	return wallSince(begin)
}

func (c *privateCluster) stop(t testing.TB) {
	t.Helper()
	c.pgRun(t, "pg_ctl", "-D", c.data, "-m", "fast", "-w", "stop")
}

func (c *privateCluster) pool(t testing.TB, db string) *pgxpool.Pool {
	t.Helper()
	p, err := pgxpool.New(bg(t), c.url(db))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// The group roles that init.sh creates before any database is migrated (the same list testpg creates on the shared server).
var pitrRoles = []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "memory_writer_rw", "record_append", "record_read", "record_verify", "record_verify_result", "record_emitter", "console_read", "noema_migrator"}

// REQ-OPS-002: recovery to a point in time. The sequence is the runbook's (docs/runbooks/point-in-time-recovery.md); this test is the run it quotes.
func TestPointInTimeRecoveryReturnsTheMigratedSchemaAsItWasAtTheTargetTime(t *testing.T) {
	bin := clusterBin(t)
	root, err := os.MkdirTemp("", "noema-pitr-") // not t.TempDir: its parent is private to this user and the server's user must reach the directories below the root
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	c := &privateCluster{bin: bin, dir: newDir(t, root, "src")}
	if os.Geteuid() == 0 {
		c.asPG = []string{"runuser", "-u", "postgres", "--"}
	}
	archive := newDir(t, root, "wal-archive")
	c.data = filepath.Join(c.dir, "data")
	c.pgRun(t, "initdb", "-D", c.data, "-A", "trust", "-U", "postgres")
	conf := fmt.Sprintf("\nwal_level = replica\narchive_mode = on\narchive_command = 'test ! -f %[1]s/%%f && cp %%p %[1]s/%%f'\narchive_timeout = 0\nmax_wal_senders = 4\n", archive)
	appendFile(t, filepath.Join(c.data, "postgresql.conf"), conf)
	c.start(t)
	t.Cleanup(func() { c.stopQuietly(t) })

	// The source: the cluster's roles, a database owned by the migrating role, and the real migrations.
	adm := c.pool(t, "postgres")
	for _, r := range pitrRoles {
		if _, err := adm.Exec(bg(t), `CREATE ROLE `+r+` NOLOGIN`); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := adm.Exec(bg(t), `CREATE ROLE evidence_verify LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION`); err != nil { // the login migration 0020 checks for
		t.Fatal(err)
	}
	if _, err := adm.Exec(bg(t), `CREATE DATABASE noema_pitr`); err != nil {
		t.Fatal(err)
	}
	src := c.pool(t, "noema_pitr")
	if _, err := src.Exec(bg(t), `GRANT CREATE ON SCHEMA public TO record_append`); err != nil { // the prerequisite of migration 0001, as init.sh does it
		t.Fatal(err)
	}
	if _, err := db.Migrate(bg(t), src, migrations.FS); err != nil {
		t.Fatal(err)
	}
	insertTenant(t, src, "ten_first")

	// The base backup, taken while the cluster is running and archiving.
	base := newDir(t, root, "base")
	baseStart := wallNow()
	c.pgRun(t, "pg_basebackup", "-h", c.dir, "-p", fmt.Sprint(pitrPort), "-U", "postgres", "-D", filepath.Join(base, "data"), "-Fp", "-X", "stream", "-c", "fast")
	baseTime := wallSince(baseStart)

	// Work after the backup that the recovery must keep: a tenant written, then the state fingerprinted and the target time taken.
	insertTenant(t, src, "ten_kept")
	wantFP := fingerprint(t, src)
	var target string
	if err := src.QueryRow(bg(t), `SELECT to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS.US') || '+00'`).Scan(&target); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond) // the target time is a wall-clock time: what follows must be after it by more than a clock tick

	// The mistake the recovery undoes: a tenant is deleted and another written, then a segment is closed so that the archive holds it.
	if _, err := src.Exec(bg(t), `DELETE FROM tenant WHERE tenant_id = 'ten_kept'`); err != nil {
		t.Fatal(err)
	}
	insertTenant(t, src, "ten_after_the_mistake")
	if _, err := src.Exec(bg(t), `SELECT pg_switch_wal()`); err != nil {
		t.Fatal(err)
	}
	waitArchived(t, adm)
	archived, _ := filepath.Glob(filepath.Join(archive, "*"))
	if len(archived) < 2 {
		t.Fatalf("the archive holds %d files, want the segments of the base backup and of the work after it", len(archived))
	}
	c.stop(t)

	// The recovery, on a new data directory made of the base backup, replaying the archive to the target time and then promoting.
	rec := &privateCluster{bin: bin, dir: newDir(t, root, "rec"), asPG: c.asPG}
	rec.data = filepath.Join(base, "data")
	for _, f := range []string{"recovery.signal"} {
		if err := os.WriteFile(filepath.Join(rec.data, f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	appendFile(t, filepath.Join(rec.data, "postgresql.auto.conf"), fmt.Sprintf(
		"\nrestore_command = 'cp %[1]s/%%f %%p'\nrecovery_target_time = '%[2]s'\nrecovery_target_action = 'promote'\narchive_mode = off\n", archive, target))
	if os.Geteuid() == 0 {
		if out, err := exec.Command("chown", "-R", "postgres", base).CombinedOutput(); err != nil {
			t.Fatalf("chown %s: %v\n%s", base, err, out)
		}
	}
	recoveryStart := wallNow()
	rec.start(t)
	t.Cleanup(func() { rec.stopQuietly(t) })
	got := rec.pool(t, "noema_pitr")
	waitPromoted(t, got) // pg_ctl returns when the server accepts read-only connections, which it does during the replay
	recoveryTime := wallSince(recoveryStart)

	// The recovered cluster is the source at the target time.
	tenants := tenantIDs(t, got)
	if strings.Join(tenants, ",") != "ten_first,ten_kept" {
		t.Fatalf("recovered tenants %v, want ten_first and ten_kept only: the delete after the target must be undone and the write after it must be absent", tenants)
	}
	if onlySrc, onlyDst := diffLines(wantFP, fingerprint(t, got)); len(onlySrc)+len(onlyDst) > 0 {
		t.Fatalf("the recovered cluster is not the source at the target time: %d lines only in the source (first %q), %d only in the recovered (first %q)", len(onlySrc), first(onlySrc), len(onlyDst), first(onlyDst))
	}
	var forced int
	if err := got.QueryRow(bg(t), `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relkind = 'r' AND c.relforcerowsecurity`).Scan(&forced); err != nil || forced == 0 {
		t.Fatalf("FORCE ROW LEVEL SECURITY on %d tables after the recovery (%v), want the migrations' tables", forced, err)
	}
	t.Logf("DRILL_RESULT drill=pitr basebackup_ms=%d recovery_ms=%d archived_wal_files=%d target=%s clock=wall dataset=SYNTHETIC-sandbox", baseTime.Milliseconds(), recoveryTime.Milliseconds(), len(archived), target)
}

// waitPromoted waits until the recovery has reached its target and the cluster has been promoted to accept writes.
func waitPromoted(t testing.TB, p *pgxpool.Pool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for {
		var inRecovery bool
		if err := p.QueryRow(ctx, `SELECT pg_is_in_recovery()`).Scan(&inRecovery); err != nil {
			t.Fatal(err)
		}
		if !inRecovery {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("the cluster was still replaying after a minute: the target time was not reached")
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (c *privateCluster) stopQuietly(t testing.TB) {
	t.Helper()
	full := append(append([]string{}, c.asPG...), filepath.Join(c.bin, "pg_ctl"), "-D", c.data, "-m", "immediate", "stop")
	_, _ = runErr(full[0], full[1:]...)
}

func appendFile(t testing.TB, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func insertTenant(t testing.TB, p *pgxpool.Pool, id string) {
	t.Helper()
	if _, err := p.Exec(bg(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic ' || $1)`, id); err != nil {
		t.Fatal(err)
	}
}

func tenantIDs(t testing.TB, p *pgxpool.Pool) []string {
	t.Helper()
	rows, err := p.Query(bg(t), `SELECT tenant_id FROM tenant ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

// waitArchived waits until the archiver has archived every segment up to the one the last pg_switch_wal closed, and fails if it reports a failure.
func waitArchived(t testing.TB, p *pgxpool.Pool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for {
		var last, failed *string
		var lastWAL string
		if err := p.QueryRow(ctx, `SELECT last_archived_wal, last_failed_wal, pg_walfile_name(pg_current_wal_lsn() - 1) FROM pg_stat_archiver`).Scan(&last, &failed, &lastWAL); err != nil {
			t.Fatal(err)
		}
		if failed != nil {
			var n int64
			_ = p.QueryRow(ctx, `SELECT failed_count FROM pg_stat_archiver`).Scan(&n)
			t.Logf("the archiver reported a failure on %s (%d failures so far)", *failed, n)
		}
		if last != nil && *last >= lastWAL[:24] {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("the archive did not catch up within a minute (last archived %v, failed %v)", last, failed)
		case <-time.After(200 * time.Millisecond):
		}
	}
}
